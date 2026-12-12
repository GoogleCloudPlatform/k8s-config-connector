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
	"strings"
	"testing"

	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/google/go-cmp/cmp"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestObservabilitySetting_GetIdentity(t *testing.T) {
	ctx := context.Background()
	scheme := runtime.NewScheme()
	client := fake.NewClientBuilder().WithScheme(scheme).Build()

	location := "global"

	tests := []struct {
		name    string
		obj     *ObservabilitySetting
		want    *ObservabilitySettingIdentity
		wantErr string
	}{
		{
			name: "project parent via projectRef",
			obj: &ObservabilitySetting{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-settings",
					Namespace: "test-ns",
				},
				Spec: ObservabilitySettingSpec{
					ProjectRef: &refsv1beta1.ProjectRef{
						External: "my-project",
					},
					Location: &location,
				},
			},
			want: &ObservabilitySettingIdentity{
				Project:  "my-project",
				Location: "global",
			},
		},
		{
			name: "folder parent via folderRef",
			obj: &ObservabilitySetting{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-settings",
					Namespace: "test-ns",
				},
				Spec: ObservabilitySettingSpec{
					FolderRef: &refsv1beta1.FolderRef{
						External: "folders/123456789",
					},
					Location: &location,
				},
			},
			want: &ObservabilitySettingIdentity{
				Folder:   "123456789",
				Location: "global",
			},
		},
		{
			name: "organization parent via organizationRef",
			obj: &ObservabilitySetting{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-settings",
					Namespace: "test-ns",
				},
				Spec: ObservabilitySettingSpec{
					OrganizationRef: &refsv1beta1.OrganizationRef{
						External: "organizations/987654321",
					},
					Location: &location,
				},
			},
			want: &ObservabilitySettingIdentity{
				Organization: "987654321",
				Location:     "global",
			},
		},
		{
			name: "default project from annotation",
			obj: &ObservabilitySetting{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-settings",
					Namespace: "test-ns",
					Annotations: map[string]string{
						"cnrm.cloud.google.com/project-id": "default-project",
					},
				},
				Spec: ObservabilitySettingSpec{
					Location: &location,
				},
			},
			want: &ObservabilitySettingIdentity{
				Project:  "default-project",
				Location: "global",
			},
		},
		{
			name: "error multiple parents set",
			obj: &ObservabilitySetting{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-settings",
					Namespace: "test-ns",
				},
				Spec: ObservabilitySettingSpec{
					ProjectRef: &refsv1beta1.ProjectRef{
						External: "my-project",
					},
					FolderRef: &refsv1beta1.FolderRef{
						External: "folders/123456",
					},
					Location: &location,
				},
			},
			wantErr: "at most one of spec.projectRef, spec.folderRef, spec.organizationRef can be set",
		},
		{
			name: "error missing location",
			obj: &ObservabilitySetting{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-settings",
					Namespace: "test-ns",
				},
				Spec: ObservabilitySettingSpec{
					ProjectRef: &refsv1beta1.ProjectRef{
						External: "my-project",
					},
				},
			},
			wantErr: "cannot resolve location",
		},
		{
			name: "status.externalRef matches spec",
			obj: &ObservabilitySetting{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-settings",
					Namespace: "my-project",
				},
				Spec: ObservabilitySettingSpec{
					ProjectRef: &refsv1beta1.ProjectRef{
						External: "my-project",
					},
					Location: &location,
				},
				Status: ObservabilitySettingStatus{
					ExternalRef: direct.LazyPtr("projects/my-project/locations/global/settings"),
				},
			},
			want: &ObservabilitySettingIdentity{
				Project:  "my-project",
				Location: "global",
			},
		},
		{
			name: "status.externalRef drift error",
			obj: &ObservabilitySetting{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-settings",
					Namespace: "my-project",
				},
				Spec: ObservabilitySettingSpec{
					ProjectRef: &refsv1beta1.ProjectRef{
						External: "my-project",
					},
					Location: &location,
				},
				Status: ObservabilitySettingStatus{
					ExternalRef: direct.LazyPtr("projects/other-project/locations/global/settings"),
				},
			},
			wantErr: "cannot change ObservabilitySetting identity",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			id, err := tc.obj.GetIdentity(ctx, client)
			if tc.wantErr != "" {
				if err == nil {
					t.Fatalf("expected error containing %q, got nil", tc.wantErr)
				}
				if !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("expected error containing %q, got %v", tc.wantErr, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			got, ok := id.(*ObservabilitySettingIdentity)
			if !ok {
				t.Fatalf("expected *ObservabilitySettingIdentity, got %T", id)
			}
			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Errorf("GetIdentity mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestObservabilitySettingIdentity_StringAndParse(t *testing.T) {
	tests := []struct {
		name       string
		id         ObservabilitySettingIdentity
		wantString string
		wantParent string
	}{
		{
			name: "project identity",
			id: ObservabilitySettingIdentity{
				Project:  "my-project",
				Location: "global",
			},
			wantString: "projects/my-project/locations/global/settings",
			wantParent: "projects/my-project/locations/global",
		},
		{
			name: "folder identity",
			id: ObservabilitySettingIdentity{
				Folder:   "123456",
				Location: "global",
			},
			wantString: "folders/123456/locations/global/settings",
			wantParent: "folders/123456/locations/global",
		},
		{
			name: "organization identity",
			id: ObservabilitySettingIdentity{
				Organization: "987654",
				Location:     "global",
			},
			wantString: "organizations/987654/locations/global/settings",
			wantParent: "organizations/987654/locations/global",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gotString := tc.id.String()
			if gotString != tc.wantString {
				t.Errorf("String() = %q, want %q", gotString, tc.wantString)
			}
			gotParent := tc.id.ParentString()
			if gotParent != tc.wantParent {
				t.Errorf("ParentString() = %q, want %q", gotParent, tc.wantParent)
			}

			parsed := &ObservabilitySettingIdentity{}
			if err := parsed.FromExternal(gotString); err != nil {
				t.Fatalf("FromExternal(%q) unexpected error: %v", gotString, err)
			}
			if diff := cmp.Diff(&tc.id, parsed); diff != "" {
				t.Errorf("FromExternal roundtrip mismatch (-want +got):\n%s", diff)
			}
		})
	}
}
