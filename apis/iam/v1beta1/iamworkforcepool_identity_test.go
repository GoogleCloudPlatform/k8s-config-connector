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
	"github.com/google/go-cmp/cmp"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestIAMWorkforcePoolIdentityParse(t *testing.T) {
	tests := []struct {
		name      string
		input     string
		want      *IAMWorkforcePoolIdentity
		wantError bool
	}{
		{
			name:  "Relative resource format",
			input: "locations/global/workforcePools/my-pool",
			want: &IAMWorkforcePoolIdentity{
				Location:      "global",
				WorkforcePool: "my-pool",
			},
			wantError: false,
		},
		{
			name:  "Leading slash relative resource format",
			input: "/locations/global/workforcePools/my-pool",
			want: &IAMWorkforcePoolIdentity{
				Location:      "global",
				WorkforcePool: "my-pool",
			},
			wantError: false,
		},
		{
			name:  "Domain-prefixed format",
			input: "//iam.googleapis.com/locations/global/workforcePools/my-pool",
			want: &IAMWorkforcePoolIdentity{
				Location:      "global",
				WorkforcePool: "my-pool",
			},
			wantError: false,
		},
		{
			name:  "Full HTTPS URL format",
			input: "https://iam.googleapis.com/locations/global/workforcePools/my-pool",
			want: &IAMWorkforcePoolIdentity{
				Location:      "global",
				WorkforcePool: "my-pool",
			},
			wantError: false,
		},
		{
			name:      "Empty string",
			input:     "",
			want:      nil,
			wantError: true,
		},
		{
			name:      "Wrong host",
			input:     "//compute.googleapis.com/locations/global/workforcePools/my-pool",
			want:      nil,
			wantError: true,
		},
		{
			name:      "Missing workforcePools segment",
			input:     "locations/global/my-pool",
			want:      nil,
			wantError: true,
		},
		{
			name:      "Missing location segment",
			input:     "workforcePools/my-pool",
			want:      nil,
			wantError: true,
		},
		{
			name:      "Invalid path structure",
			input:     "projects/p1/locations/global/workforcePools/my-pool",
			want:      nil,
			wantError: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := &IAMWorkforcePoolIdentity{}
			err := got.FromExternal(tc.input)
			if tc.wantError {
				if err == nil {
					t.Errorf("FromExternal(%q) expected error but got none", tc.input)
				}
				return
			}
			if err != nil {
				t.Errorf("FromExternal(%q) unexpected error: %v", tc.input, err)
				return
			}
			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Errorf("FromExternal(%q) mismatch (-want +got):\n%s", tc.input, diff)
			}
			if got.String() != "locations/global/workforcePools/my-pool" {
				t.Errorf("String() = %q, want %q", got.String(), "locations/global/workforcePools/my-pool")
			}
			if got.ParentString() != "locations/global" {
				t.Errorf("ParentString() = %q, want %q", got.ParentString(), "locations/global")
			}
			if got.Host() != "iam.googleapis.com" {
				t.Errorf("Host() = %q, want %q", got.Host(), "iam.googleapis.com")
			}
		})
	}
}

