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

package mocksecretmanager

import (
	"context"
	"fmt"
	"strings"
	"time"

	"cloud.google.com/go/longrunning/autogen/longrunningpb"
	pb "cloud.google.com/go/secretmanager/apiv1/secretmanagerpb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type SecretOperationsV1 struct {
	*MockService

	pb.UnimplementedSecretOperationsServiceServer
}

func (s *SecretOperationsV1) CreateBackup(ctx context.Context, req *pb.CreateBackupRequest) (*longrunningpb.Operation, error) {
	parent, err := s.parseBackupParent(req.Parent)
	if err != nil {
		return nil, err
	}

	backupID := req.BackupId
	if backupID == "" {
		return nil, status.Errorf(codes.InvalidArgument, "BackupId is required")
	}

	name := &backupName{
		Project:  parent.Project,
		Location: parent.Location,
		BackupID: backupID,
	}
	fqn := name.String()

	obj := proto.Clone(req.Backup).(*pb.Backup)
	obj.Name = fqn

	now := time.Now()
	obj.CreateTime = timestamppb.New(now)
	obj.UpdateTime = timestamppb.New(now)
	obj.State = pb.Backup_ACTIVE

	if obj.SourceSecret == "" {
		return nil, status.Errorf(codes.InvalidArgument, "SourceSecret is required")
	}

	// Canonicalize SourceSecret and populate SourceSecretCreateTime
	sourceTokens := strings.Split(obj.SourceSecret, "/")
	if len(sourceTokens) == 4 && sourceTokens[0] == "projects" && sourceTokens[2] == "secrets" {
		sourceProject, err := s.Projects.GetProjectByIDOrNumber(sourceTokens[1])
		if err == nil {
			obj.SourceSecret = fmt.Sprintf("projects/%s/secrets/%s", sourceProject.ID, sourceTokens[3])
			secretObj := &pb.Secret{}
			secretFQN := fmt.Sprintf("projects/%d/secrets/%s", sourceProject.Number, sourceTokens[3])
			if err := s.storage.Get(ctx, secretFQN, secretObj); err == nil && secretObj.CreateTime != nil {
				obj.SourceSecretCreateTime = secretObj.CreateTime
			} else {
				obj.SourceSecretCreateTime = timestamppb.New(now)
			}
		} else {
			obj.SourceSecretCreateTime = timestamppb.New(now)
		}
	} else if len(sourceTokens) == 6 && sourceTokens[0] == "projects" && sourceTokens[2] == "locations" && sourceTokens[4] == "secrets" {
		sourceProject, err := s.Projects.GetProjectByIDOrNumber(sourceTokens[1])
		if err == nil {
			obj.SourceSecret = fmt.Sprintf("projects/%s/locations/%s/secrets/%s", sourceProject.ID, sourceTokens[3], sourceTokens[5])
		}
		obj.SourceSecretCreateTime = timestamppb.New(now)
	} else {
		obj.SourceSecretCreateTime = timestamppb.New(now)
	}

	obj.Etag = computeEtag(obj)

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	prefix := name.ParentString()
	lroMetadata := &pb.OperationMetadata{
		ApiVersion:            "v1",
		CreateTime:            timestamppb.New(now),
		RequestedCancellation: false,
		Target:                fqn,
		Verb:                  "create",
	}

	return s.operations.StartLRO(ctx, prefix, lroMetadata, func() (proto.Message, error) {
		lroMetadata.EndTime = timestamppb.New(time.Now())
		lroMetadata.Progress = &pb.OperationMetadata_Progress{}
		return proto.Clone(obj), nil
	})
}

func (s *SecretOperationsV1) GetBackup(ctx context.Context, req *pb.GetBackupRequest) (*pb.Backup, error) {
	name, err := s.parseBackupName(req.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.Backup{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", req.Name)
		}
		return nil, err
	}

	return obj, nil
}

