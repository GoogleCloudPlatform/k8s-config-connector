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

func TestSecurityCenterResourceValueConfigIdentity_Conformance(t *testing.T) {
	identity.AssertConformance(t, identity.ConformanceCase[SecurityCenterResourceValueConfigIdentity]{
		SampleExternal: "organizations/123456789/resourceValueConfigs/my-resource-value-config",
		WantHost:       "securitycenter.googleapis.com",
		WantParent:     "organizations/123456789",
		WantIdentity: &SecurityCenterResourceValueConfigIdentity{
			Organization:        "123456789",
			ResourceValueConfig: "my-resource-value-config",
		},
		Ref: &SecurityCenterResourceValueConfigRef{},
	})
}

func TestSecurityCenterResourceValueConfigIdentity_GetIdentityFromSpec(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = AddToScheme(scheme)
	client := fake.NewClientBuilder().WithScheme(scheme).Build()

	t.Run("spec.resourceID specified with organizationRef", func(t *testing.T) {
		obj := &SecurityCenterResourceValueConfig{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "test-rvc",
				Namespace: "default",
			},
			Spec: SecurityCenterResourceValueConfigSpec{
				OrganizationRef: &refsv1beta1.OrganizationRef{External: "organizations/123456789"},
				ResourceID:      ptr.To("custom-id"),
			},
		}
		id, err := getIdentityFromSecurityCenterResourceValueConfigSpec(context.Background(), client, obj)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		want := &SecurityCenterResourceValueConfigIdentity{
			Organization:        "123456789",
			ResourceValueConfig: "custom-id",
		}
		if diff := cmp.Diff(want, id); diff != "" {
			t.Errorf("mismatch (-want +got):\n%s", diff)
		}
	})

	t.Run("default to metadata.name when spec.resourceID is unset", func(t *testing.T) {
		obj := &SecurityCenterResourceValueConfig{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "test-rvc",
				Namespace: "default",
			},
			Spec: SecurityCenterResourceValueConfigSpec{
				OrganizationRef: &refsv1beta1.OrganizationRef{External: "organizations/123456789"},
			},
		}
		id, err := getIdentityFromSecurityCenterResourceValueConfigSpec(context.Background(), client, obj)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		want := &SecurityCenterResourceValueConfigIdentity{
			Organization:        "123456789",
			ResourceValueConfig: "test-rvc",
		}
		if diff := cmp.Diff(want, id); diff != "" {
			t.Errorf("mismatch (-want +got):\n%s", diff)
		}
	})

	t.Run("organization from annotation fallback", func(t *testing.T) {
		obj := &SecurityCenterResourceValueConfig{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "test-rvc",
				Namespace: "default",
				Annotations: map[string]string{
					"cnrm.cloud.google.com/organization-id": "987654321",
				},
			},
			Spec: SecurityCenterResourceValueConfigSpec{
				ResourceID: ptr.To("custom-id"),
			},
		}
		id, err := getIdentityFromSecurityCenterResourceValueConfigSpec(context.Background(), client, obj)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		want := &SecurityCenterResourceValueConfigIdentity{
			Organization:        "987654321",
			ResourceValueConfig: "custom-id",
		}
		if diff := cmp.Diff(want, id); diff != "" {
			t.Errorf("mismatch (-want +got):\n%s", diff)
		}
	})

	t.Run("GetIdentity matches status.externalRef", func(t *testing.T) {
		obj := &SecurityCenterResourceValueConfig{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "test-rvc",
				Namespace: "default",
			},
			Spec: SecurityCenterResourceValueConfigSpec{
				OrganizationRef: &refsv1beta1.OrganizationRef{External: "organizations/123456789"},
			},
			Status: SecurityCenterResourceValueConfigStatus{
				ExternalRef: ptr.To("organizations/123456789/resourceValueConfigs/test-rvc"),
			},
		}
		id, err := obj.GetIdentity(context.Background(), client)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		want := &SecurityCenterResourceValueConfigIdentity{
			Organization:        "123456789",
			ResourceValueConfig: "test-rvc",
		}
		if diff := cmp.Diff(want, id); diff != "" {
			t.Errorf("mismatch (-want +got):\n%s", diff)
		}
	})

	t.Run("GetIdentity errors on status.externalRef mismatch", func(t *testing.T) {
		obj := &SecurityCenterResourceValueConfig{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "test-rvc",
				Namespace: "default",
			},
			Spec: SecurityCenterResourceValueConfigSpec{
				OrganizationRef: &refsv1beta1.OrganizationRef{External: "organizations/123456789"},
			},
			Status: SecurityCenterResourceValueConfigStatus{
				ExternalRef: ptr.To("organizations/123456789/resourceValueConfigs/different-rvc"),
			},
		}
		_, err := obj.GetIdentity(context.Background(), client)
		if err == nil {
			t.Fatal("expected error on identity mismatch, got nil")
		}
	})
}
