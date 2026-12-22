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
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestIdentityPlatformConfigIdentity_FromExternal(t *testing.T) {
	tests := []struct {
		name    string
		ref     string
		wantErr bool
		want    *IdentityPlatformConfigIdentity
	}{
		{
			name: "valid relative reference",
			ref:  "projects/my-project/config",
			want: &IdentityPlatformConfigIdentity{
				Project: "my-project",
			},
		},
		{
			name: "valid full CAI url",
			ref:  "//identitytoolkit.googleapis.com/projects/my-project/config",
			want: &IdentityPlatformConfigIdentity{
				Project: "my-project",
			},
		},
		{
			name:    "invalid format with missing config segment",
			ref:     "projects/my-project",
			wantErr: true,
		},
		{
			name:    "invalid format with extra segments",
			ref:     "projects/my-project/config/extra",
			wantErr: true,
		},
		{
			name:    "invalid format wrong prefix",
			ref:     "organizations/12345/config",
			wantErr: true,
		},
		{
			name:    "empty string",
			ref:     "",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			i := &IdentityPlatformConfigIdentity{}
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

func TestIdentityPlatformConfigIdentity_String(t *testing.T) {
	id := &IdentityPlatformConfigIdentity{
		Project: "my-project",
	}
	expected := "projects/my-project/config"
	if actual := id.String(); actual != expected {
		t.Fatalf("expected %q, got %q", expected, actual)
	}
}

func TestIdentityPlatformConfigIdentity_ParentString(t *testing.T) {
	id := &IdentityPlatformConfigIdentity{
		Project: "my-project",
	}
	expected := "projects/my-project"
	if actual := id.ParentString(); actual != expected {
		t.Fatalf("expected %q, got %q", expected, actual)
	}
}

func TestIdentityPlatformConfigIdentity_Host(t *testing.T) {
	id := &IdentityPlatformConfigIdentity{
		Project: "my-project",
	}
	expected := "identitytoolkit.googleapis.com"
	if actual := id.Host(); actual != expected {
		t.Fatalf("expected %q, got %q", expected, actual)
	}
}

func TestIdentityPlatformConfigRef_ValidateExternal(t *testing.T) {
	tests := []struct {
		name    string
		ref     string
		wantErr bool
	}{
		{
			name: "valid relative reference",
			ref:  "projects/my-project/config",
		},
		{
			name: "valid full CAI url",
			ref:  "//identitytoolkit.googleapis.com/projects/my-project/config",
		},
		{
			name:    "invalid external reference",
			ref:     "invalid/format",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := &IdentityPlatformConfigRef{
				External: tt.ref,
			}
			err := r.ValidateExternal(tt.ref)
			if (err != nil) != tt.wantErr {
				t.Errorf("ValidateExternal() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestIdentityPlatformConfigRef_ParseExternalToIdentity(t *testing.T) {
	r := &IdentityPlatformConfigRef{
		External: "projects/my-project/config",
	}
	id, err := r.ParseExternalToIdentity()
	if err != nil {
		t.Fatalf("ParseExternalToIdentity() error = %v", err)
	}
	expected := &IdentityPlatformConfigIdentity{
		Project: "my-project",
	}
	if diff := cmp.Diff(expected, id); diff != "" {
		t.Errorf("ParseExternalToIdentity() mismatch (-want +got):\n%s", diff)
	}
}

func TestIdentityPlatformConfig_GetIdentity(t *testing.T) {
	ctx := context.Background()
	client := fake.NewClientBuilder().Build()

	tests := []struct {
		name    string
		obj     *IdentityPlatformConfig
		want    *IdentityPlatformConfigIdentity
		wantErr bool
	}{
		{
			name: "spec with projectRef external",
			obj: &IdentityPlatformConfig{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-config",
					Namespace: "default",
				},
				Spec: IdentityPlatformConfigSpec{
					ProjectRef: refs.ProjectRef{
						External: "projects/my-project",
					},
				},
			},
			want: &IdentityPlatformConfigIdentity{
				Project: "my-project",
			},
		},
		{
			name: "spec with status externalRef matching",
			obj: &IdentityPlatformConfig{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-config",
					Namespace: "default",
				},
				Spec: IdentityPlatformConfigSpec{
					ProjectRef: refs.ProjectRef{
						External: "projects/my-project",
					},
				},
				Status: IdentityPlatformConfigStatus{
					ExternalRef: ptr.To("projects/my-project/config"),
				},
			},
			want: &IdentityPlatformConfigIdentity{
				Project: "my-project",
			},
		},
		{
			name: "spec with status externalRef mismatching",
			obj: &IdentityPlatformConfig{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-config",
					Namespace: "default",
				},
				Spec: IdentityPlatformConfigSpec{
					ProjectRef: refs.ProjectRef{
						External: "projects/my-project",
					},
				},
				Status: IdentityPlatformConfigStatus{
					ExternalRef: ptr.To("projects/other-project/config"),
				},
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			id, err := tt.obj.GetIdentity(ctx, client)
			if (err != nil) != tt.wantErr {
				t.Fatalf("GetIdentity() error = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr {
				if diff := cmp.Diff(tt.want, id); diff != "" {
					t.Errorf("GetIdentity() mismatch (-want +got):\n%s", diff)
				}
			}
		})
	}
}
