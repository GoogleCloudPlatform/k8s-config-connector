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
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestComputePublicDelegatedPrefixIdentity_FromExternal(t *testing.T) {
	testCases := []struct {
		name       string
		external   string
		want       *ComputePublicDelegatedPrefixIdentity
		wantParent string
		wantErr    bool
	}{
		{
			name:     "valid regional reference",
			external: "projects/my-project/regions/us-central1/publicDelegatedPrefixes/my-pdp",
			want: &ComputePublicDelegatedPrefixIdentity{
				Project:               "my-project",
				Region:                "us-central1",
				PublicDelegatedPrefix: "my-pdp",
			},
			wantParent: "projects/my-project/regions/us-central1",
		},
		{
			name:     "valid regional reference with host prefix",
			external: "compute.googleapis.com/projects/my-project/regions/us-central1/publicDelegatedPrefixes/my-pdp",
			want: &ComputePublicDelegatedPrefixIdentity{
				Project:               "my-project",
				Region:                "us-central1",
				PublicDelegatedPrefix: "my-pdp",
			},
			wantParent: "projects/my-project/regions/us-central1",
		},
		{
			name:     "valid global reference",
			external: "projects/my-project/global/publicDelegatedPrefixes/my-global-pdp",
			want: &ComputePublicDelegatedPrefixIdentity{
				Project:               "my-project",
				Region:                "global",
				PublicDelegatedPrefix: "my-global-pdp",
			},
			wantParent: "projects/my-project/global",
		},
		{
			name:     "valid global reference with host prefix",
			external: "compute.googleapis.com/projects/my-project/global/publicDelegatedPrefixes/my-global-pdp",
			want: &ComputePublicDelegatedPrefixIdentity{
				Project:               "my-project",
				Region:                "global",
				PublicDelegatedPrefix: "my-global-pdp",
			},
			wantParent: "projects/my-project/global",
		},
		{
			name:     "valid partial regional reference",
			external: "regions/us-central1/publicDelegatedPrefixes/my-pdp",
			want: &ComputePublicDelegatedPrefixIdentity{
				Region:                "us-central1",
				PublicDelegatedPrefix: "my-pdp",
			},
			wantParent: "projects//regions/us-central1",
		},
		{
			name:     "valid partial global reference",
			external: "global/publicDelegatedPrefixes/my-global-pdp",
			want: &ComputePublicDelegatedPrefixIdentity{
				Region:                "global",
				PublicDelegatedPrefix: "my-global-pdp",
			},
			wantParent: "projects//global",
		},
		{
			name:     "invalid reference format",
			external: "invalid/reference/format",
			wantErr:  true,
		},
		{
			name:     "empty external reference",
			external: "",
			wantErr:  true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got := &ComputePublicDelegatedPrefixIdentity{}
			err := got.FromExternal(tc.external)
			if (err != nil) != tc.wantErr {
				t.Fatalf("FromExternal() error = %v, wantErr %v", err, tc.wantErr)
			}
			if tc.wantErr {
				return
			}
			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Errorf("FromExternal() mismatch (-want +got):\n%s", diff)
			}
			if gotParent := got.ParentString(); gotParent != tc.wantParent {
				t.Errorf("ParentString() = %q, want %q", gotParent, tc.wantParent)
			}
		})
	}
}

func TestComputePublicDelegatedPrefixRef_ValidateExternal(t *testing.T) {
	testCases := []struct {
		name     string
		external string
		wantErr  bool
	}{
		{
			name:     "valid regional",
			external: "projects/my-project/regions/us-central1/publicDelegatedPrefixes/my-pdp",
		},
		{
			name:     "valid global",
			external: "projects/my-project/global/publicDelegatedPrefixes/my-global-pdp",
		},
		{
			name:     "invalid",
			external: "invalid/format",
			wantErr:  true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ref := &ComputePublicDelegatedPrefixRef{External: tc.external}
			err := ref.ValidateExternal(tc.external)
			if (err != nil) != tc.wantErr {
				t.Fatalf("ValidateExternal() error = %v, wantErr %v", err, tc.wantErr)
			}
		})
	}
}
