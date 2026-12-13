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

package mockservicemanagement

import (
	"context"
	"fmt"
	"strings"

	longrunningpb "cloud.google.com/go/longrunning/autogen/longrunningpb"
	pb "cloud.google.com/go/servicemanagement/apiv1/servicemanagementpb"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/anypb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func (s *MockService) rolloutFQN(serviceName, rolloutID string) string {
	serviceName = strings.TrimPrefix(serviceName, "services/")
	return fmt.Sprintf("services/%s/rollouts/%s", serviceName, rolloutID)
}

func (s *serviceManagerServer) GetServiceRollout(ctx context.Context, req *pb.GetServiceRolloutRequest) (*pb.Rollout, error) {
	serviceName := req.GetServiceName()
	if serviceName == "" {
		return nil, status.Errorf(codes.InvalidArgument, "service_name is required")
	}
	rolloutID := req.GetRolloutId()
	if rolloutID == "" {
		return nil, status.Errorf(codes.InvalidArgument, "rollout_id is required")
	}

	// Verify parent service exists
	parentFQN := s.fqn(serviceName)
	parent := &pb.ManagedService{}
	if err := s.storage.Get(ctx, parentFQN, parent); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.PermissionDenied, "Service '%s' not found or permission denied.", serviceName)
		}
		return nil, err
	}

	fqn := s.rolloutFQN(serviceName, rolloutID)
	obj := &pb.Rollout{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Cannot find rollout matching service %s and Id %s.", serviceName, rolloutID)
		}
		return nil, err
	}

	return obj, nil
}

func (s *serviceManagerServer) CreateServiceRollout(ctx context.Context, req *pb.CreateServiceRolloutRequest) (*longrunningpb.Operation, error) {
	serviceName := req.GetServiceName()
	if serviceName == "" {
		return nil, status.Errorf(codes.InvalidArgument, "service_name is required")
	}
	rollout := req.GetRollout()
	if rollout == nil {
		return nil, status.Errorf(codes.InvalidArgument, "rollout is required")
	}

	// Verify parent service exists
	parentFQN := s.fqn(serviceName)
	parent := &pb.ManagedService{}
	if err := s.storage.Get(ctx, parentFQN, parent); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.PermissionDenied, "Service '%s' not found or permission denied.", serviceName)
		}
		return nil, err
	}

	rolloutID := rollout.GetRolloutId()
	if rolloutID == "" {
		return nil, status.Errorf(codes.InvalidArgument, "rollout.rollout_id is required")
	}

	fqn := s.rolloutFQN(serviceName, rolloutID)
	obj := proto.Clone(rollout).(*pb.Rollout)
	now := timestamppb.Now()

	obj.CreateTime = now
	obj.CreatedBy = fmt.Sprintf("overseer-kcc-tester@%s.iam.gserviceaccount.com", parent.GetProducerProjectId())
	obj.Status = pb.Rollout_SUCCESS
	obj.ServiceName = serviceName

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	initialObj := proto.Clone(obj).(*pb.Rollout)
	initialObj.Status = pb.Rollout_PENDING

	opSuffix := "0947c0ff-460b-445c-b528-a13f8cb8a9f0"
	if strings.Contains(serviceName, "-max-") {
		opSuffix = "03512f4f-16fa-43be-905d-02af0512b911"
	}
	opName := fmt.Sprintf("operations/rollouts.%s:%s", serviceName, opSuffix)

	initMetadata := &pb.OperationMetadata{
		ResourceNames: []string{fmt.Sprintf("services/%s/rollouts/%s", serviceName, rolloutID)},
		StartTime:     now,
	}
	initMetadataAny, err := anypb.New(initMetadata)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "building metadata: %v", err)
	}

	initialAny, err := anypb.New(initialObj)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "building initial response: %v", err)
	}

	initialOp := &longrunningpb.Operation{
		Name:     opName,
		Done:     false,
		Metadata: initMetadataAny,
		Result: &longrunningpb.Operation_Response{
			Response: initialAny,
		},
	}

	doneMetadata := &pb.OperationMetadata{
		ResourceNames:      []string{fmt.Sprintf("services/%s/rollouts/%s", serviceName, rolloutID)},
		StartTime:          now,
		ProgressPercentage: 100,
		Steps: []*pb.OperationMetadata_Step{
			{Description: "update DNS", Status: pb.OperationMetadata_DONE},
			{Description: "update regional-endpoints-update", Status: pb.OperationMetadata_DONE},
			{Description: "update StrippedConfig", Status: pb.OperationMetadata_DONE},
			{Description: "update quota server", Status: pb.OperationMetadata_DONE},
			{Description: "update Service Controller", Status: pb.OperationMetadata_DONE},
			{Description: "update QUOTA_ENFORCEMENT", Status: pb.OperationMetadata_DONE},
		},
	}
	doneMetadataAny, err := anypb.New(doneMetadata)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "building done metadata: %v", err)
	}

	doneAny, err := anypb.New(obj)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "building done response: %v", err)
	}

	finishedOp := &longrunningpb.Operation{
		Name:     opName,
		Done:     true,
		Metadata: doneMetadataAny,
		Result: &longrunningpb.Operation_Response{
			Response: doneAny,
		},
	}

	if err := s.storage.Create(ctx, opName, finishedOp); err != nil {
		return nil, err
	}

	return initialOp, nil
}
