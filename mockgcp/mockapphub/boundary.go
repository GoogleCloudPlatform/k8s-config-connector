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
// proto.service: google.cloud.apphub.v1.AppHub
// proto.message: google.cloud.apphub.v1.Boundary

package mockapphub

import (
	"context"
	"fmt"
	"strings"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "cloud.google.com/go/apphub/apiv1/apphubpb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	longrunningpb "google.golang.org/genproto/googleapis/longrunning"
)

func (s *AppHubV1Service) GetBoundary(ctx context.Context, req *pb.GetBoundaryRequest) (*pb.Boundary, error) {
	name, err := s.parseBoundaryName(req.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.Boundary{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			// On real GCP, Boundary is a singleton per project/location that exists by default.
			now := time.Now()
			obj = &pb.Boundary{
				Name: fqn,
				Scope: &pb.Boundary_CrmNode{
					CrmNode: fmt.Sprintf("projects/%s", name.Project.ID),
				},
				Type:       pb.Boundary_AUTOMATIC,
				CreateTime: timestamppb.New(now),
				UpdateTime: timestamppb.New(now),
			}
			if err := s.storage.Create(ctx, fqn, obj); err != nil {
				return nil, err
			}
			return obj, nil
		}
		return nil, err
	}

	return obj, nil
}

func (s *AppHubV1Service) UpdateBoundary(ctx context.Context, req *pb.UpdateBoundaryRequest) (*longrunningpb.Operation, error) {
	reqBoundary := req.GetBoundary()
	if reqBoundary == nil {
		return nil, status.Errorf(codes.InvalidArgument, "boundary is required")
	}

	name, err := s.parseBoundaryName(reqBoundary.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.Boundary{}
	exists := true
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			exists = false
			now := time.Now()
			obj = &pb.Boundary{
				Name: fqn,
				Scope: &pb.Boundary_CrmNode{
					CrmNode: fmt.Sprintf("projects/%s", name.Project.ID),
				},
				Type:       pb.Boundary_AUTOMATIC,
				CreateTime: timestamppb.New(now),
				UpdateTime: timestamppb.New(now),
			}
		} else {
			return nil, err
		}
	}

	paths := req.GetUpdateMask().GetPaths()
	if len(paths) == 0 {
		obj.Scope = reqBoundary.GetScope()
	} else {
		for _, path := range paths {
			switch path {
			case "crmNode", "crm_node":
				obj.Scope = reqBoundary.GetScope()
			default:
				return nil, status.Errorf(codes.InvalidArgument, "unsupported update_mask path %q", path)
			}
		}
	}

	obj.UpdateTime = timestamppb.New(time.Now())

	if exists {
		if err := s.storage.Update(ctx, fqn, obj); err != nil {
			return nil, err
		}
	} else {
		if err := s.storage.Create(ctx, fqn, obj); err != nil {
			return nil, err
		}
	}

	prefix := fmt.Sprintf("projects/%s/locations/%s", name.Project.ID, name.Location)
	lroMetadata := &pb.OperationMetadata{
		Target:     name.String(),
		Verb:       "update",
		ApiVersion: "v1",
		CreateTime: timestamppb.New(time.Now()),
	}
	return s.operations.StartLRO(ctx, prefix, lroMetadata, func() (proto.Message, error) {
		lroMetadata.EndTime = timestamppb.Now()
		return obj, nil
	})
}

type boundaryName struct {
	Project  *projects.ProjectData
	Location string
}

func (n *boundaryName) String() string {
	return fmt.Sprintf("projects/%s/locations/%s/boundary", n.Project.ID, n.Location)
}

func (s *AppHubV1Service) parseBoundaryName(name string) (*boundaryName, error) {
	tokens := strings.Split(name, "/")

	if len(tokens) == 5 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "boundary" {
		project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
		if err != nil {
			return nil, err
		}

		name := &boundaryName{
			Project:  project,
			Location: tokens[3],
		}

		return name, nil
	}

	return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
}
