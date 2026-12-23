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

	"github.com/GoogleCloudPlatform/k8s-config-connector/apis/common"
	"github.com/google/go-cmp/cmp"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestGKEHubMembershipIdentityParse(t *testing.T) {
	tests := []struct {
		name      string
		input     string
		want      *GKEHubMembershipIdentity
		wantError bool
	}{
		{
			name:  "Standard relative resource name",
			input: "projects/my-project/locations/global/memberships/my-membership",
			want: &GKEHubMembershipIdentity{
				ProjectID:    "my-project",
				Location:     "global",
				MembershipID: "my-membership",
			},
			wantError: false,
		},
		{
			name:  "Regional relative resource name",
			input: "projects/my-project/locations/us-central1/memberships/my-membership",
			want: &GKEHubMembershipIdentity{
				ProjectID:    "my-project",
				Location:     "us-central1",
				MembershipID: "my-membership",
			},
			wantError: false,
		},
		{
			name:  "Domain-prefixed URI",
			input: "//gkehub.googleapis.com/projects/my-project/locations/global/memberships/my-membership",
			want: &GKEHubMembershipIdentity{
				ProjectID:    "my-project",
				Location:     "global",
				MembershipID: "my-membership",
			},
			wantError: false,
		},
		{
			name:  "Full HTTPS URL",
			input: "https://gkehub.googleapis.com/projects/my-project/locations/global/memberships/my-membership",
			want: &GKEHubMembershipIdentity{
				ProjectID:    "my-project",
				Location:     "global",
				MembershipID: "my-membership",
			},
			wantError: false,
		},
		{
			name:      "Empty string",
			input:     "",
			want:      nil,
			wantError: true,
		},
		{
			name:      "Wrong host",
			input:     "//compute.googleapis.com/projects/my-project/locations/global/memberships/my-membership",
			want:      nil,
			wantError: true,
		},
		{
			name:      "Missing memberships segment",
			input:     "projects/my-project/locations/global/my-membership",
			want:      nil,
			wantError: true,
		},
		{
			name:      "Missing location segment",
			input:     "projects/my-project/memberships/my-membership",
			want:      nil,
			wantError: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			id := &GKEHubMembershipIdentity{}
			err := id.FromExternal(tc.input)
			if (err != nil) != tc.wantError {
				t.Fatalf("FromExternal(%q) error = %v, wantError = %v", tc.input, err, tc.wantError)
			}
			if !tc.wantError {
				if diff := cmp.Diff(tc.want, id); diff != "" {
					t.Errorf("FromExternal(%q) mismatch (-want +got):\n%s", tc.input, diff)
				}
				if got := id.String(); got != tc.want.String() {
					t.Errorf("String() mismatch (-want +got):\n- %s\n+ %s", tc.want.String(), got)
				}
			}
		})
	}
}

func TestGKEHubMembershipGetIdentity(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := AddToScheme(scheme); err != nil {
		t.Fatalf("failed to add scheme: %v", err)
	}

	ctx := context.Background()

	t.Run("spec only without externalRef", func(t *testing.T) {
		obj := &GKEHubMembership{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "my-membership",
				Namespace: "my-project",
				Annotations: map[string]string{
					"cnrm.cloud.google.com/project-id": "my-project",
				},
			},
			Spec: GKEHubMembershipSpec{
				Location: "global",
			},
		}

		client := fake.NewClientBuilder().WithScheme(scheme).Build()
		id, err := obj.GetIdentity(ctx, client)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		want := "projects/my-project/locations/global/memberships/my-membership"
		if got := id.String(); got != want {
			t.Errorf("GetIdentity() = %q, want %q", got, want)
		}
	})

	t.Run("spec with custom resourceID and annotation project", func(t *testing.T) {
		obj := &GKEHubMembership{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "k8s-name",
				Namespace: "default",
				Annotations: map[string]string{
					"cnrm.cloud.google.com/project-id": "custom-project",
				},
			},
			Spec: GKEHubMembershipSpec{
				Location:   "us-central1",
				ResourceID: common.LazyPtr("custom-membership-id"),
			},
		}

		client := fake.NewClientBuilder().WithScheme(scheme).Build()
		id, err := obj.GetIdentity(ctx, client)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		want := "projects/custom-project/locations/us-central1/memberships/custom-membership-id"
		if got := id.String(); got != want {
			t.Errorf("GetIdentity() = %q, want %q", got, want)
		}
	})

	t.Run("matching status externalRef", func(t *testing.T) {
		obj := &GKEHubMembership{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "my-membership",
				Namespace: "my-project",
				Annotations: map[string]string{
					"cnrm.cloud.google.com/project-id": "my-project",
				},
			},
			Spec: GKEHubMembershipSpec{
				Location: "global",
			},
			Status: GKEHubMembershipStatus{
				ExternalRef: common.LazyPtr("projects/my-project/locations/global/memberships/my-membership"),
			},
		}

		client := fake.NewClientBuilder().WithScheme(scheme).Build()
		id, err := obj.GetIdentity(ctx, client)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		want := "projects/my-project/locations/global/memberships/my-membership"
		if got := id.String(); got != want {
			t.Errorf("GetIdentity() = %q, want %q", got, want)
		}
	})

	t.Run("mismatching status externalRef returns error", func(t *testing.T) {
		obj := &GKEHubMembership{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "my-membership",
				Namespace: "my-project",
				Annotations: map[string]string{
					"cnrm.cloud.google.com/project-id": "my-project",
				},
			},
			Spec: GKEHubMembershipSpec{
				Location: "global",
			},
			Status: GKEHubMembershipStatus{
				ExternalRef: common.LazyPtr("projects/other-project/locations/global/memberships/other-membership"),
			},
		}

		client := fake.NewClientBuilder().WithScheme(scheme).Build()
		_, err := obj.GetIdentity(ctx, client)
		if err == nil {
			t.Fatalf("expected error on mismatched externalRef, got nil")
		}
	})
}
