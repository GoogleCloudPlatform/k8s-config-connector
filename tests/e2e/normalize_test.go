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

package e2e

import (
	"testing"

	testgcp "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/test/gcp"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

func TestNormalizeIAPSettingsComputeServiceRef(t *testing.T) {
	project := testgcp.GCPProject{
		ProjectID:     "test-project",
		ProjectNumber: 123456789012,
	}

	t.Run("preserves computeServiceRef.serviceRef.name with uniqueID", func(t *testing.T) {
		uniqueID := "test123"
		u := &unstructured.Unstructured{
			Object: map[string]any{
				"apiVersion": "iap.cnrm.cloud.google.com/v1beta1",
				"kind":       "IAPSettings",
				"metadata": map[string]any{
					"name":      "iapsettings-" + uniqueID,
					"namespace": uniqueID,
				},
				"spec": map[string]any{
					"computeServiceRef": map[string]any{
						"projectRef": map[string]any{
							"external": "projects/test-project",
						},
						"region": "us-central1",
						"serviceRef": map[string]any{
							"name": "computebackendservice-" + uniqueID,
						},
					},
				},
				"status": map[string]any{
					"externalRef": "projects/test-project/iap_web/compute-us-central1/services/computebackendservice-" + uniqueID,
				},
			},
		}

		// 1. Build KRM normalizer before service replacements run
		objectNormalizer := buildKRMNormalizer(t, u, project, "", uniqueID)

		// 2. Simulate mockcompute service replacements that over-replace the backend service name with ${backendServiceID}
		serviceReplacements := newObjectWalker(t)
		serviceReplacements.ReplaceStringValue("computebackendservice-"+uniqueID, "${backendServiceID}")
		if err := serviceReplacements.VisitUnstructured(u); err != nil {
			t.Fatalf("serviceReplacements failed: %v", err)
		}

		// Verify that serviceReplacements indeed replaced it with ${backendServiceID}
		clobberedName, _, _ := unstructured.NestedString(u.Object, "spec", "computeServiceRef", "serviceRef", "name")
		if clobberedName != "${backendServiceID}" {
			t.Fatalf("expected simulated clobbering to produce ${backendServiceID}, got %q", clobberedName)
		}

		// 3. Apply objectNormalizer, which should protect and restore serviceRef.name and externalRef
		if err := objectNormalizer.VisitUnstructured(u); err != nil {
			t.Fatalf("objectNormalizer failed: %v", err)
		}

		gotName, _, err := unstructured.NestedString(u.Object, "spec", "computeServiceRef", "serviceRef", "name")
		if err != nil {
			t.Fatalf("failed to get spec.computeServiceRef.serviceRef.name: %v", err)
		}
		expectedName := "computebackendservice-${uniqueId}"
		if gotName != expectedName {
			t.Errorf("spec.computeServiceRef.serviceRef.name = %q, want %q", gotName, expectedName)
		}

		gotExternalRef, _, err := unstructured.NestedString(u.Object, "status", "externalRef")
		if err != nil {
			t.Fatalf("failed to get status.externalRef: %v", err)
		}
		expectedExternalRef := "projects/${projectId}/iap_web/compute-us-central1/services/computebackendservice-${uniqueId}"
		if gotExternalRef != expectedExternalRef {
			t.Errorf("status.externalRef = %q, want %q", gotExternalRef, expectedExternalRef)
		}
	})

	t.Run("handles empty uniqueID without corruption", func(t *testing.T) {
		u := &unstructured.Unstructured{
			Object: map[string]any{
				"apiVersion": "iap.cnrm.cloud.google.com/v1beta1",
				"kind":       "IAPSettings",
				"metadata": map[string]any{
					"name": "iapsettings-sample",
				},
				"spec": map[string]any{
					"computeServiceRef": map[string]any{
						"serviceRef": map[string]any{
							"name": "my-backend-service",
						},
					},
				},
				"status": map[string]any{
					"externalRef": "projects/test-project/iap_web/compute-us-central1/services/my-backend-service",
				},
			},
		}

		objectNormalizer := buildKRMNormalizer(t, u, project, "", "")
		serviceReplacements := newObjectWalker(t)
		serviceReplacements.ReplaceStringValue("my-backend-service", "${backendServiceID}")
		if err := serviceReplacements.VisitUnstructured(u); err != nil {
			t.Fatalf("serviceReplacements failed: %v", err)
		}

		if err := objectNormalizer.VisitUnstructured(u); err != nil {
			t.Fatalf("objectNormalizer failed: %v", err)
		}

		gotName, _, err := unstructured.NestedString(u.Object, "spec", "computeServiceRef", "serviceRef", "name")
		if err != nil {
			t.Fatalf("failed to get spec.computeServiceRef.serviceRef.name: %v", err)
		}
		// When uniqueID is empty, expectedName should be "my-backend-service", not corrupted with ${uniqueId}
		if gotName != "my-backend-service" {
			t.Errorf("spec.computeServiceRef.serviceRef.name = %q, want %q", gotName, "my-backend-service")
		}

		gotExternalRef, _, err := unstructured.NestedString(u.Object, "status", "externalRef")
		if err != nil {
			t.Fatalf("failed to get status.externalRef: %v", err)
		}
		expectedExternalRef := "projects/${projectId}/iap_web/compute-us-central1/services/my-backend-service"
		if gotExternalRef != expectedExternalRef {
			t.Errorf("status.externalRef = %q, want %q", gotExternalRef, expectedExternalRef)
		}
	})

	t.Run("does not match spec.appEngineRef.serviceRef.name", func(t *testing.T) {
		uniqueID := "test123"
		u := &unstructured.Unstructured{
			Object: map[string]any{
				"apiVersion": "iap.cnrm.cloud.google.com/v1beta1",
				"kind":       "IAPSettings",
				"metadata": map[string]any{
					"name":      "iapsettings-" + uniqueID,
					"namespace": uniqueID,
				},
				"spec": map[string]any{
					"appEngineRef": map[string]any{
						"serviceRef": map[string]any{
							"name": "default",
						},
					},
				},
			},
		}

		objectNormalizer := buildKRMNormalizer(t, u, project, "", uniqueID)
		if err := objectNormalizer.VisitUnstructured(u); err != nil {
			t.Fatalf("objectNormalizer failed: %v", err)
		}

		gotName, _, err := unstructured.NestedString(u.Object, "spec", "appEngineRef", "serviceRef", "name")
		if err != nil {
			t.Fatalf("failed to get spec.appEngineRef.serviceRef.name: %v", err)
		}
		if gotName != "default" {
			t.Errorf("spec.appEngineRef.serviceRef.name was modified: got %q, want %q", gotName, "default")
		}
	})

	t.Run("skips transform when computeServiceRef.serviceRef.name is empty (e.g. external)", func(t *testing.T) {
		uniqueID := "test123"
		u := &unstructured.Unstructured{
			Object: map[string]any{
				"apiVersion": "iap.cnrm.cloud.google.com/v1beta1",
				"kind":       "IAPSettings",
				"metadata": map[string]any{
					"name":      "iapsettings-" + uniqueID,
					"namespace": uniqueID,
				},
				"spec": map[string]any{
					"computeServiceRef": map[string]any{
						"serviceRef": map[string]any{
							"external": "https://www.googleapis.com/compute/v1/projects/p/regions/r/backendServices/bs",
						},
					},
				},
			},
		}

		objectNormalizer := buildKRMNormalizer(t, u, project, "", uniqueID)
		if err := objectNormalizer.VisitUnstructured(u); err != nil {
			t.Fatalf("objectNormalizer failed: %v", err)
		}

		// Verify no serviceRef.name was inserted or created
		_, found, err := unstructured.NestedString(u.Object, "spec", "computeServiceRef", "serviceRef", "name")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if found {
			t.Errorf("expected spec.computeServiceRef.serviceRef.name to not be found")
		}
	})
}
