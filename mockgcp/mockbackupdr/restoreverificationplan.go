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
// proto.message: google.cloud.backupdr.v1.RestoreVerificationPlan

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
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "cloud.google.com/go/backupdr/apiv1/backupdrpb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
)

func (s *BackupDRV1) GetRestoreVerificationPlan(ctx context.Context, req *pb.GetRestoreVerificationPlanRequest) (*pb.RestoreVerificationPlan, error) {
	name, err := s.parseRestoreVerificationPlanName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.RestoreVerificationPlan{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	return obj, nil
}

func (s *BackupDRV1) CreateRestoreVerificationPlan(ctx context.Context, req *pb.CreateRestoreVerificationPlanRequest) (*longrunningpb.Operation, error) {
	reqName := fmt.Sprintf("%s/restoreVerificationPlans/%s", req.GetParent(), req.GetRestoreVerificationPlanId())
	name, err := s.parseRestoreVerificationPlanName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := proto.CloneOf(req.GetRestoreVerificationPlan())
	obj.Name = fqn
	now := time.Now()
	obj.CreateTime = timestamppb.New(now)
	obj.UpdateTime = timestamppb.New(now)
	obj.State = pb.RestoreVerificationPlan_CREATING

	if obj.GetTimeZone() == "" {
		obj.TimeZone = "UTC"
	}
	if obj.GetSuccessCleanupRule() == nil {
		obj.SuccessCleanupRule = &pb.RestoreVerificationCleanupRule{
			CleanupDelay: durationpb.New(0),
			SkipCleanup:  proto.Bool(false),
		}
	} else {
		if obj.SuccessCleanupRule.CleanupDelay == nil {
			obj.SuccessCleanupRule.CleanupDelay = durationpb.New(0)
		}
		if obj.SuccessCleanupRule.SkipCleanup == nil {
			obj.SuccessCleanupRule.SkipCleanup = proto.Bool(false)
		}
	}
	if obj.GetFailureCleanupRule() == nil {
		obj.FailureCleanupRule = &pb.RestoreVerificationCleanupRule{
			CleanupDelay: durationpb.New(0),
			SkipCleanup:  proto.Bool(false),
		}
	} else {
		if obj.FailureCleanupRule.CleanupDelay == nil {
			obj.FailureCleanupRule.CleanupDelay = durationpb.New(0)
		}
		if obj.FailureCleanupRule.SkipCleanup == nil {
			obj.FailureCleanupRule.SkipCleanup = proto.Bool(false)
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
		obj.State = pb.RestoreVerificationPlan_ACTIVE
		lroMetadata.EndTime = timestamppb.New(time.Now())
		if err := s.storage.Update(ctx, fqn, obj); err != nil {
			return nil, err
		}

		return obj, nil
	})
}

func (s *BackupDRV1) DeleteRestoreVerificationPlan(ctx context.Context, req *pb.DeleteRestoreVerificationPlanRequest) (*longrunningpb.Operation, error) {
	name, err := s.parseRestoreVerificationPlanName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	deleted := &pb.RestoreVerificationPlan{}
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

func (s *BackupDRV1) ListRestoreVerificationPlans(ctx context.Context, req *pb.ListRestoreVerificationPlansRequest) (*pb.ListRestoreVerificationPlansResponse, error) {
	name, err := s.parseRestoreVerificationPlanName(req.GetParent() + "/restoreVerificationPlans/dummy")
	if err != nil {
		return nil, err
	}

	response := &pb.ListRestoreVerificationPlansResponse{}

	findPrefix := strings.TrimSuffix(name.String(), "dummy")

	listKind := (&pb.RestoreVerificationPlan{}).ProtoReflect().Descriptor()

	if err := s.storage.List(ctx, listKind, storage.ListOptions{}, func(obj proto.Message) error {
		plan := obj.(*pb.RestoreVerificationPlan)
		if strings.HasPrefix(plan.GetName(), findPrefix) {
			response.RestoreVerificationPlans = append(response.RestoreVerificationPlans, plan)
		}
		return nil
	}); err != nil {
		return nil, err
	}

	return response, nil
}

type restoreVerificationPlanName struct {
	Project                 *projects.ProjectData
	Location                string
	RestoreVerificationPlan string
}

func (n *restoreVerificationPlanName) String() string {
	return fmt.Sprintf("projects/%s/locations/%s/restoreVerificationPlans/%s", n.Project.ID, n.Location, n.RestoreVerificationPlan)
}

func (s *MockService) parseRestoreVerificationPlanName(name string) (*restoreVerificationPlanName, error) {
	tokens := strings.Split(name, "/")

	if len(tokens) == 6 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "restoreVerificationPlans" {
		project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
		if err != nil {
			return nil, err
		}

		name := &restoreVerificationPlanName{
			Project:                 project,
			Location:                tokens[3],
			RestoreVerificationPlan: tokens[5],
		}

		return name, nil
	}

	return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
}
