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

package mockapihub

import (
	"context"
	"fmt"
	"strings"
	"time"

	pb "cloud.google.com/go/apihub/apiv1/apihubpb"
	longrunningpb "cloud.google.com/go/longrunning/autogen/longrunningpb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/fields"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func (s *ApiHubServer) CreatePluginInstance(ctx context.Context, req *pb.CreatePluginInstanceRequest) (*longrunningpb.Operation, error) {
	reqName := req.Parent + "/instances/" + req.PluginInstanceId
	name, err := s.parsePluginInstanceName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := proto.Clone(req.PluginInstance).(*pb.PluginInstance)
	obj.Name = fqn

	now := timestamppb.Now()
	obj.CreateTime = now
	obj.UpdateTime = now
	obj.State = pb.PluginInstance_ACTIVE

	s.populateDefaultsForPluginInstance(obj)

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	lroPrefix := fmt.Sprintf("projects/%s/locations/%s", name.Project.ID, name.Location)
	lroMetadata := &pb.OperationMetadata{
		CreateTime: timestamppb.New(time.Now()),
		Target:     fqn,
		Verb:       "create",
		ApiVersion: "v1",
	}
	return s.operations.StartLRO(ctx, lroPrefix, lroMetadata, func() (proto.Message, error) {
		lroMetadata.EndTime = timestamppb.Now()
		return obj, nil
	})
}

func (s *ApiHubServer) GetPluginInstance(ctx context.Context, req *pb.GetPluginInstanceRequest) (*pb.PluginInstance, error) {
	name, err := s.parsePluginInstanceName(req.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.PluginInstance{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	s.populateDefaultsForPluginInstance(obj)

	return obj, nil
}

func (s *ApiHubServer) UpdatePluginInstance(ctx context.Context, req *pb.UpdatePluginInstanceRequest) (*pb.PluginInstance, error) {
	reqInstance := req.GetPluginInstance()
	if reqInstance == nil {
		return nil, status.Errorf(codes.InvalidArgument, "plugin_instance must be provided")
	}

	name, err := s.parsePluginInstanceName(reqInstance.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.PluginInstance{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	paths := req.GetUpdateMask().GetPaths()
	if len(paths) == 0 {
		proto.Merge(obj, reqInstance)
	} else {
		if err := fields.UpdateByFieldMask(obj, reqInstance, paths); err != nil {
			return nil, err
		}
	}

	obj.UpdateTime = timestamppb.Now()

	s.populateDefaultsForPluginInstance(obj)

	if err := s.storage.Update(ctx, fqn, obj); err != nil {
		return nil, err
	}

	return obj, nil
}

func (s *ApiHubServer) DeletePluginInstance(ctx context.Context, req *pb.DeletePluginInstanceRequest) (*longrunningpb.Operation, error) {
	name, err := s.parsePluginInstanceName(req.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	deleted := &pb.PluginInstance{}
	if err := s.storage.Delete(ctx, fqn, deleted); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	lroPrefix := fmt.Sprintf("projects/%s/locations/%s", name.Project.ID, name.Location)
	lroMetadata := &pb.OperationMetadata{
		CreateTime: timestamppb.New(time.Now()),
		Target:     fqn,
		Verb:       "delete",
		ApiVersion: "v1",
	}
	return s.operations.StartLRO(ctx, lroPrefix, lroMetadata, func() (proto.Message, error) {
		lroMetadata.EndTime = timestamppb.Now()
		return &emptypb.Empty{}, nil
	})
}

func (s *ApiHubServer) ListPluginInstances(ctx context.Context, req *pb.ListPluginInstancesRequest) (*pb.ListPluginInstancesResponse, error) {
	name, err := s.parsePluginInstanceName(req.Parent + "/instances/dummy")
	if err != nil {
		return nil, err
	}

	response := &pb.ListPluginInstancesResponse{}

	findPrefix := "projects/" + name.Project.ID + "/locations/" + name.Location + "/plugins/" + name.PluginName + "/instances/"

	pluginInstanceKind := (&pb.PluginInstance{}).ProtoReflect().Descriptor()
	if err := s.storage.List(ctx, pluginInstanceKind, storage.ListOptions{}, func(obj proto.Message) error {
		item := obj.(*pb.PluginInstance)
		if strings.HasPrefix(item.Name, findPrefix) {
			s.populateDefaultsForPluginInstance(item)
			response.PluginInstances = append(response.PluginInstances, item)
		}
		return nil
	}); err != nil {
		return nil, err
	}

	return response, nil
}

func (s *ApiHubServer) populateDefaultsForPluginInstance(obj *pb.PluginInstance) {
	for _, action := range obj.Actions {
		if action.State == pb.PluginInstanceAction_STATE_UNSPECIFIED {
			action.State = pb.PluginInstanceAction_ENABLED
		}
		if action.CurationConfig == nil {
			action.CurationConfig = &pb.CurationConfig{
				CurationType: pb.CurationType_DEFAULT_CURATION_FOR_API_METADATA,
			}
		}
		if action.ActionStatus == nil {
			action.ActionStatus = &pb.PluginInstanceAction_HubInstanceAction{
				HubInstanceAction: &pb.ExecutionStatus{
					CurrentExecutionState: pb.ExecutionStatus_NOT_RUNNING,
					LastExecution: &pb.ExecutionStatus_LastExecution{
						StartTime: &timestamppb.Timestamp{Seconds: -62135596800},
						EndTime:   &timestamppb.Timestamp{Seconds: -62135596800},
					},
				},
			}
		} else if hubAction := action.GetHubInstanceAction(); hubAction != nil {
			if hubAction.LastExecution == nil {
				hubAction.LastExecution = &pb.ExecutionStatus_LastExecution{
					StartTime: &timestamppb.Timestamp{Seconds: -62135596800},
					EndTime:   &timestamppb.Timestamp{Seconds: -62135596800},
				}
			}
		}
	}
}
