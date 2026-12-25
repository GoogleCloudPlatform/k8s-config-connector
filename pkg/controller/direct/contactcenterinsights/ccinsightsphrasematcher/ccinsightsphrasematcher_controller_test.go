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

package ccinsightsphrasematcher

import (
	"context"
	"testing"

	pb "cloud.google.com/go/contactcenterinsights/apiv1/contactcenterinsightspb"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/contactcenterinsights/v1alpha1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

func TestCCInsightsPhraseMatcher_Export(t *testing.T) {
	ctx := context.Background()

	id := &krm.CCInsightsPhraseMatcherIdentity{
		Project:        "123456789",
		Location:       "us-central1",
		Phrase_matcher: "6492803406424493961",
	}

	actual := &pb.PhraseMatcher{
		Name:        "projects/123456789/locations/us-central1/phraseMatchers/6492803406424493961",
		DisplayName: "Test Phrase Matcher",
		Type:        pb.PhraseMatcher_ANY_OF,
	}

	a := &adapter{
		id:     id,
		actual: actual,
	}

	u, err := a.Export(ctx)
	if err != nil {
		t.Fatalf("Export() failed: %v", err)
	}

	if u == nil {
		t.Fatal("Export() returned nil")
	}

	if got, want := u.GroupVersionKind(), krm.CCInsightsPhraseMatcherGVK; got != want {
		t.Errorf("GroupVersionKind() = %v, want %v", got, want)
	}

	projectRef, found, err := unstructured.NestedString(u.Object, "spec", "projectRef", "external")
	if err != nil || !found {
		t.Fatalf("spec.projectRef.external not found: found=%v, err=%v", found, err)
	}
	if projectRef != "123456789" {
		t.Errorf("spec.projectRef.external = %q, want %q", projectRef, "123456789")
	}

	location, found, err := unstructured.NestedString(u.Object, "spec", "location")
	if err != nil || !found {
		t.Fatalf("spec.location not found: found=%v, err=%v", found, err)
	}
	if location != "us-central1" {
		t.Errorf("spec.location = %q, want %q", location, "us-central1")
	}
}

func TestCCInsightsPhraseMatcher_Find_UpdatesIdentity(t *testing.T) {
	// Simulate acquire scenario where id starts with project ID and server-assigned ID,
	// and actual.Name contains canonical project number.
	id := &krm.CCInsightsPhraseMatcherIdentity{
		Project:        "my-project-id",
		Location:       "us-central1",
		Phrase_matcher: "6492803406424493961",
	}

	actualName := "projects/123456789012/locations/us-central1/phraseMatchers/6492803406424493961"
	if err := id.FromExternal(actualName); err != nil {
		t.Fatalf("FromExternal() failed: %v", err)
	}

	if got, want := id.String(), actualName; got != want {
		t.Errorf("id.String() = %q, want %q", got, want)
	}
	if got, want := id.Project, "123456789012"; got != want {
		t.Errorf("id.Project = %q, want %q", got, want)
	}
	if got, want := id.Phrase_matcher, "6492803406424493961"; got != want {
		t.Errorf("id.Phrase_matcher = %q, want %q", got, want)
	}
}
