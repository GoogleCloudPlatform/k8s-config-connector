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
	"sync/atomic"
	"testing"
	"time"

	corev1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/operator/pkg/apis/core/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/operator/pkg/controllers"
	"github.com/GoogleCloudPlatform/k8s-config-connector/operator/pkg/k8s"
	testmain "github.com/GoogleCloudPlatform/k8s-config-connector/operator/pkg/test/main"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/intstr"
	"k8s.io/apimachinery/pkg/util/wait"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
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
	listCalls atomic.Int64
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

func TestRolloutCoordinator_ConcurrencyAndLifecycle(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	scheme := runtime.NewScheme()
	if err := appsv1.AddToScheme(scheme); err != nil {
		t.Fatalf("failed to add appsv1 to scheme: %v", err)
	}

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
					MaxUnavailable: ptr.To(intstr.FromInt(2)),
				},
			},
		},
	}

	rc := NewRolloutCoordinator()
	fakeClock := time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)
	rc.now = func() time.Time { return fakeClock }

	// 1. Concurrent contention: 10 goroutines request slots simultaneously with maxUnavailable=2.
	var wg sync.WaitGroup
	var allowedCount atomic.Int32
	claimedKeys := make(chan types.NamespacedName, 10)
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
					claimedKeys <- client.ObjectKeyFromObject(sts)
				}
			}
		}()
	}
	wg.Wait()
	close(claimedKeys)

	if got := allowedCount.Load(); got != 2 {
		t.Fatalf("expected exactly 2 concurrent slots allowed (maxUnavailable=2), got %d", got)
	}
	// List cache should have coalesced all 10 concurrent checks into a single List call.
	if got := countingClient.listCalls.Load(); got != 1 {
		t.Errorf("expected 1 API List call due to snapshot caching, got %d", got)
	}

	// 2. Releasing a claimed slot (e.g., on apply failure) invalidates cache and frees the slot immediately.
	firstClaimed := <-claimedKeys
	rc.Release(firstClaimed)

	// Find an unclaimed StatefulSet and verify it can now acquire the freed slot.
	secondClaimed := <-claimedKeys
	var nextSts *appsv1.StatefulSet
	for _, sts := range statefulSets {
		key := client.ObjectKeyFromObject(sts)
		if key != firstClaimed && key != secondClaimed {
			nextSts = sts
			break
		}
	}
	dec, err := rc.TryAcquireSlot(ctx, countingClient, cc, nextSts, "hash-new", k8s.ManagerNamespaceIsolationShared)
	if err != nil {
		t.Fatalf("unexpected error acquiring freed slot: %v", err)
	}
	if !dec.Allowed || !dec.Claimed {
		t.Fatalf("expected freed slot to be acquired, got %+v", dec)
	}

	// 3. Stale inFlight entries expire after inFlightTTL even without explicit Release.
	fakeClock = fakeClock.Add(rc.inFlightTTL + time.Second)
	var anotherSts *appsv1.StatefulSet
	for _, sts := range statefulSets {
		key := client.ObjectKeyFromObject(sts)
		if key != firstClaimed && key != secondClaimed && key != client.ObjectKeyFromObject(nextSts) {
			anotherSts = sts
			break
		}
	}
	dec, err = rc.TryAcquireSlot(ctx, countingClient, cc, anotherSts, "hash-new", k8s.ManagerNamespaceIsolationShared)
	if err != nil {
		t.Fatalf("unexpected error after TTL expiry: %v", err)
	}
	if !dec.Allowed {
		t.Fatalf("expected slot to be granted after stale inFlight TTL expiry, got %+v", dec)
	}
	rc.Release(client.ObjectKeyFromObject(anotherSts))

	// 4. Scaled-to-zero StatefulSet is allowed without claiming a rollout slot.
	zeroSts := makeFakeNamespacedStatefulSet(k8s.CNRMSystemNamespace, "ns-zero", "cnrm-controller-manager-zero", "hash-old", 1, true)
	zeroSts.Spec.Replicas = ptr.To(int32(0))
	dec, err = rc.TryAcquireSlot(ctx, countingClient, cc, zeroSts, "hash-new", k8s.ManagerNamespaceIsolationShared)
	if err != nil {
		t.Fatalf("unexpected error for zero-replica StatefulSet: %v", err)
	}
	if !dec.Allowed || dec.Claimed {
		t.Fatalf("expected Allowed=true, Claimed=false for zero-replica StatefulSet, got %+v", dec)
	}

	// 5. Already-unavailable StatefulSet is allowed immediately (self-healing), even when budget is full.
	unreadySts := makeFakeNamespacedStatefulSet(k8s.CNRMSystemNamespace, "ns-broken", "cnrm-controller-manager-broken", "hash-bad", 2, false)
	dec, err = rc.TryAcquireSlot(ctx, countingClient, cc, unreadySts, "hash-fixed", k8s.ManagerNamespaceIsolationShared)
	if err != nil {
		t.Fatalf("unexpected error for already-unavailable StatefulSet: %v", err)
	}
	if !dec.Allowed || !dec.Claimed {
		t.Fatalf("expected already-unavailable StatefulSet to be allowed for recovery, got %+v", dec)
	}
	rc.Release(client.ObjectKeyFromObject(unreadySts))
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
		{name: "int 1", val: intstr.FromInt(1)},
		{name: "int 5", val: intstr.FromInt(5)},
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
		{name: "int 0", val: intstr.FromInt(0)},
		{name: "int -1", val: intstr.FromInt(-1)},
		{name: "percent 0%", val: intstr.FromString("0%")},
		{name: "percent 01%", val: intstr.FromString("01%")},
		{name: "percent 101%", val: intstr.FromString("101%")},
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
}

