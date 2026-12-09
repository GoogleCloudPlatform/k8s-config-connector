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
	defaultRolloutRequeueInterval = 5 * time.Second
	defaultRolloutListCacheTTL    = 2 * time.Second
	defaultRolloutInFlightTTL     = 30 * time.Second
)

type rolloutLeaseContextKey struct{}

// reconcileRolloutLease tracks a single Reconcile call's rollout-gate state
// across the pre-reconcile fast path and the final ObjectTransform gate.
type reconcileRolloutLease struct {
	allowed    bool
	claimed    bool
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
	InProgress     int
	MaxUnavailable int
}

type inFlightRollout struct {
	targetHash     string
	prevGeneration int64
	claimedAt      time.Time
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
	mu           sync.Mutex
	inFlight     map[types.NamespacedName]inFlightRollout
	cachedList   []appsv1.StatefulSet
	lastListTime time.Time
	listCacheTTL time.Duration
	inFlightTTL  time.Duration
	now          func() time.Time
}

// NewRolloutCoordinator creates a RolloutCoordinator with default production settings.
func NewRolloutCoordinator() *RolloutCoordinator {
	return &RolloutCoordinator{
		inFlight:     make(map[types.NamespacedName]inFlightRollout),
		listCacheTTL: defaultRolloutListCacheTTL,
		inFlightTTL:  defaultRolloutInFlightTTL,
		now:          time.Now,
	}
}

// TryAcquireSlot checks whether existingSts may be updated to targetCCHash without
// exceeding the configured maxUnavailable budget across active per-namespace
// cnrm-controller-manager StatefulSets.
//
// If existingSts is already unavailable (or scaled to 0), updating it does not
// increase unavailability and is allowed immediately (enabling roll-forward or
// rollback recovery if an earlier rollout left pods unhealthy).
//
// When decision.Claimed is true, the caller MUST invoke Release(stsKey) once the
// StatefulSet reconciliation finishes (or fails).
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
	now := rc.now()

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
		}, nil
	}

	// If this StatefulSet is already unavailable/rolling out, updating it does not
	// increase the number of unavailable controller-managers. Allowing it immediately
	// also ensures a broken rollout can recover when a fixed ConfigConnector spec is applied.
	if !isStatefulSetRolloutComplete(existingSts) {
		rc.inFlight[stsKey] = inFlightRollout{
			targetHash:     targetCCHash,
			prevGeneration: existingSts.Generation,
			claimedAt:      now,
		}
		return RolloutDecision{
			Allowed: true,
			Claimed: true,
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

	// Prune in-flight entries that have either committed to the API server
	// (generation advanced) or expired.
	for key, entry := range rc.inFlight {
		sts, exists := byKey[key]
		if !exists || sts.Generation > entry.prevGeneration || now.Sub(entry.claimedAt) > rc.inFlightTTL {
			delete(rc.inFlight, key)
		}
	}

	budget, err := controllers.ResolveRolloutMaxUnavailable(cc, len(activeStatefulSets))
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
		}, nil
	}

	rc.inFlight[stsKey] = inFlightRollout{
		targetHash:     targetCCHash,
		prevGeneration: existingSts.Generation,
		claimedAt:      now,
	}
	return RolloutDecision{
		Allowed:        true,
		Claimed:        true,
		InProgress:     inProgress,
		MaxUnavailable: budget,
	}, nil
}

// Release removes an in-flight reservation after the StatefulSet reconcile completes
// (or fails) and invalidates the cached StatefulSet snapshot so subsequent checks
// observe the newly committed StatefulSet generation/status directly from the API server.
func (rc *RolloutCoordinator) Release(stsKey types.NamespacedName) {
	rc.mu.Lock()
	defer rc.mu.Unlock()
	delete(rc.inFlight, stsKey)
	rc.lastListTime = time.Time{}
	rc.cachedList = nil
}

func (rc *RolloutCoordinator) getActiveNamespacedStatefulSetsLocked(
	ctx context.Context,
	c client.Client,
	managerNamespaceIsolation string,
	now time.Time,
) ([]appsv1.StatefulSet, error) {
	if rc.listCacheTTL > 0 && !rc.lastListTime.IsZero() && now.Sub(rc.lastListTime) < rc.listCacheTTL {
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

	rc.cachedList = active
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
