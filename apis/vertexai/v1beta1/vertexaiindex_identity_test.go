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

	"github.com/GoogleCloudPlatform/k8s-config-connector/apis/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/apis/common/identity"
	refs "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs"
	"github.com/google/go-cmp/cmp"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestVertexAIIndexIdentity_FromExternal(t *testing.T) {
	tests := []struct {
		name    string
		ref     string
		wantErr bool
		want    *VertexAIIndexIdentity
	}{
		{
			name: "valid reference",
			ref:  "projects/my-project/locations/us-central1/indexes/my-index",
			want: &VertexAIIndexIdentity{
				Project:  "my-project",
				Location: "us-central1",
				Index:    "my-index",
			},
		},
		{
			name:    "invalid reference format",
			ref:     "invalid/format",
			wantErr: true,
		},
		{
			name: "full url",
			ref:  "https://aiplatform.googleapis.com/projects/my-project/locations/us-central1/indexes/my-index",
			want: &VertexAIIndexIdentity{
				Project:  "my-project",
				Location: "us-central1",
				Index:    "my-index",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := &VertexAIIndexIdentity{}
			err := got.FromExternal(tt.ref)
			if (err != nil) != tt.wantErr {
				t.Fatalf("FromExternal() error = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr {
				if diff := cmp.Diff(tt.want, got); diff != "" {
					t.Errorf("FromExternal mismatch (-want +got):\n%s", diff)
				}
			}
		})
	}
}

func TestVertexAIIndex_Conformance(t *testing.T) {
	identity.AssertConformance(t, identity.ConformanceCase[VertexAIIndexIdentity]{
		SampleExternal:        "projects/my-project/locations/us-central1/indexes/1234567890",
		WantHost:              "aiplatform.googleapis.com",
		WantParent:            "projects/my-project/locations/us-central1",
		ExpectServerGenerated: true,
		Ref:                   &VertexAIIndexRef{},
		WantIdentity: &VertexAIIndexIdentity{
			Project:  "my-project",
			Location: "us-central1",
			Index:    "1234567890",
		},
	})
}

func TestVertexAIIndex_GetIdentity(t *testing.T) {
	ctx := context.Background()
	scheme := runtime.NewScheme()
	if err := SchemeBuilder.AddToScheme(scheme); err != nil {
		t.Fatalf("failed to add to scheme: %v", err)
	}
	fakeClient := fake.NewClientBuilder().WithScheme(scheme).Build()

	tests := []struct {
		name    string
		obj     *VertexAIIndex
		want    *VertexAIIndexIdentity
		wantErr bool
	}{
		{
			name: "spec with resourceID and no status",
			obj: &VertexAIIndex{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-index",
					Namespace: "default",
				},
				Spec: VertexAIIndexSpec{
					ProjectRef: refs.ProjectRef{
						External: "my-project",
					},
					Region:     "us-central1",
					ResourceID: common.LazyPtr("1234567890"),
				},
			},
			want: &VertexAIIndexIdentity{
				Project:  "my-project",
				Location: "us-central1",
				Index:    "1234567890",
			},
		},
		{
			name: "spec without resourceID (server generated) and no status",
			obj: &VertexAIIndex{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-index",
					Namespace: "default",
				},
				Spec: VertexAIIndexSpec{
					ProjectRef: refs.ProjectRef{
						External: "my-project",
					},
					Region: "us-central1",
				},
			},
			want: &VertexAIIndexIdentity{
				Project:  "my-project",
				Location: "us-central1",
				Index:    "",
			},
		},
		{
			name: "spec without resourceID and status.externalRef populated",
			obj: &VertexAIIndex{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-index",
					Namespace: "default",
				},
				Spec: VertexAIIndexSpec{
					ProjectRef: refs.ProjectRef{
						External: "my-project",
					},
					Region: "us-central1",
				},
				Status: VertexAIIndexStatus{
					ExternalRef: common.LazyPtr("projects/my-project/locations/us-central1/indexes/9876543210"),
				},
			},
			want: &VertexAIIndexIdentity{
				Project:  "my-project",
				Location: "us-central1",
				Index:    "9876543210",
			},
		},
		{
			name: "spec with resourceID matching status.externalRef",
			obj: &VertexAIIndex{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-index",
					Namespace: "default",
				},
				Spec: VertexAIIndexSpec{
					ProjectRef: refs.ProjectRef{
						External: "my-project",
					},
					Region:     "us-central1",
					ResourceID: common.LazyPtr("1234567890"),
				},
				Status: VertexAIIndexStatus{
					ExternalRef: common.LazyPtr("projects/my-project/locations/us-central1/indexes/1234567890"),
				},
			},
			want: &VertexAIIndexIdentity{
				Project:  "my-project",
				Location: "us-central1",
				Index:    "1234567890",
			},
		},
		{
			name: "spec with resourceID mismatching status.externalRef",
			obj: &VertexAIIndex{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-index",
					Namespace: "default",
				},
				Spec: VertexAIIndexSpec{
					ProjectRef: refs.ProjectRef{
						External: "my-project",
					},
					Region:     "us-central1",
					ResourceID: common.LazyPtr("1234567890"),
				},
				Status: VertexAIIndexStatus{
					ExternalRef: common.LazyPtr("projects/my-project/locations/us-central1/indexes/9999999999"),
				},
			},
			wantErr: true,
		},
		{
			name: "missing region in spec",
			obj: &VertexAIIndex{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-index",
					Namespace: "default",
				},
				Spec: VertexAIIndexSpec{
					ProjectRef: refs.ProjectRef{
						External: "my-project",
					},
					Region: "",
				},
			},
			wantErr: true,
		},
		{
			name: "invalid status.externalRef",
			obj: &VertexAIIndex{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-index",
					Namespace: "default",
				},
				Spec: VertexAIIndexSpec{
					ProjectRef: refs.ProjectRef{
						External: "my-project",
					},
					Region: "us-central1",
				},
				Status: VertexAIIndexStatus{
					ExternalRef: common.LazyPtr("invalid-ref"),
				},
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotIdentity, err := tt.obj.GetIdentity(ctx, fakeClient)
			if (err != nil) != tt.wantErr {
				t.Fatalf("GetIdentity() error = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr {
				got, ok := gotIdentity.(*VertexAIIndexIdentity)
				if !ok {
					t.Fatalf("returned identity is not *VertexAIIndexIdentity, got %T", gotIdentity)
				}
				if diff := cmp.Diff(tt.want, got); diff != "" {
					t.Errorf("GetIdentity() mismatch (-want +got):\n%s", diff)
				}
			}
		})
	}
}

