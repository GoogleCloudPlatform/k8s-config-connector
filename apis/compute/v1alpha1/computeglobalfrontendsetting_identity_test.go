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

	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/google/go-cmp/cmp"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestComputeGlobalFrontendSettingIdentity_FromExternal(t *testing.T) {
	tests := []struct {
		name    string
		ref     string
		wantErr bool
		want    *ComputeGlobalFrontendSettingIdentity
	}{
		{
			name: "valid reference",
			ref:  "projects/my-project/global/globalFrontendSettings",
			want: &ComputeGlobalFrontendSettingIdentity{
				Project: "my-project",
			},
		},
		{
			name:    "invalid reference format",
			ref:     "invalid/format",
			wantErr: true,
		},
		{
			name: "reference with host prefix",
			ref:  "//compute.googleapis.com/projects/my-project/global/globalFrontendSettings",
			want: &ComputeGlobalFrontendSettingIdentity{
				Project: "my-project",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			i := &ComputeGlobalFrontendSettingIdentity{}
			err := i.FromExternal(tt.ref)
			if (err != nil) != tt.wantErr {
				t.Fatalf("FromExternal() error = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr {
				if diff := cmp.Diff(tt.want, i); diff != "" {
					t.Errorf("FromExternal() mismatch (-want +got):\n%s", diff)
				}
			}
		})
	}
}

func TestComputeGlobalFrontendSettingIdentity_ParentString(t *testing.T) {
	id := &ComputeGlobalFrontendSettingIdentity{
		Project: "my-project",
	}
	want := "projects/my-project/global"
	got := id.ParentString()
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("ParentString() mismatch (-want +got):\n%s", diff)
	}
}

func TestComputeGlobalFrontendSettingIdentity_GetIdentity(t *testing.T) {
	s := runtime.NewScheme()
	s.AddKnownTypes(GroupVersion, &ComputeGlobalFrontendSetting{})
	cl := fake.NewClientBuilder().WithScheme(s).Build()

	tests := []struct {
		name    string
		obj     *ComputeGlobalFrontendSetting
		want    *ComputeGlobalFrontendSettingIdentity
		wantErr bool
	}{
		{
			name: "from spec with projectRef external",
			obj: &ComputeGlobalFrontendSetting{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "globalfrontendsettings",
					Namespace: "default",
				},
				Spec: ComputeGlobalFrontendSettingSpec{
					ProjectRef: &refsv1beta1.ProjectRef{
						External: "projects/my-project",
					},
				},
			},
			want: &ComputeGlobalFrontendSettingIdentity{
				Project: "my-project",
			},
		},
		{
			name: "matching status.externalRef",
			obj: &ComputeGlobalFrontendSetting{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "globalfrontendsettings",
					Namespace: "default",
				},
				Spec: ComputeGlobalFrontendSettingSpec{
					ProjectRef: &refsv1beta1.ProjectRef{
						External: "projects/my-project",
					},
				},
				Status: ComputeGlobalFrontendSettingStatus{
					ExternalRef: ptrTo("projects/my-project/global/globalFrontendSettings"),
				},
			},
			want: &ComputeGlobalFrontendSettingIdentity{
				Project: "my-project",
			},
		},
		{
			name: "mismatched status.externalRef",
			obj: &ComputeGlobalFrontendSetting{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "globalfrontendsettings",
					Namespace: "default",
				},
				Spec: ComputeGlobalFrontendSettingSpec{
					ProjectRef: &refsv1beta1.ProjectRef{
						External: "projects/my-project",
					},
				},
				Status: ComputeGlobalFrontendSettingStatus{
					ExternalRef: ptrTo("projects/other-project/global/globalFrontendSettings"),
				},
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tt.obj.GetIdentity(context.Background(), cl)
			if (err != nil) != tt.wantErr {
				t.Fatalf("GetIdentity() error = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr {
				if diff := cmp.Diff(tt.want, got); diff != "" {
					t.Errorf("GetIdentity() mismatch (-want +got):\n%s", diff)
				}
			}
		})
	}
}

func TestComputeGlobalFrontendSettingRef_ValidateExternal(t *testing.T) {
	tests := []struct {
		name    string
		ref     string
		wantErr bool
	}{
		{
			name:    "valid reference",
			ref:     "projects/my-project/global/globalFrontendSettings",
			wantErr: false,
		},
		{
			name:    "invalid prefix",
			ref:     "invalid/my-project/global/globalFrontendSettings",
			wantErr: true,
		},
		{
			name:    "missing global segment",
			ref:     "projects/my-project/globalFrontendSettings",
			wantErr: true,
		},
		{
			name:    "missing literal resource name",
			ref:     "projects/my-project/global",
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
			r := &ComputeGlobalFrontendSettingRef{}
			if err := r.ValidateExternal(tt.ref); (err != nil) != tt.wantErr {
				t.Errorf("ComputeGlobalFrontendSettingRef.ValidateExternal() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestComputeGlobalFrontendSettingRef_Normalize(t *testing.T) {
	testCases := []struct {
		name         string
		ref          *ComputeGlobalFrontendSettingRef
		objects      []runtime.Object
		wantExternal string
		wantErr      string
	}{
		{
			name: "external with valid format",
			ref: &ComputeGlobalFrontendSettingRef{
				External: "projects/test-project/global/globalFrontendSettings",
			},
			wantExternal: "projects/test-project/global/globalFrontendSettings",
		},
		{
			name: "external with invalid format",
			ref: &ComputeGlobalFrontendSettingRef{
				External: "invalid/format",
			},
			wantErr: "format of ComputeGlobalFrontendSetting external=\"invalid/format\" was not known (use projects/{project}/global/globalFrontendSettings)",
		},
		{
			name: "resolve by name with ready status and externalRef",
			ref: &ComputeGlobalFrontendSettingRef{
				Name: "test-setting",
			},
			objects: []runtime.Object{
				&unstructured.Unstructured{
					Object: map[string]interface{}{
						"apiVersion": GroupVersion.String(),
						"kind":       "ComputeGlobalFrontendSetting",
						"metadata": map[string]interface{}{
							"name":      "test-setting",
							"namespace": "default",
						},
						"status": map[string]interface{}{
							"externalRef": "projects/test-project/global/globalFrontendSettings",
							"conditions": []interface{}{
								map[string]interface{}{
									"type":   "Ready",
									"status": "True",
								},
							},
						},
					},
				},
			},
			wantExternal: "projects/test-project/global/globalFrontendSettings",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			s := runtime.NewScheme()
			s.AddKnownTypes(GroupVersion, &ComputeGlobalFrontendSetting{})
			builder := fake.NewClientBuilder().WithScheme(s)
			if len(tc.objects) > 0 {
				builder = builder.WithRuntimeObjects(tc.objects...)
			}
			fakeClient := builder.Build()

			err := tc.ref.Normalize(context.Background(), fakeClient, "default")
			if tc.wantErr != "" {
				if err == nil {
					t.Fatalf("expected error containing %q, got nil", tc.wantErr)
				}
				if diff := cmp.Diff(tc.wantErr, err.Error()); diff != "" {
					t.Errorf("error mismatch (-want +got):\n%s", diff)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if diff := cmp.Diff(tc.wantExternal, tc.ref.External); diff != "" {
				t.Errorf("external mismatch (-want +got):\n%s", diff)
			}
		})
	}
}
