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

package e2e

import (
	"testing"

	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/test"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/test/resourcefixture"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

func TestFixtureNameTier(t *testing.T) {
	tests := []struct {
		name     string
		fixture  string
		kind     string
		wantTier int
	}{
		{
			name:     "exact name match",
			fixture:  "storagebucket",
			kind:     "StorageBucket",
			wantTier: 1,
		},
		{
			name:     "case insensitive match",
			fixture:  "StorageBucket",
			kind:     "StorageBucket",
			wantTier: 1,
		},
		{
			name:     "contains basic",
			fixture:  "storagebucket-basic",
			kind:     "StorageBucket",
			wantTier: 2,
		},
		{
			name:     "contains minimal",
			fixture:  "storagebucket-minimal",
			kind:     "StorageBucket",
			wantTier: 3,
		},
		{
			name:     "other name",
			fixture:  "storagebucket-advanced-features",
			kind:     "StorageBucket",
			wantTier: 4,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := fixtureNameTier(tc.fixture, tc.kind)
			if got != tc.wantTier {
				t.Errorf("fixtureNameTier(%q, %q) = %d, want %d", tc.fixture, tc.kind, got, tc.wantTier)
			}
		})
	}
}

func TestCompareAcquireCandidate(t *testing.T) {
	kind := "TestResource"
	gvk := schema.GroupVersionKind{Group: "test.cnrm.cloud.google.com", Version: "v1alpha1", Kind: kind}

	// 1. Fixture with update.yaml wins over one without
	fWithUpdate := resourcefixture.ResourceFixture{
		GVK:     gvk,
		Name:    "testresource-custom",
		Update:  []byte("spec: {}"),
		TestKey: "basic/test/v1alpha1/testresource/testresource-custom",
	}
	fWithoutUpdate := resourcefixture.ResourceFixture{
		GVK:     gvk,
		Name:    "testresource",
		Update:  nil,
		TestKey: "basic/test/v1alpha1/testresource/testresource",
	}
	if !compareAcquireCandidate(fWithUpdate, fWithoutUpdate, kind) {
		t.Errorf("expected fixture with update.yaml to win over fixture without update.yaml")
	}

	// 2. Exact kind name match wins over basic/minimal when both have update.yaml
	fExact := resourcefixture.ResourceFixture{
		GVK:     gvk,
		Name:    "testresource",
		Update:  []byte("spec: {}"),
		TestKey: "basic/test/v1alpha1/testresource/testresource",
	}
	fBasic := resourcefixture.ResourceFixture{
		GVK:     gvk,
		Name:    "testresource-basic",
		Update:  []byte("spec: {}"),
		TestKey: "basic/test/v1alpha1/testresource/testresource-basic",
	}
	if !compareAcquireCandidate(fExact, fBasic, kind) {
		t.Errorf("expected exact kind match to win over basic")
	}

	// 3. Basic wins over minimal when both have update.yaml
	fMinimal := resourcefixture.ResourceFixture{
		GVK:     gvk,
		Name:    "testresource-minimal",
		Update:  []byte("spec: {}"),
		TestKey: "basic/test/v1alpha1/testresource/testresource-minimal",
	}
	if !compareAcquireCandidate(fBasic, fMinimal, kind) {
		t.Errorf("expected basic to win over minimal")
	}

	// 4. Shorter name wins among same tier
	fShort := resourcefixture.ResourceFixture{
		GVK:     gvk,
		Name:    "testresource-basic",
		Update:  []byte("spec: {}"),
		TestKey: "basic/test/v1alpha1/testresource/testresource-basic",
	}
	fLonger := resourcefixture.ResourceFixture{
		GVK:     gvk,
		Name:    "testresource-basic-full",
		Update:  []byte("spec: {}"),
		TestKey: "basic/test/v1alpha1/testresource/testresource-basic-full",
	}
	if !compareAcquireCandidate(fShort, fLonger, kind) {
		t.Errorf("expected shorter name to win")
	}
}

