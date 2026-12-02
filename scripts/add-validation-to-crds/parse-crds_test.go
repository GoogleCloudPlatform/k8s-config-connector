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

package main

import (
	"testing"

	"github.com/google/go-cmp/cmp"
	apiextensions "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
)

func TestAddValidationToRefs_AccessContextManagerServicePerimeterIdentities(t *testing.T) {
	identityProps := func() *apiextensions.JSONSchemaProps {
		return &apiextensions.JSONSchemaProps{
			Type: "object",
			Properties: map[string]apiextensions.JSONSchemaProps{
				"group":             {Type: "string"},
				"serviceAccountRef": {Type: "object"},
				"user":              {Type: "string"},
			},
		}
	}

	t.Run("sets oneOf for AccessContextManagerServicePerimeter group,serviceAccountRef,user signature", func(t *testing.T) {
		// Arrange
		props := identityProps()
		wantOneOf := []apiextensions.JSONSchemaProps{
			{Required: []string{"serviceAccountRef"}},
			{Required: []string{"group"}},
			{Required: []string{"user"}},
		}

		// Act
		err := addValidationToRefs("AccessContextManagerServicePerimeter", ".spec.spec.ingressPolicies[].ingressFrom.identities[]", props)

		// Assert
		if err != nil {
			t.Fatalf("addValidationToRefs() unexpected error: %v", err)
		}
		if diff := cmp.Diff(wantOneOf, props.OneOf); diff != "" {
			t.Errorf("props.OneOf mismatch (-want +got):\n%s", diff)
		}
		if len(props.AnyOf) != 0 {
			t.Errorf("expected empty props.AnyOf, got %+v", props.AnyOf)
		}
	})

	t.Run("does not affect other kinds with the same property signature", func(t *testing.T) {
		// Arrange
		props := identityProps()

		// Act
		err := addValidationToRefs("SomeOtherKind", ".spec.identities[]", props)

		// Assert
		if err != nil {
			t.Fatalf("addValidationToRefs() unexpected error: %v", err)
		}
		if len(props.OneOf) != 0 {
			t.Errorf("expected empty props.OneOf for unrelated kind, got %+v", props.OneOf)
		}
		if len(props.AnyOf) != 0 {
			t.Errorf("expected empty props.AnyOf for unrelated kind, got %+v", props.AnyOf)
		}
	})

	t.Run("does not set oneOf for unmatched signature on AccessContextManagerServicePerimeter", func(t *testing.T) {
		// Arrange
		props := &apiextensions.JSONSchemaProps{
			Type: "object",
			Properties: map[string]apiextensions.JSONSchemaProps{
				"serviceAccountRef": {Type: "object"},
				"user":              {Type: "string"},
			},
		}

		// Act
		err := addValidationToRefs("AccessContextManagerServicePerimeter", ".spec.spec.ingressPolicies[].ingressFrom.identities[]", props)

		// Assert
		if err != nil {
			t.Fatalf("addValidationToRefs() unexpected error: %v", err)
		}
		if len(props.OneOf) != 0 {
			t.Errorf("expected empty props.OneOf for unmatched signature, got %+v", props.OneOf)
		}
	})
}
