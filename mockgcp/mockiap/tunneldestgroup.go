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
// proto.service: google.cloud.iap.v1.IdentityAwareProxyAdminService
// proto.message: google.cloud.iap.v1.TunnelDestGroup

package mockiap

import (
	"context"
	"fmt"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	emptypb "google.golang.org/protobuf/types/known/emptypb"

	pb "cloud.google.com/go/iap/apiv1/iappb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/fields"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
)

type destGroupName struct {
	Project   *projects.ProjectData
	Location  string
	DestGroup string
}

func (n *destGroupName) String() string {
	return fmt.Sprintf("projects/%d/iap_tunnel/locations/%s/destGroups/%s", n.Project.Number, n.Location, n.DestGroup)
}

func (s *MockService) parseDestGroupName(name string) (*destGroupName, error) {
	tokens := strings.Split(name, "/")
	if len(tokens) == 7 && tokens[0] == "projects" && tokens[2] == "iap_tunnel" && tokens[3] == "locations" && tokens[5] == "destGroups" {
		// Format: projects/{project}/iap_tunnel/locations/{location}/destGroups/{destGroup}
		project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
		if err != nil {
			return nil, status.Errorf(codes.NotFound, "project %q not found", tokens[1])
		}
		return &destGroupName{
			Project:   project,
			Location:  tokens[4],
			DestGroup: tokens[6],
		}, nil
	}
	return nil, status.Errorf(codes.InvalidArgument, "invalid destGroup name format: %q", name)
}

// CreateTunnelDestGroup creates a new TunnelDestGroup.
func (s *IdentityAwareProxyAdminService) CreateTunnelDestGroup(ctx context.Context, req *pb.CreateTunnelDestGroupRequest) (*pb.TunnelDestGroup, error) {
	destGroupID := req.GetTunnelDestGroupId()
	if destGroupID == "" {
		return nil, status.Errorf(codes.InvalidArgument, "tunnel_dest_group_id is required")
	}

	name, err := s.parseDestGroupName(req.GetParent() + "/destGroups/" + destGroupID)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	existing := &pb.TunnelDestGroup{}
	if err := s.storage.Get(ctx, fqn, existing); err == nil {
		return nil, status.Errorf(codes.AlreadyExists, "TunnelDestGroup %q already exists", fqn)
	} else if status.Code(err) != codes.NotFound {
		return nil, status.Errorf(codes.Internal, "failed to check for existing TunnelDestGroup: %v", err)
	}

	obj := proto.CloneOf(req.GetTunnelDestGroup())
	obj.Name = name.String()

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, status.Errorf(codes.Internal, "failed to create TunnelDestGroup: %v", err)
	}

	return obj, nil
}

// GetTunnelDestGroup retrieves an existing TunnelDestGroup.
func (s *IdentityAwareProxyAdminService) GetTunnelDestGroup(ctx context.Context, req *pb.GetTunnelDestGroupRequest) (*pb.TunnelDestGroup, error) {
	name, err := s.parseDestGroupName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.TunnelDestGroup{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "TunnelDestGroup %q not found", name.String())
		}
		return nil, status.Errorf(codes.Internal, "failed to get TunnelDestGroup: %v", err)
	}

	return obj, nil
}

// UpdateTunnelDestGroup updates an existing TunnelDestGroup.
func (s *IdentityAwareProxyAdminService) UpdateTunnelDestGroup(ctx context.Context, req *pb.UpdateTunnelDestGroupRequest) (*pb.TunnelDestGroup, error) {
	reqObj := req.GetTunnelDestGroup()
	if reqObj == nil {
		return nil, status.Errorf(codes.InvalidArgument, "tunnel_dest_group is required")
	}

	name, err := s.parseDestGroupName(reqObj.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.TunnelDestGroup{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "TunnelDestGroup %q not found", fqn)
		}
		return nil, status.Errorf(codes.Internal, "failed to get TunnelDestGroup: %v", err)
	}

	paths := req.GetUpdateMask().GetPaths()
	if len(paths) == 0 {
		proto.Merge(obj, reqObj)
	} else {
		if err := fields.UpdateByFieldMask(obj, reqObj, paths); err != nil {
			return nil, status.Errorf(codes.Internal, "failed to update fields: %v", err)
		}
	}
	obj.Name = fqn

	if err := s.storage.Update(ctx, fqn, obj); err != nil {
		return nil, status.Errorf(codes.Internal, "failed to update TunnelDestGroup: %v", err)
	}

	return obj, nil
}

// DeleteTunnelDestGroup deletes an existing TunnelDestGroup.
func (s *IdentityAwareProxyAdminService) DeleteTunnelDestGroup(ctx context.Context, req *pb.DeleteTunnelDestGroupRequest) (*emptypb.Empty, error) {
	name, err := s.parseDestGroupName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.TunnelDestGroup{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "TunnelDestGroup %q not found", fqn)
		}
		return nil, status.Errorf(codes.Internal, "failed to get TunnelDestGroup: %v", err)
	}

	if err := s.storage.Delete(ctx, fqn, obj); err != nil {
		return nil, status.Errorf(codes.Internal, "failed to delete TunnelDestGroup: %v", err)
	}

	return &emptypb.Empty{}, nil
}

// ListTunnelDestGroups lists TunnelDestGroups for a project and location.
func (s *IdentityAwareProxyAdminService) ListTunnelDestGroups(ctx context.Context, req *pb.ListTunnelDestGroupsRequest) (*pb.ListTunnelDestGroupsResponse, error) {
	name, err := s.parseDestGroupName(req.GetParent() + "/destGroups/dummy")
	if err != nil {
		return nil, err
	}

	prefix := strings.TrimSuffix(name.String(), "dummy")

	response := &pb.ListTunnelDestGroupsResponse{}

	kind := (&pb.TunnelDestGroup{}).ProtoReflect().Descriptor()
	if err := s.storage.List(ctx, kind, storage.ListOptions{Prefix: prefix}, func(obj proto.Message) error {
		destGroup := obj.(*pb.TunnelDestGroup)
		response.TunnelDestGroups = append(response.TunnelDestGroups, destGroup)
		return nil
	}); err != nil {
		return nil, err
	}

	return response, nil
}
