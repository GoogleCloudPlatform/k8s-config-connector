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

package mockdns

import (
	"context"
	"testing"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	pb "github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/generated/google/cloud/dns/v1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type testProjectStore struct {
	project *projects.ProjectData
}

func (p *testProjectStore) GetProject(name *projects.ProjectName) (*projects.ProjectData, error) {
	if name.ProjectID == p.project.ID || name.ProjectNumber == p.project.Number {
		return p.project, nil
	}
	return nil, status.Errorf(codes.NotFound, "project %q not found", name.String())
}

func (p *testProjectStore) GetProjectByID(projectID string) (*projects.ProjectData, error) {
	if projectID == p.project.ID {
		return p.project, nil
	}
	return nil, status.Errorf(codes.NotFound, "project %q not found", projectID)
}

func (p *testProjectStore) GetProjectByNumber(projectNumberAsString string) (*projects.ProjectData, error) {
	return nil, status.Errorf(codes.NotFound, "project number %q not found", projectNumberAsString)
}

func (p *testProjectStore) GetProjectByIDOrNumber(projectIDOrNumber string) (*projects.ProjectData, error) {
	return p.GetProjectByID(projectIDOrNumber)
}

func TestManagedZoneNameServerSet(t *testing.T) {
	ctx := context.Background()
	env := &common.MockEnvironment{
		Projects: &testProjectStore{
			project: &projects.ProjectData{
				ID:     "test-project",
				Number: 1234567890,
			},
		},
	}
	ms := New(env, storage.NewInMemoryStorage()).(*MockService)

	nameServerSet := "test-nameserver-set"
	created, err := ms.managedZonesService.CreateManagedZone(ctx, &pb.CreateManagedZoneRequest{
		Project: PtrTo("test-project"),
		ManagedZone: &pb.ManagedZone{
			Name:          PtrTo("zone-with-nss"),
			DnsName:       PtrTo("example.com."),
			Description:   PtrTo("Managed zone with nameServerSet"),
			NameServerSet: &nameServerSet,
		},
	})
	if err != nil {
		t.Fatalf("CreateManagedZone failed: %v", err)
	}

	if created.GetNameServerSet() != nameServerSet {
		t.Errorf("created.NameServerSet = %q, want %q", created.GetNameServerSet(), nameServerSet)
	}

	got, err := ms.managedZonesService.GetManagedZone(ctx, &pb.GetManagedZoneRequest{
		Project: PtrTo("test-project"),
		Name:    PtrTo("zone-with-nss"),
	})
	if err != nil {
		t.Fatalf("GetManagedZone failed: %v", err)
	}

	if got.GetNameServerSet() != nameServerSet {
		t.Errorf("got.NameServerSet = %q, want %q", got.GetNameServerSet(), nameServerSet)
	}

	// Verify patch preserves nameServerSet
	_, err = ms.managedZonesService.PatchManagedZone(ctx, &pb.PatchManagedZoneRequest{
		Project: PtrTo("test-project"),
		Name:    PtrTo("zone-with-nss"),
		ManagedZone: &pb.ManagedZone{
			Description: PtrTo("Updated description"),
		},
	})
	if err != nil {
		t.Fatalf("PatchManagedZone failed: %v", err)
	}

	afterPatch, err := ms.managedZonesService.GetManagedZone(ctx, &pb.GetManagedZoneRequest{
		Project: PtrTo("test-project"),
		Name:    PtrTo("zone-with-nss"),
	})
	if err != nil {
		t.Fatalf("GetManagedZone after patch failed: %v", err)
	}
	if afterPatch.GetNameServerSet() != nameServerSet {
		t.Errorf("afterPatch.NameServerSet = %q, want %q", afterPatch.GetNameServerSet(), nameServerSet)
	}

	// Verify update preserves nameServerSet
	_, err = ms.managedZonesService.UpdateManagedZone(ctx, &pb.UpdateManagedZoneRequest{
		Project: PtrTo("test-project"),
		Name:    PtrTo("zone-with-nss"),
		ManagedZone: &pb.ManagedZone{
			Name:        PtrTo("zone-with-nss"),
			DnsName:     PtrTo("example.com."),
			Description: PtrTo("Updated via PUT"),
		},
	})
	if err != nil {
		t.Fatalf("UpdateManagedZone failed: %v", err)
	}

	afterUpdate, err := ms.managedZonesService.GetManagedZone(ctx, &pb.GetManagedZoneRequest{
		Project: PtrTo("test-project"),
		Name:    PtrTo("zone-with-nss"),
	})
	if err != nil {
		t.Fatalf("GetManagedZone after update failed: %v", err)
	}
	if afterUpdate.GetNameServerSet() != nameServerSet {
		t.Errorf("afterUpdate.NameServerSet = %q, want %q", afterUpdate.GetNameServerSet(), nameServerSet)
	}
}
