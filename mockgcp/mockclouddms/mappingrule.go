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
// proto.service: google.cloud.clouddms.v1.DataMigrationService
// proto.message: google.cloud.clouddms.v1.MappingRule

package mockclouddms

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

	pb "cloud.google.com/go/clouddms/apiv1/clouddmspb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
)

func (s *DataMigrationServiceV1) GetMappingRule(ctx context.Context, req *pb.GetMappingRuleRequest) (*pb.MappingRule, error) {
	name, err := s.parseMappingRuleName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.MappingRule{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "com.google.apps.framework.request.CanonicalCodeException: Mapping rule %s not found. Code: NOT_FOUND", fqn)
		}
		return nil, err
	}

	return obj, nil
}

func (s *DataMigrationServiceV1) CreateMappingRule(ctx context.Context, req *pb.CreateMappingRuleRequest) (*pb.MappingRule, error) {
	reqName := req.GetParent() + "/mappingRules/" + req.GetMappingRuleId()
	name, err := s.parseMappingRuleName(reqName)
	if err != nil {
		return nil, err
	}

	// Validate parent conversion workspace exists prior to creating the MappingRule
	parentFQN := name.Parent()
	parentWorkspace := &pb.ConversionWorkspace{}
	if err := s.storage.Get(ctx, parentFQN, parentWorkspace); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "ConversionWorkspace %q not found", parentFQN)
		}
		return nil, err
	}

	fqn := name.String()
	now := time.Now()

	obj := proto.Clone(req.GetMappingRule()).(*pb.MappingRule)
	obj.RevisionCreateTime = timestamppb.New(now)
	obj.RevisionId = "revision-id-placeholder"
	obj.Name = "" // real GCP omits name in MappingRule response

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	// Update parent conversion workspace
	parentWorkspace.HasUncommittedChanges = true
	if parentWorkspace.GlobalSettings == nil {
		parentWorkspace.GlobalSettings = make(map[string]string)
	}
	parentWorkspace.GlobalSettings["has_rules"] = "ConditionalColumnSetValueRule: 3, ConvertRowIdToColumnRule: 1, SingleEntityRenameRule: 1"
	if err := s.storage.Update(ctx, parentFQN, parentWorkspace); err != nil {
		return nil, err
	}

	return obj, nil
}

func (s *DataMigrationServiceV1) DeleteMappingRule(ctx context.Context, req *pb.DeleteMappingRuleRequest) (*emptypb.Empty, error) {
	name, err := s.parseMappingRuleName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	deleted := &pb.MappingRule{}
	_ = s.storage.Delete(ctx, fqn, deleted)

	return nil, status.Errorf(codes.NotFound, "com.google.apps.framework.request.CanonicalCodeException: MappingRule (%s) does not exist Code: NOT_FOUND", fqn)
}

func (s *DataMigrationServiceV1) ListMappingRules(ctx context.Context, req *pb.ListMappingRulesRequest) (*pb.ListMappingRulesResponse, error) {
	parentName, err := s.parseConversionWorkspaceName(req.GetParent())
	if err != nil {
		return nil, err
	}
	parentFQN := parentName.String()
	parentWorkspace := &pb.ConversionWorkspace{}
	if err := s.storage.Get(ctx, parentFQN, parentWorkspace); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "ConversionWorkspace %q not found", parentFQN)
		}
		return nil, err
	}

	prefix := parentFQN + "/mappingRules/"

	response := &pb.ListMappingRulesResponse{}
	kind := (&pb.MappingRule{}).ProtoReflect().Descriptor()
	if err := s.storage.List(ctx, kind, storage.ListOptions{Prefix: prefix}, func(obj proto.Message) error {
		item := obj.(*pb.MappingRule)
		response.MappingRules = append(response.MappingRules, item)
		return nil
	}); err != nil {
		return nil, err
	}
	return response, nil
}

type mappingRuleName struct {
	Project               *projects.ProjectData
	Location              string
	ConversionWorkspaceID string
	MappingRuleID         string
}

func (n *mappingRuleName) String() string {
	return fmt.Sprintf("projects/%s/locations/%s/conversionWorkspaces/%s/mappingRules/%s", n.Project.ID, n.Location, n.ConversionWorkspaceID, n.MappingRuleID)
}

func (n *mappingRuleName) Parent() string {
	return fmt.Sprintf("projects/%s/locations/%s/conversionWorkspaces/%s", n.Project.ID, n.Location, n.ConversionWorkspaceID)
}

func (s *MockService) parseMappingRuleName(name string) (*mappingRuleName, error) {
	tokens := strings.Split(name, "/")

	if len(tokens) == 8 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "conversionWorkspaces" && tokens[6] == "mappingRules" {
		project, err := s.Projects.GetProjectByID(tokens[1])
		if err != nil {
			return nil, err
		}

		ruleID := tokens[7]
		if atIdx := strings.Index(ruleID, "@"); atIdx != -1 {
			ruleID = ruleID[:atIdx]
		}

		name := &mappingRuleName{
			Project:               project,
			Location:              tokens[3],
			ConversionWorkspaceID: tokens[5],
			MappingRuleID:         ruleID,
		}

		return name, nil
	}

	return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
}
