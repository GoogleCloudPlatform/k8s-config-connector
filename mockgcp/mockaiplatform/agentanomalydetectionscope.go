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
// proto.service: google.cloud.aiplatform.v1.AgentAnomalyDetectionService
// proto.message: google.cloud.aiplatform.v1.AgentAnomalyDetectionScope

package mockaiplatform

import (
	"context"
	"fmt"
	"strings"
	"time"

	longrunningpb "cloud.google.com/go/longrunning/autogen/longrunningpb"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "cloud.google.com/go/aiplatform/apiv1/aiplatformpb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
)

type agentAnomalyDetectionService struct {
	*MockService
	pb.UnimplementedAgentAnomalyDetectionServiceServer
}

type AgentAnomalyDetectionScopeName struct {
	Project                    *projects.ProjectData
	Location                   string
	AgentAnomalyDetectionScope string
}

func (n *AgentAnomalyDetectionScopeName) String() string {
	return fmt.Sprintf("projects/%s/locations/%s/agentAnomalyDetectionScopes/%s", n.Project.ID, n.Location, n.AgentAnomalyDetectionScope)
}

func (n *AgentAnomalyDetectionScopeName) StringWithProjectNumber() string {
	return fmt.Sprintf("projects/%d/locations/%s/agentAnomalyDetectionScopes/%s", n.Project.Number, n.Location, n.AgentAnomalyDetectionScope)
}

func (n *AgentAnomalyDetectionScopeName) StorageKey() string {
	return fmt.Sprintf("projects/%d/locations/%s/agentAnomalyDetectionScopes/%s", n.Project.Number, n.Location, n.AgentAnomalyDetectionScope)
}

func (s *MockService) parseAgentAnomalyDetectionScopeName(name string) (*AgentAnomalyDetectionScopeName, error) {
	tokens := strings.Split(name, "/")

	if len(tokens) == 6 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "agentAnomalyDetectionScopes" {
		projectName, err := projects.ParseProjectName(tokens[0] + "/" + tokens[1])
		if err != nil {
			return nil, err
		}
		project, err := s.Projects.GetProject(projectName)
		if err != nil {
			return nil, err
		}

		return &AgentAnomalyDetectionScopeName{
			Project:                    project,
			Location:                   tokens[3],
			AgentAnomalyDetectionScope: tokens[5],
		}, nil
	}
	return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
}

func (s *agentAnomalyDetectionService) GetAgentAnomalyDetectionScope(ctx context.Context, req *pb.GetAgentAnomalyDetectionScopeRequest) (*pb.AgentAnomalyDetectionScope, error) {
	name, err := s.parseAgentAnomalyDetectionScopeName(req.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.StorageKey()

	obj := &pb.AgentAnomalyDetectionScope{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Detection Scope [project number: %d, detection scope id: %s] is not found.", name.Project.Number, name.AgentAnomalyDetectionScope)
		}
		return nil, err
	}

	result := proto.CloneOf(obj)
	result.Name = name.String()
	return result, nil
}

func (s *agentAnomalyDetectionService) CreateAgentAnomalyDetectionScope(ctx context.Context, req *pb.CreateAgentAnomalyDetectionScopeRequest) (*longrunningpb.Operation, error) {
	reqName := req.Parent + "/agentAnomalyDetectionScopes/" + req.AgentAnomalyDetectionScopeId
	name, err := s.parseAgentAnomalyDetectionScopeName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.StorageKey()
	now := time.Now()

	obj := proto.CloneOf(req.AgentAnomalyDetectionScope)
	obj.Name = name.String()
	obj.State = pb.AgentAnomalyDetectionScope_ACTIVE

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	op := &pb.CreateAgentAnomalyDetectionScopeOperationMetadata{
		GenericMetadata: &pb.GenericOperationMetadata{
			CreateTime: timestamppb.New(now),
			UpdateTime: timestamppb.New(now),
		},
	}
	opPrefix := fmt.Sprintf("projects/%d/locations/%s", name.Project.Number, name.Location)
	return s.operations.StartLRO(ctx, opPrefix, op, func() (proto.Message, error) {
		result := proto.CloneOf(obj)
		result.State = pb.AgentAnomalyDetectionScope_STATE_UNSPECIFIED
		return result, nil
	})
}

func (s *agentAnomalyDetectionService) DeleteAgentAnomalyDetectionScope(ctx context.Context, req *pb.DeleteAgentAnomalyDetectionScopeRequest) (*longrunningpb.Operation, error) {
	name, err := s.parseAgentAnomalyDetectionScopeName(req.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.StorageKey()
	now := time.Now()

	oldObj := &pb.AgentAnomalyDetectionScope{}
	if err := s.storage.Get(ctx, fqn, oldObj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Detection Scope [project number: %d, detection scope id: %s] is not found.", name.Project.Number, name.AgentAnomalyDetectionScope)
		}
		return nil, err
	}

	deleted := &pb.AgentAnomalyDetectionScope{}
	if err := s.storage.Delete(ctx, fqn, deleted); err != nil {
		return nil, err
	}

	op := &pb.DeleteOperationMetadata{
		GenericMetadata: &pb.GenericOperationMetadata{
			CreateTime: timestamppb.New(now),
			UpdateTime: timestamppb.New(now),
		},
	}
	opPrefix := fmt.Sprintf("projects/%d/locations/%s", name.Project.Number, name.Location)
	return s.operations.StartLRO(ctx, opPrefix, op, func() (proto.Message, error) {
		return &emptypb.Empty{}, nil
	})
}

func (s *agentAnomalyDetectionService) ListAgentAnomalyDetectionScopes(ctx context.Context, req *pb.ListAgentAnomalyDetectionScopesRequest) (*pb.ListAgentAnomalyDetectionScopesResponse, error) {
	tokens := strings.Split(req.Parent, "/")
	if len(tokens) != 4 || tokens[0] != "projects" || tokens[2] != "locations" {
		return nil, status.Errorf(codes.InvalidArgument, "parent %q is not valid", req.Parent)
	}
	projectName, err := projects.ParseProjectName(tokens[0] + "/" + tokens[1])
	if err != nil {
		return nil, err
	}
	project, err := s.Projects.GetProject(projectName)
	if err != nil {
		return nil, err
	}
	location := tokens[3]

	findPrefix := fmt.Sprintf("projects/%d/locations/%s/agentAnomalyDetectionScopes/", project.Number, location)
	findPrefixID := fmt.Sprintf("projects/%s/locations/%s/agentAnomalyDetectionScopes/", project.ID, location)

	var scopes []*pb.AgentAnomalyDetectionScope
	scopeKind := (&pb.AgentAnomalyDetectionScope{}).ProtoReflect().Descriptor()
	if err := s.storage.List(ctx, scopeKind, storage.ListOptions{}, func(obj proto.Message) error {
		scope := obj.(*pb.AgentAnomalyDetectionScope)
		if strings.HasPrefix(scope.GetName(), findPrefix) || strings.HasPrefix(scope.GetName(), findPrefixID) {
			scopes = append(scopes, scope)
		}
		return nil
	}); err != nil {
		return nil, err
	}

	return &pb.ListAgentAnomalyDetectionScopesResponse{
		AgentAnomalyDetectionScopes: scopes,
	}, nil
}
