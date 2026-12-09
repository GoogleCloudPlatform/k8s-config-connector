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

package tf

import (
	"context"
	"maps"
	"sync"
	"testing"

	corekccv1alpha1 "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/core/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/lifecyclehandler"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/k8s"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/krmtotf"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/servicemapping/servicemappingloader"
	"github.com/go-logr/logr"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	tfschema "github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/tools/record"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

type fakeTFBackend struct {
	mu          sync.Mutex
	exists      bool
	name        string
	description string
	labels      map[string]string
	createCount int
	updateCount int
	deleteCount int
}

func (b *fakeTFBackend) setExternalLabel(k, v string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.labels == nil {
		b.labels = make(map[string]string)
	}
	b.labels[k] = v
}

func (b *fakeTFBackend) snapshotLabels() map[string]string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return maps.Clone(b.labels)
}

func (b *fakeTFBackend) counts() (creates, updates, deletes int) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.createCount, b.updateCount, b.deleteCount
}

func newFakeTFProvider(backend *fakeTFBackend, labelsSchema *tfschema.Schema) (*tfschema.Provider, *corekccv1alpha1.ServiceMapping) {
	res := &tfschema.Resource{
		Schema: map[string]*tfschema.Schema{
			"name": {
				Type:     tfschema.TypeString,
				Required: true,
				ForceNew: true,
			},
			"description": {
				Type:     tfschema.TypeString,
				Optional: true,
			},
			"labels": labelsSchema,
		},
		Importer: &tfschema.ResourceImporter{
			StateContext: func(_ context.Context, d *tfschema.ResourceData, _ interface{}) ([]*tfschema.ResourceData, error) {
				if err := d.Set("name", d.Id()); err != nil {
					return nil, err
				}
				return []*tfschema.ResourceData{d}, nil
			},
		},
		ReadContext: func(_ context.Context, d *tfschema.ResourceData, _ interface{}) diag.Diagnostics {
			backend.mu.Lock()
			defer backend.mu.Unlock()
			if !backend.exists || backend.name != d.Id() {
				d.SetId("")
				return nil
			}
			_ = d.Set("name", backend.name)
			_ = d.Set("description", backend.description)
			_ = d.Set("labels", maps.Clone(backend.labels))
			return nil
		},
		CreateContext: func(_ context.Context, d *tfschema.ResourceData, _ interface{}) diag.Diagnostics {
			backend.mu.Lock()
			defer backend.mu.Unlock()
			backend.exists = true
			backend.name = d.Get("name").(string)
			backend.description = d.Get("description").(string)
			backend.labels = mapFromInterface(d.Get("labels"))
			backend.createCount++
			d.SetId(backend.name)
			return nil
		},
		UpdateContext: func(_ context.Context, d *tfschema.ResourceData, _ interface{}) diag.Diagnostics {
			backend.mu.Lock()
			defer backend.mu.Unlock()
			backend.description = d.Get("description").(string)
			backend.labels = mapFromInterface(d.Get("labels"))
			backend.updateCount++
			return nil
		},
		DeleteContext: func(_ context.Context, d *tfschema.ResourceData, _ interface{}) diag.Diagnostics {
			backend.mu.Lock()
			defer backend.mu.Unlock()
			backend.exists = false
			backend.deleteCount++
			d.SetId("")
			return nil
		},
	}

	provider := &tfschema.Provider{
		ResourcesMap: map[string]*tfschema.Resource{
			"google_test_bucket": res,
		},
	}
	sm := &corekccv1alpha1.ServiceMapping{
		Spec: corekccv1alpha1.ServiceMappingSpec{
			ServiceHostName: "test.googleapis.com",
			Version:         "v1beta1",
			Resources: []corekccv1alpha1.ResourceConfig{
				{
					Name:       "google_test_bucket",
					Kind:       "TestBucket",
					IDTemplate: "{{name}}",
					MetadataMapping: corekccv1alpha1.MetadataMapping{
						Name:   "name",
						Labels: "labels",
					},
				},
			},
		},
	}
	return provider, sm
}

func mapFromInterface(raw interface{}) map[string]string {
	res := make(map[string]string)
	m, ok := raw.(map[string]interface{})
	if !ok {
		return res
	}
	for k, v := range m {
		if s, ok := v.(string); ok {
			res[k] = s
		}
	}
	return res
}

