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
// proto.service: google.cloud.aiplatform.v1beta1.OnlineEvaluatorService
// proto.message: google.cloud.aiplatform.v1beta1.OnlineEvaluator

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

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	directpb "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/aiplatform/pb"
)

type onlineEvaluatorService struct {
	*MockService
	directpb.UnimplementedOnlineEvaluatorServiceServer
}

type onlineEvaluatorName struct {
	Project           *projects.ProjectData
	Location          string
	OnlineEvaluatorID string
}

func (n *onlineEvaluatorName) String() string {
	return fmt.Sprintf("projects/%s/locations/%s/onlineEvaluators/%s", n.Project.ID, n.Location, n.OnlineEvaluatorID)
}

func (s *MockService) parseOnlineEvaluatorName(name string) (*onlineEvaluatorName, error) {
	tokens := strings.Split(name, "/")

	if len(tokens) == 6 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "onlineEvaluators" {
		projectName, err := projects.ParseProjectName(tokens[0] + "/" + tokens[1])
		if err != nil {
			return nil, err
		}
		project, err := s.Projects.GetProject(projectName)
		if err != nil {
			return nil, err
		}

		return &onlineEvaluatorName{
			Project:           project,
			Location:          tokens[3],
			OnlineEvaluatorID: tokens[5],
		}, nil
	}

	return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
}

func (s *onlineEvaluatorService) GetOnlineEvaluator(ctx context.Context, req *directpb.GetOnlineEvaluatorRequest) (*directpb.OnlineEvaluator, error) {
	name, err := s.parseOnlineEvaluatorName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &directpb.OnlineEvaluator{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "OnlineEvaluator `%s` is not found.", req.GetName())
		}
		return nil, err
	}

	return obj, nil
}

func (s *onlineEvaluatorService) CreateOnlineEvaluator(ctx context.Context, req *directpb.CreateOnlineEvaluatorRequest) (*longrunningpb.Operation, error) {
	id := fmt.Sprintf("%d", time.Now().UnixNano())
	reqName := req.GetParent() + "/onlineEvaluators/" + id
	name, err := s.parseOnlineEvaluatorName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	now := time.Now()

	obj := proto.Clone(req.GetOnlineEvaluator()).(*directpb.OnlineEvaluator)
	obj.Name = name.String()
	obj.CreateTime = timestamppb.New(now)
	obj.UpdateTime = timestamppb.New(now)
	obj.State = directpb.OnlineEvaluator_FAILED
	obj.StateDetails = []*directpb.OnlineEvaluator_StateDetails{
		{
			Message: fmt.Sprintf("Trace view not found: projects/%s/locations/us/buckets/_Trace/datasets/Spans/views/_AllSpans does not exist; Failed to execute Logging Analytics query: online_evaluator=projects/%d/locations/%s/onlineEvaluators/%s",
				name.Project.ID, name.Project.Number, name.Location, name.OnlineEvaluatorID),
		},
	}

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	opPrefix := fmt.Sprintf("projects/%d/locations/%s", name.Project.Number, name.Location)
	return s.operations.StartLRO(ctx, opPrefix, nil, func() (proto.Message, error) {
		return obj, nil
	})
}

func (s *onlineEvaluatorService) UpdateOnlineEvaluator(ctx context.Context, req *directpb.UpdateOnlineEvaluatorRequest) (*longrunningpb.Operation, error) {
	reqObj := req.GetOnlineEvaluator()
	if reqObj == nil {
		return nil, status.Errorf(codes.InvalidArgument, "online_evaluator is required")
	}

	name, err := s.parseOnlineEvaluatorName(reqObj.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	existing := &directpb.OnlineEvaluator{}
	if err := s.storage.Get(ctx, fqn, existing); err != nil {
		return nil, err
	}

	now := time.Now()
	paths := req.GetUpdateMask().GetPaths()
	if len(paths) == 0 {
		existing.DisplayName = reqObj.GetDisplayName()
		existing.MetricSources = reqObj.GetMetricSources()
		existing.Config = reqObj.GetConfig()
		existing.DataSource = reqObj.DataSource
	} else {
		for _, path := range paths {
			switch path {
			case "displayName", "display_name":
				existing.DisplayName = reqObj.GetDisplayName()
			case "metricSources", "metric_sources":
				existing.MetricSources = reqObj.GetMetricSources()
			case "config":
				existing.Config = reqObj.GetConfig()
			case "cloudObservability", "cloud_observability":
				existing.DataSource = reqObj.DataSource
			default:
				return nil, status.Errorf(codes.InvalidArgument, "field %q is not yet handled in mock", path)
			}
		}
	}

	existing.UpdateTime = timestamppb.New(now)

	if err := s.storage.Update(ctx, fqn, existing); err != nil {
		return nil, err
	}

	opPrefix := fmt.Sprintf("projects/%d/locations/%s", name.Project.Number, name.Location)
	return s.operations.StartLRO(ctx, opPrefix, nil, func() (proto.Message, error) {
		return existing, nil
	})
}

func (s *onlineEvaluatorService) DeleteOnlineEvaluator(ctx context.Context, req *directpb.DeleteOnlineEvaluatorRequest) (*longrunningpb.Operation, error) {
	name, err := s.parseOnlineEvaluatorName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	deleted := &directpb.OnlineEvaluator{}
	if err := s.storage.Delete(ctx, fqn, deleted); err != nil {
		return nil, err
	}

	opPrefix := fmt.Sprintf("projects/%d/locations/%s", name.Project.Number, name.Location)
	return s.operations.StartLRO(ctx, opPrefix, nil, func() (proto.Message, error) {
		return &emptypb.Empty{}, nil
	})
}

func (s *onlineEvaluatorService) ListOnlineEvaluators(ctx context.Context, req *directpb.ListOnlineEvaluatorsRequest) (*directpb.ListOnlineEvaluatorsResponse, error) {
	return &directpb.ListOnlineEvaluatorsResponse{}, nil
}
