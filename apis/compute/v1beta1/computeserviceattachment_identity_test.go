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

	"github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs"
	"github.com/google/go-cmp/cmp"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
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
			name: "full compute url v1",
			ref:  "https://www.googleapis.com/compute/v1/projects/my-project/regions/us-central1/serviceAttachments/my-service-attachment",
			want: &ComputeServiceAttachmentIdentity{
				Project:           "my-project",
				Region:            "us-central1",
				ServiceAttachment: "my-service-attachment",
			},
		},
		{
			name: "full compute url beta",
			ref:  "https://www.googleapis.com/compute/beta/projects/my-project/regions/us-central1/serviceAttachments/my-service-attachment",
			want: &ComputeServiceAttachmentIdentity{
				Project:           "my-project",
				Region:            "us-central1",
				ServiceAttachment: "my-service-attachment",
			},
		},
		{
			name: "prefixed compute url",
			ref:  "//compute.googleapis.com/projects/my-project/regions/us-central1/serviceAttachments/my-service-attachment",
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

func TestComputeServiceAttachmentIdentity_String(t *testing.T) {
	id := &ComputeServiceAttachmentIdentity{
		Project:           "my-project",
		Region:            "us-central1",
		ServiceAttachment: "my-service-attachment",
	}
	expected := "projects/my-project/regions/us-central1/serviceAttachments/my-service-attachment"
	if actual := id.String(); actual != expected {
		t.Fatalf("expected %q, got %q", expected, actual)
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

func TestComputeServiceAttachmentRef_ValidateExternal(t *testing.T) {
	tests := []struct {
		name    string
		ref     string
		wantErr bool
	}{
		{
			name: "valid external",
			ref:  "projects/my-project/regions/us-central1/serviceAttachments/my-service-attachment",
		},
		{
			name: "valid full url",
			ref:  "https://compute.googleapis.com/compute/v1/projects/my-project/regions/us-central1/serviceAttachments/my-service-attachment",
		},
		{
			name:    "invalid external",
			ref:     "invalid/path",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := &ComputeServiceAttachmentRef{}
			err := r.ValidateExternal(tt.ref)
			if (err != nil) != tt.wantErr {
				t.Errorf("ValidateExternal() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestComputeServiceAttachmentRef_ParseExternalToIdentity(t *testing.T) {
	r := &ComputeServiceAttachmentRef{
		External: "projects/my-project/regions/us-central1/serviceAttachments/my-service-attachment",
	}
	id, err := r.ParseExternalToIdentity()
	if err != nil {
		t.Fatalf("ParseExternalToIdentity() unexpected error: %v", err)
	}
	want := &ComputeServiceAttachmentIdentity{
		Project:           "my-project",
		Region:            "us-central1",
		ServiceAttachment: "my-service-attachment",
	}
	if diff := cmp.Diff(want, id); diff != "" {
		t.Errorf("ParseExternalToIdentity() mismatch (-want +got):\n%s", diff)
	}
}

func TestComputeServiceAttachment_GetIdentity(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := AddToScheme(scheme); err != nil {
		t.Fatalf("AddToScheme failed: %v", err)
	}
	cl := fake.NewClientBuilder().WithScheme(scheme).Build()

	ctx := context.Background()

	tests := []struct {
		name    string
		obj     *ComputeServiceAttachment
		wantErr bool
		wantID  string
	}{
		{
			name: "valid spec without selfLink",
			obj: &ComputeServiceAttachment{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-sa",
					Namespace: "test-ns",
				},
				Spec: ComputeServiceAttachmentSpec{
					Location: "us-central1",
					ProjectRef: refs.ProjectRef{
						External: "test-proj",
					},
					ResourceID: ptr.To("custom-sa"),
				},
			},
			wantID: "projects/test-proj/regions/us-central1/serviceAttachments/custom-sa",
		},
		{
			name: "valid spec with matching selfLink",
			obj: &ComputeServiceAttachment{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-sa",
					Namespace: "test-ns",
				},
				Spec: ComputeServiceAttachmentSpec{
					Location: "us-central1",
					ProjectRef: refs.ProjectRef{
						External: "test-proj",
					},
				},
				Status: ComputeServiceAttachmentStatus{
					SelfLink: ptr.To("https://www.googleapis.com/compute/v1/projects/test-proj/regions/us-central1/serviceAttachments/test-sa"),
				},
			},
			wantID: "projects/test-proj/regions/us-central1/serviceAttachments/test-sa",
		},
		{
			name: "spec with mismatched selfLink",
			obj: &ComputeServiceAttachment{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-sa",
					Namespace: "test-ns",
				},
				Spec: ComputeServiceAttachmentSpec{
					Location: "us-central1",
					ProjectRef: refs.ProjectRef{
						External: "test-proj",
					},
				},
				Status: ComputeServiceAttachmentStatus{
					SelfLink: ptr.To("https://www.googleapis.com/compute/v1/projects/test-proj/regions/us-central1/serviceAttachments/different-sa"),
				},
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			id, err := tt.obj.GetIdentity(ctx, cl)
			if (err != nil) != tt.wantErr {
				t.Fatalf("GetIdentity() error = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr {
				if id.String() != tt.wantID {
					t.Errorf("GetIdentity() got = %q, want = %q", id.String(), tt.wantID)
				}
			}
		})
	}
}
