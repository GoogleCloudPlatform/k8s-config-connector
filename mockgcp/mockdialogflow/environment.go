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
	"fmt"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "cloud.google.com/go/dialogflow/apiv2beta1/dialogflowpb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
)

type environmentsServer struct {
	*MockService
	pb.UnimplementedEnvironmentsServer
}

type environmentName struct {
	Project     string
	Location    string
	Environment string
}

func (n *environmentName) String() string {
	if n.Location != "" {
		return fmt.Sprintf("projects/%s/locations/%s/agent/environments/%s", n.Project, n.Location, n.Environment)
	}
	return fmt.Sprintf("projects/%s/agent/environments/%s", n.Project, n.Environment)
}

func (n *environmentName) ParentString() string {
	if n.Location != "" {
		return fmt.Sprintf("projects/%s/locations/%s/agent", n.Project, n.Location)
	}
	return fmt.Sprintf("projects/%s/agent", n.Project)
}

func (s *MockService) parseEnvironmentName(name string) (*environmentName, error) {
	if name == "" {
		return nil, status.Errorf(codes.InvalidArgument, "name must be provided")
	}

	tokens := strings.Split(name, "/")
	if len(tokens) == 5 && tokens[0] == "projects" && tokens[2] == "agent" && tokens[3] == "environments" {
		return &environmentName{
			Project:     tokens[1],
			Environment: tokens[4],
		}, nil
	}
	if len(tokens) == 7 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "agent" && tokens[5] == "environments" {
		return &environmentName{
			Project:     tokens[1],
			Location:    tokens[3],
			Environment: tokens[6],
		}, nil
	}

	return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid, expected format projects/{project}/agent/environments/{environment} or projects/{project}/locations/{location}/agent/environments/{environment}", name)
}

func (s *MockService) parseEnvironmentParent(parent string) (*environmentName, error) {
	if parent == "" {
		return nil, status.Errorf(codes.InvalidArgument, "parent must be provided")
	}

	tokens := strings.Split(parent, "/")
	if len(tokens) == 3 && tokens[0] == "projects" && tokens[2] == "agent" {
		return &environmentName{
			Project: tokens[1],
		}, nil
	}
	if len(tokens) == 5 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "agent" {
		return &environmentName{
			Project:  tokens[1],
			Location: tokens[3],
		}, nil
	}

	return nil, status.Errorf(codes.InvalidArgument, "parent %q is not valid, expected format projects/{project}/agent or projects/{project}/locations/{location}/agent", parent)
}

func (s *environmentsServer) populateDefaults(obj *pb.Environment) {
	if obj.State == pb.Environment_STATE_UNSPECIFIED {
		obj.State = pb.Environment_LOADING
	}
	if obj.Fulfillment == nil {
		obj.Fulfillment = &pb.Fulfillment{}
	}
	if obj.TextToSpeechSettings == nil {
		obj.TextToSpeechSettings = &pb.TextToSpeechSettings{}
	}
}

func (s *environmentsServer) GetEnvironment(ctx context.Context, req *pb.GetEnvironmentRequest) (*pb.Environment, error) {
	name, err := s.parseEnvironmentName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.Environment{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "com.google.apps.framework.request.NotFoundException: Environment '%s' not found for agent.", name.Environment)
		}
		return nil, err
	}

	s.populateDefaults(obj)
	return obj, nil
}

