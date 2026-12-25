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

	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/utils/ptr"
)

func TestAppEngineApplicationIdentity_SpecResourceID(t *testing.T) {
	ctx := context.Background()
	obj := &AppEngineApplication{
		ObjectMeta: metav1.ObjectMeta{
			Name: "test-app",
		},
		Spec: AppEngineApplicationSpec{
			ResourceID: ptr.To("my-custom-app"),
			ProjectRef: &refsv1beta1.ProjectRef{
				External: "my-project",
			},
		},
	}

	id, err := getIdentityFromAppEngineApplicationSpec(ctx, nil, obj)
	if err != nil {
		t.Fatalf("unexpected error resolving identity: %v", err)
	}
	if id.App != "my-custom-app" {
		t.Errorf("got app %q, want %q", id.App, "my-custom-app")
	}
}

func TestAppEngineApplicationIdentity_SpecProjectRefFallback(t *testing.T) {
	ctx := context.Background()
	obj := &AppEngineApplication{
		ObjectMeta: metav1.ObjectMeta{
			Name: "test-app",
		},
		Spec: AppEngineApplicationSpec{
			ProjectRef: &refsv1beta1.ProjectRef{
				External: "my-project",
			},
		},
	}

	id, err := getIdentityFromAppEngineApplicationSpec(ctx, nil, obj)
	if err != nil {
		t.Fatalf("unexpected error resolving identity: %v", err)
	}
	if id.App != "my-project" {
		t.Errorf("got app %q, want %q", id.App, "my-project")
	}
}

func TestAppEngineApplicationIdentity_NameFallback(t *testing.T) {
	ctx := context.Background()
	obj := &AppEngineApplication{
		ObjectMeta: metav1.ObjectMeta{
			Name: "fallback-project",
		},
	}

	id, err := getIdentityFromAppEngineApplicationSpec(ctx, nil, obj)
	if err != nil {
		t.Fatalf("unexpected error resolving identity: %v", err)
	}
	if id.App != "fallback-project" {
		t.Errorf("got app %q, want %q", id.App, "fallback-project")
	}
}
