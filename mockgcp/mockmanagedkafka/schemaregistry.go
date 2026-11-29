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
// proto.message: google.cloud.managedkafka.schemaregistry.v1.SchemaRegistry

package mockmanagedkafka

import (
	"context"
	"fmt"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"

	schemaregistrypb "cloud.google.com/go/managedkafka/schemaregistry/apiv1/schemaregistrypb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
)

type managedKafkaSchemaRegistry struct {
	*MockService
	schemaregistrypb.UnimplementedManagedSchemaRegistryServer
}

type schemaRegistryName struct {
	Project        *projects.ProjectData
	Location       string
	SchemaRegistry string
}

func (n *schemaRegistryName) String() string {
	return fmt.Sprintf("projects/%s/locations/%s/schemaRegistries/%s", n.Project.ID, n.Location, n.SchemaRegistry)
}

func (s *MockService) parseSchemaRegistryName(name string) (*schemaRegistryName, error) {
	tokens := strings.Split(name, "/")
	if len(tokens) == 6 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "schemaRegistries" {
		project, err := s.Projects.GetProjectByID(tokens[1])
		if err != nil {
			return nil, err
		}

		return &schemaRegistryName{
			Project:        project,
			Location:       tokens[3],
			SchemaRegistry: tokens[5],
		}, nil
	}

	return nil, status.Errorf(codes.InvalidArgument, "invalid schemaRegistry name %q", name)
}

func (s *managedKafkaSchemaRegistry) populateDefaultsForSchemaRegistry(obj *schemaregistrypb.SchemaRegistry) {
	if len(obj.Contexts) == 0 && obj.Name != "" {
		obj.Contexts = []string{fmt.Sprintf("%s/contexts/.", obj.Name)}
	}
}

func (s *managedKafkaSchemaRegistry) GetSchemaRegistry(ctx context.Context, req *schemaregistrypb.GetSchemaRegistryRequest) (*schemaregistrypb.SchemaRegistry, error) {
	name, err := s.parseSchemaRegistryName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &schemaregistrypb.SchemaRegistry{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource not found (resource=%s).", fqn)
		}
		return nil, err
	}

	s.populateDefaultsForSchemaRegistry(obj)
	return obj, nil
}

func (s *managedKafkaSchemaRegistry) CreateSchemaRegistry(ctx context.Context, req *schemaregistrypb.CreateSchemaRegistryRequest) (*schemaregistrypb.SchemaRegistry, error) {
	reqName := fmt.Sprintf("%s/schemaRegistries/%s", req.GetParent(), req.GetSchemaRegistryId())
	name, err := s.parseSchemaRegistryName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := proto.Clone(req.GetSchemaRegistry()).(*schemaregistrypb.SchemaRegistry)
	if obj == nil {
		obj = &schemaregistrypb.SchemaRegistry{}
	}
	obj.Name = fqn
	s.populateDefaultsForSchemaRegistry(obj)

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	return obj, nil
}

func (s *managedKafkaSchemaRegistry) ListSchemaRegistries(ctx context.Context, req *schemaregistrypb.ListSchemaRegistriesRequest) (*schemaregistrypb.ListSchemaRegistriesResponse, error) {
	name, err := s.parseSchemaRegistryName(req.GetParent() + "/schemaRegistries/dummy")
	if err != nil {
		return nil, err
	}

	parentPrefix := fmt.Sprintf("projects/%s/locations/%s/schemaRegistries/", name.Project.ID, name.Location)

	response := &schemaregistrypb.ListSchemaRegistriesResponse{}
	listKind := (&schemaregistrypb.SchemaRegistry{}).ProtoReflect().Descriptor()
	if err := s.storage.List(ctx, listKind, storage.ListOptions{}, func(obj proto.Message) error {
		sr := obj.(*schemaregistrypb.SchemaRegistry)
		if strings.HasPrefix(sr.GetName(), parentPrefix) {
			s.populateDefaultsForSchemaRegistry(sr)
			response.SchemaRegistries = append(response.SchemaRegistries, sr)
		}
		return nil
	}); err != nil {
		return nil, err
	}
	return response, nil
}

func (s *managedKafkaSchemaRegistry) DeleteSchemaRegistry(ctx context.Context, req *schemaregistrypb.DeleteSchemaRegistryRequest) (*emptypb.Empty, error) {
	name, err := s.parseSchemaRegistryName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	deletedObj := &schemaregistrypb.SchemaRegistry{}
	if err := s.storage.Delete(ctx, fqn, deletedObj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource not found (resource=%s).", fqn)
		}
		return nil, err
	}

	return &emptypb.Empty{}, nil
}
