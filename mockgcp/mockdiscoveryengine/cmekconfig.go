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
// proto.service: google.cloud.discoveryengine.v1.CmekConfigService
// proto.message: google.cloud.discoveryengine.v1.CmekConfig

package mockdiscoveryengine

import (
	"context"
	"fmt"
	"strings"
	"time"

	longrunningpb "google.golang.org/genproto/googleapis/longrunning"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "cloud.google.com/go/discoveryengine/apiv1/discoveryenginepb"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
)

type cmekConfigService struct {
	*MockService
	pb.UnimplementedCmekConfigServiceServer
}

type cmekConfigName struct {
	Project      *projects.ProjectData
	Location     string
	CmekConfigID string
}

func (n *cmekConfigName) String() string {
	if n.CmekConfigID != "" {
		return fmt.Sprintf("projects/%d/locations/%s/cmekConfigs/%s", n.Project.Number, n.Location, n.CmekConfigID)
	}
	return fmt.Sprintf("projects/%d/locations/%s/cmekConfig", n.Project.Number, n.Location)
}

func (s *MockService) parseCmekConfigName(name string) (*cmekConfigName, error) {
	tokens := strings.Split(name, "/")
	if len(tokens) == 6 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "cmekConfigs" {
		project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
		if err != nil {
			return nil, err
		}
		return &cmekConfigName{
			Project:      project,
			Location:     tokens[3],
			CmekConfigID: tokens[5],
		}, nil
	}
	if len(tokens) == 5 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "cmekConfig" {
		project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
		if err != nil {
			return nil, err
		}
		return &cmekConfigName{
			Project:      project,
			Location:     tokens[3],
			CmekConfigID: "",
		}, nil
	}
	return nil, status.Errorf(codes.InvalidArgument, "invalid cmekConfig name: %q", name)
}

func (s *cmekConfigService) GetCmekConfig(ctx context.Context, req *pb.GetCmekConfigRequest) (*pb.CmekConfig, error) {
	name, err := s.parseCmekConfigName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	obj := &pb.CmekConfig{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "CmekConfig with name %s not found.", fqn)
		}
		return nil, err
	}
	return obj, nil
}

func (s *cmekConfigService) UpdateCmekConfig(ctx context.Context, req *pb.UpdateCmekConfigRequest) (*longrunningpb.Operation, error) {
	if req.GetConfig() == nil {
		return nil, status.Errorf(codes.InvalidArgument, "config is required")
	}

	name, err := s.parseCmekConfigName(req.GetConfig().GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	obj := proto.Clone(req.GetConfig()).(*pb.CmekConfig)
	obj.Name = fqn

	// Populate server defaults and output-only fields on the stored object
	if obj.GetKmsKey() != "" {
		obj.KmsKeyVersion = fmt.Sprintf("%s/cryptoKeyVersions/1", obj.GetKmsKey())
	}
	if obj.GetState() == pb.CmekConfig_STATE_UNSPECIFIED {
		obj.State = pb.CmekConfig_ACTIVE
	}
	if obj.GetNotebooklmState() == pb.CmekConfig_NOTEBOOK_LM_STATE_UNSPECIFIED {
		obj.NotebooklmState = pb.CmekConfig_NOTEBOOK_LM_NOT_READY
	}

	// In discoveryengine, UpdateCmekConfig provisions/updates the resource.
	existing := &pb.CmekConfig{}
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

	now := time.Now()
	metadata := &pb.UpdateCmekConfigMetadata{}
	prefix := fmt.Sprintf("projects/%d/locations/%s", name.Project.Number, name.Location)
	lroResp := proto.Clone(req.GetConfig()).(*pb.CmekConfig)
	lroResp.Name = fqn
	return s.operations.StartLRO(ctx, prefix, metadata, func() (proto.Message, error) {
		metadata.CreateTime = timestamppb.New(now)
		metadata.UpdateTime = timestamppb.New(now)
		return lroResp, nil
	})
}

func (s *cmekConfigService) DeleteCmekConfig(ctx context.Context, req *pb.DeleteCmekConfigRequest) (*longrunningpb.Operation, error) {
	name, err := s.parseCmekConfigName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	oldObj := &pb.CmekConfig{}
	if err := s.storage.Get(ctx, fqn, oldObj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "CmekConfig with name %s not found.", fqn)
		}
		return nil, err
	}

	if err := s.storage.Delete(ctx, fqn, oldObj); err != nil {
		return nil, err
	}

	now := time.Now()
	metadata := &pb.DeleteCmekConfigMetadata{}
	prefix := fmt.Sprintf("projects/%d/locations/%s", name.Project.Number, name.Location)
	return s.operations.StartLRO(ctx, prefix, metadata, func() (proto.Message, error) {
		metadata.CreateTime = timestamppb.New(now)
		metadata.UpdateTime = timestamppb.New(now)
		return &emptypb.Empty{}, nil
	})
}

func (s *cmekConfigService) ListCmekConfigs(ctx context.Context, req *pb.ListCmekConfigsRequest) (*pb.ListCmekConfigsResponse, error) {
	tokens := strings.Split(req.GetParent(), "/")
	if len(tokens) != 4 || tokens[0] != "projects" || tokens[2] != "locations" {
		return nil, status.Errorf(codes.InvalidArgument, "parent %q is not valid", req.GetParent())
	}
	project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
	if err != nil {
		return nil, err
	}

	prefix := fmt.Sprintf("projects/%d/locations/%s/cmekConfigs/", project.Number, tokens[3])
	var list []*pb.CmekConfig
	findKind := (&pb.CmekConfig{}).ProtoReflect().Descriptor()
	if err := s.storage.List(ctx, findKind, storage.ListOptions{
		Prefix: prefix,
	}, func(obj proto.Message) error {
		list = append(list, obj.(*pb.CmekConfig))
		return nil
	}); err != nil {
		return nil, err
	}
	return &pb.ListCmekConfigsResponse{
		CmekConfigs: list,
	}, nil
}
