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

package artifactregistry

import (
	"context"
	"testing"

	artifactregistrypb "cloud.google.com/go/artifactregistry/apiv1/artifactregistrypb"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/artifactregistry/v1alpha1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

func TestAttachmentAdapter_Export(t *testing.T) {
	ctx := context.Background()

	adapter := &AttachmentAdapter{
		id: &krm.ArtifactRegistryAttachmentIdentity{
			Project:    "test-project",
			Location:   "us-central1",
			Repository: "test-repo",
			Attachment: "test-attachment",
		},
		actual: &artifactregistrypb.Attachment{
			Name:   "projects/test-project/locations/us-central1/repositories/test-repo/attachments/test-attachment",
			Target: "projects/test-project/locations/us-central1/repositories/test-repo/packages/pkg1",
			Type:   "application/vnd.spdx+json",
			Files: []string{
				"projects/test-project/locations/us-central1/repositories/test-repo/files/sha:12345",
			},
		},
	}

	u, err := adapter.Export(ctx)
	if err != nil {
		t.Fatalf("Export() failed: %v", err)
	}

	if got, want := u.GetName(), "test-attachment"; got != want {
		t.Errorf("u.GetName() = %q, want %q", got, want)
	}
	if got, want := u.GetKind(), "ArtifactRegistryAttachment"; got != want {
		t.Errorf("u.GetKind() = %q, want %q", got, want)
	}

	parentRefExternal, found, err := unstructured.NestedString(u.Object, "spec", "parentRef", "external")
	if err != nil || !found {
		t.Fatalf("spec.parentRef.external not found: %v", err)
	}
	if got, want := parentRefExternal, "projects/test-project/locations/us-central1/repositories/test-repo"; got != want {
		t.Errorf("spec.parentRef.external = %q, want %q", got, want)
	}
}
