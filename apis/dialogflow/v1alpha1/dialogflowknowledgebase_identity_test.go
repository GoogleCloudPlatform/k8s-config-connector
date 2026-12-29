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

	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/google/go-cmp/cmp"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func TestDialogflowKnowledgeBaseIdentity_FromExternal(t *testing.T) {
	tests := []struct {
		name    string
		ref     string
		wantErr bool
		want    *DialogflowKnowledgeBaseIdentity
	}{
		{
			name: "valid regional reference",
			ref:  "projects/my-project/locations/us-central1/knowledgeBases/my-kb",
			want: &DialogflowKnowledgeBaseIdentity{
				Project:        "my-project",
				Location:       "us-central1",
				Knowledge_base: "my-kb",
			},
		},
		{
			name: "valid global reference",
			ref:  "projects/my-project/knowledgeBases/my-kb",
			want: &DialogflowKnowledgeBaseIdentity{
				Project:        "my-project",
				Location:       "",
				Knowledge_base: "my-kb",
			},
		},
		{
			name:    "invalid reference format",
			ref:     "invalid/format",
			wantErr: true,
		},
		{
			name: "full regional url",
			ref:  "https://dialogflow.googleapis.com/projects/my-project/locations/us-central1/knowledgeBases/my-kb",
			want: &DialogflowKnowledgeBaseIdentity{
				Project:        "my-project",
				Location:       "us-central1",
				Knowledge_base: "my-kb",
			},
		},
		{
			name: "full global url",
			ref:  "https://dialogflow.googleapis.com/projects/my-project/knowledgeBases/my-kb",
			want: &DialogflowKnowledgeBaseIdentity{
				Project:        "my-project",
				Location:       "",
				Knowledge_base: "my-kb",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			i := &DialogflowKnowledgeBaseIdentity{}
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

func TestDialogflowKnowledgeBase_GetIdentity(t *testing.T) {
	ctx := context.Background()

	tests := []struct {
		name        string
		obj         *DialogflowKnowledgeBase
		wantID      *DialogflowKnowledgeBaseIdentity
		wantErr     bool
		errContains string
	}{
		{
			name: "spec identity without resourceID (server-generated ID before create)",
			obj: &DialogflowKnowledgeBase{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-kb",
					Namespace: "default",
					Annotations: map[string]string{
						"cnrm.cloud.google.com/project-id": "my-project",
					},
				},
				Spec: DialogflowKnowledgeBaseSpec{
					Location: direct.PtrTo("global"),
				},
			},
			wantID: &DialogflowKnowledgeBaseIdentity{
				Project:        "my-project",
				Location:       "global",
				Knowledge_base: "",
			},
		},
		{
			name: "spec identity without resourceID, status has server-generated ID",
			obj: &DialogflowKnowledgeBase{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-kb",
					Namespace: "default",
					Annotations: map[string]string{
						"cnrm.cloud.google.com/project-id": "my-project",
					},
				},
				Spec: DialogflowKnowledgeBaseSpec{
					Location: direct.PtrTo("global"),
				},
				Status: DialogflowKnowledgeBaseStatus{
					ExternalRef: direct.PtrTo("projects/my-project/locations/global/knowledgeBases/server-gen-123"),
				},
			},
			wantID: &DialogflowKnowledgeBaseIdentity{
				Project:        "my-project",
				Location:       "global",
				Knowledge_base: "server-gen-123",
			},
		},
		{
			name: "spec identity with resourceID, matches status",
			obj: &DialogflowKnowledgeBase{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-kb",
					Namespace: "default",
					Annotations: map[string]string{
						"cnrm.cloud.google.com/project-id": "my-project",
					},
				},
				Spec: DialogflowKnowledgeBaseSpec{
					Location:   direct.PtrTo("global"),
					ResourceID: direct.PtrTo("my-id"),
				},
				Status: DialogflowKnowledgeBaseStatus{
					ExternalRef: direct.PtrTo("projects/my-project/locations/global/knowledgeBases/my-id"),
				},
			},
			wantID: &DialogflowKnowledgeBaseIdentity{
				Project:        "my-project",
				Location:       "global",
				Knowledge_base: "my-id",
			},
		},
		{
			name: "spec identity with resourceID, mismatches status",
			obj: &DialogflowKnowledgeBase{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-kb",
					Namespace: "default",
					Annotations: map[string]string{
						"cnrm.cloud.google.com/project-id": "my-project",
					},
				},
				Spec: DialogflowKnowledgeBaseSpec{
					Location:   direct.PtrTo("global"),
					ResourceID: direct.PtrTo("new-id"),
				},
				Status: DialogflowKnowledgeBaseStatus{
					ExternalRef: direct.PtrTo("projects/my-project/locations/global/knowledgeBases/old-id"),
				},
			},
			wantErr:     true,
			errContains: "cannot change DialogflowKnowledgeBase identity",
		},
		{
			name: "status parent project mismatches spec parent project",
			obj: &DialogflowKnowledgeBase{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-kb",
					Namespace: "default",
					Annotations: map[string]string{
						"cnrm.cloud.google.com/project-id": "my-project-2",
					},
				},
				Spec: DialogflowKnowledgeBaseSpec{
					Location: direct.PtrTo("global"),
				},
				Status: DialogflowKnowledgeBaseStatus{
					ExternalRef: direct.PtrTo("projects/my-project-1/locations/global/knowledgeBases/server-gen-123"),
				},
			},
			wantErr:     true,
			errContains: "cannot change DialogflowKnowledgeBase parent",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			id, err := tc.obj.GetIdentity(ctx, nil)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got nil")
				}
				if tc.errContains != "" && !strings.Contains(err.Error(), tc.errContains) {
					t.Fatalf("expected error to contain %q, got %q", tc.errContains, err.Error())
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			gotID := id.(*DialogflowKnowledgeBaseIdentity)
			if *gotID != *tc.wantID {
				t.Fatalf("expected identity %+v, got %+v", tc.wantID, gotID)
			}
		})
	}
}
