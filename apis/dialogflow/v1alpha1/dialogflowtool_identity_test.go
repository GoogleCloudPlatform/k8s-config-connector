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

	"github.com/GoogleCloudPlatform/k8s-config-connector/apis/common/identity"
	"github.com/GoogleCloudPlatform/k8s-config-connector/apis/common/parent"
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/google/go-cmp/cmp"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func TestDialogflowToolIdentity_Conformance(t *testing.T) {
	identity.AssertConformance(t, identity.ConformanceCase[DialogflowToolIdentity]{
		SampleExternal: "projects/my-project/locations/us-central1/tools/my-tool",
		WantHost:       "dialogflow.googleapis.com",
		WantParent:     "projects/my-project/locations/us-central1",
		WantIdentity: &DialogflowToolIdentity{
			Project:  "my-project",
			Location: "us-central1",
			Tool:     "my-tool",
		},
		Ref: &DialogflowToolRef{},
	})
}

func TestDialogflowTool_GetIdentity(t *testing.T) {
	ctx := context.Background()
	customID := "custom-tool-id"
	matchingRef := "projects/my-project/locations/us-central1/tools/test-tool"
	mismatchRef := "projects/my-project/locations/us-central1/tools/other-tool"

	tests := []struct {
		name    string
		obj     *DialogflowTool
		want    *DialogflowToolIdentity
		wantErr bool
	}{
		{
			name: "spec with ProjectAndLocationRef defaulting to metadata.name",
			obj: &DialogflowTool{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-tool",
					Namespace: "test-ns",
				},
				Spec: DialogflowToolSpec{
					ProjectAndLocationRef: &parent.ProjectAndLocationRef{
						ProjectRef: &refsv1beta1.ProjectRef{
							External: "my-project",
						},
						Location: "us-central1",
					},
				},
			},
			want: &DialogflowToolIdentity{
				Project:  "my-project",
				Location: "us-central1",
				Tool:     "test-tool",
			},
		},
		{
			name: "spec with explicit resourceID",
			obj: &DialogflowTool{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-tool",
					Namespace: "test-ns",
				},
				Spec: DialogflowToolSpec{
					ProjectAndLocationRef: &parent.ProjectAndLocationRef{
						ProjectRef: &refsv1beta1.ProjectRef{
							External: "my-project",
						},
						Location: "us-central1",
					},
					ResourceID: &customID,
				},
			},
			want: &DialogflowToolIdentity{
				Project:  "my-project",
				Location: "us-central1",
				Tool:     "custom-tool-id",
			},
		},
		{
			name: "status.externalRef matches spec",
			obj: &DialogflowTool{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-tool",
					Namespace: "test-ns",
				},
				Spec: DialogflowToolSpec{
					ProjectAndLocationRef: &parent.ProjectAndLocationRef{
						ProjectRef: &refsv1beta1.ProjectRef{
							External: "my-project",
						},
						Location: "us-central1",
					},
				},
				Status: DialogflowToolStatus{
					ExternalRef: &matchingRef,
				},
			},
			want: &DialogflowToolIdentity{
				Project:  "my-project",
				Location: "us-central1",
				Tool:     "test-tool",
			},
		},
		{
			name: "status.externalRef mismatches spec (error)",
			obj: &DialogflowTool{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-tool",
					Namespace: "test-ns",
				},
				Spec: DialogflowToolSpec{
					ProjectAndLocationRef: &parent.ProjectAndLocationRef{
						ProjectRef: &refsv1beta1.ProjectRef{
							External: "my-project",
						},
						Location: "us-central1",
					},
				},
				Status: DialogflowToolStatus{
					ExternalRef: &mismatchRef,
				},
			},
			wantErr: true,
		},
		{
			name: "missing project resolution (error)",
			obj: &DialogflowTool{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-tool",
					Namespace: "test-ns",
				},
				Spec: DialogflowToolSpec{
					ProjectAndLocationRef: &parent.ProjectAndLocationRef{
						Location: "us-central1",
					},
				},
			},
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := tc.obj.GetIdentity(ctx, nil)
			if (err != nil) != tc.wantErr {
				t.Fatalf("GetIdentity() error = %v, wantErr %v", err, tc.wantErr)
			}
			if tc.wantErr {
				return
			}
			gotIdentity, ok := got.(*DialogflowToolIdentity)
			if !ok {
				t.Fatalf("GetIdentity() returned type %T, want *DialogflowToolIdentity", got)
			}
			if diff := cmp.Diff(tc.want, gotIdentity); diff != "" {
				t.Errorf("GetIdentity() mismatch (-want +got):\n%s", diff)
			}
		})
	}
}
