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
	"errors"
	"fmt"
	"math"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	customizev1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/operator/pkg/apis/core/customize/v1beta1"
	corev1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/operator/pkg/apis/core/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/operator/pkg/controllers"
	"github.com/GoogleCloudPlatform/k8s-config-connector/operator/pkg/k8s"
	testcontroller "github.com/GoogleCloudPlatform/k8s-config-connector/operator/pkg/test/controller"
	testmain "github.com/GoogleCloudPlatform/k8s-config-connector/operator/pkg/test/main"

	"github.com/go-logr/logr"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/intstr"
	"k8s.io/apimachinery/pkg/util/wait"
	"k8s.io/client-go/tools/record"
	"k8s.io/client-go/util/retry"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"
	"sigs.k8s.io/kubebuilder-declarative-pattern/pkg/patterns/declarative/pkg/manifest"
)

func TestIsStatefulSetRolloutComplete(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		sts  *appsv1.StatefulSet
		want bool
	}{
		{
			name: "healthy with nil replicas (default 1)",
			sts: &appsv1.StatefulSet{
				ObjectMeta: metav1.ObjectMeta{Generation: 2},
				Status: appsv1.StatefulSetStatus{
					ObservedGeneration: 2,
					UpdatedReplicas:    1,
					ReadyReplicas:      1,
					CurrentRevision:    "rev-2",
					UpdateRevision:     "rev-2",
				},
			},
			want: true,
		},
		{
			name: "observed generation lagging",
			sts: &appsv1.StatefulSet{
				ObjectMeta: metav1.ObjectMeta{Generation: 2},
				Status: appsv1.StatefulSetStatus{
					ObservedGeneration: 1,
					UpdatedReplicas:    1,
					ReadyReplicas:      1,
					CurrentRevision:    "rev-1",
					UpdateRevision:     "rev-1",
				},
			},
			want: false,
		},
		{
			name: "update revision ahead of current revision",
			sts: &appsv1.StatefulSet{
				ObjectMeta: metav1.ObjectMeta{Generation: 2},
				Status: appsv1.StatefulSetStatus{
					ObservedGeneration: 2,
					UpdatedReplicas:    1,
					ReadyReplicas:      1,
					CurrentRevision:    "rev-1",
					UpdateRevision:     "rev-2",
				},
			},
			want: false,
		},
		{
			name: "ready replicas below desired",
			sts: &appsv1.StatefulSet{
				ObjectMeta: metav1.ObjectMeta{Generation: 2},
				Status: appsv1.StatefulSetStatus{
					ObservedGeneration: 2,
					UpdatedReplicas:    1,
					ReadyReplicas:      0,
					CurrentRevision:    "rev-2",
					UpdateRevision:     "rev-2",
				},
			},
			want: false,
		},
		{
			name: "updated replicas below desired",
			sts: &appsv1.StatefulSet{
				ObjectMeta: metav1.ObjectMeta{Generation: 2},
				Status: appsv1.StatefulSetStatus{
					ObservedGeneration: 2,
					UpdatedReplicas:    0,
					ReadyReplicas:      1,
					CurrentRevision:    "rev-2",
					UpdateRevision:     "rev-2",
				},
			},
			want: false,
		},
		{
			name: "empty current revision",
			sts: &appsv1.StatefulSet{
				ObjectMeta: metav1.ObjectMeta{Generation: 1},
				Status: appsv1.StatefulSetStatus{
					ObservedGeneration: 1,
					UpdatedReplicas:    1,
					ReadyReplicas:      1,
				},
			},
			want: false,
		},
		{
			name: "scaled to zero and observed",
			sts: &appsv1.StatefulSet{
				ObjectMeta: metav1.ObjectMeta{Generation: 3},
				Spec:       appsv1.StatefulSetSpec{Replicas: ptr.To(int32(0))},
				Status:     appsv1.StatefulSetStatus{ObservedGeneration: 3},
			},
			want: true,
		},
		{
			name: "scaled to zero and unobserved",
			sts: &appsv1.StatefulSet{
				ObjectMeta: metav1.ObjectMeta{Generation: 3},
				Spec:       appsv1.StatefulSetSpec{Replicas: ptr.To(int32(0))},
				Status:     appsv1.StatefulSetStatus{ObservedGeneration: 2},
			},
			want: false,
		},
		{
			name: "minReadySeconds set and available replicas lagging",
			sts: &appsv1.StatefulSet{
				ObjectMeta: metav1.ObjectMeta{Generation: 2},
				Spec:       appsv1.StatefulSetSpec{MinReadySeconds: 30},
				Status: appsv1.StatefulSetStatus{
					ObservedGeneration: 2,
					UpdatedReplicas:    1,
					ReadyReplicas:      1,
					AvailableReplicas:  0,
					CurrentRevision:    "rev-2",
					UpdateRevision:     "rev-2",
				},
			},
			want: false,
		},
		{
			name: "minReadySeconds set and available replicas ready",
			sts: &appsv1.StatefulSet{
				ObjectMeta: metav1.ObjectMeta{Generation: 2},
				Spec:       appsv1.StatefulSetSpec{MinReadySeconds: 30},
				Status: appsv1.StatefulSetStatus{
					ObservedGeneration: 2,
					UpdatedReplicas:    1,
					ReadyReplicas:      1,
					AvailableReplicas:  1,
					CurrentRevision:    "rev-2",
					UpdateRevision:     "rev-2",
				},
			},
			want: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := isStatefulSetRolloutComplete(tc.sts); got != tc.want {
				t.Errorf("isStatefulSetRolloutComplete() = %v, want %v", got, tc.want)
			}
		})
	}
}

type countingListClient struct {
	client.Client
	listCalls   atomic.Int64
	stsGetCalls atomic.Int64
}

func (c *countingListClient) Get(ctx context.Context, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
	if _, ok := obj.(*appsv1.StatefulSet); ok {
		c.stsGetCalls.Add(1)
	}
	return c.Client.Get(ctx, key, obj, opts...)
}

func (c *countingListClient) List(ctx context.Context, list client.ObjectList, opts ...client.ListOption) error {
	c.listCalls.Add(1)
	return c.Client.List(ctx, list, opts...)
}

func makeFakeNamespacedStatefulSet(managerNS, scopedNS, name, ccHash string, gen int64, ready bool) *appsv1.StatefulSet {
	sts := &appsv1.StatefulSet{
		ObjectMeta: metav1.ObjectMeta{
			Namespace:  managerNS,
			Name:       name,
			Generation: gen,
			Labels: map[string]string{
				k8s.KCCSystemComponentLabel:  k8s.KCCControllerManagerComponent,
				k8s.NamespacedComponentLabel: scopedNS,
			},
		},
		Spec: appsv1.StatefulSetSpec{
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{
					Annotations: map[string]string{},
				},
			},
		},
	}
	if ccHash != "" {
		sts.Spec.Template.Annotations[k8s.CCConfigHashAnnotation] = ccHash
	}
	if ready {
		rev := fmt.Sprintf("rev-%d", gen)
		sts.Status = appsv1.StatefulSetStatus{
			ObservedGeneration: gen,
			Replicas:           1,
			UpdatedReplicas:    1,
			ReadyReplicas:      1,
			AvailableReplicas:  1,
			CurrentRevision:    rev,
			UpdateRevision:     rev,
		}
	} else {
		sts.Status = appsv1.StatefulSetStatus{
			ObservedGeneration: gen - 1,
			Replicas:           1,
			UpdatedReplicas:    0,
			ReadyReplicas:      0,
			CurrentRevision:    "rev-old",
			UpdateRevision:     fmt.Sprintf("rev-%d", gen),
		}
	}
	return sts
}

type errorListClient struct {
	client.Client
	err error
}

func (e *errorListClient) List(ctx context.Context, list client.ObjectList, opts ...client.ListOption) error {
	if e.err != nil {
		return e.err
	}
	return e.Client.List(ctx, list, opts...)
}

func newRolloutTestScheme(t *testing.T) *runtime.Scheme {
	t.Helper()
	scheme := runtime.NewScheme()
	if err := appsv1.AddToScheme(scheme); err != nil {
		t.Fatalf("failed to add appsv1 to scheme: %v", err)
	}
	if err := corev1.AddToScheme(scheme); err != nil {
		t.Fatalf("failed to add corev1 to scheme: %v", err)
	}
	if err := corev1beta1.AddToScheme(scheme); err != nil {
		t.Fatalf("failed to add corev1beta1 to scheme: %v", err)
	}
	if err := customizev1beta1.AddToScheme(scheme); err != nil {
		t.Fatalf("failed to add customizev1beta1 to scheme: %v", err)
	}
	return scheme
}

func TestRolloutCoordinator_ConcurrencyAndLifecycle(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	scheme := newRolloutTestScheme(t)

	var objs []client.Object
	var statefulSets []*appsv1.StatefulSet
	for i := 0; i < 10; i++ {
		sts := makeFakeNamespacedStatefulSet(k8s.CNRMSystemNamespace, fmt.Sprintf("ns-%d", i), fmt.Sprintf("cnrm-controller-manager-%d", i), "hash-old", 1, true)
		objs = append(objs, sts)
		statefulSets = append(statefulSets, sts)
	}
	// Add a cluster-mode StatefulSet (no scoped-namespace label) that is NOT ready:
	// it must be ignored when counting per-namespace StatefulSets.
	clusterModeSts := &appsv1.StatefulSet{
		ObjectMeta: metav1.ObjectMeta{
			Namespace:  k8s.CNRMSystemNamespace,
			Name:       k8s.KCCControllerManagerComponent,
			Generation: 2,
			Labels: map[string]string{
				k8s.KCCSystemComponentLabel: k8s.KCCControllerManagerComponent,
			},
		},
	}
	objs = append(objs, clusterModeSts)

	// Add a terminating StatefulSet: it must also be ignored.
	nowTime := metav1.Now()
	terminatingSts := makeFakeNamespacedStatefulSet(k8s.CNRMSystemNamespace, "ns-deleting", "cnrm-controller-manager-deleting", "hash-old", 2, false)
	terminatingSts.DeletionTimestamp = &nowTime
	terminatingSts.Finalizers = []string{"test/finalizer"}
	objs = append(objs, terminatingSts)

	baseClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(objs...).Build()
	countingClient := &countingListClient{Client: baseClient}

	cc := &corev1beta1.ConfigConnector{
		Spec: corev1beta1.ConfigConnectorSpec{
			Mode: k8s.NamespacedMode,
			Experiments: &corev1beta1.CCExperiments{
				RolloutStrategy: &corev1beta1.RolloutStrategy{
					MaxUnavailable: ptr.To(intstr.FromInt32(2)),
				},
			},
		},
	}

	rc := NewRolloutCoordinator()
	fakeClock := time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)
	rc.now = func() time.Time { return fakeClock }

	type claimedSlot struct {
		key     types.NamespacedName
		claimID uint64
	}

	// 1. Concurrent contention: 10 goroutines request slots simultaneously with maxUnavailable=2.
	var wg sync.WaitGroup
	var allowedCount atomic.Int32
	claimedSlots := make(chan claimedSlot, 10)
	for _, sts := range statefulSets {
		sts := sts
		wg.Add(1)
		go func() {
			defer wg.Done()
			dec, err := rc.TryAcquireSlot(ctx, countingClient, cc, sts, "hash-new", k8s.ManagerNamespaceIsolationShared)
			if err != nil {
				t.Errorf("unexpected error from TryAcquireSlot: %v", err)
				return
			}
			if dec.Allowed {
				allowedCount.Add(1)
				if dec.Claimed {
					if dec.ClaimID == 0 {
						t.Errorf("expected non-zero ClaimID when Claimed=true")
					}
					if dec.Reason != rolloutReasonBudgetAvailable {
						t.Errorf("expected Reason=%q, got %q", rolloutReasonBudgetAvailable, dec.Reason)
					}
					claimedSlots <- claimedSlot{key: client.ObjectKeyFromObject(sts), claimID: dec.ClaimID}
				}
			} else if dec.Reason != rolloutReasonMaxUnavailableReached {
				t.Errorf("expected deferred Reason=%q, got %q", rolloutReasonMaxUnavailableReached, dec.Reason)
			}
		}()
	}
	wg.Wait()
	close(claimedSlots)

	if got := allowedCount.Load(); got != 2 {
		t.Fatalf("expected exactly 2 concurrent slots allowed (maxUnavailable=2), got %d", got)
	}
	// List cache should have coalesced all 10 concurrent checks into a single List call.
	if got := countingClient.listCalls.Load(); got != 1 {
		t.Errorf("expected 1 API List call due to snapshot caching, got %d", got)
	}

	// 2. Releasing a claimed slot (e.g., on apply failure) invalidates cache and frees the slot immediately.
	firstClaimed := <-claimedSlots
	secondClaimed := <-claimedSlots
	rc.Release(firstClaimed.key, firstClaimed.claimID)

	// Find an unclaimed StatefulSet and verify it can now acquire the freed slot and triggers a fresh List.
	var nextSts, thirdSts *appsv1.StatefulSet
	for _, sts := range statefulSets {
		key := client.ObjectKeyFromObject(sts)
		if key != firstClaimed.key && key != secondClaimed.key {
			if nextSts == nil {
				nextSts = sts
			} else {
				thirdSts = sts
				break
			}
		}
	}
	dec, err := rc.TryAcquireSlot(ctx, countingClient, cc, nextSts, "hash-new", k8s.ManagerNamespaceIsolationShared)
	if err != nil {
		t.Fatalf("unexpected error acquiring freed slot: %v", err)
	}
	if !dec.Allowed || !dec.Claimed || dec.ClaimID == 0 || dec.Reason != rolloutReasonBudgetAvailable {
		t.Fatalf("expected freed slot to be acquired with budget-available, got %+v", dec)
	}
	if got := countingClient.listCalls.Load(); got != 2 {
		t.Errorf("expected 2 API List calls after Release invalidated cache, got %d", got)
	}

	// 2b. Advancing clock past listCacheTTL refreshes the snapshot without Release.
	fakeClock = fakeClock.Add(rc.listCacheTTL + time.Millisecond)
	decBlocked, err := rc.TryAcquireSlot(ctx, countingClient, cc, thirdSts, "hash-new", k8s.ManagerNamespaceIsolationShared)
	if err != nil {
		t.Fatalf("unexpected error after listCacheTTL expiry: %v", err)
	}
	if decBlocked.Allowed || decBlocked.InProgress != 2 || decBlocked.MaxUnavailable != 2 || decBlocked.Reason != rolloutReasonMaxUnavailableReached {
		t.Fatalf("expected thirdSts blocked (2/2) after listCacheTTL expiry, got %+v", decBlocked)
	}
	if got := countingClient.listCalls.Load(); got != 3 {
		t.Errorf("expected 3 API List calls after listCacheTTL expiry, got %d", got)
	}

	// 3. Stale inFlight entries expire after inFlightTTL even without explicit Release.
	fakeClock = fakeClock.Add(rc.inFlightTTL + time.Second)
	var anotherSts *appsv1.StatefulSet
	for _, sts := range statefulSets {
		key := client.ObjectKeyFromObject(sts)
		if key != firstClaimed.key && key != secondClaimed.key && key != client.ObjectKeyFromObject(nextSts) {
			anotherSts = sts
			break
		}
	}
	dec, err = rc.TryAcquireSlot(ctx, countingClient, cc, anotherSts, "hash-new", k8s.ManagerNamespaceIsolationShared)
	if err != nil {
		t.Fatalf("unexpected error after TTL expiry: %v", err)
	}
	if !dec.Allowed || !dec.Claimed {
		t.Fatalf("expected slot to be granted after stale inFlight TTL expiry, got %+v", dec)
	}
	rc.Release(client.ObjectKeyFromObject(anotherSts), dec.ClaimID)

	// 4. Scaled-to-zero StatefulSet is allowed without claiming a rollout slot.
	zeroSts := makeFakeNamespacedStatefulSet(k8s.CNRMSystemNamespace, "ns-zero", "cnrm-controller-manager-zero", "hash-old", 1, true)
	zeroSts.Spec.Replicas = ptr.To(int32(0))
	dec, err = rc.TryAcquireSlot(ctx, countingClient, cc, zeroSts, "hash-new", k8s.ManagerNamespaceIsolationShared)
	if err != nil {
		t.Fatalf("unexpected error for zero-replica StatefulSet: %v", err)
	}
	if !dec.Allowed || dec.Claimed || dec.Reason != rolloutReasonScaledToZero {
		t.Fatalf("expected Allowed=true, Claimed=false, Reason=%q for zero-replica StatefulSet, got %+v", rolloutReasonScaledToZero, dec)
	}

	// 5. Already-unavailable StatefulSet is allowed immediately (self-healing), even when budget is genuinely full (2/2).
	fill1, err := rc.TryAcquireSlot(ctx, countingClient, cc, statefulSets[0], "hash-new", k8s.ManagerNamespaceIsolationShared)
	if err != nil || !fill1.Allowed || !fill1.Claimed {
		t.Fatalf("expected fill1 to acquire slot 1/2, got dec=%+v err=%v", fill1, err)
	}
	fill2, err := rc.TryAcquireSlot(ctx, countingClient, cc, statefulSets[1], "hash-new", k8s.ManagerNamespaceIsolationShared)
	if err != nil || !fill2.Allowed || !fill2.Claimed {
		t.Fatalf("expected fill2 to acquire slot 2/2, got dec=%+v err=%v", fill2, err)
	}
	// Confirm budget is genuinely full for a healthy StatefulSet.
	healthyBlocked, err := rc.TryAcquireSlot(ctx, countingClient, cc, statefulSets[2], "hash-new", k8s.ManagerNamespaceIsolationShared)
	if err != nil {
		t.Fatalf("unexpected error checking full budget: %v", err)
	}
	if healthyBlocked.Allowed || healthyBlocked.InProgress != 2 || healthyBlocked.MaxUnavailable != 2 {
		t.Fatalf("expected healthy StatefulSet to be blocked at full 2/2 budget, got %+v", healthyBlocked)
	}

	unreadySts := makeFakeNamespacedStatefulSet(k8s.CNRMSystemNamespace, "ns-broken", "cnrm-controller-manager-broken", "hash-bad", 2, false)
	dec, err = rc.TryAcquireSlot(ctx, countingClient, cc, unreadySts, "hash-fixed", k8s.ManagerNamespaceIsolationShared)
	if err != nil {
		t.Fatalf("unexpected error for already-unavailable StatefulSet: %v", err)
	}
	if !dec.Allowed || !dec.Claimed || dec.Reason != rolloutReasonAlreadyUnavailable {
		t.Fatalf("expected already-unavailable StatefulSet to be allowed for recovery when budget is 2/2 full, got %+v", dec)
	}
	rc.Release(client.ObjectKeyFromObject(unreadySts), dec.ClaimID)
	rc.Release(client.ObjectKeyFromObject(statefulSets[0]), fill1.ClaimID)
	rc.Release(client.ObjectKeyFromObject(statefulSets[1]), fill2.ClaimID)
}

