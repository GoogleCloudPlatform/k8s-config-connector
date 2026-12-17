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

	pb "cloud.google.com/go/dialogflow/apiv2beta1/dialogflowpb"
)

type agentsServer struct {
	*MockService
	pb.UnimplementedAgentsServer
}

type esAgentParent struct {
	Project  string
	Location string
}

func (n *esAgentParent) String() string {
	if n.Location != "" {
		return fmt.Sprintf("projects/%s/locations/%s/agent", n.Project, n.Location)
	}
	return fmt.Sprintf("projects/%s/agent", n.Project)
}

func (n *esAgentParent) ParentString() string {
	if n.Location != "" {
		return fmt.Sprintf("projects/%s/locations/%s", n.Project, n.Location)
	}
	return fmt.Sprintf("projects/%s", n.Project)
}

func (s *MockService) parseESAgentParent(parent string) (*esAgentParent, error) {
	if parent == "" {
		return nil, status.Errorf(codes.InvalidArgument, "parent must be provided")
	}

	tokens := strings.Split(parent, "/")
	if len(tokens) == 2 && tokens[0] == "projects" {
		return &esAgentParent{
			Project: tokens[1],
		}, nil
	}
	if len(tokens) == 3 && tokens[0] == "projects" && tokens[2] == "agent" {
		return &esAgentParent{
			Project: tokens[1],
		}, nil
	}
	if len(tokens) == 4 && tokens[0] == "projects" && tokens[2] == "locations" {
		return &esAgentParent{
			Project:  tokens[1],
			Location: tokens[3],
		}, nil
	}
	if len(tokens) == 5 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "agent" {
		return &esAgentParent{
			Project:  tokens[1],
			Location: tokens[3],
		}, nil
	}

	return nil, status.Errorf(codes.InvalidArgument, "parent %q is not valid, expected format projects/{project} or projects/{project}/locations/{location}", parent)
}

func (s *agentsServer) GetAgent(ctx context.Context, req *pb.GetAgentRequest) (*pb.Agent, error) {
	parent, err := s.parseESAgentParent(req.GetParent())
	if err != nil {
		return nil, err
	}

	fqn := parent.String()

	obj := &pb.Agent{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "com.google.apps.framework.request.NotFoundException: No DesignTimeAgent found for project '%s'.", parent.Project)
		}
		return nil, err
	}

	return obj, nil
}

func (s *agentsServer) SetAgent(ctx context.Context, req *pb.SetAgentRequest) (*pb.Agent, error) {
	agent := req.GetAgent()
	if agent == nil {
		return nil, status.Errorf(codes.InvalidArgument, "agent must be provided")
	}

	parentStr := agent.GetParent()
	parent, err := s.parseESAgentParent(parentStr)
	if err != nil {
		return nil, err
	}

	fqn := parent.String()

	obj := proto.Clone(agent).(*pb.Agent)
	obj.Parent = parent.ParentString()

	if obj.ApiVersion == pb.Agent_API_VERSION_UNSPECIFIED {
		obj.ApiVersion = pb.Agent_API_VERSION_V2
	}
	if obj.Tier == pb.Agent_TIER_UNSPECIFIED {
		obj.Tier = pb.Agent_TIER_STANDARD
	}

	existing := &pb.Agent{}
	if err := s.storage.Get(ctx, fqn, existing); err != nil {
		if status.Code(err) == codes.NotFound {
			if err := s.storage.Create(ctx, fqn, obj); err != nil {
				return nil, err
			}
		} else {
			return nil, err
		}
	} else {
		if err := s.storage.Update(ctx, fqn, obj); err != nil {
			return nil, err
		}
	}

	return obj, nil
}

func (s *agentsServer) DeleteAgent(ctx context.Context, req *pb.DeleteAgentRequest) (*emptypb.Empty, error) {
	parent, err := s.parseESAgentParent(req.GetParent())
	if err != nil {
		return nil, err
	}

	fqn := parent.String()

	existing := &pb.Agent{}
	if err := s.storage.Get(ctx, fqn, existing); err != nil {
		return nil, err
	}

	if err := s.storage.Delete(ctx, fqn, existing); err != nil {
		return nil, err
	}

	return &emptypb.Empty{}, nil
}
