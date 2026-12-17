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
// proto.message: google.cloud.netapp.v1.Snapshot

package mocknetapp

import (
	"context"
	"fmt"
	"strings"
	"time"

	"cloud.google.com/go/longrunning/autogen/longrunningpb"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "cloud.google.com/go/netapp/apiv1/netapppb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/fields"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
)

func (s *backupVaultsService) GetSnapshot(ctx context.Context, req *pb.GetSnapshotRequest) (*pb.Snapshot, error) {
	name, err := s.parseSnapshotName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.Snapshot{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	cloned := proto.Clone(obj).(*pb.Snapshot)
	s.populateDefaultsForSnapshot(ctx, cloned, name)
	return cloned, nil
}

func (s *backupVaultsService) ListSnapshots(ctx context.Context, req *pb.ListSnapshotsRequest) (*pb.ListSnapshotsResponse, error) {
	parentVol, err := s.parseVolumeName(req.GetParent())
	if err != nil {
		return nil, err
	}

	response := &pb.ListSnapshotsResponse{}

	findPrefix := fmt.Sprintf("%s/snapshots/", parentVol.String())

	snapshotKind := (&pb.Snapshot{}).ProtoReflect().Descriptor()
	if err := s.storage.List(ctx, snapshotKind, storage.ListOptions{Prefix: findPrefix}, func(obj proto.Message) error {
		cloned := proto.Clone(obj).(*pb.Snapshot)
		s.populateDefaultsForSnapshot(ctx, cloned, nil)
		response.Snapshots = append(response.Snapshots, cloned)
		return nil
	}); err != nil {
		return nil, err
	}

	return response, nil
}

func (s *backupVaultsService) CreateSnapshot(ctx context.Context, req *pb.CreateSnapshotRequest) (*longrunningpb.Operation, error) {
	parentVol, err := s.parseVolumeName(req.GetParent())
	if err != nil {
		return nil, err
	}

	parentFQN := parentVol.String()
	parentObj := &pb.Volume{}
	if err := s.storage.Get(ctx, parentFQN, parentObj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", parentFQN)
		}
		return nil, err
	}

	reqName := fmt.Sprintf("%s/snapshots/%s", req.GetParent(), req.GetSnapshotId())
	name, err := s.parseSnapshotName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	now := time.Now()

	obj := proto.Clone(req.GetSnapshot()).(*pb.Snapshot)
	obj.Name = fqn
	obj.CreateTime = timestamppb.New(now)

	s.populateDefaultsForSnapshot(ctx, obj, name)

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	lroObj := proto.Clone(obj).(*pb.Snapshot)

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
		return lroObj, nil
	})
}

func (s *backupVaultsService) UpdateSnapshot(ctx context.Context, req *pb.UpdateSnapshotRequest) (*longrunningpb.Operation, error) {
	name, err := s.parseSnapshotName(req.GetSnapshot().GetName())
	if err != nil {
		return nil, err
	}
	fqn := name.String()

	obj := &pb.Snapshot{}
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

	if err := fields.UpdateByFieldMask(obj, req.GetSnapshot(), paths); err != nil {
		return nil, fmt.Errorf("update field_mask.paths: %w", err)
	}

	s.populateDefaultsForSnapshot(ctx, obj, name)

	if err := s.storage.Update(ctx, fqn, obj); err != nil {
		return nil, err
	}

	lroObj := proto.Clone(obj).(*pb.Snapshot)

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
		return lroObj, nil
	})
}

func (s *backupVaultsService) DeleteSnapshot(ctx context.Context, req *pb.DeleteSnapshotRequest) (*longrunningpb.Operation, error) {
	name, err := s.parseSnapshotName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	existing := &pb.Snapshot{}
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

func (s *backupVaultsService) populateDefaultsForSnapshot(ctx context.Context, obj *pb.Snapshot, name *snapshotName) {
	if obj.State == pb.Snapshot_STATE_UNSPECIFIED {
		obj.State = pb.Snapshot_READY
	}
	if obj.StateDetails == "" {
		obj.StateDetails = "Available for use"
	}
	// TODO: proto3 zero-value gap for used_bytes: real GCP calculates storage usage for snapshot in bytes.
}

type snapshotName struct {
	Project    *projects.ProjectData
	Location   string
	VolumeId   string
	SnapshotId string
}

func (n *snapshotName) String() string {
	return fmt.Sprintf("projects/%s/locations/%s/volumes/%s/snapshots/%s", n.Project.ID, n.Location, n.VolumeId, n.SnapshotId)
}

func (s *backupVaultsService) parseSnapshotName(name string) (*snapshotName, error) {
	tokens := strings.Split(name, "/")
	if len(tokens) == 8 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "volumes" && tokens[6] == "snapshots" {
		project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
		if err != nil {
			return nil, err
		}

		return &snapshotName{
			Project:    project,
			Location:   tokens[3],
			VolumeId:   tokens[5],
			SnapshotId: tokens[7],
		}, nil
	}

	return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
}