func TestRolloutCoordinator_ClaimIDAndAlreadyInFlight(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	scheme := newRolloutTestScheme(t)

	stsA := makeFakeNamespacedStatefulSet(k8s.CNRMSystemNamespace, "ns-a", "cnrm-controller-manager-a", "hash-1", 1, true)
	stsB := makeFakeNamespacedStatefulSet(k8s.CNRMSystemNamespace, "ns-b", "cnrm-controller-manager-b", "hash-1", 1, true)
	stsBroken := makeFakeNamespacedStatefulSet(k8s.CNRMSystemNamespace, "ns-broken", "cnrm-controller-manager-broken", "hash-bad", 2, false)
	// Do not seed unready stsBroken upfront while testing healthy stsA against maxUnavailable=1.
	baseClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(stsA, stsB).Build()
	countingClient := &countingListClient{Client: baseClient}

	cc := &corev1beta1.ConfigConnector{
		Spec: corev1beta1.ConfigConnectorSpec{
			Mode: k8s.NamespacedMode,
			Experiments: &corev1beta1.CCExperiments{
				RolloutStrategy: &corev1beta1.RolloutStrategy{
					MaxUnavailable: ptr.To(intstr.FromInt32(1)),
				},
			},
		},
	}

	rc := NewRolloutCoordinator()
	fakeClock := time.Date(2026, 12, 9, 1, 0, 0, 0, time.UTC)
	rc.now = func() time.Time { return fakeClock }

	// Worker 1 claims stsA.
	dec1, err := rc.TryAcquireSlot(ctx, countingClient, cc, stsA, "hash-2", k8s.ManagerNamespaceIsolationShared)
	if err != nil || !dec1.Allowed || !dec1.Claimed || dec1.ClaimID == 0 {
		t.Fatalf("expected Worker 1 to claim stsA, got dec=%+v err=%v", dec1, err)
	}
	listCallsBefore := countingClient.listCalls.Load()

	// Concurrent Worker 2 targeting the SAME stsA must NOT overwrite Worker 1's claim.
	dec2, err := rc.TryAcquireSlot(ctx, countingClient, cc, stsA, "hash-2", k8s.ManagerNamespaceIsolationShared)
	if err != nil {
		t.Fatalf("unexpected error from second TryAcquireSlot on same stsA: %v", err)
	}
	if dec2.Allowed || dec2.Claimed || dec2.Reason != rolloutReasonAlreadyInFlight {
		t.Fatalf("expected Allowed=false, Claimed=false, Reason=%q for duplicate in-flight claim, got %+v", rolloutReasonAlreadyInFlight, dec2)
	}

	// Mismatched Release (wrong claimID or 0) must be a no-op and preserve both inFlight and list cache.
	rc.Release(client.ObjectKeyFromObject(stsA), 0)
	rc.Release(client.ObjectKeyFromObject(stsA), dec1.ClaimID+99)
	decBBlocked, err := rc.TryAcquireSlot(ctx, countingClient, cc, stsB, "hash-2", k8s.ManagerNamespaceIsolationShared)
	if err != nil {
		t.Fatalf("unexpected error checking stsB after mismatched release: %v", err)
	}
	if decBBlocked.Allowed {
		t.Fatalf("expected stsB to remain blocked after mismatched Release, got %+v", decBBlocked)
	}
	if got := countingClient.listCalls.Load(); got != listCallsBefore {
		t.Errorf("expected mismatched Release not to invalidate list cache (calls=%d, want=%d)", got, listCallsBefore)
	}

	// Same protection applies on the already-unavailable recovery path.
	if err := baseClient.Create(ctx, stsBroken); err != nil {
		t.Fatalf("failed to create stsBroken: %v", err)
	}
	decBroken1, err := rc.TryAcquireSlot(ctx, countingClient, cc, stsBroken, "hash-2", k8s.ManagerNamespaceIsolationShared)
	if err != nil || !decBroken1.Allowed || !decBroken1.Claimed || decBroken1.ClaimID == 0 || decBroken1.Reason != rolloutReasonAlreadyUnavailable {
		t.Fatalf("expected first recovery claim on stsBroken to succeed, got dec=%+v err=%v", decBroken1, err)
	}
	decBroken2, err := rc.TryAcquireSlot(ctx, countingClient, cc, stsBroken, "hash-2", k8s.ManagerNamespaceIsolationShared)
	if err != nil {
		t.Fatalf("unexpected error on second concurrent recovery claim: %v", err)
	}
	if decBroken2.Allowed || decBroken2.Claimed || decBroken2.Reason != rolloutReasonAlreadyInFlight {
		t.Fatalf("expected second concurrent recovery claim to return %q, got %+v", rolloutReasonAlreadyInFlight, decBroken2)
	}
	rc.Release(client.ObjectKeyFromObject(stsBroken), decBroken1.ClaimID)
	// Remove unready stsBroken before verifying stsB acquires the freed 1/1 budget after releasing stsA.
	if err := baseClient.Delete(ctx, stsBroken); err != nil {
		t.Fatalf("failed to delete stsBroken: %v", err)
	}

	// Matching claimID releases stsA and allows stsB to acquire the slot.
	rc.Release(client.ObjectKeyFromObject(stsA), dec1.ClaimID)
	decBAllowed, err := rc.TryAcquireSlot(ctx, countingClient, cc, stsB, "hash-2", k8s.ManagerNamespaceIsolationShared)
	if err != nil || !decBAllowed.Allowed || !decBAllowed.Claimed || decBAllowed.Reason != rolloutReasonBudgetAvailable {
		t.Fatalf("expected stsB to acquire slot after matching Release, got dec=%+v err=%v", decBAllowed, err)
	}
	rc.Release(client.ObjectKeyFromObject(stsB), decBAllowed.ClaimID)
}

func TestRolloutCoordinator_GenerationPruningRequiresTargetHash(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	scheme := newRolloutTestScheme(t)

	stsA := makeFakeNamespacedStatefulSet(k8s.CNRMSystemNamespace, "ns-a", "cnrm-controller-manager-a", "hash-1", 1, true)
	stsB := makeFakeNamespacedStatefulSet(k8s.CNRMSystemNamespace, "ns-b", "cnrm-controller-manager-b", "hash-1", 1, true)
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(stsA, stsB).Build()

	cc := &corev1beta1.ConfigConnector{
		Spec: corev1beta1.ConfigConnectorSpec{
			Mode: k8s.NamespacedMode,
			Experiments: &corev1beta1.CCExperiments{
				RolloutStrategy: &corev1beta1.RolloutStrategy{
					MaxUnavailable: ptr.To(intstr.FromInt32(1)),
				},
			},
		},
	}

	rc := NewRolloutCoordinator()
	fakeClock := time.Date(2026, 12, 9, 2, 0, 0, 0, time.UTC)
	rc.now = func() time.Time { return fakeClock }

	// Worker A claims slot for hash-2 on stsA (Gen=1, hash-1).
	decA, err := rc.TryAcquireSlot(ctx, c, cc, stsA, "hash-2", k8s.ManagerNamespaceIsolationShared)
	if err != nil || !decA.Allowed || !decA.Claimed {
		t.Fatalf("expected Worker A to acquire slot, got dec=%+v err=%v", decA, err)
	}

	// Unrelated mutation bumps stsA.Generation 1 -> 2 while cc-config-hash stays hash-1 (and ready).
	updatedA := &appsv1.StatefulSet{}
	if err := c.Get(ctx, client.ObjectKeyFromObject(stsA), updatedA); err != nil {
		t.Fatalf("failed to get stsA: %v", err)
	}
	updatedA.Generation = 2
	if err := c.Update(ctx, updatedA); err != nil {
		t.Fatalf("failed to update stsA for unrelated generation bump: %v", err)
	}
	updatedA.Status.ObservedGeneration = 2
	updatedA.Status.CurrentRevision = "rev-2"
	updatedA.Status.UpdateRevision = "rev-2"
	if err := c.Status().Update(ctx, updatedA); err != nil {
		t.Fatalf("failed to update stsA status for unrelated generation bump: %v", err)
	}
	reFetchedA := &appsv1.StatefulSet{}
	if err := c.Get(ctx, client.ObjectKeyFromObject(stsA), reFetchedA); err != nil {
		t.Fatalf("failed to re-fetch stsA at generation 2: %v", err)
	}
	if !isStatefulSetRolloutComplete(reFetchedA) {
		t.Fatalf("expected stsA at generation 2 to be rollout-complete before checking inFlight retention, got gen=%d status=%+v", reFetchedA.Generation, reFetchedA.Status)
	}

	// Expire listCacheTTL (but NOT inFlightTTL) and check stsB: stsA's inFlight entry MUST NOT be pruned.
	fakeClock = fakeClock.Add(rc.listCacheTTL + time.Millisecond)
	decBBlocked, err := rc.TryAcquireSlot(ctx, c, cc, stsB, "hash-2", k8s.ManagerNamespaceIsolationShared)
	if err != nil {
		t.Fatalf("unexpected error checking stsB after unrelated generation bump: %v", err)
	}
	if decBBlocked.Allowed || decBBlocked.InProgress != 1 || decBBlocked.Reason != rolloutReasonMaxUnavailableReached {
		t.Fatalf("expected stsB to remain blocked when stsA generation bumped with old hash, got %+v", decBBlocked)
	}

	// Now commit targetHash ("hash-2") at Generation=3 (and mark ready).
	updatedA = &appsv1.StatefulSet{}
	if err := c.Get(ctx, client.ObjectKeyFromObject(stsA), updatedA); err != nil {
		t.Fatalf("failed to get stsA: %v", err)
	}
	updatedA.Generation = 3
	updatedA.Spec.Template.Annotations[k8s.CCConfigHashAnnotation] = "hash-2"
	if err := c.Update(ctx, updatedA); err != nil {
		t.Fatalf("failed to commit hash-2 on stsA: %v", err)
	}
	updatedA.Status.ObservedGeneration = 3
	updatedA.Status.CurrentRevision = "rev-3"
	updatedA.Status.UpdateRevision = "rev-3"
	if err := c.Status().Update(ctx, updatedA); err != nil {
		t.Fatalf("failed to update stsA status after committing hash-2: %v", err)
	}
	reFetchedA = &appsv1.StatefulSet{}
	if err := c.Get(ctx, client.ObjectKeyFromObject(stsA), reFetchedA); err != nil {
		t.Fatalf("failed to re-fetch stsA at generation 3: %v", err)
	}
	if !isStatefulSetRolloutComplete(reFetchedA) {
		t.Fatalf("expected stsA at generation 3 to be rollout-complete, got gen=%d status=%+v", reFetchedA.Generation, reFetchedA.Status)
	}

	// Expire listCacheTTL: stsA's inFlight entry is now pruned because Generation > prevGeneration AND targetHash matches.
	fakeClock = fakeClock.Add(rc.listCacheTTL + time.Millisecond)
	decBAllowed, err := rc.TryAcquireSlot(ctx, c, cc, stsB, "hash-2", k8s.ManagerNamespaceIsolationShared)
	if err != nil {
		t.Fatalf("unexpected error checking stsB after targetHash committed: %v", err)
	}
	if !decBAllowed.Allowed || !decBAllowed.Claimed || decBAllowed.Reason != rolloutReasonBudgetAvailable {
		t.Fatalf("expected stsB to acquire slot once stsA committed targetHash and became ready, got %+v", decBAllowed)
	}

	// Deleting stsB from the API server prunes its inFlight entry on next refresh.
	if err := c.Delete(ctx, stsB); err != nil {
		t.Fatalf("failed to delete stsB: %v", err)
	}
	fakeClock = fakeClock.Add(rc.listCacheTTL + time.Millisecond)
	decAClear, err := rc.TryAcquireSlot(ctx, c, cc, reFetchedA, "", k8s.ManagerNamespaceIsolationShared)
	if err != nil {
		t.Fatalf("unexpected error after deleting in-flight stsB: %v", err)
	}
	if !decAClear.Allowed || !decAClear.Claimed || decAClear.Reason != rolloutReasonBudgetAvailable {
		t.Fatalf("expected slot to be granted via budget-available after deleted in-flight StatefulSet pruned, got %+v", decAClear)
	}
	rc.Release(client.ObjectKeyFromObject(reFetchedA), decAClear.ClaimID)
}

func TestRolloutCoordinator_StaleCachePreservesNewerInFlightClaim(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	scheme := newRolloutTestScheme(t)

	stsA := makeFakeNamespacedStatefulSet(k8s.CNRMSystemNamespace, "ns-a", "cnrm-controller-manager-a", "hash-1", 1, true)
	stsB := makeFakeNamespacedStatefulSet(k8s.CNRMSystemNamespace, "ns-b", "cnrm-controller-manager-b", "hash-1", 1, true)
	baseClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(stsA, stsB).Build()
	countingClient := &countingListClient{Client: baseClient}

	cc := &corev1beta1.ConfigConnector{
		Spec: corev1beta1.ConfigConnectorSpec{
			Mode: k8s.NamespacedMode,
			Experiments: &corev1beta1.CCExperiments{
				RolloutStrategy: &corev1beta1.RolloutStrategy{
					MaxUnavailable: ptr.To(intstr.FromInt32(1)),
				},
			},
		},
	}

	rc := NewRolloutCoordinator()
	fakeClock := time.Date(2026, 12, 9, 7, 0, 0, 0, time.UTC)
	rc.now = func() time.Time { return fakeClock }

	// 1. Populate cachedList at frozen T0 with only [stsA, stsB] (stsC does not exist yet).
	cccA := &corev1beta1.ConfigConnectorContext{
		ObjectMeta: metav1.ObjectMeta{Namespace: "ns-a", Name: corev1beta1.ConfigConnectorContextAllowedName},
	}
	if gotA, err := rc.FindActiveStatefulSet(ctx, countingClient, k8s.ManagerNamespaceIsolationShared, cccA); err != nil || gotA == nil {
		t.Fatalf("expected FindActiveStatefulSet to populate cache with stsA, got sts=%v err=%v", gotA, err)
	}
	if got := countingClient.listCalls.Load(); got != 1 {
		t.Fatalf("expected 1 List call populating cache, got %d", got)
	}

	// 2. At the EXACT SAME frozen timestamp T0 (proving listSeq immunity to lastListTime == claimedAt),
	// newly created stsC acquires the 1/1 slot via live Get path.
	stsC := makeFakeNamespacedStatefulSet(k8s.CNRMSystemNamespace, "ns-c", "cnrm-controller-manager-c", "hash-1", 1, true)
	if err := baseClient.Create(ctx, stsC); err != nil {
		t.Fatalf("failed to create stsC: %v", err)
	}
	decC, err := rc.TryAcquireSlot(ctx, countingClient, cc, stsC, "hash-2", k8s.ManagerNamespaceIsolationShared)
	if err != nil || !decC.Allowed || !decC.Claimed || decC.ClaimID == 0 {
		t.Fatalf("expected newly created stsC to claim 1/1 slot, got dec=%+v err=%v", decC, err)
	}
	if got := countingClient.listCalls.Load(); got != 1 {
		t.Fatalf("expected cachedList from T0 to be reused while within listCacheTTL, got %d List calls", got)
	}

	// 3. Still at frozen T0, stsB checks budget using the T0 cachedList (which lacks stsC):
	// stsC's inFlight entry MUST NOT be deleted and stsB MUST be deferred.
	decBBlockedSameTick, err := rc.TryAcquireSlot(ctx, countingClient, cc, stsB, "hash-2", k8s.ManagerNamespaceIsolationShared)
	if err != nil {
		t.Fatalf("unexpected error checking stsB on same tick while stsC is in flight: %v", err)
	}
	if decBBlockedSameTick.Allowed || decBBlockedSameTick.Claimed || decBBlockedSameTick.InProgress != 1 || decBBlockedSameTick.MaxUnavailable != 1 || decBBlockedSameTick.Reason != rolloutReasonMaxUnavailableReached {
		t.Fatalf("expected stsB deferred (1/1) at frozen T0 while stsC holds inFlight claim, got %+v", decBBlockedSameTick)
	}
	if got := countingClient.listCalls.Load(); got != 1 {
		t.Errorf("expected stale cachedList to still be in use at frozen T0 (listCalls=%d, want 1)", got)
	}

	// 4. Advance clock by 100ms (still within listCacheTTL): stsC's inFlight entry MUST STILL be preserved.
	fakeClock = fakeClock.Add(100 * time.Millisecond)
	decBBlockedAdvanced, err := rc.TryAcquireSlot(ctx, countingClient, cc, stsB, "hash-2", k8s.ManagerNamespaceIsolationShared)
	if err != nil {
		t.Fatalf("unexpected error checking stsB at T0+100ms while stsC is in flight: %v", err)
	}
	if decBBlockedAdvanced.Allowed || decBBlockedAdvanced.Claimed || decBBlockedAdvanced.InProgress != 1 || decBBlockedAdvanced.MaxUnavailable != 1 || decBBlockedAdvanced.Reason != rolloutReasonMaxUnavailableReached {
		t.Fatalf("expected stsB deferred (1/1) at T0+100ms while stsC holds newer inFlight claim, got %+v", decBBlockedAdvanced)
	}
	if got := countingClient.listCalls.Load(); got != 1 {
		t.Errorf("expected stale cachedList to still be in use at T0+100ms (listCalls=%d, want 1)", got)
	}

	// 5. Once stsC is genuinely deleted and listCacheTTL expires (fresh post-claim List increments listSeq),
	// stsC's inFlight entry IS pruned and stsB acquires the slot.
	if err := baseClient.Delete(ctx, stsC); err != nil {
		t.Fatalf("failed to delete stsC: %v", err)
	}
	fakeClock = fakeClock.Add(rc.listCacheTTL + time.Millisecond)
	decBAllowed, err := rc.TryAcquireSlot(ctx, countingClient, cc, stsB, "hash-2", k8s.ManagerNamespaceIsolationShared)
	if err != nil {
		t.Fatalf("unexpected error checking stsB after stsC deletion and cache refresh: %v", err)
	}
	if !decBAllowed.Allowed || !decBAllowed.Claimed || decBAllowed.Reason != rolloutReasonBudgetAvailable {
		t.Fatalf("expected stsB to acquire slot after fresh List confirmed stsC deleted, got %+v", decBAllowed)
	}
	if got := countingClient.listCalls.Load(); got != 2 {
		t.Errorf("expected 2nd List call after listCacheTTL expiry, got %d", got)
	}
	rc.Release(client.ObjectKeyFromObject(stsB), decBAllowed.ClaimID)

	// 6. Verify same-tick unready (already-unavailable) claim preservation AND immediate same-tick
	// pruning once a post-deletion List runs (even without advancing fakeClock).
	if gotA, err := rc.FindActiveStatefulSet(ctx, countingClient, k8s.ManagerNamespaceIsolationShared, cccA); err != nil || gotA == nil {
		t.Fatalf("expected FindActiveStatefulSet to refresh cache, got sts=%v err=%v", gotA, err)
	}
	seqBeforeUnready := rc.listSeq
	if got := countingClient.listCalls.Load(); got != 3 {
		t.Fatalf("expected 3rd List call after Release cache invalidation, got %d", got)
	}
	stsD := makeFakeNamespacedStatefulSet(k8s.CNRMSystemNamespace, "ns-d", "cnrm-controller-manager-d", "hash-1", 2, false)
	if err := baseClient.Create(ctx, stsD); err != nil {
		t.Fatalf("failed to create stsD: %v", err)
	}
	decD, err := rc.TryAcquireSlot(ctx, countingClient, cc, stsD, "hash-2", k8s.ManagerNamespaceIsolationShared)
	if err != nil || !decD.Allowed || !decD.Claimed || decD.Reason != rolloutReasonAlreadyUnavailable {
		t.Fatalf("expected stsD to claim via already-unavailable path, got dec=%+v err=%v", decD, err)
	}
	decBBlockedByD, err := rc.TryAcquireSlot(ctx, countingClient, cc, stsB, "hash-2", k8s.ManagerNamespaceIsolationShared)
	if err != nil {
		t.Fatalf("unexpected error checking stsB while stsD is in flight: %v", err)
	}
	if decBBlockedByD.Allowed || decBBlockedByD.InProgress != 1 || decBBlockedByD.Reason != rolloutReasonMaxUnavailableReached {
		t.Fatalf("expected stsB deferred while unready stsD holds newer same-tick claim, got %+v", decBBlockedByD)
	}
	if err := baseClient.Delete(ctx, stsD); err != nil {
		t.Fatalf("failed to delete stsD: %v", err)
	}
	rc.invalidateListCacheIfSeq(seqBeforeUnready)
	decBAfterDDeleted, err := rc.TryAcquireSlot(ctx, countingClient, cc, stsB, "hash-2", k8s.ManagerNamespaceIsolationShared)
	if err != nil {
		t.Fatalf("unexpected error checking stsB after same-tick cache invalidation and stsD deletion: %v", err)
	}
	if !decBAfterDDeleted.Allowed || !decBAfterDDeleted.Claimed || decBAfterDDeleted.Reason != rolloutReasonBudgetAvailable {
		t.Fatalf("expected stsB to acquire slot immediately on same-tick fresh List after stsD deleted, got %+v", decBAfterDDeleted)
	}
	if got := countingClient.listCalls.Load(); got != 4 {
		t.Errorf("expected 4th List call after invalidateListCacheIfSeq, got %d", got)
	}
	rc.Release(client.ObjectKeyFromObject(stsB), decBAfterDDeleted.ClaimID)
}

func TestRolloutCoordinator_ScaledToZeroExcludedFromPercentageBudget(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	scheme := newRolloutTestScheme(t)

	var objs []client.Object
	var activeSts []*appsv1.StatefulSet
	// 2 active StatefulSets (replicas=1) + 8 scaled-to-zero StatefulSets (replicas=0).
	for i := 0; i < 2; i++ {
		sts := makeFakeNamespacedStatefulSet(k8s.CNRMSystemNamespace, fmt.Sprintf("active-%d", i), fmt.Sprintf("cnrm-controller-manager-active-%d", i), "hash-1", 1, true)
		objs = append(objs, sts)
		activeSts = append(activeSts, sts)
	}
	for i := 0; i < 8; i++ {
		sts := makeFakeNamespacedStatefulSet(k8s.CNRMSystemNamespace, fmt.Sprintf("zero-%d", i), fmt.Sprintf("cnrm-controller-manager-zero-%d", i), "hash-1", 1, true)
		sts.Spec.Replicas = ptr.To(int32(0))
		objs = append(objs, sts)
	}
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(objs...).Build()

	// 50% of 2 active StatefulSets == 1 (NOT 50% of 10 == 5).
	cc := &corev1beta1.ConfigConnector{
		Spec: corev1beta1.ConfigConnectorSpec{
			Mode: k8s.NamespacedMode,
			Experiments: &corev1beta1.CCExperiments{
				RolloutStrategy: &corev1beta1.RolloutStrategy{
					MaxUnavailable: ptr.To(intstr.FromString("50%")),
				},
			},
		},
	}

	rc := NewRolloutCoordinator()
	dec0, err := rc.TryAcquireSlot(ctx, c, cc, activeSts[0], "hash-2", k8s.ManagerNamespaceIsolationShared)
	if err != nil || !dec0.Allowed || !dec0.Claimed {
		t.Fatalf("expected active-0 to acquire slot, got dec=%+v err=%v", dec0, err)
	}
	if dec0.MaxUnavailable != 1 {
		t.Fatalf("expected MaxUnavailable=1 (50%% of 2 active, excluding 8 scaled-to-zero), got %d", dec0.MaxUnavailable)
	}

	dec1, err := rc.TryAcquireSlot(ctx, c, cc, activeSts[1], "hash-2", k8s.ManagerNamespaceIsolationShared)
	if err != nil {
		t.Fatalf("unexpected error for active-1: %v", err)
	}
	if dec1.Allowed || dec1.InProgress != 1 || dec1.MaxUnavailable != 1 {
		t.Fatalf("expected active-1 to be deferred at 1/1, got %+v", dec1)
	}
	rc.Release(client.ObjectKeyFromObject(activeSts[0]), dec0.ClaimID)
}