func TestIAMWorkforcePool_GetIdentity(t *testing.T) {
	ctx := context.Background()
	scheme := runtime.NewScheme()
	if err := SchemeBuilder.AddToScheme(scheme); err != nil {
		t.Fatalf("failed to add to scheme: %v", err)
	}
	fakeClient := fake.NewClientBuilder().WithScheme(scheme).Build()

	tests := []struct {
		name    string
		obj     *IAMWorkforcePool
		want    *IAMWorkforcePoolIdentity
		wantErr bool
	}{
		{
			name: "Normal GetIdentity when Status is empty (spec resourceID set)",
			obj: &IAMWorkforcePool{
				ObjectMeta: metav1.ObjectMeta{
					Name: "k8s-name",
				},
				Spec: IAMWorkforcePoolSpec{
					Location:   "global",
					ResourceID: common.LazyPtr("my-pool"),
				},
			},
			want: &IAMWorkforcePoolIdentity{
				Location:      "global",
				WorkforcePool: "my-pool",
			},
			wantErr: false,
		},
		{
			name: "Normal GetIdentity when ResourceID is unset (falls back to metadata.name)",
			obj: &IAMWorkforcePool{
				ObjectMeta: metav1.ObjectMeta{
					Name: "fallback-pool",
				},
				Spec: IAMWorkforcePoolSpec{
					Location: "global",
				},
			},
			want: &IAMWorkforcePoolIdentity{
				Location:      "global",
				WorkforcePool: "fallback-pool",
			},
			wantErr: false,
		},
		{
			name: "Normal GetIdentity when Status.ExternalRef matches",
			obj: &IAMWorkforcePool{
				ObjectMeta: metav1.ObjectMeta{
					Name: "my-pool",
				},
				Spec: IAMWorkforcePoolSpec{
					Location:   "global",
					ResourceID: common.LazyPtr("my-pool"),
				},
				Status: IAMWorkforcePoolStatus{
					ExternalRef: common.LazyPtr("locations/global/workforcePools/my-pool"),
				},
			},
			want: &IAMWorkforcePoolIdentity{
				Location:      "global",
				WorkforcePool: "my-pool",
			},
			wantErr: false,
		},
		{
			name: "Normal GetIdentity when Status.SelfLink matches (DCL fallback)",
			obj: &IAMWorkforcePool{
				ObjectMeta: metav1.ObjectMeta{
					Name: "my-pool",
				},
				Spec: IAMWorkforcePoolSpec{
					Location:   "global",
					ResourceID: common.LazyPtr("my-pool"),
				},
				Status: IAMWorkforcePoolStatus{
					SelfLink: common.LazyPtr("locations/global/workforcePools/my-pool"),
				},
			},
			want: &IAMWorkforcePoolIdentity{
				Location:      "global",
				WorkforcePool: "my-pool",
			},
			wantErr: false,
		},
		{
			name: "Error when Status.ExternalRef mismatches spec identity",
			obj: &IAMWorkforcePool{
				ObjectMeta: metav1.ObjectMeta{
					Name: "my-pool",
				},
				Spec: IAMWorkforcePoolSpec{
					Location:   "global",
					ResourceID: common.LazyPtr("my-pool"),
				},
				Status: IAMWorkforcePoolStatus{
					ExternalRef: common.LazyPtr("locations/global/workforcePools/different-pool"),
				},
			},
			wantErr: true,
		},
		{
			name: "Error when Status.SelfLink mismatches spec identity",
			obj: &IAMWorkforcePool{
				ObjectMeta: metav1.ObjectMeta{
					Name: "my-pool",
				},
				Spec: IAMWorkforcePoolSpec{
					Location:   "global",
					ResourceID: common.LazyPtr("my-pool"),
				},
				Status: IAMWorkforcePoolStatus{
					SelfLink: common.LazyPtr("locations/us-central1/workforcePools/my-pool"),
				},
			},
			wantErr: true,
		},
		{
			name: "Error when Status.ExternalRef is invalid format",
			obj: &IAMWorkforcePool{
				ObjectMeta: metav1.ObjectMeta{
					Name: "my-pool",
				},
				Spec: IAMWorkforcePoolSpec{
					Location:   "global",
					ResourceID: common.LazyPtr("my-pool"),
				},
				Status: IAMWorkforcePoolStatus{
					ExternalRef: common.LazyPtr("invalid-external-ref"),
				},
			},
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gotIdentity, err := tc.obj.GetIdentity(ctx, fakeClient)
			if (err != nil) != tc.wantErr {
				t.Errorf("GetIdentity() error = %v, wantErr %v", err, tc.wantErr)
				return
			}
			if !tc.wantErr {
				got, ok := gotIdentity.(*IAMWorkforcePoolIdentity)
				if !ok {
					t.Fatalf("returned identity is not *IAMWorkforcePoolIdentity, got %T", gotIdentity)
				}
				if diff := cmp.Diff(tc.want, got); diff != "" {
					t.Errorf("GetIdentity() mismatch (-want +got):\n%s", diff)
				}
			}
		})
	}
}

