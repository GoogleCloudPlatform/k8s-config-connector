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

	"github.com/google/go-cmp/cmp"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/k8s"
)

func TestComputeTargetPoolRefNormalize(t *testing.T) {
	tests := []struct {
		name          string
		poolNamespace string
		ref           *ComputeTargetPoolRef
		want          *ComputeTargetPoolRef
	}{
		{
			name:          "external relative URI is kept",
			poolNamespace: "ns1",
			ref:           &ComputeTargetPoolRef{External: "projects/p1/regions/us-central1/targetPools/pool-1"},
			want:          &ComputeTargetPoolRef{External: "projects/p1/regions/us-central1/targetPools/pool-1"},
		},
		{
			name:          "external full URL is trimmed to a relative URI",
			poolNamespace: "ns1",
			ref:           &ComputeTargetPoolRef{External: "https://www.googleapis.com/compute/v1/projects/p1/regions/us-central1/targetPools/pool-1"},
			want:          &ComputeTargetPoolRef{External: "projects/p1/regions/us-central1/targetPools/pool-1"},
		},
		{
			name:          "name reference resolves in the default namespace to status.selfLink",
			poolNamespace: "ns1",
			ref:           &ComputeTargetPoolRef{Name: "pool-1"},
			want:          &ComputeTargetPoolRef{External: "projects/p1/regions/us-central1/targetPools/pool-1"},
		},
		{
			name:          "explicit namespace overrides the default namespace",
			poolNamespace: "other-ns",
			ref:           &ComputeTargetPoolRef{Name: "pool-1", Namespace: "other-ns"},
			want:          &ComputeTargetPoolRef{External: "projects/p1/regions/us-central1/targetPools/pool-1"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			targetPool := newTargetPool(tc.poolNamespace, map[string]any{
				"selfLink": "https://www.googleapis.com/compute/v1/projects/p1/regions/us-central1/targetPools/pool-1",
			})
			reader := fake.NewClientBuilder().WithObjects(targetPool).Build()

			err := tc.ref.Normalize(context.TODO(), reader, "ns1")

			if err != nil {
				t.Fatalf("Normalize() unexpected error: %v", err)
			}
			if diff := cmp.Diff(tc.want, tc.ref); diff != "" {
				t.Errorf("Normalize() mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestComputeTargetPoolRefNormalizeErrors(t *testing.T) {
	tests := []struct {
		name          string
		referenceName string
		wantErr       func(error) bool
	}{
		{
			name:          "missing target pool returns ReferenceNotFound",
			referenceName: "does-not-exist",
			wantErr:       k8s.IsReferenceNotFoundError,
		},
		{
			name:          "target pool without status.selfLink returns ReferenceNotReady",
			referenceName: "pool-1",
			wantErr:       k8s.IsReferenceNotReadyError,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			reader := fake.NewClientBuilder().WithObjects(newTargetPool("ns1", nil)).Build()
			ref := &ComputeTargetPoolRef{Name: tc.referenceName}

			err := ref.Normalize(context.TODO(), reader, "ns1")

			if !tc.wantErr(err) {
				t.Errorf("Normalize() error = %v, want an error where %s", err, tc.name)
			}
		})
	}
}

func newTargetPool(namespace string, status map[string]any) *unstructured.Unstructured {
	u := &unstructured.Unstructured{Object: map[string]any{}}
	u.SetGroupVersionKind(ComputeTargetPoolGVK)
	u.SetNamespace(namespace)
	u.SetName("pool-1")
	if status != nil {
		u.Object["status"] = status
	}
	return u
}
