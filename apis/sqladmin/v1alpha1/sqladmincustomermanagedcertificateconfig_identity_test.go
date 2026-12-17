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
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestSQLAdminCustomerManagedCertificateConfig_GetIdentity(t *testing.T) {
	ctx := context.Background()

	scheme := runtime.NewScheme()
	_ = AddToScheme(scheme)

	sqlInstance := &unstructured.Unstructured{}
	sqlInstance.SetGroupVersionKind(schema.GroupVersionKind{
		Group:   "sql.cnrm.cloud.google.com",
		Version: "v1beta1",
		Kind:    "SQLInstance",
	})
	sqlInstance.SetName("my-instance")
	sqlInstance.SetNamespace("test-ns")
	_ = unstructured.SetNestedField(sqlInstance.Object, "https://sqladmin.googleapis.com/sql/v1beta4/projects/test-project/instances/my-instance", "status", "selfLink")

	fakeClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(sqlInstance).Build()

	tests := []struct {
		name    string
		obj     *SQLAdminCustomerManagedCertificateConfig
		want    *SQLAdminCustomerManagedCertificateConfigIdentity
		wantErr bool
	}{
		{
			name: "GetIdentity with external parentRef",
			obj: &SQLAdminCustomerManagedCertificateConfig{
				ObjectMeta: metav1.ObjectMeta{
					Namespace: "test-ns",
					Name:      "test-cert",
				},
				Spec: SQLAdminCustomerManagedCertificateConfigSpec{
					ParentRef: &refsv1beta1.SQLInstanceRef{
						External: "projects/test-project/instances/my-instance",
					},
				},
			},
			want: &SQLAdminCustomerManagedCertificateConfigIdentity{
				Project:                    "test-project",
				Instance:                   "my-instance",
				CustomerManagedCertificate: "test-cert",
			},
		},
		{
			name: "GetIdentity with K8s object parentRef",
			obj: &SQLAdminCustomerManagedCertificateConfig{
				ObjectMeta: metav1.ObjectMeta{
					Namespace: "test-ns",
					Name:      "test-cert",
				},
				Spec: SQLAdminCustomerManagedCertificateConfigSpec{
					ParentRef: &refsv1beta1.SQLInstanceRef{
						Name: "my-instance",
					},
				},
			},
			want: &SQLAdminCustomerManagedCertificateConfigIdentity{
				Project:                    "test-project",
				Instance:                   "my-instance",
				CustomerManagedCertificate: "test-cert",
			},
		},
		{
			name: "GetIdentity with resourceID override",
			obj: &SQLAdminCustomerManagedCertificateConfig{
				ObjectMeta: metav1.ObjectMeta{
					Namespace: "test-ns",
					Name:      "test-cert",
				},
				Spec: SQLAdminCustomerManagedCertificateConfigSpec{
					ParentRef: &refsv1beta1.SQLInstanceRef{
						External: "projects/test-project/instances/my-instance",
					},
					ResourceID: func() *string { s := "custom-id"; return &s }(),
				},
			},
			want: &SQLAdminCustomerManagedCertificateConfigIdentity{
				Project:                    "test-project",
				Instance:                   "my-instance",
				CustomerManagedCertificate: "custom-id",
			},
		},
		{
			name: "GetIdentity error when parentRef is nil",
			obj: &SQLAdminCustomerManagedCertificateConfig{
				ObjectMeta: metav1.ObjectMeta{
					Namespace: "test-ns",
					Name:      "test-cert",
				},
				Spec: SQLAdminCustomerManagedCertificateConfigSpec{},
			},
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := tc.obj.GetIdentity(ctx, fakeClient)
			if (err != nil) != tc.wantErr {
				t.Fatalf("GetIdentity() error = %v, wantErr %v", err, tc.wantErr)
			}
			if !tc.wantErr {
				gotIdentity, ok := got.(*SQLAdminCustomerManagedCertificateConfigIdentity)
				if !ok {
					t.Fatalf("GetIdentity() returned unexpected type %T", got)
				}
				if diff := cmp.Diff(tc.want, gotIdentity); diff != "" {
					t.Errorf("GetIdentity() mismatch (-want +got):\n%s", diff)
				}
			}
		})
	}
}