func newTestTFReconciler(t *testing.T, kubeClient client.Client, provider *tfschema.Provider, sm *corekccv1alpha1.ServiceMapping) *Reconciler {
	t.Helper()
	smLoader := servicemappingloader.NewFromServiceMappings([]corekccv1alpha1.ServiceMapping{*sm})
	return &Reconciler{
		LifecycleHandler: lifecyclehandler.NewLifecycleHandler(kubeClient, record.NewFakeRecorder(100)),
		provider:         provider,
		smLoader:         smLoader,
		logger:           logr.Discard(),
		schemaRef: &k8s.SchemaReference{
			GVK: schema.GroupVersionKind{
				Group:   "test.cnrm.cloud.google.com",
				Version: "v1beta1",
				Kind:    "TestBucket",
			},
		},
	}
}

func newTestBucketUnstructured(name string, labels, annotations map[string]string, description string) *unstructured.Unstructured {
	u := &unstructured.Unstructured{
		Object: map[string]interface{}{
			"apiVersion": "test.cnrm.cloud.google.com/v1beta1",
			"kind":       "TestBucket",
			"spec": map[string]interface{}{
				"description": description,
			},
		},
	}
	u.SetName(name)
	u.SetNamespace("default")
	u.SetLabels(labels)
	u.SetAnnotations(annotations)
	return u
}

func syncObject(t *testing.T, ctx context.Context, r *Reconciler, sm *corekccv1alpha1.ServiceMapping, nn types.NamespacedName) *unstructured.Unstructured {
	t.Helper()
	updated, err := syncObjectWithErr(t, ctx, r, sm, nn)
	if err != nil {
		t.Fatalf("r.sync returned unexpected error: %v", err)
	}
	return updated
}

func syncObjectWithErr(t *testing.T, ctx context.Context, r *Reconciler, sm *corekccv1alpha1.ServiceMapping, nn types.NamespacedName) (*unstructured.Unstructured, error) {
	t.Helper()
	u := &unstructured.Unstructured{}
	u.SetGroupVersionKind(r.schemaRef.GVK)
	if err := r.Client.Get(ctx, nn, u); err != nil {
		t.Fatalf("failed to fetch unstructured %v: %v", nn, err)
	}
	krmRes, err := krmtotf.NewResource(u, sm, r.provider)
	if err != nil {
		t.Fatalf("krmtotf.NewResource failed: %v", err)
	}
	_, syncErr := r.sync(ctx, krmRes, r.provider.Meta())
	updated := &unstructured.Unstructured{}
	updated.SetGroupVersionKind(r.schemaRef.GVK)
	if err := r.Client.Get(ctx, nn, updated); err != nil {
		t.Fatalf("failed to fetch updated unstructured %v: %v", nn, err)
	}
	return updated, syncErr
}

func readyCondition(t *testing.T, u *unstructured.Unstructured) (status, reason string) {
	t.Helper()
	conds, found, err := unstructured.NestedSlice(u.Object, "status", "conditions")
	if err != nil || !found || len(conds) == 0 {
		t.Fatalf("expected status.conditions on object, got found=%v err=%v conds=%v", found, err, conds)
	}
	first := conds[0].(map[string]interface{})
	return first["status"].(string), first["reason"].(string)
}

