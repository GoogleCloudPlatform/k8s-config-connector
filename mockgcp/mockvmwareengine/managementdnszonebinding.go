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
// proto.service: google.cloud.vmwareengine.v1.VmwareEngine
// proto.message: google.cloud.vmwareengine.v1.ManagementDnsZoneBinding

package mockvmwareengine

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

	pb "cloud.google.com/go/vmwareengine/apiv1/vmwareenginepb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
	longrunningpb "google.golang.org/genproto/googleapis/longrunning"
)

type managementDnsZoneBindingName struct {
	Project                    *projects.ProjectData
	Location                   string
	PrivateCloudID             string
	ManagementDnsZoneBindingID string
}

func (n *managementDnsZoneBindingName) String() string {
	return fmt.Sprintf("projects/%s/locations/%s/privateClouds/%s/managementDnsZoneBindings/%s",
		n.Project.ID, n.Location, n.PrivateCloudID, n.ManagementDnsZoneBindingID)
}

func (s *MockService) parseManagementDnsZoneBindingName(name string) (*managementDnsZoneBindingName, error) {
	tokens := strings.Split(name, "/")

	if len(tokens) == 8 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "privateClouds" && tokens[6] == "managementDnsZoneBindings" {
		project, err := s.Projects.GetProjectByID(tokens[1])
		if err != nil {
			return nil, err
		}

		name := &managementDnsZoneBindingName{
			Project:                    project,
			Location:                   tokens[3],
			PrivateCloudID:             tokens[5],
			ManagementDnsZoneBindingID: tokens[7],
		}

		return name, nil
	}

	return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
}