func TestIAMWorkforcePoolRef(t *testing.T) {
	ctx := context.Background()
	scheme := runtime.NewScheme()
	if err := SchemeBuilder.AddToScheme(scheme); err != nil {
		t.Fatalf("failed to add to scheme: %v", err)
	}

	t.Run("ValidateExternal and ParseExternalToIdentity", func(t *testing.T) {
		tests := []struct {
			name         string
			external     string
			wantLocation string
			wantPool     string
			wantErr      bool
		}{
			{
				name:         "Valid relative format",
				external:     "locations/global/workforcePools/my-pool",
				wantLocation: "global",
				wantPool:     "my-pool",
				wantErr:      false,
			},
			{
				name:         "Valid full URI format",
				external:     "//iam.googleapis.com/locations/global/workforcePools/my-pool",
				wantLocation: "global",
				wantPool:     "my-pool",
				wantErr:      false,
			},
			{
				name:     "Invalid format: missing workforcePools",
				external: "locations/global/my-pool",
				wantErr:  true,
			},
			{
				name:     "Empty",
				external: "",
				wantErr:  true,
			},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				ref := &IAMWorkforcePoolRef{External: tc.external}
				err := ref.ValidateExternal(tc.external)
				if (err != nil) != tc.wantErr {
					t.Fatalf("ValidateExternal() error = %v, wantErr %v", err, tc.wantErr)
				}

				id, err := ref.ParseExternalToIdentity()
				if (err != nil) != tc.wantErr {
					t.Fatalf("ParseExternalToIdentity() error = %v, wantErr %v", err, tc.wantErr)
				}

				if !tc.wantErr {
					poolID, ok := id.(*IAMWorkforcePoolIdentity)
					if !ok {
						t.Fatalf("expected *IAMWorkforcePoolIdentity, got %T", id)
					}
					if poolID.Location != tc.wantLocation || poolID.WorkforcePool != tc.wantPool {
						t.Errorf("expected Location=%q, WorkforcePool=%q; got Location=%q, WorkforcePool=%q", tc.wantLocation, tc.wantPool, poolID.Location, poolID.WorkforcePool)
					}
				}
			})
		}
	})

	t.Run("Normalize from local reference when status.selfLink is set", func(t *testing.T) {
		u := &unstructured.Unstructured{}
		u.SetGroupVersionKind(IAMWorkforcePoolGVK)
		u.SetName("local-pool")
		u.SetNamespace("my-ns")
		if err := unstructured.SetNestedField(u.Object, "locations/global/workforcePools/local-pool", "status", "selfLink"); err != nil {
			t.Fatalf("SetNestedField error: %v", err)
		}
		if err := unstructured.SetNestedField(u.Object, "global", "spec", "location"); err != nil {
			t.Fatalf("SetNestedField error: %v", err)
		}

		fakeClient := fake.NewClientBuilder().WithScheme(scheme).WithRuntimeObjects(u).Build()

		ref := &IAMWorkforcePoolRef{
			Name:      "local-pool",
			Namespace: "my-ns",
		}

		if err := ref.Normalize(ctx, fakeClient, "my-ns"); err != nil {
			t.Fatalf("Normalize() unexpected error: %v", err)
		}

		wantExternal := "locations/global/workforcePools/local-pool"
		if ref.External != wantExternal {
			t.Errorf("expected External=%q, got %q", wantExternal, ref.External)
		}
	})

	t.Run("Normalize from local reference when conditions Ready=True", func(t *testing.T) {
		u := &unstructured.Unstructured{}
		u.SetGroupVersionKind(IAMWorkforcePoolGVK)
		u.SetName("local-pool")
		u.SetNamespace("my-ns")
		conditions := []interface{}{
			map[string]interface{}{
				"type":   "Ready",
				"status": "True",
			},
		}
		if err := unstructured.SetNestedSlice(u.Object, conditions, "status", "conditions"); err != nil {
			t.Fatalf("SetNestedSlice error: %v", err)
		}
		if err := unstructured.SetNestedField(u.Object, "global", "spec", "location"); err != nil {
			t.Fatalf("SetNestedField error: %v", err)
		}

		fakeClient := fake.NewClientBuilder().WithScheme(scheme).WithRuntimeObjects(u).Build()

		ref := &IAMWorkforcePoolRef{
			Name:      "local-pool",
			Namespace: "my-ns",
		}

		if err := ref.Normalize(ctx, fakeClient, "my-ns"); err != nil {
			t.Fatalf("Normalize() unexpected error: %v", err)
		}

		wantExternal := "locations/global/workforcePools/local-pool"
		if ref.External != wantExternal {
			t.Errorf("expected External=%q, got %q", wantExternal, ref.External)
		}
	})

	t.Run("Normalize local reference - not ready", func(t *testing.T) {
		u := &unstructured.Unstructured{}
		u.SetGroupVersionKind(IAMWorkforcePoolGVK)
		u.SetName("local-pool")
		u.SetNamespace("my-ns")
		// No selfLink, no ready conditions
		if err := unstructured.SetNestedField(u.Object, "global", "spec", "location"); err != nil {
			t.Fatalf("SetNestedField error: %v", err)
		}

		fakeClient := fake.NewClientBuilder().WithScheme(scheme).WithRuntimeObjects(u).Build()

		ref := &IAMWorkforcePoolRef{
			Name:      "local-pool",
			Namespace: "my-ns",
		}

		err := ref.Normalize(ctx, fakeClient, "my-ns")
		if err == nil {
			t.Fatalf("Normalize() expected error for unready resource, got none")
		}
	})
}
