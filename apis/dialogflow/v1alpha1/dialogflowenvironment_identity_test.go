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
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/google/go-cmp/cmp"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func TestDialogflowEnvironment_GetIdentity(t *testing.T) {
	ctx := context.Background()

	tests := []struct {
		name    string
		obj     *DialogflowEnvironment
		want    *DialogflowEnvironmentIdentity
		wantErr bool
	}{
		{
			name: "spec with ParentRef and ResourceID",
			obj: &DialogflowEnvironment{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-env",
					Namespace: "test-ns",
				},
				Spec: DialogflowEnvironmentSpec{
					ParentRef: &DialogflowAgentRef{
						External: "projects/my-project/agent",
					},
					ResourceID: direct.LazyPtr("custom-env"),
				},
			},
			want: &DialogflowEnvironmentIdentity{
				Project:     "my-project",
				Environment: "custom-env",
			},
		},
		{
			name: "spec with ParentRef and default to metadata.name",
			obj: &DialogflowEnvironment{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-env",
					Namespace: "test-ns",
				},
				Spec: DialogflowEnvironmentSpec{
					ParentRef: &DialogflowAgentRef{
						External: "projects/my-project/agent",
					},
				},
			},
			want: &DialogflowEnvironmentIdentity{
				Project:     "my-project",
				Environment: "test-env",
			},
		},
		{
			name: "status.externalRef matches spec",
			obj: &DialogflowEnvironment{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-env",
					Namespace: "test-ns",
				},
				Spec: DialogflowEnvironmentSpec{
					ParentRef: &DialogflowAgentRef{
						External: "projects/my-project/agent",
					},
				},
				Status: DialogflowEnvironmentStatus{
					ExternalRef: direct.LazyPtr("projects/my-project/agent/environments/test-env"),
				},
			},
			want: &DialogflowEnvironmentIdentity{
				Project:     "my-project",
				Environment: "test-env",
			},
		},
		{
			name: "status.externalRef mismatches spec (error)",
			obj: &DialogflowEnvironment{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-env",
					Namespace: "test-ns",
				},
				Spec: DialogflowEnvironmentSpec{
					ParentRef: &DialogflowAgentRef{
						External: "projects/my-project/agent",
					},
				},
				Status: DialogflowEnvironmentStatus{
					ExternalRef: direct.LazyPtr("projects/other-project/agent/environments/test-env"),
				},
			},
			wantErr: true,
		},
		{
			name: "missing parentRef (error)",
			obj: &DialogflowEnvironment{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-env",
					Namespace: "test-ns",
				},
				Spec: DialogflowEnvironmentSpec{},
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
				id, ok := got.(*DialogflowEnvironmentIdentity)
				if !ok {
					t.Fatalf("GetIdentity() returned %T, want *DialogflowEnvironmentIdentity", got)
				}
				if diff := cmp.Diff(tc.want, id); diff != "" {
					t.Errorf("GetIdentity() mismatch (-want +got):\n%s", diff)
				}
			}
		})
	}
}

func TestDialogflowEnvironmentIdentity_FromExternal(t *testing.T) {
	tests := []struct {
		name    string
		ref     string
		want    *DialogflowEnvironmentIdentity
		wantErr bool
	}{
		{
			name: "valid relative resource path",
			ref:  "projects/test-project/agent/environments/test-env",
			want: &DialogflowEnvironmentIdentity{
				Project:     "test-project",
				Environment: "test-env",
			},
		},
		{
			name: "valid with host prefix",
			ref:  "//dialogflow.googleapis.com/projects/test-project/agent/environments/test-env",
			want: &DialogflowEnvironmentIdentity{
				Project:     "test-project",
				Environment: "test-env",
			},
		},
		{
			name:    "invalid format",
			ref:     "projects/test-project/environments/test-env",
			wantErr: true,
		},
		{
			name:    "invalid empty",
			ref:     "",
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			id := &DialogflowEnvironmentIdentity{}
			err := id.FromExternal(tc.ref)
			if (err != nil) != tc.wantErr {
				t.Fatalf("FromExternal() error = %v, wantErr %v", err, tc.wantErr)
			}
			if !tc.wantErr {
				if diff := cmp.Diff(tc.want, id); diff != "" {
					t.Errorf("FromExternal() mismatch (-want +got):\n%s", diff)
				}
				if id.String() != "projects/test-project/agent/environments/test-env" {
					t.Errorf("String() = %q, want %q", id.String(), "projects/test-project/agent/environments/test-env")
				}
				if id.ParentString() != "projects/test-project/agent" {
					t.Errorf("ParentString() = %q, want %q", id.ParentString(), "projects/test-project/agent")
				}
			}
		})
	}
}

func TestDialogflowEnvironmentIdentity_Conformance(t *testing.T) {
	identity.AssertConformance(t, identity.ConformanceCase[DialogflowEnvironmentIdentity]{
		SampleExternal: "projects/my-project/agent/environments/my-environment",
		WantHost:       "dialogflow.googleapis.com",
		WantParent:     "projects/my-project/agent",
		WantIdentity: &DialogflowEnvironmentIdentity{
			Project:     "my-project",
			Environment: "my-environment",
		},
		Ref: &DialogflowEnvironmentRef{},
	})
}
