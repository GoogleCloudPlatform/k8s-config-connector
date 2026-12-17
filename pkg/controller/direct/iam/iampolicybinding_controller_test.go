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

package iam

import (
	"context"
	"testing"

	iampb "cloud.google.com/go/iam/apiv3/iampb"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/iam/v1alpha1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

func TestPolicyBindingAdapter_Export(t *testing.T) {
	ctx := context.Background()

	tests := []struct {
		name                string
		id                  *krm.IAMPolicyBindingIdentity
		actual              *iampb.PolicyBinding
		wantName            string
		wantLocation        string
		wantProjectRef      string
		wantFolderRef       string
		wantOrganizationRef string
		wantResourceID      string
	}{
		{
			name: "project parent",
			id: &krm.IAMPolicyBindingIdentity{
				Project:       "test-project",
				Location:      "global",
				PolicyBinding: "test-binding",
			},
			actual: &iampb.PolicyBinding{
				DisplayName: "Test Binding",
				Policy:      "organizations/123/locations/global/principalAccessBoundaryPolicies/pab-1",
				PolicyKind:  iampb.PolicyBinding_PRINCIPAL_ACCESS_BOUNDARY,
			},
			wantName:       "test-binding",
			wantLocation:   "global",
			wantProjectRef: "projects/test-project",
			wantResourceID: "test-binding",
		},
		{
			name: "folder parent",
			id: &krm.IAMPolicyBindingIdentity{
				Folder:        "456",
				Location:      "global",
				PolicyBinding: "test-folder-binding",
			},
			actual: &iampb.PolicyBinding{
				DisplayName: "Folder Binding",
				Policy:      "organizations/123/locations/global/principalAccessBoundaryPolicies/pab-2",
				PolicyKind:  iampb.PolicyBinding_PRINCIPAL_ACCESS_BOUNDARY,
			},
			wantName:       "test-folder-binding",
			wantLocation:   "global",
			wantFolderRef:  "folders/456",
			wantResourceID: "test-folder-binding",
		},
		{
			name: "organization parent",
			id: &krm.IAMPolicyBindingIdentity{
				Organization:  "789",
				Location:      "global",
				PolicyBinding: "test-org-binding",
			},
			actual: &iampb.PolicyBinding{
				DisplayName: "Org Binding",
				Policy:      "organizations/123/locations/global/principalAccessBoundaryPolicies/pab-3",
				PolicyKind:  iampb.PolicyBinding_PRINCIPAL_ACCESS_BOUNDARY,
			},
			wantName:            "test-org-binding",
			wantLocation:        "global",
			wantOrganizationRef: "organizations/789",
			wantResourceID:      "test-org-binding",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			adapter := &PolicyBindingAdapter{
				id:     tc.id,
				actual: tc.actual,
			}

			u, err := adapter.Export(ctx)
			if err != nil {
				t.Fatalf("Export() failed: %v", err)
			}

			if got := u.GetName(); got != tc.wantName {
				t.Errorf("u.GetName() = %q, want %q", got, tc.wantName)
			}

			if got := u.GroupVersionKind(); got != krm.IAMPolicyBindingGVK {
				t.Errorf("u.GroupVersionKind() = %v, want %v", got, krm.IAMPolicyBindingGVK)
			}

			location, found, err := unstructured.NestedString(u.Object, "spec", "location")
			if err != nil || !found {
				t.Errorf("spec.location not found or error: %v", err)
			} else if location != tc.wantLocation {
				t.Errorf("spec.location = %q, want %q", location, tc.wantLocation)
			}

			resourceID, found, err := unstructured.NestedString(u.Object, "spec", "resourceID")
			if err != nil || !found {
				t.Errorf("spec.resourceID not found or error: %v", err)
			} else if resourceID != tc.wantResourceID {
				t.Errorf("spec.resourceID = %q, want %q", resourceID, tc.wantResourceID)
			}

			if tc.wantProjectRef != "" {
				projectRef, found, err := unstructured.NestedString(u.Object, "spec", "projectRef", "external")
				if err != nil || !found {
					t.Errorf("spec.projectRef.external not found or error: %v", err)
				} else if projectRef != tc.wantProjectRef {
					t.Errorf("spec.projectRef.external = %q, want %q", projectRef, tc.wantProjectRef)
				}
			}

			if tc.wantFolderRef != "" {
				folderRef, found, err := unstructured.NestedString(u.Object, "spec", "folderRef", "external")
				if err != nil || !found {
					t.Errorf("spec.folderRef.external not found or error: %v", err)
				} else if folderRef != tc.wantFolderRef {
					t.Errorf("spec.folderRef.external = %q, want %q", folderRef, tc.wantFolderRef)
				}
			}

			if tc.wantOrganizationRef != "" {
				orgRef, found, err := unstructured.NestedString(u.Object, "spec", "organizationRef", "external")
				if err != nil || !found {
					t.Errorf("spec.organizationRef.external not found or error: %v", err)
				} else if orgRef != tc.wantOrganizationRef {
					t.Errorf("spec.organizationRef.external = %q, want %q", orgRef, tc.wantOrganizationRef)
				}
			}
		})
	}
}

func TestPolicyBindingAdapter_Export_FindNotCalled(t *testing.T) {
	adapter := &PolicyBindingAdapter{
		id: &krm.IAMPolicyBindingIdentity{
			Project:       "test-project",
			Location:      "global",
			PolicyBinding: "test-binding",
		},
		actual: nil,
	}

	if _, err := adapter.Export(context.Background()); err == nil {
		t.Fatalf("expected error when actual is nil (Find not called)")
	}
}
