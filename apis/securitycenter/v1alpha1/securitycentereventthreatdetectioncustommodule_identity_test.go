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

	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/google/go-cmp/cmp"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestSecuritycenterEventThreatDetectionCustomModuleIdentity_FromExternal(t *testing.T) {
	tests := []struct {
		name       string
		ref        string
		wantErr    bool
		want       *SecuritycenterEventThreatDetectionCustomModuleIdentity
		wantString string
		wantParent string
	}{
		{
			name:       "project scope",
			ref:        "projects/test-project/eventThreatDetectionSettings/customModules/12345",
			want:       &SecuritycenterEventThreatDetectionCustomModuleIdentity{Project: "test-project", Module: "12345"},
			wantString: "projects/test-project/eventThreatDetectionSettings/customModules/12345",
			wantParent: "projects/test-project/eventThreatDetectionSettings",
		},
		{
			name:       "folder scope",
			ref:        "folders/123456/eventThreatDetectionSettings/customModules/12345",
			want:       &SecuritycenterEventThreatDetectionCustomModuleIdentity{Folder: "123456", Module: "12345"},
			wantString: "folders/123456/eventThreatDetectionSettings/customModules/12345",
			wantParent: "folders/123456/eventThreatDetectionSettings",
		},
		{
			name:       "organization scope",
			ref:        "organizations/789012/eventThreatDetectionSettings/customModules/12345",
			want:       &SecuritycenterEventThreatDetectionCustomModuleIdentity{Organization: "789012", Module: "12345"},
			wantString: "organizations/789012/eventThreatDetectionSettings/customModules/12345",
			wantParent: "organizations/789012/eventThreatDetectionSettings",
		},
		{
			name:       "project scope with host prefix",
			ref:        "//securitycenter.googleapis.com/projects/test-project/eventThreatDetectionSettings/customModules/12345",
			want:       &SecuritycenterEventThreatDetectionCustomModuleIdentity{Project: "test-project", Module: "12345"},
			wantString: "projects/test-project/eventThreatDetectionSettings/customModules/12345",
			wantParent: "projects/test-project/eventThreatDetectionSettings",
		},
		{
			name:    "invalid format",
			ref:     "invalid/format",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			i := &SecuritycenterEventThreatDetectionCustomModuleIdentity{}
			err := i.FromExternal(tt.ref)
			if (err != nil) != tt.wantErr {
				t.Fatalf("FromExternal() error = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr {
				if diff := cmp.Diff(tt.want, i); diff != "" {
					t.Errorf("FromExternal() mismatch (-want +got):\n%s", diff)
				}
				if got := i.String(); got != tt.wantString {
					t.Errorf("String() = %q, want %q", got, tt.wantString)
				}
				if got := i.ParentString(); got != tt.wantParent {
					t.Errorf("ParentString() = %q, want %q", got, tt.wantParent)
				}
			}
		})
	}
}

func TestSecuritycenterEventThreatDetectionCustomModuleIdentity_GetIdentityFromSpec(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = AddToScheme(scheme)
	client := fake.NewClientBuilder().WithScheme(scheme).Build()

	resourceID := "12345"

	t.Run("projectRef specified", func(t *testing.T) {
		obj := &SecuritycenterEventThreatDetectionCustomModule{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "test-module",
				Namespace: "default",
			},
			Spec: SecuritycenterEventThreatDetectionCustomModuleSpec{
				ProjectRef: &refsv1beta1.ProjectRef{External: "spec-project"},
				ResourceID: &resourceID,
			},
		}
		id, err := getIdentityFromSecuritycenterEventThreatDetectionCustomModuleSpec(context.Background(), client, obj)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		want := &SecuritycenterEventThreatDetectionCustomModuleIdentity{
			Project: "spec-project",
			Module:  "12345",
		}
		if diff := cmp.Diff(want, id); diff != "" {
			t.Errorf("mismatch (-want +got):\n%s", diff)
		}
	})

	t.Run("folderRef specified", func(t *testing.T) {
		obj := &SecuritycenterEventThreatDetectionCustomModule{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "test-module",
				Namespace: "default",
			},
			Spec: SecuritycenterEventThreatDetectionCustomModuleSpec{
				FolderRef:  &refsv1beta1.FolderRef{External: "folders/123456"},
				ResourceID: &resourceID,
			},
		}
		id, err := getIdentityFromSecuritycenterEventThreatDetectionCustomModuleSpec(context.Background(), client, obj)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		want := &SecuritycenterEventThreatDetectionCustomModuleIdentity{
			Folder: "123456",
			Module: "12345",
		}
		if diff := cmp.Diff(want, id); diff != "" {
			t.Errorf("mismatch (-want +got):\n%s", diff)
		}
	})

	t.Run("organizationRef specified", func(t *testing.T) {
		obj := &SecuritycenterEventThreatDetectionCustomModule{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "test-module",
				Namespace: "default",
			},
			Spec: SecuritycenterEventThreatDetectionCustomModuleSpec{
				OrganizationRef: &refsv1beta1.OrganizationRef{External: "organizations/789012"},
				ResourceID:      &resourceID,
			},
		}
		id, err := getIdentityFromSecuritycenterEventThreatDetectionCustomModuleSpec(context.Background(), client, obj)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		want := &SecuritycenterEventThreatDetectionCustomModuleIdentity{
			Organization: "789012",
			Module:       "12345",
		}
		if diff := cmp.Diff(want, id); diff != "" {
			t.Errorf("mismatch (-want +got):\n%s", diff)
		}
	})

	t.Run("multiple parents error", func(t *testing.T) {
		obj := &SecuritycenterEventThreatDetectionCustomModule{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "test-module",
				Namespace: "default",
			},
			Spec: SecuritycenterEventThreatDetectionCustomModuleSpec{
				ProjectRef: &refsv1beta1.ProjectRef{External: "spec-project"},
				FolderRef:  &refsv1beta1.FolderRef{External: "folders/123456"},
				ResourceID: &resourceID,
			},
		}
		_, err := getIdentityFromSecuritycenterEventThreatDetectionCustomModuleSpec(context.Background(), client, obj)
		if err == nil {
			t.Fatal("expected error with multiple parents specified, got nil")
		}
	})

	t.Run("server-generated identity resolved from status.externalRef", func(t *testing.T) {
		obj := &SecuritycenterEventThreatDetectionCustomModule{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "test-module",
				Namespace: "default",
			},
			Spec: SecuritycenterEventThreatDetectionCustomModuleSpec{
				ProjectRef: &refsv1beta1.ProjectRef{External: "spec-project"},
			},
			Status: SecuritycenterEventThreatDetectionCustomModuleStatus{
				ExternalRef: ptr.To("projects/spec-project/eventThreatDetectionSettings/customModules/server-gen-999"),
			},
		}
		id, err := obj.GetIdentity(context.Background(), client)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		want := &SecuritycenterEventThreatDetectionCustomModuleIdentity{
			Project: "spec-project",
			Module:  "server-gen-999",
		}
		if diff := cmp.Diff(want, id); diff != "" {
			t.Errorf("mismatch (-want +got):\n%s", diff)
		}
	})
}