func TestVertexAIIndexRef_Normalize(t *testing.T) {
	ctx := context.Background()
	scheme := runtime.NewScheme()
	if err := SchemeBuilder.AddToScheme(scheme); err != nil {
		t.Fatalf("failed to add to scheme: %v", err)
	}
	if err := corev1.AddToScheme(scheme); err != nil {
		t.Fatalf("failed to add corev1 to scheme: %v", err)
	}

	t.Run("external reference already specified", func(t *testing.T) {
		ref := &VertexAIIndexRef{
			External: "projects/my-project/locations/us-central1/indexes/1234567890",
		}
		fakeClient := fake.NewClientBuilder().WithScheme(scheme).Build()
		if err := ref.Normalize(ctx, fakeClient, "default"); err != nil {
			t.Fatalf("Normalize() error = %v", err)
		}
		if ref.External != "projects/my-project/locations/us-central1/indexes/1234567890" {
			t.Errorf("got External = %q, want %q", ref.External, "projects/my-project/locations/us-central1/indexes/1234567890")
		}
	})

	t.Run("invalid external reference", func(t *testing.T) {
		ref := &VertexAIIndexRef{
			External: "invalid-external-ref",
		}
		fakeClient := fake.NewClientBuilder().WithScheme(scheme).Build()
		if err := ref.Normalize(ctx, fakeClient, "default"); err == nil {
			t.Fatalf("Normalize() expected error for invalid external ref, got nil")
		}
	})

	t.Run("resolve from status.externalRef", func(t *testing.T) {
		u := &unstructured.Unstructured{
			Object: map[string]interface{}{
				"apiVersion": GroupVersion.String(),
				"kind":       "VertexAIIndex",
				"metadata": map[string]interface{}{
					"name":      "my-index",
					"namespace": "default",
				},
				"status": map[string]interface{}{
					"externalRef": "projects/p1/locations/us-central1/indexes/idx1",
				},
			},
		}
		fakeClient := fake.NewClientBuilder().WithScheme(scheme).WithRuntimeObjects(u).Build()
		ref := &VertexAIIndexRef{
			Name: "my-index",
		}
		if err := ref.Normalize(ctx, fakeClient, "default"); err != nil {
			t.Fatalf("Normalize() error = %v", err)
		}
		if ref.External != "projects/p1/locations/us-central1/indexes/idx1" {
			t.Errorf("got External = %q, want %q", ref.External, "projects/p1/locations/us-central1/indexes/idx1")
		}
	})

	t.Run("resolve from status.name fallback", func(t *testing.T) {
		u := &unstructured.Unstructured{
			Object: map[string]interface{}{
				"apiVersion": GroupVersion.String(),
				"kind":       "VertexAIIndex",
				"metadata": map[string]interface{}{
					"name":      "my-index",
					"namespace": "default",
				},
				"status": map[string]interface{}{
					"name": "projects/p1/locations/us-central1/indexes/idx2",
				},
			},
		}
		// Use empty scheme so fakeClient treats object purely as unstructured
		unstructuredScheme := runtime.NewScheme()
		fakeClient := fake.NewClientBuilder().WithScheme(unstructuredScheme).WithRuntimeObjects(u).Build()
		ref := &VertexAIIndexRef{
			Name: "my-index",
		}
		if err := ref.Normalize(ctx, fakeClient, "default"); err != nil {
			t.Fatalf("Normalize() error = %v", err)
		}
		if ref.External != "projects/p1/locations/us-central1/indexes/idx2" {
			t.Errorf("got External = %q, want %q", ref.External, "projects/p1/locations/us-central1/indexes/idx2")
		}
	})

	t.Run("resolve from status.observedState.name fallback", func(t *testing.T) {
		u := &unstructured.Unstructured{
			Object: map[string]interface{}{
				"apiVersion": GroupVersion.String(),
				"kind":       "VertexAIIndex",
				"metadata": map[string]interface{}{
					"name":      "my-index",
					"namespace": "default",
				},
				"status": map[string]interface{}{
					"observedState": map[string]interface{}{
						"name": "projects/p1/locations/us-central1/indexes/idx3",
					},
				},
			},
		}
		fakeClient := fake.NewClientBuilder().WithScheme(scheme).WithRuntimeObjects(u).Build()
		ref := &VertexAIIndexRef{
			Name: "my-index",
		}
		if err := ref.Normalize(ctx, fakeClient, "default"); err != nil {
			t.Fatalf("Normalize() error = %v", err)
		}
		if ref.External != "projects/p1/locations/us-central1/indexes/idx3" {
			t.Errorf("got External = %q, want %q", ref.External, "projects/p1/locations/us-central1/indexes/idx3")
		}
	})

	t.Run("resolve from ready resource with spec.resourceID", func(t *testing.T) {
		u := &unstructured.Unstructured{
			Object: map[string]interface{}{
				"apiVersion": GroupVersion.String(),
				"kind":       "VertexAIIndex",
				"metadata": map[string]interface{}{
					"name":      "my-index",
					"namespace": "default",
				},
				"spec": map[string]interface{}{
					"projectRef": map[string]interface{}{
						"external": "p1",
					},
					"region":     "us-central1",
					"resourceID": "idx4",
				},
				"status": map[string]interface{}{
					"conditions": []interface{}{
						map[string]interface{}{
							"type":   "Ready",
							"status": "True",
						},
					},
				},
			},
		}
		fakeClient := fake.NewClientBuilder().WithScheme(scheme).WithRuntimeObjects(u).Build()
		ref := &VertexAIIndexRef{
			Name: "my-index",
		}
		if err := ref.Normalize(ctx, fakeClient, "default"); err != nil {
			t.Fatalf("Normalize() error = %v", err)
		}
		if ref.External != "projects/p1/locations/us-central1/indexes/idx4" {
			t.Errorf("got External = %q, want %q", ref.External, "projects/p1/locations/us-central1/indexes/idx4")
		}
	})

	t.Run("unready resource returns error", func(t *testing.T) {
		u := &unstructured.Unstructured{
			Object: map[string]interface{}{
				"apiVersion": GroupVersion.String(),
				"kind":       "VertexAIIndex",
				"metadata": map[string]interface{}{
					"name":      "my-index",
					"namespace": "default",
				},
				"spec": map[string]interface{}{
					"projectRef": map[string]interface{}{
						"external": "p1",
					},
					"region": "us-central1",
				},
				"status": map[string]interface{}{
					"conditions": []interface{}{
						map[string]interface{}{
							"type":   "Ready",
							"status": "False",
						},
					},
				},
			},
		}
		fakeClient := fake.NewClientBuilder().WithScheme(scheme).WithRuntimeObjects(u).Build()
		ref := &VertexAIIndexRef{
			Name: "my-index",
		}
		if err := ref.Normalize(ctx, fakeClient, "default"); err == nil {
			t.Fatalf("Normalize() expected error for unready resource, got nil")
		}
	})
}
