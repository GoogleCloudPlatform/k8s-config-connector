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

func TestNormalizeWorkflowExecution(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{
			input:    "/executions/331a077a-0319-402a-969c-f9e0eb4bc28d",
			expected: "/executions/123456789",
		},
		{
			input:    "/executions/123456789",
			expected: "/executions/123456789",
		},
		{
			input:    "projects/my-project/locations/us-central1/workflows/workflow-sample/executions/331a077a-0319-402a-969c-f9e0eb4bc28d",
			expected: "projects/my-project/locations/us-central1/workflows/workflow-sample/executions/123456789",
		},
		{
			input:    "projects/my-project/locations/us-central1/workflows/workflow-sample/executions/331a077a-0319-402a-969c-f9e0eb4bc28d/callbacks",
			expected: "projects/my-project/locations/us-central1/workflows/workflow-sample/executions/123456789/callbacks",
		},
		{
			input:    "https://workflowexecutions.googleapis.com/v1/projects/my-project/locations/us-central1/workflows/workflow-sample/executions/331a077a-0319-402a-969c-f9e0eb4bc28d?alt=json",
			expected: "https://workflowexecutions.googleapis.com/v1/projects/my-project/locations/us-central1/workflows/workflow-sample/executions/123456789?alt=json",
		},
	}

	for _, tc := range tests {
		got := normalizeWorkflowExecution(tc.input)
		if got != tc.expected {
			t.Errorf("normalizeWorkflowExecution(%q) = %q, want %q", tc.input, got, tc.expected)
		}
	}
}

func TestNormalizeWorkflowsExecutionKRMObject(t *testing.T) {
	u := &unstructured.Unstructured{
		Object: map[string]any{
			"apiVersion": "workflowexecutions.cnrm.cloud.google.com/v1alpha1",
			"kind":       "WorkflowsExecution",
			"metadata": map[string]any{
				"name":      "execution-minimal-test123",
				"namespace": "test123",
			},
			"status": map[string]any{
				"externalRef": "projects/test-project/locations/us-central1/workflows/workflow-test123/executions/331a077a-0319-402a-969c-f9e0eb4bc28d",
			},
		},
	}

	project := testgcp.GCPProject{
		ProjectID:     "test-project",
		ProjectNumber: 123456789012,
	}

	normalizer := buildKRMNormalizer(t, u, project, "", "test123")
	if err := normalizer.VisitUnstructured(u); err != nil {
		t.Fatalf("VisitUnstructured failed: %v", err)
	}

	gotExternalRef, _, err := unstructured.NestedString(u.Object, "status", "externalRef")
	if err != nil {
		t.Fatalf("failed to get status.externalRef: %v", err)
	}
	expectedExternalRef := "projects/${projectId}/locations/us-central1/workflows/workflow-${uniqueId}/executions/123456789"
	if gotExternalRef != expectedExternalRef {
		t.Errorf("status.externalRef = %q, want %q", gotExternalRef, expectedExternalRef)
	}
}

func TestNormalizeIAPSettingsComputeServiceRef(t *testing.T) {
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

	project := testgcp.GCPProject{
		ProjectID:     "test-project",
		ProjectNumber: 123456789012,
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
}
