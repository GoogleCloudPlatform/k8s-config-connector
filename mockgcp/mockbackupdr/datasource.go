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
// proto.message: google.cloud.backupdr.v1.DataSource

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
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "cloud.google.com/go/backupdr/apiv1/backupdrpb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/fields"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
)

func (s *BackupDRV1) GetDataSource(ctx context.Context, req *pb.GetDataSourceRequest) (*pb.DataSource, error) {
	name, err := s.parseDataSourceName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.DataSource{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	return obj, nil
}

func (s *BackupDRV1) UpdateDataSource(ctx context.Context, req *pb.UpdateDataSourceRequest) (*longrunningpb.Operation, error) {
	reqDataSource := req.GetDataSource()
	if reqDataSource == nil {
		return nil, status.Errorf(codes.InvalidArgument, "data_source must be provided")
	}

	name, err := s.parseDataSourceName(reqDataSource.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	obj := &pb.DataSource{}
	err = s.storage.Get(ctx, fqn, obj)
	isNotFound := status.Code(err) == codes.NotFound
	if isNotFound {
		if !req.GetAllowMissing() {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}

		parent := &backupVaultName{
			Project:       name.Project,
			Location:      name.Location,
			BackupVaultID: name.BackupVaultID,
		}
		parentVault := &pb.BackupVault{}
		if err := s.storage.Get(ctx, parent.String(), parentVault); err != nil {
			if status.Code(err) == codes.NotFound {
				return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", parent.String())
			}
			return nil, err
		}

		obj = proto.CloneOf(reqDataSource)
		obj.Name = fqn
		now := time.Now()
		obj.CreateTime = timestamppb.New(now)
		obj.UpdateTime = timestamppb.New(now)
		obj.State = pb.DataSource_ACTIVE
		obj.BackupCount = proto.Int64(0)
		obj.TotalStoredBytes = proto.Int64(0)
		obj.Etag = proto.String(fields.ComputeWeakEtag(obj))

		if err := s.storage.Create(ctx, fqn, obj); err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	} else {
		now := time.Now()
		obj.UpdateTime = timestamppb.New(now)
		obj.Etag = proto.String(fields.ComputeWeakEtag(obj))

		paths := req.GetUpdateMask().GetPaths()
		for _, path := range paths {
			switch path {
			case "labels":
				obj.Labels = reqDataSource.GetLabels()
			case "backup_count":
				obj.BackupCount = proto.Int64(reqDataSource.GetBackupCount())
			case "total_stored_bytes":
				obj.TotalStoredBytes = proto.Int64(reqDataSource.GetTotalStoredBytes())
			case "data_source_gcp_resource":
				obj.SourceResource = reqDataSource.GetSourceResource()
			case "data_source_backup_appliance_application":
				obj.SourceResource = reqDataSource.GetSourceResource()
			}
		}

		if obj.SourceResource == nil {
			obj.SourceResource = &pb.DataSource_DataSourceBackupApplianceApplication{
				DataSourceBackupApplianceApplication: &pb.DataSourceBackupApplianceApplication{},
			}
		}

		if err := s.storage.Update(ctx, fqn, obj); err != nil {
			return nil, err
		}
	}

	lroPrefix := fmt.Sprintf("projects/%s/locations/%s", name.Project.ID, name.Location)
	now := time.Now()
	lroMetadata := &pb.OperationMetadata{
		ApiVersion: "v1",
		CreateTime: timestamppb.New(now),
		Target:     name.String(),
		Verb:       "update",
	}
	return s.operations.StartLRO(ctx, lroPrefix, lroMetadata, func() (proto.Message, error) {
		lroMetadata.EndTime = timestamppb.New(time.Now())

		// Real GCP LRO response does not return labels
		lroObj := proto.Clone(obj).(*pb.DataSource)
		lroObj.Labels = nil
		return lroObj, nil
	})
}

type dataSourceName struct {
	Project       *projects.ProjectData
	Location      string
	BackupVaultID string
	DataSourceID  string
}

func (n *dataSourceName) String() string {
	return fmt.Sprintf("projects/%s/locations/%s/backupVaults/%s/dataSources/%s",
		n.Project.ID, n.Location, n.BackupVaultID, n.DataSourceID)
}

func (s *BackupDRV1) parseDataSourceName(name string) (*dataSourceName, error) {
	tokens := strings.Split(name, "/")
	if len(tokens) == 8 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "backupVaults" && tokens[6] == "dataSources" {
		project, err := s.Projects.GetProjectByID(tokens[1])
		if err != nil {
			return nil, err
		}

		name := &dataSourceName{
			Project:       project,
			Location:      tokens[3],
			BackupVaultID: tokens[5],
			DataSourceID:  tokens[7],
		}

		return name, nil
	}

	return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
}
