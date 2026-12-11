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

package mocknetapp

import (
	"context"
	"fmt"
	"strings"
	"time"

	"cloud.google.com/go/longrunning/autogen/longrunningpb"
	pb "cloud.google.com/go/netapp/apiv1/netapppb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type replicationName struct {
	Project       *projects.ProjectData
	Location      string
	Volume        string
	ReplicationId string
}

func (n *replicationName) String() string {
	return fmt.Sprintf("projects/%s/locations/%s/volumes/%s/replications/%s", n.Project.ID, n.Location, n.Volume, n.ReplicationId)
}

func (s *MockService) parseReplicationName(name string) (*replicationName, error) {
	tokens := strings.Split(name, "/")
	if len(tokens) == 8 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "volumes" && tokens[6] == "replications" {
		project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
		if err != nil {
			return nil, err
		}
		return &replicationName{
			Project:       project,
			Location:      tokens[3],
			Volume:        tokens[5],
			ReplicationId: tokens[7],
		}, nil
	}
	return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
}

func (s *backupVaultsService) GetReplication(ctx context.Context, req *pb.GetReplicationRequest) (*pb.Replication, error) {
	name, err := s.parseReplicationName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.Replication{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	return proto.Clone(obj).(*pb.Replication), nil
}

func (s *backupVaultsService) ListReplications(ctx context.Context, req *pb.ListReplicationsRequest) (*pb.ListReplicationsResponse, error) {
	parent, err := s.parseVolumeName(req.GetParent())
	if err != nil {
		return nil, err
	}

	response := &pb.ListReplicationsResponse{}
	findPrefix := fmt.Sprintf("%s/replications/", parent.String())

	replicationKind := (&pb.Replication{}).ProtoReflect().Descriptor()
	if err := s.storage.List(ctx, replicationKind, storage.ListOptions{Prefix: findPrefix}, func(obj proto.Message) error {
		cloned := proto.Clone(obj).(*pb.Replication)
		response.Replications = append(response.Replications, cloned)
		return nil
	}); err != nil {
		return nil, err
	}

	return response, nil
}

func (s *backupVaultsService) CreateReplication(ctx context.Context, req *pb.CreateReplicationRequest) (*longrunningpb.Operation, error) {
	parentVol, err := s.parseVolumeName(req.GetParent())
	if err != nil {
		return nil, err
	}

	existingVol := &pb.Volume{}
	if err := s.storage.Get(ctx, parentVol.String(), existingVol); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", parentVol.String())
		}
		return nil, err
	}

	reqName := fmt.Sprintf("%s/replications/%s", parentVol.String(), req.GetReplicationId())
	name, err := s.parseReplicationName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	destParams := req.GetReplication().GetDestinationVolumeParameters()
	var destLocation string
	var destVolID string
	if destParams != nil {
		destTokens := strings.Split(destParams.GetStoragePool(), "/")
		if len(destTokens) >= 4 && destTokens[2] == "locations" {
			destLocation = destTokens[3]
		}
		destVolID = destParams.GetVolumeId()
	}
	if destVolID == "" {
		destVolID = parentVol.VolumeId
	}
	if destLocation == "" {
		destLocation = parentVol.Location
	}

	destVolName := fmt.Sprintf("projects/%d/locations/%s/volumes/%s", name.Project.Number, destLocation, destVolID)
	sourceVolName := fmt.Sprintf("projects/%d/locations/%s/volumes/%s", name.Project.Number, parentVol.Location, parentVol.VolumeId)

	// Create destination volume in storage so deletion of destination volume succeeds
	destVolCanonicalName := fmt.Sprintf("projects/%s/locations/%s/volumes/%s", name.Project.ID, destLocation, destVolID)
	destVolObj := &pb.Volume{
		Name:         destVolCanonicalName,
		State:        pb.Volume_READY,
		StateDetails: "Available for use",
	}
	if destParams != nil {
		destVolObj.StoragePool = destParams.GetStoragePool()
		destVolObj.ShareName = destParams.GetShareName()
		destVolObj.Description = destParams.GetDescription()
	}
	_ = s.storage.Create(ctx, destVolCanonicalName, destVolObj)

	now := time.Now()
	obj := proto.Clone(req.GetReplication()).(*pb.Replication)
	obj.Name = fqn
	obj.CreateTime = timestamppb.New(now)
	obj.SourceVolume = sourceVolName
	obj.DestinationVolume = destVolName
	obj.DestinationVolumeParameters = nil
	obj.Healthy = proto.Bool(true)
	obj.Role = pb.Replication_SOURCE
	obj.State = pb.Replication_READY
	obj.StateDetails = "Available for use"
	obj.MirrorState = pb.Replication_MIRRORED

	if obj.Description == nil {
		obj.Description = proto.String("")
	}
	if obj.TransferStats == nil {
		obj.TransferStats = &pb.TransferStats{
			LagDuration:           durationpb.New(0),
			LastTransferBytes:     proto.Int64(0),
			LastTransferDuration:  durationpb.New(0),
			LastTransferError:     proto.String(""),
			TotalTransferDuration: durationpb.New(0),
			TransferBytes:         proto.Int64(0),
		}
	}

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	lroObj := proto.Clone(obj).(*pb.Replication)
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

