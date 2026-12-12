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

package dclcontroller

import (
	"context"
	"fmt"
	"maps"
	"sync"
	"testing"

	mmdcl "github.com/GoogleCloudPlatform/declarative-resource-client-library/dcl"
	dclunstruct "github.com/GoogleCloudPlatform/declarative-resource-client-library/unstructured"
	corekccv1alpha1 "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/core/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/lifecyclehandler"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/dcl"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/dcl/conversion"
	dclmetadata "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/dcl/metadata"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/k8s"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/servicemapping/servicemappingloader"
	testdclschemaloader "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/test/dclschemaloader"
	"github.com/go-logr/logr"
	"github.com/nasa9084/go-openapi"
	"google.golang.org/api/googleapi"
	corev1 "k8s.io/api/core/v1"
	apiextensions "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/tools/record"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

type fakeDCLResource struct {
	mu          sync.Mutex
	stv         dclunstruct.ServiceTypeVersion
	labelsField string
	objects     map[string]*fakeDCLState
	applyCount  int
	deleteCount int
}

type fakeDCLState struct {
	project     string
	name        string
	description string
	labels      map[string]string
}

func (f *fakeDCLResource) reset() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.objects = make(map[string]*fakeDCLState)
	f.applyCount = 0
	f.deleteCount = 0
}

func (f *fakeDCLResource) setExternalLabel(name, k, v string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	st := f.objects[name]
	if st == nil {
		return
	}
	if st.labels == nil {
		st.labels = make(map[string]string)
	}
	st.labels[k] = v
}

func (f *fakeDCLResource) snapshotLabels(name string) map[string]string {
	f.mu.Lock()
	defer f.mu.Unlock()
	st := f.objects[name]
	if st == nil {
		return nil
	}
	return maps.Clone(st.labels)
}

func (f *fakeDCLResource) counts() (applies, deletes int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.applyCount, f.deleteCount
}

func (f *fakeDCLResource) STV() dclunstruct.ServiceTypeVersion { return f.stv }

func (f *fakeDCLResource) toResource(st *fakeDCLState) *dclunstruct.Resource {
	obj := map[string]interface{}{
		"project":     st.project,
		"name":        st.name,
		"description": st.description,
	}
	if f.labelsField != "" && len(st.labels) > 0 {
		lbls := make(map[string]interface{}, len(st.labels))
		for k, v := range st.labels {
			lbls[k] = v
		}
		obj[f.labelsField] = lbls
	}
	return &dclunstruct.Resource{
		STV:    f.stv,
		Object: obj,
	}
}

func extractStringMap(obj map[string]interface{}, field string) map[string]string {
	if field == "" {
		return nil
	}
	raw, ok := obj[field]
	if !ok || raw == nil {
		return nil
	}
	m, ok := raw.(map[string]interface{})
	if !ok {
		return nil
	}
	out := make(map[string]string, len(m))
	for k, v := range m {
		if s, ok := v.(string); ok {
			out[k] = s
		}
	}
	return out
}

func (f *fakeDCLResource) Get(_ context.Context, _ *mmdcl.Config, r *dclunstruct.Resource) (*dclunstruct.Resource, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	name, _ := r.Object["name"].(string)
	st, ok := f.objects[name]
	if !ok {
		return nil, &googleapi.Error{Code: 404, Message: "not found"}
	}
	return f.toResource(st), nil
}

func (f *fakeDCLResource) HasDiff(_ context.Context, _ *mmdcl.Config, r *dclunstruct.Resource, _ ...mmdcl.ApplyOption) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	name, _ := r.Object["name"].(string)
	st, ok := f.objects[name]
	if !ok {
		return true, nil
	}
	diffInfo := mmdcl.DiffInfo{OperationSelector: mmdcl.TriggersOperation("update")}
	desiredDesc, _ := r.Object["description"].(string)
	descDiffs, err := mmdcl.Diff(&desiredDesc, &st.description, diffInfo, mmdcl.FieldName{FieldName: "Description"})
	if err != nil {
		return false, err
	}
	if len(descDiffs) > 0 {
		return true, nil
	}
	if f.labelsField != "" {
		desiredLabels := extractStringMap(r.Object, f.labelsField)
		labelDiffs, err := mmdcl.Diff(desiredLabels, st.labels, diffInfo, mmdcl.FieldName{FieldName: f.labelsField})
		if err != nil {
			return false, err
		}
		if len(labelDiffs) > 0 {
			return true, nil
		}
	}
	return false, nil
}

