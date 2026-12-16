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

	"github.com/google/go-cmp/cmp"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestDialogflowCXTransitionRouteGroupIdentity_FromExternal(t *testing.T) {
	tests := []struct {
		name       string
		ref        string
		wantErr    bool
		want       *DialogflowCXTransitionRouteGroupIdentity
		wantString string
		wantParent string
		wantHasID  bool
	}{
		{
			name: "flow-scoped valid reference",
			ref:  "projects/p1/locations/l1/agents/a1/flows/f1/transitionRouteGroups/trg1",
			want: &DialogflowCXTransitionRouteGroupIdentity{
				Project:              "p1",
				Location:             "l1",
				Agent:                "a1",
				Flow:                 "f1",
				TransitionRouteGroup: "trg1",
			},
			wantString: "projects/p1/locations/l1/agents/a1/flows/f1/transitionRouteGroups/trg1",
			wantParent: "projects/p1/locations/l1/agents/a1/flows/f1",
			wantHasID:  true,
		},
		{
			name: "flow-scoped full url",
			ref:  "//dialogflow.googleapis.com/projects/p1/locations/l1/agents/a1/flows/f1/transitionRouteGroups/trg1",
			want: &DialogflowCXTransitionRouteGroupIdentity{
				Project:              "p1",
				Location:             "l1",
				Agent:                "a1",
				Flow:                 "f1",
				TransitionRouteGroup: "trg1",
			},
			wantString: "projects/p1/locations/l1/agents/a1/flows/f1/transitionRouteGroups/trg1",
			wantParent: "projects/p1/locations/l1/agents/a1/flows/f1",
			wantHasID:  true,
		},
		{
			name: "agent-scoped valid reference",
			ref:  "projects/p1/locations/l1/agents/a1/transitionRouteGroups/trg1",
			want: &DialogflowCXTransitionRouteGroupIdentity{
				Project:              "p1",
				Location:             "l1",
				Agent:                "a1",
				Flow:                 "",
				TransitionRouteGroup: "trg1",
			},
			wantString: "projects/p1/locations/l1/agents/a1/transitionRouteGroups/trg1",
			wantParent: "projects/p1/locations/l1/agents/a1",
			wantHasID:  true,
		},
		{
			name: "agent-scoped full url",
			ref:  "//dialogflow.googleapis.com/projects/p1/locations/l1/agents/a1/transitionRouteGroups/trg1",
			want: &DialogflowCXTransitionRouteGroupIdentity{
				Project:              "p1",
				Location:             "l1",
				Agent:                "a1",
				Flow:                 "",
				TransitionRouteGroup: "trg1",
			},
			wantString: "projects/p1/locations/l1/agents/a1/transitionRouteGroups/trg1",
			wantParent: "projects/p1/locations/l1/agents/a1",
			wantHasID:  true,
		},
		{
			name:    "invalid reference format",
			ref:     "invalid/format",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			i := &DialogflowCXTransitionRouteGroupIdentity{}
			err := i.FromExternal(tt.ref)
			if (err != nil) != tt.wantErr {
				t.Fatalf("FromExternal() error = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr {
				if diff := cmp.Diff(tt.want, i); diff != "" {
					t.Errorf("FromExternal() mismatch (-want +got):\n%s", diff)
				}
				if got := i.String(); got != tt.wantString {
					t.Errorf("String() = %v, want %v", got, tt.wantString)
				}
				if got := i.ParentString(); got != tt.wantParent {
					t.Errorf("ParentString() = %v, want %v", got, tt.wantParent)
				}
				if got := i.HasIdentitySpecified(); got != tt.wantHasID {
					t.Errorf("HasIdentitySpecified() = %v, want %v", got, tt.wantHasID)
				}
				if got, want := i.Host(), "dialogflow.googleapis.com"; got != want {
					t.Errorf("Host() = %v, want %v", got, want)
				}
			}
		})
	}
}