func (s *backupVaultsService) UpdateReplication(ctx context.Context, req *pb.UpdateReplicationRequest) (*longrunningpb.Operation, error) {
	name, err := s.parseReplicationName(req.GetReplication().GetName())
	if err != nil {
		return nil, err
	}
	fqn := name.String()

	existing := &pb.Replication{}
	if err := s.storage.Get(ctx, fqn, existing); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	updated := proto.Clone(existing).(*pb.Replication)
	paths := req.GetUpdateMask().GetPaths()
	if len(paths) == 0 {
		paths = []string{"replication_schedule", "description", "labels"}
	}

	for _, path := range paths {
		switch path {
		case "replication_schedule", "replicationSchedule":
			updated.ReplicationSchedule = req.GetReplication().GetReplicationSchedule()
		case "description":
			updated.Description = req.GetReplication().Description
			if updated.Description == nil {
				updated.Description = proto.String("")
			}
		case "labels":
			updated.Labels = req.GetReplication().GetLabels()
		}
	}

	if err := s.storage.Update(ctx, fqn, updated); err != nil {
		return nil, err
	}

	lroObj := proto.Clone(updated).(*pb.Replication)
	prefix := fmt.Sprintf("projects/%s/locations/%s", name.Project.ID, name.Location)
	metadata := &pb.OperationMetadata{
		CreateTime: timestamppb.Now(),
		Target:     fqn,
		Verb:       "update",
		ApiVersion: "v1",
	}
	return s.operations.StartLRO(ctx, prefix, metadata, func() (proto.Message, error) {
		metadata.EndTime = timestamppb.Now()
		return lroObj, nil
	})
}

func (s *backupVaultsService) StopReplication(ctx context.Context, req *pb.StopReplicationRequest) (*longrunningpb.Operation, error) {
	name, err := s.parseReplicationName(req.GetName())
	if err != nil {
		return nil, err
	}
	fqn := name.String()

	existing := &pb.Replication{}
	if err := s.storage.Get(ctx, fqn, existing); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	updated := proto.Clone(existing).(*pb.Replication)
	updated.MirrorState = pb.Replication_STOPPED

	if err := s.storage.Update(ctx, fqn, updated); err != nil {
		return nil, err
	}

	lroObj := proto.Clone(updated).(*pb.Replication)
	prefix := fmt.Sprintf("projects/%s/locations/%s", name.Project.ID, name.Location)
	metadata := &pb.OperationMetadata{
		CreateTime: timestamppb.Now(),
		Target:     fqn,
		Verb:       "stop",
		ApiVersion: "v1",
	}
	return s.operations.StartLRO(ctx, prefix, metadata, func() (proto.Message, error) {
		metadata.EndTime = timestamppb.Now()
		return lroObj, nil
	})
}