func (s *SecretOperationsV1) UpdateBackup(ctx context.Context, req *pb.UpdateBackupRequest) (*longrunningpb.Operation, error) {
	if req.Backup == nil {
		return nil, status.Errorf(codes.InvalidArgument, "Backup is required")
	}

	name, err := s.parseBackupName(req.Backup.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	existing := &pb.Backup{}
	if err := s.storage.Get(ctx, fqn, existing); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", req.Backup.Name)
		}
		return nil, err
	}

	updated := proto.Clone(existing).(*pb.Backup)

	paths := []string{"labels"}
	if req.UpdateMask != nil && len(req.UpdateMask.Paths) > 0 {
		paths = req.UpdateMask.Paths
	}
	for _, path := range paths {
		switch path {
		case "labels":
			updated.Labels = req.Backup.Labels
		default:
			return nil, status.Errorf(codes.InvalidArgument, "update_mask path %q not valid", path)
		}
	}

	now := time.Now()
	updated.UpdateTime = timestamppb.New(now)
	updated.Etag = computeEtag(updated)

	if err := s.storage.Update(ctx, fqn, updated); err != nil {
		return nil, err
	}

	prefix := name.ParentString()
	lroMetadata := &pb.OperationMetadata{
		ApiVersion:            "v1",
		CreateTime:            timestamppb.New(now),
		RequestedCancellation: false,
		Target:                fqn,
		Verb:                  "update",
	}

	return s.operations.StartLRO(ctx, prefix, lroMetadata, func() (proto.Message, error) {
		lroMetadata.EndTime = timestamppb.New(time.Now())
		lroMetadata.Progress = &pb.OperationMetadata_Progress{}
		return proto.Clone(updated), nil
	})
}

func (s *SecretOperationsV1) DeleteBackup(ctx context.Context, req *pb.DeleteBackupRequest) (*longrunningpb.Operation, error) {
	name, err := s.parseBackupName(req.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	existing := &pb.Backup{}
	if err := s.storage.Get(ctx, fqn, existing); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", req.Name)
		}
		return nil, err
	}

	if err := s.storage.Delete(ctx, fqn, existing); err != nil {
		return nil, err
	}

	now := time.Now()
	prefix := name.ParentString()
	lroMetadata := &pb.OperationMetadata{
		ApiVersion:            "v1",
		CreateTime:            timestamppb.New(now),
		RequestedCancellation: false,
		Target:                fqn,
		Verb:                  "delete",
	}

	return s.operations.StartLRO(ctx, prefix, lroMetadata, func() (proto.Message, error) {
		lroMetadata.EndTime = timestamppb.New(time.Now())
		return &emptypb.Empty{}, nil
	})
}

func (s *SecretOperationsV1) ListBackups(ctx context.Context, req *pb.ListBackupsRequest) (*pb.ListBackupsResponse, error) {
	parent, err := s.parseBackupParent(req.Parent)
	if err != nil {
		return nil, err
	}

	response := &pb.ListBackupsResponse{}
	prefix := fmt.Sprintf("projects/%s/locations/%s/backups/", parent.Project.ID, parent.Location)

	findKind := (&pb.Backup{}).ProtoReflect().Descriptor()
	if err := s.storage.List(ctx, findKind, storage.ListOptions{Prefix: prefix}, func(obj proto.Message) error {
		backup := obj.(*pb.Backup)
		response.Backups = append(response.Backups, backup)
		return nil
	}); err != nil {
		return nil, err
	}

	return response, nil
}

func (s *SecretOperationsV1) RestoreBackup(ctx context.Context, req *pb.RestoreBackupRequest) (*longrunningpb.Operation, error) {
	return nil, status.Errorf(codes.Unimplemented, "method RestoreBackup not implemented")
}

type backupName struct {
	Project  *projects.ProjectData
	Location string
	BackupID string
}

func (n *backupName) String() string {
	return fmt.Sprintf("projects/%s/locations/%s/backups/%s", n.Project.ID, n.Location, n.BackupID)
}

func (n *backupName) ParentString() string {
	return fmt.Sprintf("projects/%s/locations/%s", n.Project.ID, n.Location)
}

func (s *MockService) parseBackupName(name string) (*backupName, error) {
	tokens := strings.Split(name, "/")

	if len(tokens) == 6 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "backups" {
		project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
		if err != nil {
			return nil, err
		}

		n := &backupName{
			Project:  project,
			Location: tokens[3],
			BackupID: tokens[5],
		}
		return n, nil
	}

	return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
}

type backupParent struct {
	Project  *projects.ProjectData
	Location string
}

func (s *MockService) parseBackupParent(parent string) (*backupParent, error) {
	tokens := strings.Split(parent, "/")

	if len(tokens) == 4 && tokens[0] == "projects" && tokens[2] == "locations" {
		project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
		if err != nil {
			return nil, err
		}

		n := &backupParent{
			Project:  project,
			Location: tokens[3],
		}
		return n, nil
	}

	return nil, status.Errorf(codes.InvalidArgument, "parent %q is not valid", parent)
}
