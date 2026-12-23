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
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestComputeServiceAttachmentIdentity_FromExternal(t *testing.T) {
	tests := []struct {
		name    string
		ref     string
		wantErr bool
		want    *ComputeServiceAttachmentIdentity
	}{
		{
			name: "valid reference",
			ref:  "projects/my-project/regions/us-central1/serviceAttachments/my-service-attachment",
			want: &ComputeServiceAttachmentIdentity{
				Project:           "my-project",
				Region:            "us-central1",
				ServiceAttachment: "my-service-attachment",
			},
		},
		{
			name:    "invalid reference format",
			ref:     "invalid/format",
			wantErr: true,
		},
		{
			name: "full url",
			ref:  "https://www.googleapis.com/compute/v1/projects/my-project/regions/us-central1/serviceAttachments/my-service-attachment",
			want: &ComputeServiceAttachmentIdentity{
				Project:           "my-project",
				Region:            "us-central1",
				ServiceAttachment: "my-service-attachment",
			},
		},
		{
			name: "beta url",
			ref:  "https://www.googleapis.com/compute/beta/projects/my-project/regions/us-central1/serviceAttachments/my-service-attachment",
			want: &ComputeServiceAttachmentIdentity{
				Project:           "my-project",
				Region:            "us-central1",
				ServiceAttachment: "my-service-attachment",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			i := &ComputeServiceAttachmentIdentity{}
			err := i.FromExternal(tt.ref)
			if (err != nil) != tt.wantErr {
				t.Errorf("FromExternal() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if !tt.wantErr {
				if diff := cmp.Diff(tt.want, i); diff != "" {
					t.Errorf("FromExternal() mismatch (-want +got):\n%s", diff)
				}
			}
		})
	}
}

func TestComputeServiceAttachmentIdentity_ParentString(t *testing.T) {
	id := &ComputeServiceAttachmentIdentity{
		Project:           "my-project",
		Region:            "us-central1",
		ServiceAttachment: "my-service-attachment",
	}
	expected := "projects/my-project/regions/us-central1"
	if actual := id.ParentString(); actual != expected {
		t.Fatalf("expected %q, got %q", expected, actual)
	}
}
