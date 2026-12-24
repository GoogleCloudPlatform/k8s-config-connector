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

package v1beta1

import (
	"context"
	"testing"

	"github.com/GoogleCloudPlatform/k8s-config-connector/apis/common/identity"
	refs "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/google/go-cmp/cmp"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func TestApigeeOrganizationIdentity_Conformance(t *testing.T) {
	identity.AssertConformance(t, identity.ConformanceCase[ApigeeOrganizationIdentity]{
		SampleExternal: "organizations/my-org",
		WantHost:       "apigee.googleapis.com",
		WantParent:     "",
		WantIdentity: &ApigeeOrganizationIdentity{
			Organization: "my-org",
		},
		Ref: &ApigeeOrganizationRef{},
	})
}

func TestApigeeOrganizationIdentity_FromExternal(t *testing.T) {
	testCases := []struct {
		name      string
		external  string
		expectErr bool
		want      *ApigeeOrganizationIdentity
	}{
		{
			name:      "valid external ref",
			external:  "organizations/my-org",
			expectErr: false,
			want: &ApigeeOrganizationIdentity{
				Organization: "my-org",
			},
		},
		{
			name:      "full url",
			external:  "//apigee.googleapis.com/organizations/my-org",
			expectErr: false,
			want: &ApigeeOrganizationIdentity{
				Organization: "my-org",
			},
		},
		{
			name:      "https url",
			external:  "https://apigee.googleapis.com/organizations/my-org",
			expectErr: false,
			want: &ApigeeOrganizationIdentity{
				Organization: "my-org",
			},
		},
		{
			name:      "invalid format",
			external:  "projects/my-project",
			expectErr: true,
		},
		{
			name:      "invalid collection",
			external:  "instances/my-instance",
			expectErr: true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got := &ApigeeOrganizationIdentity{}
			err := got.FromExternal(tc.external)
			if tc.expectErr {
				if err == nil {
					t.Fatalf("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Errorf("FromExternal() mismatch (-want +got):\n%s", diff)
			}
			if gotStr := got.String(); gotStr != "organizations/"+tc.want.Organization {
				t.Errorf("String() mismatch (-want +got):\n%s", cmp.Diff("organizations/"+tc.want.Organization, gotStr))
			}
			if got.Host() != "apigee.googleapis.com" {
				t.Errorf("Host() = %q, want %q", got.Host(), "apigee.googleapis.com")
			}
			if got.ParentString() != "" {
				t.Errorf("ParentString() = %q, want empty string", got.ParentString())
			}
			if got.ID() != tc.want.Organization {
				t.Errorf("ID() = %q, want %q", got.ID(), tc.want.Organization)
			}
		})
	}
}

func TestApigeeOrganization_GetIdentity(t *testing.T) {
	ctx := context.Background()

	t.Run("from spec.resourceID", func(t *testing.T) {
		resID := "custom-org"
		obj := &ApigeeOrganization{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "test-org",
				Namespace: "default",
			},
			Spec: ApigeeOrganizationSpec{
				ResourceID: &resID,
			},
		}

		id, err := obj.GetIdentity(ctx, nil)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		want := &ApigeeOrganizationIdentity{Organization: "custom-org"}
		if diff := cmp.Diff(want, id); diff != "" {
			t.Errorf("GetIdentity() mismatch (-want +got):\n%s", diff)
		}
	})

	t.Run("from spec.resourceID with organizations prefix", func(t *testing.T) {
		resID := "organizations/custom-org"
		obj := &ApigeeOrganization{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "test-org",
				Namespace: "default",
			},
			Spec: ApigeeOrganizationSpec{
				ResourceID: &resID,
			},
		}

		id, err := obj.GetIdentity(ctx, nil)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		want := &ApigeeOrganizationIdentity{Organization: "custom-org"}
		if diff := cmp.Diff(want, id); diff != "" {
			t.Errorf("GetIdentity() mismatch (-want +got):\n%s", diff)
		}
	})

	t.Run("from spec.projectRef external", func(t *testing.T) {
		obj := &ApigeeOrganization{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "test-org",
				Namespace: "default",
			},
			Spec: ApigeeOrganizationSpec{
				ProjectRef: &refs.ProjectRef{
					External: "my-project",
				},
			},
		}

		id, err := obj.GetIdentity(ctx, nil)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		want := &ApigeeOrganizationIdentity{Organization: "my-project"}
		if diff := cmp.Diff(want, id); diff != "" {
			t.Errorf("GetIdentity() mismatch (-want +got):\n%s", diff)
		}
	})

	t.Run("cross-check matches status.externalRef", func(t *testing.T) {
		statusRef := "organizations/my-project"
		obj := &ApigeeOrganization{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "test-org",
				Namespace: "default",
			},
			Spec: ApigeeOrganizationSpec{
				ProjectRef: &refs.ProjectRef{
					External: "my-project",
				},
			},
			Status: ApigeeOrganizationStatus{
				ExternalRef: &statusRef,
			},
		}

		id, err := obj.GetIdentity(ctx, nil)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		want := &ApigeeOrganizationIdentity{Organization: "my-project"}
		if diff := cmp.Diff(want, id); diff != "" {
			t.Errorf("GetIdentity() mismatch (-want +got):\n%s", diff)
		}
	})

	t.Run("cross-check matches status.projectId", func(t *testing.T) {
		projectID := "my-project"
		obj := &ApigeeOrganization{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "test-org",
				Namespace: "default",
			},
			Spec: ApigeeOrganizationSpec{
				ProjectRef: &refs.ProjectRef{
					External: "my-project",
				},
			},
			Status: ApigeeOrganizationStatus{
				ProjectID: &projectID,
			},
		}

		id, err := obj.GetIdentity(ctx, nil)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		want := &ApigeeOrganizationIdentity{Organization: "my-project"}
		if diff := cmp.Diff(want, id); diff != "" {
			t.Errorf("GetIdentity() mismatch (-want +got):\n%s", diff)
		}
	})

	t.Run("cross-check fails on mismatch", func(t *testing.T) {
		statusRef := "organizations/different-project"
		obj := &ApigeeOrganization{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "test-org",
				Namespace: "default",
			},
			Spec: ApigeeOrganizationSpec{
				ProjectRef: &refs.ProjectRef{
					External: "my-project",
				},
			},
			Status: ApigeeOrganizationStatus{
				ExternalRef: &statusRef,
			},
		}

		_, err := obj.GetIdentity(ctx, nil)
		if err == nil {
			t.Fatalf("expected error on identity mismatch, got nil")
		}
	})
}
