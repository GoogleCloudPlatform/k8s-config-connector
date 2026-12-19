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

package apihub

import (
	"context"
	"testing"

	pb "cloud.google.com/go/apihub/apiv1/apihubpb"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/apihub/v1alpha1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

func TestAPIHubStyleGuideAdapter_Export(t *testing.T) {
	ctx := context.Background()

	id := &krm.APIHubStyleGuideIdentity{
		Project:  "test-project",
		Location: "us-central1",
		Plugin:   "test-plugin",
	}

	actual := &pb.StyleGuide{
		Name:   "projects/test-project/locations/us-central1/plugins/test-plugin/styleGuide",
		Linter: pb.Linter_SPECTRAL,
	}

	adapter := &StyleGuideAdapter{
		id:     id,
		actual: actual,
	}

	u, err := adapter.Export(ctx)
	if err != nil {
		t.Fatalf("Export failed: %v", err)
	}

	if u == nil {
		t.Fatal("Export returned nil unstructured object")
	}

	if got, want := u.GroupVersionKind(), krm.APIHubStyleGuideGVK; got != want {
		t.Errorf("GroupVersionKind() = %v, want %v", got, want)
	}

	parentRef, found, err := unstructured.NestedMap(u.Object, "spec", "parentRef")
	if err != nil {
		t.Fatalf("NestedMap spec.parentRef failed: %v", err)
	}
	if !found {
		t.Fatalf("spec.parentRef not found in exported object: %v", u.Object)
	}
	if got, want := parentRef["external"], "projects/test-project/locations/us-central1/plugins/test-plugin"; got != want {
		t.Errorf("spec.parentRef.external = %v, want %v", got, want)
	}
}
