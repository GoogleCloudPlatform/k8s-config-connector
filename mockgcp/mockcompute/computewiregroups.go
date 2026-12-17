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
// proto.service: google.cloud.compute.v1.WireGroups
// proto.message: google.cloud.compute.v1.WireGroup

package mockcompute

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	pb "github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/generated/mockgcp/cloud/compute/v1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
)

type wireGroups struct {
	*MockService
	pb.UnimplementedWireGroupsServer
}

func (s *wireGroups) populateDefaults(obj *pb.WireGroup) {
	if obj.Reconciling == nil {
		obj.Reconciling = PtrTo(false)
	}
}

func (s *wireGroups) Get(ctx context.Context, req *pb.GetWireGroupRequest) (*pb.WireGroup, error) {
	reqName := fmt.Sprintf("projects/%s/global/crossSiteNetworks/%s/wireGroups/%s", req.GetProject(), req.GetCrossSiteNetwork(), req.GetWireGroup())
	name, err := s.parseWireGroupName(reqName)
	if err != nil {
		return nil, err
	}
	fqn := name.String()

	obj := &pb.WireGroup{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "The resource '%s' was not found", fqn)
		}
		return nil, err
	}

	s.populateDefaults(obj)

	return obj, nil
}

func (s *wireGroups) Insert(ctx context.Context, req *pb.InsertWireGroupRequest) (*pb.Operation, error) {
	parentReqName := fmt.Sprintf("projects/%s/global/crossSiteNetworks/%s", req.GetProject(), req.GetCrossSiteNetwork())
	parentName, err := s.parseCrossSiteNetworkName(parentReqName)
	if err != nil {
		return nil, err
	}
	parentObj := &pb.CrossSiteNetwork{}
	if err := s.storage.Get(ctx, parentName.String(), parentObj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "The resource '%s' was not found", parentName.String())
		}
		return nil, err
	}

	reqName := fmt.Sprintf("projects/%s/global/crossSiteNetworks/%s/wireGroups/%s", req.GetProject(), req.GetCrossSiteNetwork(), req.GetWireGroupResource().GetName())
	name, err := s.parseWireGroupName(reqName)
	if err != nil {
		return nil, err
	}
	fqn := name.String()

	obj := proto.CloneOf(req.GetWireGroupResource())
	obj.Id = proto.Uint64(s.generateID())
	obj.SelfLink = PtrTo(BuildComputeSelfLink(ctx, fqn))
	obj.Kind = PtrTo("compute#wireGroup")
	obj.CreationTimestamp = PtrTo(s.nowString())
	s.populateDefaults(obj)

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	op := &pb.Operation{
		OperationType: PtrTo("insert"),
		TargetId:      obj.Id,
		TargetLink:    obj.SelfLink,
		User:          PtrTo("user@example.com"),
	}
	return s.computeOperations.startGlobalLRO(ctx, name.Project.ID, op, func() (proto.Message, error) {
		return obj, nil
	})
}

func (s *wireGroups) Delete(ctx context.Context, req *pb.DeleteWireGroupRequest) (*pb.Operation, error) {
	reqName := fmt.Sprintf("projects/%s/global/crossSiteNetworks/%s/wireGroups/%s", req.GetProject(), req.GetCrossSiteNetwork(), req.GetWireGroup())
	name, err := s.parseWireGroupName(reqName)
	if err != nil {
		return nil, err
	}
	fqn := name.String()

	deleted := &pb.WireGroup{}
	if err := s.storage.Delete(ctx, fqn, deleted); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "The resource '%s' was not found", fqn)
		}
		return nil, err
	}

	op := &pb.Operation{
		OperationType: PtrTo("delete"),
		TargetId:      deleted.Id,
		TargetLink:    deleted.SelfLink,
		User:          PtrTo("user@example.com"),
	}
	return s.computeOperations.startGlobalLRO(ctx, name.Project.ID, op, func() (proto.Message, error) {
		return &emptypb.Empty{}, nil
	})
}

