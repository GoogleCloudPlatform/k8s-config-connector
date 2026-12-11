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
	"strings"
	"testing"

	parent "github.com/GoogleCloudPlatform/k8s-config-connector/apis/common/parent"
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/google/go-cmp/cmp"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestSecurityCenterManagementSecurityCenterServiceIdentity_FromExternal(t *testing.T) {
	tests := []struct {
		name    string
		ref     string
		wantErr bool
		want    *SecurityCenterManagementSecurityCenterServiceIdentity
	}{
		{
			name: "valid reference",
			ref:  "projects/my-project/locations/global/securityCenterServices/container-threat-detection",
			want: &SecurityCenterManagementSecurityCenterServiceIdentity{
				Project:  "my-project",
				Location: "global",
				Service:  "container-threat-detection",
			},
		},
		{
			name: "valid reference with full https url",
			ref:  "https://securitycentermanagement.googleapis.com/projects/my-project/locations/global/securityCenterServices/container-threat-detection",
			want: &SecurityCenterManagementSecurityCenterServiceIdentity{
				Project:  "my-project",
				Location: "global",
				Service:  "container-threat-detection",
			},
		},
		{
			name: "valid reference with host prefix",
			ref:  "//securitycentermanagement.googleapis.com/projects/my-project/locations/global/securityCenterServices/container-threat-detection",
			want: &SecurityCenterManagementSecurityCenterServiceIdentity{
				Project:  "my-project",
				Location: "global",
				Service:  "container-threat-detection",
			},
		},
		{
			name:    "invalid reference format",
			ref:     "invalid/format",
			wantErr: true,
		},
		{
			name:    "invalid parent prefix",
			ref:     "folders/123/locations/global/securityCenterServices/container-threat-detection",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			i := &SecurityCenterManagementSecurityCenterServiceIdentity{}
			err := i.FromExternal(tt.ref)
			if (err != nil) != tt.wantErr {
				t.Fatalf("FromExternal() error = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr {
				if diff := cmp.Diff(tt.want, i); diff != "" {
					t.Errorf("FromExternal() mismatch (-want +got):\n%s", diff)
				}
			}
		})
	}
}

func TestSecurityCenterManagementSecurityCenterServiceIdentity_StringAndParent(t *testing.T) {
	id := &SecurityCenterManagementSecurityCenterServiceIdentity{
		Project:  "my-project",
		Location: "global",
		Service:  "event-threat-detection",
	}

	wantString := "projects/my-project/locations/global/securityCenterServices/event-threat-detection"
	if got := id.String(); got != wantString {
		t.Errorf("String() = %q, want %q", got, wantString)
	}

	wantParent := "projects/my-project/locations/global"
	if got := id.ParentString(); got != wantParent {
		t.Errorf("ParentString() = %q, want %q", got, wantParent)
	}
}

func TestSecurityCenterManagementSecurityCenterService_GetIdentity(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = AddToScheme(scheme)
	client := fake.NewClientBuilder().WithScheme(scheme).Build()

	resourceID := "custom-service-id"
	externalRef := "projects/my-project/locations/global/securityCenterServices/custom-service-id"
	differentExternalRef := "projects/other-project/locations/global/securityCenterServices/custom-service-id"

	tests := []struct {
		name    string
		obj     *SecurityCenterManagementSecurityCenterService
		want    *SecurityCenterManagementSecurityCenterServiceIdentity
		wantErr string
	}{
		{
			name: "resolve from ProjectRef and ResourceID",
			obj: &SecurityCenterManagementSecurityCenterService{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-service",
					Namespace: "default",
				},
				Spec: SecurityCenterManagementSecurityCenterServiceSpec{
					ProjectAndLocationRef: &parent.ProjectAndLocationRef{
						ProjectRef: &refsv1beta1.ProjectRef{
							External: "my-project",
						},
						Location: "global",
					},
					ResourceID: &resourceID,
				},
			},
			want: &SecurityCenterManagementSecurityCenterServiceIdentity{
				Project:  "my-project",
				Location: "global",
				Service:  "custom-service-id",
			},
		},
		{
			name: "fallback to metadata.name when ResourceID is nil",
			obj: &SecurityCenterManagementSecurityCenterService{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "event-threat-detection",
					Namespace: "default",
				},
				Spec: SecurityCenterManagementSecurityCenterServiceSpec{
					ProjectAndLocationRef: &parent.ProjectAndLocationRef{
						ProjectRef: &refsv1beta1.ProjectRef{
							External: "my-project",
						},
						Location: "global",
					},
				},
			},
			want: &SecurityCenterManagementSecurityCenterServiceIdentity{
				Project:  "my-project",
				Location: "global",
				Service:  "event-threat-detection",
			},
		},
		{
			name: "fallback to project-id annotation when ProjectRef is nil",
			obj: &SecurityCenterManagementSecurityCenterService{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "security-health-analytics",
					Namespace: "default",
					Annotations: map[string]string{
						"cnrm.cloud.google.com/project-id": "annotated-project",
					},
				},
				Spec: SecurityCenterManagementSecurityCenterServiceSpec{
					ProjectAndLocationRef: &parent.ProjectAndLocationRef{
						Location: "global",
					},
				},
			},
			want: &SecurityCenterManagementSecurityCenterServiceIdentity{
				Project:  "annotated-project",
				Location: "global",
				Service:  "security-health-analytics",
			},
		},
		{
			name: "cross-check matches status.externalRef",
			obj: &SecurityCenterManagementSecurityCenterService{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-service",
					Namespace: "default",
				},
				Spec: SecurityCenterManagementSecurityCenterServiceSpec{
					ProjectAndLocationRef: &parent.ProjectAndLocationRef{
						ProjectRef: &refsv1beta1.ProjectRef{
							External: "my-project",
						},
						Location: "global",
					},
					ResourceID: &resourceID,
				},
				Status: SecurityCenterManagementSecurityCenterServiceStatus{
					ExternalRef: &externalRef,
				},
			},
			want: &SecurityCenterManagementSecurityCenterServiceIdentity{
				Project:  "my-project",
				Location: "global",
				Service:  "custom-service-id",
			},
		},
		{
			name: "cross-check fails when status.externalRef differs",
			obj: &SecurityCenterManagementSecurityCenterService{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-service",
					Namespace: "default",
				},
				Spec: SecurityCenterManagementSecurityCenterServiceSpec{
					ProjectAndLocationRef: &parent.ProjectAndLocationRef{
						ProjectRef: &refsv1beta1.ProjectRef{
							External: "my-project",
						},
						Location: "global",
					},
					ResourceID: &resourceID,
				},
				Status: SecurityCenterManagementSecurityCenterServiceStatus{
					ExternalRef: &differentExternalRef,
				},
			},
			wantErr: "cannot change SecurityCenterManagementSecurityCenterService identity",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tt.obj.GetIdentity(context.Background(), client)
			if tt.wantErr != "" {
				if err == nil {
					t.Fatalf("GetIdentity() expected error containing %q, got nil", tt.wantErr)
				}
				if !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("GetIdentity() error = %v, want containing %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("GetIdentity() unexpected error: %v", err)
			}
			gotIdentity, ok := got.(*SecurityCenterManagementSecurityCenterServiceIdentity)
			if !ok {
				t.Fatalf("GetIdentity() returned unexpected type %T", got)
			}
			if diff := cmp.Diff(tt.want, gotIdentity); diff != "" {
				t.Errorf("GetIdentity() mismatch (-want +got):\n%s", diff)
			}
		})
	}
}
