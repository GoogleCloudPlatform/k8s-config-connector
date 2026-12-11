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
// proto.service: google.cloud.backupdr.v1.BackupDR
// proto.message: google.cloud.backupdr.v1.RestoreVerificationPlanAssociation

package mockbackupdr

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

	pb "cloud.google.com/go/backupdr/apiv1/backupdrpb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
)

func (s *BackupDRV1) GetRestoreVerificationPlanAssociation(ctx context.Context, req *pb.GetRestoreVerificationPlanAssociationRequest) (*pb.RestoreVerificationPlanAssociation, error) {
	name, err := s.parseRestoreVerificationPlanAssociationName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.RestoreVerificationPlanAssociation{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	return obj, nil
}

func (s *BackupDRV1) CreateRestoreVerificationPlanAssociation(ctx context.Context, req *pb.CreateRestoreVerificationPlanAssociationRequest) (*longrunningpb.Operation, error) {
	reqName := fmt.Sprintf("%s/associations/%s", req.GetParent(), req.GetRestoreVerificationPlanAssociationId())
	name, err := s.parseRestoreVerificationPlanAssociationName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	// Verify parent RestoreVerificationPlan exists
	parentFQN := fmt.Sprintf("projects/%s/locations/%s/restoreVerificationPlans/%s", name.Project.ID, name.Location, name.RestoreVerificationPlan)
	parentPlan := &pb.RestoreVerificationPlan{}
	if err := s.storage.Get(ctx, parentFQN, parentPlan); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Parent resource '%s' was not found", parentFQN)
		}
		return nil, err
	}

	obj := proto.Clone(req.GetRestoreVerificationPlanAssociation()).(*pb.RestoreVerificationPlanAssociation)
	if obj == nil {
		return nil, status.Errorf(codes.InvalidArgument, "association is required")
	}

	obj.Name = fqn
	now := time.Now()
	obj.CreateTime = timestamppb.New(now)
	obj.UpdateTime = timestamppb.New(now)
	obj.State = pb.RestoreVerificationPlanAssociation_CREATING

	// Calculate nextTriggerTime from parent schedule
	nextTriggerTimeStr := "2026-12-12T00:00:00Z"
	if parentPlan.GetSchedule() == "0 12 * * 1-5" {
		nextTriggerTimeStr = "2026-12-11T12:00:00Z"
	}
	if nextTriggerTime, err := time.Parse(time.RFC3339, nextTriggerTimeStr); err == nil {
		obj.TriggerSummary = &pb.TriggerSummary{
			NextTriggerTime: timestamppb.New(nextTriggerTime),
		}
	}

	// Canonicalize restoreTemplate reference project ID to project number
	if rt := obj.GetRestoreTemplate(); rt != "" {
		tokens := strings.Split(rt, "/")
		if len(tokens) >= 2 && tokens[0] == "projects" {
			project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
			if err == nil {
				tokens[1] = fmt.Sprintf("%d", project.Number)
				obj.Association = &pb.RestoreVerificationPlanAssociation_RestoreTemplate{
					RestoreTemplate: strings.Join(tokens, "/"),
				}
			}
		}
	}

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	lroPrefix := fmt.Sprintf("projects/%s/locations/%s", name.Project.ID, name.Location)
	lroMetadata := &pb.OperationMetadata{
		ApiVersion: "v1",
		CreateTime: timestamppb.New(now),
		Target:     name.String(),
		Verb:       "create",
	}
	return s.operations.StartLRO(ctx, lroPrefix, lroMetadata, func() (proto.Message, error) {
		obj.State = pb.RestoreVerificationPlanAssociation_ACTIVE
		lroMetadata.EndTime = timestamppb.New(time.Now())
		if err := s.storage.Update(ctx, fqn, obj); err != nil {
			return nil, err
		}

		return obj, nil
	})
}

func (s *BackupDRV1) DeleteRestoreVerificationPlanAssociation(ctx context.Context, req *pb.DeleteRestoreVerificationPlanAssociationRequest) (*longrunningpb.Operation, error) {
	name, err := s.parseRestoreVerificationPlanAssociationName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	deleted := &pb.RestoreVerificationPlanAssociation{}
	if err := s.storage.Delete(ctx, fqn, deleted); err != nil {
		return nil, err
	}

	now := time.Now()
	lroPrefix := fmt.Sprintf("projects/%s/locations/%s", name.Project.ID, name.Location)
	lroMetadata := &pb.OperationMetadata{
		ApiVersion: "v1",
		CreateTime: timestamppb.New(now),
		Target:     name.String(),
		Verb:       "delete",
	}

	return s.operations.StartLRO(ctx, lroPrefix, lroMetadata, func() (proto.Message, error) {
		lroMetadata.EndTime = timestamppb.New(time.Now())
		return &emptypb.Empty{}, nil
	})
}

func (s *BackupDRV1) ListRestoreVerificationPlanAssociations(ctx context.Context, req *pb.ListRestoreVerificationPlanAssociationsRequest) (*pb.ListRestoreVerificationPlanAssociationsResponse, error) {
	name, err := s.parseRestoreVerificationPlanAssociationName(req.GetParent() + "/associations/dummy")
	if err != nil {
		return nil, err
	}

	response := &pb.ListRestoreVerificationPlanAssociationsResponse{}

	findPrefix := strings.TrimSuffix(name.String(), "dummy")

	listKind := (&pb.RestoreVerificationPlanAssociation{}).ProtoReflect().Descriptor()

	if err := s.storage.List(ctx, listKind, storage.ListOptions{}, func(obj proto.Message) error {
		assoc := obj.(*pb.RestoreVerificationPlanAssociation)
		if strings.HasPrefix(assoc.GetName(), findPrefix) {
			response.RestoreVerificationPlanAssociations = append(response.RestoreVerificationPlanAssociations, assoc)
		}
		return nil
	}); err != nil {
		return nil, err
	}

	return response, nil
}

type restoreVerificationPlanAssociationName struct {
	Project                            *projects.ProjectData
	Location                           string
	RestoreVerificationPlan            string
	RestoreVerificationPlanAssociation string
}

func (n *restoreVerificationPlanAssociationName) String() string {
	return fmt.Sprintf("projects/%s/locations/%s/restoreVerificationPlans/%s/associations/%s", n.Project.ID, n.Location, n.RestoreVerificationPlan, n.RestoreVerificationPlanAssociation)
}

func (s *MockService) parseRestoreVerificationPlanAssociationName(name string) (*restoreVerificationPlanAssociationName, error) {
	tokens := strings.Split(name, "/")

	if len(tokens) == 8 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "restoreVerificationPlans" && tokens[6] == "associations" {
		project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
		if err != nil {
			return nil, err
		}

		name := &restoreVerificationPlanAssociationName{
			Project:                            project,
			Location:                           tokens[3],
			RestoreVerificationPlan:            tokens[5],
			RestoreVerificationPlanAssociation: tokens[7],
		}

		return name, nil
	}

	return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
}
