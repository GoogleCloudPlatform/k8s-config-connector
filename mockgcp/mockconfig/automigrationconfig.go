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

package mockconfig

import (
	"context"
	"fmt"
	"strings"
	"time"

	"google.golang.org/genproto/googleapis/longrunning"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	pb "github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/generated/mockgcp/cloud/config/v1"
)

type autoMigrationConfigName struct {
	Project  *projects.ProjectData
	Location string
}

func (n *autoMigrationConfigName) String() string {
	return "projects/" + n.Project.ID + "/locations/" + n.Location + "/autoMigrationConfig"
}

func (s *MockService) parseAutoMigrationConfigName(name string) (*autoMigrationConfigName, error) {
	tokens := strings.Split(name, "/")

	if len(tokens) == 5 && tokens[0] == "projects" && tokens[2] == "locations" && strings.EqualFold(tokens[4], "autoMigrationConfig") {
		project, err := s.Projects.GetProjectByID(tokens[1])
		if err != nil {
			return nil, err
		}

		return &autoMigrationConfigName{
			Project:  project,
			Location: tokens[3],
		}, nil
	}
	return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
}

func (s *ConfigV1) GetAutoMigrationConfig(ctx context.Context, req *pb.GetAutoMigrationConfigRequest) (*pb.AutoMigrationConfig, error) {
	name, err := s.parseAutoMigrationConfigName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.AutoMigrationConfig{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			now := time.Now()
			obj = &pb.AutoMigrationConfig{
				Name:                 fqn,
				UpdateTime:           timestamppb.New(now),
				AutoMigrationEnabled: false,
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

func (s *ConfigV1) UpdateAutoMigrationConfig(ctx context.Context, req *pb.UpdateAutoMigrationConfigRequest) (*longrunning.Operation, error) {
	reqObj := req.GetAutoMigrationConfig()
	if reqObj == nil {
		return nil, status.Errorf(codes.InvalidArgument, "auto_migration_config is required")
	}

	name, err := s.parseAutoMigrationConfigName(reqObj.GetName())
	if err != nil {
		return nil, err
	}

	now := time.Now()

	fqn := name.String()
	obj := &pb.AutoMigrationConfig{}
	exists := true
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			exists = false
			obj = &pb.AutoMigrationConfig{
				Name: fqn,
			}
		} else {
			return nil, err
		}
	}

	paths := req.GetUpdateMask().GetPaths()
	if len(paths) == 0 {
		obj.AutoMigrationEnabled = reqObj.GetAutoMigrationEnabled()
	} else {
		for _, path := range paths {
			switch path {
			case "autoMigrationEnabled", "auto_migration_enabled":
				obj.AutoMigrationEnabled = reqObj.GetAutoMigrationEnabled()
			default:
				return nil, status.Errorf(codes.InvalidArgument, "update_mask path %q not valid", path)
			}
		}
	}

	obj.UpdateTime = timestamppb.New(now)

	if exists {
		if err := s.storage.Update(ctx, fqn, obj); err != nil {
			return nil, err
		}
	} else {
		if err := s.storage.Create(ctx, fqn, obj); err != nil {
			return nil, err
		}
	}

	opMetadata := &pb.OperationMetadata{
		ApiVersion:            "v1",
		CreateTime:            timestamppb.New(now),
		Verb:                  "update",
		RequestedCancellation: false,
		Target:                fqn,
	}
	opPrefix := fmt.Sprintf("projects/%s/locations/%s", name.Project.ID, name.Location)
	return s.operations.StartLRO(ctx, opPrefix, opMetadata, func() (proto.Message, error) {
		opMetadata.EndTime = timestamppb.Now()
		return proto.Clone(obj), nil
	})
}