func (f *fakeDCLResource) Apply(_ context.Context, _ *mmdcl.Config, r *dclunstruct.Resource, _ ...mmdcl.ApplyOption) (*dclunstruct.Resource, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	name, _ := r.Object["name"].(string)
	project, _ := r.Object["project"].(string)
	desc, _ := r.Object["description"].(string)
	st := &fakeDCLState{
		project:     project,
		name:        name,
		description: desc,
		labels:      extractStringMap(r.Object, f.labelsField),
	}
	f.objects[name] = st
	f.applyCount++
	return f.toResource(st), nil
}

func (f *fakeDCLResource) Delete(_ context.Context, _ *mmdcl.Config, r *dclunstruct.Resource) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	name, _ := r.Object["name"].(string)
	delete(f.objects, name)
	f.deleteCount++
	return nil
}

func (f *fakeDCLResource) GetPolicy(_ context.Context, _ *mmdcl.Config, _ *dclunstruct.Resource) (*dclunstruct.Resource, error) {
	return nil, fmt.Errorf("not implemented")
}

func (f *fakeDCLResource) SetPolicy(_ context.Context, _ *mmdcl.Config, _, _ *dclunstruct.Resource) (*dclunstruct.Resource, error) {
	return nil, fmt.Errorf("not implemented")
}

func (f *fakeDCLResource) SetPolicyWithEtag(_ context.Context, _ *mmdcl.Config, _, _ *dclunstruct.Resource) (*dclunstruct.Resource, error) {
	return nil, fmt.Errorf("not implemented")
}

func (f *fakeDCLResource) GetPolicyMember(_ context.Context, _ *mmdcl.Config, _ *dclunstruct.Resource, _, _ string) (*dclunstruct.Resource, error) {
	return nil, fmt.Errorf("not implemented")
}

func (f *fakeDCLResource) SetPolicyMember(_ context.Context, _ *mmdcl.Config, _, _ *dclunstruct.Resource) (*dclunstruct.Resource, error) {
	return nil, fmt.Errorf("not implemented")
}

func (f *fakeDCLResource) DeletePolicyMember(_ context.Context, _ *mmdcl.Config, _, _ *dclunstruct.Resource) error {
	return fmt.Errorf("not implemented")
}

func (f *fakeDCLResource) ID(r *dclunstruct.Resource) (string, error) {
	name, _ := r.Object["name"].(string)
	return name, nil
}

var (
	fakeDCLWithLabels = &fakeDCLResource{
		stv:         dclunstruct.ServiceTypeVersion{Service: "dcllabeltest", Type: "Widget", Version: "beta"},
		labelsField: "labels",
		objects:     make(map[string]*fakeDCLState),
	}
	fakeDCLWithUserLabels = &fakeDCLResource{
		stv:         dclunstruct.ServiceTypeVersion{Service: "dcllabeltest", Type: "Monitor", Version: "beta"},
		labelsField: "userLabels",
		objects:     make(map[string]*fakeDCLState),
	}
	fakeDCLWithoutLabels = &fakeDCLResource{
		stv:         dclunstruct.ServiceTypeVersion{Service: "dcllabeltest", Type: "Plain", Version: "beta"},
		labelsField: "",
		objects:     make(map[string]*fakeDCLState),
	}
)

func init() {
	dclunstruct.Register(fakeDCLWithLabels)
	dclunstruct.Register(fakeDCLWithUserLabels)
	dclunstruct.Register(fakeDCLWithoutLabels)
}

