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

	pb "cloud.google.com/go/apihub/apiv1/apihubpb"
	"cloud.google.com/go/longrunning/autogen/longrunningpb"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func (s *ApiHubServer) GetPlugin(ctx context.Context, req *pb.GetPluginRequest) (*pb.Plugin, error) {
	name, err := s.parsePluginName(req.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.Plugin{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource %q was not found", fqn)
		}
		return nil, err
	}

	return obj, nil
}

func (s *ApiHubServer) CreatePlugin(ctx context.Context, req *pb.CreatePluginRequest) (*pb.Plugin, error) {
	reqName := req.Parent + "/plugins/" + req.PluginId
	name, err := s.parsePluginName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := proto.Clone(req.Plugin).(*pb.Plugin)
	obj.Name = fqn

	now := timestamppb.Now()
	obj.CreateTime = now
	obj.UpdateTime = now
	obj.OwnershipType = pb.Plugin_USER_OWNED

	if obj.ConfigTemplate == nil {
		obj.ConfigTemplate = &pb.Plugin_ConfigTemplate{}
	}
	if obj.ConfigTemplate.AuthConfigTemplate == nil {
		obj.ConfigTemplate.AuthConfigTemplate = &pb.Plugin_ConfigTemplate_AuthConfigTemplate{}
	}
	if obj.ConfigTemplate.AuthConfigTemplate.ServiceAccount == nil {
		obj.ConfigTemplate.AuthConfigTemplate.ServiceAccount = &pb.GoogleServiceAccountConfig{}
	}
	if obj.HostingService == nil {
		obj.HostingService = &pb.Plugin_HostingService{}
	}
	if obj.Documentation == nil {
		obj.Documentation = &pb.Documentation{}
	}

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	return obj, nil
}

func (s *ApiHubServer) DeletePlugin(ctx context.Context, req *pb.DeletePluginRequest) (*longrunningpb.Operation, error) {
	name, err := s.parsePluginName(req.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	oldObj := &pb.Plugin{}
	if err := s.storage.Delete(ctx, fqn, oldObj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource %q was not found", fqn)
		}
		return nil, err
	}

	lroPrefix := fmt.Sprintf("projects/%s/locations/%s", name.Project.ID, name.Location)
	now := timestamppb.Now()
	metadata := &pb.OperationMetadata{
		ApiVersion:            "v1",
		CreateTime:            now,
		RequestedCancellation: false,
		Target:                fqn,
		Verb:                  "delete",
	}

	return s.operations.StartLRO(ctx, lroPrefix, metadata, func() (proto.Message, error) {
		metadata.EndTime = timestamppb.Now()
		return &emptypb.Empty{}, nil
	})
}
