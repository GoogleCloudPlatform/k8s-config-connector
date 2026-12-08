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
// proto.service: google.cloud.aiplatform.v1.VertexRagDataService
// proto.message: google.cloud.aiplatform.v1.RagEngineConfig

package mockaiplatform

import (
	"context"
	"fmt"
	"strings"
	"time"

	longrunning "google.golang.org/genproto/googleapis/longrunning"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "cloud.google.com/go/aiplatform/apiv1/aiplatformpb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
)

type RagEngineConfigName struct {
	Project  *projects.ProjectData
	Location string
}

func (n *RagEngineConfigName) String() string {
	return fmt.Sprintf("projects/%s/locations/%s/ragEngineConfig", n.Project.ID, n.Location)
}

func (n *RagEngineConfigName) StringWithProjectNumber() string {
	return fmt.Sprintf("projects/%d/locations/%s/ragEngineConfig", n.Project.Number, n.Location)
}

func (n *RagEngineConfigName) StorageKey() string {
	return fmt.Sprintf("projects/%d/locations/%s/ragEngineConfig", n.Project.Number, n.Location)
}

func (s *MockService) parseRagEngineConfigName(name string) (*RagEngineConfigName, error) {
	tokens := strings.Split(name, "/")
	if len(tokens) == 5 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "ragEngineConfig" {
		project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
		if err != nil {
			return nil, err
		}
		return &RagEngineConfigName{
			Project:  project,
			Location: tokens[3],
		}, nil
	}
	return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
}

func (s *ragCorpusService) GetRagEngineConfig(ctx context.Context, req *pb.GetRagEngineConfigRequest) (*pb.RagEngineConfig, error) {
	name, err := s.parseRagEngineConfigName(req.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.StorageKey()

	obj := &pb.RagEngineConfig{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			// RagEngineConfig is a regional singleton with default unprovisioned tier
			return &pb.RagEngineConfig{
				Name: name.String(),
				RagManagedDbConfig: &pb.RagManagedDbConfig{
					Tier: &pb.RagManagedDbConfig_Unprovisioned_{
						Unprovisioned: &pb.RagManagedDbConfig_Unprovisioned{},
					},
				},
			}, nil
		}
		return nil, err
	}

	result := proto.CloneOf(obj)
	result.Name = name.String()
	return result, nil
}

func (s *ragCorpusService) UpdateRagEngineConfig(ctx context.Context, req *pb.UpdateRagEngineConfigRequest) (*longrunning.Operation, error) {
	if req.GetRagEngineConfig() == nil {
		return nil, status.Errorf(codes.InvalidArgument, "rag_engine_config is required")
	}

	name, err := s.parseRagEngineConfigName(req.GetRagEngineConfig().GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.StorageKey()
	now := time.Now()

	obj := proto.CloneOf(req.GetRagEngineConfig())
	obj.Name = name.StringWithProjectNumber()

	// Storage upsert: try update, if NotFound then create
	existing := &pb.RagEngineConfig{}
	if err := s.storage.Get(ctx, fqn, existing); err != nil {
		if status.Code(err) == codes.NotFound {
			if err := s.storage.Create(ctx, fqn, obj); err != nil {
				return nil, err
			}
		} else {
			return nil, err
		}
	} else {
		if err := s.storage.Update(ctx, fqn, obj); err != nil {
			return nil, err
		}
	}

	op := &pb.UpdateRagEngineConfigOperationMetadata{}
	op.GenericMetadata = &pb.GenericOperationMetadata{
		CreateTime: timestamppb.New(now),
		UpdateTime: timestamppb.New(now),
	}

	opPrefix := fmt.Sprintf("projects/%d/locations/%s/ragEngineConfig", name.Project.Number, name.Location)
	return s.operations.DoneLRO(ctx, opPrefix, op, proto.CloneOf(obj))
}