func buildDCLTestSchemas() (map[string]*openapi.Schema, dclmetadata.ServiceMetadataLoader) {
	schemas := map[string]*openapi.Schema{
		"dcllabeltest_beta_widget": {
			Type: "object",
			Properties: map[string]*openapi.Schema{
				"project":     {Type: "string"},
				"name":        {Type: "string"},
				"description": {Type: "string"},
				"labels": {
					Type:                 "object",
					AdditionalProperties: &openapi.Schema{Type: "string"},
				},
			},
			Extension: map[string]interface{}{
				"x-dcl-parent-container": "project",
				"x-dcl-labels":           "labels",
			},
		},
		"dcllabeltest_beta_monitor": {
			Type: "object",
			Properties: map[string]*openapi.Schema{
				"project":     {Type: "string"},
				"name":        {Type: "string"},
				"description": {Type: "string"},
				"userLabels": {
					Type:                 "object",
					AdditionalProperties: &openapi.Schema{Type: "string"},
				},
			},
			Extension: map[string]interface{}{
				"x-dcl-parent-container": "project",
				"x-dcl-labels":           "userLabels",
			},
		},
		"dcllabeltest_beta_plain": {
			Type: "object",
			Properties: map[string]*openapi.Schema{
				"project":     {Type: "string"},
				"name":        {Type: "string"},
				"description": {Type: "string"},
			},
			Extension: map[string]interface{}{
				"x-dcl-parent-container": "project",
			},
		},
	}
	smLoader := dclmetadata.NewFromServiceList([]dclmetadata.ServiceMetadata{
		{
			Name:                 "dcllabeltest",
			APIVersion:           "v1beta1",
			ServiceNameUsedByDCL: "dcllabeltest",
			Resources: []dclmetadata.Resource{
				{Kind: "DcllabeltestWidget", DCLType: "Widget", DCLVersion: "beta", Releasable: true},
				{Kind: "DcllabeltestMonitor", DCLType: "Monitor", DCLVersion: "beta", Releasable: true},
				{Kind: "DcllabeltestPlain", DCLType: "Plain", DCLVersion: "beta", Releasable: true},
			},
		},
	})
	return schemas, smLoader
}

func newTestDCLReconciler(kubeClient client.Client, kind, schemaKey string) (*Reconciler, *openapi.Schema) {
	schemas, metaLoader := buildDCLTestSchemas()
	schemaLoader := testdclschemaloader.New(schemas)
	conv := conversion.New(schemaLoader, metaLoader)
	s := schemas[schemaKey]
	return &Reconciler{
		LifecycleHandler:     lifecyclehandler.NewLifecycleHandler(kubeClient, record.NewFakeRecorder(100)),
		logger:               logr.Discard(),
		schema:               s,
		dclConfig:            mmdcl.NewConfig(),
		converter:            conv,
		serviceMappingLoader: servicemappingloader.NewFromServiceMappings([]corekccv1alpha1.ServiceMapping{}),
		schemaRef: &k8s.SchemaReference{
			GVK: schema.GroupVersionKind{
				Group:   "dcllabeltest.cnrm.cloud.google.com",
				Version: "v1beta1",
				Kind:    kind,
			},
			JSONSchema: &apiextensions.JSONSchemaProps{
				Type: "object",
				Properties: map[string]apiextensions.JSONSchemaProps{
					"spec": {
						Type: "object",
						Properties: map[string]apiextensions.JSONSchemaProps{
							"resourceID":  {Type: "string"},
							"description": {Type: "string"},
						},
					},
				},
			},
		},
	}, s
}

func newDCLUnstructured(kind, name, description string, labels, annotations map[string]string) *unstructured.Unstructured {
	ann := map[string]string{
		"cnrm.cloud.google.com/project-id": "test-project",
	}
	for k, v := range annotations {
		ann[k] = v
	}
	u := &unstructured.Unstructured{
		Object: map[string]interface{}{
			"apiVersion": "dcllabeltest.cnrm.cloud.google.com/v1beta1",
			"kind":       kind,
			"spec": map[string]interface{}{
				"resourceID":  name,
				"description": description,
			},
		},
	}
	u.SetName(name)
	u.SetNamespace("default")
	u.SetLabels(labels)
	u.SetAnnotations(ann)
	return u
}

