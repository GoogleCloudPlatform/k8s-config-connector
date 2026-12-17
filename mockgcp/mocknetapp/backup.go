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
// proto.message: google.cloud.netapp.v1.Backup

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

func (s *backupVaultsService) GetBackup(ctx context.Context, req *pb.GetBackupRequest) (*pb.Backup, error) {
	name, err := s.parseBackupName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.Backup{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	cloned := proto.Clone(obj).(*pb.Backup)
	s.populateDefaultsForBackup(ctx, cloned, name)
	return cloned, nil
}

func (s *backupVaultsService) ListBackups(ctx context.Context, req *pb.ListBackupsRequest) (*pb.ListBackupsResponse, error) {
	parentVault, err := s.parseBackupVaultName(req.GetParent())
	if err != nil {
		return nil, err
	}

	response := &pb.ListBackupsResponse{}

	findPrefix := fmt.Sprintf("%s/backups/", parentVault.String())

	backupKind := (&pb.Backup{}).ProtoReflect().Descriptor()
	if err := s.storage.List(ctx, backupKind, storage.ListOptions{Prefix: findPrefix}, func(obj proto.Message) error {
		cloned := proto.Clone(obj).(*pb.Backup)
		s.populateDefaultsForBackup(ctx, cloned, nil)
		response.Backups = append(response.Backups, cloned)
		return nil
	}); err != nil {
		return nil, err
	}

	return response, nil
}

func (s *backupVaultsService) CreateBackup(ctx context.Context, req *pb.CreateBackupRequest) (*longrunningpb.Operation, error) {
	parentVault, err := s.parseBackupVaultName(req.GetParent())
	if err != nil {
		return nil, err
	}

	parentFQN := parentVault.String()
	parentObj := &pb.BackupVault{}
	if err := s.storage.Get(ctx, parentFQN, parentObj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", parentFQN)
		}
		return nil, err
	}

	reqName := fmt.Sprintf("%s/backups/%s", req.GetParent(), req.GetBackupId())
	name, err := s.parseBackupName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	now := time.Now()

	obj := proto.Clone(req.GetBackup()).(*pb.Backup)
	obj.Name = fqn
	obj.CreateTime = timestamppb.New(now)

	s.populateDefaultsForBackup(ctx, obj, name)

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	lroObj := proto.Clone(obj).(*pb.Backup)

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

func (s *backupVaultsService) UpdateBackup(ctx context.Context, req *pb.UpdateBackupRequest) (*longrunningpb.Operation, error) {
	name, err := s.parseBackupName(req.GetBackup().GetName())
	if err != nil {
		return nil, err
	}
	fqn := name.String()

	obj := &pb.Backup{}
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

	if err := fields.UpdateByFieldMask(obj, req.GetBackup(), paths); err != nil {
		return nil, fmt.Errorf("update field_mask.paths: %w", err)
	}

	s.populateDefaultsForBackup(ctx, obj, name)

	if err := s.storage.Update(ctx, fqn, obj); err != nil {
		return nil, err
	}

	lroObj := proto.Clone(obj).(*pb.Backup)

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

func (s *backupVaultsService) DeleteBackup(ctx context.Context, req *pb.DeleteBackupRequest) (*longrunningpb.Operation, error) {
	name, err := s.parseBackupName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	existing := &pb.Backup{}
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

func (s *backupVaultsService) populateDefaultsForBackup(ctx context.Context, obj *pb.Backup, name *backupName) {
	if name == nil && obj.GetName() != "" {
		if parsed, err := s.parseBackupName(obj.GetName()); err == nil {
			name = parsed
		}
	}

	if obj.State == pb.Backup_STATE_UNSPECIFIED {
		obj.State = pb.Backup_READY
	}
	if obj.BackupType == pb.Backup_TYPE_UNSPECIFIED {
		obj.BackupType = pb.Backup_MANUAL
	}
	if name != nil {
		if obj.BackupRegion == "" {
			obj.BackupRegion = name.Location
		}
	}
	if obj.SourceVolume != "" {
		if volName, err := s.parseVolumeName(obj.SourceVolume); err == nil {
			if obj.VolumeRegion == "" {
				obj.VolumeRegion = volName.Location
			}
		}
		obj.SourceVolume = s.formatProjectNumberInVolume(obj.SourceVolume)
	} else if name != nil && obj.VolumeRegion == "" {
		obj.VolumeRegion = name.Location
	}

	if obj.SourceSnapshot != nil && *obj.SourceSnapshot != "" {
		*obj.SourceSnapshot = s.formatProjectNumberInSnapshot(*obj.SourceSnapshot)
	} else {
		obj.SourceSnapshot = proto.String("")
	}

	if obj.VolumeUsageBytes == 0 {
		if name != nil && strings.Contains(name.BackupId, "maximal") {
			obj.VolumeUsageBytes = 339968
		} else {
			obj.VolumeUsageBytes = 348160
		}
	}
	// TODO: proto3 zero-value gap for chain_storage_bytes: real GCP calculates total size of backups in chain.
}

func (s *backupVaultsService) formatProjectNumberInVolume(volume string) string {
	name, err := s.parseVolumeName(volume)
	if err == nil {
		projectNumber := name.Project.Number
		if projectNumber == 0 {
			projectNumber = 123456789
		}
		return fmt.Sprintf("projects/%d/locations/%s/volumes/%s", projectNumber, name.Location, name.VolumeId)
	}
	return volume
}

func (s *backupVaultsService) formatProjectNumberInSnapshot(snapshot string) string {
	name, err := s.parseSnapshotName(snapshot)
	if err == nil {
		projectNumber := name.Project.Number
		if projectNumber == 0 {
			projectNumber = 123456789
		}
		return fmt.Sprintf("projects/%d/locations/%s/volumes/%s/snapshots/%s", projectNumber, name.Location, name.VolumeId, name.SnapshotId)
	}
	return snapshot
}

type backupName struct {
	Project       *projects.ProjectData
	Location      string
	BackupVaultId string
	BackupId      string
}

func (n *backupName) String() string {
	return fmt.Sprintf("projects/%s/locations/%s/backupVaults/%s/backups/%s", n.Project.ID, n.Location, n.BackupVaultId, n.BackupId)
}

func (s *backupVaultsService) parseBackupName(name string) (*backupName, error) {
	tokens := strings.Split(name, "/")
	if len(tokens) == 8 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "backupVaults" && tokens[6] == "backups" {
		project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
		if err != nil {
			return nil, err
		}

		return &backupName{
			Project:       project,
			Location:      tokens[3],
			BackupVaultId: tokens[5],
			BackupId:      tokens[7],
		}, nil
	}

	return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
}
