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

package servicemanagement

import (
	"context"
	"testing"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/servicemanagement/v1alpha1"
	serviceconfig "google.golang.org/genproto/googleapis/api/serviceconfig"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

func TestServiceAdapter_Export(t *testing.T) {
	ctx := context.Background()

	t.Run("Find not called", func(t *testing.T) {
		adapter := &ServiceAdapter{
			id: &krm.ServiceManagementServiceIdentity{
				Service: "foo.endpoints.project.cloud.goog",
				Config:  "2026-12-12r0",
			},
			actual: nil,
		}
		if _, err := adapter.Export(ctx); err == nil {
			t.Fatalf("expected error when actual is nil, got nil")
		}
	})

	t.Run("Success populates parentRef and metadata", func(t *testing.T) {
		id := &krm.ServiceManagementServiceIdentity{
			Service: "foo.endpoints.project.cloud.goog",
			Config:  "2026-12-12r0",
		}
		actual := &serviceconfig.Service{
			Name:  "foo.endpoints.project.cloud.goog",
			Id:    "2026-12-12r0",
			Title: "Test Service",
		}
		adapter := &ServiceAdapter{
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

		if got, want := u.GroupVersionKind(), krm.ServiceManagementServiceGVK; got != want {
			t.Errorf("GroupVersionKind() = %v, want %v", got, want)
		}
		if got, want := u.GetName(), id.Config; got != want {
			t.Errorf("GetName() = %v, want %v", got, want)
		}

		parentRef, found, err := unstructured.NestedString(u.Object, "spec", "parentRef", "external")
		if err != nil {
			t.Fatalf("failed to retrieve spec.parentRef.external: %v", err)
		}
		if !found {
			t.Fatal("spec.parentRef.external not found in exported object")
		}
		if got, want := parentRef, id.ParentString(); got != want {
			t.Errorf("spec.parentRef.external = %v, want %v", got, want)
		}

		title, found, err := unstructured.NestedString(u.Object, "spec", "title")
		if err != nil {
			t.Fatalf("failed to retrieve spec.title: %v", err)
		}
		if !found || title != "Test Service" {
			t.Errorf("spec.title = %v, want %q", title, "Test Service")
		}
	})
}
