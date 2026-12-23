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

func TestBinaryAuthorizationAttestorIdentityParse(t *testing.T) {
	tests := []struct {
		name      string
		input     string
		want      *BinaryAuthorizationAttestorIdentity
		wantError bool
	}{
		{
			name:  "Relative resource format",
			input: "projects/my-project/attestors/my-attestor",
			want: &BinaryAuthorizationAttestorIdentity{
				Project:  "my-project",
				Attestor: "my-attestor",
			},
			wantError: false,
		},
		{
			name:  "Leading slash relative resource format",
			input: "/projects/my-project/attestors/my-attestor",
			want: &BinaryAuthorizationAttestorIdentity{
				Project:  "my-project",
				Attestor: "my-attestor",
			},
			wantError: false,
		},
		{
			name:  "Domain-prefixed format",
			input: "//binaryauthorization.googleapis.com/projects/my-project/attestors/my-attestor",
			want: &BinaryAuthorizationAttestorIdentity{
				Project:  "my-project",
				Attestor: "my-attestor",
			},
			wantError: false,
		},
		{
			name:  "Full HTTPS URL format",
			input: "https://binaryauthorization.googleapis.com/projects/my-project/attestors/my-attestor",
			want: &BinaryAuthorizationAttestorIdentity{
				Project:  "my-project",
				Attestor: "my-attestor",
			},
			wantError: false,
		},
		{
			name:      "Invalid path - missing attestors segment",
			input:     "projects/my-project/invalid/my-attestor",
			want:      nil,
			wantError: true,
		},
		{
			name:      "Invalid path - missing attestor name",
			input:     "projects/my-project/attestors",
			want:      nil,
			wantError: true,
		},
		{
			name:      "Invalid path - empty string",
			input:     "",
			want:      nil,
			wantError: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := &BinaryAuthorizationAttestorIdentity{}
			err := got.FromExternal(tc.input)
			if tc.wantError {
				if err == nil {
					t.Fatalf("FromExternal(%q) unexpected success, want error", tc.input)
				}
				return
			}
			if err != nil {
				t.Fatalf("FromExternal(%q) unexpected error: %v", tc.input, err)
			}
			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Errorf("FromExternal(%q) mismatch (-want +got):\n%s", tc.input, diff)
			}
			if gotStr := got.String(); gotStr != "projects/my-project/attestors/my-attestor" {
				t.Errorf("String() = %q, want %q", gotStr, "projects/my-project/attestors/my-attestor")
			}
		})
	}
}

func TestBinaryAuthorizationAttestorGetIdentity(t *testing.T) {
	ctx := context.Background()
	scheme := runtime.NewScheme()
	if err := AddToScheme(scheme); err != nil {
		t.Fatalf("failed to add scheme: %v", err)
	}

	client := fake.NewClientBuilder().WithScheme(scheme).Build()

	tests := []struct {
		name      string
		obj       *BinaryAuthorizationAttestor
		want      *BinaryAuthorizationAttestorIdentity
		wantError bool
	}{
		{
			name: "Spec with resourceID",
			obj: &BinaryAuthorizationAttestor{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-attestor",
					Namespace: "default",
				},
				Spec: BinaryAuthorizationAttestorSpec{
					ResourceID: common.LazyPtr("custom-attestor"),
					ProjectRef: refs.ProjectRef{
						External: "my-project",
					},
				},
			},
			want: &BinaryAuthorizationAttestorIdentity{
				Project:  "my-project",
				Attestor: "custom-attestor",
			},
			wantError: false,
		},
		{
			name: "Spec without resourceID falls back to metadata.name",
			obj: &BinaryAuthorizationAttestor{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-attestor",
					Namespace: "default",
				},
				Spec: BinaryAuthorizationAttestorSpec{
					ProjectRef: refs.ProjectRef{
						External: "my-project",
					},
				},
			},
			want: &BinaryAuthorizationAttestorIdentity{
				Project:  "my-project",
				Attestor: "test-attestor",
			},
			wantError: false,
		},
		{
			name: "Matching status.externalRef",
			obj: &BinaryAuthorizationAttestor{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-attestor",
					Namespace: "default",
				},
				Spec: BinaryAuthorizationAttestorSpec{
					ProjectRef: refs.ProjectRef{
						External: "my-project",
					},
				},
				Status: BinaryAuthorizationAttestorStatus{
					ExternalRef: common.LazyPtr("projects/my-project/attestors/test-attestor"),
				},
			},
			want: &BinaryAuthorizationAttestorIdentity{
				Project:  "my-project",
				Attestor: "test-attestor",
			},
			wantError: false,
		},
		{
			name: "Mismatching status.externalRef returns error",
			obj: &BinaryAuthorizationAttestor{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-attestor",
					Namespace: "default",
				},
				Spec: BinaryAuthorizationAttestorSpec{
					ProjectRef: refs.ProjectRef{
						External: "my-project",
					},
				},
				Status: BinaryAuthorizationAttestorStatus{
					ExternalRef: common.LazyPtr("projects/my-project/attestors/other-attestor"),
				},
			},
			want:      nil,
			wantError: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			id, err := tc.obj.GetIdentity(ctx, client)
			if tc.wantError {
				if err == nil {
					t.Fatalf("GetIdentity() unexpected success, want error")
				}
				return
			}
			if err != nil {
				t.Fatalf("GetIdentity() unexpected error: %v", err)
			}
			got, ok := id.(*BinaryAuthorizationAttestorIdentity)
			if !ok {
				t.Fatalf("GetIdentity() returned %T, want *BinaryAuthorizationAttestorIdentity", id)
			}
			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Errorf("GetIdentity() mismatch (-want +got):\n%s", diff)
			}
		})
	}
}
