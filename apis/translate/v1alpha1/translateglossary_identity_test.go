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
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestTranslateGlossaryIdentity_Conformance(t *testing.T) {
	identity.AssertConformance(t, identity.ConformanceCase[TranslateGlossaryIdentity]{
		SampleExternal: "projects/my-project/locations/us-central1/glossaries/my-glossary",
		WantHost:       "translate.googleapis.com",
		WantParent:     "projects/my-project/locations/us-central1",
		WantIdentity: &TranslateGlossaryIdentity{
			Project:  "my-project",
			Location: "us-central1",
			Glossary: "my-glossary",
		},
		Ref: &TranslateGlossaryRef{},
	})
}

func TestTranslateGlossary_GetIdentity(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := AddToScheme(scheme); err != nil {
		t.Fatalf("AddToScheme failed: %v", err)
	}
	client := fake.NewClientBuilder().WithScheme(scheme).Build()
	ctx := context.Background()

	t.Run("defaults to metadata.name when resourceID is not set", func(t *testing.T) {
		obj := &TranslateGlossary{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "test-glossary",
				Namespace: "test-ns",
			},
			Spec: TranslateGlossarySpec{
				ProjectAndLocationRef: &parent.ProjectAndLocationRef{
					ProjectRef: &refsv1beta1.ProjectRef{
						External: "test-project",
					},
					Location: "us-central1",
				},
			},
		}

		id, err := obj.GetIdentity(ctx, client)
		if err != nil {
			t.Fatalf("GetIdentity failed: %v", err)
		}

		glossaryID, ok := id.(*TranslateGlossaryIdentity)
		if !ok {
			t.Fatalf("expected *TranslateGlossaryIdentity, got %T", id)
		}
		if glossaryID.Glossary != "test-glossary" {
			t.Errorf("expected Glossary=%q, got %q", "test-glossary", glossaryID.Glossary)
		}
		expectedString := "projects/test-project/locations/us-central1/glossaries/test-glossary"
		if glossaryID.String() != expectedString {
			t.Errorf("expected String()=%q, got %q", expectedString, glossaryID.String())
		}
	})

	t.Run("uses spec.resourceID when provided", func(t *testing.T) {
		customID := "custom-glossary"
		obj := &TranslateGlossary{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "test-glossary",
				Namespace: "test-ns",
			},
			Spec: TranslateGlossarySpec{
				ProjectAndLocationRef: &parent.ProjectAndLocationRef{
					ProjectRef: &refsv1beta1.ProjectRef{
						External: "test-project",
					},
					Location: "us-central1",
				},
				ResourceID: &customID,
			},
		}

		id, err := obj.GetIdentity(ctx, client)
		if err != nil {
			t.Fatalf("GetIdentity failed: %v", err)
		}

		glossaryID, ok := id.(*TranslateGlossaryIdentity)
		if !ok {
			t.Fatalf("expected *TranslateGlossaryIdentity, got %T", id)
		}
		if glossaryID.Glossary != "custom-glossary" {
			t.Errorf("expected Glossary=%q, got %q", "custom-glossary", glossaryID.Glossary)
		}
	})

	t.Run("matches status.externalRef", func(t *testing.T) {
		externalRef := "projects/test-project/locations/us-central1/glossaries/test-glossary"
		obj := &TranslateGlossary{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "test-glossary",
				Namespace: "test-ns",
			},
			Spec: TranslateGlossarySpec{
				ProjectAndLocationRef: &parent.ProjectAndLocationRef{
					ProjectRef: &refsv1beta1.ProjectRef{
						External: "test-project",
					},
					Location: "us-central1",
				},
			},
			Status: TranslateGlossaryStatus{
				ExternalRef: &externalRef,
			},
		}

		id, err := obj.GetIdentity(ctx, client)
		if err != nil {
			t.Fatalf("GetIdentity failed: %v", err)
		}
		if id.String() != externalRef {
			t.Errorf("expected %q, got %q", externalRef, id.String())
		}
	})

	t.Run("fails when status.externalRef conflicts with spec", func(t *testing.T) {
		externalRef := "//translate.googleapis.com/projects/test-project/locations/us-central1/glossaries/other-glossary"
		obj := &TranslateGlossary{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "test-glossary",
				Namespace: "test-ns",
			},
			Spec: TranslateGlossarySpec{
				ProjectAndLocationRef: &parent.ProjectAndLocationRef{
					ProjectRef: &refsv1beta1.ProjectRef{
						External: "test-project",
					},
					Location: "us-central1",
				},
			},
			Status: TranslateGlossaryStatus{
				ExternalRef: &externalRef,
			},
		}

		_, err := obj.GetIdentity(ctx, client)
		if err == nil {
			t.Fatalf("expected error on conflicting externalRef, got nil")
		}
	})
}
