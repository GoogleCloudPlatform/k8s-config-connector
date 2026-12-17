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

package mockdialogflow

import (
	"context"
	"testing"

	pb "cloud.google.com/go/dialogflow/apiv2beta1/dialogflowpb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func setupMockEnvironmentService() (*MockService, *environmentsServer, *agentsServer) {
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
	return svc, &environmentsServer{MockService: svc}, &agentsServer{MockService: svc}
}

func TestCreateEnvironment(t *testing.T) {
	ctx := context.Background()
	_, envServer, agentsServer := setupMockEnvironmentService()

	parent := "projects/test-project/agent"

	// 1. Nil environment in request
	{
		_, err := envServer.CreateEnvironment(ctx, &pb.CreateEnvironmentRequest{
			Parent:        parent,
			EnvironmentId: "test-env",
		})
		if status.Code(err) != codes.InvalidArgument {
			t.Fatalf("expected InvalidArgument for nil environment, got: %v", err)
		}
	}

	// 2. Parent agent does not exist
	{
		_, err := envServer.CreateEnvironment(ctx, &pb.CreateEnvironmentRequest{
			Parent:        parent,
			EnvironmentId: "test-env",
			Environment:   &pb.Environment{},
		})
		if status.Code(err) != codes.NotFound {
			t.Fatalf("expected NotFound when parent agent does not exist, got: %v", err)
		}
	}

	// 3. Create parent agent first, then create environment
	{
		_, err := agentsServer.SetAgent(ctx, &pb.SetAgentRequest{
			Agent: &pb.Agent{
				Parent:      parent,
				DisplayName: "test-agent",
			},
		})
		if err != nil {
			t.Fatalf("unexpected error setting agent: %v", err)
		}

		created, err := envServer.CreateEnvironment(ctx, &pb.CreateEnvironmentRequest{
			Parent:        parent,
			EnvironmentId: "test-env",
			Environment: &pb.Environment{
				Description: "test environment",
			},
		})
		if err != nil {
			t.Fatalf("unexpected error creating environment: %v", err)
		}
		expectedName := "projects/test-project/agent/environments/test-env"
		if created.GetName() != expectedName {
			t.Fatalf("expected environment name %q, got %q", expectedName, created.GetName())
		}
	}
}