func TestTFSync_LabelPreservationLifecycleAndZeroDiffNoOp(t *testing.T) {
	ctx := context.Background()

	for _, stateIntoSpec := range []string{k8s.StateMergeIntoSpec, k8s.StateAbsentInSpec} {
		t.Run("state-into-spec="+stateIntoSpec, func(t *testing.T) {
			backend := &fakeTFBackend{}
			provider, sm := newFakeTFProvider(backend, &tfschema.Schema{
				Type:     tfschema.TypeMap,
				Optional: true,
				Elem:     &tfschema.Schema{Type: tfschema.TypeString},
			})

			u := newTestBucketUnstructured(
				"bucket-merge",
				map[string]string{"app": "web"},
				map[string]string{
					k8s.LabelModeAnnotation:     k8s.LabelModeMerge,
					k8s.StateIntoSpecAnnotation: stateIntoSpec,
				},
				"v1",
			)
			kubeClient := fake.NewClientBuilder().WithScheme(runtime.NewScheme()).WithObjects(u).WithStatusSubresource(u).Build()
			reconciler := newTestTFReconciler(t, kubeClient, provider, sm)
			nn := types.NamespacedName{Namespace: "default", Name: "bucket-merge"}

			// 1. Create
			synced := syncObject(t, ctx, reconciler, sm, nn)
			if st, reason := readyCondition(t, synced); st != string(corev1.ConditionTrue) || reason != k8s.UpToDate {
				t.Fatalf("after Create: Ready=(%s, %s), want (True, UpToDate)", st, reason)
			}
			c, upd, _ := backend.counts()
			if c != 1 || upd != 0 {
				t.Fatalf("after Create: counts=(create:%d, update:%d), want (1, 0)", c, upd)
			}

			// 2. Out-of-band external label added in GCP -> reconcile MUST be ZERO-DIFF NO-OP!
			backend.setExternalLabel("finops", "team-a")
			synced = syncObject(t, ctx, reconciler, sm, nn)
			c, upd, _ = backend.counts()
			if c != 1 || upd != 0 {
				t.Fatalf("after out-of-band external label: counts=(create:%d, update:%d), want (1, 0) zero-diff no-op", c, upd)
			}
			if got := backend.snapshotLabels(); got["finops"] != "team-a" {
				t.Fatalf("external label 'finops' was not preserved: %v", got)
			}

			// 3. Update KRM spec + label -> Update runs and preserves external label!
			synced.SetLabels(map[string]string{"app": "web-v2"})
			_ = unstructured.SetNestedField(synced.Object, "v2", "spec", "description")
			if err := kubeClient.Update(ctx, synced); err != nil {
				t.Fatalf("failed updating k8s object: %v", err)
			}
			synced = syncObject(t, ctx, reconciler, sm, nn)
			c, upd, _ = backend.counts()
			if c != 1 || upd != 1 {
				t.Fatalf("after KRM update: counts=(create:%d, update:%d), want (1, 1)", c, upd)
			}
			wantLive := map[string]string{
				"app":             "web-v2",
				"finops":          "team-a",
				"managed-by-cnrm": "true",
			}
			if got := backend.snapshotLabels(); !maps.Equal(got, wantLive) {
				t.Fatalf("after KRM update: live labels = %v, want %v", got, wantLive)
			}

			// 4. Steady-state reconcile -> ZERO-DIFF NO-OP!
			synced = syncObject(t, ctx, reconciler, sm, nn)
			c, upd, _ = backend.counts()
			if c != 1 || upd != 1 {
				t.Fatalf("after steady-state reconcile: counts=(create:%d, update:%d), want (1, 1) zero-diff no-op", c, upd)
			}

			// 5. Verify ZERO leakage into K8s metadata.labels or spec.
			if _, leaked := synced.GetLabels()["finops"]; leaked {
				t.Errorf("external label 'finops' leaked into K8s metadata.labels: %v", synced.GetLabels())
			}
			if specMap, _, _ := unstructured.NestedMap(synced.Object, "spec"); specMap != nil {
				if _, leaked := specMap["labels"]; leaked {
					t.Errorf("external labels leaked into K8s spec: %v", specMap)
				}
			}
		})
	}
}

func TestTFSync_ComputedAndForceNewSchemasZeroDiffNoOp(t *testing.T) {
	ctx := context.Background()

	tests := []struct {
		name         string
		labelsSchema *tfschema.Schema
	}{
		{
			name: "Optional+Computed labels schema (StorageBucket/SQLInstance pattern)",
			labelsSchema: &tfschema.Schema{
				Type:     tfschema.TypeMap,
				Optional: true,
				Computed: true,
				Elem:     &tfschema.Schema{Type: tfschema.TypeString},
			},
		},
		{
			name: "Optional+ForceNew labels schema (ComputeInstanceTemplate pattern)",
			labelsSchema: &tfschema.Schema{
				Type:     tfschema.TypeMap,
				Optional: true,
				ForceNew: true,
				Elem:     &tfschema.Schema{Type: tfschema.TypeString},
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			backend := &fakeTFBackend{
				exists:      true,
				name:        "adopted-bucket",
				description: "v1",
				labels: map[string]string{
					"app":             "web",
					"finops":          "team-a",
					"managed-by-cnrm": "true",
				},
			}
			provider, sm := newFakeTFProvider(backend, tc.labelsSchema)
			u := newTestBucketUnstructured(
				"adopted-bucket",
				map[string]string{"app": "web"},
				map[string]string{k8s.LabelModeAnnotation: k8s.LabelModeMerge},
				"v1",
			)
			kubeClient := fake.NewClientBuilder().WithScheme(runtime.NewScheme()).WithObjects(u).WithStatusSubresource(u).Build()
			reconciler := newTestTFReconciler(t, kubeClient, provider, sm)
			nn := types.NamespacedName{Namespace: "default", Name: "adopted-bucket"}

			// Must be UpToDate zero-diff no-op (and no ImmutableFieldsMutationError for ForceNew!).
			synced := syncObject(t, ctx, reconciler, sm, nn)
			if st, reason := readyCondition(t, synced); st != string(corev1.ConditionTrue) || reason != k8s.UpToDate {
				t.Fatalf("Ready=(%s, %s), want (True, UpToDate)", st, reason)
			}
			c, upd, _ := backend.counts()
			if c != 0 || upd != 0 {
				t.Fatalf("expected zero writes, got create=%d update=%d", c, upd)
			}
		})
	}
}

