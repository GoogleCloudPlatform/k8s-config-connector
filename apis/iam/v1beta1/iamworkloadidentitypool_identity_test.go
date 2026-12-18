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
	"github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs"
	"github.com/google/go-cmp/cmp"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestIAMWorkloadIdentityPoolIdentity_FromExternal(t *testing.T) {
	tests := []struct {
		name      string
		input     string
		want      *IAMWorkloadIdentityPoolIdentity
		wantError bool
	}{
		{
			name:  "valid external URI",
			input: "projects/my-project/locations/global/workloadIdentityPools/my-pool",
			want: &IAMWorkloadIdentityPoolIdentity{
				Project:              "my-project",
				Location:             "global",
				WorkloadIdentityPool: "my-pool",
			},
			wantError: false,
		},
		{
			name:  "valid external URI with host",
			input: "//iam.googleapis.com/projects/my-project/locations/global/workloadIdentityPools/my-pool",
			want: &IAMWorkloadIdentityPoolIdentity{
				Project:              "my-project",
				Location:             "global",
				WorkloadIdentityPool: "my-pool",
			},
			wantError: false,
		},
		{
			name:      "empty input",
			input:     "",
			want:      nil,
			wantError: true,
		},
		{
			name:      "missing workloadIdentityPools segment",
			input:     "projects/my-project/locations/global/my-pool",
			want:      nil,
			wantError: true,
		},
		{
			name:      "wrong collection name",
			input:     "projects/my-project/locations/global/pools/my-pool",
			want:      nil,
			wantError: true,
		},
		{
			name:      "wrong host",
			input:     "//other.googleapis.com/projects/my-project/locations/global/workloadIdentityPools/my-pool",
			want:      nil,
			wantError: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := &IAMWorkloadIdentityPoolIdentity{}
			err := got.FromExternal(tc.input)
			if tc.wantError {
				if err == nil {
					t.Errorf("FromExternal(%q) expected error, got nil", tc.input)
				}
				return
			}
			if err != nil {
				t.Fatalf("FromExternal(%q) unexpected error: %v", tc.input, err)
			}
			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Errorf("FromExternal(%q) mismatch (-want +got):\n%s", tc.input, diff)
			}
		})
	}
}

func TestIAMWorkloadIdentityPool_GetIdentity(t *testing.T) {
	ctx := context.Background()
	scheme := runtime.NewScheme()
	if err := SchemeBuilder.AddToScheme(scheme); err != nil {
		t.Fatalf("failed to add to scheme: %v", err)
	}
	fakeClient := fake.NewClientBuilder().WithScheme(scheme).Build()

	tests := []struct {
		name    string
		obj     *IAMWorkloadIdentityPool
		want    *IAMWorkloadIdentityPoolIdentity
		wantErr bool
	}{
		{
			name: "spec with ResourceID",
			obj: &IAMWorkloadIdentityPool{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "k8s-name",
					Namespace: "default",
				},
				Spec: IAMWorkloadIdentityPoolSpec{
					Location:   "global",
					ResourceID: common.LazyPtr("custom-pool"),
					ProjectRef: &refs.ProjectRef{
						External: "projects/my-project",
					},
				},
			},
			want: &IAMWorkloadIdentityPoolIdentity{
				Project:              "my-project",
				Location:             "global",
				WorkloadIdentityPool: "custom-pool",
			},
			wantErr: false,
		},
		{
			name: "spec defaulting ResourceID to metadata.name",
			obj: &IAMWorkloadIdentityPool{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "my-pool",
					Namespace: "default",
				},
				Spec: IAMWorkloadIdentityPoolSpec{
					Location: "global",
					ProjectRef: &refs.ProjectRef{
						External: "projects/my-project",
					},
				},
			},
			want: &IAMWorkloadIdentityPoolIdentity{
				Project:              "my-project",
				Location:             "global",
				WorkloadIdentityPool: "my-pool",
			},
			wantErr: false,
		},
		{
			name: "matching Status.ExternalRef",
			obj: &IAMWorkloadIdentityPool{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "my-pool",
					Namespace: "default",
				},
				Spec: IAMWorkloadIdentityPoolSpec{
					Location: "global",
					ProjectRef: &refs.ProjectRef{
						External: "projects/my-project",
					},
				},
				Status: IAMWorkloadIdentityPoolStatus{
					ExternalRef: common.LazyPtr("projects/my-project/locations/global/workloadIdentityPools/my-pool"),
				},
			},
			want: &IAMWorkloadIdentityPoolIdentity{
				Project:              "my-project",
				Location:             "global",
				WorkloadIdentityPool: "my-pool",
			},
			wantErr: false,
		},
		{
			name: "mismatched Status.ExternalRef",
			obj: &IAMWorkloadIdentityPool{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "my-pool",
					Namespace: "default",
				},
				Spec: IAMWorkloadIdentityPoolSpec{
					Location: "global",
					ProjectRef: &refs.ProjectRef{
						External: "projects/my-project",
					},
				},
				Status: IAMWorkloadIdentityPoolStatus{
					ExternalRef: common.LazyPtr("projects/my-project/locations/global/workloadIdentityPools/other-pool"),
				},
			},
			wantErr: true,
		},
		{
			name: "invalid Status.ExternalRef format",
			obj: &IAMWorkloadIdentityPool{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "my-pool",
					Namespace: "default",
				},
				Spec: IAMWorkloadIdentityPoolSpec{
					Location: "global",
					ProjectRef: &refs.ProjectRef{
						External: "projects/my-project",
					},
				},
				Status: IAMWorkloadIdentityPoolStatus{
					ExternalRef: common.LazyPtr("invalid-format"),
				},
			},
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gotIdentity, err := tc.obj.GetIdentity(ctx, fakeClient)
			if (err != nil) != tc.wantErr {
				t.Fatalf("GetIdentity() error = %v, wantErr %v", err, tc.wantErr)
			}
			if !tc.wantErr {
				got, ok := gotIdentity.(*IAMWorkloadIdentityPoolIdentity)
				if !ok {
					t.Fatalf("returned identity is not *IAMWorkloadIdentityPoolIdentity, got %T", gotIdentity)
				}
				if diff := cmp.Diff(tc.want, got); diff != "" {
					t.Errorf("GetIdentity() mismatch (-want +got):\n%s", diff)
				}
			}
		})
	}
}