func TestRolloutCoordinator_FindActiveStatefulSetAndIsolationCacheKey(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	scheme := newRolloutTestScheme(t)

	sharedA := makeFakeNamespacedStatefulSet(k8s.CNRMSystemNamespace, "ns-a", "cnrm-controller-manager-a", "hash-1", 1, true)
	sharedB := makeFakeNamespacedStatefulSet(k8s.CNRMSystemNamespace, "ns-b", "cnrm-controller-manager-b", "hash-1", 1, true)
	// Two active StatefulSets for ns-dup -> FindActiveStatefulSet must return nil.
	sharedDup1 := makeFakeNamespacedStatefulSet(k8s.CNRMSystemNamespace, "ns-dup", "cnrm-controller-manager-dup-1", "hash-1", 1, true)
	sharedDup2 := makeFakeNamespacedStatefulSet(k8s.CNRMSystemNamespace, "ns-dup", "cnrm-controller-manager-dup-2", "hash-1", 1, true)
	// Dedicated-mode StatefulSet in mgr-c.
	dedicatedC := makeFakeNamespacedStatefulSet("mgr-c", "ns-c", "cnrm-controller-manager-c", "hash-1", 1, true)
	dedicatedD := makeFakeNamespacedStatefulSet("mgr-d", "ns-d", "cnrm-controller-manager-d", "hash-1", 1, true)

	baseClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(sharedA, sharedB, sharedDup1, sharedDup2, dedicatedC, dedicatedD).Build()
	countingClient := &countingListClient{Client: baseClient}

	rc := NewRolloutCoordinator()
	fakeClock := time.Date(2026, 12, 9, 3, 0, 0, 0, time.UTC)
	rc.now = func() time.Time { return fakeClock }

	cccA := &corev1beta1.ConfigConnectorContext{ObjectMeta: metav1.ObjectMeta{Namespace: "ns-a", Name: corev1beta1.ConfigConnectorContextAllowedName}}
	cccB := &corev1beta1.ConfigConnectorContext{ObjectMeta: metav1.ObjectMeta{Namespace: "ns-b", Name: corev1beta1.ConfigConnectorContextAllowedName}}
	cccDup := &corev1beta1.ConfigConnectorContext{ObjectMeta: metav1.ObjectMeta{Namespace: "ns-dup", Name: corev1beta1.ConfigConnectorContextAllowedName}}
	cccMissing := &corev1beta1.ConfigConnectorContext{ObjectMeta: metav1.ObjectMeta{Namespace: "ns-missing", Name: corev1beta1.ConfigConnectorContextAllowedName}}

	gotA, err := rc.FindActiveStatefulSet(ctx, countingClient, k8s.ManagerNamespaceIsolationShared, cccA)
	if err != nil || gotA == nil || gotA.Name != sharedA.Name {
		t.Fatalf("expected sharedA, got sts=%v err=%v", gotA, err)
	}
	// Mutating the returned copy must not corrupt cached snapshot.
	gotA.Spec.Template.Annotations[k8s.CCConfigHashAnnotation] = "mutated-local"

	gotB, err := rc.FindActiveStatefulSet(ctx, countingClient, k8s.ManagerNamespaceIsolationShared, cccB)
	if err != nil || gotB == nil || gotB.Name != sharedB.Name {
		t.Fatalf("expected sharedB, got sts=%v err=%v", gotB, err)
	}
	gotA2, err := rc.FindActiveStatefulSet(ctx, countingClient, k8s.ManagerNamespaceIsolationShared, cccA)
	if err != nil || gotA2 == nil || gotA2.Spec.Template.Annotations[k8s.CCConfigHashAnnotation] != "hash-1" {
		t.Fatalf("expected cached sharedA to remain unmutated (hash-1), got %v err=%v", gotA2, err)
	}
	gotDup, err := rc.FindActiveStatefulSet(ctx, countingClient, k8s.ManagerNamespaceIsolationShared, cccDup)
	if err != nil || gotDup != nil {
		t.Fatalf("expected nil for multi-StatefulSet namespace ns-dup, got %v err=%v", gotDup, err)
	}
	gotMissing, err := rc.FindActiveStatefulSet(ctx, countingClient, k8s.ManagerNamespaceIsolationShared, cccMissing)
	if err != nil || gotMissing != nil {
		t.Fatalf("expected nil for brand-new namespace ns-missing, got %v err=%v", gotMissing, err)
	}
	// All 5 lookups in shared mode within listCacheTTL must have used a single List call!
	if got := countingClient.listCalls.Load(); got != 1 {
		t.Errorf("expected 1 cached List call across 5 shared-mode FindActiveStatefulSet calls, got %d", got)
	}

	// Switching to dedicated isolation mode MUST NOT reuse the shared-mode cached list!
	cccC := &corev1beta1.ConfigConnectorContext{
		ObjectMeta: metav1.ObjectMeta{Namespace: "ns-c", Name: corev1beta1.ConfigConnectorContextAllowedName},
		Spec:       corev1beta1.ConfigConnectorContextSpec{ManagerNamespace: "mgr-c"},
	}
	cccEmptyMgr := &corev1beta1.ConfigConnectorContext{
		ObjectMeta: metav1.ObjectMeta{Namespace: "ns-c", Name: corev1beta1.ConfigConnectorContextAllowedName},
	}
	if sts, err := rc.FindActiveStatefulSet(ctx, countingClient, k8s.ManagerNamespaceIsolationDedicated, cccEmptyMgr); err != nil || sts != nil {
		t.Fatalf("expected nil when dedicated ManagerNamespace is empty, got sts=%v err=%v", sts, err)
	}
	gotC, err := rc.FindActiveStatefulSet(ctx, countingClient, k8s.ManagerNamespaceIsolationDedicated, cccC)
	if err != nil || gotC == nil || gotC.Namespace != "mgr-c" || gotC.Name != dedicatedC.Name {
		t.Fatalf("expected dedicatedC in mgr-c, got sts=%v err=%v", gotC, err)
	}
	if got := countingClient.listCalls.Load(); got != 2 {
		t.Errorf("expected 2nd List call when switching isolation mode, got %d", got)
	}

	// Dedicated-mode TryAcquireSlot respects budget across separate manager namespaces.
	cc := &corev1beta1.ConfigConnector{
		Spec: corev1beta1.ConfigConnectorSpec{
			Mode: k8s.NamespacedMode,
			Experiments: &corev1beta1.CCExperiments{
				RolloutStrategy: &corev1beta1.RolloutStrategy{
					MaxUnavailable: ptr.To(intstr.FromInt32(1)),
				},
			},
		},
	}
	decC, err := rc.TryAcquireSlot(ctx, countingClient, cc, gotC, "hash-2", k8s.ManagerNamespaceIsolationDedicated)
	if err != nil || !decC.Allowed || !decC.Claimed {
		t.Fatalf("expected dedicatedC to acquire slot, got dec=%+v err=%v", decC, err)
	}
	decD, err := rc.TryAcquireSlot(ctx, countingClient, cc, dedicatedD, "hash-2", k8s.ManagerNamespaceIsolationDedicated)
	if err != nil || decD.Allowed {
		t.Fatalf("expected dedicatedD to be deferred while dedicatedC holds 1/1 slot, got dec=%+v err=%v", decD, err)
	}
	rc.Release(client.ObjectKeyFromObject(gotC), decC.ClaimID)
}

func TestRolloutCoordinator_DeferredEventDeduplication(t *testing.T) {
	t.Parallel()
	rc := NewRolloutCoordinator()
	fakeClock := time.Date(2026, 12, 9, 4, 0, 0, 0, time.UTC)
	rc.now = func() time.Time { return fakeClock }
	cccKey := types.NamespacedName{Namespace: "ns-a", Name: corev1beta1.ConfigConnectorContextAllowedName}

	// First deferral emits immediately.
	if !rc.ShouldEmitDeferredEvent(cccKey, "hash-2") {
		t.Fatalf("expected first deferral for (ns-a, hash-2) to emit event")
	}
	// Repeated deferrals within 60s window are suppressed.
	fakeClock = fakeClock.Add(15 * time.Second)
	if rc.ShouldEmitDeferredEvent(cccKey, "hash-2") {
		t.Fatalf("expected repeated deferral within 60s window to be deduplicated")
	}
	fakeClock = fakeClock.Add(44 * time.Second) // total 59s
	if rc.ShouldEmitDeferredEvent(cccKey, "hash-2") {
		t.Fatalf("expected deferral at 59s to still be deduplicated")
	}
	// At 60s, emit again.
	fakeClock = fakeClock.Add(1 * time.Second) // total 60s
	if !rc.ShouldEmitDeferredEvent(cccKey, "hash-2") {
		t.Fatalf("expected deferral at 60s boundary to emit event")
	}
	// Switching to a new targetHash emits immediately even within 60s.
	fakeClock = fakeClock.Add(5 * time.Second)
	if !rc.ShouldEmitDeferredEvent(cccKey, "hash-3") {
		t.Fatalf("expected new targetHash to emit immediately")
	}
	// Clearing tracking resets deduplication so the same hash emits immediately if deferred again.
	rc.ClearDeferredEvent(cccKey)
	if !rc.ShouldEmitDeferredEvent(cccKey, "hash-3") {
		t.Fatalf("expected immediate emission after ClearDeferredEvent")
	}
}

func TestRolloutCoordinator_EdgeCasesAndRaceStress(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	scheme := newRolloutTestScheme(t)

	stsA := makeFakeNamespacedStatefulSet(k8s.CNRMSystemNamespace, "ns-a", "cnrm-controller-manager-a", "hash-1", 1, false) // live-unready
	stsB := makeFakeNamespacedStatefulSet(k8s.CNRMSystemNamespace, "ns-b", "cnrm-controller-manager-b", "hash-1", 1, true)
	stsC := makeFakeNamespacedStatefulSet(k8s.CNRMSystemNamespace, "ns-c", "cnrm-controller-manager-c", "hash-1", 1, true)
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(stsA, stsB, stsC).Build()

	rc := NewRolloutCoordinator()

	// 1. Invalid maxUnavailable returns upfront error.
	badCC := &corev1beta1.ConfigConnector{
		Spec: corev1beta1.ConfigConnectorSpec{
			Experiments: &corev1beta1.CCExperiments{
				RolloutStrategy: &corev1beta1.RolloutStrategy{
					MaxUnavailable: ptr.To(intstr.FromString("0%")),
				},
			},
		},
	}
	if _, err := rc.TryAcquireSlot(ctx, c, badCC, stsB, "hash-2", k8s.ManagerNamespaceIsolationShared); err == nil {
		t.Fatalf("expected upfront error for invalid maxUnavailable")
	}

	// 2. Deduplication when a StatefulSet (stsA) is BOTH live-unready AND in inFlight:
	// with maxUnavailable=2, stsA must be counted ONCE so stsB can still acquire the 2nd slot.
	cc2 := &corev1beta1.ConfigConnector{
		Spec: corev1beta1.ConfigConnectorSpec{
			Experiments: &corev1beta1.CCExperiments{
				RolloutStrategy: &corev1beta1.RolloutStrategy{
					MaxUnavailable: ptr.To(intstr.FromInt32(2)),
				},
			},
		},
	}
	decA, err := rc.TryAcquireSlot(ctx, c, cc2, stsA, "hash-2", k8s.ManagerNamespaceIsolationShared)
	if err != nil || !decA.Allowed || !decA.Claimed {
		t.Fatalf("expected live-unready stsA recovery claim to succeed, got dec=%+v err=%v", decA, err)
	}
	decB, err := rc.TryAcquireSlot(ctx, c, cc2, stsB, "hash-2", k8s.ManagerNamespaceIsolationShared)
	if err != nil || !decB.Allowed || !decB.Claimed || decB.InProgress != 1 || decB.MaxUnavailable != 2 {
		t.Fatalf("expected stsA counted once (InProgress=1/2) so stsB is allowed, got dec=%+v err=%v", decB, err)
	}
	// Now both stsA and stsB are unavailable/in-flight (2/2) -> stsC must be blocked.
	decC, err := rc.TryAcquireSlot(ctx, c, cc2, stsC, "hash-2", k8s.ManagerNamespaceIsolationShared)
	if err != nil || decC.Allowed || decC.InProgress != 2 {
		t.Fatalf("expected stsC blocked at 2/2, got dec=%+v err=%v", decC, err)
	}
	rc.Release(client.ObjectKeyFromObject(stsA), decA.ClaimID)
	rc.Release(client.ObjectKeyFromObject(stsB), decB.ClaimID)

	// 3. List error propagation.
	errClient := &errorListClient{Client: c, err: errors.New("apiserver unavailable")}
	rcErr := NewRolloutCoordinator()
	if _, err := rcErr.TryAcquireSlot(ctx, errClient, cc2, stsB, "hash-2", k8s.ManagerNamespaceIsolationShared); err == nil || !strings.Contains(err.Error(), "apiserver unavailable") {
		t.Fatalf("expected List error propagation, got %v", err)
	}
	if _, err := rcErr.FindActiveStatefulSet(ctx, errClient, k8s.ManagerNamespaceIsolationShared, &corev1beta1.ConfigConnectorContext{ObjectMeta: metav1.ObjectMeta{Namespace: "ns-b"}}); err == nil {
		t.Fatalf("expected FindActiveStatefulSet to propagate List error")
	}

	// 4. Interleaved TryAcquireSlot + Release + FindActiveStatefulSet + ShouldEmitDeferredEvent race stress.
	stressObjs := make([]client.Object, 0, 8)
	stressSts := make([]*appsv1.StatefulSet, 0, 8)
	for i := 0; i < 8; i++ {
		s := makeFakeNamespacedStatefulSet(k8s.CNRMSystemNamespace, fmt.Sprintf("stress-%d", i), fmt.Sprintf("cnrm-controller-manager-s-%d", i), "hash-1", 1, true)
		stressObjs = append(stressObjs, s)
		stressSts = append(stressSts, s)
	}
	stressClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(stressObjs...).Build()
	stressRC := NewRolloutCoordinator()
	stressRC.listCacheTTL = 5 * time.Millisecond

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		i := i
		wg.Add(1)
		go func() {
			defer wg.Done()
			ccc := &corev1beta1.ConfigConnectorContext{
				ObjectMeta: metav1.ObjectMeta{
					Namespace: fmt.Sprintf("stress-%d", i),
					Name:      corev1beta1.ConfigConnectorContextAllowedName,
				},
			}
			cccKey := client.ObjectKeyFromObject(ccc)
			for iter := 0; iter < 25; iter++ {
				_, _ = stressRC.FindActiveStatefulSet(ctx, stressClient, k8s.ManagerNamespaceIsolationShared, ccc)
				dec, err := stressRC.TryAcquireSlot(ctx, stressClient, cc2, stressSts[i], "hash-2", k8s.ManagerNamespaceIsolationShared)
				if err != nil {
					t.Errorf("stress TryAcquireSlot error: %v", err)
					return
				}
				if dec.Allowed && dec.Claimed {
					stressRC.ClearDeferredEvent(cccKey)
					// Wrong claimID release should never disrupt active holders.
					stressRC.Release(client.ObjectKeyFromObject(stressSts[i]), dec.ClaimID+100000)
					stressRC.Release(client.ObjectKeyFromObject(stressSts[i]), dec.ClaimID)
				} else {
					_ = stressRC.ShouldEmitDeferredEvent(cccKey, "hash-2")
				}
			}
		}()
	}
	wg.Wait()
}