func TestTFSync_InvalidAnnotationFailsClosedAndDeleteStillSucceeds(t *testing.T) {
	ctx := context.Background()

	backend := &fakeTFBackend{
		exists:      true,
		name:        "bad-ann-bucket",
		description: "v1",
		labels: map[string]string{
			"finops":          "team-a",
			"managed-by-cnrm": "true",
		},
	}
	provider, sm := newFakeTFProvider(backend, &tfschema.Schema{
		Type:     tfschema.TypeMap,
		Optional: true,
		Elem:     &tfschema.Schema{Type: tfschema.TypeString},
	})
	u := newTestBucketUnstructured(
		"bad-ann-bucket",
		map[string]string{"app": "web"},
		map[string]string{k8s.LabelModeAnnotation: "invalid-value"},
		"v1",
	)
	u.SetFinalizers([]string{k8s.ControllerFinalizerName})
	kubeClient := fake.NewClientBuilder().WithScheme(runtime.NewScheme()).WithObjects(u).WithStatusSubresource(u).Build()
	reconciler := newTestTFReconciler(t, kubeClient, provider, sm)
	nn := types.NamespacedName{Namespace: "default", Name: "bad-ann-bucket"}

	// 1. Update with invalid annotation -> returns error, sets Ready=False, Reason=UpdateFailed, zero writes, GCP labels untouched!
	synced, syncErr := syncObjectWithErr(t, ctx, reconciler, sm, nn)
	if syncErr == nil {
		t.Fatalf("expected error from r.sync on invalid label policy annotation, got nil")
	}
	if st, reason := readyCondition(t, synced); st != string(corev1.ConditionFalse) || reason != k8s.UpdateFailed {
		t.Fatalf("invalid annotation Ready=(%s, %s), want (False, UpdateFailed)", st, reason)
	}
	c, upd, del := backend.counts()
	if c != 0 || upd != 0 || del != 0 {
		t.Fatalf("invalid annotation should not mutate GCP: counts=(%d, %d, %d)", c, upd, del)
	}
	if got := backend.snapshotLabels(); got["finops"] != "team-a" {
		t.Fatalf("GCP labels altered on invalid annotation: %v", got)
	}

	// 2. Delete with invalid annotation -> succeeds cleanly!
	if err := kubeClient.Delete(ctx, synced); err != nil {
		t.Fatalf("failed to mark object for deletion: %v", err)
	}
	deletingObj := &unstructured.Unstructured{}
	deletingObj.SetGroupVersionKind(reconciler.schemaRef.GVK)
	if err := kubeClient.Get(ctx, nn, deletingObj); err != nil {
		t.Fatalf("failed to fetch deleting object: %v", err)
	}
	krmRes, err := krmtotf.NewResource(deletingObj, sm, reconciler.provider)
	if err != nil {
		t.Fatalf("krmtotf.NewResource for delete failed: %v", err)
	}
	if _, err := reconciler.sync(ctx, krmRes, reconciler.provider.Meta()); err != nil {
		t.Fatalf("Delete with invalid label-mode annotation failed: %v", err)
	}
	_, _, del = backend.counts()
	if del != 1 {
		t.Fatalf("expected 1 delete call on GCP backend, got %d", del)
	}
}