func (s *backupVaultsService) ResumeReplication(ctx context.Context, req *pb.ResumeReplicationRequest) (*longrunningpb.Operation, error) {
	name, err := s.parseReplicationName(req.GetName())
	if err != nil {
		return nil, err
	}
	fqn := name.String()

	existing := &pb.Replication{}
	if err := s.storage.Get(ctx, fqn, existing); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	updated := proto.Clone(existing).(*pb.Replication)
	updated.MirrorState = pb.Replication_MIRRORED

	if err := s.storage.Update(ctx, fqn, updated); err != nil {
		return nil, err
	}

	lroObj := proto.Clone(updated).(*pb.Replication)
	prefix := fmt.Sprintf("projects/%s/locations/%s", name.Project.ID, name.Location)
	metadata := &pb.OperationMetadata{
		CreateTime: timestamppb.Now(),
		Target:     fqn,
		Verb:       "resume",
		ApiVersion: "v1",
	}
	return s.operations.StartLRO(ctx, prefix, metadata, func() (proto.Message, error) {
		metadata.EndTime = timestamppb.Now()
		return lroObj, nil
	})
}

func (s *backupVaultsService) ReverseReplicationDirection(ctx context.Context, req *pb.ReverseReplicationDirectionRequest) (*longrunningpb.Operation, error) {
	name, err := s.parseReplicationName(req.GetName())
	if err != nil {
		return nil, err
	}
	fqn := name.String()

	existing := &pb.Replication{}
	if err := s.storage.Get(ctx, fqn, existing); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	updated := proto.Clone(existing).(*pb.Replication)
	updated.SourceVolume, updated.DestinationVolume = updated.DestinationVolume, updated.SourceVolume

	if err := s.storage.Update(ctx, fqn, updated); err != nil {
		return nil, err
	}

	lroObj := proto.Clone(updated).(*pb.Replication)
	prefix := fmt.Sprintf("projects/%s/locations/%s", name.Project.ID, name.Location)
	metadata := &pb.OperationMetadata{
		CreateTime: timestamppb.Now(),
		Target:     fqn,
		Verb:       "reverseDirection",
		ApiVersion: "v1",
	}
	return s.operations.StartLRO(ctx, prefix, metadata, func() (proto.Message, error) {
		metadata.EndTime = timestamppb.Now()
		return lroObj, nil
	})
}

func (s *backupVaultsService) SyncReplication(ctx context.Context, req *pb.SyncReplicationRequest) (*longrunningpb.Operation, error) {
	name, err := s.parseReplicationName(req.GetName())
	if err != nil {
		return nil, err
	}
	fqn := name.String()

	existing := &pb.Replication{}
	if err := s.storage.Get(ctx, fqn, existing); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	lroObj := proto.Clone(existing).(*pb.Replication)
	prefix := fmt.Sprintf("projects/%s/locations/%s", name.Project.ID, name.Location)
	metadata := &pb.OperationMetadata{
		CreateTime: timestamppb.Now(),
		Target:     fqn,
		Verb:       "sync",
		ApiVersion: "v1",
	}
	return s.operations.StartLRO(ctx, prefix, metadata, func() (proto.Message, error) {
		metadata.EndTime = timestamppb.Now()
		return lroObj, nil
	})
}

func (s *backupVaultsService) DeleteReplication(ctx context.Context, req *pb.DeleteReplicationRequest) (*longrunningpb.Operation, error) {
	name, err := s.parseReplicationName(req.GetName())
	if err != nil {
		return nil, err
	}
	fqn := name.String()

	existing := &pb.Replication{}
	if err := s.storage.Delete(ctx, fqn, existing); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	prefix := fmt.Sprintf("projects/%s/locations/%s", name.Project.ID, name.Location)
	metadata := &pb.OperationMetadata{
		CreateTime: timestamppb.Now(),
		Target:     fqn,
		Verb:       "delete",
		ApiVersion: "v1",
	}
	return s.operations.StartLRO(ctx, prefix, metadata, func() (proto.Message, error) {
		metadata.EndTime = timestamppb.Now()
		return &emptypb.Empty{}, nil
	})
}