func TestEvaluateGlobalConfigRollout_GuardsAndBypasses(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	scheme := newRolloutTestScheme(t)

	stsA := makeFakeNamespacedStatefulSet(k8s.CNRMSystemNamespace, "ns-a", "cnrm-controller-manager-a", "hash-old", 1, true)
	stsB := makeFakeNamespacedStatefulSet(k8s.CNRMSystemNamespace, "ns-b", "cnrm-controller-manager-b", "hash-old", 1, true)
	cc := &corev1beta1.ConfigConnector{
		ObjectMeta: metav1.ObjectMeta{Name: corev1beta1.ConfigConnectorAllowedName},
		Spec: corev1beta1.ConfigConnectorSpec{
			Mode: k8s.NamespacedMode,
			Experiments: &corev1beta1.CCExperiments{
				RolloutStrategy: &corev1beta1.RolloutStrategy{
					MaxUnavailable: ptr.To(intstr.FromInt32(1)),
				},
				ResourceSettings: &corev1beta1.ResourceSettings{
					Mode: corev1beta1.ResourceSettingsModeInclude,
					Resources: []corev1beta1.ResourceFilter{
						{Group: ptr.To("storage.cnrm.cloud.google.com"), Kind: ptr.To("StorageBucket")},
					},
				},
			},
		},
	}

	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(cc, stsA, stsB).Build()
	rec := record.NewFakeRecorder(20)
	rc := NewRolloutCoordinator()
	fakeClock := time.Date(2026, 12, 9, 5, 0, 0, 0, time.UTC)
	rc.now = func() time.Time { return fakeClock }

	r := &Reconciler{
		client:                    c,
		recorder:                  rec,
		log:                       logr.Discard(),
		managerNamespaceIsolation: k8s.ManagerNamespaceIsolationShared,
		rolloutCoordinator:        rc,
	}

	validCCCA := &corev1beta1.ConfigConnectorContext{
		ObjectMeta: metav1.ObjectMeta{Namespace: "ns-a", Name: corev1beta1.ConfigConnectorContextAllowedName},
	}
	validCCCB := &corev1beta1.ConfigConnectorContext{
		ObjectMeta: metav1.ObjectMeta{Namespace: "ns-b", Name: corev1beta1.ConfigConnectorContextAllowedName},
	}

	// 1. Legitimate CCC in ns-a acquires the single slot.
	leaseA := &reconcileRolloutLease{}
	if err := r.evaluateGlobalConfigRollout(ctx, validCCCA, leaseA); err != nil {
		t.Fatalf("evaluateGlobalConfigRollout(validCCCA) failed: %v", err)
	}
	if !leaseA.allowed || !leaseA.claimed || leaseA.claimID == 0 {
		t.Fatalf("expected validCCCA to claim slot, got %+v", leaseA)
	}

	// 2. MF-1: Invalidly named CCC in ns-a MUST NOT hijack or claim/release validCCCA's slot!
	invalidCCC := &corev1beta1.ConfigConnectorContext{
		ObjectMeta: metav1.ObjectMeta{Namespace: "ns-a", Name: "misnamed-context"},
	}
	leaseInvalid := &reconcileRolloutLease{}
	if err := r.evaluateGlobalConfigRollout(ctx, invalidCCC, leaseInvalid); err != nil {
		t.Fatalf("evaluateGlobalConfigRollout(invalidCCC) failed: %v", err)
	}
	if leaseInvalid.allowed || leaseInvalid.claimed || leaseInvalid.deferred {
		t.Fatalf("expected invalidly named CCC to bypass rollout gate completely, got %+v", leaseInvalid)
	}

	// 3. MF-1: Shared-mode CCC with non-empty spec.managerNamespace bypasses rollout evaluation.
	badMgrNSCCC := validCCCB.DeepCopy()
	badMgrNSCCC.Spec.ManagerNamespace = "illegal-in-shared-mode"
	leaseBadMgr := &reconcileRolloutLease{}
	if err := r.evaluateGlobalConfigRollout(ctx, badMgrNSCCC, leaseBadMgr); err != nil {
		t.Fatalf("evaluateGlobalConfigRollout(badMgrNSCCC) failed: %v", err)
	}
	if leaseBadMgr.allowed || leaseBadMgr.claimed || leaseBadMgr.deferred {
		t.Fatalf("expected shared-mode CCC with ManagerNamespace to bypass rollout gate, got %+v", leaseBadMgr)
	}

	// 4. MF-4: validCCCB is deferred, emits exactly 1 RolloutDeferred Normal event, and deduplicates subsequent ticks within 60s.
	leaseB1 := &reconcileRolloutLease{}
	if err := r.evaluateGlobalConfigRollout(ctx, validCCCB, leaseB1); err != nil {
		t.Fatalf("evaluateGlobalConfigRollout(validCCCB #1) failed: %v", err)
	}
	if !leaseB1.deferred {
		t.Fatalf("expected validCCCB to be deferred while validCCCA holds slot, got %+v", leaseB1)
	}
	select {
	case ev := <-rec.Events:
		if !strings.Contains(ev, "Normal "+k8s.RolloutDeferred) {
			t.Errorf("expected Normal %s event, got %q", k8s.RolloutDeferred, ev)
		}
	default:
		t.Fatalf("expected RolloutDeferred event on first deferral")
	}

	// Second deferred tick 10s later -> NO duplicate event.
	fakeClock = fakeClock.Add(10 * time.Second)
	leaseB2 := &reconcileRolloutLease{}
	if err := r.evaluateGlobalConfigRollout(ctx, validCCCB, leaseB2); err != nil {
		t.Fatalf("evaluateGlobalConfigRollout(validCCCB #2) failed: %v", err)
	}
	if !leaseB2.deferred {
		t.Fatalf("expected validCCCB #2 to remain deferred")
	}
	select {
	case ev := <-rec.Events:
		t.Errorf("expected duplicate RolloutDeferred event to be suppressed within 60s, got %q", ev)
	default:
	}

	// 5. Mode conflict CCC bypasses rollout gating so normal reconciliation surfaces the error immediately.
	conflictCCC := validCCCB.DeepCopy()
	conflictCCC.Spec.Experiments = &corev1beta1.Experiments{
		ResourceSettings: &corev1beta1.ResourceSettings{
			Mode: corev1beta1.ResourceSettingsModeExclude,
		},
	}
	leaseConflict := &reconcileRolloutLease{}
	if err := r.evaluateGlobalConfigRollout(ctx, conflictCCC, leaseConflict); err != nil {
		t.Fatalf("evaluateGlobalConfigRollout(conflictCCC) failed: %v", err)
	}
	if leaseConflict.deferred || leaseConflict.claimed {
		t.Fatalf("expected mode-conflict CCC to bypass rollout gate, got %+v", leaseConflict)
	}

	// 6. Deleting CCC bypasses rollout gating and clears deferred event tracking.
	now := metav1.Now()
	deletingCCC := validCCCB.DeepCopy()
	deletingCCC.DeletionTimestamp = &now
	leaseDeletingCCC := &reconcileRolloutLease{}
	if err := r.evaluateGlobalConfigRollout(ctx, deletingCCC, leaseDeletingCCC); err != nil {
		t.Fatalf("evaluateGlobalConfigRollout(deletingCCC) failed: %v", err)
	}
	if leaseDeletingCCC.deferred || leaseDeletingCCC.claimed {
		t.Fatalf("expected deleting CCC to bypass rollout gate, got %+v", leaseDeletingCCC)
	}

	// 7. Cluster-mode CC bypasses rollout gating.
	ccCluster := cc.DeepCopy()
	ccCluster.Spec.Mode = k8s.ClusterMode
	if err := c.Update(ctx, ccCluster); err != nil {
		t.Fatalf("failed to switch CC to cluster mode: %v", err)
	}
	leaseCluster := &reconcileRolloutLease{}
	if err := r.evaluateGlobalConfigRollout(ctx, validCCCB, leaseCluster); err != nil {
		t.Fatalf("evaluateGlobalConfigRollout(clusterMode) failed: %v", err)
	}
	if leaseCluster.deferred || leaseCluster.claimed {
		t.Fatalf("expected cluster-mode CC to bypass rollout gate, got %+v", leaseCluster)
	}

	// 8. Deleting CC bypasses rollout gating.
	ccDeleting := &corev1beta1.ConfigConnector{}
	if err := c.Get(ctx, client.ObjectKeyFromObject(cc), ccDeleting); err != nil {
		t.Fatalf("failed to get CC before marking deleting: %v", err)
	}
	ccDeleting.Spec.Mode = k8s.NamespacedMode
	ccDeleting.Finalizers = []string{"test/finalizer"}
	if err := c.Update(ctx, ccDeleting); err != nil {
		t.Fatalf("failed to switch CC to namespaced mode with finalizer: %v", err)
	}
	if err := c.Delete(ctx, ccDeleting); err != nil {
		t.Fatalf("failed to mark CC deleting: %v", err)
	}
	ccDeletingCheck := &corev1beta1.ConfigConnector{}
	if err := c.Get(ctx, client.ObjectKeyFromObject(cc), ccDeletingCheck); err != nil {
		t.Fatalf("failed to re-fetch deleting CC: %v", err)
	}
	if ccDeletingCheck.GetDeletionTimestamp().IsZero() || ccDeletingCheck.GetMode() != k8s.NamespacedMode {
		t.Fatalf("expected deleting CC in namespaced mode, got mode=%q deletionTimestamp=%v", ccDeletingCheck.GetMode(), ccDeletingCheck.GetDeletionTimestamp())
	}
	leaseDeletingCC := &reconcileRolloutLease{}
	if err := r.evaluateGlobalConfigRollout(ctx, validCCCB, leaseDeletingCC); err != nil {
		t.Fatalf("evaluateGlobalConfigRollout(deletingCC) failed: %v", err)
	}
	if leaseDeletingCC.deferred || leaseDeletingCC.claimed {
		t.Fatalf("expected deleting CC to bypass rollout gate, got %+v", leaseDeletingCC)
	}

	// 9. CC not found bypasses rollout gating.
	ccNoFinalizer := ccDeletingCheck.DeepCopy()
	ccNoFinalizer.Finalizers = nil
	if err := c.Update(ctx, ccNoFinalizer); err != nil {
		t.Fatalf("failed to clear CC finalizers: %v", err)
	}
	if err := c.Get(ctx, client.ObjectKeyFromObject(cc), &corev1beta1.ConfigConnector{}); !apierrors.IsNotFound(err) {
		t.Fatalf("expected CC to be deleted after clearing finalizers, got err=%v", err)
	}
	leaseNoCC := &reconcileRolloutLease{}
	if err := r.evaluateGlobalConfigRollout(ctx, validCCCB, leaseNoCC); err != nil {
		t.Fatalf("evaluateGlobalConfigRollout(ccNotFound) failed: %v", err)
	}
	if leaseNoCC.deferred || leaseNoCC.claimed {
		t.Fatalf("expected missing CC to bypass rollout gate, got %+v", leaseNoCC)
	}

	rc.Release(leaseA.stsKey, leaseA.claimID)
}

func TestEvaluateGlobalConfigRollout_StaleCacheCannotBypassBudget(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	scheme := newRolloutTestScheme(t)

	newCC := func() *corev1beta1.ConfigConnector {
		return &corev1beta1.ConfigConnector{
			ObjectMeta: metav1.ObjectMeta{Name: corev1beta1.ConfigConnectorAllowedName},
			Spec: corev1beta1.ConfigConnectorSpec{
				Mode: k8s.NamespacedMode,
				Experiments: &corev1beta1.CCExperiments{
					RolloutStrategy: &corev1beta1.RolloutStrategy{
						MaxUnavailable: ptr.To(intstr.FromInt32(1)),
					},
					ResourceSettings: &corev1beta1.ResourceSettings{
						Mode: corev1beta1.ResourceSettingsModeInclude,
						Resources: []corev1beta1.ResourceFilter{
							{Group: ptr.To("storage.cnrm.cloud.google.com"), Kind: ptr.To("StorageBucket")},
						},
					},
				},
			},
		}
	}

	cccA := &corev1beta1.ConfigConnectorContext{
		ObjectMeta: metav1.ObjectMeta{Namespace: "ns-a", Name: corev1beta1.ConfigConnectorContextAllowedName},
	}
	cccB := &corev1beta1.ConfigConnectorContext{
		ObjectMeta: metav1.ObjectMeta{Namespace: "ns-b", Name: corev1beta1.ConfigConnectorContextAllowedName},
	}

	markReady := func(t *testing.T, c client.Client, key types.NamespacedName, scaleToOne bool) {
		t.Helper()
		latest := &appsv1.StatefulSet{}
		if err := c.Get(ctx, key, latest); err != nil {
			t.Fatalf("failed to get StatefulSet %v: %v", key, err)
		}
		if scaleToOne {
			latest.Spec.Replicas = ptr.To(int32(1))
			if err := c.Update(ctx, latest); err != nil {
				t.Fatalf("failed to scale StatefulSet %v to 1: %v", key, err)
			}
		}
		rev := fmt.Sprintf("rev-%d", latest.Generation)
		latest.Status = appsv1.StatefulSetStatus{
			ObservedGeneration: latest.Generation,
			Replicas:           1,
			UpdatedReplicas:    1,
			ReadyReplicas:      1,
			AvailableReplicas:  1,
			CurrentRevision:    rev,
			UpdateRevision:     rev,
		}
		if err := c.Status().Update(ctx, latest); err != nil {
			t.Fatalf("failed to mark StatefulSet %v ready: %v", key, err)
		}
		check := &appsv1.StatefulSet{}
		if err := c.Get(ctx, key, check); err != nil {
			t.Fatalf("failed to re-fetch StatefulSet %v: %v", key, err)
		}
		if desiredStatefulSetReplicas(check) != 1 || !isStatefulSetRolloutComplete(check) {
			t.Fatalf("expected StatefulSet %v to be active and ready, got replicas=%d status=%+v", key, desiredStatefulSetReplicas(check), check.Status)
		}
	}

	t.Run("stale_unready_snapshot_enforces_maxUnavailable", func(t *testing.T) {
		stsA := makeFakeNamespacedStatefulSet(k8s.CNRMSystemNamespace, "ns-a", "cnrm-controller-manager-a", "hash-old", 1, false)
		stsB := makeFakeNamespacedStatefulSet(k8s.CNRMSystemNamespace, "ns-b", "cnrm-controller-manager-b", "hash-old", 1, false)
		baseClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(newCC(), stsA, stsB).Build()
		countingClient := &countingListClient{Client: baseClient}
		rec := record.NewFakeRecorder(10)
		rc := NewRolloutCoordinator()
		fakeClock := time.Date(2026, 12, 9, 6, 0, 0, 0, time.UTC)
		rc.now = func() time.Time { return fakeClock }

		r := &Reconciler{
			client:                    countingClient,
			recorder:                  rec,
			log:                       logr.Discard(),
			managerNamespaceIsolation: k8s.ManagerNamespaceIsolationShared,
			rolloutCoordinator:        rc,
		}

		// Populate cachedList while both StatefulSets are still unready.
		cachedA, err := rc.FindActiveStatefulSet(ctx, countingClient, k8s.ManagerNamespaceIsolationShared, cccA)
		if err != nil || cachedA == nil || isStatefulSetRolloutComplete(cachedA) {
			t.Fatalf("expected cached unready stsA, got sts=%v err=%v", cachedA, err)
		}
		if got := countingClient.listCalls.Load(); got != 1 {
			t.Fatalf("expected 1 List call populating cache, got %d", got)
		}

		// Both StatefulSets become Ready live within listCacheTTL.
		markReady(t, baseClient, client.ObjectKeyFromObject(stsA), false)
		markReady(t, baseClient, client.ObjectKeyFromObject(stsB), false)
		fakeClock = fakeClock.Add(100 * time.Millisecond)

		leaseA := &reconcileRolloutLease{}
		if err := r.evaluateGlobalConfigRollout(ctx, cccA, leaseA); err != nil {
			t.Fatalf("evaluateGlobalConfigRollout(cccA) failed: %v", err)
		}
		if !leaseA.allowed || !leaseA.claimed || leaseA.deferred {
			t.Fatalf("expected cccA to claim the single rollout slot after live readiness refresh, got %+v", leaseA)
		}
		if got := countingClient.stsGetCalls.Load(); got != 1 {
			t.Errorf("expected 1 live StatefulSet Get call for stale unready cccA, got %d", got)
		}
		if got := countingClient.listCalls.Load(); got != 2 {
			t.Errorf("expected exactly 1 cache-invalidated refresh List call (total=2), got %d", got)
		}

		leaseB := &reconcileRolloutLease{}
		if err := r.evaluateGlobalConfigRollout(ctx, cccB, leaseB); err != nil {
			t.Fatalf("evaluateGlobalConfigRollout(cccB) failed: %v", err)
		}
		if leaseB.allowed || leaseB.claimed || !leaseB.deferred {
			t.Fatalf("expected cccB to be deferred under maxUnavailable=1 despite stale unready cache, got %+v", leaseB)
		}
		// After cccA invalidated the stale snapshot, cccB sees fresh Ready stsB with 0 live Gets and 0 extra Lists.
		if got := countingClient.stsGetCalls.Load(); got != 1 {
			t.Errorf("expected 0 additional StatefulSet Get calls for cccB after refresh, got total %d", got)
		}
		if got := countingClient.listCalls.Load(); got != 2 {
			t.Errorf("expected 0 additional List calls for cccB after refresh, got total %d", got)
		}
		select {
		case ev := <-rec.Events:
			if !strings.Contains(ev, "Normal "+k8s.RolloutDeferred) {
				t.Errorf("expected Normal %s event for deferred cccB, got %q", k8s.RolloutDeferred, ev)
			}
		default:
			t.Errorf("expected RolloutDeferred event for deferred cccB")
		}
		rc.Release(leaseA.stsKey, leaseA.claimID)
	})

	t.Run("stale_scaled_to_zero_snapshot_enforces_maxUnavailable", func(t *testing.T) {
		stsA := makeFakeNamespacedStatefulSet(k8s.CNRMSystemNamespace, "ns-a", "cnrm-controller-manager-a", "hash-old", 1, true)
		stsA.Spec.Replicas = ptr.To(int32(0))
		stsA.Status = appsv1.StatefulSetStatus{ObservedGeneration: 1}
		stsB := makeFakeNamespacedStatefulSet(k8s.CNRMSystemNamespace, "ns-b", "cnrm-controller-manager-b", "hash-old", 1, true)
		stsB.Spec.Replicas = ptr.To(int32(0))
		stsB.Status = appsv1.StatefulSetStatus{ObservedGeneration: 1}
		baseClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(newCC(), stsA, stsB).Build()
		countingClient := &countingListClient{Client: baseClient}
		rec := record.NewFakeRecorder(10)
		rc := NewRolloutCoordinator()
		fakeClock := time.Date(2026, 12, 9, 6, 5, 0, 0, time.UTC)
		rc.now = func() time.Time { return fakeClock }

		r := &Reconciler{
			client:                    countingClient,
			recorder:                  rec,
			log:                       logr.Discard(),
			managerNamespaceIsolation: k8s.ManagerNamespaceIsolationShared,
			rolloutCoordinator:        rc,
		}

		// Populate cachedList while both StatefulSets are scaled to 0.
		cachedA, err := rc.FindActiveStatefulSet(ctx, countingClient, k8s.ManagerNamespaceIsolationShared, cccA)
		if err != nil || cachedA == nil || desiredStatefulSetReplicas(cachedA) != 0 {
			t.Fatalf("expected cached scaled-to-zero stsA, got sts=%v err=%v", cachedA, err)
		}

		// Scale both StatefulSets up to 1 and mark Ready within listCacheTTL.
		markReady(t, baseClient, client.ObjectKeyFromObject(stsA), true)
		markReady(t, baseClient, client.ObjectKeyFromObject(stsB), true)
		fakeClock = fakeClock.Add(100 * time.Millisecond)

		leaseA := &reconcileRolloutLease{}
		if err := r.evaluateGlobalConfigRollout(ctx, cccA, leaseA); err != nil {
			t.Fatalf("evaluateGlobalConfigRollout(cccA) failed: %v", err)
		}
		if !leaseA.allowed || !leaseA.claimed || leaseA.deferred {
			t.Fatalf("expected cccA to claim 1/1 rollout slot (not bypass via scaled-to-zero), got %+v", leaseA)
		}

		leaseB := &reconcileRolloutLease{}
		if err := r.evaluateGlobalConfigRollout(ctx, cccB, leaseB); err != nil {
			t.Fatalf("evaluateGlobalConfigRollout(cccB) failed: %v", err)
		}
		if leaseB.allowed || leaseB.claimed || !leaseB.deferred {
			t.Fatalf("expected cccB to be deferred under maxUnavailable=1 despite stale scaled-to-zero cache, got %+v", leaseB)
		}
		rc.Release(leaseA.stsKey, leaseA.claimID)
	})

	t.Run("stale_unready_snapshot_live_converged_skips_claim", func(t *testing.T) {
		cc := newCC()
		targetHash := controllers.ComputeCCConfigHash(cc)
		stsA := makeFakeNamespacedStatefulSet(k8s.CNRMSystemNamespace, "ns-a", "cnrm-controller-manager-a", "hash-old", 1, false)
		baseClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(cc, stsA).Build()
		countingClient := &countingListClient{Client: baseClient}
		rc := NewRolloutCoordinator()
		fakeClock := time.Date(2026, 12, 9, 6, 10, 0, 0, time.UTC)
		rc.now = func() time.Time { return fakeClock }

		r := &Reconciler{
			client:                    countingClient,
			recorder:                  record.NewFakeRecorder(10),
			log:                       logr.Discard(),
			managerNamespaceIsolation: k8s.ManagerNamespaceIsolationShared,
			rolloutCoordinator:        rc,
		}

		if _, err := rc.FindActiveStatefulSet(ctx, countingClient, k8s.ManagerNamespaceIsolationShared, cccA); err != nil {
			t.Fatalf("FindActiveStatefulSet failed: %v", err)
		}
		if !rc.ShouldEmitDeferredEvent(client.ObjectKeyFromObject(cccA), targetHash) {
			t.Fatalf("expected initial deferred event emission to return true")
		}
		// Update live stsA to targetHash and Ready within listCacheTTL.
		latest := &appsv1.StatefulSet{}
		if err := baseClient.Get(ctx, client.ObjectKeyFromObject(stsA), latest); err != nil {
			t.Fatalf("failed to get stsA: %v", err)
		}
		latest.Generation = 2
		latest.Spec.Template.Annotations[k8s.CCConfigHashAnnotation] = targetHash
		if err := baseClient.Update(ctx, latest); err != nil {
			t.Fatalf("failed to update stsA hash: %v", err)
		}
		markReady(t, baseClient, client.ObjectKeyFromObject(stsA), false)
		fakeClock = fakeClock.Add(100 * time.Millisecond)

		leaseA := &reconcileRolloutLease{}
		if err := r.evaluateGlobalConfigRollout(ctx, cccA, leaseA); err != nil {
			t.Fatalf("evaluateGlobalConfigRollout(cccA) failed: %v", err)
		}
		if leaseA.allowed || leaseA.claimed || leaseA.deferred {
			t.Fatalf("expected live-converged stsA not to claim or defer a slot, got %+v", leaseA)
		}
		if !rc.ShouldEmitDeferredEvent(client.ObjectKeyFromObject(cccA), targetHash) {
			t.Errorf("expected deferred event record cleared on live convergence")
		}
		// Stale cache must have been invalidated when live stsA became Ready.
		refreshedA, err := rc.FindActiveStatefulSet(ctx, countingClient, k8s.ManagerNamespaceIsolationShared, cccA)
		if err != nil || refreshedA == nil || !isStatefulSetRolloutComplete(refreshedA) {
			t.Fatalf("expected cache refresh to return live ready stsA, got sts=%v err=%v", refreshedA, err)
		}
		if got := countingClient.listCalls.Load(); got != 2 {
			t.Errorf("expected cache invalidation to trigger fresh List (listCalls=%d, want 2)", got)
		}
	})

	t.Run("stale_unready_snapshot_live_deleted_skips_claim", func(t *testing.T) {
		cc := newCC()
		targetHash := controllers.ComputeCCConfigHash(cc)
		stsA := makeFakeNamespacedStatefulSet(k8s.CNRMSystemNamespace, "ns-a", "cnrm-controller-manager-a", "hash-old", 1, false)
		baseClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(cc, stsA).Build()
		countingClient := &countingListClient{Client: baseClient}
		rc := NewRolloutCoordinator()
		fakeClock := time.Date(2026, 12, 9, 6, 12, 0, 0, time.UTC)
		rc.now = func() time.Time { return fakeClock }

		r := &Reconciler{
			client:                    countingClient,
			recorder:                  record.NewFakeRecorder(10),
			log:                       logr.Discard(),
			managerNamespaceIsolation: k8s.ManagerNamespaceIsolationShared,
			rolloutCoordinator:        rc,
		}

		if _, err := rc.FindActiveStatefulSet(ctx, countingClient, k8s.ManagerNamespaceIsolationShared, cccA); err != nil {
			t.Fatalf("FindActiveStatefulSet failed: %v", err)
		}
		if !rc.ShouldEmitDeferredEvent(client.ObjectKeyFromObject(cccA), targetHash) {
			t.Fatalf("expected initial deferred event emission to return true")
		}
		if err := baseClient.Delete(ctx, stsA); err != nil {
			t.Fatalf("failed to delete stsA: %v", err)
		}
		fakeClock = fakeClock.Add(100 * time.Millisecond)

		leaseA := &reconcileRolloutLease{}
		if err := r.evaluateGlobalConfigRollout(ctx, cccA, leaseA); err != nil {
			t.Fatalf("evaluateGlobalConfigRollout(cccA) failed on deleted stsA: %v", err)
		}
		if leaseA.allowed || leaseA.claimed || leaseA.deferred {
			t.Fatalf("expected deleted stsA not to claim or defer a slot, got %+v", leaseA)
		}
		if !rc.ShouldEmitDeferredEvent(client.ObjectKeyFromObject(cccA), targetHash) {
			t.Errorf("expected deferred event record cleared when stsA is NotFound")
		}
		refreshedA, err := rc.FindActiveStatefulSet(ctx, countingClient, k8s.ManagerNamespaceIsolationShared, cccA)
		if err != nil || refreshedA != nil {
			t.Fatalf("expected cache refresh to see nil for deleted stsA, got sts=%v err=%v", refreshedA, err)
		}
		if got := countingClient.listCalls.Load(); got != 2 {
			t.Errorf("expected cache invalidation on NotFound to trigger fresh List (listCalls=%d, want 2)", got)
		}
	})

	t.Run("stale_unready_snapshot_live_terminating_skips_claim", func(t *testing.T) {
		cc := newCC()
		targetHash := controllers.ComputeCCConfigHash(cc)
		stsA := makeFakeNamespacedStatefulSet(k8s.CNRMSystemNamespace, "ns-a", "cnrm-controller-manager-a", "hash-old", 1, false)
		baseClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(cc, stsA).Build()
		countingClient := &countingListClient{Client: baseClient}
		rc := NewRolloutCoordinator()
		fakeClock := time.Date(2026, 12, 9, 6, 14, 0, 0, time.UTC)
		rc.now = func() time.Time { return fakeClock }

		r := &Reconciler{
			client:                    countingClient,
			recorder:                  record.NewFakeRecorder(10),
			log:                       logr.Discard(),
			managerNamespaceIsolation: k8s.ManagerNamespaceIsolationShared,
			rolloutCoordinator:        rc,
		}

		if _, err := rc.FindActiveStatefulSet(ctx, countingClient, k8s.ManagerNamespaceIsolationShared, cccA); err != nil {
			t.Fatalf("FindActiveStatefulSet failed: %v", err)
		}
		if !rc.ShouldEmitDeferredEvent(client.ObjectKeyFromObject(cccA), targetHash) {
			t.Fatalf("expected initial deferred event emission to return true")
		}
		// Mark stsA terminating legally in fake client (add finalizer via Update, then Delete).
		latest := &appsv1.StatefulSet{}
		if err := baseClient.Get(ctx, client.ObjectKeyFromObject(stsA), latest); err != nil {
			t.Fatalf("failed to get stsA: %v", err)
		}
		latest.Finalizers = []string{"test/finalizer"}
		if err := baseClient.Update(ctx, latest); err != nil {
			t.Fatalf("failed to add finalizer to stsA: %v", err)
		}
		if err := baseClient.Delete(ctx, latest); err != nil {
			t.Fatalf("failed to mark stsA deleting: %v", err)
		}
		checkTerm := &appsv1.StatefulSet{}
		if err := baseClient.Get(ctx, client.ObjectKeyFromObject(stsA), checkTerm); err != nil || checkTerm.DeletionTimestamp.IsZero() {
			t.Fatalf("expected terminating stsA with non-zero DeletionTimestamp, got ts=%v err=%v", checkTerm.DeletionTimestamp, err)
		}
		fakeClock = fakeClock.Add(100 * time.Millisecond)

		leaseA := &reconcileRolloutLease{}
		if err := r.evaluateGlobalConfigRollout(ctx, cccA, leaseA); err != nil {
			t.Fatalf("evaluateGlobalConfigRollout(cccA) failed on terminating stsA: %v", err)
		}
		if leaseA.allowed || leaseA.claimed || leaseA.deferred {
			t.Fatalf("expected terminating stsA not to claim or defer a slot, got %+v", leaseA)
		}
		if !rc.ShouldEmitDeferredEvent(client.ObjectKeyFromObject(cccA), targetHash) {
			t.Errorf("expected deferred event record cleared when stsA is terminating")
		}
		refreshedA, err := rc.FindActiveStatefulSet(ctx, countingClient, k8s.ManagerNamespaceIsolationShared, cccA)
		if err != nil || refreshedA != nil {
			t.Fatalf("expected cache refresh to exclude terminating stsA, got sts=%v err=%v", refreshedA, err)
		}
		if got := countingClient.listCalls.Load(); got != 2 {
			t.Errorf("expected cache invalidation on terminating stsA to trigger fresh List (listCalls=%d, want 2)", got)
		}
	})

	t.Run("healthy_deferred_hot_path_zero_sts_gets_and_zero_extra_lists", func(t *testing.T) {
		stsA := makeFakeNamespacedStatefulSet(k8s.CNRMSystemNamespace, "ns-a", "cnrm-controller-manager-a", "hash-old", 1, true)
		stsB := makeFakeNamespacedStatefulSet(k8s.CNRMSystemNamespace, "ns-b", "cnrm-controller-manager-b", "hash-old", 1, true)
		baseClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(newCC(), stsA, stsB).Build()
		countingClient := &countingListClient{Client: baseClient}
		rc := NewRolloutCoordinator()
		fakeClock := time.Date(2026, 12, 9, 6, 20, 0, 0, time.UTC)
		rc.now = func() time.Time { return fakeClock }

		r := &Reconciler{
			client:                    countingClient,
			recorder:                  record.NewFakeRecorder(10),
			log:                       logr.Discard(),
			managerNamespaceIsolation: k8s.ManagerNamespaceIsolationShared,
			rolloutCoordinator:        rc,
		}

		// cccA acquires the single rollout slot (populates cachedList once).
		leaseA := &reconcileRolloutLease{}
		if err := r.evaluateGlobalConfigRollout(ctx, cccA, leaseA); err != nil {
			t.Fatalf("evaluateGlobalConfigRollout(cccA) failed: %v", err)
		}
		if !leaseA.allowed || !leaseA.claimed || leaseA.deferred {
			t.Fatalf("expected cccA to acquire 1/1 slot, got %+v", leaseA)
		}
		listsBefore := countingClient.listCalls.Load()
		stsGetsBefore := countingClient.stsGetCalls.Load()
		if listsBefore != 1 || stsGetsBefore != 0 {
			t.Fatalf("expected 1 List and 0 StatefulSet Gets for healthy cccA, got lists=%d stsGets=%d", listsBefore, stsGetsBefore)
		}

		// Five consecutive deferred evaluations of healthy cccB within listCacheTTL must incur
		// 0 StatefulSet Get calls and 0 extra List calls.
		for i := 0; i < 5; i++ {
			fakeClock = fakeClock.Add(100 * time.Millisecond)
			leaseB := &reconcileRolloutLease{}
			if err := r.evaluateGlobalConfigRollout(ctx, cccB, leaseB); err != nil {
				t.Fatalf("evaluateGlobalConfigRollout(cccB) call %d failed: %v", i, err)
			}
			if leaseB.allowed || leaseB.claimed || !leaseB.deferred {
				t.Fatalf("expected cccB call %d to be deferred, got %+v", i, leaseB)
			}
		}
		if got := countingClient.stsGetCalls.Load(); got != stsGetsBefore {
			t.Errorf("expected 0 StatefulSet Get calls on healthy deferred hot path, got %d", got-stsGetsBefore)
		}
		if got := countingClient.listCalls.Load(); got != listsBefore {
			t.Errorf("expected 0 extra List calls on healthy deferred hot path, got %d", got-listsBefore)
		}
		rc.Release(leaseA.stsKey, leaseA.claimID)
	})
}

