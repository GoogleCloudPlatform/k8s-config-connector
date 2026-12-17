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

// +tool:mockgcp-support
// proto.service: google.cloud.managedkafka.schemaregistry.v1.ManagedSchemaRegistry
// proto.message: google.cloud.managedkafka.schemaregistry.v1.SchemaMode

package mockmanagedkafka

import (
	"context"
	"fmt"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	schemaregistrypb "cloud.google.com/go/managedkafka/schemaregistry/apiv1/schemaregistrypb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
)

type schemaModeName struct {
	Project        *projects.ProjectData
	Location       string
	SchemaRegistry string
	Subject        string
}

func (n *schemaModeName) String() string {
	if n.Subject != "" {
		return fmt.Sprintf("projects/%s/locations/%s/schemaRegistries/%s/mode/%s", n.Project.ID, n.Location, n.SchemaRegistry, n.Subject)
	}
	return fmt.Sprintf("projects/%s/locations/%s/schemaRegistries/%s/mode", n.Project.ID, n.Location, n.SchemaRegistry)
}

func (n *schemaModeName) Parent() string {
	return fmt.Sprintf("projects/%s/locations/%s/schemaRegistries/%s", n.Project.ID, n.Location, n.SchemaRegistry)
}

func (s *MockService) parseSchemaModeName(name string) (*schemaModeName, error) {
	tokens := strings.Split(name, "/")
	if (len(tokens) == 7 || len(tokens) == 8) && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "schemaRegistries" && tokens[6] == "mode" {
		project, err := s.Projects.GetProjectByID(tokens[1])
		if err != nil {
			return nil, err
		}

		smName := &schemaModeName{
			Project:        project,
			Location:       tokens[3],
			SchemaRegistry: tokens[5],
		}
		if len(tokens) == 8 {
			smName.Subject = tokens[7]
		}
		return smName, nil
	}

	return nil, status.Errorf(codes.InvalidArgument, "invalid schemaMode name %q", name)
}

func (s *managedKafkaSchemaRegistry) GetSchemaMode(ctx context.Context, req *schemaregistrypb.GetSchemaModeRequest) (*schemaregistrypb.SchemaMode, error) {
	name, err := s.parseSchemaModeName(req.GetName())
	if err != nil {
		return nil, err
	}

	parentRegistry := &schemaregistrypb.SchemaRegistry{}
	parentFQN := name.Parent()
	if err := s.storage.Get(ctx, parentFQN, parentRegistry); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource not found (resource=%s).", parentFQN)
		}
		return nil, err
	}

	fqn := name.String()

	obj := &schemaregistrypb.SchemaMode{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource not found (resource=%s).", fqn)
		}
		return nil, err
	}

	return obj, nil
}

func (s *managedKafkaSchemaRegistry) UpdateSchemaMode(ctx context.Context, req *schemaregistrypb.UpdateSchemaModeRequest) (*schemaregistrypb.SchemaMode, error) {
	name, err := s.parseSchemaModeName(req.GetName())
	if err != nil {
		return nil, err
	}

	parentRegistry := &schemaregistrypb.SchemaRegistry{}
	parentFQN := name.Parent()
	if err := s.storage.Get(ctx, parentFQN, parentRegistry); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource not found (resource=%s).", parentFQN)
		}
		return nil, err
	}

	fqn := name.String()

	obj := &schemaregistrypb.SchemaMode{}
	exists := true
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			exists = false
			obj = &schemaregistrypb.SchemaMode{}
		} else {
			return nil, err
		}
	}

	obj.Mode = req.Mode

	if exists {
		if err := s.storage.Update(ctx, fqn, obj); err != nil {
			return nil, err
		}
	} else {
		if err := s.storage.Create(ctx, fqn, obj); err != nil {
			return nil, err
		}
	}

	return obj, nil
}

func (s *managedKafkaSchemaRegistry) DeleteSchemaMode(ctx context.Context, req *schemaregistrypb.DeleteSchemaModeRequest) (*schemaregistrypb.SchemaMode, error) {
	name, err := s.parseSchemaModeName(req.GetName())
	if err != nil {
		return nil, err
	}

	parentRegistry := &schemaregistrypb.SchemaRegistry{}
	parentFQN := name.Parent()
	if err := s.storage.Get(ctx, parentFQN, parentRegistry); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource not found (resource=%s).", parentFQN)
		}
		return nil, err
	}

	fqn := name.String()

	deletedObj := &schemaregistrypb.SchemaMode{}
	if err := s.storage.Delete(ctx, fqn, deletedObj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource not found (resource=%s).", fqn)
		}
		return nil, err
	}

	return deletedObj, nil
}