func (s *wireGroups) Patch(ctx context.Context, req *pb.PatchWireGroupRequest) (*pb.Operation, error) {
	reqName := fmt.Sprintf("projects/%s/global/crossSiteNetworks/%s/wireGroups/%s", req.GetProject(), req.GetCrossSiteNetwork(), req.GetWireGroup())
	name, err := s.parseWireGroupName(reqName)
	if err != nil {
		return nil, err
	}
	fqn := name.String()

	obj := &pb.WireGroup{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "The resource '%s' was not found", fqn)
		}
		return nil, err
	}

	reqObj := req.GetWireGroupResource()
	if updateMask := req.GetUpdateMask(); updateMask != "" {
		for _, path := range strings.Split(updateMask, ",") {
			switch path {
			case "admin_enabled", "adminEnabled":
				obj.AdminEnabled = reqObj.AdminEnabled
			case "description":
				obj.Description = reqObj.Description
			case "wire_properties", "wireProperties":
				obj.WireProperties = reqObj.WireProperties
			case "endpoints":
				obj.Endpoints = reqObj.Endpoints
			default:
				return nil, status.Errorf(codes.InvalidArgument, "update_mask path %q not supported", path)
			}
		}
	} else {
		if reqObj.AdminEnabled != nil {
			obj.AdminEnabled = reqObj.AdminEnabled
		}
		if reqObj.Description != nil {
			obj.Description = reqObj.Description
		}
		if reqObj.WireProperties != nil {
			obj.WireProperties = reqObj.WireProperties
		}
		if reqObj.Endpoints != nil {
			obj.Endpoints = reqObj.Endpoints
		}
	}

	s.populateDefaults(obj)

	if err := s.storage.Update(ctx, fqn, obj); err != nil {
		return nil, err
	}

	op := &pb.Operation{
		OperationType: PtrTo("patch"),
		TargetId:      obj.Id,
		TargetLink:    obj.SelfLink,
		User:          PtrTo("user@example.com"),
	}
	return s.computeOperations.startGlobalLRO(ctx, name.Project.ID, op, func() (proto.Message, error) {
		return obj, nil
	})
}

func (s *wireGroups) List(ctx context.Context, req *pb.ListWireGroupsRequest) (*pb.WireGroupList, error) {
	project, err := s.Projects.GetProjectByID(req.GetProject())
	if err != nil {
		return nil, err
	}

	findPrefix := fmt.Sprintf("projects/%s/global/crossSiteNetworks/%s/wireGroups/", project.ID, req.GetCrossSiteNetwork())
	response := &pb.WireGroupList{
		Id:       PtrTo(strconv.FormatUint(s.generateID(), 10)),
		Kind:     PtrTo("compute#wireGroupList"),
		SelfLink: PtrTo(BuildComputeSelfLink(ctx, fmt.Sprintf("projects/%s/global/crossSiteNetworks/%s/wireGroups", project.ID, req.GetCrossSiteNetwork()))),
	}

	findKind := (&pb.WireGroup{}).ProtoReflect().Descriptor()
	if err := s.storage.List(ctx, findKind, storage.ListOptions{Prefix: findPrefix}, func(obj proto.Message) error {
		wireGroup := obj.(*pb.WireGroup)
		s.populateDefaults(wireGroup)
		response.Items = append(response.Items, wireGroup)
		return nil
	}); err != nil {
		return nil, err
	}

	return response, nil
}

type wireGroupName struct {
	Project          *projects.ProjectData
	CrossSiteNetwork string
	Name             string
}

func (n *wireGroupName) String() string {
	return "projects/" + n.Project.ID + "/global/crossSiteNetworks/" + n.CrossSiteNetwork + "/wireGroups/" + n.Name
}

func (s *MockService) parseWireGroupName(name string) (*wireGroupName, error) {
	tokens := strings.Split(name, "/")

	if len(tokens) == 7 && tokens[0] == "projects" && tokens[2] == "global" && tokens[3] == "crossSiteNetworks" && tokens[5] == "wireGroups" {
		project, err := s.Projects.GetProjectByID(tokens[1])
		if err != nil {
			return nil, err
		}

		name := &wireGroupName{
			Project:          project,
			CrossSiteNetwork: tokens[4],
			Name:             tokens[6],
		}

		return name, nil
	} else {
		return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
	}
}
