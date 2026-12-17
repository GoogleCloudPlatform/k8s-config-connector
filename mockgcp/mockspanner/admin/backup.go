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
// proto.service: google.spanner.admin.database.v1.DatabaseAdmin
// proto.message: google.spanner.admin.database.v1.Backup

package mockspanner

import (
	"context"
	"strings"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/generated/mockgcp/spanner/admin/database/v1"
	instancepb_v1 "github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/generated/mockgcp/spanner/admin/instance/v1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
	longrunningpb "google.golang.org/genproto/googleapis/longrunning"
)

func (s *SpannerDatabaseV1) CreateBackup(ctx context.Context, req *pb.CreateBackupRequest) (*longrunningpb.Operation, error) {
	parent := req.GetParent()

	// Verify parent instance exists
	instanceObj := &instancepb_v1.Instance{}
	if err := s.storage.Get(ctx, parent, instanceObj); err != nil {
		return nil, status.Errorf(codes.NotFound, "Instance not found: %s", parent)
	}

	backupReq := req.GetBackup()
	if backupReq == nil {
		return nil, status.Errorf(codes.InvalidArgument, "backup is required")
	}

	// Verify database exists
	dbObj := &pb.Database{}
	if err := s.storage.Get(ctx, backupReq.GetDatabase(), dbObj); err != nil {
		return nil, status.Errorf(codes.NotFound, "Database not found: %s", backupReq.GetDatabase())
	}

	backupID := req.GetBackupId()
	if backupID == "" {
		return nil, status.Errorf(codes.InvalidArgument, "backup_id is required")
	}

	fqn := parent + "/backups/" + backupID
	name, err := s.parseBackupName(fqn)
	if err != nil {
		return nil, err
	}

	existing := &pb.Backup{}
	if err := s.storage.Get(ctx, fqn, existing); err == nil {
		return nil, status.Errorf(codes.AlreadyExists, "Backup already exists: %s", fqn)
	}

	obj := proto.Clone(backupReq).(*pb.Backup)
	obj.Name = name.String()

	s.populateDefaultsForBackup(obj, parent, dbObj)

	if enc := req.GetEncryptionConfig(); enc != nil {
		switch enc.EncryptionType {
		case pb.CreateBackupEncryptionConfig_CUSTOMER_MANAGED_ENCRYPTION:
			keyName := enc.KmsKeyName
			if len(enc.KmsKeyNames) > 0 {
				keyName = enc.KmsKeyNames[0]
			}
			obj.EncryptionInfo = &pb.EncryptionInfo{
				EncryptionType: pb.EncryptionInfo_CUSTOMER_MANAGED_ENCRYPTION,
				KmsKeyVersion:  keyName + "/cryptoKeyVersions/1",
			}
			var encInfos []*pb.EncryptionInfo
			if len(enc.KmsKeyNames) > 0 {
				for _, k := range enc.KmsKeyNames {
					encInfos = append(encInfos, &pb.EncryptionInfo{
						EncryptionType: pb.EncryptionInfo_CUSTOMER_MANAGED_ENCRYPTION,
						KmsKeyVersion:  k + "/cryptoKeyVersions/1",
					})
				}
			} else {
				encInfos = append(encInfos, obj.EncryptionInfo)
			}
			obj.EncryptionInformation = encInfos
		case pb.CreateBackupEncryptionConfig_USE_DATABASE_ENCRYPTION:
			if dbObj != nil && dbObj.EncryptionConfig != nil {
				obj.EncryptionInfo = &pb.EncryptionInfo{
					EncryptionType: pb.EncryptionInfo_CUSTOMER_MANAGED_ENCRYPTION,
					KmsKeyVersion:  dbObj.EncryptionConfig.KmsKeyName + "/cryptoKeyVersions/1",
				}
				obj.EncryptionInformation = []*pb.EncryptionInfo{obj.EncryptionInfo}
			}
		case pb.CreateBackupEncryptionConfig_GOOGLE_DEFAULT_ENCRYPTION:
			obj.EncryptionInfo = &pb.EncryptionInfo{
				EncryptionType: pb.EncryptionInfo_GOOGLE_DEFAULT_ENCRYPTION,
			}
			obj.EncryptionInformation = []*pb.EncryptionInfo{
				{
					EncryptionType: pb.EncryptionInfo_GOOGLE_DEFAULT_ENCRYPTION,
				},
			}
		}
	}

	metadata := &pb.CreateBackupMetadata{
		Name:     fqn,
		Database: obj.Database,
		Progress: &pb.OperationProgress{
			StartTime: obj.CreateTime,
		},
	}

	return s.operations.StartLRO(ctx, fqn, metadata, func() (proto.Message, error) {
		metadata.Progress.ProgressPercent = 100
		metadata.Progress.EndTime = timestamppb.Now()
		obj.State = pb.Backup_READY

		if err := s.storage.Create(ctx, fqn, obj); err != nil {
			return nil, err
		}
		return proto.Clone(obj), nil
	})
}

