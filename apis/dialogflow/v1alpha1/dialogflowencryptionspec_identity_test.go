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

	"github.com/GoogleCloudPlatform/k8s-config-connector/apis/common/parent"
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/google/go-cmp/cmp"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func TestDialogflowEncryptionSpec_GetIdentity(t *testing.T) {
	ctx := context.Background()

	tests := []struct {
		name    string
		obj     *DialogflowEncryptionSpec
		want    *DialogflowEncryptionSpecIdentity
		wantErr bool
	}{
		{
			name: "spec with ProjectAndLocationRef",
			obj: &DialogflowEncryptionSpec{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-encryption-spec",
					Namespace: "test-ns",
				},
				Spec: DialogflowEncryptionSpecSpec{
					ProjectAndLocationRef: &parent.ProjectAndLocationRef{
						ProjectRef: &refsv1beta1.ProjectRef{
							External: "my-project",
						},
						Location: "us-central1",
					},
				},
			},
			want: &DialogflowEncryptionSpecIdentity{
				Project:  "my-project",
				Location: "us-central1",
			},
		},
		{
			name: "spec with namespace annotation for project",
			obj: &DialogflowEncryptionSpec{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-encryption-spec",
					Namespace: "test-ns",
					Annotations: map[string]string{
						"cnrm.cloud.google.com/project-id": "annotated-project",
					},
				},
				Spec: DialogflowEncryptionSpecSpec{
					ProjectAndLocationRef: &parent.ProjectAndLocationRef{
						Location: "us-central1",
					},
				},
			},
			want: &DialogflowEncryptionSpecIdentity{
				Project:  "annotated-project",
				Location: "us-central1",
			},
		},
		{
			name: "status.externalRef matches spec",
			obj: &DialogflowEncryptionSpec{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-encryption-spec",
					Namespace: "test-ns",
				},
				Spec: DialogflowEncryptionSpecSpec{
					ProjectAndLocationRef: &parent.ProjectAndLocationRef{
						ProjectRef: &refsv1beta1.ProjectRef{
							External: "my-project",
						},
						Location: "us-central1",
					},
				},
				Status: DialogflowEncryptionSpecStatus{
					ExternalRef: direct.LazyPtr("projects/my-project/locations/us-central1/encryptionSpec"),
				},
			},
			want: &DialogflowEncryptionSpecIdentity{
				Project:  "my-project",
				Location: "us-central1",
			},
		},
		{
			name: "status.externalRef mismatches spec (error)",
			obj: &DialogflowEncryptionSpec{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-encryption-spec",
					Namespace: "test-ns",
				},
				Spec: DialogflowEncryptionSpecSpec{
					ProjectAndLocationRef: &parent.ProjectAndLocationRef{
						ProjectRef: &refsv1beta1.ProjectRef{
							External: "my-project",
						},
						Location: "us-central1",
					},
				},
				Status: DialogflowEncryptionSpecStatus{
					ExternalRef: direct.LazyPtr("projects/other-project/locations/us-central1/encryptionSpec"),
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
			if !tc.wantErr {
				id, ok := got.(*DialogflowEncryptionSpecIdentity)
				if !ok {
					t.Fatalf("GetIdentity() returned %T, want *DialogflowEncryptionSpecIdentity", got)
				}
				if diff := cmp.Diff(tc.want, id); diff != "" {
					t.Errorf("GetIdentity() mismatch (-want +got):\n%s", diff)
				}
			}
		})
	}
}