func syncDCLObject(t *testing.T, ctx context.Context, r *Reconciler, dclSchema *openapi.Schema, nn types.NamespacedName) *unstructured.Unstructured {
	t.Helper()
	updated, err := syncDCLObjectWithErr(t, ctx, r, dclSchema, nn)
	if err != nil {
		t.Fatalf("r.sync unexpected error: %v", err)
	}
	return updated
}

func syncDCLObjectWithErr(t *testing.T, ctx context.Context, r *Reconciler, dclSchema *openapi.Schema, nn types.NamespacedName) (*unstructured.Unstructured, error) {
	t.Helper()
	u := &unstructured.Unstructured{}
	u.SetGroupVersionKind(r.schemaRef.GVK)
	if err := r.Client.Get(ctx, nn, u); err != nil {
		t.Fatalf("failed to fetch %v: %v", nn, err)
	}
	res, err := dcl.NewResource(u, dclSchema)
	if err != nil {
		t.Fatalf("dcl.NewResource failed: %v", err)
	}
	_, syncErr := r.sync(ctx, res)
	updated := &unstructured.Unstructured{}
	updated.SetGroupVersionKind(r.schemaRef.GVK)
	if err := r.Client.Get(ctx, nn, updated); err != nil {
		t.Fatalf("failed to fetch updated %v: %v", nn, err)
	}
	return updated, syncErr
}

func dclReadyCondition(t *testing.T, u *unstructured.Unstructured) (status, reason string) {
	t.Helper()
	conds, found, err := unstructured.NestedSlice(u.Object, "status", "conditions")
	if err != nil || !found || len(conds) == 0 {
		t.Fatalf("expected status.conditions, got found=%v err=%v", found, err)
	}
	first := conds[0].(map[string]interface{})
	return first["status"].(string), first["reason"].(string)
}

