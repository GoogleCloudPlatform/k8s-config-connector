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

package dialogflow

import (
	"context"
	"testing"

	dialogflowpb "cloud.google.com/go/dialogflow/apiv2/dialogflowpb"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/dialogflow/v1alpha1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

func TestEntityTypeAdapter_Export(t *testing.T) {
	ctx := context.Background()

	adapter := &EntityTypeAdapter{
		id: &krm.DialogflowEntityTypeIdentity{
			Project:    "my-project",
			EntityType: "01234567-89ab-cdef-0123-456789abcdef",
		},
		actual: &dialogflowpb.EntityType{
			Name:        "projects/my-project/agent/entityTypes/01234567-89ab-cdef-0123-456789abcdef",
			DisplayName: "my-entity-type",
			Kind:        dialogflowpb.EntityType_KIND_MAP,
		},
	}

	u, err := adapter.Export(ctx)
	if err != nil {
		t.Fatalf("Export() returned unexpected error: %v", err)
	}

	if got, want := u.GetName(), "01234567-89ab-cdef-0123-456789abcdef"; got != want {
		t.Errorf("u.GetName() = %q, want %q", got, want)
	}

	if got, want := u.GetKind(), "DialogflowEntityType"; got != want {
		t.Errorf("u.GetKind() = %q, want %q", got, want)
	}

	projectRefExternal, found, err := unstructured.NestedString(u.Object, "spec", "projectRef", "external")
	if err != nil || !found {
		t.Fatalf("spec.projectRef.external not found: %v", err)
	}
	if got, want := projectRefExternal, "my-project"; got != want {
		t.Errorf("spec.projectRef.external = %q, want %q", got, want)
	}

	displayName, found, err := unstructured.NestedString(u.Object, "spec", "displayName")
	if err != nil || !found {
		t.Fatalf("spec.displayName not found: %v", err)
	}
	if got, want := displayName, "my-entity-type"; got != want {
		t.Errorf("spec.displayName = %q, want %q", got, want)
	}

	kind, found, err := unstructured.NestedString(u.Object, "spec", "kind")
	if err != nil || !found {
		t.Fatalf("spec.kind not found: %v", err)
	}
	if got, want := kind, "KIND_MAP"; got != want {
		t.Errorf("spec.kind = %q, want %q", got, want)
	}
}
