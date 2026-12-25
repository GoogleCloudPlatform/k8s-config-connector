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
// proto.service: google.cloud.apigateway.v1.ApiGatewayService
// proto.message: google.cloud.apigateway.v1.ApiConfig

package mockapigateway

import (
	"context"
	"fmt"
	"strings"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	pb "github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/generated/mockgcp/cloud/apigateway/v1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
	longrunningpb "google.golang.org/genproto/googleapis/longrunning"
)

func (s *ApiGatewayV1) GetApiConfig(ctx context.Context, req *pb.GetApiConfigRequest) (*pb.ApiConfig, error) {
	name, err := s.parseApiConfigName(req.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.ApiConfig{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	clone := proto.Clone(obj).(*pb.ApiConfig)
	clone.Name = name.canonicalString()
	return clone, nil
}

func (s *ApiGatewayV1) CreateApiConfig(ctx context.Context, req *pb.CreateApiConfigRequest) (*longrunningpb.Operation, error) {
	reqName := fmt.Sprintf("%s/configs/%s", req.GetParent(), req.GetApiConfigId())
	name, err := s.parseApiConfigName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	now := time.Now()

	obj := proto.CloneOf(req.GetApiConfig())
	obj.Name = fqn
	obj.CreateTime = timestamppb.New(now)
	obj.UpdateTime = timestamppb.New(now)
	obj.State = pb.ApiConfig_ACTIVE
	if obj.DisplayName == "" {
		obj.DisplayName = name.Config
	}
	if obj.ServiceConfigId == "" {
		obj.ServiceConfigId = fmt.Sprintf("%s-service-config", name.Config)
	}
	if obj.GatewayServiceAccount == "" {
		obj.GatewayServiceAccount = fmt.Sprintf("projects/-/serviceAccounts/%d-compute@developer.gserviceaccount.com", name.Project.Number)
	}

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	lroPrefix := name.Parent()
	lroMetadata := &pb.OperationMetadata{
		CreateTime: timestamppb.New(now),
		Target:     name.String(),
		Verb:       "create",
		ApiVersion: "v1",
	}
	return s.operations.StartLRO(ctx, lroPrefix, lroMetadata, func() (proto.Message, error) {
		lroMetadata.EndTime = timestamppb.New(time.Now())
		return obj, nil
	})
}

func (s *ApiGatewayV1) UpdateApiConfig(ctx context.Context, req *pb.UpdateApiConfigRequest) (*longrunningpb.Operation, error) {
	name, err := s.parseApiConfigName(req.GetApiConfig().GetName())
	if err != nil {
		return nil, err
	}
	fqn := name.String()

	obj := &pb.ApiConfig{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		return nil, err
	}

	reqObj := req.GetApiConfig()
	paths := req.GetUpdateMask().GetPaths()
	if len(paths) == 0 {
		return nil, status.Errorf(codes.InvalidArgument, "update_mask must be provided")
	}

	for _, path := range paths {
		switch path {
		case "display_name", "displayName":
			obj.DisplayName = reqObj.GetDisplayName()
		case "labels":
			obj.Labels = reqObj.GetLabels()
		default:
			return nil, status.Errorf(codes.InvalidArgument, "update_mask path %q not valid", path)
		}
	}

	obj.UpdateTime = timestamppb.New(time.Now())

	if err := s.storage.Update(ctx, fqn, obj); err != nil {
		return nil, err
	}

	lroPrefix := name.Parent()
	lroMetadata := &pb.OperationMetadata{
		CreateTime: obj.CreateTime,
		Target:     name.String(),
		Verb:       "update",
		ApiVersion: "v1",
	}
	return s.operations.StartLRO(ctx, lroPrefix, lroMetadata, func() (proto.Message, error) {
		lroMetadata.EndTime = timestamppb.Now()
		return obj, nil
	})
}

func (s *ApiGatewayV1) DeleteApiConfig(ctx context.Context, req *pb.DeleteApiConfigRequest) (*longrunningpb.Operation, error) {
	name, err := s.parseApiConfigName(req.Name)
	if err != nil {
		return nil, err
	}
	fqn := name.String()

	deleted := &pb.ApiConfig{}
	if err := s.storage.Delete(ctx, fqn, deleted); err != nil {
		return nil, err
	}

	lroPrefix := name.Parent()
	lroMetadata := &pb.OperationMetadata{
		CreateTime: timestamppb.Now(),
		Target:     name.String(),
		Verb:       "delete",
		ApiVersion: "v1",
	}

	return s.operations.StartLRO(ctx, lroPrefix, lroMetadata, func() (proto.Message, error) {
		lroMetadata.EndTime = timestamppb.Now()
		return &emptypb.Empty{}, nil
	})
}

func (s *ApiGatewayV1) ListApiConfigs(ctx context.Context, req *pb.ListApiConfigsRequest) (*pb.ListApiConfigsResponse, error) {
	apiName, err := s.parseAPIName(req.Parent)
	if err != nil {
		return nil, err
	}

	response := &pb.ListApiConfigsResponse{}
	findPrefix := apiName.String() + "/configs/"

	findKind := (&pb.ApiConfig{}).ProtoReflect().Descriptor()
	if err := s.storage.List(ctx, findKind, storage.ListOptions{Prefix: findPrefix}, func(obj proto.Message) error {
		config := proto.CloneOf(obj).(*pb.ApiConfig)
		response.ApiConfigs = append(response.ApiConfigs, config)
		return nil
	}); err != nil {
		return nil, err
	}

	return response, nil
}

type apiConfigName struct {
	Project  *projects.ProjectData
	Location string
	Api      string
	Config   string
}

func (n *apiConfigName) Parent() string {
	return fmt.Sprintf("projects/%s/locations/%s/apis/%s", n.Project.ID, n.Location, n.Api)
}

func (n *apiConfigName) String() string {
	return fmt.Sprintf("%s/configs/%s", n.Parent(), n.Config)
}

func (n *apiConfigName) canonicalString() string {
	return fmt.Sprintf("projects/%d/locations/%s/apis/%s/configs/%s", n.Project.Number, n.Location, n.Api, n.Config)
}

// parseApiConfigName parses a string into an apiConfigName.
// The expected form is `projects/*/locations/global/apis/*/configs/*`.
func (s *MockService) parseApiConfigName(name string) (*apiConfigName, error) {
	tokens := strings.Split(name, "/")

	if len(tokens) == 8 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "apis" && tokens[6] == "configs" {
		if tokens[3] != "global" {
			return nil, status.Errorf(codes.InvalidArgument, "only 'global' location is supported, but got %q", tokens[3])
		}
		projectName, err := projects.ParseProjectName(tokens[0] + "/" + tokens[1])
		if err != nil {
			return nil, err
		}
		project, err := s.Projects.GetProject(projectName)
		if err != nil {
			return nil, err
		}

		configName := &apiConfigName{
			Project:  project,
			Location: tokens[3],
			Api:      tokens[5],
			Config:   tokens[7],
		}

		return configName, nil
	}
	return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
}