func TestDCLSync_LabelPreservationAndZeroDiffNoOp(t *testing.T) {
	ctx := context.Background()

	for _, stateIntoSpec := range []string{k8s.StateMergeIntoSpec, k8s.StateAbsentInSpec} {
		t.Run("state-into-spec="+stateIntoSpec, func(t *testing.T) {
			fakeDCLWithLabels.reset()
			u := newDCLUnstructured("DcllabeltestWidget", "widget-1", "v1", map[string]string{"app": "web"}, map[string]string{
				k8s.LabelModeAnnotation:     k8s.LabelModeMerge,
				k8s.StateIntoSpecAnnotation: stateIntoSpec,
			})
			kubeClient := fake.NewClientBuilder().WithScheme(runtime.NewScheme()).WithObjects(u).WithStatusSubresource(u).Build()
			reconciler, s := newTestDCLReconciler(kubeClient, "DcllabeltestWidget", "dcllabeltest_beta_widget")
			nn := types.NamespacedName{Namespace: "default", Name: "widget-1"}

			// 1. Create
			synced := syncDCLObject(t, ctx, reconciler, s, nn)
			if st, reason := dclReadyCondition(t, synced); st != string(corev1.ConditionTrue) || reason != k8s.UpToDate {
				t.Fatalf("after Create: Ready=(%s, %s), want (True, UpToDate)", st, reason)
			}
			applies, _ := fakeDCLWithLabels.counts()
			if applies != 1 {
				t.Fatalf("after Create: applyCount=%d, want 1", applies)
			}

			// 2. External label added out-of-band -> HasDiff == false -> zero Apply calls!
			fakeDCLWithLabels.setExternalLabel("widget-1", "finops", "team-a")
			synced = syncDCLObject(t, ctx, reconciler, s, nn)
			applies, _ = fakeDCLWithLabels.counts()
			if applies != 1 {
				t.Fatalf("after external label: applyCount=%d, want 1 (zero-diff no-op)", applies)
			}
			if got := fakeDCLWithLabels.snapshotLabels("widget-1"); got["finops"] != "team-a" {
				t.Fatalf("external label 'finops' not preserved: %v", got)
			}

			// 3. Update KRM spec + label -> Apply preserves external label!
			synced.SetLabels(map[string]string{"app": "web-v2"})
			_ = unstructured.SetNestedField(synced.Object, "v2", "spec", "description")
			if err := kubeClient.Update(ctx, synced); err != nil {
				t.Fatalf("k8s update failed: %v", err)
			}
			synced = syncDCLObject(t, ctx, reconciler, s, nn)
			applies, _ = fakeDCLWithLabels.counts()
			if applies != 2 {
				t.Fatalf("after KRM update: applyCount=%d, want 2", applies)
			}
			wantLive := map[string]string{
				"app":             "web-v2",
				"finops":          "team-a",
				"managed-by-cnrm": "true",
			}
			if got := fakeDCLWithLabels.snapshotLabels("widget-1"); !maps.Equal(got, wantLive) {
				t.Fatalf("after KRM update: live labels=%v, want %v", got, wantLive)
			}

			// 4. Steady-state reconcile -> HasDiff == false no-op!
			synced = syncDCLObject(t, ctx, reconciler, s, nn)
			applies, _ = fakeDCLWithLabels.counts()
			if applies != 2 {
				t.Fatalf("after steady-state: applyCount=%d, want 2 (no-op)", applies)
			}

			// 5. Verify ZERO leakage into K8s metadata.labels or spec.
			if _, leaked := synced.GetLabels()["finops"]; leaked {
				t.Errorf("external label leaked into K8s metadata.labels: %v", synced.GetLabels())
			}
			if specMap, _, _ := unstructured.NestedMap(synced.Object, "spec"); specMap != nil {
				if _, leaked := specMap["labels"]; leaked {
					t.Errorf("external labels leaked into K8s spec: %v", specMap)
				}
			}
		})
	}
}

func TestDCLSync_UserLabelsAndNoLabelsExtension(t *testing.T) {
	ctx := context.Background()

	t.Run("userLabels field preserves external labels and converges with zero diff", func(t *testing.T) {
		fakeDCLWithUserLabels.reset()
		u := newDCLUnstructured("DcllabeltestMonitor", "mon-1", "v1", map[string]string{"app-svc": "api"}, map[string]string{
			k8s.OwnedLabelsAnnotation: "app-*",
		})
		kubeClient := fake.NewClientBuilder().WithScheme(runtime.NewScheme()).WithObjects(u).WithStatusSubresource(u).Build()
		reconciler, s := newTestDCLReconciler(kubeClient, "DcllabeltestMonitor", "dcllabeltest_beta_monitor")
		nn := types.NamespacedName{Namespace: "default", Name: "mon-1"}

		// Create
		synced := syncDCLObject(t, ctx, reconciler, s, nn)
		fakeDCLWithUserLabels.setExternalLabel("mon-1", "finops", "team-a")
		fakeDCLWithUserLabels.setExternalLabel("mon-1", "app-stale", "old")

		// Reconcile should delete owned 'app-stale' while preserving non-owned 'finops'.
		synced = syncDCLObject(t, ctx, reconciler, s, nn)
		wantLive := map[string]string{
			"app-svc":         "api",
			"finops":          "team-a",
			"managed-by-cnrm": "true",
		}
		if got := fakeDCLWithUserLabels.snapshotLabels("mon-1"); !maps.Equal(got, wantLive) {
			t.Fatalf("userLabels = %v, want %v", got, wantLive)
		}

		// Steady-state reconcile -> zero diff!
		appliesBefore, _ := fakeDCLWithUserLabels.counts()
		_ = syncDCLObject(t, ctx, reconciler, s, nn)
		appliesAfter, _ := fakeDCLWithUserLabels.counts()
		if appliesAfter != appliesBefore {
			t.Fatalf("steady-state triggered unexpected Apply: before=%d after=%d", appliesBefore, appliesAfter)
		}
		if st, reason := dclReadyCondition(t, synced); st != string(corev1.ConditionTrue) || reason != k8s.UpToDate {
			t.Fatalf("Ready=(%s, %s), want (True, UpToDate)", st, reason)
		}
	})

	t.Run("resource without x-dcl-labels succeeds under merge mode", func(t *testing.T) {
		fakeDCLWithoutLabels.reset()
		u := newDCLUnstructured("DcllabeltestPlain", "plain-1", "v1", map[string]string{"app": "web"}, map[string]string{
			k8s.LabelModeAnnotation: k8s.LabelModeMerge,
		})
		kubeClient := fake.NewClientBuilder().WithScheme(runtime.NewScheme()).WithObjects(u).WithStatusSubresource(u).Build()
		reconciler, s := newTestDCLReconciler(kubeClient, "DcllabeltestPlain", "dcllabeltest_beta_plain")
		nn := types.NamespacedName{Namespace: "default", Name: "plain-1"}

		synced := syncDCLObject(t, ctx, reconciler, s, nn)
		if st, reason := dclReadyCondition(t, synced); st != string(corev1.ConditionTrue) || reason != k8s.UpToDate {
			t.Fatalf("Ready=(%s, %s), want (True, UpToDate)", st, reason)
		}
	})
}

