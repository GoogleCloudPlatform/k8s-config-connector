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
// proto.service: google.cloud.tpu.v2.Tpu
// proto.message: google.cloud.tpu.v2.QueuedResource

package mocktpu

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
	pb "github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/generated/mockgcp/cloud/tpu/v2"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
	commonpb "google.golang.org/genproto/googleapis/cloud/common"
	longrunningpb "google.golang.org/genproto/googleapis/longrunning"
)

type queuedResourceName struct {
	Project        *projects.ProjectData
	Location       string
	QueuedResource string
}

func (n *queuedResourceName) String() string {
	return fmt.Sprintf("projects/%s/locations/%s/queuedResources/%s", n.Project.ID, n.Location, n.QueuedResource)
}

func (s *MockService) parseQueuedResourceName(name string) (*queuedResourceName, error) {
	tokens := strings.Split(name, "/")
	if len(tokens) == 6 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "queuedResources" {
		project, err := s.Projects.GetProjectByID(tokens[1])
		if err != nil {
			return nil, err
		}
		return &queuedResourceName{
			Project:        project,
			Location:       tokens[3],
			QueuedResource: tokens[5],
		}, nil
	}
	return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
}

func (s *TpuServer) GetQueuedResource(ctx context.Context, req *pb.GetQueuedResourceRequest) (*pb.QueuedResource, error) {
	name, err := s.parseQueuedResourceName(req.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	obj := &pb.QueuedResource{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "QueuedResource %q not found", fqn)
		}
		return nil, err
	}
	return obj, nil
}

func (s *TpuServer) ListQueuedResources(ctx context.Context, req *pb.ListQueuedResourcesRequest) (*pb.ListQueuedResourcesResponse, error) {
	response := &pb.ListQueuedResourcesResponse{}
	findPrefix := req.Parent + "/queuedResources/"

	resourceKind := (&pb.QueuedResource{}).ProtoReflect().Descriptor()
	if err := s.storage.List(ctx, resourceKind, storage.ListOptions{}, func(obj proto.Message) error {
		qr := obj.(*pb.QueuedResource)
		if strings.HasPrefix(qr.Name, findPrefix) {
			response.QueuedResources = append(response.QueuedResources, qr)
		}
		return nil
	}); err != nil {
		return nil, fmt.Errorf("error listing %s: %w", resourceKind.Name(), err)
	}
	return response, nil
}

func (s *TpuServer) CreateQueuedResource(ctx context.Context, req *pb.CreateQueuedResourceRequest) (*longrunningpb.Operation, error) {
	reqName := req.Parent + "/queuedResources/" + req.QueuedResourceId
	name, err := s.parseQueuedResourceName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	now := time.Now()

	obj := proto.CloneOf(req.GetQueuedResource())
	obj.Name = fqn
	obj.CreateTime = timestamppb.New(now)
	obj.State = &pb.QueuedResourceState{
		State:          pb.QueuedResourceState_ACTIVE,
		StateInitiator: pb.QueuedResourceState_SERVICE,
		StateData: &pb.QueuedResourceState_ActiveData_{
			ActiveData: &pb.QueuedResourceState_ActiveData{},
		},
	}

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	lroPrefix := fmt.Sprintf("projects/%s/locations/%s", name.Project.ID, name.Location)
	lroMetadata := &commonpb.OperationMetadata{
		CreateTime: timestamppb.New(now),
		Target:     name.String(),
		Verb:       "create",
		ApiVersion: "v2",
	}

	return s.operations.StartLRO(ctx, lroPrefix, lroMetadata, func() (proto.Message, error) {
		lroMetadata.EndTime = timestamppb.Now()
		return obj, nil
	})
}

func (s *TpuServer) DeleteQueuedResource(ctx context.Context, req *pb.DeleteQueuedResourceRequest) (*longrunningpb.Operation, error) {
	name, err := s.parseQueuedResourceName(req.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	deleted := &pb.QueuedResource{}
	if err := s.storage.Delete(ctx, fqn, deleted); err != nil {
		return nil, err
	}

	now := time.Now()
	lroPrefix := fmt.Sprintf("projects/%s/locations/%s", name.Project.ID, name.Location)
	lroMetadata := &commonpb.OperationMetadata{
		CreateTime: timestamppb.New(now),
		Target:     name.String(),
		Verb:       "delete",
		ApiVersion: "v2",
	}

	return s.operations.StartLRO(ctx, lroPrefix, lroMetadata, func() (proto.Message, error) {
		lroMetadata.EndTime = timestamppb.Now()
		return &emptypb.Empty{}, nil
	})
}

func (s *TpuServer) ResetQueuedResource(ctx context.Context, req *pb.ResetQueuedResourceRequest) (*longrunningpb.Operation, error) {
	name, err := s.parseQueuedResourceName(req.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	obj := &pb.QueuedResource{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		return nil, err
	}

	now := time.Now()
	lroPrefix := fmt.Sprintf("projects/%s/locations/%s", name.Project.ID, name.Location)
	lroMetadata := &commonpb.OperationMetadata{
		CreateTime: timestamppb.New(now),
		Target:     name.String(),
		Verb:       "reset",
		ApiVersion: "v2",
	}

	return s.operations.StartLRO(ctx, lroPrefix, lroMetadata, func() (proto.Message, error) {
		lroMetadata.EndTime = timestamppb.Now()
		return obj, nil
	})
}
