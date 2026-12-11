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

package mockspanner

import (
	"context"
	"fmt"
	"strings"

	"google.golang.org/genproto/googleapis/longrunning"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/generated/mockgcp/spanner/admin/instance/v1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
)

func (s *SpannerInstanceV1) GetInstancePartition(ctx context.Context, req *pb.GetInstancePartitionRequest) (*pb.InstancePartition, error) {
	name, err := s.parseInstancePartitionName(req.GetName())
	if err != nil {
		return nil, err
	}
	fqn := name.String()

	obj := &pb.InstancePartition{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Instance partition not found: %s", fqn)
		}
		return nil, err
	}

	return obj, nil
}

func (s *SpannerInstanceV1) CreateInstancePartition(ctx context.Context, req *pb.CreateInstancePartitionRequest) (*longrunning.Operation, error) {
	instanceName, err := s.parseInstanceName(req.GetParent())
	if err != nil {
		return nil, err
	}

	// Verify parent instance exists
	parentInstance := &pb.Instance{}
	if err := s.storage.Get(ctx, instanceName.String(), parentInstance); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Instance not found: %s", instanceName.String())
		}
		return nil, err
	}

	if req.GetInstancePartitionId() == "" {
		return nil, status.Errorf(codes.InvalidArgument, "instance_partition_id is required")
	}

	fqn := fmt.Sprintf("%s/instancePartitions/%s", instanceName.String(), req.GetInstancePartitionId())

	existing := &pb.InstancePartition{}
	if err := s.storage.Get(ctx, fqn, existing); err == nil {
		return nil, status.Errorf(codes.AlreadyExists, "Instance partition already exists: %s", fqn)
	}

	now := timestamppb.Now()
	obj := proto.Clone(req.GetInstancePartition()).(*pb.InstancePartition)
	obj.Name = fqn
	obj.State = pb.InstancePartition_READY
	obj.CreateTime = now
	obj.UpdateTime = now

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	initPartition := proto.Clone(obj).(*pb.InstancePartition)
	initPartition.CreateTime = nil
	initPartition.UpdateTime = nil

	metadata := &pb.CreateInstancePartitionMetadata{
		InstancePartition: initPartition,
		StartTime:         now,
	}

	return s.operations.StartLRO(ctx, fqn, metadata, func() (proto.Message, error) {
		metadata.EndTime = now
		metadata.InstancePartition = proto.Clone(obj).(*pb.InstancePartition)
		retObj := proto.Clone(obj)
		return retObj, nil
	})
}

func (s *SpannerInstanceV1) UpdateInstancePartition(ctx context.Context, req *pb.UpdateInstancePartitionRequest) (*longrunning.Operation, error) {
	if req.GetInstancePartition() == nil {
		return nil, status.Errorf(codes.InvalidArgument, "instance_partition is required")
	}

	name, err := s.parseInstancePartitionName(req.GetInstancePartition().GetName())
	if err != nil {
		return nil, err
	}
	fqn := name.String()

	obj := &pb.InstancePartition{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Instance partition not found: %s", fqn)
		}
		return nil, err
	}

	now := timestamppb.Now()
	obj.UpdateTime = now

	updated := req.GetInstancePartition()
	paths := req.GetFieldMask().GetPaths()
	for _, path := range paths {
		switch path {
		case "displayName", "display_name":
			obj.DisplayName = updated.GetDisplayName()
		case "nodeCount", "node_count":
			obj.ComputeCapacity = &pb.InstancePartition_NodeCount{NodeCount: updated.GetNodeCount()}
		case "processingUnits", "processing_units":
			obj.ComputeCapacity = &pb.InstancePartition_ProcessingUnits{ProcessingUnits: updated.GetProcessingUnits()}
		case "config":
			obj.Config = updated.GetConfig()
		default:
			return nil, status.Errorf(codes.InvalidArgument, "update_mask path %q not valid", path)
		}
	}

	if err := s.storage.Update(ctx, fqn, obj); err != nil {
		return nil, err
	}

	metadata := &pb.UpdateInstancePartitionMetadata{
		InstancePartition: proto.Clone(obj).(*pb.InstancePartition),
		StartTime:         now,
	}

	return s.operations.StartLRO(ctx, fqn, metadata, func() (proto.Message, error) {
		metadata.EndTime = now
		retObj := proto.Clone(obj)
		return retObj, nil
	})
}

func (s *SpannerInstanceV1) DeleteInstancePartition(ctx context.Context, req *pb.DeleteInstancePartitionRequest) (*emptypb.Empty, error) {
	name, err := s.parseInstancePartitionName(req.GetName())
	if err != nil {
		return nil, err
	}
	fqn := name.String()

	existing := &pb.InstancePartition{}
	if err := s.storage.Delete(ctx, fqn, existing); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Instance partition not found: %s", fqn)
		}
		return nil, err
	}

	return &emptypb.Empty{}, nil
}

func (s *SpannerInstanceV1) ListInstancePartitions(ctx context.Context, req *pb.ListInstancePartitionsRequest) (*pb.ListInstancePartitionsResponse, error) {
	instanceName, err := s.parseInstanceName(req.GetParent())
	if err != nil {
		return nil, err
	}

	// Verify parent instance exists
	parentInstance := &pb.Instance{}
	if err := s.storage.Get(ctx, instanceName.String(), parentInstance); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Instance not found: %s", instanceName.String())
		}
		return nil, err
	}

	prefix := instanceName.String() + "/instancePartitions/"
	list := make([]*pb.InstancePartition, 0)
	snapshotKind := (&pb.InstancePartition{}).ProtoReflect().Descriptor()
	if err := s.storage.List(ctx, snapshotKind, storage.ListOptions{
		Prefix: prefix,
	}, func(obj protoreflect.ProtoMessage) error {
		snapshot, ok := obj.(*pb.InstancePartition)
		if !ok {
			return status.Errorf(codes.Internal, "unexpected type %T in ListInstancePartitions", obj)
		}
		if strings.HasPrefix(snapshot.Name, prefix) {
			list = append(list, snapshot)
		}
		return nil
	}); err != nil {
		return nil, err
	}
	return &pb.ListInstancePartitionsResponse{InstancePartitions: list}, nil
}