func TestGateGlobalConfigRollout_TOCTOUAndDeferralSideEffects(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	scheme := newRolloutTestScheme(t)

	stsA := makeFakeNamespacedStatefulSet(k8s.CNRMSystemNamespace, "ns-a", "cnrm-controller-manager-a", "hash-1", 1, true)
	stsB := makeFakeNamespacedStatefulSet(k8s.CNRMSystemNamespace, "ns-b", "cnrm-controller-manager-b", "hash-1", 1, true)
	cc := &corev1beta1.ConfigConnector{
		ObjectMeta: metav1.ObjectMeta{Name: corev1beta1.ConfigConnectorAllowedName},
		Spec: corev1beta1.ConfigConnectorSpec{
			Mode: k8s.NamespacedMode,
			Experiments: &corev1beta1.CCExperiments{
				RolloutStrategy: &corev1beta1.RolloutStrategy{
					MaxUnavailable: ptr.To(intstr.FromInt32(1)),
				},
			},
		},
	}
	cccB := &corev1beta1.ConfigConnectorContext{
		ObjectMeta: metav1.ObjectMeta{
			Namespace:  "ns-b",
			Name:       corev1beta1.ConfigConnectorContextAllowedName,
			Generation: 2,
		},
		Spec: corev1beta1.ConfigConnectorContextSpec{
			GoogleServiceAccount: "sa-b@example.iam.gserviceaccount.com",
		},
	}
	ncrB := &customizev1beta1.NamespacedControllerResource{
		ObjectMeta: metav1.ObjectMeta{
			Namespace:  "ns-b",
			Name:       "cnrm-controller-manager",
			Generation: 1,
		},
		Spec: customizev1beta1.NamespacedControllerResourceSpec{
			Containers: []customizev1beta1.ContainerResourceSpec{
				{
					Name: k8s.CNRMManagerContainerName,
					Resources: customizev1beta1.ResourceRequirements{
						Requests: corev1.ResourceList{
							corev1.ResourceMemory: resource.MustParse("512Mi"),
						},
					},
				},
			},
		},
	}
	ncrecB := &customizev1beta1.NamespacedControllerReconciler{
		ObjectMeta: metav1.ObjectMeta{
			Namespace:  "ns-b",
			Name:       "cnrm-controller-manager",
			Generation: 1,
		},
		Spec: customizev1beta1.NamespacedControllerReconcilerSpec{
			RateLimit: &customizev1beta1.RateLimit{QPS: 40, Burst: 80},
		},
	}

	c := fake.NewClientBuilder().
		WithScheme(scheme).
		WithStatusSubresource(cccB, ncrB, ncrecB).
		WithObjects(cc, stsA, stsB, cccB, ncrB, ncrecB).
		Build()

	rec := record.NewFakeRecorder(20)
	rc := NewRolloutCoordinator()
	r := &Reconciler{
		client:                    c,
		recorder:                  rec,
		log:                       logr.Discard(),
		managerNamespaceIsolation: k8s.ManagerNamespaceIsolationShared,
		rolloutCoordinator:        rc,
	}

	makeManifestWithStsAndSA := func(stsNS, stsName, hash string) *manifest.Objects {
		stsU := &unstructured.Unstructured{
			Object: map[string]interface{}{
				"apiVersion": "apps/v1",
				"kind":       "StatefulSet",
				"metadata": map[string]interface{}{
					"name":      stsName,
					"namespace": stsNS,
					"labels": map[string]interface{}{
						k8s.KCCSystemComponentLabel: k8s.KCCControllerManagerComponent,
					},
				},
				"spec": map[string]interface{}{
					"template": map[string]interface{}{
						"metadata": map[string]interface{}{
							"annotations": map[string]interface{}{
								k8s.CCConfigHashAnnotation: hash,
							},
						},
						"spec": map[string]interface{}{
							"containers": []interface{}{
								map[string]interface{}{
									"name":  k8s.CNRMManagerContainerName,
									"image": "gcr.io/example/manager:latest",
								},
							},
						},
					},
				},
			},
		}
		saU := &unstructured.Unstructured{
			Object: map[string]interface{}{
				"apiVersion": "v1",
				"kind":       "ServiceAccount",
				"metadata": map[string]interface{}{
					"name":      k8s.ServiceAccountNamePrefix + "ns-b",
					"namespace": stsNS,
				},
			},
		}
		stsObj, err := manifest.NewObject(stsU)
		if err != nil {
			t.Fatalf("failed to build sts manifest object: %v", err)
		}
		saObj, err := manifest.NewObject(saU)
		if err != nil {
			t.Fatalf("failed to build sa manifest object: %v", err)
		}
		return &manifest.Objects{Items: []*manifest.Object{stsObj, saObj}}
	}

	// 1. Fill 1/1 budget via stsA.
	decA, err := rc.TryAcquireSlot(ctx, c, cc, stsA, "hash-2", k8s.ManagerNamespaceIsolationShared)
	if err != nil || !decA.Allowed || !decA.Claimed {
		t.Fatalf("expected stsA to claim 1/1 budget, got dec=%+v err=%v", decA, err)
	}

	// 2. TOCTOU guard: lease starts un-evaluated (e.g. CC mutated mid-reconcile); gateGlobalConfigRollout
	// detects hash-1 != hash-2, defers, strips StatefulSet (keeping ServiceAccount), and emits RolloutDeferred.
	leaseTOCTOU := &reconcileRolloutLease{}
	mTOCTOU := makeManifestWithStsAndSA(k8s.CNRMSystemNamespace, stsB.Name, "hash-2")
	if err := r.gateGlobalConfigRollout()(withRolloutLease(ctx, leaseTOCTOU), cccB, mTOCTOU); err != nil {
		t.Fatalf("gateGlobalConfigRollout TOCTOU failed: %v", err)
	}
	if !leaseTOCTOU.deferred {
		t.Fatalf("expected TOCTOU guard to defer ns-b when budget is full, got %+v", leaseTOCTOU)
	}
	if len(mTOCTOU.Items) != 1 || mTOCTOU.Items[0].Kind != "ServiceAccount" {
		t.Fatalf("expected StatefulSet stripped and ServiceAccount kept on TOCTOU defer, got %d items", len(mTOCTOU.Items))
	}
	select {
	case ev := <-rec.Events:
		if !strings.Contains(ev, "Normal "+k8s.RolloutDeferred) {
			t.Errorf("expected RolloutDeferred event on TOCTOU defer, got %q", ev)
		}
	default:
		t.Errorf("expected RolloutDeferred event to be emitted on TOCTOU defer")
	}

	// 3. Invalidly named CCC bypasses gateGlobalConfigRollout.
	invalidCCC := cccB.DeepCopy()
	invalidCCC.Name = "misnamed"
	mInvalid := makeManifestWithStsAndSA(k8s.CNRMSystemNamespace, stsB.Name, "hash-2")
	if err := r.gateGlobalConfigRollout()(withRolloutLease(ctx, &reconcileRolloutLease{}), invalidCCC, mInvalid); err != nil {
		t.Fatalf("gateGlobalConfigRollout invalid name failed: %v", err)
	}
	if len(mInvalid.Items) != 2 {
		t.Fatalf("expected invalidly named CCC to bypass gateGlobalConfigRollout, got %d items", len(mInvalid.Items))
	}

	// 4. TOCTOU prior-claim release on targetHash change: release stsA first so stsB can claim hash-2,
	// then run gateGlobalConfigRollout with manifest carrying hash-3 -> must release old claimID and re-claim for hash-3.
	rc.Release(client.ObjectKeyFromObject(stsA), decA.ClaimID)
	leaseB := &reconcileRolloutLease{}
	decB1, err := rc.TryAcquireSlot(ctx, c, cc, stsB, "hash-2", k8s.ManagerNamespaceIsolationShared)
	if err != nil || !decB1.Allowed || !decB1.Claimed {
		t.Fatalf("expected stsB to claim hash-2, got dec=%+v err=%v", decB1, err)
	}
	leaseB.allowed = true
	leaseB.claimed = true
	leaseB.claimID = decB1.ClaimID
	leaseB.stsKey = client.ObjectKeyFromObject(stsB)
	leaseB.targetHash = "hash-2"

	mHash3 := makeManifestWithStsAndSA(k8s.CNRMSystemNamespace, stsB.Name, "hash-3")
	if err := r.gateGlobalConfigRollout()(withRolloutLease(ctx, leaseB), cccB, mHash3); err != nil {
		t.Fatalf("gateGlobalConfigRollout hash-change re-acquire failed: %v", err)
	}
	if !leaseB.allowed || !leaseB.claimed || leaseB.targetHash != "hash-3" || leaseB.claimID == decB1.ClaimID {
		t.Fatalf("expected old claimID (%d) released and new claim acquired for hash-3, got %+v", decB1.ClaimID, leaseB)
	}
	if len(mHash3.Items) != 2 {
		t.Fatalf("expected StatefulSet kept when re-acquire succeeded, got %d items", len(mHash3.Items))
	}
	rc.Release(leaseB.stsKey, leaseB.claimID)

	// 5. MF-3: applyNamespacedCustomizations MUST skip updating NamespacedControllerResource /
	// NamespacedControllerReconciler status when lease.deferred == true.
	mCust := makeManifestWithStsAndSA(k8s.CNRMSystemNamespace, stsB.Name, "hash-2")
	if err := r.applyNamespacedCustomizations()(withRolloutLease(ctx, &reconcileRolloutLease{deferred: true}), cccB, mCust); err != nil {
		t.Fatalf("applyNamespacedCustomizations deferred failed: %v", err)
	}
	gotNCR := &customizev1beta1.NamespacedControllerResource{}
	if err := c.Get(ctx, client.ObjectKeyFromObject(ncrB), gotNCR); err != nil {
		t.Fatalf("failed to get NamespacedControllerResource: %v", err)
	}
	if gotNCR.Status.Healthy || gotNCR.Status.ObservedGeneration != 0 {
		t.Errorf("expected NamespacedControllerResource status untouched while deferred, got %+v", gotNCR.Status)
	}
	gotNCRec := &customizev1beta1.NamespacedControllerReconciler{}
	if err := c.Get(ctx, client.ObjectKeyFromObject(ncrecB), gotNCRec); err != nil {
		t.Fatalf("failed to get NamespacedControllerReconciler: %v", err)
	}
	if gotNCRec.Status.Healthy {
		t.Errorf("expected NamespacedControllerReconciler status untouched while deferred, got %+v", gotNCRec.Status)
	}

	// 6. SF-3: handleDeferredReconcileSucceeded updates status Healthy=true, ObservedGeneration=Generation
	// WITHOUT emitting a contradictory Normal UpToDate event.
	if err := r.handleDeferredReconcileSucceeded(ctx, client.ObjectKeyFromObject(cccB)); err != nil {
		t.Fatalf("handleDeferredReconcileSucceeded failed: %v", err)
	}
	gotCCCB := &corev1beta1.ConfigConnectorContext{}
	if err := c.Get(ctx, client.ObjectKeyFromObject(cccB), gotCCCB); err != nil {
		t.Fatalf("failed to get cccB: %v", err)
	}
	if !gotCCCB.Status.Healthy || gotCCCB.Status.ObservedGeneration != cccB.Generation {
		t.Errorf("expected cccB Healthy=true ObservedGeneration=%d, got %+v", cccB.Generation, gotCCCB.Status)
	}
	select {
	case ev := <-rec.Events:
		t.Errorf("expected NO UpToDate event on deferred reconcile, got %q", ev)
	default:
	}

	// 7. SF-4: handleControllerManagerStatefulSet & handleControllerManagerStatefulSetPerNamespace MUST NOT
	// delete an existing differently-named StatefulSet when lease.deferred == true.
	nsIDCM := &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{
			Namespace: k8s.OperatorSystemNamespace,
			Name:      "namespace-id",
		},
		Data: map[string]string{
			"ns-b": "new-ns-id",
		},
	}
	if err := c.Create(ctx, nsIDCM); err != nil {
		t.Fatalf("failed to create namespace-id ConfigMap: %v", err)
	}
	perNsManifest := testcontroller.ParseObjects(ctx, t, testcontroller.GetPerNamespaceManifest())
	var stsTemplate *manifest.Object
	for _, item := range perNsManifest.Items {
		if controllers.IsControllerManagerStatefulSet(item) {
			stsTemplate = item
			break
		}
	}
	if stsTemplate == nil {
		t.Fatalf("expected controller-manager StatefulSet in per-namespace manifest")
	}
	deferredCtx := withRolloutLease(ctx, &reconcileRolloutLease{deferred: true})
	if _, err := handleControllerManagerStatefulSet(deferredCtx, c, cccB, stsTemplate); err != nil {
		t.Fatalf("handleControllerManagerStatefulSet while deferred failed: %v", err)
	}
	stillThere := &appsv1.StatefulSet{}
	if err := c.Get(ctx, client.ObjectKeyFromObject(stsB), stillThere); err != nil {
		t.Fatalf("expected existing StatefulSet %v NOT to be deleted while deferred (shared mode): %v", client.ObjectKeyFromObject(stsB), err)
	}

	// Dedicated mode SF-4 check.
	stsDedicated := makeFakeNamespacedStatefulSet("mgr-ded", "ns-ded", "cnrm-controller-manager-old-name", "hash-1", 1, true)
	if err := c.Create(ctx, stsDedicated); err != nil {
		t.Fatalf("failed to create dedicated StatefulSet: %v", err)
	}
	cccDed := &corev1beta1.ConfigConnectorContext{
		ObjectMeta: metav1.ObjectMeta{Namespace: "ns-ded", Name: corev1beta1.ConfigConnectorContextAllowedName},
		Spec:       corev1beta1.ConfigConnectorContextSpec{ManagerNamespace: "mgr-ded"},
	}
	if _, err := handleControllerManagerStatefulSetPerNamespace(deferredCtx, c, cccDed, stsTemplate); err != nil {
		t.Fatalf("handleControllerManagerStatefulSetPerNamespace while deferred failed: %v", err)
	}
	if err := c.Get(ctx, client.ObjectKeyFromObject(stsDedicated), stillThere); err != nil {
		t.Fatalf("expected existing StatefulSet %v NOT to be deleted while deferred (dedicated mode): %v", client.ObjectKeyFromObject(stsDedicated), err)
	}
}

