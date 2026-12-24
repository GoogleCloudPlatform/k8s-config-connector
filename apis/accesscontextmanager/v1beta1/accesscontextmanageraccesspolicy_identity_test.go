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
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestAccessContextManagerAccessPolicyIdentity_FromExternal(t *testing.T) {
	tests := []struct {
		name                  string
		ref                   string
		wantErr               bool
		want                  *AccessContextManagerAccessPolicyIdentity
		wantIdentitySpecified bool
	}{
		{
			name: "valid reference",
			ref:  "accessPolicies/123456789",
			want: &AccessContextManagerAccessPolicyIdentity{
				AccessPolicy: "123456789",
			},
			wantIdentitySpecified: true,
		},
		{
			name: "full url with host",
			ref:  "//accesscontextmanager.googleapis.com/accessPolicies/123456789",
			want: &AccessContextManagerAccessPolicyIdentity{
				AccessPolicy: "123456789",
			},
			wantIdentitySpecified: true,
		},
		{
			name:    "invalid format",
			ref:     "invalid/format/123456",
			wantErr: true,
		},
		{
			name:    "empty ref",
			ref:     "",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			i := &AccessContextManagerAccessPolicyIdentity{}
			err := i.FromExternal(tt.ref)
			if (err != nil) != tt.wantErr {
				t.Fatalf("FromExternal() error = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr {
				if diff := cmp.Diff(tt.want, i); diff != "" {
					t.Errorf("FromExternal() mismatch (-want +got):\n%s", diff)
				}
				if got := i.HasIdentitySpecified(); got != tt.wantIdentitySpecified {
					t.Errorf("HasIdentitySpecified() = %v, want %v", got, tt.wantIdentitySpecified)
				}
			}
		})
	}
}

func TestAccessContextManagerAccessPolicy_GetIdentity(t *testing.T) {
	ctx := context.Background()
	scheme := runtime.NewScheme()
	_ = AddToScheme(scheme)
	fakeClient := fake.NewClientBuilder().WithScheme(scheme).Build()

	tests := []struct {
		name                  string
		obj                   *AccessContextManagerAccessPolicy
		wantErr               bool
		want                  *AccessContextManagerAccessPolicyIdentity
		wantIdentitySpecified bool
	}{
		{
			name: "GetIdentity with specified resourceID",
			obj: &AccessContextManagerAccessPolicy{
				Spec: AccessContextManagerAccessPolicySpec{
					ResourceID: common.LazyPtr("123456789"),
				},
			},
			want: &AccessContextManagerAccessPolicyIdentity{
				AccessPolicy: "123456789",
			},
			wantIdentitySpecified: true,
		},
		{
			name: "GetIdentity with specified resourceID prefixed with accessPolicies/",
			obj: &AccessContextManagerAccessPolicy{
				Spec: AccessContextManagerAccessPolicySpec{
					ResourceID: common.LazyPtr("accessPolicies/123456789"),
				},
			},
			want: &AccessContextManagerAccessPolicyIdentity{
				AccessPolicy: "123456789",
			},
			wantIdentitySpecified: true,
		},
		{
			name: "GetIdentity with empty spec resourceID and status.name (numeric)",
			obj: &AccessContextManagerAccessPolicy{
				Status: AccessContextManagerAccessPolicyStatus{
					Name: "123456789",
				},
			},
			want: &AccessContextManagerAccessPolicyIdentity{
				AccessPolicy: "123456789",
			},
			wantIdentitySpecified: true,
		},
		{
			name: "GetIdentity with empty spec resourceID and status.name (full path)",
			obj: &AccessContextManagerAccessPolicy{
				Status: AccessContextManagerAccessPolicyStatus{
					Name: "accessPolicies/123456789",
				},
			},
			want: &AccessContextManagerAccessPolicyIdentity{
				AccessPolicy: "123456789",
			},
			wantIdentitySpecified: true,
		},
		{
			name: "GetIdentity with no spec resourceID and empty status (not yet created)",
			obj:  &AccessContextManagerAccessPolicy{},
			want: &AccessContextManagerAccessPolicyIdentity{
				AccessPolicy: "",
			},
			wantIdentitySpecified: false,
		},
		{
			name: "GetIdentity with conflict between spec resourceID and status.name",
			obj: &AccessContextManagerAccessPolicy{
				Spec: AccessContextManagerAccessPolicySpec{
					ResourceID: common.LazyPtr("111111111"),
				},
				Status: AccessContextManagerAccessPolicyStatus{
					Name: "accessPolicies/222222222",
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
				got, ok := gotIdentity.(*AccessContextManagerAccessPolicyIdentity)
				if !ok {
					t.Fatalf("returned identity is not *AccessContextManagerAccessPolicyIdentity, got %T", gotIdentity)
				}
				if diff := cmp.Diff(tt.want, got); diff != "" {
					t.Errorf("GetIdentity() mismatch (-want +got):\n%s", diff)
				}
				if gotSpecified := got.HasIdentitySpecified(); gotSpecified != tt.wantIdentitySpecified {
					t.Errorf("got.HasIdentitySpecified() = %v, want %v", gotSpecified, tt.wantIdentitySpecified)
				}
			}
		})
	}
}

func TestAccessContextManagerAccessPolicyRef_Normalize(t *testing.T) {
	ctx := context.Background()
	scheme := runtime.NewScheme()
	_ = AddToScheme(scheme)

	policyObj := &unstructured.Unstructured{
		Object: map[string]interface{}{
			"apiVersion": "accesscontextmanager.cnrm.cloud.google.com/v1beta1",
			"kind":       "AccessContextManagerAccessPolicy",
			"metadata": map[string]interface{}{
				"name":      "my-policy",
				"namespace": "default",
			},
			"status": map[string]interface{}{
				"name": "578359180191",
			},
		},
	}

	fakeClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(policyObj).Build()

	tests := []struct {
		name         string
		ref          *AccessContextManagerAccessPolicyRef
		wantExternal string
		wantErr      bool
	}{
		{
			name: "Normalize with external set",
			ref: &AccessContextManagerAccessPolicyRef{
				External: "accessPolicies/578359180191",
			},
			wantExternal: "accessPolicies/578359180191",
		},
		{
			name: "Normalize by name resolving status.name",
			ref: &AccessContextManagerAccessPolicyRef{
				Name: "my-policy",
			},
			wantExternal: "accessPolicies/578359180191",
		},
		{
			name: "Normalize non-existent resource",
			ref: &AccessContextManagerAccessPolicyRef{
				Name: "non-existent",
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.ref.Normalize(ctx, fakeClient, "default")
			if (err != nil) != tt.wantErr {
				t.Fatalf("Normalize() error = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr {
				if tt.ref.External != tt.wantExternal {
					t.Errorf("Normalize() external = %q, want %q", tt.ref.External, tt.wantExternal)
				}
			}
		})
	}
}
