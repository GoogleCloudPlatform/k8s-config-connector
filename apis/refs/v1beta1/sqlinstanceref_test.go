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

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestSQLInstanceRef_Normalize(t *testing.T) {
	scheme := runtime.NewScheme()

	sqlInstanceWithSelfLink := &unstructured.Unstructured{}
	sqlInstanceWithSelfLink.SetGroupVersionKind(schema.GroupVersionKind{
		Group:   "sql.cnrm.cloud.google.com",
		Version: "v1beta1",
		Kind:    "SQLInstance",
	})
	sqlInstanceWithSelfLink.SetName("ready-instance")
	sqlInstanceWithSelfLink.SetNamespace("test-ns")
	_ = unstructured.SetNestedField(sqlInstanceWithSelfLink.Object, "https://sqladmin.googleapis.com/sql/v1beta4/projects/test-project/instances/ready-instance", "status", "selfLink")

	sqlInstanceWithSpec := &unstructured.Unstructured{}
	sqlInstanceWithSpec.SetGroupVersionKind(schema.GroupVersionKind{
		Group:   "sql.cnrm.cloud.google.com",
		Version: "v1beta1",
		Kind:    "SQLInstance",
	})
	sqlInstanceWithSpec.SetName("spec-instance")
	sqlInstanceWithSpec.SetNamespace("test-ns")
	sqlInstanceWithSpec.SetAnnotations(map[string]string{
		"cnrm.cloud.google.com/project-id": "spec-project",
	})

	client := fake.NewClientBuilder().WithScheme(scheme).WithObjects(sqlInstanceWithSelfLink, sqlInstanceWithSpec).Build()
	ctx := context.Background()

	tests := []struct {
		name         string
		ref          *SQLInstanceRef
		wantExternal string
		wantErr      bool
	}{
		{
			name: "external already populated 4-token",
			ref: &SQLInstanceRef{
				External: "projects/p1/instances/i1",
			},
			wantExternal: "projects/p1/instances/i1",
		},
		{
			name: "external already populated 6-token normalized to 4-token",
			ref: &SQLInstanceRef{
				External: "projects/p1/locations/us-central1/instances/i1",
			},
			wantExternal: "projects/p1/instances/i1",
		},
		{
			name: "external with URL prefix trimmed",
			ref: &SQLInstanceRef{
				External: "https://sqladmin.googleapis.com/sql/v1beta4/projects/p1/instances/i1",
			},
			wantExternal: "projects/p1/instances/i1",
		},
		{
			name: "resolve from name with status.selfLink fallback",
			ref: &SQLInstanceRef{
				Name:      "ready-instance",
				Namespace: "test-ns",
			},
			wantExternal: "projects/test-project/instances/ready-instance",
		},
		{
			name: "resolve from name without status.selfLink returns error (unready)",
			ref: &SQLInstanceRef{
				Name:      "spec-instance",
				Namespace: "test-ns",
			},
			wantErr: true,
		},
		{
			name: "not found returns error",
			ref: &SQLInstanceRef{
				Name:      "missing-instance",
				Namespace: "test-ns",
			},
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.ref.Normalize(ctx, client, "test-ns")
			if (err != nil) != tc.wantErr {
				t.Fatalf("Normalize() error = %v, wantErr %v", err, tc.wantErr)
			}
			if !tc.wantErr && tc.ref.GetExternal() != tc.wantExternal {
				t.Errorf("GetExternal() = %q, want %q", tc.ref.GetExternal(), tc.wantExternal)
			}
		})
	}
}
