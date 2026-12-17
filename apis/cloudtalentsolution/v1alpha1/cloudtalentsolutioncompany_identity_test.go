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

	"github.com/google/go-cmp/cmp"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func ptr(s string) *string {
	return &s
}

func TestCloudTalentSolutionCompanyIdentity_FromExternal(t *testing.T) {
	tests := []struct {
		name       string
		ref        string
		wantErr    bool
		want       *CloudTalentSolutionCompanyIdentity
		wantParent string
	}{
		{
			name: "valid reference",
			ref:  "projects/my-project/tenants/my-tenant/companies/my-company",
			want: &CloudTalentSolutionCompanyIdentity{
				Project: "my-project",
				Tenant:  "my-tenant",
				Company: "my-company",
			},
			wantParent: "projects/my-project/tenants/my-tenant",
		},
		{
			name:    "invalid reference format",
			ref:     "invalid/format",
			wantErr: true,
		},
		{
			name: "full url",
			ref:  "https://jobs.googleapis.com/projects/my-project/tenants/my-tenant/companies/my-company",
			want: &CloudTalentSolutionCompanyIdentity{
				Project: "my-project",
				Tenant:  "my-tenant",
				Company: "my-company",
			},
			wantParent: "projects/my-project/tenants/my-tenant",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			i := &CloudTalentSolutionCompanyIdentity{}
			err := i.FromExternal(tt.ref)
			if (err != nil) != tt.wantErr {
				t.Fatalf("FromExternal() error = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr {
				if diff := cmp.Diff(tt.want, i); diff != "" {
					t.Errorf("FromExternal mismatch (-want +got):\n%s", diff)
				}
				if gotParent := i.ParentString(); gotParent != tt.wantParent {
					t.Errorf("ParentString() = %v, want %v", gotParent, tt.wantParent)
				}
				if i.Host() != "jobs.googleapis.com" {
					t.Errorf("Host() = %v, want jobs.googleapis.com", i.Host())
				}
			}
		})
	}
}

func TestCloudTalentSolutionCompany_GetIdentity(t *testing.T) {
	ctx := context.Background()
	scheme := runtime.NewScheme()
	_ = AddToScheme(scheme)

	tenantObj := &CloudTalentSolutionTenant{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-tenant",
			Namespace: "test-ns",
		},
		Status: CloudTalentSolutionTenantStatus{
			ExternalRef: ptr("projects/my-project/tenants/resolved-tenant"),
		},
	}
	fakeClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(tenantObj).Build()

	tests := []struct {
		name    string
		obj     *CloudTalentSolutionCompany
		wantErr bool
		want    *CloudTalentSolutionCompanyIdentity
	}{
		{
			name: "spec with parentRef external and resourceID",
			obj: &CloudTalentSolutionCompany{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-company",
					Namespace: "test-ns",
				},
				Spec: CloudTalentSolutionCompanySpec{
					ParentRef: &CloudTalentSolutionTenantRef{
						External: "projects/my-project/tenants/my-tenant",
					},
					ResourceID: ptr("custom-company-id"),
				},
			},
			want: &CloudTalentSolutionCompanyIdentity{
				Project: "my-project",
				Tenant:  "my-tenant",
				Company: "custom-company-id",
			},
		},
		{
			name: "spec with parentRef external and fallback to metadata.name",
			obj: &CloudTalentSolutionCompany{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "k8s-company-name",
					Namespace: "test-ns",
				},
				Spec: CloudTalentSolutionCompanySpec{
					ParentRef: &CloudTalentSolutionTenantRef{
						External: "projects/my-project/tenants/my-tenant",
					},
				},
			},
			want: &CloudTalentSolutionCompanyIdentity{
				Project: "my-project",
				Tenant:  "my-tenant",
				Company: "k8s-company-name",
			},
		},
		{
			name: "spec with parentRef name resolved via client reader",
			obj: &CloudTalentSolutionCompany{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "k8s-company-name",
					Namespace: "test-ns",
				},
				Spec: CloudTalentSolutionCompanySpec{
					ParentRef: &CloudTalentSolutionTenantRef{
						Name: "test-tenant",
					},
				},
			},
			want: &CloudTalentSolutionCompanyIdentity{
				Project: "my-project",
				Tenant:  "resolved-tenant",
				Company: "k8s-company-name",
			},
		},
		{
			name: "missing parentRef returns error",
			obj: &CloudTalentSolutionCompany{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-company",
					Namespace: "test-ns",
				},
				Spec: CloudTalentSolutionCompanySpec{},
			},
			wantErr: true,
		},
		{
			name: "status.externalRef updates server-generated company ID",
			obj: &CloudTalentSolutionCompany{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-company",
					Namespace: "test-ns",
				},
				Spec: CloudTalentSolutionCompanySpec{
					ParentRef: &CloudTalentSolutionTenantRef{
						External: "projects/my-project/tenants/my-tenant",
					},
				},
				Status: CloudTalentSolutionCompanyStatus{
					ExternalRef: ptr("projects/my-project/tenants/my-tenant/companies/server-assigned-id"),
				},
			},
			want: &CloudTalentSolutionCompanyIdentity{
				Project: "my-project",
				Tenant:  "my-tenant",
				Company: "server-assigned-id",
			},
		},
		{
			name: "status.externalRef parent mismatch returns error",
			obj: &CloudTalentSolutionCompany{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-company",
					Namespace: "test-ns",
				},
				Spec: CloudTalentSolutionCompanySpec{
					ParentRef: &CloudTalentSolutionTenantRef{
						External: "projects/my-project/tenants/my-tenant",
					},
				},
				Status: CloudTalentSolutionCompanyStatus{
					ExternalRef: ptr("projects/other-project/tenants/other-tenant/companies/server-assigned-id"),
				},
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tt.obj.GetIdentity(ctx, fakeClient)
			if (err != nil) != tt.wantErr {
				t.Fatalf("GetIdentity() error = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr {
				diff := cmp.Diff(tt.want, got.(*CloudTalentSolutionCompanyIdentity))
				if diff != "" {
					t.Errorf("GetIdentity mismatch (-want +got):\n%s", diff)
				}
			}
		})
	}
}