func markStatefulSetReady(ctx context.Context, t *testing.T, c client.Client, key types.NamespacedName) {
	t.Helper()
	sts := &appsv1.StatefulSet{}
	if err := c.Get(ctx, key, sts); err != nil {
		t.Fatalf("failed to get StatefulSet %v: %v", key, err)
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
	if err := c.Status().Update(ctx, sts); err != nil {
		t.Fatalf("failed to update StatefulSet status %v: %v", key, err)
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
					MaxUnavailable: ptr.To(intstr.FromInt(1)),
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

	// Wait for all 4 StatefulSets to be created with hash1 and all CCCs to be healthy.
	if err := wait.PollUntilContextTimeout(ctx, 100*time.Millisecond, 60*time.Second, true, func(ctx context.Context) (bool, error) {
		stsList, err := listActiveNamespacedStatefulSets(ctx, c, false)
		if err != nil {
			return false, err
		}
		matching, _ := countStatefulSetsWithCCHash(stsList, hash1)
		if len(matching) != len(tenantNamespaces) {
			return false, nil
		}
		for _, ns := range tenantNamespaces {
			ccc := &corev1beta1.ConfigConnectorContext{}
			if err := c.Get(ctx, types.NamespacedName{Namespace: ns, Name: corev1beta1.ConfigConnectorContextAllowedName}, ccc); err != nil {
				return false, err
			}
			if !ccc.Status.Healthy {
				return false, nil
			}
		}
		return true, nil
	}); err != nil {
		t.Fatalf("timed out waiting for initial StatefulSets with hash1: %v", err)
	}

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
					MaxUnavailable: ptr.To(intstr.FromInt(2)),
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

	if err := wait.PollUntilContextTimeout(ctx, 100*time.Millisecond, 60*time.Second, true, func(ctx context.Context) (bool, error) {
		stsList, err := listActiveNamespacedStatefulSets(ctx, c, false)
		if err != nil {
			return false, err
		}
		matching, _ := countStatefulSetsWithCCHash(stsList, hash1)
		return len(matching) == len(tenantNamespaces), nil
	}); err != nil {
		t.Fatalf("timed out waiting for initial StatefulSets: %v", err)
	}

	stsList, err := listActiveNamespacedStatefulSets(ctx, c, false)
	if err != nil {
		t.Fatalf("failed to list StatefulSets: %v", err)
	}
	for _, sts := range stsList {
		markStatefulSetReady(ctx, t, c, client.ObjectKeyFromObject(&sts))
	}

	// Update to hash2 ("bad" config): exactly 2 StatefulSets should start rolling out while 2 remain protected on hash1.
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
	for _, tc := range tenants {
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
					MaxUnavailable: ptr.To(intstr.FromInt(1)),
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

	if err := wait.PollUntilContextTimeout(ctx, 100*time.Millisecond, 60*time.Second, true, func(ctx context.Context) (bool, error) {
		stsList, err := listActiveNamespacedStatefulSets(ctx, c, true)
		if err != nil {
			return false, err
		}
		matching, _ := countStatefulSetsWithCCHash(stsList, hash1)
		return len(matching) == len(tenants), nil
	}); err != nil {
		t.Fatalf("timed out waiting for dedicated-namespace StatefulSets: %v", err)
	}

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

	// Edit a deferred CCC's GoogleServiceAccount while global rollout is blocked:
	// its ServiceAccount must update immediately while its StatefulSet remains on hash1.
	deferredNS := deferredSts[0].Labels[k8s.NamespacedComponentLabel]
	deferredMgrNS := deferredSts[0].Namespace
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

	// Confirm the deferred StatefulSet was NOT prematurely updated to hash2 during the local GSA update.
	recheckedSts := &appsv1.StatefulSet{}
	if err := c.Get(ctx, client.ObjectKeyFromObject(&deferredSts[0]), recheckedSts); err != nil {
		t.Fatalf("failed to re-fetch deferred StatefulSet: %v", err)
	}
	if got := recheckedSts.Spec.Template.Annotations[k8s.CCConfigHashAnnotation]; got != hash1 {
		t.Fatalf("expected deferred StatefulSet %v to remain on hash1 (%s) during local CCC edit, got %s", client.ObjectKeyFromObject(recheckedSts), hash1, got)
	}

	// Mark rolling StatefulSets Ready until all 3 converge to hash2.
	for wave := 1; wave <= len(tenants); wave++ {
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
	r.rolloutCoordinator.listCacheTTL = 0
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

	if err := wait.PollUntilContextTimeout(ctx, 100*time.Millisecond, 60*time.Second, true, func(ctx context.Context) (bool, error) {
		stsList, err := listActiveNamespacedStatefulSets(ctx, c, false)
		if err != nil {
			return false, err
		}
		matching, _ := countStatefulSetsWithCCHash(stsList, hash1)
		return len(matching) == len(tenantNamespaces), nil
	}); err != nil {
		t.Fatalf("timed out waiting for initial StatefulSets: %v", err)
	}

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
