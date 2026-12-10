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

package mockces

import (
	"context"
	"fmt"
	"strings"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	emptypb "google.golang.org/protobuf/types/known/emptypb"
	timestamppb "google.golang.org/protobuf/types/known/timestamppb"

	pb "cloud.google.com/go/ces/apiv1/cespb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/fields"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
)

func (s *AgentServiceV1) GetAgent(ctx context.Context, req *pb.GetAgentRequest) (*pb.Agent, error) {
	name, err := s.parseAgentName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.Agent{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "com.google.apps.framework.request.NotFoundException: Agent %s does not exist in the app.", name.AgentID)
		}
		return nil, err
	}
	result := proto.Clone(obj).(*pb.Agent)
	result.Etag = "abcdef0123A="
	return result, nil
}

func (s *AgentServiceV1) CreateAgent(ctx context.Context, req *pb.CreateAgentRequest) (*pb.Agent, error) {
	parent, err := s.parseAppName(req.GetParent())
	if err != nil {
		return nil, err
	}

	parentApp := &pb.App{}
	if err := s.storage.Get(ctx, parent.String(), parentApp); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Parent resource '%s' was not found", parent.String())
		}
		return nil, err
	}

	agentID := req.GetAgentId()
	if agentID == "" {
		return nil, status.Errorf(codes.InvalidArgument, "agentId is required")
	}

	name := &agentName{
		Project:  parent.Project,
		Location: parent.Location,
		AppID:    parent.AppID,
		AgentID:  agentID,
	}

	fqn := name.String()

	existing := &pb.Agent{}
	if err := s.storage.Get(ctx, fqn, existing); err == nil {
		return nil, status.Errorf(codes.AlreadyExists, "Resource '%s' already exists", fqn)
	}

	obj := proto.Clone(req.GetAgent()).(*pb.Agent)
	obj.Name = fqn
	now := time.Now()
	obj.CreateTime = timestamppb.New(now)
	obj.UpdateTime = timestamppb.New(now)
	obj.Etag = "abcdef0123A="

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	// Real GCP CreateAgent returns the agent without etag
	result := proto.Clone(obj).(*pb.Agent)
	result.Etag = ""
	return result, nil
}

func (s *AgentServiceV1) UpdateAgent(ctx context.Context, req *pb.UpdateAgentRequest) (*pb.Agent, error) {
	reqAgent := req.GetAgent()
	if reqAgent == nil {
		return nil, status.Errorf(codes.InvalidArgument, "agent is required")
	}

	name, err := s.parseAgentName(reqAgent.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.Agent{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "com.google.apps.framework.request.NotFoundException: Agent %s does not exist in the app.", name.AgentID)
		}
		return nil, err
	}

	paths := req.GetUpdateMask().GetPaths()
	if len(paths) == 0 {
		proto.Merge(obj, reqAgent)
	} else {
		if err := fields.UpdateByFieldMask(obj, reqAgent, paths); err != nil {
			return nil, err
		}
	}

	obj.UpdateTime = timestamppb.New(time.Now())

	if err := s.storage.Update(ctx, fqn, obj); err != nil {
		return nil, err
	}

	// Real GCP UpdateAgent returns etag
	result := proto.Clone(obj).(*pb.Agent)
	result.Etag = "abcdef0123A="
	return result, nil
}

func (s *AgentServiceV1) DeleteAgent(ctx context.Context, req *pb.DeleteAgentRequest) (*emptypb.Empty, error) {
	name, err := s.parseAgentName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	deleted := &pb.Agent{}
	if err := s.storage.Get(ctx, fqn, deleted); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "com.google.apps.framework.request.NotFoundException: Agent %s does not exist in the app.", name.AgentID)
		}
		return nil, err
	}

	if err := s.storage.Delete(ctx, fqn, &pb.Agent{}); err != nil {
		return nil, err
	}

	return &emptypb.Empty{}, nil
}

func (s *AgentServiceV1) ListAgents(ctx context.Context, req *pb.ListAgentsRequest) (*pb.ListAgentsResponse, error) {
	parent, err := s.parseAppName(req.GetParent())
	if err != nil {
		return nil, err
	}

	response := &pb.ListAgentsResponse{}
	findPrefix := fmt.Sprintf("projects/%s/locations/%s/apps/%s/agents/", parent.Project.ID, parent.Location, parent.AppID)

	agentKind := (&pb.Agent{}).ProtoReflect().Descriptor()
	if err := s.storage.List(ctx, agentKind, storage.ListOptions{}, func(obj proto.Message) error {
		item := obj.(*pb.Agent)
		if strings.HasPrefix(item.GetName(), findPrefix) {
			itemCopy := proto.Clone(item).(*pb.Agent)
			response.Agents = append(response.Agents, itemCopy)
		}
		return nil
	}); err != nil {
		return nil, err
	}
	return response, nil
}
