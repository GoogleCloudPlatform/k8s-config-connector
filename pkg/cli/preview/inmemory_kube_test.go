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

package preview

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	operatorv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/operator/pkg/apis/core/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/k8s"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

func TestLoadManifestsFromInputs_MultiDocDirAndStdin(t *testing.T) {
	tmpDir := t.TempDir()
	subDir := filepath.Join(tmpDir, "sub")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}

	multiDoc := `apiVersion: v1
kind: Namespace
metadata:
  name: team-ns
  annotations:
    cnrm.cloud.google.com/project-id: explicit-ns-proj
---
apiVersion: storage.cnrm.cloud.google.com/v1beta1
kind: StorageBucket
metadata:
  name: bucket-a
  namespace: team-ns
spec:
  location: US
`
	fileA := filepath.Join(tmpDir, "a.yaml")
	if err := os.WriteFile(fileA, []byte(multiDoc), 0o644); err != nil {
		t.Fatalf("WriteFile a.yaml: %v", err)
	}

	fileB := filepath.Join(subDir, "b.yml")
	if err := os.WriteFile(fileB, []byte(`apiVersion: pubsub.cnrm.cloud.google.com/v1beta1
kind: PubSubTopic
metadata:
  name: topic-b
`), 0o644); err != nil {
		t.Fatalf("WriteFile b.yml: %v", err)
	}
	// Non-YAML file in dir must be ignored.
	if err := os.WriteFile(filepath.Join(tmpDir, "README.txt"), []byte("ignore me"), 0o644); err != nil {
		t.Fatalf("WriteFile README.txt: %v", err)
	}

	objs, err := LoadManifestsFromInputs(nil, tmpDir, false, nil)
	if err != nil {
		t.Fatalf("LoadManifestsFromInputs(dir): %v", err)
	}
	if len(objs) != 3 {
		t.Fatalf("loaded %d objects from dir, want 3", len(objs))
	}
	targets, supporting := SplitManifestEntries(objs)
	if len(targets) != 2 || len(supporting) != 1 {
		t.Fatalf("SplitManifestEntries = (%d targets, %d supporting), want (2, 1)", len(targets), len(supporting))
	}

	// Reading via stdin
	stdinYAML := `apiVersion: storage.cnrm.cloud.google.com/v1beta1
kind: StorageBucket
metadata:
  name: stdin-bucket
`
	stdinObjs, err := LoadManifestsFromInputs(nil, "", true, strings.NewReader(stdinYAML))
	if err != nil {
		t.Fatalf("LoadManifestsFromInputs(stdin): %v", err)
	}
	if len(stdinObjs) != 1 || stdinObjs[0].GetName() != "stdin-bucket" {
		t.Fatalf("unexpected stdin objects: %+v", stdinObjs)
	}

	// Reject malformed YAML lacking required fields
	if _, err := ParseManifestYAML("bad.yaml", []byte("apiVersion: v1\nkind: ConfigMap\n")); err == nil {
		t.Errorf("expected error for manifest missing metadata.name")
	}
	if _, err := ParseManifestYAML("bad2.yaml", []byte("foo: bar\n")); err == nil {
		t.Errorf("expected error for manifest missing apiVersion/kind")
	}
}

func TestEnsureSyntheticManagedFields(t *testing.T) {
	t.Run("synthesizes valid FieldsV1 for minimal manifest with nested spec", func(t *testing.T) {
		u := &unstructured.Unstructured{
			Object: map[string]any{
				"apiVersion": "storage.cnrm.cloud.google.com/v1beta1",
				"kind":       "StorageBucket",
				"metadata": map[string]any{
					"name":   "my-bucket",
					"labels": map[string]any{"env": "prod"},
				},
				"spec": map[string]any{
					"location": "US",
					"versioning": map[string]any{
						"enabled": true,
					},
				},
			},
		}
		if err := EnsureSyntheticManagedFields(u); err != nil {
			t.Fatalf("EnsureSyntheticManagedFields: %v", err)
		}
		if len(u.GetManagedFields()) != 1 {
			t.Fatalf("expected 1 managedFields entry, got %d", len(u.GetManagedFields()))
		}
		mfSet, err := k8s.GetK8sManagedFields(u)
		if err != nil {
			t.Fatalf("k8s.GetK8sManagedFields failed on synthesized FieldsV1: %v", err)
		}
		if mfSet == nil {
			t.Fatalf("expected non-nil fieldpath.Set")
		}
		if !k8s.IsK8sManaged("location", u.Object["spec"].(map[string]any), mfSet) {
			t.Errorf("expected spec.location to be k8s-managed")
		}
		if !k8s.IsK8sManaged("versioning", u.Object["spec"].(map[string]any), mfSet) {
			t.Errorf("expected spec.versioning to be k8s-managed")
		}
		if k8s.IsK8sManaged("uniformBucketLevelAccess", u.Object["spec"].(map[string]any), mfSet) {
			t.Errorf("expected omitted spec.uniformBucketLevelAccess NOT to be k8s-managed")
		}
	})

	t.Run("synthesizes minimal metadata managedFields when spec is absent", func(t *testing.T) {
		u := makeUnstructured("storage.cnrm.cloud.google.com/v1beta1", "StorageBucket", "default", "minimal-bucket")
		if err := EnsureSyntheticManagedFields(u); err != nil {
			t.Fatalf("EnsureSyntheticManagedFields: %v", err)
		}
		if len(u.GetManagedFields()) != 1 {
			t.Fatalf("expected 1 managedFields entry so TriggerManagedFieldsMetadata short-circuits, got %d", len(u.GetManagedFields()))
		}
		mfSet, err := k8s.GetK8sManagedFields(u)
		if err != nil {
			t.Fatalf("k8s.GetK8sManagedFields: %v", err)
		}
		if mfSet == nil || !mfSet.Empty() {
			t.Errorf("expected empty spec fieldpath.Set for specless manifest, got %v", mfSet)
		}
	})

	t.Run("preserves existing managedFields verbatim", func(t *testing.T) {
		u := makeUnstructured("storage.cnrm.cloud.google.com/v1beta1", "StorageBucket", "default", "existing-mf")
		u.SetManagedFields([]metav1.ManagedFieldsEntry{
			{
				Manager:    "kubectl-client-side-apply",
				Operation:  metav1.ManagedFieldsOperationApply,
				FieldsType: k8s.ManagedFieldsTypeFieldsV1,
				FieldsV1:   &metav1.FieldsV1{Raw: []byte(`{"f:spec":{"f:location":{}}}`)},
			},
		})
		if err := EnsureSyntheticManagedFields(u); err != nil {
			t.Fatalf("EnsureSyntheticManagedFields: %v", err)
		}
		if got := u.GetManagedFields(); len(got) != 1 || got[0].Manager != "kubectl-client-side-apply" {
			t.Errorf("existing managedFields was overwritten: %+v", got)
		}
	})
}

