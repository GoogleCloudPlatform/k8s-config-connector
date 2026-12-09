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
// proto.service: google.cloud.tasks.v2.CloudTasks
// proto.message: google.cloud.tasks.v2.CmekConfig

package mockcloudtasks

import (
	"context"
	"fmt"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	pb "github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/generated/mockgcp/cloud/tasks/v2"
)

type cmekConfigName struct {
	Project  *projects.ProjectData
	Location string
}

func (n *cmekConfigName) String() string {
	return fmt.Sprintf("projects/%s/locations/%s/cmekConfig", n.Project.ID, n.Location)
}

func (s *MockService) parseCmekConfigName(name string) (*cmekConfigName, error) {
	tokens := strings.Split(name, "/")
	if len(tokens) == 5 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "cmekConfig" {
		project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
		if err != nil {
			return nil, err
		}
		return &cmekConfigName{
			Project:  project,
			Location: tokens[3],
		}, nil
	}
	return nil, status.Errorf(codes.InvalidArgument, "invalid cmekConfig name: %q", name)
}

func (s *cloudTasks) GetCmekConfig(ctx context.Context, req *pb.GetCmekConfigRequest) (*pb.CmekConfig, error) {
	name, err := s.parseCmekConfigName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.CmekConfig{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return &pb.CmekConfig{
				Name: fqn,
			}, nil
		}
		return nil, err
	}
	return obj, nil
}

func (s *cloudTasks) UpdateCmekConfig(ctx context.Context, req *pb.UpdateCmekConfigRequest) (*pb.CmekConfig, error) {
	if req.GetCmekConfig() == nil {
		return nil, status.Errorf(codes.InvalidArgument, "cmek_config is required")
	}

	name, err := s.parseCmekConfigName(req.GetCmekConfig().GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.CmekConfig{
		Name: fqn,
	}
	hasExisting := true
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			hasExisting = false
		} else {
			return nil, err
		}
	}

	paths := req.GetUpdateMask().GetPaths()
	if len(paths) == 0 {
		obj.KmsKey = req.GetCmekConfig().GetKmsKey()
	} else {
		for _, path := range paths {
			switch path {
			case "kmsKey", "kms_key":
				obj.KmsKey = req.GetCmekConfig().GetKmsKey()
			default:
				return nil, status.Errorf(codes.InvalidArgument, "update_mask path %q not valid", path)
			}
		}
	}

	if hasExisting {
		if err := s.storage.Update(ctx, fqn, obj); err != nil {
			return nil, err
		}
	} else {
		if err := s.storage.Create(ctx, fqn, obj); err != nil {
			return nil, err
		}
	}

	return proto.Clone(obj).(*pb.CmekConfig), nil
}
