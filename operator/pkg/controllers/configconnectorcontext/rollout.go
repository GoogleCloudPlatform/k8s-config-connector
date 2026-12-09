// Copyright 2026 Google LLC
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package configconnectorcontext

import (
	"context"
	"fmt"
	"sync"
	"time"

	corev1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/operator/pkg/apis/core/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/operator/pkg/controllers"
	"github.com/GoogleCloudPlatform/k8s-config-connector/operator/pkg/k8s"

	appsv1 "k8s.io/api/apps/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

const (
	defaultRolloutRequeueInterval = 10 * time.Second
	defaultRolloutListCacheTTL    = 2 * time.Second
	defaultRolloutInFlightTTL     = 2 * time.Minute
	defaultDeferredEventInterval  = 60 * time.Second

	rolloutReasonScaledToZero          = "scaled-to-zero"
	rolloutReasonAlreadyUnavailable    = "already-unavailable"
	rolloutReasonAlreadyInFlight       = "already-in-flight"
	rolloutReasonBudgetAvailable       = "budget-available"
	rolloutReasonMaxUnavailableReached = "max-unavailable-reached"
)

type rolloutLeaseContextKey struct{}

// reconcileRolloutLease tracks a single Reconcile call's rollout-gate state
// across the pre-reconcile fast path and the final ObjectTransform gate.
type reconcileRolloutLease struct {
	allowed    bool
	claimed    bool
	claimID    uint64
	stsKey     types.NamespacedName
	targetHash string
	deferred   bool
}

func withRolloutLease(ctx context.Context, lease *reconcileRolloutLease) context.Context {
	return context.WithValue(ctx, rolloutLeaseContextKey{}, lease)
}

func getRolloutLease(ctx context.Context) *reconcileRolloutLease {
	lease, _ := ctx.Value(rolloutLeaseContextKey{}).(*reconcileRolloutLease)
	return lease
}

// RolloutDecision captures the outcome of evaluating whether a namespace's
// controller-manager StatefulSet may proceed with a global ConfigConnector
// config rollout.
type RolloutDecision struct {
	Allowed        bool
	Claimed        bool
	ClaimID        uint64
	InProgress     int
	MaxUnavailable int
	Reason         string
}

type inFlightRollout struct {
	claimID        uint64
	targetHash     string
	prevGeneration int64
	claimedAt      time.Time
	claimedListSeq uint64
}

type deferredEventRecord struct {
	targetHash string
	emittedAt  time.Time
}

// RolloutCoordinator bounds the number of per-namespace cnrm-controller-manager
// StatefulSets that simultaneously roll out when global ConfigConnector config
// (such as spec.experiments.resourceSettings) changes.
//
// It combines live StatefulSet rollout status from the Kubernetes API server
// with a mutex-guarded in-flight reservation set to eliminate concurrency races
// across ConfigConnectorContextReconciler workers and a short-lived list snapshot
// cache to prevent API server list storms while deferred contexts wait.
type RolloutCoordinator struct {
	mu                   sync.Mutex
	nextClaimID          uint64
	inFlight             map[types.NamespacedName]inFlightRollout
	cachedList           []appsv1.StatefulSet
	cachedIsolation      string
	lastListTime         time.Time
	listSeq              uint64
	listCacheTTL         time.Duration
	inFlightTTL          time.Duration
	deferredEvents       map[types.NamespacedName]deferredEventRecord
	deferredEventMinWait time.Duration
	now                  func() time.Time
}

// NewRolloutCoordinator creates a RolloutCoordinator with default production settings.
func NewRolloutCoordinator() *RolloutCoordinator {
	return &RolloutCoordinator{
		inFlight:             make(map[types.NamespacedName]inFlightRollout),
		deferredEvents:       make(map[types.NamespacedName]deferredEventRecord),
		listCacheTTL:         defaultRolloutListCacheTTL,
		inFlightTTL:          defaultRolloutInFlightTTL,
		deferredEventMinWait: defaultDeferredEventInterval,
		now:                  time.Now,
	}
}

// FindActiveStatefulSet resolves the single active controller-manager StatefulSet
// for ccc using the coordinator's cached StatefulSet snapshot. It returns nil if
// zero or more than one active StatefulSets match (matching brand-new or stale
// multi-StatefulSet cleanup semantics).
func (rc *RolloutCoordinator) FindActiveStatefulSet(
	ctx context.Context,
	c client.Client,
	managerNamespaceIsolation string,
	ccc *corev1beta1.ConfigConnectorContext,
) (*appsv1.StatefulSet, error) {
	sts, _, err := rc.findActiveStatefulSetWithSeq(ctx, c, managerNamespaceIsolation, ccc)
	return sts, err
}

func (rc *RolloutCoordinator) findActiveStatefulSetWithSeq(
	ctx context.Context,
	c client.Client,
	managerNamespaceIsolation string,
	ccc *corev1beta1.ConfigConnectorContext,
) (*appsv1.StatefulSet, uint64, error) {
	stsNamespace := k8s.CNRMSystemNamespace
	if managerNamespaceIsolation == k8s.ManagerNamespaceIsolationDedicated {
		if ccc.Spec.ManagerNamespace == "" {
			return nil, 0, nil
		}
		stsNamespace = ccc.Spec.ManagerNamespace
	}

	rc.mu.Lock()
	defer rc.mu.Unlock()

	activeStatefulSets, err := rc.getActiveNamespacedStatefulSetsLocked(ctx, c, managerNamespaceIsolation, rc.nowTime())
	if err != nil {
		return nil, 0, err
	}
	listSeq := rc.listSeq

	var matched *appsv1.StatefulSet
	for i := range activeStatefulSets {
		sts := &activeStatefulSets[i]
		if sts.Namespace == stsNamespace && sts.Labels[k8s.NamespacedComponentLabel] == ccc.Namespace {
			if matched != nil {
				// Multiple active StatefulSets exist for this namespace; let normal
				// reconciliation clean up the stale StatefulSet without gating.
				return nil, listSeq, nil
			}
			matched = sts
		}
	}
	if matched == nil {
		return nil, listSeq, nil
	}
	return matched.DeepCopy(), listSeq, nil
}

// TryAcquireSlot checks whether existingSts may be updated to targetCCHash without
// exceeding the configured maxUnavailable budget across active per-namespace
// cnrm-controller-manager StatefulSets.
//
// If existingSts is already unavailable (or scaled to 0), updating it does not
// increase unavailability and is allowed immediately (enabling roll-forward or
// rollback recovery if an earlier rollout left pods unhealthy).
//
// Callers MUST ensure existingSts reflects live cluster state whenever it would
// trigger the scaled-to-zero or already-unavailable fast-allow paths (i.e. do not
// pass a stale cached unready/scaled-to-zero snapshot).
//
// When decision.Claimed is true, the caller MUST invoke Release(stsKey, decision.ClaimID)
// once the StatefulSet reconciliation finishes (or fails).
func (rc *RolloutCoordinator) TryAcquireSlot(
	ctx context.Context,
	c client.Client,
	cc *corev1beta1.ConfigConnector,
	existingSts *appsv1.StatefulSet,
	targetCCHash string,
	managerNamespaceIsolation string,
) (RolloutDecision, error) {
	rc.mu.Lock()
	defer rc.mu.Unlock()

	stsKey := client.ObjectKeyFromObject(existingSts)
	now := rc.nowTime()

	// Validate RolloutStrategy upfront so invalid configuration is always surfaced.
	if cc != nil && cc.Spec.Experiments != nil {
		if err := controllers.ValidateRolloutStrategy(cc.Spec.Experiments.RolloutStrategy); err != nil {
			return RolloutDecision{}, err
		}
	}

	// If this StatefulSet is scaled to 0, updating it restarts no pods and does not
	// consume rollout budget.
	if desiredStatefulSetReplicas(existingSts) <= 0 {
		return RolloutDecision{
			Allowed: true,
			Claimed: false,
			Reason:  rolloutReasonScaledToZero,
		}, nil
	}

	// If this StatefulSet is already unavailable/rolling out, updating it does not
	// increase the number of unavailable controller-managers. Allowing it immediately
	// also ensures a broken rollout can recover when a fixed ConfigConnector spec is applied.
	if !isStatefulSetRolloutComplete(existingSts) {
		if existing, held := rc.inFlight[stsKey]; held {
			hashCommitted := isInFlightHashCommitted(existingSts, existing)
			if !hashCommitted && now.Sub(existing.claimedAt) <= rc.inFlightTTL {
				return RolloutDecision{
					Allowed: false,
					Claimed: false,
					Reason:  rolloutReasonAlreadyInFlight,
				}, nil
			}
		}
		claimID := rc.claimLocked(stsKey, targetCCHash, existingSts.Generation, now)
		return RolloutDecision{
			Allowed: true,
			Claimed: true,
			ClaimID: claimID,
			Reason:  rolloutReasonAlreadyUnavailable,
		}, nil
	}

	activeStatefulSets, err := rc.getActiveNamespacedStatefulSetsLocked(ctx, c, managerNamespaceIsolation, now)
	if err != nil {
		return RolloutDecision{}, err
	}

	byKey := make(map[types.NamespacedName]*appsv1.StatefulSet, len(activeStatefulSets))
	for i := range activeStatefulSets {
		key := client.ObjectKeyFromObject(&activeStatefulSets[i])
		byKey[key] = &activeStatefulSets[i]
	}

	// Prune in-flight entries that have either disappeared from the cluster in a list
	// snapshot fetched strictly after the claim, committed their target config hash at
	// a newer generation, or expired.
	for key, entry := range rc.inFlight {
		sts, exists := byKey[key]
		if !exists {
			if key == stsKey {
				if isInFlightHashCommitted(existingSts, entry) || now.Sub(entry.claimedAt) > rc.inFlightTTL {
					delete(rc.inFlight, key)
				}
				continue
			}
			if rc.listSeq > entry.claimedListSeq || now.Sub(entry.claimedAt) > rc.inFlightTTL {
				delete(rc.inFlight, key)
			}
			continue
		}
		hashCommitted := isInFlightHashCommitted(sts, entry)
		if !hashCommitted && key == stsKey {
			hashCommitted = isInFlightHashCommitted(existingSts, entry)
		}
		if hashCommitted || now.Sub(entry.claimedAt) > rc.inFlightTTL {
			delete(rc.inFlight, key)
		}
	}

	// Prevent another concurrent worker from overwriting an active in-flight claim for
	// the same StatefulSet.
	if existing, held := rc.inFlight[stsKey]; held && now.Sub(existing.claimedAt) <= rc.inFlightTTL {
		return RolloutDecision{
			Allowed: false,
			Claimed: false,
			Reason:  rolloutReasonAlreadyInFlight,
		}, nil
	}

	// Only count StatefulSets with desired replicas > 0 as the percentage denominator so
	// scaled-to-zero namespaces do not inflate the active-pod disruption budget.
	activeCount := 0
	for i := range activeStatefulSets {
		if desiredStatefulSetReplicas(&activeStatefulSets[i]) > 0 {
			activeCount++
		}
	}

	budget, err := controllers.ResolveRolloutMaxUnavailable(cc, activeCount)
	if err != nil {
		return RolloutDecision{}, err
	}

	unavailable := make(map[types.NamespacedName]struct{})
	for i := range activeStatefulSets {
		sts := &activeStatefulSets[i]
		key := client.ObjectKeyFromObject(sts)
		if key == stsKey {
			continue
		}
		if desiredStatefulSetReplicas(sts) > 0 && !isStatefulSetRolloutComplete(sts) {
			unavailable[key] = struct{}{}
		}
	}
	for key := range rc.inFlight {
		if key == stsKey {
			continue
		}
		unavailable[key] = struct{}{}
	}

	inProgress := len(unavailable)
	if inProgress >= budget {
		return RolloutDecision{
			Allowed:        false,
			Claimed:        false,
			InProgress:     inProgress,
			MaxUnavailable: budget,
			Reason:         rolloutReasonMaxUnavailableReached,
		}, nil
	}

	prevGeneration := existingSts.Generation
	if freshSts, ok := byKey[stsKey]; ok && freshSts.Generation > prevGeneration {
		prevGeneration = freshSts.Generation
	}
	claimID := rc.claimLocked(stsKey, targetCCHash, prevGeneration, now)
	return RolloutDecision{
		Allowed:        true,
		Claimed:        true,
		ClaimID:        claimID,
		InProgress:     inProgress,
		MaxUnavailable: budget,
		Reason:         rolloutReasonBudgetAvailable,
	}, nil
}

// Release removes an in-flight reservation after the StatefulSet reconcile completes
// (or fails) if and only if claimID matches the active holder, and invalidates the
// cached StatefulSet snapshot so subsequent checks observe the newly committed
// StatefulSet generation/status directly from the API server.
func (rc *RolloutCoordinator) Release(stsKey types.NamespacedName, claimID uint64) {
	rc.mu.Lock()
	defer rc.mu.Unlock()
	entry, ok := rc.inFlight[stsKey]
	if !ok || entry.claimID != claimID {
		return
	}
	delete(rc.inFlight, stsKey)
	rc.invalidateListCacheLocked()
}

func (rc *RolloutCoordinator) invalidateListCacheLocked() {
	rc.lastListTime = time.Time{}
	rc.cachedList = nil
	rc.cachedIsolation = ""
}

func (rc *RolloutCoordinator) invalidateListCacheIfSeq(seq uint64) {
	if seq == 0 {
		return
	}
	rc.mu.Lock()
	defer rc.mu.Unlock()
	if rc.listSeq == seq {
		rc.invalidateListCacheLocked()
	}
}

// ShouldEmitDeferredEvent reports whether a Normal RolloutDeferred event should be
// emitted for (cccKey, targetHash). It returns true immediately on the first deferral
// for a given (cccKey, targetHash) pair and at most once per deferredEventMinWait
// (default 60s) thereafter.
func (rc *RolloutCoordinator) ShouldEmitDeferredEvent(cccKey types.NamespacedName, targetHash string) bool {
	rc.mu.Lock()
	defer rc.mu.Unlock()
	now := rc.nowTime()
	if rc.deferredEvents == nil {
		rc.deferredEvents = make(map[types.NamespacedName]deferredEventRecord)
	}
	if prev, ok := rc.deferredEvents[cccKey]; ok && prev.targetHash == targetHash {
		if rc.deferredEventMinWait > 0 && now.Sub(prev.emittedAt) < rc.deferredEventMinWait {
			return false
		}
	}
	rc.deferredEvents[cccKey] = deferredEventRecord{
		targetHash: targetHash,
		emittedAt:  now,
	}
	return true
}

// ClearDeferredEvent clears any rate-limiting record for cccKey once it acquires a
// rollout slot, converges to the target config hash, or leaves deferral.
func (rc *RolloutCoordinator) ClearDeferredEvent(cccKey types.NamespacedName) {
	rc.mu.Lock()
	defer rc.mu.Unlock()
	delete(rc.deferredEvents, cccKey)
}

func (rc *RolloutCoordinator) claimLocked(stsKey types.NamespacedName, targetHash string, prevGeneration int64, now time.Time) uint64 {
	if rc.inFlight == nil {
		rc.inFlight = make(map[types.NamespacedName]inFlightRollout)
	}
	rc.nextClaimID++
	claimID := rc.nextClaimID
	rc.inFlight[stsKey] = inFlightRollout{
		claimID:        claimID,
		targetHash:     targetHash,
		prevGeneration: prevGeneration,
		claimedAt:      now,
		claimedListSeq: rc.listSeq,
	}
	return claimID
}

func (rc *RolloutCoordinator) nowTime() time.Time {
	if rc.now != nil {
		return rc.now()
	}
	return time.Now()
}

func isInFlightHashCommitted(sts *appsv1.StatefulSet, entry inFlightRollout) bool {
	return sts != nil &&
		sts.Generation > entry.prevGeneration &&
		sts.Spec.Template.Annotations[k8s.CCConfigHashAnnotation] == entry.targetHash
}

func (rc *RolloutCoordinator) getActiveNamespacedStatefulSetsLocked(
	ctx context.Context,
	c client.Client,
	managerNamespaceIsolation string,
	now time.Time,
) ([]appsv1.StatefulSet, error) {
	if rc.listCacheTTL > 0 && !rc.lastListTime.IsZero() &&
		rc.cachedIsolation == managerNamespaceIsolation &&
		now.Sub(rc.lastListTime) < rc.listCacheTTL {
		return rc.cachedList, nil
	}

	stsList := &appsv1.StatefulSetList{}
	listOpts := []client.ListOption{
		client.MatchingLabels{
			k8s.KCCSystemComponentLabel: k8s.KCCControllerManagerComponent,
		},
	}
	if managerNamespaceIsolation != k8s.ManagerNamespaceIsolationDedicated {
		listOpts = append(listOpts, client.InNamespace(k8s.CNRMSystemNamespace))
	}
	if err := c.List(ctx, stsList, listOpts...); err != nil {
		return nil, fmt.Errorf("error listing per-namespace controller-manager StatefulSets: %w", err)
	}

	active := make([]appsv1.StatefulSet, 0, len(stsList.Items))
	for _, sts := range stsList.Items {
		if !sts.DeletionTimestamp.IsZero() {
			continue
		}
		if sts.Labels[k8s.NamespacedComponentLabel] == "" {
			continue
		}
		active = append(active, sts)
	}

	rc.listSeq++
	rc.cachedList = active
	rc.cachedIsolation = managerNamespaceIsolation
	rc.lastListTime = now
	return active, nil
}

func desiredStatefulSetReplicas(sts *appsv1.StatefulSet) int32 {
	if sts.Spec.Replicas == nil {
		return 1
	}
	return *sts.Spec.Replicas
}

// isStatefulSetRolloutComplete reports whether a StatefulSet has finished rolling
// out its latest generation and all desired replicas are updated and ready.
func isStatefulSetRolloutComplete(sts *appsv1.StatefulSet) bool {
	desired := desiredStatefulSetReplicas(sts)
	if desired <= 0 {
		return sts.Status.ObservedGeneration >= sts.Generation
	}
	if sts.Status.ObservedGeneration < sts.Generation {
		return false
	}
	if sts.Status.UpdatedReplicas < desired {
		return false
	}
	if sts.Status.ReadyReplicas < desired {
		return false
	}
	if sts.Status.CurrentRevision == "" || sts.Status.CurrentRevision != sts.Status.UpdateRevision {
		return false
	}
	if sts.Spec.MinReadySeconds > 0 && sts.Status.AvailableReplicas < desired {
		return false
	}
	return true
}
