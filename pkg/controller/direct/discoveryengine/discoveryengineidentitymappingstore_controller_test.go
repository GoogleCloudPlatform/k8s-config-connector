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

package discoveryengine

import (
	"context"
	"testing"

	discoveryenginepb "cloud.google.com/go/discoveryengine/apiv1/discoveryenginepb"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/discoveryengine/v1alpha1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

func TestIdentityMappingStore_Export(t *testing.T) {
	ctx := context.Background()

	id := &krm.DiscoveryEngineIdentityMappingStoreIdentity{
		Project:              "test-project",
		Location:             "global",
		IdentityMappingStore: "test-store",
	}

	actual := &discoveryenginepb.IdentityMappingStore{
		Name: "projects/test-project/locations/global/identityMappingStores/test-store",
	}

	adapter := &IdentityMappingStoreAdapter{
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

	if got, want := u.GroupVersionKind(), krm.DiscoveryEngineIdentityMappingStoreGVK; got != want {
		t.Errorf("GroupVersionKind() = %v, want %v", got, want)
	}

	if got, want := u.GetName(), "test-store"; got != want {
		t.Errorf("GetName() = %v, want %v", got, want)
	}

	projectRefExternal, found, err := unstructured.NestedString(u.Object, "spec", "projectRef", "external")
	if err != nil || !found {
		t.Fatalf("spec.projectRef.external not found or error: %v", err)
	}
	if got, want := projectRefExternal, "test-project"; got != want {
		t.Errorf("spec.projectRef.external = %q, want %q", got, want)
	}

	location, found, err := unstructured.NestedString(u.Object, "spec", "location")
	if err != nil || !found {
		t.Fatalf("spec.location not found or error: %v", err)
	}
	if got, want := location, "global"; got != want {
		t.Errorf("spec.location = %q, want %q", got, want)
	}
}
