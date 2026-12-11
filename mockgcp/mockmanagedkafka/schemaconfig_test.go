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

package mockmanagedkafka

import (
	"context"
	"strconv"
	"testing"

	schemaregistrypb "cloud.google.com/go/managedkafka/schemaregistry/apiv1/schemaregistrypb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type mockProjectStore struct {
	projectsByID     map[string]*projects.ProjectData
	projectsByNumber map[string]*projects.ProjectData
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
	if p, ok := m.projectsByNumber[projectNumberAsString]; ok {
		return p, nil
	}
	return nil, status.Errorf(codes.NotFound, "project %q not found", projectNumberAsString)
}

func (m *mockProjectStore) GetProjectByIDOrNumber(projectIDOrNumber string) (*projects.ProjectData, error) {
	if p, ok := m.projectsByID[projectIDOrNumber]; ok {
		return p, nil
	}
	if p, ok := m.projectsByNumber[projectIDOrNumber]; ok {
		return p, nil
	}
	if n, err := strconv.ParseInt(projectIDOrNumber, 10, 64); err == nil {
		p := &projects.ProjectData{
			Number: n,
			ID:     "project-" + projectIDOrNumber,
		}
		return p, nil
	}
	return nil, status.Errorf(codes.NotFound, "project %q not found", projectIDOrNumber)
}

func setupMockSchemaRegistry(t *testing.T) (*MockService, *managedKafkaSchemaRegistry) {
	store := &mockProjectStore{
		projectsByID: map[string]*projects.ProjectData{
			"test-project": {
				Number: 1234567890,
				ID:     "test-project",
			},
		},
		projectsByNumber: map[string]*projects.ProjectData{
			"1234567890": {
				Number: 1234567890,
				ID:     "test-project",
			},
		},
	}
	env := &common.MockEnvironment{
		Projects: store,
	}
	st := storage.NewInMemoryStorage()
	svc := New(env, st).(*MockService)
	return svc, svc.schemaregistryv1
}

func TestSchemaConfigParentExistenceCheck(t *testing.T) {
	ctx := context.Background()
	_, server := setupMockSchemaRegistry(t)

	configName := "projects/test-project/locations/us-central1/schemaRegistries/nonexistent-registry/config/mysubject"
	parentFQN := "projects/test-project/locations/us-central1/schemaRegistries/nonexistent-registry"
	compat := schemaregistrypb.SchemaConfig_BACKWARD

	// 1. UpdateSchemaConfig should fail with NotFound when parent SchemaRegistry does not exist.
	_, err := server.UpdateSchemaConfig(ctx, &schemaregistrypb.UpdateSchemaConfigRequest{
		Name:          configName,
		Compatibility: &compat,
	})
	if status.Code(err) != codes.NotFound {
		t.Fatalf("expected NotFound error for non-existent parent, got: %v", err)
	}
	expectedMsg := "Resource not found (resource=" + parentFQN + ")."
	if s, ok := status.FromError(err); !ok || s.Message() != expectedMsg {
		t.Fatalf("expected error message %q, got %q", expectedMsg, s.Message())
	}

	// 2. GetSchemaConfig should fail with NotFound when parent SchemaRegistry does not exist.
	_, err = server.GetSchemaConfig(ctx, &schemaregistrypb.GetSchemaConfigRequest{
		Name: configName,
	})
	if status.Code(err) != codes.NotFound {
		t.Fatalf("expected NotFound error for non-existent parent, got: %v", err)
	}
	if s, ok := status.FromError(err); !ok || s.Message() != expectedMsg {
		t.Fatalf("expected error message %q, got %q", expectedMsg, s.Message())
	}

	// 3. DeleteSchemaConfig should fail with NotFound when parent SchemaRegistry does not exist.
	_, err = server.DeleteSchemaConfig(ctx, &schemaregistrypb.DeleteSchemaConfigRequest{
		Name: configName,
	})
	if status.Code(err) != codes.NotFound {
		t.Fatalf("expected NotFound error for non-existent parent, got: %v", err)
	}
	if s, ok := status.FromError(err); !ok || s.Message() != expectedMsg {
		t.Fatalf("expected error message %q, got %q", expectedMsg, s.Message())
	}

	// 4. Create parent SchemaRegistry.
	_, err = server.CreateSchemaRegistry(ctx, &schemaregistrypb.CreateSchemaRegistryRequest{
		Parent:           "projects/test-project/locations/us-central1",
		SchemaRegistryId: "nonexistent-registry",
		SchemaRegistry:   &schemaregistrypb.SchemaRegistry{},
	})
	if err != nil {
		t.Fatalf("failed to create SchemaRegistry: %v", err)
	}

	// 5. GetSchemaConfig now returns NotFound indicating subject config not found.
	_, err = server.GetSchemaConfig(ctx, &schemaregistrypb.GetSchemaConfigRequest{
		Name: configName,
	})
	if status.Code(err) != codes.NotFound {
		t.Fatalf("expected NotFound error for missing subject config, got: %v", err)
	}
	expectedSubjectMsg := "No subject-level config found for subject: " + configName
	if s, ok := status.FromError(err); !ok || s.Message() != expectedSubjectMsg {
		t.Fatalf("expected error message %q, got %q", expectedSubjectMsg, s.Message())
	}

	// 6. UpdateSchemaConfig succeeds now that parent exists.
	created, err := server.UpdateSchemaConfig(ctx, &schemaregistrypb.UpdateSchemaConfigRequest{
		Name:          configName,
		Compatibility: &compat,
	})
	if err != nil {
		t.Fatalf("UpdateSchemaConfig failed: %v", err)
	}
	if created.GetCompatibility() != schemaregistrypb.SchemaConfig_BACKWARD {
		t.Fatalf("expected compatibility BACKWARD, got %v", created.GetCompatibility())
	}

	// 7. GetSchemaConfig retrieves the config.
	got, err := server.GetSchemaConfig(ctx, &schemaregistrypb.GetSchemaConfigRequest{
		Name: configName,
	})
	if err != nil {
		t.Fatalf("GetSchemaConfig failed: %v", err)
	}
	if got.GetCompatibility() != schemaregistrypb.SchemaConfig_BACKWARD {
		t.Fatalf("expected compatibility BACKWARD, got %v", got.GetCompatibility())
	}

	// 8. DeleteSchemaConfig deletes the config.
	deleted, err := server.DeleteSchemaConfig(ctx, &schemaregistrypb.DeleteSchemaConfigRequest{
		Name: configName,
	})
	if err != nil {
		t.Fatalf("DeleteSchemaConfig failed: %v", err)
	}
	if deleted.GetCompatibility() != schemaregistrypb.SchemaConfig_BACKWARD {
		t.Fatalf("expected compatibility BACKWARD, got %v", deleted.GetCompatibility())
	}

	// 9. GetSchemaConfig returns NotFound after deletion.
	_, err = server.GetSchemaConfig(ctx, &schemaregistrypb.GetSchemaConfigRequest{
		Name: configName,
	})
	if status.Code(err) != codes.NotFound {
		t.Fatalf("expected NotFound after deletion, got: %v", err)
	}
}
