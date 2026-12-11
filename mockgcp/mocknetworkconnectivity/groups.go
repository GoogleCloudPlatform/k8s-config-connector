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
// proto.service: google.cloud.networkconnectivity.v1.HubService
// proto.message: google.cloud.networkconnectivity.v1.Group

package mocknetworkconnectivity

import (
	"context"
	"fmt"
	"strings"
	"time"

	"cloud.google.com/go/longrunning/autogen/longrunningpb"
	networkconnectivitypb "cloud.google.com/go/networkconnectivity/apiv1/networkconnectivitypb"
	pb "github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/generated/mockgcp/cloud/networkconnectivity/v1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type groupsServer struct {
	*MockService
	networkconnectivitypb.UnimplementedHubServiceServer
}

func (s *groupsServer) getOrCreateDefaultGroup(ctx context.Context, name *groupName) (*networkconnectivitypb.Group, error) {
	fqn := name.String()
	obj := &networkconnectivitypb.Group{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			// Under real GCP, querying or modifying a group under a non-existent Hub returns NotFound.
			hubFQN := fmt.Sprintf("projects/%s/locations/global/hubs/%s", name.Project.ID, name.HubID)
			hubObj := &pb.Hub{}
			if err := s.storage.Get(ctx, hubFQN, hubObj); err != nil {
				if status.Code(err) == codes.NotFound {
					return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", hubFQN)
				}
				return nil, err
			}

			// Auto-create default group if this is the "default" group
			if name.GroupID == "default" {
				now := time.Now()
				obj.Name = name.String()
				obj.CreateTime = timestamppb.New(now)
				obj.UpdateTime = timestamppb.New(now)
				obj.State = networkconnectivitypb.State_ACTIVE
				obj.Uid = "0123456789abcdef"
				obj.RouteTable = fmt.Sprintf("projects/%s/locations/global/hubs/%s/routeTables/default", name.Project.ID, name.HubID)
				obj.AutoAccept = &networkconnectivitypb.AutoAccept{
					AutoAcceptProjects: []string{
						name.Project.ID,
					},
				}
				if err := s.storage.Create(ctx, fqn, obj); err != nil {
					return nil, err
				}
				return obj, nil
			}
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}
	return obj, nil
}

func (s *groupsServer) GetGroup(ctx context.Context, req *networkconnectivitypb.GetGroupRequest) (*networkconnectivitypb.Group, error) {
	name, err := s.parseGroupName(req.GetName())
	if err != nil {
		return nil, err
	}

	obj, err := s.getOrCreateDefaultGroup(ctx, name)
	if err != nil {
		return nil, err
	}

	return obj, nil
}

func (s *groupsServer) UpdateGroup(ctx context.Context, req *networkconnectivitypb.UpdateGroupRequest) (*longrunningpb.Operation, error) {
	reqResource := req.GetGroup()
	if reqResource == nil {
		return nil, status.Errorf(codes.InvalidArgument, "group is required")
	}

	name, err := s.parseGroupName(reqResource.GetName())
	if err != nil {
		return nil, err
	}
	fqn := name.String()

	obj, err := s.getOrCreateDefaultGroup(ctx, name)
	if err != nil {
		return nil, err
	}

	now := time.Now()
	obj.UpdateTime = timestamppb.New(now)

	if mask := req.GetUpdateMask(); mask != nil {
		for _, path := range mask.GetPaths() {
			switch path {
			case "description":
				obj.Description = reqResource.GetDescription()
			case "labels":
				obj.Labels = reqResource.GetLabels()
			case "auto_accept.auto_accept_projects", "autoAccept.autoAcceptProjects":
				if reqResource.GetAutoAccept() != nil {
					obj.AutoAccept = proto.Clone(reqResource.GetAutoAccept()).(*networkconnectivitypb.AutoAccept)
				} else {
					obj.AutoAccept = nil
				}
			default:
				return nil, status.Errorf(codes.InvalidArgument, "update_mask path %q not supported", path)
			}
		}
	} else {
		obj.Description = reqResource.GetDescription()
		obj.Labels = reqResource.GetLabels()
		if reqResource.GetAutoAccept() != nil {
			obj.AutoAccept = proto.Clone(reqResource.GetAutoAccept()).(*networkconnectivitypb.AutoAccept)
		}
	}

	if err := s.storage.Update(ctx, fqn, obj); err != nil {
		return nil, err
	}

	metadata := &networkconnectivitypb.OperationMetadata{
		ApiVersion: "v1",
		CreateTime: timestamppb.New(now),
		Target:     name.String(),
		Verb:       "update",
	}
	prefix := fmt.Sprintf("projects/%s/locations/global", name.Project.ID)
	return s.operations.StartLRO(ctx, prefix, metadata, func() (proto.Message, error) {
		metadata.EndTime = timestamppb.Now()
		lroObj := proto.Clone(obj).(*networkconnectivitypb.Group)
		lroObj.RouteTable = fmt.Sprintf("projects/%d/locations/global/hubs/%s/routeTables/%s", name.Project.Number, name.HubID, name.GroupID)
		return lroObj, nil
	})
}

func (s *groupsServer) ListGroups(ctx context.Context, req *networkconnectivitypb.ListGroupsRequest) (*networkconnectivitypb.ListGroupsResponse, error) {
	tokens := strings.Split(req.GetParent(), "/")
	if len(tokens) != 6 || tokens[0] != "projects" || tokens[2] != "locations" || tokens[3] != "global" || tokens[4] != "hubs" {
		return nil, status.Errorf(codes.InvalidArgument, "parent %q is not valid", req.GetParent())
	}
	project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
	if err != nil {
		return nil, err
	}

	findPrefix := fmt.Sprintf("projects/%s/locations/global/hubs/%s/groups/", project.ID, tokens[5])

	response := &networkconnectivitypb.ListGroupsResponse{}
	kind := (&networkconnectivitypb.Group{}).ProtoReflect().Descriptor()
	if err := s.storage.List(ctx, kind, storage.ListOptions{Prefix: findPrefix}, func(obj proto.Message) error {
		cloned := proto.Clone(obj).(*networkconnectivitypb.Group)
		response.Groups = append(response.Groups, cloned)
		return nil
	}); err != nil {
		return nil, err
	}

	return response, nil
}
