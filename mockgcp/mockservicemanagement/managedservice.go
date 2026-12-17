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
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type serviceManagerServer struct {
	*MockService
	pb.UnimplementedServiceManagerServer
}

func (s *MockService) fqn(serviceName string) string {
	return "services/" + strings.TrimPrefix(serviceName, "services/")
}

func (s *serviceManagerServer) GetService(ctx context.Context, req *pb.GetServiceRequest) (*pb.ManagedService, error) {
	serviceName := req.GetServiceName()
	if serviceName == "" {
		return nil, status.Errorf(codes.InvalidArgument, "service_name is required")
	}

	fqn := s.fqn(serviceName)
	obj := &pb.ManagedService{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.PermissionDenied, "Service '%s' not found or permission denied.", serviceName)
		}
		return nil, err
	}

	return obj, nil
}

func (s *serviceManagerServer) CreateService(ctx context.Context, req *pb.CreateServiceRequest) (*longrunningpb.Operation, error) {
	service := req.GetService()
	if service == nil {
		return nil, status.Errorf(codes.InvalidArgument, "service is required")
	}

	serviceName := service.GetServiceName()
	if serviceName == "" {
		return nil, status.Errorf(codes.InvalidArgument, "service_name is required")
	}

	fqn := s.fqn(serviceName)
	obj := proto.Clone(service).(*pb.ManagedService)

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	opName := fmt.Sprintf("operations/services.%s-0", serviceName)
	now := timestamppb.Now()

	initMetadata := &pb.OperationMetadata{
		ResourceNames: []string{"services/" + serviceName},
		StartTime:     now,
	}
	initMetadataAny, err := anypb.New(initMetadata)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "building metadata: %v", err)
	}

	serviceAny, err := anypb.New(obj)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "building response: %v", err)
	}

	initialOp := &longrunningpb.Operation{
		Name:     opName,
		Done:     false,
		Metadata: initMetadataAny,
		Result: &longrunningpb.Operation_Response{
			Response: serviceAny,
		},
	}

	doneMetadata := &pb.OperationMetadata{
		ResourceNames:      []string{"services/" + serviceName},
		StartTime:          now,
		ProgressPercentage: 100,
	}
	doneMetadataAny, err := anypb.New(doneMetadata)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "building done metadata: %v", err)
	}

	finishedOp := &longrunningpb.Operation{
		Name:     opName,
		Done:     true,
		Metadata: doneMetadataAny,
		Result: &longrunningpb.Operation_Response{
			Response: serviceAny,
		},
	}

	if err := s.storage.Create(ctx, opName, finishedOp); err != nil {
		return nil, err
	}

	return initialOp, nil
}

func (s *serviceManagerServer) DeleteService(ctx context.Context, req *pb.DeleteServiceRequest) (*longrunningpb.Operation, error) {
	serviceName := req.GetServiceName()
	if serviceName == "" {
		return nil, status.Errorf(codes.InvalidArgument, "service_name is required")
	}

	fqn := s.fqn(serviceName)
	existing := &pb.ManagedService{}
	if err := s.storage.Get(ctx, fqn, existing); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.PermissionDenied, "Service '%s' not found or permission denied.", serviceName)
		}
		return nil, err
	}

	if err := s.storage.Delete(ctx, fqn, existing); err != nil {
		return nil, err
	}

	opName := fmt.Sprintf("operations/services.%s-1", serviceName)
	now := timestamppb.Now()

	initMetadata := &pb.OperationMetadata{
		ResourceNames: []string{"services/" + serviceName},
		StartTime:     now,
	}
	initMetadataAny, err := anypb.New(initMetadata)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "building metadata: %v", err)
	}

	emptyAny, err := anypb.New(&emptypb.Empty{})
	if err != nil {
		return nil, status.Errorf(codes.Internal, "building response: %v", err)
	}

	initialOp := &longrunningpb.Operation{
		Name:     opName,
		Done:     false,
		Metadata: initMetadataAny,
		Result: &longrunningpb.Operation_Response{
			Response: emptyAny,
		},
	}

	doneMetadata := &pb.OperationMetadata{
		ResourceNames:      []string{"services/" + serviceName},
		StartTime:          now,
		ProgressPercentage: 100,
		Steps: []*pb.OperationMetadata_Step{
			{Description: "update Service Controller", Status: pb.OperationMetadata_DONE},
			{Description: "update DNS", Status: pb.OperationMetadata_DONE},
			{Description: "update quota server", Status: pb.OperationMetadata_DONE},
			{Description: "update QUOTA_ENFORCEMENT", Status: pb.OperationMetadata_DONE},
			{Description: "update StackdriverConfig", Status: pb.OperationMetadata_DONE},
		},
	}
	doneMetadataAny, err := anypb.New(doneMetadata)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "building done metadata: %v", err)
	}

	finishedOp := &longrunningpb.Operation{
		Name:     opName,
		Done:     true,
		Metadata: doneMetadataAny,
		Result: &longrunningpb.Operation_Response{
			Response: emptyAny,
		},
	}

	if err := s.storage.Create(ctx, opName, finishedOp); err != nil {
		if status.Code(err) == codes.AlreadyExists {
			if err := s.storage.Update(ctx, opName, finishedOp); err != nil {
				return nil, err
			}
		} else {
			return nil, err
		}
	}

	return initialOp, nil
}