func TestGateGlobalConfigRollout_MidReconcileTOCTOUDeferralLeavesCustomizationStatusUntouched(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	scheme := newRolloutTestScheme(t)

	cnrmNS := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: k8s.CNRMSystemNamespace}}
	nsIDCM := &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{
			Namespace: k8s.OperatorSystemNamespace,
			Name:      "namespace-id",
		},
		Data: map[string]string{
			"ns-b": "b",
		},
	}
	stsA := makeFakeNamespacedStatefulSet(k8s.CNRMSystemNamespace, "ns-a", "cnrm-controller-manager-a", "hash-old", 1, true)
	stsB := makeFakeNamespacedStatefulSet(k8s.CNRMSystemNamespace, "ns-b", "cnrm-controller-manager-b", "hash-old", 1, true)
	cc := &corev1beta1.ConfigConnector{
		ObjectMeta: metav1.ObjectMeta{Name: corev1beta1.ConfigConnectorAllowedName},
		Spec: corev1beta1.ConfigConnectorSpec{
			Mode: k8s.NamespacedMode,
			Experiments: &corev1beta1.CCExperiments{
				RolloutStrategy: &corev1beta1.RolloutStrategy{
					MaxUnavailable: ptr.To(intstr.FromInt32(1)),
				},
				ResourceSettings: &corev1beta1.ResourceSettings{
					Mode: corev1beta1.ResourceSettingsModeExclude,
					Resources: []corev1beta1.ResourceFilter{
						{Group: ptr.To("storage.cnrm.cloud.google.com"), Kind: ptr.To("StorageBucket")},
					},
				},
			},
		},
	}
	targetHash := controllers.ComputeCCConfigHash(cc)
	if targetHash == "" || targetHash == "hash-old" {
		t.Fatalf("expected non-empty targetHash distinct from hash-old, got %q", targetHash)
	}
	cccB := &corev1beta1.ConfigConnectorContext{
		ObjectMeta: metav1.ObjectMeta{
			Namespace:  "ns-b",
			Name:       corev1beta1.ConfigConnectorContextAllowedName,
			Generation: 2,
			Finalizers: []string{k8s.OperatorFinalizer},
		},
		Spec: corev1beta1.ConfigConnectorContextSpec{
			GoogleServiceAccount: "sa-b@example.iam.gserviceaccount.com",
		},
	}
	ncrB := &customizev1beta1.NamespacedControllerResource{
		ObjectMeta: metav1.ObjectMeta{
			Namespace:  "ns-b",
			Name:       "cnrm-controller-manager",
			Generation: 1,
		},
		Spec: customizev1beta1.NamespacedControllerResourceSpec{
			Containers: []customizev1beta1.ContainerResourceSpec{
				{
					Name: k8s.CNRMManagerContainerName,
					Resources: customizev1beta1.ResourceRequirements{
						Requests: corev1.ResourceList{
							corev1.ResourceMemory: resource.MustParse("512Mi"),
						},
					},
				},
			},
		},
	}
	ncrecB := &customizev1beta1.NamespacedControllerReconciler{
		ObjectMeta: metav1.ObjectMeta{
			Namespace:  "ns-b",
			Name:       "cnrm-controller-manager",
			Generation: 1,
		},
		Spec: customizev1beta1.NamespacedControllerReconcilerSpec{
			RateLimit: &customizev1beta1.RateLimit{QPS: 40, Burst: 80},
		},
	}

	c := fake.NewClientBuilder().
		WithScheme(scheme).
		WithStatusSubresource(cccB, ncrB, ncrecB).
		WithObjects(cnrmNS, nsIDCM, cc, stsA, stsB, cccB, ncrB, ncrecB).
		Build()

	rec := record.NewFakeRecorder(20)
	rc := NewRolloutCoordinator()
	r := &Reconciler{
		client:                    c,
		recorder:                  rec,
		labelMaker:                SourceLabel(),
		log:                       logr.Discard(),
		managerNamespaceIsolation: k8s.ManagerNamespaceIsolationShared,
		rolloutCoordinator:        rc,
	}

	// 1. Fill the 1/1 rollout budget via stsA.
	decA, err := rc.TryAcquireSlot(ctx, c, cc, stsA, targetHash, k8s.ManagerNamespaceIsolationShared)
	if err != nil || !decA.Allowed || !decA.Claimed {
		t.Fatalf("expected stsA to claim 1/1 budget, got dec=%+v err=%v", decA, err)
	}

	// 2. Mid-reconcile TOCTOU: lease starts non-deferred (as if ConfigConnector mutated after
	// evaluateGlobalConfigRollout). Executing the full production transform pipeline must defer in
	// gateGlobalConfigRollout BEFORE applyNamespacedCustomizations runs, leaving customization CR
	// statuses untouched.
	leaseDeferred := &reconcileRolloutLease{}
	mDeferred := testcontroller.ParseObjects(ctx, t, testcontroller.GetPerNamespaceManifest())
	runCtx := withRolloutLease(ctx, leaseDeferred)
	for _, transform := range r.objectTransforms(nil) {
		if err := transform(runCtx, cccB, mDeferred); err != nil {
			t.Fatalf("transform pipeline failed on TOCTOU deferral: %v", err)
		}
	}
	if !leaseDeferred.deferred {
		t.Fatalf("expected TOCTOU deferral in transform pipeline, got lease=%+v", leaseDeferred)
	}
	for _, item := range mDeferred.Items {
		if controllers.IsControllerManagerStatefulSet(item) {
			t.Fatalf("expected controller-manager StatefulSet to be stripped from deferred manifest")
		}
	}
	gotNCR := &customizev1beta1.NamespacedControllerResource{}
	if err := c.Get(ctx, client.ObjectKeyFromObject(ncrB), gotNCR); err != nil {
		t.Fatalf("failed to get NamespacedControllerResource: %v", err)
	}
	if gotNCR.Status.Healthy || gotNCR.Status.ObservedGeneration != 0 || len(gotNCR.Status.Errors) != 0 {
		t.Fatalf("expected NamespacedControllerResource status untouched after mid-reconcile TOCTOU deferral, got %+v", gotNCR.Status)
	}
	gotNCRec := &customizev1beta1.NamespacedControllerReconciler{}
	if err := c.Get(ctx, client.ObjectKeyFromObject(ncrecB), gotNCRec); err != nil {
		t.Fatalf("failed to get NamespacedControllerReconciler: %v", err)
	}
	if gotNCRec.Status.Healthy || len(gotNCRec.Status.Errors) != 0 {
		t.Fatalf("expected NamespacedControllerReconciler status untouched after mid-reconcile TOCTOU deferral, got %+v", gotNCRec.Status)
	}
	foundDeferredEvent := false
	for len(rec.Events) > 0 {
		ev := <-rec.Events
		if strings.Contains(ev, "Normal "+k8s.RolloutDeferred) {
			foundDeferredEvent = true
		}
	}
	if !foundDeferredEvent {
		t.Errorf("expected Normal %s event on mid-reconcile TOCTOU deferral", k8s.RolloutDeferred)
	}

	// 3. Positive control: releasing stsA allows the transform pipeline to acquire the slot,
	// keep the StatefulSet, and mark both customization CRs Healthy=true.
	rc.Release(client.ObjectKeyFromObject(stsA), decA.ClaimID)
	leaseAllowed := &reconcileRolloutLease{}
	mAllowed := testcontroller.ParseObjects(ctx, t, testcontroller.GetPerNamespaceManifest())
	allowCtx := withRolloutLease(ctx, leaseAllowed)
	for _, transform := range r.objectTransforms(nil) {
		if err := transform(allowCtx, cccB, mAllowed); err != nil {
			t.Fatalf("transform pipeline failed when rollout slot is available: %v", err)
		}
	}
	if !leaseAllowed.allowed || !leaseAllowed.claimed || leaseAllowed.deferred {
		t.Fatalf("expected transform pipeline to acquire rollout slot, got lease=%+v", leaseAllowed)
	}
	foundSts := false
	for _, item := range mAllowed.Items {
		if controllers.IsControllerManagerStatefulSet(item) {
			foundSts = true
			break
		}
	}
	if !foundSts {
		t.Fatalf("expected controller-manager StatefulSet kept when rollout slot acquired")
	}
	if err := c.Get(ctx, client.ObjectKeyFromObject(ncrB), gotNCR); err != nil {
		t.Fatalf("failed to re-get NamespacedControllerResource: %v", err)
	}
	if !gotNCR.Status.Healthy || gotNCR.Status.ObservedGeneration != ncrB.Generation {
		t.Fatalf("expected NamespacedControllerResource Healthy=true ObservedGeneration=%d after slot acquired, got %+v", ncrB.Generation, gotNCR.Status)
	}
	if err := c.Get(ctx, client.ObjectKeyFromObject(ncrecB), gotNCRec); err != nil {
		t.Fatalf("failed to re-get NamespacedControllerReconciler: %v", err)
	}
	if !gotNCRec.Status.Healthy {
		t.Fatalf("expected NamespacedControllerReconciler Healthy=true after slot acquired, got %+v", gotNCRec.Status)
	}
	rc.Release(leaseAllowed.stsKey, leaseAllowed.claimID)
}

func TestReconcile_ApplyFailureReleasesRolloutSlot(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	mgr, stop := testmain.StartTestManagerFromNewTestEnv()
	defer stop()

	// Point RepoPath at a nonexistent directory so r.reconciler.Reconcile fails deterministically
	// AFTER evaluateGlobalConfigRollout acquires a rollout slot, verifying defer Release runs.
	opt := &ReconcilerOptions{
		RepoPath: "/nonexistent-channel-path-for-failure-test",
	}
	r, err := newReconciler(mgr, opt)
	if err != nil {
		t.Fatalf("newReconciler failed: %v", err)
	}
	c := mgr.GetClient()

	for _, ns := range []string{k8s.OperatorSystemNamespace, k8s.CNRMSystemNamespace, "ns-fail", "ns-peer"} {
		if err := c.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: ns}}); err != nil {
			t.Fatalf("failed to create namespace %q: %v", ns, err)
		}
	}

	cc := &corev1beta1.ConfigConnector{
		ObjectMeta: metav1.ObjectMeta{Name: corev1beta1.ConfigConnectorAllowedName},
		Spec: corev1beta1.ConfigConnectorSpec{
			Mode: k8s.NamespacedMode,
			Experiments: &corev1beta1.CCExperiments{
				RolloutStrategy: &corev1beta1.RolloutStrategy{
					MaxUnavailable: ptr.To(intstr.FromInt32(1)),
				},
				ResourceSettings: &corev1beta1.ResourceSettings{
					Mode: corev1beta1.ResourceSettingsModeInclude,
					Resources: []corev1beta1.ResourceFilter{
						{Group: ptr.To("storage.cnrm.cloud.google.com"), Kind: ptr.To("StorageBucket")},
					},
				},
			},
		},
	}
	if err := c.Create(ctx, cc); err != nil {
		t.Fatalf("failed to create ConfigConnector: %v", err)
	}

	cccFail := &corev1beta1.ConfigConnectorContext{
		ObjectMeta: metav1.ObjectMeta{Namespace: "ns-fail", Name: corev1beta1.ConfigConnectorContextAllowedName},
		Spec:       corev1beta1.ConfigConnectorContextSpec{GoogleServiceAccount: "sa-fail@example.iam.gserviceaccount.com"},
	}
	if err := c.Create(ctx, cccFail); err != nil {
		t.Fatalf("failed to create cccFail: %v", err)
	}

	// Create Ready StatefulSets with an old config hash so evaluateGlobalConfigRollout acquires a slot.
	createReadySts := func(scopedNS, name string) *appsv1.StatefulSet {
		sts := &appsv1.StatefulSet{
			ObjectMeta: metav1.ObjectMeta{
				Namespace: k8s.CNRMSystemNamespace,
				Name:      name,
				Labels: map[string]string{
					k8s.KCCSystemComponentLabel:  k8s.KCCControllerManagerComponent,
					k8s.NamespacedComponentLabel: scopedNS,
				},
			},
			Spec: appsv1.StatefulSetSpec{
				ServiceName: "cnrm-manager",
				Selector:    &metav1.LabelSelector{MatchLabels: map[string]string{"app": name}},
				Template: corev1.PodTemplateSpec{
					ObjectMeta: metav1.ObjectMeta{
						Labels:      map[string]string{"app": name},
						Annotations: map[string]string{k8s.CCConfigHashAnnotation: "old-hash"},
					},
					Spec: corev1.PodSpec{
						Containers: []corev1.Container{{Name: "manager", Image: "gcr.io/example/manager:latest"}},
					},
				},
			},
		}
		if err := c.Create(ctx, sts); err != nil {
			t.Fatalf("failed to create StatefulSet %s: %v", name, err)
		}
		markStatefulSetReady(ctx, t, c, client.ObjectKeyFromObject(sts))
		if err := c.Get(ctx, client.ObjectKeyFromObject(sts), sts); err != nil {
			t.Fatalf("failed to re-fetch StatefulSet %s: %v", name, err)
		}
		return sts
	}
	stsFail := createReadySts("ns-fail", "cnrm-controller-manager-fail")
	stsPeer := createReadySts("ns-peer", "cnrm-controller-manager-peer")

	// Direct Reconcile call: evaluates rollout (claims slot), then fails in declarative.Reconciler.Reconcile.
	_, recErr := r.Reconcile(ctx, reconcile.Request{NamespacedName: client.ObjectKeyFromObject(cccFail)})
	if recErr == nil {
		t.Fatalf("expected Reconcile to fail with invalid RepoPath")
	}

	// Because defer Release ran on failure, stsPeer must immediately be able to acquire the 1/1 slot.
	decPeer, err := r.rolloutCoordinator.TryAcquireSlot(ctx, c, cc, stsPeer, controllers.ComputeCCConfigHash(cc), k8s.ManagerNamespaceIsolationShared)
	if err != nil {
		t.Fatalf("TryAcquireSlot(stsPeer) failed: %v", err)
	}
	if !decPeer.Allowed || !decPeer.Claimed {
		t.Fatalf("expected stsFail slot to be released on Reconcile error so stsPeer can acquire it; stsFail=%v decPeer=%+v", client.ObjectKeyFromObject(stsFail), decPeer)
	}
	r.rolloutCoordinator.Release(client.ObjectKeyFromObject(stsPeer), decPeer.ClaimID)
}

func TestRolloutStrategyCRDValidation(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	mgr, stop := testmain.StartTestManagerFromNewTestEnv()
	defer stop()
	c := mgr.GetClient()

	validCases := []struct {
		name string
		val  intstr.IntOrString
	}{
		{name: "int 1", val: intstr.FromInt32(1)},
		{name: "int 5", val: intstr.FromInt32(5)},
		{name: "int max int32", val: intstr.FromInt32(math.MaxInt32)},
		{name: "percent 1%", val: intstr.FromString("1%")},
		{name: "percent 10%", val: intstr.FromString("10%")},
		{name: "percent 100%", val: intstr.FromString("100%")},
	}

	cc := &corev1beta1.ConfigConnector{
		ObjectMeta: metav1.ObjectMeta{
			Name: corev1beta1.ConfigConnectorAllowedName,
		},
		Spec: corev1beta1.ConfigConnectorSpec{
			Mode: k8s.NamespacedMode,
		},
	}
	if err := c.Create(ctx, cc); err != nil {
		t.Fatalf("failed to create base ConfigConnector: %v", err)
	}

	for _, tc := range validCases {
		t.Run("valid_"+tc.name, func(t *testing.T) {
			latest := &corev1beta1.ConfigConnector{}
			if err := c.Get(ctx, client.ObjectKeyFromObject(cc), latest); err != nil {
				t.Fatalf("failed to get ConfigConnector: %v", err)
			}
			val := tc.val
			latest.Spec.Experiments = &corev1beta1.CCExperiments{
				RolloutStrategy: &corev1beta1.RolloutStrategy{
					MaxUnavailable: &val,
				},
			}
			if err := c.Update(ctx, latest); err != nil {
				t.Errorf("expected valid maxUnavailable %q to be accepted by CRD validation, got error: %v", tc.val.String(), err)
			}
		})
	}

	invalidCases := []struct {
		name string
		val  intstr.IntOrString
	}{
		{name: "int 0", val: intstr.FromInt32(0)},
		{name: "int -1", val: intstr.FromInt32(-1)},
		{name: "percent 0%", val: intstr.FromString("0%")},
		{name: "percent 01%", val: intstr.FromString("01%")},
		{name: "percent 101%", val: intstr.FromString("101%")},
		{name: "percent 10.5%", val: intstr.FromString("10.5%")},
		{name: "bare number string", val: intstr.FromString("50")},
		{name: "invalid string", val: intstr.FromString("abc")},
	}

	for _, tc := range invalidCases {
		t.Run("invalid_"+tc.name, func(t *testing.T) {
			latest := &corev1beta1.ConfigConnector{}
			if err := c.Get(ctx, client.ObjectKeyFromObject(cc), latest); err != nil {
				t.Fatalf("failed to get ConfigConnector: %v", err)
			}
			val := tc.val
			latest.Spec.Experiments = &corev1beta1.CCExperiments{
				RolloutStrategy: &corev1beta1.RolloutStrategy{
					MaxUnavailable: &val,
				},
			}
			if err := c.Update(ctx, latest); err == nil {
				t.Errorf("expected invalid maxUnavailable %q to be rejected by CRD validation, but update succeeded", tc.val.String())
			}
		})
	}

	// SF-1: Unstructured int64 > math.MaxInt32 (2147483648) must be rejected by CRD CEL validation
	// so it can never wedge Go intstr.IntOrString (int32) unmarshaling.
	t.Run("invalid_int64_overflow", func(t *testing.T) {
		u := &unstructured.Unstructured{}
		u.SetGroupVersionKind(schema.GroupVersionKind{
			Group:   "core.cnrm.cloud.google.com",
			Version: "v1beta1",
			Kind:    "ConfigConnector",
		})
		if err := c.Get(ctx, client.ObjectKeyFromObject(cc), u); err != nil {
			t.Fatalf("failed to get unstructured ConfigConnector: %v", err)
		}
		if err := unstructured.SetNestedField(u.Object, int64(math.MaxInt32)+1, "spec", "experiments", "rolloutStrategy", "maxUnavailable"); err != nil {
			t.Fatalf("failed to set maxUnavailable overflow field: %v", err)
		}
		if err := c.Update(ctx, u); err == nil {
			t.Errorf("expected maxUnavailable=%d (> MaxInt32) to be rejected by CRD CEL validation, but update succeeded", int64(math.MaxInt32)+1)
		}
	})
}

func markStatefulSetReady(ctx context.Context, t *testing.T, c client.Client, key types.NamespacedName) {
	t.Helper()
	if err := retry.RetryOnConflict(retry.DefaultBackoff, func() error {
		sts := &appsv1.StatefulSet{}
		if err := c.Get(ctx, key, sts); err != nil {
			return err
		}
		rev := fmt.Sprintf("rev-%d", sts.Generation)
		sts.Status.ObservedGeneration = sts.Generation
		sts.Status.Replicas = 1
		sts.Status.CurrentReplicas = 1
		sts.Status.UpdatedReplicas = 1
		sts.Status.ReadyReplicas = 1
		sts.Status.AvailableReplicas = 1
		sts.Status.CurrentRevision = rev
		sts.Status.UpdateRevision = rev
		return c.Status().Update(ctx, sts)
	}); err != nil {
		t.Fatalf("failed to update StatefulSet status %v: %v", key, err)
	}
}

