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
	parent "github.com/GoogleCloudPlatform/k8s-config-connector/apis/common/parent"
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/google/go-cmp/cmp"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func TestAgentRegistrySkillIdentity_Conformance(t *testing.T) {
	identity.AssertConformance(t, identity.ConformanceCase[AgentRegistrySkillIdentity]{
		SampleExternal: "projects/my-project/locations/us-central1/skills/my-skill",
		WantHost:       "agentregistry.googleapis.com",
		WantParent:     "projects/my-project/locations/us-central1",
		WantIdentity: &AgentRegistrySkillIdentity{
			Project:  "my-project",
			Location: "us-central1",
			Skill:    "my-skill",
		},
		Ref: &AgentRegistrySkillRef{},
	})
}

func TestAgentRegistrySkill_GetIdentity(t *testing.T) {
	ctx := context.Background()

	ptrStr := func(s string) *string { return &s }

	tests := []struct {
		name    string
		obj     *AgentRegistrySkill
		want    *AgentRegistrySkillIdentity
		wantErr bool
	}{
		{
			name: "spec only (from metadata.name)",
			obj: &AgentRegistrySkill{
				ObjectMeta: metav1.ObjectMeta{
					Name: "my-skill",
				},
				Spec: AgentRegistrySkillSpec{
					ProjectAndLocationRef: &parent.ProjectAndLocationRef{
						ProjectRef: &refsv1beta1.ProjectRef{
							External: "projects/my-project",
						},
						Location: "us-central1",
					},
				},
			},
			want: &AgentRegistrySkillIdentity{
				Project:  "my-project",
				Location: "us-central1",
				Skill:    "my-skill",
			},
		},
		{
			name: "spec only (from resourceID)",
			obj: &AgentRegistrySkill{
				ObjectMeta: metav1.ObjectMeta{
					Name: "k8s-name",
				},
				Spec: AgentRegistrySkillSpec{
					ProjectAndLocationRef: &parent.ProjectAndLocationRef{
						ProjectRef: &refsv1beta1.ProjectRef{
							External: "projects/my-project",
						},
						Location: "us-central1",
					},
					ResourceID: ptrStr("custom-skill"),
				},
			},
			want: &AgentRegistrySkillIdentity{
				Project:  "my-project",
				Location: "us-central1",
				Skill:    "custom-skill",
			},
		},
		{
			name: "status matches spec exactly",
			obj: &AgentRegistrySkill{
				ObjectMeta: metav1.ObjectMeta{
					Name: "my-skill",
				},
				Spec: AgentRegistrySkillSpec{
					ProjectAndLocationRef: &parent.ProjectAndLocationRef{
						ProjectRef: &refsv1beta1.ProjectRef{
							External: "projects/my-project",
						},
						Location: "us-central1",
					},
				},
				Status: AgentRegistrySkillStatus{
					ExternalRef: ptrStr("projects/my-project/locations/us-central1/skills/my-skill"),
				},
			},
			want: &AgentRegistrySkillIdentity{
				Project:  "my-project",
				Location: "us-central1",
				Skill:    "my-skill",
			},
		},
		{
			name: "status has private- prefix added by GCP",
			obj: &AgentRegistrySkill{
				ObjectMeta: metav1.ObjectMeta{
					Name: "my-skill",
				},
				Spec: AgentRegistrySkillSpec{
					ProjectAndLocationRef: &parent.ProjectAndLocationRef{
						ProjectRef: &refsv1beta1.ProjectRef{
							External: "projects/my-project",
						},
						Location: "us-central1",
					},
				},
				Status: AgentRegistrySkillStatus{
					ExternalRef: ptrStr("projects/my-project/locations/us-central1/skills/private-my-skill"),
				},
			},
			want: &AgentRegistrySkillIdentity{
				Project:  "my-project",
				Location: "us-central1",
				Skill:    "private-my-skill",
			},
		},
		{
			name: "status mismatch with different skill name",
			obj: &AgentRegistrySkill{
				ObjectMeta: metav1.ObjectMeta{
					Name: "my-skill",
				},
				Spec: AgentRegistrySkillSpec{
					ProjectAndLocationRef: &parent.ProjectAndLocationRef{
						ProjectRef: &refsv1beta1.ProjectRef{
							External: "projects/my-project",
						},
						Location: "us-central1",
					},
				},
				Status: AgentRegistrySkillStatus{
					ExternalRef: ptrStr("projects/my-project/locations/us-central1/skills/other-skill"),
				},
			},
			wantErr: true,
		},
		{
			name: "status mismatch with different project",
			obj: &AgentRegistrySkill{
				ObjectMeta: metav1.ObjectMeta{
					Name: "my-skill",
				},
				Spec: AgentRegistrySkillSpec{
					ProjectAndLocationRef: &parent.ProjectAndLocationRef{
						ProjectRef: &refsv1beta1.ProjectRef{
							External: "projects/my-project",
						},
						Location: "us-central1",
					},
				},
				Status: AgentRegistrySkillStatus{
					ExternalRef: ptrStr("projects/other-project/locations/us-central1/skills/private-my-skill"),
				},
			},
			wantErr: true,
		},
		{
			name: "status mismatch with different location",
			obj: &AgentRegistrySkill{
				ObjectMeta: metav1.ObjectMeta{
					Name: "my-skill",
				},
				Spec: AgentRegistrySkillSpec{
					ProjectAndLocationRef: &parent.ProjectAndLocationRef{
						ProjectRef: &refsv1beta1.ProjectRef{
							External: "projects/my-project",
						},
						Location: "us-central1",
					},
				},
				Status: AgentRegistrySkillStatus{
					ExternalRef: ptrStr("projects/my-project/locations/global/skills/private-my-skill"),
				},
			},
			wantErr: true,
		},
		{
			name: "status with invalid external reference format",
			obj: &AgentRegistrySkill{
				ObjectMeta: metav1.ObjectMeta{
					Name: "my-skill",
				},
				Spec: AgentRegistrySkillSpec{
					ProjectAndLocationRef: &parent.ProjectAndLocationRef{
						ProjectRef: &refsv1beta1.ProjectRef{
							External: "projects/my-project",
						},
						Location: "us-central1",
					},
				},
				Status: AgentRegistrySkillStatus{
					ExternalRef: ptrStr("invalid/format"),
				},
			},
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gotIdentity, err := tc.obj.GetIdentity(ctx, nil)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("GetIdentity() error = nil, wantErr %v", tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("GetIdentity() unexpected error = %v", err)
			}
			got, ok := gotIdentity.(*AgentRegistrySkillIdentity)
			if !ok {
				t.Fatalf("GetIdentity() returned %T, want *AgentRegistrySkillIdentity", gotIdentity)
			}
			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Errorf("GetIdentity() mismatch (-want +got):\n%s", diff)
			}
		})
	}
}
