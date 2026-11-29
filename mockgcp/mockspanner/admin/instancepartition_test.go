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

package mockspanner

import (
	"context"
	"strconv"
	"testing"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	pb "github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/generated/mockgcp/spanner/admin/instance/v1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type mockProjectStore struct {
	projectsByID map[string]*projects.ProjectData
}

func (m *mockProjectStore) GetProject(projectName *projects.ProjectName) (*projects.ProjectData, error) {
	return m.GetProjectByIDOrNumber(projectName.OriginalValue)
}

func (m *mockProjectStore) GetProjectByID(projectID string) (*projects.ProjectData, error) {
	if p, ok := m.projectsByID[projectID]; ok {
		return p, nil
	}
	return nil, status.Errorf(codes.NotFound, "project %q not found", projectID)
}

func (m *mockProjectStore) GetProjectByNumber(projectNumberAsString string) (*projects.ProjectData, error) {
	return m.GetProjectByIDOrNumber(projectNumberAsString)
}

func (m *mockProjectStore) GetProjectByIDOrNumber(projectIDOrNumber string) (*projects.ProjectData, error) {
	if p, ok := m.projectsByID[projectIDOrNumber]; ok {
		return p, nil
	}
	if n, err := strconv.ParseInt(projectIDOrNumber, 10, 64); err == nil {
		p := &projects.ProjectData{
			Number: n,
			ID:     projectIDOrNumber,
		}
		return p, nil
	}
	return nil, status.Errorf(codes.NotFound, "project %q not found", projectIDOrNumber)
}

func TestListInstancePartitions(t *testing.T) {
	ctx := context.Background()
	env := &common.MockEnvironment{
		Projects: &mockProjectStore{
			projectsByID: map[string]*projects.ProjectData{
				"test-project": {
					Number: 123456789,
					ID:     "test-project",
				},
			},
		},
	}
	st := storage.NewInMemoryStorage()
	svc := New(env, st)

	parent := "projects/test-project/instances/test-instance"

	// Listing partitions on non-existent instance should return NotFound
	_, err := svc.instanceV1.ListInstancePartitions(ctx, &pb.ListInstancePartitionsRequest{
		Parent: parent,
	})
	if status.Code(err) != codes.NotFound {
		t.Fatalf("expected NotFound, got: %v", err)
	}

	// Create parent instance
	instance := &pb.Instance{
		Name: parent,
	}
	if err := st.Create(ctx, parent, instance); err != nil {
		t.Fatalf("failed to create instance: %v", err)
	}

	// Now listing partitions on existing instance should succeed with empty list
	res, err := svc.instanceV1.ListInstancePartitions(ctx, &pb.ListInstancePartitionsRequest{
		Parent: parent,
	})
	if err != nil {
		t.Fatalf("expected success, got: %v", err)
	}
	if len(res.GetInstancePartitions()) != 0 {
		t.Fatalf("expected 0 partitions, got: %d", len(res.GetInstancePartitions()))
	}
}
