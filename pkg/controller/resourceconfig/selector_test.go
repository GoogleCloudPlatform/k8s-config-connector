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

package resourceconfig

import (
	"testing"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

func TestRequiresDirectController(t *testing.T) {
	tests := []struct {
		name       string
		gvk        schema.GroupVersionKind
		parentKind any
		want       bool
		wantErr    bool
	}{
		{
			name: "Secret Manager tag binding",
			gvk: schema.GroupVersionKind{
				Group:   "tags.cnrm.cloud.google.com",
				Version: "v1beta1",
				Kind:    "TagsTagBinding",
			},
			parentKind: "SecretManagerSecret",
			want:       true,
		},
		{
			name: "Project tag binding",
			gvk: schema.GroupVersionKind{
				Group:   "tags.cnrm.cloud.google.com",
				Version: "v1beta1",
				Kind:    "TagsTagBinding",
			},
			parentKind: "Project",
		},
		{
			name: "unrelated resource",
			gvk: schema.GroupVersionKind{
				Group:   "secretmanager.cnrm.cloud.google.com",
				Version: "v1beta1",
				Kind:    "SecretManagerSecret",
			},
		},
		{
			name: "invalid parent kind",
			gvk: schema.GroupVersionKind{
				Group:   "tags.cnrm.cloud.google.com",
				Version: "v1beta1",
				Kind:    "TagsTagBinding",
			},
			parentKind: []any{"SecretManagerSecret"},
			wantErr:    true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u := &unstructured.Unstructured{}
			u.SetGroupVersionKind(tt.gvk)
			if tt.parentKind != nil {
				u.Object["spec"] = map[string]any{
					"parentRef": map[string]any{
						"kind": tt.parentKind,
					},
				}
			}

			got, err := RequiresDirectController(u)
			if (err != nil) != tt.wantErr {
				t.Fatalf("RequiresDirectController() error = %v, wantErr %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("RequiresDirectController() = %v, want %v", got, tt.want)
			}
		})
	}
}
