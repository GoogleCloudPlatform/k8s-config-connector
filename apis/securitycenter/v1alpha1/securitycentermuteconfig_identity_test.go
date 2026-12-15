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

package v1alpha1

import (
	"context"
	"testing"

	"github.com/GoogleCloudPlatform/k8s-config-connector/apis/common/identity"
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/google/go-cmp/cmp"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestSecurityCenterMuteConfigIdentity_Conformance(t *testing.T) {
	identity.AssertConformance(t, identity.ConformanceCase[SecurityCenterMuteConfigIdentity]{
		SampleExternal: "organizations/12345678/muteConfigs/my-mute-config",
		WantHost:       "securitycenter.googleapis.com",
		WantParent:     "organizations/12345678",
		WantIdentity: &SecurityCenterMuteConfigIdentity{
			Organization: "12345678",
			MuteConfig:   "my-mute-config",
		},
		Ref: &SecurityCenterMuteConfigRef{},
	})
}

func TestSecurityCenterMuteConfigIdentity_FromExternal(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected *SecurityCenterMuteConfigIdentity
		hasError bool
	}{
		{
			name:  "Full resource name",
			input: "organizations/12345678/muteConfigs/my-mute-config",
			expected: &SecurityCenterMuteConfigIdentity{
				Organization: "12345678",
				MuteConfig:   "my-mute-config",
			},
			hasError: false,
		},
		{
			name:  "Full resource name with host",
			input: "securitycenter.googleapis.com/organizations/12345678/muteConfigs/my-mute-config",
			expected: &SecurityCenterMuteConfigIdentity{
				Organization: "12345678",
				MuteConfig:   "my-mute-config",
			},
			hasError: false,
		},
		{
			name:     "Invalid format",
			input:    "organizations/12345678/invalid/my-mute-config",
			expected: nil,
			hasError: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			id := &SecurityCenterMuteConfigIdentity{}
			err := id.FromExternal(tc.input)
			if tc.hasError {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if id.Organization != tc.expected.Organization || id.MuteConfig != tc.expected.MuteConfig {
				t.Fatalf("expected %+v, got %+v", tc.expected, id)
			}
		})
	}
}

func TestSecurityCenterMuteConfigIdentity_GetIdentityFromSpec(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = AddToScheme(scheme)
	client := fake.NewClientBuilder().WithScheme(scheme).Build()

	t.Run("spec.resourceID specified with organizationRef", func(t *testing.T) {
		obj := &SecurityCenterMuteConfig{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "test-mute-config",
				Namespace: "default",
			},
			Spec: SecurityCenterMuteConfigSpec{
				OrganizationRef: &refsv1beta1.OrganizationRef{External: "organizations/12345678"},
				ResourceID:      ptr.To("custom-id"),
			},
		}
		id, err := getIdentityFromSecurityCenterMuteConfigSpec(context.Background(), client, obj)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		want := &SecurityCenterMuteConfigIdentity{
			Organization: "12345678",
			MuteConfig:   "custom-id",
		}
		if diff := cmp.Diff(want, id); diff != "" {
			t.Errorf("mismatch (-want +got):\n%s", diff)
		}
	})

	t.Run("default to metadata.name when spec.resourceID is unset", func(t *testing.T) {
		obj := &SecurityCenterMuteConfig{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "test-mute-config",
				Namespace: "default",
			},
			Spec: SecurityCenterMuteConfigSpec{
				OrganizationRef: &refsv1beta1.OrganizationRef{External: "organizations/12345678"},
			},
		}
		id, err := getIdentityFromSecurityCenterMuteConfigSpec(context.Background(), client, obj)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		want := &SecurityCenterMuteConfigIdentity{
			Organization: "12345678",
			MuteConfig:   "test-mute-config",
		}
		if diff := cmp.Diff(want, id); diff != "" {
			t.Errorf("mismatch (-want +got):\n%s", diff)
		}
	})

	t.Run("organization from annotation fallback", func(t *testing.T) {
		obj := &SecurityCenterMuteConfig{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "test-mute-config",
				Namespace: "default",
				Annotations: map[string]string{
					"cnrm.cloud.google.com/organization-id": "87654321",
				},
			},
			Spec: SecurityCenterMuteConfigSpec{
				ResourceID: ptr.To("custom-id"),
			},
		}
		id, err := getIdentityFromSecurityCenterMuteConfigSpec(context.Background(), client, obj)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		want := &SecurityCenterMuteConfigIdentity{
			Organization: "87654321",
			MuteConfig:   "custom-id",
		}
		if diff := cmp.Diff(want, id); diff != "" {
			t.Errorf("mismatch (-want +got):\n%s", diff)
		}
	})

	t.Run("GetIdentity matches status.externalRef", func(t *testing.T) {
		obj := &SecurityCenterMuteConfig{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "test-mute-config",
				Namespace: "default",
			},
			Spec: SecurityCenterMuteConfigSpec{
				OrganizationRef: &refsv1beta1.OrganizationRef{External: "organizations/12345678"},
			},
			Status: SecurityCenterMuteConfigStatus{
				ExternalRef: ptr.To("organizations/12345678/muteConfigs/test-mute-config"),
			},
		}
		id, err := obj.GetIdentity(context.Background(), client)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		want := &SecurityCenterMuteConfigIdentity{
			Organization: "12345678",
			MuteConfig:   "test-mute-config",
		}
		if diff := cmp.Diff(want, id); diff != "" {
			t.Errorf("mismatch (-want +got):\n%s", diff)
		}
	})

	t.Run("GetIdentity errors on status.externalRef mismatch", func(t *testing.T) {
		obj := &SecurityCenterMuteConfig{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "test-mute-config",
				Namespace: "default",
			},
			Spec: SecurityCenterMuteConfigSpec{
				OrganizationRef: &refsv1beta1.OrganizationRef{External: "organizations/12345678"},
			},
			Status: SecurityCenterMuteConfigStatus{
				ExternalRef: ptr.To("organizations/12345678/muteConfigs/different-mute-config"),
			},
		}
		_, err := obj.GetIdentity(context.Background(), client)
		if err == nil {
			t.Fatal("expected error on identity mismatch, got nil")
		}
	})
}