func (s *VMwareEngineV1) GetManagementDnsZoneBinding(ctx context.Context, req *pb.GetManagementDnsZoneBindingRequest) (*pb.ManagementDnsZoneBinding, error) {
	name, err := s.parseManagementDnsZoneBindingName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.ManagementDnsZoneBinding{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	return obj, nil
}

func (s *VMwareEngineV1) CreateManagementDnsZoneBinding(ctx context.Context, req *pb.CreateManagementDnsZoneBindingRequest) (*longrunningpb.Operation, error) {
	reqName := req.GetParent() + "/managementDnsZoneBindings/" + req.GetManagementDnsZoneBindingId()
	name, err := s.parseManagementDnsZoneBindingName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	now := time.Now()

	obj := proto.Clone(req.GetManagementDnsZoneBinding()).(*pb.ManagementDnsZoneBinding)
	if obj == nil {
		obj = &pb.ManagementDnsZoneBinding{}
	}
	obj.Name = fqn
	obj.CreateTime = timestamppb.New(now)
	obj.UpdateTime = timestamppb.New(now)
	obj.State = pb.ManagementDnsZoneBinding_CREATING
	obj.Uid = "111111111111111111111"

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	prefix := fmt.Sprintf("projects/%s/locations/%s", name.Project.ID, name.Location)
	metadata := &pb.OperationMetadata{
		ApiVersion: "v1",
		CreateTime: timestamppb.New(now),
		Target:     fqn,
		Verb:       "create",
	}

	return s.operations.StartLRO(ctx, prefix, metadata, func() (proto.Message, error) {
		metadata.EndTime = timestamppb.New(now)
		obj.UpdateTime = timestamppb.New(now)
		obj.State = pb.ManagementDnsZoneBinding_ACTIVE
		if err := s.storage.Update(ctx, fqn, obj); err != nil {
			return nil, err
		}
		return obj, nil
	})
}

func (s *VMwareEngineV1) UpdateManagementDnsZoneBinding(ctx context.Context, req *pb.UpdateManagementDnsZoneBindingRequest) (*longrunningpb.Operation, error) {
	reqObj := req.GetManagementDnsZoneBinding()
	if reqObj == nil {
		return nil, status.Errorf(codes.InvalidArgument, "management_dns_zone_binding is required")
	}

	name, err := s.parseManagementDnsZoneBindingName(reqObj.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	now := time.Now()

	obj := &pb.ManagementDnsZoneBinding{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		return nil, err
	}

	paths := req.GetUpdateMask().GetPaths()
	if len(paths) == 0 {
		return nil, status.Errorf(codes.InvalidArgument, "update_mask must be provided")
	}

	for _, path := range paths {
		switch path {
		case "description":
			obj.Description = reqObj.GetDescription()
		case "vpc_network", "vpcNetwork":
			obj.BindNetwork = reqObj.GetBindNetwork()
		case "vmware_engine_network", "vmwareEngineNetwork":
			obj.BindNetwork = reqObj.GetBindNetwork()
		default:
			return nil, status.Errorf(codes.InvalidArgument, "update_mask path %q not valid", path)
		}
	}

	obj.UpdateTime = timestamppb.New(now)

	if err := s.storage.Update(ctx, fqn, obj); err != nil {
		return nil, err
	}

	prefix := fmt.Sprintf("projects/%s/locations/%s", name.Project.ID, name.Location)
	metadata := &pb.OperationMetadata{
		ApiVersion: "v1",
		CreateTime: timestamppb.New(now),
		Target:     fqn,
		Verb:       "update",
	}

	return s.operations.StartLRO(ctx, prefix, metadata, func() (proto.Message, error) {
		metadata.EndTime = timestamppb.New(now)
		obj.UpdateTime = timestamppb.New(now)
		obj.State = pb.ManagementDnsZoneBinding_ACTIVE
		if err := s.storage.Update(ctx, fqn, obj); err != nil {
			return nil, err
		}
		return obj, nil
	})
}

func (s *VMwareEngineV1) DeleteManagementDnsZoneBinding(ctx context.Context, req *pb.DeleteManagementDnsZoneBindingRequest) (*longrunningpb.Operation, error) {
	name, err := s.parseManagementDnsZoneBindingName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	now := time.Now()

	obj := &pb.ManagementDnsZoneBinding{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		return nil, err
	}

	if err := s.storage.Delete(ctx, fqn, &pb.ManagementDnsZoneBinding{}); err != nil {
		return nil, err
	}

	prefix := fmt.Sprintf("projects/%s/locations/%s", name.Project.ID, name.Location)
	metadata := &pb.OperationMetadata{
		ApiVersion: "v1",
		CreateTime: timestamppb.New(now),
		Target:     fqn,
		Verb:       "delete",
	}

	return s.operations.StartLRO(ctx, prefix, metadata, func() (proto.Message, error) {
		metadata.EndTime = timestamppb.New(now)
		return &emptypb.Empty{}, nil
	})
}

func (s *VMwareEngineV1) ListManagementDnsZoneBindings(ctx context.Context, req *pb.ListManagementDnsZoneBindingsRequest) (*pb.ListManagementDnsZoneBindingsResponse, error) {
	parent := req.GetParent()
	tokens := strings.Split(parent, "/")
	if len(tokens) != 6 || tokens[0] != "projects" || tokens[2] != "locations" || tokens[4] != "privateClouds" {
		return nil, status.Errorf(codes.InvalidArgument, "parent %q is not valid", parent)
	}

	response := &pb.ListManagementDnsZoneBindingsResponse{}
	findPrefix := parent + "/managementDnsZoneBindings/"

	var keys []string
	bindingKind := (&pb.ManagementDnsZoneBinding{}).ProtoReflect().Descriptor()
	if err := s.storage.List(ctx, bindingKind, storage.ListOptions{
		Prefix: findPrefix,
	}, func(obj proto.Message) error {
		item := obj.(*pb.ManagementDnsZoneBinding)
		keys = append(keys, item.GetName())
		return nil
	}); err != nil {
		return nil, err
	}

	for _, k := range keys {
		item := &pb.ManagementDnsZoneBinding{}
		if err := s.storage.Get(ctx, k, item); err != nil {
			return nil, err
		}
		response.ManagementDnsZoneBindings = append(response.ManagementDnsZoneBindings, item)
	}

	return response, nil
}