func TestSelectAcquireFixtures(t *testing.T) {
	gvk1 := schema.GroupVersionKind{Group: "test.cnrm.cloud.google.com", Version: "v1alpha1", Kind: "Kind1"}
	gvk2 := schema.GroupVersionKind{Group: "test.cnrm.cloud.google.com", Version: "v1alpha1", Kind: "Kind2"}

	fixtures := []resourcefixture.ResourceFixture{
		{
			GVK:     gvk1,
			Name:    "kind1-other",
			Type:    resourcefixture.Basic,
			TestKey: "basic/test/v1alpha1/kind1/kind1-other",
		},
		{
			GVK:     gvk1,
			Name:    "kind1-basic",
			Type:    resourcefixture.Basic,
			TestKey: "basic/test/v1alpha1/kind1/kind1-basic",
			Update:  []byte("spec: {}"),
		},
		{
			GVK:     gvk2,
			Name:    "kind2",
			Type:    resourcefixture.Basic,
			TestKey: "basic/test/v1alpha1/kind2/kind2",
		},
		// Non-basic fixture should be ignored
		{
			GVK:     gvk2,
			Name:    "kind2-ignored",
			Type:    resourcefixture.TestType("containerannotations"),
			TestKey: "containerannotations/kind2",
		},
	}

	selected := selectAcquireFixtures(fixtures)
	if len(selected) != 2 {
		t.Fatalf("expected 2 selected fixtures, got %d", len(selected))
	}

	if selected[0].Name != "kind1-basic" {
		t.Errorf("expected Kind1 selected fixture to be kind1-basic, got %s", selected[0].Name)
	}
	if selected[1].Name != "kind2" {
		t.Errorf("expected Kind2 selected fixture to be kind2, got %s", selected[1].Name)
	}
}

func TestIsCreateRequest(t *testing.T) {
	tests := []struct {
		name       string
		event      *test.LogEntry
		wantCreate bool
	}{
		{
			name: "GET request is not create",
			event: &test.LogEntry{
				Request: test.Request{
					Method: "GET",
					URL:    "https://compute.googleapis.com/compute/v1/projects/p/zones/z/instances/i",
				},
			},
			wantCreate: false,
		},
		{
			name: "POST to collection URL is create",
			event: &test.LogEntry{
				Request: test.Request{
					Method: "POST",
					URL:    "https://compute.googleapis.com/compute/v1/projects/p/zones/z/instances",
				},
			},
			wantCreate: true,
		},
		{
			name: "POST with query params is create",
			event: &test.LogEntry{
				Request: test.Request{
					Method: "POST",
					URL:    "https://apigee.googleapis.com/v1/organizations/org/endpointAttachments?endpointAttachmentId=ea",
				},
			},
			wantCreate: true,
		},
		{
			name: "POST custom verb is not create",
			event: &test.LogEntry{
				Request: test.Request{
					Method: "POST",
					URL:    "https://cloudresourcemanager.googleapis.com/v1/projects/p:setIamPolicy",
				},
			},
			wantCreate: false,
		},
		{
			name: "POST read-only action is not create",
			event: &test.LogEntry{
				Request: test.Request{
					Method: "POST",
					URL:    "https://cloudresourcemanager.googleapis.com/v1/projects/p:getIamPolicy",
				},
			},
			wantCreate: false,
		},
		{
			name: "GRPC Create is create",
			event: &test.LogEntry{
				Request: test.Request{
					Method: "GRPC",
					URL:    "google.cloud.bigquery.v2.DatasetService/CreateDataset",
				},
			},
			wantCreate: true,
		},
		{
			name: "GRPC Get is not create",
			event: &test.LogEntry{
				Request: test.Request{
					Method: "GRPC",
					URL:    "google.cloud.bigquery.v2.DatasetService/GetDataset",
				},
			},
			wantCreate: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := isCreateRequest(tc.event)
			if got != tc.wantCreate {
				t.Errorf("isCreateRequest() = %v, want %v", got, tc.wantCreate)
			}
		})
	}
}

func TestGetAcquireSkipReason(t *testing.T) {
	// Singleton should be skipped
	skip, reason := getAcquireSkipReason("KMSAutokeyConfig")
	if !skip {
		t.Errorf("expected KMSAutokeyConfig to be skipped")
	}
	if reason == "" {
		t.Errorf("expected non-empty skip reason for KMSAutokeyConfig")
	}

	// Normal resource should not be skipped
	skip, _ = getAcquireSkipReason("StorageBucket")
	if skip {
		t.Errorf("expected StorageBucket to not be skipped")
	}
}