func (s *SpannerDatabaseV1) populateDefaultsForBackup(obj *pb.Backup, parent string, dbObj *pb.Database) {
	if obj.GetState() == pb.Backup_STATE_UNSPECIFIED {
		obj.State = pb.Backup_READY
	}

	now := time.Now()
	nowProto := timestamppb.New(now)

	if obj.CreateTime == nil {
		obj.CreateTime = nowProto
	}

	if obj.VersionTime == nil {
		obj.VersionTime = obj.CreateTime
	}

	if obj.OldestVersionTime == nil {
		obj.OldestVersionTime = obj.VersionTime
	}

	if obj.MaxExpireTime == nil {
		obj.MaxExpireTime = timestamppb.New(now.Add(366 * 24 * time.Hour))
	}

	if obj.DatabaseDialect == pb.DatabaseDialect_DATABASE_DIALECT_UNSPECIFIED {
		if dbObj != nil && dbObj.DatabaseDialect != pb.DatabaseDialect_DATABASE_DIALECT_UNSPECIFIED {
			obj.DatabaseDialect = dbObj.DatabaseDialect
		} else {
			obj.DatabaseDialect = pb.DatabaseDialect_GOOGLE_STANDARD_SQL
		}
	}

	if len(obj.InstancePartitions) == 0 && parent != "" {
		obj.InstancePartitions = []*pb.BackupInstancePartition{
			{
				InstancePartition: parent + "/instancePartitions/default",
			},
		}
	}

	if obj.EncryptionInfo == nil {
		obj.EncryptionInfo = &pb.EncryptionInfo{
			EncryptionType: pb.EncryptionInfo_GOOGLE_DEFAULT_ENCRYPTION,
		}
	}

	if len(obj.EncryptionInformation) == 0 {
		obj.EncryptionInformation = []*pb.EncryptionInfo{
			{
				EncryptionType: pb.EncryptionInfo_GOOGLE_DEFAULT_ENCRYPTION,
			},
		}
	}
}

func (s *SpannerDatabaseV1) GetBackup(ctx context.Context, req *pb.GetBackupRequest) (*pb.Backup, error) {
	name, err := s.parseBackupName(req.GetName())
	if err != nil {
		return nil, err
	}
	fqn := name.String()

	obj := &pb.Backup{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Backup not found: %s", fqn)
		}
		return nil, err
	}

	parent := "projects/" + name.Project.ID + "/instances/" + name.InstanceName
	s.populateDefaultsForBackup(obj, parent, nil)

	return obj, nil
}

func (s *SpannerDatabaseV1) UpdateBackup(ctx context.Context, req *pb.UpdateBackupRequest) (*pb.Backup, error) {
	backup := req.GetBackup()
	if backup == nil {
		return nil, status.Errorf(codes.InvalidArgument, "backup is required")
	}

	name, err := s.parseBackupName(backup.GetName())
	if err != nil {
		return nil, err
	}
	fqn := name.String()

	obj := &pb.Backup{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Backup not found: %s", fqn)
		}
		return nil, err
	}

	for _, path := range req.GetUpdateMask().GetPaths() {
		switch path {
		case "expire_time", "expireTime":
			obj.ExpireTime = backup.GetExpireTime()
		default:
			return nil, status.Errorf(codes.InvalidArgument, "UpdateBackup does not support field mask path: %q", path)
		}
	}

	if err := s.storage.Update(ctx, fqn, obj); err != nil {
		return nil, err
	}

	parent := "projects/" + name.Project.ID + "/instances/" + name.InstanceName
	s.populateDefaultsForBackup(obj, parent, nil)

	return obj, nil
}

func (s *SpannerDatabaseV1) DeleteBackup(ctx context.Context, req *pb.DeleteBackupRequest) (*emptypb.Empty, error) {
	name, err := s.parseBackupName(req.GetName())
	if err != nil {
		return nil, err
	}
	fqn := name.String()

	deleted := &pb.Backup{}
	if err := s.storage.Delete(ctx, fqn, deleted); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Backup not found: %s", fqn)
		}
		return nil, err
	}
	return &emptypb.Empty{}, nil
}

func (s *SpannerDatabaseV1) ListBackups(ctx context.Context, req *pb.ListBackupsRequest) (*pb.ListBackupsResponse, error) {
	response := &pb.ListBackupsResponse{}
	findPrefix := req.GetParent() + "/backups/"

	backupKind := (&pb.Backup{}).ProtoReflect().Descriptor()

	if err := s.storage.List(ctx, backupKind, storage.ListOptions{}, func(obj proto.Message) error {
		backup := obj.(*pb.Backup)
		if strings.HasPrefix(backup.GetName(), findPrefix) {
			response.Backups = append(response.Backups, backup)
		}
		return nil
	}); err != nil {
		return nil, err
	}
	return response, nil
}