func TestInMemoryKubeClient_CRUDStatusAndTypedConversion(t *testing.T) {
	ctx := context.Background()
	scheme, err := newAdoptionScheme()
	if err != nil {
		t.Fatalf("newAdoptionScheme: %v", err)
	}
	c := newInMemoryKubeClient(scheme)

	// NotFound for absent ConfigConnector
	var cc operatorv1beta1.ConfigConnector
	err = c.Get(ctx, types.NamespacedName{Name: operatorv1beta1.ConfigConnectorAllowedName}, &cc)
	if !apierrors.IsNotFound(err) {
		t.Fatalf("expected NotFound for absent ConfigConnector, got: %v", err)
	}

	// Seed Namespace as unstructured, read back as typed *corev1.Namespace
	nsU := &unstructured.Unstructured{
		Object: map[string]any{
			"apiVersion": "v1",
			"kind":       "Namespace",
			"metadata": map[string]any{
				"name":        "team-ns",
				"annotations": map[string]any{k8s.ProjectIDAnnotation: "my-project"},
			},
		},
	}
	c.Seed(nsU)

	var nsTyped corev1.Namespace
	if err := c.Get(ctx, types.NamespacedName{Name: "team-ns"}, &nsTyped); err != nil {
		t.Fatalf("typed Get Namespace failed: %v", err)
	}
	if nsTyped.Annotations[k8s.ProjectIDAnnotation] != "my-project" {
		t.Errorf("Namespace project annotation = %q, want my-project", nsTyped.Annotations[k8s.ProjectIDAnnotation])
	}

	// Update preserves status; Status().Update updates only status without touching spec
	bucket := &unstructured.Unstructured{
		Object: map[string]any{
			"apiVersion": "storage.cnrm.cloud.google.com/v1beta1",
			"kind":       "StorageBucket",
			"metadata": map[string]any{
				"name":      "my-bucket",
				"namespace": "team-ns",
			},
			"spec": map[string]any{"location": "US"},
		},
	}
	c.Seed(bucket)

	statusObj := bucket.DeepCopy()
	statusObj.Object["status"] = map[string]any{"url": "gs://my-bucket"}
	statusObj.Object["spec"] = map[string]any{"location": "SHOULD_NOT_OVERWRITE"}
	if err := c.Status().Update(ctx, statusObj); err != nil {
		t.Fatalf("Status().Update failed: %v", err)
	}

	stored, ok := c.GetStored(bucket.GroupVersionKind(), types.NamespacedName{Namespace: "team-ns", Name: "my-bucket"})
	if !ok {
		t.Fatalf("GetStored returned false")
	}
	if loc, _, _ := unstructured.NestedString(stored.Object, "spec", "location"); loc != "US" {
		t.Errorf("Status().Update unexpectedly modified spec.location to %q", loc)
	}
	if u, _, _ := unstructured.NestedString(stored.Object, "status", "url"); u != "gs://my-bucket" {
		t.Errorf("Status().Update did not persist status.url, got %q", u)
	}

	// Main Update preserves status while updating finalizers/spec
	updObj := stored.DeepCopy()
	updObj.SetFinalizers([]string{k8s.ControllerFinalizerName})
	delete(updObj.Object, "status")
	if err := c.Update(ctx, updObj); err != nil {
		t.Fatalf("Update failed: %v", err)
	}
	afterUpd, _ := c.GetStored(bucket.GroupVersionKind(), types.NamespacedName{Namespace: "team-ns", Name: "my-bucket"})
	if u, _, _ := unstructured.NestedString(afterUpd.Object, "status", "url"); u != "gs://my-bucket" {
		t.Errorf("main Update wiped status.url, got %q", u)
	}
	if len(afterUpd.GetFinalizers()) != 1 {
		t.Errorf("main Update did not persist finalizers: %v", afterUpd.GetFinalizers())
	}

	// Patch merges annotations cleanly
	patchObj := afterUpd.DeepCopy()
	if err := c.Patch(ctx, patchObj, client.RawPatch(types.MergePatchType, []byte(`{"metadata":{"annotations":{"patched":"yes"}}}`))); err != nil {
		t.Fatalf("Patch failed: %v", err)
	}
	afterPatch, _ := c.GetStored(bucket.GroupVersionKind(), types.NamespacedName{Namespace: "team-ns", Name: "my-bucket"})
	if afterPatch.GetAnnotations()["patched"] != "yes" {
		t.Errorf("Patch did not merge annotation: %v", afterPatch.GetAnnotations())
	}
}
