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

package mockdlp

import (
	"context"
	"fmt"
	"strings"
	"time"

	pb "cloud.google.com/go/dlp/apiv2/dlppb"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	emptypb "google.golang.org/protobuf/types/known/emptypb"
	timestamppb "google.golang.org/protobuf/types/known/timestamppb"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/fields"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
)

type discoveryConfigName struct {
	Project           *projects.ProjectData
	Location          string
	DiscoveryConfigID string
}

func (n *discoveryConfigName) String() string {
	return "projects/" + n.Project.ID + "/locations/" + n.Location + "/discoveryConfigs/" + n.DiscoveryConfigID
}

func (s *dlpServiceServer) parseDiscoveryConfigName(name string) (*discoveryConfigName, error) {
	tokens := strings.Split(name, "/")
	if len(tokens) == 6 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "discoveryConfigs" {
		projectName, err := projects.ParseProjectName("projects/" + tokens[1])
		if err != nil {
			return nil, err
		}

		project, err := s.Projects.GetProject(projectName)
		if err != nil {
			return nil, err
		}

		return &discoveryConfigName{
			Project:           project,
			Location:          tokens[3],
			DiscoveryConfigID: tokens[5],
		}, nil
	}
	return nil, status.Errorf(
		codes.InvalidArgument,
		"name %q is not valid. expected format is projects/<projectID>/locations/<location>/discoveryConfigs/<discoveryConfigID>",
		name,
	)
}

func (s *dlpServiceServer) CreateDiscoveryConfig(ctx context.Context, req *pb.CreateDiscoveryConfigRequest) (*pb.DiscoveryConfig, error) {
	parent, err := s.parseParent(req.GetParent())
	if err != nil {
		return nil, err
	}

	configID := req.GetConfigId()
	if configID == "" {
		configID = fmt.Sprintf("dc-%d", time.Now().UnixNano())
	}

	name := &discoveryConfigName{
		Project:           parent.Project,
		Location:          parent.Location,
		DiscoveryConfigID: configID,
	}

	if req.GetDiscoveryConfig() == nil {
		return nil, status.Errorf(codes.InvalidArgument, "discovery_config is required")
	}

	fqn := name.String()

	existing := &pb.DiscoveryConfig{}
	if err := s.storage.Get(ctx, fqn, existing); err == nil {
		return nil, status.Errorf(codes.AlreadyExists, "DiscoveryConfig with name %s already exists.", fqn)
	}

	now := timestamppb.Now()
	obj := proto.Clone(req.GetDiscoveryConfig()).(*pb.DiscoveryConfig)
	obj.Name = fqn
	obj.CreateTime = now
	obj.UpdateTime = now

	populateDefaultsForDiscoveryConfig(obj)

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	return obj, nil
}

func (s *dlpServiceServer) GetDiscoveryConfig(ctx context.Context, req *pb.GetDiscoveryConfigRequest) (*pb.DiscoveryConfig, error) {
	name, err := s.parseDiscoveryConfigName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	obj := &pb.DiscoveryConfig{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Unknown DiscoveryConfig %q.", fqn)
		}
		return nil, err
	}

	populateDefaultsForDiscoveryConfig(obj)
	return obj, nil
}

func (s *dlpServiceServer) UpdateDiscoveryConfig(ctx context.Context, req *pb.UpdateDiscoveryConfigRequest) (*pb.DiscoveryConfig, error) {
	name, err := s.parseDiscoveryConfigName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	existing := &pb.DiscoveryConfig{}
	if err := s.storage.Get(ctx, fqn, existing); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Unknown DiscoveryConfig %q.", fqn)
		}
		return nil, err
	}

	updated := proto.Clone(existing).(*pb.DiscoveryConfig)

	if req.GetDiscoveryConfig() != nil {
		paths := req.GetUpdateMask().GetPaths()
		if len(paths) == 0 {
			updated = proto.Clone(req.GetDiscoveryConfig()).(*pb.DiscoveryConfig)
			updated.CreateTime = existing.CreateTime
		} else {
			if err := fields.UpdateByFieldMask(updated, req.GetDiscoveryConfig(), paths); err != nil {
				return nil, status.Errorf(codes.InvalidArgument, "applying update_mask: %v", err)
			}
		}
	}

	updated.Name = fqn
	updated.UpdateTime = timestamppb.Now()
	populateDefaultsForDiscoveryConfig(updated)

	if err := s.storage.Update(ctx, fqn, updated); err != nil {
		return nil, err
	}

	return updated, nil
}

func (s *dlpServiceServer) DeleteDiscoveryConfig(ctx context.Context, req *pb.DeleteDiscoveryConfigRequest) (*emptypb.Empty, error) {
	name, err := s.parseDiscoveryConfigName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	existing := &pb.DiscoveryConfig{}
	if err := s.storage.Get(ctx, fqn, existing); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Unknown DiscoveryConfig %q.", fqn)
		}
		return nil, err
	}

	if err := s.storage.Delete(ctx, fqn, existing); err != nil {
		return nil, err
	}

	return &emptypb.Empty{}, nil
}

func (s *dlpServiceServer) ListDiscoveryConfigs(ctx context.Context, req *pb.ListDiscoveryConfigsRequest) (*pb.ListDiscoveryConfigsResponse, error) {
	parent, err := s.parseParent(req.GetParent())
	if err != nil {
		return nil, err
	}

	response := &pb.ListDiscoveryConfigsResponse{}
	findPrefix := parent.String() + "/discoveryConfigs/"

	kind := (&pb.DiscoveryConfig{}).ProtoReflect().Descriptor()
	if err := s.storage.List(ctx, kind, storage.ListOptions{
		Prefix: findPrefix,
	}, func(obj proto.Message) error {
		discoveryConfig := obj.(*pb.DiscoveryConfig)
		populateDefaultsForDiscoveryConfig(discoveryConfig)
		response.DiscoveryConfigs = append(response.DiscoveryConfigs, discoveryConfig)
		return nil
	}); err != nil {
		return nil, err
	}

	return response, nil
}

func populateDefaultsForDiscoveryConfig(obj *pb.DiscoveryConfig) {
	if obj.Status == pb.DiscoveryConfig_STATUS_UNSPECIFIED {
		obj.Status = pb.DiscoveryConfig_RUNNING
	}
}
