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
	"context"
	"testing"

	"github.com/GoogleCloudPlatform/k8s-config-connector/apis/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/k8s"
	"github.com/google/go-cmp/cmp"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestAPIGatewayAPIConfigIdentity_FromExternal(t *testing.T) {
	tests := []struct {
		name    string
		ref     string
		wantErr bool
		want    *APIGatewayAPIConfigIdentity
	}{
		{
			name: "valid relative reference",
			ref:  "projects/my-project/locations/global/apis/my-api/configs/my-config",
			want: &APIGatewayAPIConfigIdentity{
				Project: "my-project",
				Api:     "my-api",
				Config:  "my-config",
			},
		},
		{
			name: "valid reference with host prefix",
			ref:  "apigateway.googleapis.com/projects/my-project/locations/global/apis/my-api/configs/my-config",
			want: &APIGatewayAPIConfigIdentity{
				Project: "my-project",
				Api:     "my-api",
				Config:  "my-config",
			},
		},
		{
			name: "valid reference with full url",
			ref:  "//apigateway.googleapis.com/projects/my-project/locations/global/apis/my-api/configs/my-config",
			want: &APIGatewayAPIConfigIdentity{
				Project: "my-project",
				Api:     "my-api",
				Config:  "my-config",
			},
		},
		{
			name:    "invalid format - empty",
			ref:     "",
			wantErr: true,
		},
		{
			name:    "invalid format - missing config",
			ref:     "projects/my-project/locations/global/apis/my-api",
			wantErr: true,
		},
		{
			name:    "invalid format - wrong location",
			ref:     "projects/my-project/locations/us-central1/apis/my-api/configs/my-config",
			wantErr: true,
		},
		{
			name:    "invalid format - wrong collection",
			ref:     "projects/my-project/locations/global/gateways/my-gw/configs/my-config",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			i := &APIGatewayAPIConfigIdentity{}
			err := i.FromExternal(tt.ref)
			if (err != nil) != tt.wantErr {
				t.Fatalf("FromExternal() error = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr {
				if diff := cmp.Diff(tt.want, i); diff != "" {
					t.Errorf("FromExternal() mismatch (-want +got):\n%s", diff)
				}
				if gotString := i.String(); gotString != "projects/my-project/locations/global/apis/my-api/configs/my-config" {
					t.Errorf("String() = %q, want %q", gotString, "projects/my-project/locations/global/apis/my-api/configs/my-config")
				}
				if gotHost := i.Host(); gotHost != "apigateway.googleapis.com" {
					t.Errorf("Host() = %q, want %q", gotHost, "apigateway.googleapis.com")
				}
				if gotParent := i.ParentString(); gotParent != "projects/my-project/locations/global/apis/my-api" {
					t.Errorf("ParentString() = %q, want %q", gotParent, "projects/my-project/locations/global/apis/my-api")
				}
			}
		})
	}
}

func TestGetIdentityFromAPIGatewayAPIConfigSpec(t *testing.T) {
	tests := []struct {
		name    string
		obj     *APIGatewayAPIConfig
		want    *APIGatewayAPIConfigIdentity
		wantErr bool
	}{
		{
			name: "spec with resourceID and projectRef",
			obj: &APIGatewayAPIConfig{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-config-name",
					Namespace: "test-ns",
				},
				Spec: APIGatewayAPIConfigSpec{
					ResourceID: common.LazyPtr("custom-config-id"),
					Api:        "my-api",
					ProjectRef: refs.ProjectRef{
						External: "my-project",
					},
				},
			},
			want: &APIGatewayAPIConfigIdentity{
				Project: "my-project",
				Api:     "my-api",
				Config:  "custom-config-id",
			},
		},
		{
			name: "spec defaulting resourceID from metadata.name",
			obj: &APIGatewayAPIConfig{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "default-config-name",
					Namespace: "test-ns",
				},
				Spec: APIGatewayAPIConfigSpec{
					Api: "my-api",
					ProjectRef: refs.ProjectRef{
						External: "my-project",
					},
				},
			},
			want: &APIGatewayAPIConfigIdentity{
				Project: "my-project",
				Api:     "my-api",
				Config:  "default-config-name",
			},
		},
		{
			name: "spec resolving project from annotation",
			obj: &APIGatewayAPIConfig{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "config-with-annotation",
					Namespace: "test-ns",
					Annotations: map[string]string{
						"cnrm.cloud.google.com/project-id": "annotated-project",
					},
				},
				Spec: APIGatewayAPIConfigSpec{
					Api: "my-api",
				},
			},
			want: &APIGatewayAPIConfigIdentity{
				Project: "annotated-project",
				Api:     "my-api",
				Config:  "config-with-annotation",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := getIdentityFromAPIGatewayAPIConfigSpec(context.Background(), nil, tt.obj)
			if (err != nil) != tt.wantErr {
				t.Fatalf("getIdentityFromAPIGatewayAPIConfigSpec() error = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr {
				if diff := cmp.Diff(tt.want, got); diff != "" {
					t.Errorf("getIdentityFromAPIGatewayAPIConfigSpec() mismatch (-want +got):\n%s", diff)
				}
			}
		})
	}
}