func TestDCLSync_InvalidAnnotationFailsClosedAndDeleteStillSucceeds(t *testing.T) {
	ctx := context.Background()
	fakeDCLWithLabels.reset()
	fakeDCLWithLabels.objects["bad-widget"] = &fakeDCLState{
		project:     "test-project",
		name:        "bad-widget",
		description: "v1",
		labels: map[string]string{
			"finops":          "team-a",
			"managed-by-cnrm": "true",
		},
	}

	u := newDCLUnstructured("DcllabeltestWidget", "bad-widget", "v1", map[string]string{"app": "web"}, map[string]string{
		k8s.LabelModeAnnotation: "invalid-mode",
	})
	u.SetFinalizers([]string{k8s.ControllerFinalizerName})
	kubeClient := fake.NewClientBuilder().WithScheme(runtime.NewScheme()).WithObjects(u).WithStatusSubresource(u).Build()
	reconciler, s := newTestDCLReconciler(kubeClient, "DcllabeltestWidget", "dcllabeltest_beta_widget")
	nn := types.NamespacedName{Namespace: "default", Name: "bad-widget"}

	// 1. Update with invalid annotation -> returns error, Ready=False, Reason=UpdateFailed, Apply NOT called, GCP labels intact!
	synced, syncErr := syncDCLObjectWithErr(t, ctx, reconciler, s, nn)
	if syncErr == nil {
		t.Fatalf("expected error from r.sync on invalid label policy annotation, got nil")
	}
	if st, reason := dclReadyCondition(t, synced); st != string(corev1.ConditionFalse) || reason != k8s.UpdateFailed {
		t.Fatalf("invalid annotation Ready=(%s, %s), want (False, UpdateFailed)", st, reason)
	}
	applies, deletes := fakeDCLWithLabels.counts()
	if applies != 0 || deletes != 0 {
		t.Fatalf("invalid annotation mutated GCP: applies=%d deletes=%d", applies, deletes)
	}
	if got := fakeDCLWithLabels.snapshotLabels("bad-widget"); got["finops"] != "team-a" {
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
	res, err := dcl.NewResource(deletingObj, s)
	if err != nil {
		t.Fatalf("dcl.NewResource for delete failed: %v", err)
	}
	if _, err := reconciler.sync(ctx, res); err != nil {
		t.Fatalf("Delete with invalid annotation failed: %v", err)
	}
	_, deletes = fakeDCLWithLabels.counts()
	if deletes != 1 {
		t.Fatalf("expected 1 delete call on DCL backend, got %d", deletes)
	}
}
