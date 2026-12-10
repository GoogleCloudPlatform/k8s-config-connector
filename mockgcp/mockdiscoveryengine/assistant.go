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
// proto.service: google.cloud.discoveryengine.v1.AssistantService
// proto.message: google.cloud.discoveryengine.v1.Assistant

package mockdiscoveryengine

import (
	"context"
	"fmt"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"

	pb "cloud.google.com/go/discoveryengine/apiv1/discoveryenginepb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/fields"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
)

type assistantService struct {
	*MockService
	pb.UnimplementedAssistantServiceServer
}

type assistantName struct {
	Project    *projects.ProjectData
	Location   string
	Collection string
	Engine     string
	Assistant  string
}

func (n *assistantName) String() string {
	return fmt.Sprintf("projects/%d/locations/%s/collections/%s/engines/%s/assistants/%s", n.Project.Number, n.Location, n.Collection, n.Engine, n.Assistant)
}

func (s *MockService) parseAssistantName(name string) (*assistantName, error) {
	tokens := strings.Split(name, "/")
	if len(tokens) == 10 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "collections" && tokens[6] == "engines" && tokens[8] == "assistants" {
		project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
		if err != nil {
			return nil, err
		}
		return &assistantName{
			Project:    project,
			Location:   tokens[3],
			Collection: tokens[5],
			Engine:     tokens[7],
			Assistant:  tokens[9],
		}, nil
	}
	return nil, status.Errorf(codes.InvalidArgument, "invalid assistant name: %q", name)
}

func (s *assistantService) CreateAssistant(ctx context.Context, req *pb.CreateAssistantRequest) (*pb.Assistant, error) {
	reqName := fmt.Sprintf("%s/assistants/%s", req.GetParent(), req.GetAssistantId())
	name, err := s.parseAssistantName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	obj := proto.Clone(req.GetAssistant()).(*pb.Assistant)
	if obj == nil {
		obj = &pb.Assistant{}
	}
	obj.Name = fqn

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	return obj, nil
}

func (s *assistantService) GetAssistant(ctx context.Context, req *pb.GetAssistantRequest) (*pb.Assistant, error) {
	name, err := s.parseAssistantName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	obj := &pb.Assistant{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Assistant with name %q does not exist.", fqn)
		}
		return nil, err
	}
	return obj, nil
}

func (s *assistantService) UpdateAssistant(ctx context.Context, req *pb.UpdateAssistantRequest) (*pb.Assistant, error) {
	name, err := s.parseAssistantName(req.GetAssistant().GetName())
	if err != nil {
		return nil, err
	}
	fqn := name.String()
	obj := &pb.Assistant{}

	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Assistant %q not found", name)
		}
		return nil, err
	}

	paths := req.GetUpdateMask().GetPaths()
	if len(paths) == 0 {
		paths = []string{"display_name", "description", "customer_policy", "generation_config", "web_grounding_type", "default_web_grounding_toggle_off"}
	}

	if err := fields.UpdateByFieldMask(obj, req.GetAssistant(), paths); err != nil {
		return nil, err
	}

	obj.Name = fqn

	if err := s.storage.Update(ctx, fqn, obj); err != nil {
		return nil, err
	}
	return obj, nil
}

func (s *assistantService) DeleteAssistant(ctx context.Context, req *pb.DeleteAssistantRequest) (*emptypb.Empty, error) {
	name, err := s.parseAssistantName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	deleted := &pb.Assistant{}
	if err := s.storage.Delete(ctx, fqn, deleted); err != nil {
		return nil, err
	}

	return &emptypb.Empty{}, nil
}
