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

	parent "github.com/GoogleCloudPlatform/k8s-config-connector/apis/common/parent"
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/google/go-cmp/cmp"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func TestObservabilityScope_GetIdentity(t *testing.T) {
	ctx := context.Background()

	tests := []struct {
		name    string
		obj     *ObservabilityScope
		want    *ObservabilityScopeIdentity
		wantErr bool
	}{
		{
			name: "spec with ProjectAndLocationRef and resourceID",
			obj: &ObservabilityScope{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-scope",
					Namespace: "test-ns",
				},
				Spec: ObservabilityScopeSpec{
					ProjectAndLocationRef: &parent.ProjectAndLocationRef{
						ProjectRef: &refsv1beta1.ProjectRef{
							External: "my-project",
						},
						Location: "global",
					},
					ResourceID: direct.LazyPtr("_Default"),
				},
			},
			want: &ObservabilityScopeIdentity{
				Project:  "my-project",
				Location: "global",
				Scope:    "_Default",
			},
		},
		{
			name: "spec with fallback to metadata.name",
			obj: &ObservabilityScope{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "_Default",
					Namespace: "test-ns",
				},
				Spec: ObservabilityScopeSpec{
					ProjectAndLocationRef: &parent.ProjectAndLocationRef{
						ProjectRef: &refsv1beta1.ProjectRef{
							External: "my-project",
						},
						Location: "global",
					},
				},
			},
			want: &ObservabilityScopeIdentity{
				Project:  "my-project",
				Location: "global",
				Scope:    "_Default",
			},
		},
		{
			name: "status.externalRef matches spec",
			obj: &ObservabilityScope{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "_Default",
					Namespace: "test-ns",
				},
				Spec: ObservabilityScopeSpec{
					ProjectAndLocationRef: &parent.ProjectAndLocationRef{
						ProjectRef: &refsv1beta1.ProjectRef{
							External: "my-project",
						},
						Location: "global",
					},
				},
				Status: ObservabilityScopeStatus{
					ExternalRef: direct.LazyPtr("projects/my-project/locations/global/scopes/_Default"),
				},
			},
			want: &ObservabilityScopeIdentity{
				Project:  "my-project",
				Location: "global",
				Scope:    "_Default",
			},
		},
		{
			name: "status.externalRef drift error",
			obj: &ObservabilityScope{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "_Default",
					Namespace: "test-ns",
				},
				Spec: ObservabilityScopeSpec{
					ProjectAndLocationRef: &parent.ProjectAndLocationRef{
						ProjectRef: &refsv1beta1.ProjectRef{
							External: "my-project",
						},
						Location: "global",
					},
				},
				Status: ObservabilityScopeStatus{
					ExternalRef: direct.LazyPtr("projects/other-project/locations/global/scopes/_Default"),
				},
			},
			wantErr: true,
		},
		{
			name: "missing parent ref",
			obj: &ObservabilityScope{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "_Default",
					Namespace: "test-ns",
				},
				Spec: ObservabilityScopeSpec{},
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tt.obj.GetIdentity(ctx, nil)
			if (err != nil) != tt.wantErr {
				t.Fatalf("GetIdentity() error = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr {
				gotIdentity, ok := got.(*ObservabilityScopeIdentity)
				if !ok {
					t.Fatalf("GetIdentity() returned unexpected type %T", got)
				}
				if diff := cmp.Diff(tt.want, gotIdentity); diff != "" {
					t.Errorf("(-want +got):\n%s", diff)
				}
			}
		})
	}
}