func waitForInitialStatefulSetsAndHealthyCCCs(ctx context.Context, t *testing.T, c client.Client, tenantNamespaces []string, expectedHash string, dedicated bool) {
	t.Helper()
	if err := wait.PollUntilContextTimeout(ctx, 100*time.Millisecond, 60*time.Second, true, func(ctx context.Context) (bool, error) {
		stsList, err := listActiveNamespacedStatefulSets(ctx, c, dedicated)
		if err != nil {
			return false, err
		}
		matching, _ := countStatefulSetsWithCCHash(stsList, expectedHash)
		if len(matching) != len(tenantNamespaces) {
			return false, nil
		}
		for _, ns := range tenantNamespaces {
			ccc := &corev1beta1.ConfigConnectorContext{}
			if err := c.Get(ctx, types.NamespacedName{Namespace: ns, Name: corev1beta1.ConfigConnectorContextAllowedName}, ccc); err != nil {
				return false, err
			}
			if !ccc.Status.Healthy || ccc.Status.ObservedGeneration != ccc.Generation {
				return false, nil
			}
		}
		return true, nil
	}); err != nil {
		t.Fatalf("timed out waiting for initial StatefulSets with hash %q and healthy ConfigConnectorContexts: %v", expectedHash, err)
	}
}

func listActiveNamespacedStatefulSets(ctx context.Context, c client.Client, dedicated bool) ([]appsv1.StatefulSet, error) {
	stsList := &appsv1.StatefulSetList{}
	opts := []client.ListOption{
		client.MatchingLabels{k8s.KCCSystemComponentLabel: k8s.KCCControllerManagerComponent},
	}
	if !dedicated {
		opts = append(opts, client.InNamespace(k8s.CNRMSystemNamespace))
	}
	if err := c.List(ctx, stsList, opts...); err != nil {
		return nil, err
	}
	var out []appsv1.StatefulSet
	for _, sts := range stsList.Items {
		if sts.Labels[k8s.NamespacedComponentLabel] != "" && sts.DeletionTimestamp.IsZero() {
			out = append(out, sts)
		}
	}
	return out, nil
}

func countStatefulSetsWithCCHash(stsList []appsv1.StatefulSet, hash string) (matching []appsv1.StatefulSet, nonMatching []appsv1.StatefulSet) {
	for _, sts := range stsList {
		if sts.Spec.Template.Annotations[k8s.CCConfigHashAnnotation] == hash {
			matching = append(matching, sts)
		} else {
			nonMatching = append(nonMatching, sts)
		}
	}
	return matching, nonMatching
}

func TestGradualRollout_MaxUnavailable1_AndClear(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	mgr, stop := testmain.StartTestManagerFromNewTestEnv()
	defer stop()

	opt := &ReconcilerOptions{
		RepoPath: "../../../channels",
	}
	r, err := newReconciler(mgr, opt)
	if err != nil {
		t.Fatalf("newReconciler failed: %v", err)
	}
	r.rolloutRequeueInterval = 50 * time.Millisecond
	r.rolloutCoordinator.listCacheTTL = 0
	if err := addReconciler(mgr, r, true); err != nil {
		t.Fatalf("addReconciler failed: %v", err)
	}

	c := mgr.GetClient()
	tenantNamespaces := []string{"ns-a", "ns-b", "ns-c", "ns-d"}
	for _, ns := range append([]string{k8s.OperatorSystemNamespace, k8s.CNRMSystemNamespace}, tenantNamespaces...) {
		if err := c.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: ns}}); err != nil {
			t.Fatalf("failed to create namespace %q: %v", ns, err)
		}
	}

	cc := &corev1beta1.ConfigConnector{
		ObjectMeta: metav1.ObjectMeta{Name: corev1beta1.ConfigConnectorAllowedName},
		Spec: corev1beta1.ConfigConnectorSpec{
			Mode: k8s.NamespacedMode,
			Experiments: &corev1beta1.CCExperiments{
				RolloutStrategy: &corev1beta1.RolloutStrategy{
					MaxUnavailable: ptr.To(intstr.FromInt32(1)),
				},
				ResourceSettings: &corev1beta1.ResourceSettings{
					Mode: corev1beta1.ResourceSettingsModeInclude,
					Resources: []corev1beta1.ResourceFilter{
						{Group: ptr.To("storage.cnrm.cloud.google.com"), Kind: ptr.To("StorageBucket")},
					},
				},
			},
		},
	}
	if err := c.Create(ctx, cc); err != nil {
		t.Fatalf("failed to create ConfigConnector: %v", err)
	}
	hash1 := controllers.ComputeCCConfigHash(cc)

	// Create 4 ConfigConnectorContexts; brand-new StatefulSets must all be created immediately without gating.
	for _, ns := range tenantNamespaces {
		ccc := &corev1beta1.ConfigConnectorContext{
			ObjectMeta: metav1.ObjectMeta{
				Name:      corev1beta1.ConfigConnectorContextAllowedName,
				Namespace: ns,
			},
			Spec: corev1beta1.ConfigConnectorContextSpec{
				GoogleServiceAccount: fmt.Sprintf("sa-%s@example.iam.gserviceaccount.com", ns),
			},
		}
		if err := c.Create(ctx, ccc); err != nil {
			t.Fatalf("failed to create ConfigConnectorContext in %s: %v", ns, err)
		}
	}

	// Wait for all 4 StatefulSets to be created with hash1 and all CCCs to be healthy at current generation.
	waitForInitialStatefulSetsAndHealthyCCCs(ctx, t, c, tenantNamespaces, hash1, false)

	// Mark all 4 StatefulSets as Ready (simulating kube-controller-manager).
	initialStsList, err := listActiveNamespacedStatefulSets(ctx, c, false)
	if err != nil {
		t.Fatalf("failed to list initial StatefulSets: %v", err)
	}
	for _, sts := range initialStsList {
		markStatefulSetReady(ctx, t, c, client.ObjectKeyFromObject(&sts))
	}

	// Update global ConfigConnector resourceSettings (hash1 -> hash2).
	if err := c.Get(ctx, client.ObjectKeyFromObject(cc), cc); err != nil {
		t.Fatalf("failed to re-fetch ConfigConnector: %v", err)
	}
	cc.Spec.Experiments.ResourceSettings.Resources = append(cc.Spec.Experiments.ResourceSettings.Resources,
		corev1beta1.ResourceFilter{Group: ptr.To("pubsub.cnrm.cloud.google.com"), Kind: ptr.To("PubSubTopic")},
	)
	if err := c.Update(ctx, cc); err != nil {
		t.Fatalf("failed to update ConfigConnector: %v", err)
	}
	hash2 := controllers.ComputeCCConfigHash(cc)
	if hash2 == hash1 {
		t.Fatalf("expected hash2 != hash1")
	}

	// Verify gradual rollout wave by wave: exactly 1 StatefulSet updates per wave until all 4 converge.
	for wave := 1; wave <= len(tenantNamespaces); wave++ {
		var updatedSts []appsv1.StatefulSet
		if err := wait.PollUntilContextTimeout(ctx, 50*time.Millisecond, 30*time.Second, true, func(ctx context.Context) (bool, error) {
			stsList, err := listActiveNamespacedStatefulSets(ctx, c, false)
			if err != nil {
				return false, err
			}
			updatedSts, _ = countStatefulSetsWithCCHash(stsList, hash2)
			return len(updatedSts) >= wave, nil
		}); err != nil {
			t.Fatalf("wave %d: timed out waiting for StatefulSet to receive hash2: %v", wave, err)
		}

		// Hold briefly to verify no additional StatefulSet jumps ahead while the current wave is not ready.
		time.Sleep(300 * time.Millisecond)
		stsList, err := listActiveNamespacedStatefulSets(ctx, c, false)
		if err != nil {
			t.Fatalf("wave %d: failed to list StatefulSets: %v", wave, err)
		}
		updatedSts, remainingSts := countStatefulSetsWithCCHash(stsList, hash2)
		if len(updatedSts) != wave {
			t.Fatalf("wave %d: expected exactly %d StatefulSet(s) updated to hash2, got %d", wave, wave, len(updatedSts))
		}

		// All deferred ConfigConnectorContexts must remain Healthy=true.
		for _, sts := range remainingSts {
			scopedNS := sts.Labels[k8s.NamespacedComponentLabel]
			ccc := &corev1beta1.ConfigConnectorContext{}
			if err := c.Get(ctx, types.NamespacedName{Namespace: scopedNS, Name: corev1beta1.ConfigConnectorContextAllowedName}, ccc); err != nil {
				t.Fatalf("failed to get deferred CCC %s: %v", scopedNS, err)
			}
			if !ccc.Status.Healthy {
				t.Errorf("wave %d: expected deferred ConfigConnectorContext %s to remain Healthy=true, got errors=%v", wave, scopedNS, ccc.Status.Errors)
			}
		}

		// On wave 1, verify Normal RolloutDeferred events are recorded for deferred ConfigConnectorContexts.
		if wave == 1 && len(remainingSts) > 0 {
			deferredNS := remainingSts[0].Labels[k8s.NamespacedComponentLabel]
			if err := wait.PollUntilContextTimeout(ctx, 50*time.Millisecond, 10*time.Second, true, func(ctx context.Context) (bool, error) {
				evList := &corev1.EventList{}
				if err := c.List(ctx, evList, client.InNamespace(deferredNS)); err != nil {
					return false, err
				}
				for _, ev := range evList.Items {
					if ev.Type == corev1.EventTypeNormal && ev.Reason == k8s.RolloutDeferred && ev.InvolvedObject.Kind == "ConfigConnectorContext" {
						return true, nil
					}
				}
				return false, nil
			}); err != nil {
				t.Fatalf("wave 1: expected Normal %s Event in deferred namespace %s: %v", k8s.RolloutDeferred, deferredNS, err)
			}
		}

		// Mark any rolling StatefulSet Ready to allow the next wave to proceed.
		for _, sts := range updatedSts {
			if !isStatefulSetRolloutComplete(&sts) {
				markStatefulSetReady(ctx, t, c, client.ObjectKeyFromObject(&sts))
			}
		}
	}

	// Now clear resourceSettings (hash2 -> "") and verify clearing also rolls out gradually 1 at a time.
	if err := c.Get(ctx, client.ObjectKeyFromObject(cc), cc); err != nil {
		t.Fatalf("failed to re-fetch ConfigConnector: %v", err)
	}
	cc.Spec.Experiments.ResourceSettings = nil
	if err := c.Update(ctx, cc); err != nil {
		t.Fatalf("failed to clear resourceSettings on ConfigConnector: %v", err)
	}

	for wave := 1; wave <= len(tenantNamespaces); wave++ {
		if err := wait.PollUntilContextTimeout(ctx, 50*time.Millisecond, 30*time.Second, true, func(ctx context.Context) (bool, error) {
			stsList, err := listActiveNamespacedStatefulSets(ctx, c, false)
			if err != nil {
				return false, err
			}
			clearedSts, _ := countStatefulSetsWithCCHash(stsList, "")
			return len(clearedSts) >= wave, nil
		}); err != nil {
			t.Fatalf("clear wave %d: timed out waiting for StatefulSet cc-config-hash removal: %v", wave, err)
		}

		time.Sleep(300 * time.Millisecond)
		stsList, err := listActiveNamespacedStatefulSets(ctx, c, false)
		if err != nil {
			t.Fatalf("clear wave %d: failed to list StatefulSets: %v", wave, err)
		}
		clearedSts, _ := countStatefulSetsWithCCHash(stsList, "")
		if len(clearedSts) != wave {
			t.Fatalf("clear wave %d: expected exactly %d StatefulSet(s) cleared, got %d", wave, wave, len(clearedSts))
		}
		for _, sts := range clearedSts {
			if !isStatefulSetRolloutComplete(&sts) {
				markStatefulSetReady(ctx, t, c, client.ObjectKeyFromObject(&sts))
			}
		}
	}
}

func TestGradualRollout_MaxUnavailable2_AndRollForwardRecovery(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	mgr, stop := testmain.StartTestManagerFromNewTestEnv()
	defer stop()

	opt := &ReconcilerOptions{
		RepoPath: "../../../channels",
	}
	r, err := newReconciler(mgr, opt)
	if err != nil {
		t.Fatalf("newReconciler failed: %v", err)
	}
	r.rolloutRequeueInterval = 50 * time.Millisecond
	r.rolloutCoordinator.listCacheTTL = 0
	if err := addReconciler(mgr, r, true); err != nil {
		t.Fatalf("addReconciler failed: %v", err)
	}

	c := mgr.GetClient()
	tenantNamespaces := []string{"ns-1", "ns-2", "ns-3", "ns-4"}
	for _, ns := range append([]string{k8s.OperatorSystemNamespace, k8s.CNRMSystemNamespace}, tenantNamespaces...) {
		if err := c.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: ns}}); err != nil {
			t.Fatalf("failed to create namespace %q: %v", ns, err)
		}
	}

	cc := &corev1beta1.ConfigConnector{
		ObjectMeta: metav1.ObjectMeta{Name: corev1beta1.ConfigConnectorAllowedName},
		Spec: corev1beta1.ConfigConnectorSpec{
			Mode: k8s.NamespacedMode,
			Experiments: &corev1beta1.CCExperiments{
				RolloutStrategy: &corev1beta1.RolloutStrategy{
					MaxUnavailable: ptr.To(intstr.FromInt32(2)),
				},
				ResourceSettings: &corev1beta1.ResourceSettings{
					Mode: corev1beta1.ResourceSettingsModeInclude,
					Resources: []corev1beta1.ResourceFilter{
						{Group: ptr.To("storage.cnrm.cloud.google.com"), Kind: ptr.To("StorageBucket")},
					},
				},
			},
		},
	}
	if err := c.Create(ctx, cc); err != nil {
		t.Fatalf("failed to create ConfigConnector: %v", err)
	}
	hash1 := controllers.ComputeCCConfigHash(cc)

	for _, ns := range tenantNamespaces {
		ccc := &corev1beta1.ConfigConnectorContext{
			ObjectMeta: metav1.ObjectMeta{
				Name:      corev1beta1.ConfigConnectorContextAllowedName,
				Namespace: ns,
			},
			Spec: corev1beta1.ConfigConnectorContextSpec{
				GoogleServiceAccount: fmt.Sprintf("sa-%s@example.iam.gserviceaccount.com", ns),
			},
		}
		if err := c.Create(ctx, ccc); err != nil {
			t.Fatalf("failed to create ConfigConnectorContext in %s: %v", ns, err)
		}
	}

	waitForInitialStatefulSetsAndHealthyCCCs(ctx, t, c, tenantNamespaces, hash1, false)

	stsList, err := listActiveNamespacedStatefulSets(ctx, c, false)
	if err != nil {
		t.Fatalf("failed to list StatefulSets: %v", err)
	}
	for _, sts := range stsList {
		markStatefulSetReady(ctx, t, c, client.ObjectKeyFromObject(&sts))
	}

	// Phase A (Rollback recovery): hash1 -> hash2 (2 stalled, 2 protected on hash1) -> rollback to hash1.
	if err := c.Get(ctx, client.ObjectKeyFromObject(cc), cc); err != nil {
		t.Fatalf("failed to get ConfigConnector: %v", err)
	}
	cc.Spec.Experiments.ResourceSettings.Resources = []corev1beta1.ResourceFilter{
		{Group: ptr.To("pubsub.cnrm.cloud.google.com"), Kind: ptr.To("PubSubTopic")},
	}
	if err := c.Update(ctx, cc); err != nil {
		t.Fatalf("failed to update ConfigConnector to hash2: %v", err)
	}
	hash2 := controllers.ComputeCCConfigHash(cc)

	if err := wait.PollUntilContextTimeout(ctx, 50*time.Millisecond, 30*time.Second, true, func(ctx context.Context) (bool, error) {
		stsList, err := listActiveNamespacedStatefulSets(ctx, c, false)
		if err != nil {
			return false, err
		}
		updated, _ := countStatefulSetsWithCCHash(stsList, hash2)
		return len(updated) >= 2, nil
	}); err != nil {
		t.Fatalf("timed out waiting for 2 StatefulSets to receive hash2: %v", err)
	}

	time.Sleep(300 * time.Millisecond)
	stsList, err = listActiveNamespacedStatefulSets(ctx, c, false)
	if err != nil {
		t.Fatalf("failed to list StatefulSets: %v", err)
	}
	onHash2, onHash1 := countStatefulSetsWithCCHash(stsList, hash2)
	if len(onHash2) != 2 || len(onHash1) != 2 {
		t.Fatalf("expected 2 StatefulSets on hash2 and 2 on hash1, got %d and %d", len(onHash2), len(onHash1))
	}

	// Roll back to hash1 while the 2 hash2 StatefulSets remain unready: both stalled StatefulSets must roll back immediately.
	if err := c.Get(ctx, client.ObjectKeyFromObject(cc), cc); err != nil {
		t.Fatalf("failed to get ConfigConnector for rollback: %v", err)
	}
	cc.Spec.Experiments.ResourceSettings.Resources = []corev1beta1.ResourceFilter{
		{Group: ptr.To("storage.cnrm.cloud.google.com"), Kind: ptr.To("StorageBucket")},
	}
	if err := c.Update(ctx, cc); err != nil {
		t.Fatalf("failed to roll back ConfigConnector to hash1: %v", err)
	}
	if err := wait.PollUntilContextTimeout(ctx, 50*time.Millisecond, 30*time.Second, true, func(ctx context.Context) (bool, error) {
		stsList, err := listActiveNamespacedStatefulSets(ctx, c, false)
		if err != nil {
			return false, err
		}
		rolledBack, _ := countStatefulSetsWithCCHash(stsList, hash1)
		return len(rolledBack) == len(tenantNamespaces), nil
	}); err != nil {
		t.Fatalf("timed out waiting for stalled StatefulSets to roll back to hash1: %v", err)
	}
	stsList, err = listActiveNamespacedStatefulSets(ctx, c, false)
	if err != nil {
		t.Fatalf("failed to list StatefulSets after rollback: %v", err)
	}
	for _, sts := range stsList {
		if !isStatefulSetRolloutComplete(&sts) {
			markStatefulSetReady(ctx, t, c, client.ObjectKeyFromObject(&sts))
		}
	}

	// Phase B (Roll-forward recovery): hash1 -> hash2 (2 stalled, 2 protected on hash1) -> hash3.
	if err := c.Get(ctx, client.ObjectKeyFromObject(cc), cc); err != nil {
		t.Fatalf("failed to get ConfigConnector: %v", err)
	}
	cc.Spec.Experiments.ResourceSettings.Resources = []corev1beta1.ResourceFilter{
		{Group: ptr.To("pubsub.cnrm.cloud.google.com"), Kind: ptr.To("PubSubTopic")},
	}
	if err := c.Update(ctx, cc); err != nil {
		t.Fatalf("failed to update ConfigConnector to hash2 (phase B): %v", err)
	}

	if err := wait.PollUntilContextTimeout(ctx, 50*time.Millisecond, 30*time.Second, true, func(ctx context.Context) (bool, error) {
		stsList, err := listActiveNamespacedStatefulSets(ctx, c, false)
		if err != nil {
			return false, err
		}
		updated, _ := countStatefulSetsWithCCHash(stsList, hash2)
		return len(updated) >= 2, nil
	}); err != nil {
		t.Fatalf("timed out waiting for 2 StatefulSets to receive hash2 (phase B): %v", err)
	}

	time.Sleep(300 * time.Millisecond)
	stsList, err = listActiveNamespacedStatefulSets(ctx, c, false)
	if err != nil {
		t.Fatalf("failed to list StatefulSets: %v", err)
	}
	onHash2, onHash1 = countStatefulSetsWithCCHash(stsList, hash2)
	if len(onHash2) != 2 || len(onHash1) != 2 {
		t.Fatalf("expected 2 StatefulSets on hash2 and 2 on hash1, got %d and %d", len(onHash2), len(onHash1))
	}

	// Leave the 2 hash2 StatefulSets unready (simulating a stalled rollout) and roll forward to hash3.
	if err := c.Get(ctx, client.ObjectKeyFromObject(cc), cc); err != nil {
		t.Fatalf("failed to get ConfigConnector: %v", err)
	}
	cc.Spec.Experiments.ResourceSettings.Resources = []corev1beta1.ResourceFilter{
		{Group: ptr.To("bigquery.cnrm.cloud.google.com"), Kind: ptr.To("BigQueryDataset")},
	}
	if err := c.Update(ctx, cc); err != nil {
		t.Fatalf("failed to update ConfigConnector to hash3: %v", err)
	}
	hash3 := controllers.ComputeCCConfigHash(cc)

	// The 2 already-unavailable StatefulSets must update to hash3 immediately (self-healing),
	// while the 2 healthy hash1 StatefulSets must remain untouched until the first 2 become Ready.
	if err := wait.PollUntilContextTimeout(ctx, 50*time.Millisecond, 30*time.Second, true, func(ctx context.Context) (bool, error) {
		stsList, err := listActiveNamespacedStatefulSets(ctx, c, false)
		if err != nil {
			return false, err
		}
		onHash3, _ := countStatefulSetsWithCCHash(stsList, hash3)
		return len(onHash3) >= 2, nil
	}); err != nil {
		t.Fatalf("timed out waiting for the 2 unavailable StatefulSets to roll forward to hash3: %v", err)
	}

	time.Sleep(300 * time.Millisecond)
	stsList, err = listActiveNamespacedStatefulSets(ctx, c, false)
	if err != nil {
		t.Fatalf("failed to list StatefulSets: %v", err)
	}
	onHash3, stillOld := countStatefulSetsWithCCHash(stsList, hash3)
	if len(onHash3) != 2 || len(stillOld) != 2 {
		t.Fatalf("expected exactly 2 healed StatefulSets on hash3 and 2 healthy StatefulSets still on hash1, got %d and %d", len(onHash3), len(stillOld))
	}
	for _, sts := range stillOld {
		if got := sts.Spec.Template.Annotations[k8s.CCConfigHashAnnotation]; got != hash1 {
			t.Errorf("expected protected healthy StatefulSet %s to still be on hash1 (%s), got %s", sts.Name, hash1, got)
		}
	}

	// Mark the 2 healed hash3 StatefulSets Ready -> the remaining 2 StatefulSets should now roll out to hash3.
	for _, sts := range onHash3 {
		markStatefulSetReady(ctx, t, c, client.ObjectKeyFromObject(&sts))
	}

	if err := wait.PollUntilContextTimeout(ctx, 50*time.Millisecond, 30*time.Second, true, func(ctx context.Context) (bool, error) {
		stsList, err := listActiveNamespacedStatefulSets(ctx, c, false)
		if err != nil {
			return false, err
		}
		converged, _ := countStatefulSetsWithCCHash(stsList, hash3)
		return len(converged) == len(tenantNamespaces), nil
	}); err != nil {
		t.Fatalf("timed out waiting for remaining StatefulSets to converge to hash3: %v", err)
	}
}

