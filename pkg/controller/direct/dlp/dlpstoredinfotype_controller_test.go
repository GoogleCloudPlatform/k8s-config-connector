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

package dlp

import (
	"context"
	"strings"
	"testing"

	pb "cloud.google.com/go/dlp/apiv2/dlppb"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/dlp/v1beta1"
)

func TestStoredInfoTypeAdapter_Export_Project(t *testing.T) {
	id := &krm.DLPStoredInfoTypeIdentity{
		Project:        "my-project",
		Location:       "us-west2",
		StoredInfoType: "1234567890",
	}
	actual := &pb.StoredInfoType{
		Name: "projects/my-project/locations/us-west2/storedInfoTypes/1234567890",
		CurrentVersion: &pb.StoredInfoTypeVersion{
			Config: &pb.StoredInfoTypeConfig{
				DisplayName: "Custom Info Type",
				Description: "Sample description",
			},
		},
	}
	adapter := &dlpStoredInfoTypeAdapter{
		id:     id,
		actual: actual,
	}

	u, err := adapter.Export(context.Background())
	if err != nil {
		t.Fatalf("Export() failed: %v", err)
	}

	if got, want := u.GetName(), "1234567890"; got != want {
		t.Errorf("u.GetName() = %q, want %q (must use resource ID, not full resource name)", got, want)
	}
	if got, want := u.GroupVersionKind(), krm.DLPStoredInfoTypeGVK; got != want {
		t.Errorf("u.GroupVersionKind() = %v, want %v", got, want)
	}

	specMap, ok := u.Object["spec"].(map[string]interface{})
	if !ok {
		t.Fatalf("expected spec map in unstructured object, got: %v", u.Object["spec"])
	}
	if got, want := specMap["displayName"], "Custom Info Type"; got != want {
		t.Errorf("spec.displayName = %v, want %v", got, want)
	}
	if got, want := specMap["description"], "Sample description"; got != want {
		t.Errorf("spec.description = %v, want %v", got, want)
	}
	if got, want := specMap["location"], "us-west2"; got != want {
		t.Errorf("spec.location = %v, want %v", got, want)
	}

	projectRefMap, ok := specMap["projectRef"].(map[string]interface{})
	if !ok {
		t.Fatalf("expected projectRef map in spec, got: %v", specMap["projectRef"])
	}
	if got, want := projectRefMap["external"], "my-project"; got != want {
		t.Errorf("spec.projectRef.external = %v, want %v", got, want)
	}
	if specMap["organizationRef"] != nil {
		t.Errorf("spec.organizationRef should be nil for project-scoped resource, got: %v", specMap["organizationRef"])
	}
}

func TestStoredInfoTypeAdapter_Export_Organization(t *testing.T) {
	id := &krm.DLPStoredInfoTypeIdentity{
		Organization:   "11223344",
		Location:       "global",
		StoredInfoType: "my-org-info-type",
	}
	actual := &pb.StoredInfoType{
		Name: "organizations/11223344/locations/global/storedInfoTypes/my-org-info-type",
		CurrentVersion: &pb.StoredInfoTypeVersion{
			Config: &pb.StoredInfoTypeConfig{
				DisplayName: "Org Stored Info Type",
			},
		},
	}
	adapter := &dlpStoredInfoTypeAdapter{
		id:     id,
		actual: actual,
	}

	u, err := adapter.Export(context.Background())
	if err != nil {
		t.Fatalf("Export() failed: %v", err)
	}

	if got, want := u.GetName(), "my-org-info-type"; got != want {
		t.Errorf("u.GetName() = %q, want %q", got, want)
	}
	specMap, ok := u.Object["spec"].(map[string]interface{})
	if !ok {
		t.Fatalf("expected spec map in unstructured object, got: %v", u.Object["spec"])
	}
	if got, want := specMap["location"], "global"; got != want {
		t.Errorf("spec.location = %v, want %v", got, want)
	}

	orgRefMap, ok := specMap["organizationRef"].(map[string]interface{})
	if !ok {
		t.Fatalf("expected organizationRef map in spec, got: %v", specMap["organizationRef"])
	}
	if got, want := orgRefMap["external"], "11223344"; got != want {
		t.Errorf("spec.organizationRef.external = %v, want %v", got, want)
	}
	if specMap["projectRef"] != nil {
		t.Errorf("spec.projectRef should be nil for organization-scoped resource, got: %v", specMap["projectRef"])
	}
}

func TestStoredInfoTypeAdapter_Export_UncalledFind(t *testing.T) {
	id := &krm.DLPStoredInfoTypeIdentity{
		Project:        "my-project",
		Location:       "us-west2",
		StoredInfoType: "1234567890",
	}
	adapter := &dlpStoredInfoTypeAdapter{
		id: id,
	}

	u, err := adapter.Export(context.Background())
	if err == nil {
		t.Fatalf("expected error when Find() was not called, got u=%v", u)
	}
	if !strings.Contains(err.Error(), "Find() not called") {
		t.Errorf("expected error message to contain 'Find() not called', got %v", err)
	}
}
