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

	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
)

func TestApigeeOrganizationIdentity_FromExternal(t *testing.T) {
	testCases := []struct {
		name      string
		external  string
		expectErr bool
		expectID  string
	}{
		{
			name:      "valid external ref",
			external:  "organizations/my-org",
			expectErr: false,
			expectID:  "my-org",
		},
		{
			name:      "full url",
			external:  "//apigee.googleapis.com/organizations/my-org",
			expectErr: false,
			expectID:  "my-org",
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
			id := &ApigeeOrganizationIdentity{}
			err := id.FromExternal(tc.external)
			if tc.expectErr {
				if err == nil {
					t.Errorf("expected error, got nil")
				}
			} else {
				if err != nil {
					t.Errorf("unexpected error: %v", err)
				}
				if id.ResourceID != tc.expectID {
					t.Errorf("expected ResourceID %q, got %q", tc.expectID, id.ResourceID)
				}
			}
		})
	}
}

func TestApigeeOrganization_GetIdentity(t *testing.T) {
	ctx := context.Background()

	t.Run("empty spec resourceID without externalRef returns empty ResourceID", func(t *testing.T) {
		obj := &ApigeeOrganization{}
		id, err := obj.GetIdentity(ctx, nil)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		orgID, ok := id.(*ApigeeOrganizationIdentity)
		if !ok {
			t.Fatalf("expected *ApigeeOrganizationIdentity, got %T", id)
		}
		if orgID.ResourceID != "" {
			t.Errorf("expected empty resource ID, got %q", orgID.ResourceID)
		}
	})

	t.Run("empty spec resourceID with externalRef adopts externalRef", func(t *testing.T) {
		obj := &ApigeeOrganization{}
		obj.Status.ExternalRef = direct.LazyPtr("organizations/my-org")
		id, err := obj.GetIdentity(ctx, nil)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		orgID, ok := id.(*ApigeeOrganizationIdentity)
		if !ok {
			t.Fatalf("expected *ApigeeOrganizationIdentity, got %T", id)
		}
		if orgID.ResourceID != "my-org" {
			t.Errorf("expected resource ID %q, got %q", "my-org", orgID.ResourceID)
		}
	})

	t.Run("matching spec resourceID and externalRef succeeds", func(t *testing.T) {
		obj := &ApigeeOrganization{}
		obj.Spec.ResourceID = direct.LazyPtr("my-org")
		obj.Status.ExternalRef = direct.LazyPtr("organizations/my-org")
		id, err := obj.GetIdentity(ctx, nil)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		orgID, ok := id.(*ApigeeOrganizationIdentity)
		if !ok {
			t.Fatalf("expected *ApigeeOrganizationIdentity, got %T", id)
		}
		if orgID.ResourceID != "my-org" {
			t.Errorf("expected resource ID %q, got %q", "my-org", orgID.ResourceID)
		}
	})

	t.Run("conflicting spec resourceID and externalRef fails", func(t *testing.T) {
		obj := &ApigeeOrganization{}
		obj.Spec.ResourceID = direct.LazyPtr("new-org")
		obj.Status.ExternalRef = direct.LazyPtr("organizations/old-org")
		_, err := obj.GetIdentity(ctx, nil)
		if err == nil {
			t.Fatalf("expected error for mismatched identity, got nil")
		}
	})
}
