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

package testreconciler

import (
	"testing"

	operatorv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/operator/pkg/apis/core/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/k8s"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestReconcilerTypeForObject_BigQueryTableBigtableOptions(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := corev1.AddToScheme(scheme); err != nil {
		t.Fatalf("failed to add corev1 to scheme: %v", err)
	}
	if err := operatorv1beta1.AddToScheme(scheme); err != nil {
		t.Fatalf("failed to add operatorv1beta1 to scheme: %v", err)
	}
	fakeClient := fake.NewClientBuilder().WithScheme(scheme).Build()

	tests := []struct {
		name string
		spec map[string]any
		want k8s.ReconcilerType
	}{
		{
			name: "unannotated BigQueryTable with bigtableOptions routes to Direct",
			spec: map[string]any{
				"externalDataConfiguration": map[string]any{
					"autodetect":   false,
					"sourceFormat": "BIGTABLE",
					"sourceUris":   []any{"https://googleapis.com/bigtable/projects/p/instances/i/tables/t"},
					"bigtableOptions": map[string]any{
						"readRowkeyAsString": true,
					},
				},
			},
			want: k8s.ReconcilerTypeDirect,
		},
		{
			name: "unannotated BigQueryTable without bigtableOptions routes to Terraform",
			spec: map[string]any{
				"externalDataConfiguration": map[string]any{
					"autodetect":   true,
					"sourceFormat": "AVRO",
					"sourceUris":   []any{"gs://bucket/file.avro"},
				},
			},
			want: k8s.ReconcilerTypeTerraform,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u := &unstructured.Unstructured{
				Object: map[string]any{
					"apiVersion": "bigquery.cnrm.cloud.google.com/v1beta1",
					"kind":       "BigQueryTable",
					"metadata": map[string]any{
						"name":      "test-table",
						"namespace": "default",
					},
					"spec": tt.spec,
				},
			}
			got, err := ReconcilerTypeForObject(u, fakeClient)
			if err != nil {
				t.Fatalf("ReconcilerTypeForObject() unexpected error: %v", err)
			}
			if got != tt.want {
				t.Errorf("ReconcilerTypeForObject() = %v, want %v", got, tt.want)
			}
		})
	}
}