func TestDialogflowCXTransitionRouteGroup_GetIdentity(t *testing.T) {
	resourceID := "trg1"
	tests := []struct {
		name      string
		obj       *DialogflowCXTransitionRouteGroup
		want      *DialogflowCXTransitionRouteGroupIdentity
		wantErr   bool
		wantHasID bool
	}{
		{
			name: "flow-scoped with resourceID",
			obj: &DialogflowCXTransitionRouteGroup{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-trg",
					Namespace: "default",
				},
				Spec: DialogflowCXTransitionRouteGroupSpec{
					FlowRef: &DialogflowCXFlowRef{
						External: "projects/p1/locations/l1/agents/a1/flows/f1",
					},
					ResourceID: &resourceID,
				},
			},
			want: &DialogflowCXTransitionRouteGroupIdentity{
				Project:              "p1",
				Location:             "l1",
				Agent:                "a1",
				Flow:                 "f1",
				TransitionRouteGroup: "trg1",
			},
			wantHasID: true,
		},
		{
			name: "agent-scoped with resourceID",
			obj: &DialogflowCXTransitionRouteGroup{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-trg",
					Namespace: "default",
				},
				Spec: DialogflowCXTransitionRouteGroupSpec{
					AgentRef: &DialogflowCXAgentRef{
						External: "projects/p1/locations/l1/agents/a1",
					},
					ResourceID: &resourceID,
				},
			},
			want: &DialogflowCXTransitionRouteGroupIdentity{
				Project:              "p1",
				Location:             "l1",
				Agent:                "a1",
				Flow:                 "",
				TransitionRouteGroup: "trg1",
			},
			wantHasID: true,
		},
		{
			name: "agent-scoped without resourceID (server generated before creation)",
			obj: &DialogflowCXTransitionRouteGroup{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-trg",
					Namespace: "default",
				},
				Spec: DialogflowCXTransitionRouteGroupSpec{
					AgentRef: &DialogflowCXAgentRef{
						External: "projects/p1/locations/l1/agents/a1",
					},
				},
			},
			want: &DialogflowCXTransitionRouteGroupIdentity{
				Project:              "p1",
				Location:             "l1",
				Agent:                "a1",
				Flow:                 "",
				TransitionRouteGroup: "",
			},
			wantHasID: false,
		},
		{
			name: "agent-scoped without resourceID but status.externalRef set (after creation)",
			obj: &DialogflowCXTransitionRouteGroup{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-trg",
					Namespace: "default",
				},
				Spec: DialogflowCXTransitionRouteGroupSpec{
					AgentRef: &DialogflowCXAgentRef{
						External: "projects/p1/locations/l1/agents/a1",
					},
				},
				Status: DialogflowCXTransitionRouteGroupStatus{
					ExternalRef: func() *string {
						s := "projects/p1/locations/l1/agents/a1/transitionRouteGroups/server-assigned-id"
						return &s
					}(),
				},
			},
			want: &DialogflowCXTransitionRouteGroupIdentity{
				Project:              "p1",
				Location:             "l1",
				Agent:                "a1",
				Flow:                 "",
				TransitionRouteGroup: "server-assigned-id",
			},
			wantHasID: true,
		},
		{
			name: "both flowRef and agentRef specified returns error",
			obj: &DialogflowCXTransitionRouteGroup{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-trg",
					Namespace: "default",
				},
				Spec: DialogflowCXTransitionRouteGroupSpec{
					FlowRef: &DialogflowCXFlowRef{
						External: "projects/p1/locations/l1/agents/a1/flows/f1",
					},
					AgentRef: &DialogflowCXAgentRef{
						External: "projects/p1/locations/l1/agents/a1",
					},
					ResourceID: &resourceID,
				},
			},
			wantErr: true,
		},
		{
			name: "neither flowRef nor agentRef specified returns error",
			obj: &DialogflowCXTransitionRouteGroup{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-trg",
					Namespace: "default",
				},
				Spec: DialogflowCXTransitionRouteGroupSpec{
					ResourceID: &resourceID,
				},
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fakeClient := fake.NewClientBuilder().Build()
			got, err := tt.obj.GetIdentity(context.Background(), fakeClient)
			if (err != nil) != tt.wantErr {
				t.Fatalf("GetIdentity() error = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr {
				gotID, ok := got.(*DialogflowCXTransitionRouteGroupIdentity)
				if !ok {
					t.Fatalf("GetIdentity() returned %T, want *DialogflowCXTransitionRouteGroupIdentity", got)
				}
				if diff := cmp.Diff(tt.want, gotID); diff != "" {
					t.Errorf("GetIdentity() mismatch (-want +got):\n%s", diff)
				}
				if got := gotID.HasIdentitySpecified(); got != tt.wantHasID {
					t.Errorf("HasIdentitySpecified() = %v, want %v", got, tt.wantHasID)
				}
			}
		})
	}
}