func TestIAMWorkloadIdentityPoolRef(t *testing.T) {
	ctx := context.Background()
	scheme := runtime.NewScheme()
	if err := SchemeBuilder.AddToScheme(scheme); err != nil {
		t.Fatalf("failed to add to scheme: %v", err)
	}

	t.Run("Normalize from external reference", func(t *testing.T) {
		fakeClient := fake.NewClientBuilder().WithScheme(scheme).Build()
		ref := &IAMWorkloadIdentityPoolRef{
			External: "projects/my-project/locations/global/workloadIdentityPools/my-pool",
		}
		if err := ref.Normalize(ctx, fakeClient, "default"); err != nil {
			t.Fatalf("Normalize() unexpected error: %v", err)
		}
		want := "projects/my-project/locations/global/workloadIdentityPools/my-pool"
		if ref.External != want {
			t.Errorf("Normalize() external mismatch: got %q, want %q", ref.External, want)
		}
	})

	t.Run("Normalize from local reference with ready status", func(t *testing.T) {
		pool := &IAMWorkloadIdentityPool{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "my-pool",
				Namespace: "default",
			},
			Status: IAMWorkloadIdentityPoolStatus{
				ExternalRef: common.LazyPtr("projects/my-project/locations/global/workloadIdentityPools/my-pool"),
			},
		}
		fakeClient := fake.NewClientBuilder().WithScheme(scheme).WithRuntimeObjects(pool).Build()

		ref := &IAMWorkloadIdentityPoolRef{
			Name:      "my-pool",
			Namespace: "default",
		}
		if err := ref.Normalize(ctx, fakeClient, "default"); err != nil {
			t.Fatalf("Normalize() unexpected error: %v", err)
		}
		want := "projects/my-project/locations/global/workloadIdentityPools/my-pool"
		if ref.External != want {
			t.Errorf("Normalize() external mismatch: got %q, want %q", ref.External, want)
		}
	})

	t.Run("Normalize from local reference not found", func(t *testing.T) {
		fakeClient := fake.NewClientBuilder().WithScheme(scheme).Build()
		ref := &IAMWorkloadIdentityPoolRef{
			Name:      "non-existent",
			Namespace: "default",
		}
		if err := ref.Normalize(ctx, fakeClient, "default"); err == nil {
			t.Fatalf("Normalize() expected error for non-existent resource, got nil")
		}
	})

	t.Run("Normalize from local reference not ready", func(t *testing.T) {
		pool := &IAMWorkloadIdentityPool{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "unready-pool",
				Namespace: "default",
			},
		}
		fakeClient := fake.NewClientBuilder().WithScheme(scheme).WithRuntimeObjects(pool).Build()

		ref := &IAMWorkloadIdentityPoolRef{
			Name:      "unready-pool",
			Namespace: "default",
		}
		if err := ref.Normalize(ctx, fakeClient, "default"); err == nil {
			t.Fatalf("Normalize() expected error for unready resource, got nil")
		}
	})
}