func TestAPIGatewayAPIConfig_GetIdentity(t *testing.T) {
	t.Run("without status.externalRef", func(t *testing.T) {
		obj := &APIGatewayAPIConfig{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "my-config",
				Namespace: "test-ns",
			},
			Spec: APIGatewayAPIConfigSpec{
				Api: "my-api",
				ProjectRef: refs.ProjectRef{
					External: "my-project",
				},
			},
		}

		got, err := obj.GetIdentity(context.Background(), nil)
		if err != nil {
			t.Fatalf("GetIdentity() error = %v", err)
		}

		want := &APIGatewayAPIConfigIdentity{
			Project: "my-project",
			Api:     "my-api",
			Config:  "my-config",
		}

		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("GetIdentity() mismatch (-want +got):\n%s", diff)
		}
	})

	t.Run("with matching status.externalRef", func(t *testing.T) {
		obj := &APIGatewayAPIConfig{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "my-config",
				Namespace: "test-ns",
			},
			Spec: APIGatewayAPIConfigSpec{
				Api: "my-api",
				ProjectRef: refs.ProjectRef{
					External: "my-project",
				},
			},
			Status: APIGatewayAPIConfigStatus{
				ExternalRef: common.LazyPtr("projects/my-project/locations/global/apis/my-api/configs/my-config"),
			},
		}

		got, err := obj.GetIdentity(context.Background(), nil)
		if err != nil {
			t.Fatalf("GetIdentity() error = %v", err)
		}

		want := &APIGatewayAPIConfigIdentity{
			Project: "my-project",
			Api:     "my-api",
			Config:  "my-config",
		}

		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("GetIdentity() mismatch (-want +got):\n%s", diff)
		}
	})

	t.Run("with mismatched status.externalRef detects drift", func(t *testing.T) {
		obj := &APIGatewayAPIConfig{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "my-config",
				Namespace: "test-ns",
			},
			Spec: APIGatewayAPIConfigSpec{
				Api: "my-api",
				ProjectRef: refs.ProjectRef{
					External: "my-project",
				},
			},
			Status: APIGatewayAPIConfigStatus{
				ExternalRef: common.LazyPtr("projects/other-project/locations/global/apis/my-api/configs/my-config"),
			},
		}

		_, err := obj.GetIdentity(context.Background(), nil)
		if err == nil {
			t.Fatal("GetIdentity() expected error on drift, got nil")
		}
	})
}

func TestAPIGatewayAPIConfigRef_Normalize(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = AddToScheme(scheme)

	readyObj := &APIGatewayAPIConfig{
		TypeMeta: metav1.TypeMeta{
			APIVersion: APIGatewayAPIConfigGVK.GroupVersion().String(),
			Kind:       APIGatewayAPIConfigGVK.Kind,
		},
		ObjectMeta: metav1.ObjectMeta{
			Name:      "ready-config",
			Namespace: "default",
		},
		Spec: APIGatewayAPIConfigSpec{
			Api: "my-api",
			ProjectRef: refs.ProjectRef{
				External: "test-project",
			},
		},
		Status: APIGatewayAPIConfigStatus{
			ExternalRef: common.LazyPtr("projects/test-project/locations/global/apis/my-api/configs/ready-config"),
		},
	}

	notReadyObj := &APIGatewayAPIConfig{
		TypeMeta: metav1.TypeMeta{
			APIVersion: APIGatewayAPIConfigGVK.GroupVersion().String(),
			Kind:       APIGatewayAPIConfigGVK.Kind,
		},
		ObjectMeta: metav1.ObjectMeta{
			Name:      "not-ready-config",
			Namespace: "default",
		},
		Spec: APIGatewayAPIConfigSpec{
			Api: "my-api",
			ProjectRef: refs.ProjectRef{
				External: "test-project",
			},
		},
	}

	client := fake.NewClientBuilder().WithScheme(scheme).WithObjects(readyObj, notReadyObj).Build()

	tests := []struct {
		name     string
		ref      *APIGatewayAPIConfigRef
		wantErr  bool
		errCheck func(err error) bool
		wantExt  string
	}{
		{
			name: "external already set - valid",
			ref: &APIGatewayAPIConfigRef{
				External: "projects/my-project/locations/global/apis/my-api/configs/my-config",
			},
			wantExt: "projects/my-project/locations/global/apis/my-api/configs/my-config",
		},
		{
			name: "external already set - invalid",
			ref: &APIGatewayAPIConfigRef{
				External: "invalid/external/ref",
			},
			wantErr: true,
		},
		{
			name: "referenced resource is ready",
			ref: &APIGatewayAPIConfigRef{
				Name:      "ready-config",
				Namespace: "default",
			},
			wantExt: "projects/test-project/locations/global/apis/my-api/configs/ready-config",
		},
		{
			name: "referenced resource is not ready",
			ref: &APIGatewayAPIConfigRef{
				Name:      "not-ready-config",
				Namespace: "default",
			},
			wantErr: true,
			errCheck: func(err error) bool {
				return k8s.IsReferenceNotReadyError(err)
			},
		},
		{
			name: "referenced resource not found",
			ref: &APIGatewayAPIConfigRef{
				Name:      "non-existent",
				Namespace: "default",
			},
			wantErr: true,
			errCheck: func(err error) bool {
				return k8s.IsReferenceNotFoundError(err)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.ref.Normalize(context.Background(), client, "default")
			if (err != nil) != tt.wantErr {
				t.Fatalf("Normalize() error = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.errCheck != nil && !tt.errCheck(err) {
				t.Errorf("Normalize() unexpected error type: %v", err)
			}
			if !tt.wantErr && tt.ref.External != tt.wantExt {
				t.Errorf("Normalize() External = %q, want %q", tt.ref.External, tt.wantExt)
			}
		})
	}
}
