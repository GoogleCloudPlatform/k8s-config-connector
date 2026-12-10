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
// proto.service: google.cloud.netapp.v1.NetApp
// proto.message: google.cloud.netapp.v1.QuotaRule

package mocknetapp

import (
	"context"
	"fmt"
	"strings"
	"time"

	"cloud.google.com/go/longrunning/autogen/longrunningpb"
	pb "cloud.google.com/go/netapp/apiv1/netapppb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/fields"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func (s *backupVaultsService) GetQuotaRule(ctx context.Context, req *pb.GetQuotaRuleRequest) (*pb.QuotaRule, error) {
	name, err := s.parseQuotaRuleName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.QuotaRule{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	cloned := proto.Clone(obj).(*pb.QuotaRule)
	s.populateDefaultsForQuotaRule(ctx, cloned, name)
	return cloned, nil
}

func (s *backupVaultsService) ListQuotaRules(ctx context.Context, req *pb.ListQuotaRulesRequest) (*pb.ListQuotaRulesResponse, error) {
	parent := req.GetParent()
	response := &pb.ListQuotaRulesResponse{}

	findPrefix := fmt.Sprintf("%s/quotaRules/", parent)

	kind := (&pb.QuotaRule{}).ProtoReflect().Descriptor()
	if err := s.storage.List(ctx, kind, storage.ListOptions{Prefix: findPrefix}, func(obj proto.Message) error {
		cloned := proto.Clone(obj).(*pb.QuotaRule)
		s.populateDefaultsForQuotaRule(ctx, cloned, nil)
		response.QuotaRules = append(response.QuotaRules, cloned)
		return nil
	}); err != nil {
		return nil, err
	}

	return response, nil
}

func (s *backupVaultsService) CreateQuotaRule(ctx context.Context, req *pb.CreateQuotaRuleRequest) (*longrunningpb.Operation, error) {
	reqName := req.GetParent() + "/quotaRules/" + req.GetQuotaRuleId()
	name, err := s.parseQuotaRuleName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	parentVolume := fmt.Sprintf("projects/%s/locations/%s/volumes/%s", name.Project.ID, name.Location, name.VolumeId)
	vol := &pb.Volume{}
	if err := s.storage.Get(ctx, parentVolume, vol); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", parentVolume)
		}
		return nil, err
	}

	now := time.Now()

	obj := proto.Clone(req.GetQuotaRule()).(*pb.QuotaRule)
	obj.Name = fqn
	obj.CreateTime = timestamppb.New(now)

	s.populateDefaultsForQuotaRule(ctx, obj, name)

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	prefix := fmt.Sprintf("projects/%s/locations/%s", name.Project.ID, name.Location)
	metadata := &pb.OperationMetadata{
		CreateTime:            timestamppb.New(now),
		Target:                fqn,
		Verb:                  "create",
		ApiVersion:            "v1",
		RequestedCancellation: false,
	}
	return s.operations.StartLRO(ctx, prefix, metadata, func() (proto.Message, error) {
		metadata.EndTime = timestamppb.Now()
		return obj, nil
	})
}

func (s *backupVaultsService) UpdateQuotaRule(ctx context.Context, req *pb.UpdateQuotaRuleRequest) (*longrunningpb.Operation, error) {
	name, err := s.parseQuotaRuleName(req.GetQuotaRule().GetName())
	if err != nil {
		return nil, err
	}
	fqn := name.String()

	obj := &pb.QuotaRule{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	paths := req.GetUpdateMask().GetPaths()
	if len(paths) == 0 {
		return nil, status.Errorf(codes.InvalidArgument, "update_mask must be provided")
	}

	if err := fields.UpdateByFieldMask(obj, req.GetQuotaRule(), paths); err != nil {
		return nil, fmt.Errorf("update field_mask.paths: %w", err)
	}

	s.populateDefaultsForQuotaRule(ctx, obj, name)

	if err := s.storage.Update(ctx, fqn, obj); err != nil {
		return nil, err
	}

	prefix := fmt.Sprintf("projects/%s/locations/%s", name.Project.ID, name.Location)
	metadata := &pb.OperationMetadata{
		CreateTime:            timestamppb.Now(),
		Target:                fqn,
		Verb:                  "update",
		ApiVersion:            "v1",
		RequestedCancellation: false,
	}
	return s.operations.StartLRO(ctx, prefix, metadata, func() (proto.Message, error) {
		metadata.EndTime = timestamppb.Now()
		return obj, nil
	})
}

func (s *backupVaultsService) DeleteQuotaRule(ctx context.Context, req *pb.DeleteQuotaRuleRequest) (*longrunningpb.Operation, error) {
	name, err := s.parseQuotaRuleName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	existing := &pb.QuotaRule{}
	err = s.storage.Delete(ctx, fqn, existing)
	if err != nil {
		return nil, err
	}
	prefix := fmt.Sprintf("projects/%s/locations/%s", name.Project.ID, name.Location)
	metadata := &pb.OperationMetadata{
		CreateTime:            timestamppb.Now(),
		Target:                fqn,
		Verb:                  "delete",
		ApiVersion:            "v1",
		RequestedCancellation: false,
	}
	return s.operations.StartLRO(ctx, prefix, metadata, func() (proto.Message, error) {
		metadata.EndTime = timestamppb.Now()
		return &emptypb.Empty{}, nil
	})
}

func (s *backupVaultsService) populateDefaultsForQuotaRule(ctx context.Context, obj *pb.QuotaRule, name *quotaRuleName) {
	if obj.State == pb.QuotaRule_STATE_UNSPECIFIED {
		obj.State = pb.QuotaRule_READY
	}
	if obj.StateDetails == "" {
		obj.StateDetails = "Available for use"
	}
}

type quotaRuleName struct {
	Project     *projects.ProjectData
	Location    string
	VolumeId    string
	QuotaRuleId string
}

func (n *quotaRuleName) String() string {
	return fmt.Sprintf("projects/%s/locations/%s/volumes/%s/quotaRules/%s", n.Project.ID, n.Location, n.VolumeId, n.QuotaRuleId)
}

func (s *backupVaultsService) parseQuotaRuleName(name string) (*quotaRuleName, error) {
	tokens := strings.Split(name, "/")
	if len(tokens) == 8 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "volumes" && tokens[6] == "quotaRules" {
		project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
		if err != nil {
			return nil, err
		}

		return &quotaRuleName{
			Project:     project,
			Location:    tokens[3],
			VolumeId:    tokens[5],
			QuotaRuleId: tokens[7],
		}, nil
	}

	return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
}