func (s *environmentsServer) CreateEnvironment(ctx context.Context, req *pb.CreateEnvironmentRequest) (*pb.Environment, error) {
	if req.GetEnvironment() == nil {
		return nil, status.Errorf(codes.InvalidArgument, "environment must be provided")
	}

	parent, err := s.parseEnvironmentParent(req.GetParent())
	if err != nil {
		return nil, err
	}

	// Verify parent agent exists
	agentFqn := parent.ParentString()
	agentObj := &pb.Agent{}
	if err := s.storage.Get(ctx, agentFqn, agentObj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "com.google.apps.framework.request.NotFoundException: No DesignTimeAgent found for project '%s'.", parent.Project)
		}
		return nil, err
	}

	envID := req.GetEnvironmentId()
	if envID == "" && req.GetEnvironment().GetName() != "" {
		name, err := s.parseEnvironmentName(req.GetEnvironment().GetName())
		if err == nil {
			envID = name.Environment
		}
	}
	if envID == "" {
		return nil, status.Errorf(codes.InvalidArgument, "environmentId must be provided")
	}

	parent.Environment = envID
	fqn := parent.String()

	existing := &pb.Environment{}
	if err := s.storage.Get(ctx, fqn, existing); err == nil {
		return nil, status.Errorf(codes.AlreadyExists, "Environment %q already exists", fqn)
	}

	obj := proto.Clone(req.GetEnvironment()).(*pb.Environment)
	obj.Name = fqn
	s.populateDefaults(obj)
	obj.UpdateTime = timestamppb.Now()

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	return obj, nil
}

func (s *environmentsServer) UpdateEnvironment(ctx context.Context, req *pb.UpdateEnvironmentRequest) (*pb.Environment, error) {
	env := req.GetEnvironment()
	if env == nil {
		return nil, status.Errorf(codes.InvalidArgument, "environment must be provided")
	}

	name, err := s.parseEnvironmentName(env.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	existing := &pb.Environment{}
	if err := s.storage.Get(ctx, fqn, existing); err != nil {
		return nil, err
	}

	paths := req.GetUpdateMask().GetPaths()
	if len(paths) == 0 {
		existing.Description = env.GetDescription()
		existing.AgentVersion = env.GetAgentVersion()
		existing.Fulfillment = env.GetFulfillment()
		existing.TextToSpeechSettings = env.GetTextToSpeechSettings()
	} else {
		for _, path := range paths {
			switch path {
			case "description":
				existing.Description = env.GetDescription()
			case "agent_version", "agentVersion":
				existing.AgentVersion = env.GetAgentVersion()
			case "fulfillment":
				existing.Fulfillment = env.GetFulfillment()
			case "text_to_speech_settings", "textToSpeechSettings":
				existing.TextToSpeechSettings = env.GetTextToSpeechSettings()
			default:
				return nil, status.Errorf(codes.InvalidArgument, "update_mask path %q not valid/supported", path)
			}
		}
	}

	s.populateDefaults(existing)
	existing.UpdateTime = timestamppb.Now()

	if err := s.storage.Update(ctx, fqn, existing); err != nil {
		return nil, err
	}

	return existing, nil
}

func (s *environmentsServer) DeleteEnvironment(ctx context.Context, req *pb.DeleteEnvironmentRequest) (*emptypb.Empty, error) {
	name, err := s.parseEnvironmentName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	existing := &pb.Environment{}
	if err := s.storage.Get(ctx, fqn, existing); err != nil {
		return nil, err
	}

	if err := s.storage.Delete(ctx, fqn, existing); err != nil {
		return nil, err
	}

	return &emptypb.Empty{}, nil
}

func (s *environmentsServer) ListEnvironments(ctx context.Context, req *pb.ListEnvironmentsRequest) (*pb.ListEnvironmentsResponse, error) {
	parent, err := s.parseEnvironmentParent(req.GetParent())
	if err != nil {
		return nil, err
	}

	prefix := parent.ParentString() + "/environments/"
	response := &pb.ListEnvironmentsResponse{}
	findKind := (&pb.Environment{}).ProtoReflect().Descriptor()
	if err := s.storage.List(ctx, findKind, storage.ListOptions{
		Prefix: prefix,
	}, func(obj proto.Message) error {
		env := obj.(*pb.Environment)
		s.populateDefaults(env)
		response.Environments = append(response.Environments, env)
		return nil
	}); err != nil {
		return nil, err
	}

	return response, nil
}

func (s *environmentsServer) GetEnvironmentHistory(ctx context.Context, req *pb.GetEnvironmentHistoryRequest) (*pb.EnvironmentHistory, error) {
	return nil, status.Errorf(codes.Unimplemented, "method GetEnvironmentHistory not implemented")
}
