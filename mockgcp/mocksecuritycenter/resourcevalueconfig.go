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
// proto.service: google.cloud.securitycenter.v1.SecurityCenter
// proto.message: google.cloud.securitycenter.v1.ResourceValueConfig

package mocksecuritycenter

import (
	"context"
	"fmt"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "cloud.google.com/go/securitycenter/apiv1/securitycenterpb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
)

type resourceValueConfigName struct {
	Organization string
	ID           string
}

func (s *SecurityCenterServer) parseResourceValueConfigName(name string) (*resourceValueConfigName, error) {
	name = strings.TrimPrefix(name, "/")
	name = strings.TrimPrefix(name, "v1/")
	tokens := strings.Split(name, "/")
	if len(tokens) == 4 && tokens[0] == "organizations" && tokens[2] == "resourceValueConfigs" {
		return &resourceValueConfigName{
			Organization: tokens[1],
			ID:           tokens[3],
		}, nil
	}
	if len(tokens) == 6 && tokens[0] == "organizations" && tokens[2] == "locations" && tokens[4] == "resourceValueConfigs" {
		return &resourceValueConfigName{
			Organization: tokens[1],
			ID:           tokens[5],
		}, nil
	}
	return nil, status.Errorf(codes.InvalidArgument, "name %q is not a valid resource value config name", name)
}

func (n *resourceValueConfigName) String() string {
	return fmt.Sprintf("organizations/%s/resourceValueConfigs/%s", n.Organization, n.ID)
}

func (s *SecurityCenterServer) parseResourceValueConfigParent(parent string) (string, error) {
	parent = strings.TrimPrefix(parent, "/")
	parent = strings.TrimPrefix(parent, "v1/")
	tokens := strings.Split(parent, "/")
	if len(tokens) == 2 && tokens[0] == "organizations" {
		return tokens[1], nil
	}
	if len(tokens) == 4 && tokens[0] == "organizations" && tokens[2] == "locations" {
		return tokens[1], nil
	}
	return "", status.Errorf(codes.InvalidArgument, "parent %q is not a valid organization parent", parent)
}

func (s *SecurityCenterServer) BatchCreateResourceValueConfigs(ctx context.Context, req *pb.BatchCreateResourceValueConfigsRequest) (*pb.BatchCreateResourceValueConfigsResponse, error) {
	parentOrg, err := s.parseResourceValueConfigParent(req.GetParent())
	if err != nil {
		return nil, err
	}

	response := &pb.BatchCreateResourceValueConfigsResponse{}
	for _, createReq := range req.GetRequests() {
		rvc := createReq.GetResourceValueConfig()
		if rvc == nil {
			return nil, status.Errorf(codes.InvalidArgument, "resource_value_config is required in request")
		}

		var id string
		if rvc.GetName() != "" {
			parsed, err := s.parseResourceValueConfigName(rvc.GetName())
			if err == nil {
				id = parsed.ID
			} else {
				id = rvc.GetName()
			}
		}
		if id == "" {
			return nil, status.Errorf(codes.InvalidArgument, "resource_value_config name is required")
		}

		fqn := fmt.Sprintf("organizations/%s/resourceValueConfigs/%s", parentOrg, id)

		obj := proto.Clone(rvc).(*pb.ResourceValueConfig)
		obj.Name = fqn
		obj.CreateTime = timestamppb.Now()

		if err := s.storage.Create(ctx, fqn, obj); err != nil {
			return nil, err
		}

		response.ResourceValueConfigs = append(response.ResourceValueConfigs, proto.Clone(obj).(*pb.ResourceValueConfig))
	}

	return response, nil
}

func (s *SecurityCenterServer) GetResourceValueConfig(ctx context.Context, req *pb.GetResourceValueConfigRequest) (*pb.ResourceValueConfig, error) {
	name, err := s.parseResourceValueConfigName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.ResourceValueConfig{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		return nil, err
	}

	return obj, nil
}

func (s *SecurityCenterServer) UpdateResourceValueConfig(ctx context.Context, req *pb.UpdateResourceValueConfigRequest) (*pb.ResourceValueConfig, error) {
	rvc := req.GetResourceValueConfig()
	if rvc == nil {
		return nil, status.Errorf(codes.InvalidArgument, "resource_value_config is required")
	}

	name, err := s.parseResourceValueConfigName(rvc.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.ResourceValueConfig{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		return nil, err
	}

	paths := req.GetUpdateMask().GetPaths()
	if len(paths) == 0 {
		obj.ResourceValue = rvc.GetResourceValue()
		obj.TagValues = rvc.GetTagValues()
		obj.ResourceType = rvc.GetResourceType()
		obj.Scope = rvc.GetScope()
		obj.ResourceLabelsSelector = rvc.GetResourceLabelsSelector()
		obj.Description = rvc.GetDescription()
		obj.CloudProvider = rvc.GetCloudProvider()
		obj.SensitiveDataProtectionMapping = rvc.GetSensitiveDataProtectionMapping()
	} else {
		for _, path := range paths {
			switch path {
			case "resource_value", "resourceValue":
				obj.ResourceValue = rvc.GetResourceValue()
			case "tag_values", "tagValues":
				obj.TagValues = rvc.GetTagValues()
			case "resource_type", "resourceType":
				obj.ResourceType = rvc.GetResourceType()
			case "scope":
				obj.Scope = rvc.GetScope()
			case "resource_labels_selector", "resourceLabelsSelector":
				obj.ResourceLabelsSelector = rvc.GetResourceLabelsSelector()
			case "description":
				obj.Description = rvc.GetDescription()
			case "cloud_provider", "cloudProvider":
				obj.CloudProvider = rvc.GetCloudProvider()
			case "sensitive_data_protection_mapping", "sensitiveDataProtectionMapping":
				obj.SensitiveDataProtectionMapping = rvc.GetSensitiveDataProtectionMapping()
			default:
				return nil, status.Errorf(codes.InvalidArgument, "update_mask path %q not supported", path)
			}
		}
	}

	obj.UpdateTime = timestamppb.Now()

	if err := s.storage.Update(ctx, fqn, obj); err != nil {
		return nil, err
	}

	return obj, nil
}

func (s *SecurityCenterServer) DeleteResourceValueConfig(ctx context.Context, req *pb.DeleteResourceValueConfigRequest) (*emptypb.Empty, error) {
	name, err := s.parseResourceValueConfigName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	deletedObj := &pb.ResourceValueConfig{}
	if err := s.storage.Delete(ctx, fqn, deletedObj); err != nil {
		return nil, err
	}

	return &emptypb.Empty{}, nil
}

func (s *SecurityCenterServer) ListResourceValueConfigs(ctx context.Context, req *pb.ListResourceValueConfigsRequest) (*pb.ListResourceValueConfigsResponse, error) {
	parentOrg, err := s.parseResourceValueConfigParent(req.GetParent())
	if err != nil {
		return nil, err
	}

	prefix := fmt.Sprintf("organizations/%s/resourceValueConfigs/", parentOrg)

	response := &pb.ListResourceValueConfigsResponse{}
	kind := (&pb.ResourceValueConfig{}).ProtoReflect().Descriptor()
	if err := s.storage.List(ctx, kind, storage.ListOptions{Prefix: prefix}, func(obj proto.Message) error {
		item := obj.(*pb.ResourceValueConfig)
		response.ResourceValueConfigs = append(response.ResourceValueConfigs, proto.Clone(item).(*pb.ResourceValueConfig))
		return nil
	}); err != nil {
		return nil, err
	}

	return response, nil
}
