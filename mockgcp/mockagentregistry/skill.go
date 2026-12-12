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

package mockagentregistry

import (
	"context"
	"fmt"
	"strings"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	pb "github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/generated/mockgcp/cloud/agentregistry/v1"
	longrunningpb "google.golang.org/genproto/googleapis/longrunning"
)

type skillName struct {
	Project  *projects.ProjectData
	Location string
	SkillID  string
}

func (s *AgentRegistryServer) parseSkillName(name string) (*skillName, error) {
	if name == "" {
		return nil, status.Errorf(codes.InvalidArgument, "name must be provided")
	}
	parts := strings.Split(name, "/")
	if len(parts) != 6 || parts[0] != "projects" || parts[2] != "locations" || parts[4] != "skills" {
		return nil, status.Errorf(codes.InvalidArgument, "invalid skill name %q", name)
	}
	project, err := s.Projects.GetProjectByIDOrNumber(parts[1])
	if err != nil {
		return nil, err
	}
	return &skillName{
		Project:  project,
		Location: parts[3],
		SkillID:  parts[5],
	}, nil
}

func (n *skillName) String() string {
	return fmt.Sprintf("projects/%s/locations/%s/skills/%s", n.Project.ID, n.Location, n.SkillID)
}

func (s *AgentRegistryServer) GetSkill(ctx context.Context, req *pb.GetSkillRequest) (*pb.Skill, error) {
	name, err := s.parseSkillName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	obj := &pb.Skill{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource %q was not found", fqn)
		}
		return nil, err
	}

	return obj, nil
}

func (s *AgentRegistryServer) CreateSkill(ctx context.Context, req *pb.CreateSkillRequest) (*longrunningpb.Operation, error) {
	parentParts := strings.Split(req.GetParent(), "/")
	if len(parentParts) != 4 || parentParts[0] != "projects" || parentParts[2] != "locations" {
		return nil, status.Errorf(codes.InvalidArgument, "invalid parent %q", req.GetParent())
	}
	if req.GetSkillId() == "" {
		return nil, status.Errorf(codes.InvalidArgument, "skill_id must be provided")
	}
	if req.GetSkill() == nil {
		return nil, status.Errorf(codes.InvalidArgument, "skill must be provided")
	}

	rawSkillID := req.GetSkillId()
	actualSkillID := rawSkillID
	if !strings.HasPrefix(actualSkillID, "private-") {
		actualSkillID = "private-" + actualSkillID
	}

	reqName := req.GetParent() + "/skills/" + actualSkillID
	name, err := s.parseSkillName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := proto.Clone(req.GetSkill()).(*pb.Skill)
	obj.Name = fqn
	obj.CreateTime = timestamppb.New(time.Now())
	obj.UpdateTime = timestamppb.New(time.Now())
	obj.Uid = "111111111111111111111"
	obj.SkillId = fmt.Sprintf("urn:skill:projects-%d:locations:%s:%s", name.Project.Number, name.Location, name.SkillID)

	// ScanningConfig default policy if not specified or unspecified
	if obj.GetScanningConfig() == nil || obj.GetScanningConfig().GetPolicy() == pb.ScanningConfig_POLICY_UNSPECIFIED {
		obj.ScanningConfig = &pb.ScanningConfig{
			Policy: pb.ScanningConfig_ENABLED_BLOCKING,
		}
	}

	// State maps to targetState on creation
	switch obj.GetTargetState() {
	case pb.Skill_TARGET_STATE_DRAFT:
		obj.State = pb.Skill_STATE_DRAFT
	case pb.Skill_TARGET_STATE_ACTIVE:
		obj.State = pb.Skill_STATE_ACTIVE
	case pb.Skill_TARGET_STATE_DISABLED:
		obj.State = pb.Skill_STATE_DISABLED
	case pb.Skill_TARGET_STATE_DEPRECATED:
		obj.State = pb.Skill_STATE_DEPRECATED
	case pb.Skill_TARGET_STATE_DECOMMISSIONED:
		obj.State = pb.Skill_STATE_DECOMMISSIONED
	default:
		obj.State = pb.Skill_STATE_DRAFT
	}

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	prefix := fmt.Sprintf("projects/%s/locations/%s", name.Project.ID, name.Location)
	lroMetadata := &pb.OperationMetadata{
		Target:     name.String(),
		Verb:       "create",
		ApiVersion: "v1",
		CreateTime: timestamppb.New(time.Now()),
	}
	return s.operations.StartLRO(ctx, prefix, lroMetadata, func() (proto.Message, error) {
		lroMetadata.EndTime = timestamppb.Now()
		return obj, nil
	})
}

func (s *AgentRegistryServer) UpdateSkill(ctx context.Context, req *pb.UpdateSkillRequest) (*longrunningpb.Operation, error) {
	name, err := s.parseSkillName(req.GetSkill().GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	obj := &pb.Skill{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource %q was not found", fqn)
		}
		return nil, err
	}

	skill := req.GetSkill()
	paths := []string{}
	if req.GetUpdateMask() != nil {
		paths = req.GetUpdateMask().GetPaths()
	}

	for _, path := range paths {
		switch path {
		case "description":
			obj.Description = skill.GetDescription()
		case "display_name", "displayName":
			obj.DisplayName = skill.GetDisplayName()
		case "target_state", "targetState":
			obj.TargetState = skill.GetTargetState()
			switch obj.GetTargetState() {
			case pb.Skill_TARGET_STATE_DRAFT:
				obj.State = pb.Skill_STATE_DRAFT
			case pb.Skill_TARGET_STATE_ACTIVE:
				obj.State = pb.Skill_STATE_ACTIVE
			case pb.Skill_TARGET_STATE_DISABLED:
				obj.State = pb.Skill_STATE_DISABLED
			case pb.Skill_TARGET_STATE_DEPRECATED:
				obj.State = pb.Skill_STATE_DEPRECATED
			case pb.Skill_TARGET_STATE_DECOMMISSIONED:
				obj.State = pb.Skill_STATE_DECOMMISSIONED
			}
		case "scanning_config", "scanningConfig":
			obj.ScanningConfig = skill.GetScanningConfig()
		default:
			return nil, status.Errorf(codes.InvalidArgument, "field %q is not mutable", path)
		}
	}

	obj.UpdateTime = timestamppb.New(time.Now())

	if err := s.storage.Update(ctx, fqn, obj); err != nil {
		return nil, err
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

func (s *AgentRegistryServer) DeleteSkill(ctx context.Context, req *pb.DeleteSkillRequest) (*longrunningpb.Operation, error) {
	name, err := s.parseSkillName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	obj := &pb.Skill{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource %q was not found", fqn)
		}
		return nil, err
	}

	if err := s.storage.Delete(ctx, fqn, &pb.Skill{}); err != nil {
		return nil, err
	}

	prefix := fmt.Sprintf("projects/%s/locations/%s", name.Project.ID, name.Location)
	lroMetadata := &pb.OperationMetadata{
		Target:     name.String(),
		Verb:       "delete",
		ApiVersion: "v1",
		CreateTime: timestamppb.New(time.Now()),
	}
	return s.operations.StartLRO(ctx, prefix, lroMetadata, func() (proto.Message, error) {
		lroMetadata.EndTime = timestamppb.Now()
		return &emptypb.Empty{}, nil
	})
}