func TestGradualRollout_DedicatedManagerNamespaceAndDeferredLocalEdit(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	mgr, stop := testmain.StartTestManagerFromNewTestEnv()
	defer stop()

	opt := &ReconcilerOptions{
		RepoPath:                  "../../../channels",
		ManagerNamespaceIsolation: k8s.ManagerNamespaceIsolationDedicated,
	}
	r, err := newReconciler(mgr, opt)
	if err != nil {
		t.Fatalf("newReconciler failed: %v", err)
	}
	r.rolloutRequeueInterval = 50 * time.Millisecond
	r.rolloutCoordinator.listCacheTTL = 0
	if err := addReconciler(mgr, r, true); err != nil {
		t.Fatalf("addReconciler failed: %v", err)
	}

	c := mgr.GetClient()
	tenants := []struct {
		ns        string
		managerNS string
	}{
		{ns: "tenant-a", managerNS: "mgr-a"},
		{ns: "tenant-b", managerNS: "mgr-b"},
		{ns: "tenant-c", managerNS: "mgr-c"},
	}

	for _, ns := range []string{k8s.OperatorSystemNamespace, k8s.CNRMSystemNamespace} {
		if err := c.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: ns}}); err != nil {
			t.Fatalf("failed to create system namespace %q: %v", ns, err)
		}
	}
	tenantNamespaces := make([]string, 0, len(tenants))
	for _, tc := range tenants {
		tenantNamespaces = append(tenantNamespaces, tc.ns)
		if err := c.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: tc.ns}}); err != nil {
			t.Fatalf("failed to create tenant namespace %q: %v", tc.ns, err)
		}
	}

	cc := &corev1beta1.ConfigConnector{
		ObjectMeta: metav1.ObjectMeta{Name: corev1beta1.ConfigConnectorAllowedName},
		Spec: corev1beta1.ConfigConnectorSpec{
			Mode: k8s.NamespacedMode,
			Experiments: &corev1beta1.CCExperiments{
				RolloutStrategy: &corev1beta1.RolloutStrategy{
					MaxUnavailable: ptr.To(intstr.FromInt32(1)),
				},
				ResourceSettings: &corev1beta1.ResourceSettings{
					Mode: corev1beta1.ResourceSettingsModeInclude,
					Resources: []corev1beta1.ResourceFilter{
						{Group: ptr.To("storage.cnrm.cloud.google.com"), Kind: ptr.To("StorageBucket")},
					},
				},
			},
		},
	}
	if err := c.Create(ctx, cc); err != nil {
		t.Fatalf("failed to create ConfigConnector: %v", err)
	}
	hash1 := controllers.ComputeCCConfigHash(cc)

	for _, tc := range tenants {
		ccc := &corev1beta1.ConfigConnectorContext{
			ObjectMeta: metav1.ObjectMeta{
				Name:      corev1beta1.ConfigConnectorContextAllowedName,
				Namespace: tc.ns,
			},
			Spec: corev1beta1.ConfigConnectorContextSpec{
				GoogleServiceAccount: fmt.Sprintf("sa-%s@example.iam.gserviceaccount.com", tc.ns),
				ManagerNamespace:     tc.managerNS,
			},
		}
		if err := c.Create(ctx, ccc); err != nil {
			t.Fatalf("failed to create CCC in %s: %v", tc.ns, err)
		}
	}

	waitForInitialStatefulSetsAndHealthyCCCs(ctx, t, c, tenantNamespaces, hash1, true)

	stsList, err := listActiveNamespacedStatefulSets(ctx, c, true)
	if err != nil {
		t.Fatalf("failed to list dedicated StatefulSets: %v", err)
	}
	for _, sts := range stsList {
		markStatefulSetReady(ctx, t, c, client.ObjectKeyFromObject(&sts))
	}

	// Trigger global resourceSettings update (hash1 -> hash2).
	if err := c.Get(ctx, client.ObjectKeyFromObject(cc), cc); err != nil {
		t.Fatalf("failed to get ConfigConnector: %v", err)
	}
	cc.Spec.Experiments.ResourceSettings.Resources = append(cc.Spec.Experiments.ResourceSettings.Resources,
		corev1beta1.ResourceFilter{Group: ptr.To("pubsub.cnrm.cloud.google.com"), Kind: ptr.To("PubSubTopic")},
	)
	if err := c.Update(ctx, cc); err != nil {
		t.Fatalf("failed to update ConfigConnector: %v", err)
	}
	hash2 := controllers.ComputeCCConfigHash(cc)

	// Wait for exactly 1 dedicated-namespace StatefulSet to receive hash2.
	var updatedSts, deferredSts []appsv1.StatefulSet
	if err := wait.PollUntilContextTimeout(ctx, 50*time.Millisecond, 30*time.Second, true, func(ctx context.Context) (bool, error) {
		stsList, err := listActiveNamespacedStatefulSets(ctx, c, true)
		if err != nil {
			return false, err
		}
		updatedSts, deferredSts = countStatefulSetsWithCCHash(stsList, hash2)
		return len(updatedSts) >= 1, nil
	}); err != nil {
		t.Fatalf("timed out waiting for first dedicated-namespace StatefulSet to update: %v", err)
	}

	time.Sleep(300 * time.Millisecond)
	stsList, err = listActiveNamespacedStatefulSets(ctx, c, true)
	if err != nil {
		t.Fatalf("failed to list dedicated StatefulSets: %v", err)
	}
	updatedSts, deferredSts = countStatefulSetsWithCCHash(stsList, hash2)
	if len(updatedSts) != 1 || len(deferredSts) != 2 {
		t.Fatalf("expected 1 updated and 2 deferred dedicated StatefulSets, got %d and %d", len(updatedSts), len(deferredSts))
	}

	// Edit a deferred CCC's GoogleServiceAccount while global rollout is blocked AND create a
	// NamespacedControllerResource in the same namespace:
	// - Its ServiceAccount must update immediately.
	// - Its StatefulSet must remain on hash1.
	// - Its NamespacedControllerResource must NOT be falsely stamped Healthy=true while deferred (MF-3).
	deferredNS := deferredSts[0].Labels[k8s.NamespacedComponentLabel]
	deferredMgrNS := deferredSts[0].Namespace
	ncr := &customizev1beta1.NamespacedControllerResource{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "cnrm-controller-manager",
			Namespace: deferredNS,
		},
		Spec: customizev1beta1.NamespacedControllerResourceSpec{
			Containers: []customizev1beta1.ContainerResourceSpec{
				{
					Name: k8s.CNRMManagerContainerName,
					Resources: customizev1beta1.ResourceRequirements{
						Requests: corev1.ResourceList{
							corev1.ResourceMemory: resource.MustParse("512Mi"),
						},
					},
				},
			},
		},
	}
	if err := c.Create(ctx, ncr); err != nil {
		t.Fatalf("failed to create NamespacedControllerResource in deferred namespace %s: %v", deferredNS, err)
	}

	deferredCCC := &corev1beta1.ConfigConnectorContext{}
	if err := c.Get(ctx, types.NamespacedName{Namespace: deferredNS, Name: corev1beta1.ConfigConnectorContextAllowedName}, deferredCCC); err != nil {
		t.Fatalf("failed to get deferred CCC %s: %v", deferredNS, err)
	}
	newGSA := "updated-gsa@example.iam.gserviceaccount.com"
	deferredCCC.Spec.GoogleServiceAccount = newGSA
	if err := c.Update(ctx, deferredCCC); err != nil {
		t.Fatalf("failed to update deferred CCC GSA: %v", err)
	}

	if err := wait.PollUntilContextTimeout(ctx, 50*time.Millisecond, 30*time.Second, true, func(ctx context.Context) (bool, error) {
		sa := &corev1.ServiceAccount{}
		if err := c.Get(ctx, types.NamespacedName{Namespace: deferredMgrNS, Name: k8s.ServiceAccountNamePrefix + deferredNS}, sa); err != nil {
			return false, err
		}
		return sa.Annotations[k8s.WorkloadIdentityAnnotation] == newGSA, nil
	}); err != nil {
		t.Fatalf("expected ServiceAccount for deferred CCC %s to update immediately while StatefulSet rollout is deferred: %v", deferredNS, err)
	}

	// Confirm the deferred StatefulSet was NOT prematurely updated to hash2 and NCR status was NOT falsely stamped Healthy=true.
	recheckedSts := &appsv1.StatefulSet{}
	if err := c.Get(ctx, client.ObjectKeyFromObject(&deferredSts[0]), recheckedSts); err != nil {
		t.Fatalf("failed to re-fetch deferred StatefulSet: %v", err)
	}
	if got := recheckedSts.Spec.Template.Annotations[k8s.CCConfigHashAnnotation]; got != hash1 {
		t.Fatalf("expected deferred StatefulSet %v to remain on hash1 (%s) during local CCC edit, got %s", client.ObjectKeyFromObject(recheckedSts), hash1, got)
	}
	recheckedNCR := &customizev1beta1.NamespacedControllerResource{}
	if err := c.Get(ctx, client.ObjectKeyFromObject(ncr), recheckedNCR); err != nil {
		t.Fatalf("failed to re-fetch NamespacedControllerResource: %v", err)
	}
	if recheckedNCR.Status.Healthy {
		t.Fatalf("expected NamespacedControllerResource in deferred namespace %s NOT to be marked Healthy=true before StatefulSet updates, got %+v", deferredNS, recheckedNCR.Status)
	}

	// Delete the second deferred CCC while global rollout is still blocked: deletion must not be gated.
	deletingNS := deferredSts[1].Labels[k8s.NamespacedComponentLabel]
	deletingCCC := &corev1beta1.ConfigConnectorContext{}
	if err := c.Get(ctx, types.NamespacedName{Namespace: deletingNS, Name: corev1beta1.ConfigConnectorContextAllowedName}, deletingCCC); err != nil {
		t.Fatalf("failed to get second deferred CCC %s: %v", deletingNS, err)
	}
	if err := c.Delete(ctx, deletingCCC); err != nil {
		t.Fatalf("failed to delete deferred CCC %s: %v", deletingNS, err)
	}
	if err := wait.PollUntilContextTimeout(ctx, 50*time.Millisecond, 30*time.Second, true, func(ctx context.Context) (bool, error) {
		check := &corev1beta1.ConfigConnectorContext{}
		err := c.Get(ctx, types.NamespacedName{Namespace: deletingNS, Name: corev1beta1.ConfigConnectorContextAllowedName}, check)
		if apierrors.IsNotFound(err) {
			return true, nil
		}
		return false, err
	}); err != nil {
		t.Fatalf("expected deferred ConfigConnectorContext %s to finalize deletion without waiting for rollout slot: %v", deletingNS, err)
	}

	// Mark rolling StatefulSets Ready until the remaining 2 active StatefulSets converge to hash2.
	remainingCount := len(tenants) - 1
	for wave := 1; wave <= remainingCount; wave++ {
		if err := wait.PollUntilContextTimeout(ctx, 50*time.Millisecond, 30*time.Second, true, func(ctx context.Context) (bool, error) {
			stsList, err := listActiveNamespacedStatefulSets(ctx, c, true)
			if err != nil {
				return false, err
			}
			for _, sts := range stsList {
				if sts.Spec.Template.Annotations[k8s.CCConfigHashAnnotation] == hash2 && !isStatefulSetRolloutComplete(&sts) {
					markStatefulSetReady(ctx, t, c, client.ObjectKeyFromObject(&sts))
				}
			}
			converged, _ := countStatefulSetsWithCCHash(stsList, hash2)
			return len(converged) >= wave, nil
		}); err != nil {
			t.Fatalf("dedicated wave %d failed: %v", wave, err)
		}
	}

	// Once deferredNS acquires its rollout slot and updates its StatefulSet, its NamespacedControllerResource becomes Healthy=true.
	if err := wait.PollUntilContextTimeout(ctx, 50*time.Millisecond, 30*time.Second, true, func(ctx context.Context) (bool, error) {
		got := &customizev1beta1.NamespacedControllerResource{}
		if err := c.Get(ctx, client.ObjectKeyFromObject(ncr), got); err != nil {
			return false, err
		}
		return got.Status.Healthy && got.Status.ObservedGeneration == got.Generation, nil
	}); err != nil {
		t.Fatalf("expected NamespacedControllerResource in %s to become Healthy=true once rollout slot was acquired: %v", deferredNS, err)
	}
}

func TestGradualRollout_DefaultStrategyAndLiveTuningTo100Percent(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	mgr, stop := testmain.StartTestManagerFromNewTestEnv()
	defer stop()

	opt := &ReconcilerOptions{
		RepoPath: "../../../channels",
	}
	r, err := newReconciler(mgr, opt)
	if err != nil {
		t.Fatalf("newReconciler failed: %v", err)
	}
	r.rolloutRequeueInterval = 50 * time.Millisecond
	// Exercise non-zero listCacheTTL end-to-end with cached snapshots.
	r.rolloutCoordinator.listCacheTTL = 100 * time.Millisecond
	if err := addReconciler(mgr, r, true); err != nil {
		t.Fatalf("addReconciler failed: %v", err)
	}

	c := mgr.GetClient()
	tenantNamespaces := []string{"def-a", "def-b", "def-c"}
	for _, ns := range append([]string{k8s.OperatorSystemNamespace, k8s.CNRMSystemNamespace}, tenantNamespaces...) {
		if err := c.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: ns}}); err != nil {
			t.Fatalf("failed to create namespace %q: %v", ns, err)
		}
	}

	// Omit RolloutStrategy completely to test default ("10%", min 1).
	cc := &corev1beta1.ConfigConnector{
		ObjectMeta: metav1.ObjectMeta{Name: corev1beta1.ConfigConnectorAllowedName},
		Spec: corev1beta1.ConfigConnectorSpec{
			Mode: k8s.NamespacedMode,
			Experiments: &corev1beta1.CCExperiments{
				ResourceSettings: &corev1beta1.ResourceSettings{
					Mode: corev1beta1.ResourceSettingsModeInclude,
					Resources: []corev1beta1.ResourceFilter{
						{Group: ptr.To("storage.cnrm.cloud.google.com"), Kind: ptr.To("StorageBucket")},
					},
				},
			},
		},
	}
	if err := c.Create(ctx, cc); err != nil {
		t.Fatalf("failed to create ConfigConnector: %v", err)
	}
	hash1 := controllers.ComputeCCConfigHash(cc)

	for _, ns := range tenantNamespaces {
		ccc := &corev1beta1.ConfigConnectorContext{
			ObjectMeta: metav1.ObjectMeta{
				Name:      corev1beta1.ConfigConnectorContextAllowedName,
				Namespace: ns,
			},
			Spec: corev1beta1.ConfigConnectorContextSpec{
				GoogleServiceAccount: fmt.Sprintf("sa-%s@example.iam.gserviceaccount.com", ns),
			},
		}
		if err := c.Create(ctx, ccc); err != nil {
			t.Fatalf("failed to create ConfigConnectorContext in %s: %v", ns, err)
		}
	}

	waitForInitialStatefulSetsAndHealthyCCCs(ctx, t, c, tenantNamespaces, hash1, false)

	stsList, err := listActiveNamespacedStatefulSets(ctx, c, false)
	if err != nil {
		t.Fatalf("failed to list StatefulSets: %v", err)
	}
	for _, sts := range stsList {
		markStatefulSetReady(ctx, t, c, client.ObjectKeyFromObject(&sts))
	}

	// Update resourceSettings (hash1 -> hash2): with default 10% (min 1), only 1 StatefulSet updates.
	if err := c.Get(ctx, client.ObjectKeyFromObject(cc), cc); err != nil {
		t.Fatalf("failed to get ConfigConnector: %v", err)
	}
	cc.Spec.Experiments.ResourceSettings.Resources = append(cc.Spec.Experiments.ResourceSettings.Resources,
		corev1beta1.ResourceFilter{Group: ptr.To("pubsub.cnrm.cloud.google.com"), Kind: ptr.To("PubSubTopic")},
	)
	if err := c.Update(ctx, cc); err != nil {
		t.Fatalf("failed to update ConfigConnector: %v", err)
	}
	hash2 := controllers.ComputeCCConfigHash(cc)

	if err := wait.PollUntilContextTimeout(ctx, 50*time.Millisecond, 30*time.Second, true, func(ctx context.Context) (bool, error) {
		stsList, err := listActiveNamespacedStatefulSets(ctx, c, false)
		if err != nil {
			return false, err
		}
		updated, _ := countStatefulSetsWithCCHash(stsList, hash2)
		return len(updated) >= 1, nil
	}); err != nil {
		t.Fatalf("timed out waiting for first StatefulSet under default rolloutStrategy: %v", err)
	}

	time.Sleep(300 * time.Millisecond)
	stsList, err = listActiveNamespacedStatefulSets(ctx, c, false)
	if err != nil {
		t.Fatalf("failed to list StatefulSets: %v", err)
	}
	updated, remaining := countStatefulSetsWithCCHash(stsList, hash2)
	if len(updated) != 1 || len(remaining) != 2 {
		t.Fatalf("expected 1 updated and 2 deferred StatefulSets under default rolloutStrategy, got %d and %d", len(updated), len(remaining))
	}
	firstGen := updated[0].Generation
	firstKey := client.ObjectKeyFromObject(&updated[0])

	// Tune maxUnavailable to "100%" mid-rollout without changing resourceSettings:
	// the 2 deferred StatefulSets should immediately roll out even while the first is still not ready,
	// and the first StatefulSet's generation must NOT advance again (hash2 unchanged).
	if err := c.Get(ctx, client.ObjectKeyFromObject(cc), cc); err != nil {
		t.Fatalf("failed to get ConfigConnector: %v", err)
	}
	cc.Spec.Experiments.RolloutStrategy = &corev1beta1.RolloutStrategy{
		MaxUnavailable: ptr.To(intstr.FromString("100%")),
	}
	if err := c.Update(ctx, cc); err != nil {
		t.Fatalf("failed to update ConfigConnector rolloutStrategy: %v", err)
	}

	if err := wait.PollUntilContextTimeout(ctx, 50*time.Millisecond, 30*time.Second, true, func(ctx context.Context) (bool, error) {
		stsList, err := listActiveNamespacedStatefulSets(ctx, c, false)
		if err != nil {
			return false, err
		}
		converged, _ := countStatefulSetsWithCCHash(stsList, hash2)
		return len(converged) == len(tenantNamespaces), nil
	}); err != nil {
		t.Fatalf("expected remaining StatefulSets to roll out immediately after raising maxUnavailable to 100%%: %v", err)
	}

	firstStsAfter := &appsv1.StatefulSet{}
	if err := c.Get(ctx, firstKey, firstStsAfter); err != nil {
		t.Fatalf("failed to re-fetch first StatefulSet: %v", err)
	}
	if firstStsAfter.Generation != firstGen {
		t.Errorf("expected first StatefulSet generation to remain %d when only rolloutStrategy changed, got %d", firstGen, firstStsAfter.Generation)
	}
}
