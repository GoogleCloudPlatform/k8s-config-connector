// Copyright 2027 Google LLC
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

package v1beta1

import (
	"context"
	"strings"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/GoogleCloudPlatform/k8s-config-connector/apis/common/projects"
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
)

func TestNewFeedIdentity_ProjectIDAndNumber(t *testing.T) {
	cache := projects.NewProjectCache(nil, time.Hour)
	cache.InsertForTest("my-project", 123456789012)
	cache.InsertForTest("other-project", 999)
	mapper := projects.NewProjectMapper(cache)

	projectRef := func(external string) AssetFeedParent {
		return AssetFeedParent{ProjectRef: &refsv1beta1.ProjectRef{External: external}}
	}
	folderRef := AssetFeedParent{FolderRef: &refsv1beta1.FolderRef{External: "folders/123"}}

	tests := []struct {
		name        string
		parent      AssetFeedParent
		externalRef string
		want        string
		wantErr     string
	}{
		{
			name:   "project ID, not created yet",
			parent: projectRef("my-project"),
			want:   "projects/123456789012/feeds/example",
		},
		{
			name:        "project ID, number in status",
			parent:      projectRef("my-project"),
			externalRef: "projects/123456789012/feeds/example",
			want:        "projects/123456789012/feeds/example",
		},
		{
			name:        "project ID, ID in status",
			parent:      projectRef("my-project"),
			externalRef: "projects/my-project/feeds/example",
			want:        "projects/123456789012/feeds/example",
		},
		{
			name:        "project number, number in status",
			parent:      projectRef("123456789012"),
			externalRef: "projects/123456789012/feeds/example",
			want:        "projects/123456789012/feeds/example",
		},
		{
			name:        "different project",
			parent:      projectRef("other-project"),
			externalRef: "projects/123456789012/feeds/example",
			wantErr:     "spec.projectRef changed",
		},
		{
			name:        "folder",
			parent:      folderRef,
			externalRef: "folders/123/feeds/example",
			want:        "folders/123/feeds/example",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			obj := &AssetFeed{ObjectMeta: metav1.ObjectMeta{Name: "example"}}
			obj.Spec.Parent = tc.parent
			if tc.externalRef != "" {
				obj.Status.ExternalRef = &tc.externalRef
			}
			id, err := NewFeedIdentity(context.Background(), nil, obj, mapper)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("got error %v, want %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got := id.String(); got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}
