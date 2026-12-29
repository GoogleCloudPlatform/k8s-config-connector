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

package mockoracledatabase

import (
	"context"
	"fmt"
	"strings"
	"time"

	longrunningpb "google.golang.org/genproto/googleapis/longrunning"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	emptypb "google.golang.org/protobuf/types/known/emptypb"
	timestamppb "google.golang.org/protobuf/types/known/timestamppb"
	apierrors "k8s.io/apimachinery/pkg/api/errors"

	pb "cloud.google.com/go/oracledatabase/apiv1/oracledatabasepb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
)

type autonomousDatabaseName struct {
	Project              *projects.ProjectData
	Location             string
	AutonomousDatabaseID string
}

func (n *autonomousDatabaseName) String() string {
	return "projects/" + n.Project.ID + "/locations/" + n.Location + "/autonomousDatabases/" + n.AutonomousDatabaseID
}

func (n *autonomousDatabaseName) Parent() string {
	return "projects/" + n.Project.ID + "/locations/" + n.Location
}

func (s *oracleDatabaseServer) parseAutonomousDatabaseName(name string) (*autonomousDatabaseName, error) {
	tokens := strings.Split(name, "/")
	if len(tokens) == 6 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "autonomousDatabases" {
		project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
		if err != nil {
			return nil, err
		}

		return &autonomousDatabaseName{
			Project:              project,
			Location:             tokens[3],
			AutonomousDatabaseID: tokens[5],
		}, nil
	}
	return nil, status.Errorf(
		codes.InvalidArgument,
		"name %q is not valid. expected format is projects/<projectID>/locations/<location>/autonomousDatabases/<id>",
		name,
	)
}

func (s *oracleDatabaseServer) parseAutonomousDatabaseParent(parent string) (*autonomousDatabaseName, error) {
	tokens := strings.Split(parent, "/")
	if len(tokens) == 4 && tokens[0] == "projects" && tokens[2] == "locations" {
		project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
		if err != nil {
			return nil, err
		}

		return &autonomousDatabaseName{
			Project:  project,
			Location: tokens[3],
		}, nil
	}
	return nil, status.Errorf(
		codes.InvalidArgument,
		"parent %q is not valid. expected format is projects/<projectID>/locations/<location>",
		parent,
	)
}

func populateDefaultsForAutonomousDatabase(obj *pb.AutonomousDatabase, id string) {
	if obj.CreateTime == nil {
		obj.CreateTime = timestamppb.Now()
	}
	if obj.EntitlementId == "" {
		obj.EntitlementId = fmt.Sprintf("entitlement-%s", id)
	}
	if obj.Properties == nil {
		obj.Properties = &pb.AutonomousDatabaseProperties{}
	}
	if obj.Properties.State == pb.State_STATE_UNSPECIFIED {
		obj.Properties.State = pb.State_AVAILABLE
	}
	if obj.Properties.Ocid == "" {
		obj.Properties.Ocid = fmt.Sprintf("ocid1.autonomousdatabase.oc1..%s", id)
	}
	if obj.Properties.OciUrl == "" {
		obj.Properties.OciUrl = fmt.Sprintf("https://cloud.oracle.com/db/autonomous/%s", obj.Properties.Ocid)
	}
	if obj.Properties.ActualUsedDataStorageSizeTb == 0 && obj.Properties.DataStorageSizeTb > 0 {
		obj.Properties.ActualUsedDataStorageSizeTb = float64(obj.Properties.DataStorageSizeTb)
	}
	if obj.Properties.AllocatedStorageSizeTb == 0 && obj.Properties.DataStorageSizeTb > 0 {
		obj.Properties.AllocatedStorageSizeTb = float64(obj.Properties.DataStorageSizeTb)
	}
}

func (s *oracleDatabaseServer) GetAutonomousDatabase(ctx context.Context, req *pb.GetAutonomousDatabaseRequest) (*pb.AutonomousDatabase, error) {
	name, err := s.parseAutonomousDatabaseName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.AutonomousDatabase{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if apierrors.IsNotFound(err) {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	res := proto.Clone(obj).(*pb.AutonomousDatabase)
	populateDefaultsForAutonomousDatabase(res, name.AutonomousDatabaseID)
	return res, nil
}

func (s *oracleDatabaseServer) CreateAutonomousDatabase(ctx context.Context, req *pb.CreateAutonomousDatabaseRequest) (*longrunningpb.Operation, error) {
	parent, err := s.parseAutonomousDatabaseParent(req.GetParent())
	if err != nil {
		return nil, err
	}

	id := req.GetAutonomousDatabaseId()
	if id == "" {
		return nil, status.Errorf(codes.InvalidArgument, "autonomousDatabaseId is required")
	}

	if req.GetAutonomousDatabase() == nil {
		return nil, status.Errorf(codes.InvalidArgument, "autonomousDatabase is required")
	}

	name := &autonomousDatabaseName{
		Project:              parent.Project,
		Location:             parent.Location,
		AutonomousDatabaseID: id,
	}

	fqn := name.String()
	now := time.Now()

	obj := proto.Clone(req.GetAutonomousDatabase()).(*pb.AutonomousDatabase)
	obj.Name = fqn
	obj.CreateTime = timestamppb.New(now)
	populateDefaultsForAutonomousDatabase(obj, id)

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	lroMetadata := &pb.OperationMetadata{
		ApiVersion: "v1",
		CreateTime: timestamppb.New(now),
		Target:     fqn,
		Verb:       "create",
	}

	prefix := fmt.Sprintf("projects/%s/locations/%s", name.Project.ID, name.Location)
	return s.operations.StartLRO(ctx, prefix, lroMetadata, func() (proto.Message, error) {
		lroMetadata.EndTime = timestamppb.New(time.Now())
		return proto.Clone(obj).(*pb.AutonomousDatabase), nil
	})
}

func (s *oracleDatabaseServer) UpdateAutonomousDatabase(ctx context.Context, req *pb.UpdateAutonomousDatabaseRequest) (*longrunningpb.Operation, error) {
	reqObj := req.GetAutonomousDatabase()
	if reqObj == nil {
		return nil, status.Errorf(codes.InvalidArgument, "autonomousDatabase is required")
	}

	name, err := s.parseAutonomousDatabaseName(reqObj.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	now := time.Now()

	obj := &pb.AutonomousDatabase{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if apierrors.IsNotFound(err) {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	paths := req.GetUpdateMask().GetPaths()
	if len(paths) == 0 {
		obj = proto.Clone(reqObj).(*pb.AutonomousDatabase)
	} else {
		for _, path := range paths {
			switch path {
			case "labels":
				obj.Labels = reqObj.Labels
			case "display_name", "displayName":
				obj.DisplayName = reqObj.DisplayName
			case "cidr":
				obj.Cidr = reqObj.Cidr
			case "properties.compute_count", "properties.computeCount":
				if obj.Properties == nil {
					obj.Properties = &pb.AutonomousDatabaseProperties{}
				}
				if reqObj.Properties != nil {
					obj.Properties.ComputeCount = reqObj.Properties.ComputeCount
				}
			case "properties.cpu_core_count", "properties.cpuCoreCount":
				if obj.Properties == nil {
					obj.Properties = &pb.AutonomousDatabaseProperties{}
				}
				if reqObj.Properties != nil {
					obj.Properties.CpuCoreCount = reqObj.Properties.CpuCoreCount
				}
			case "properties.data_storage_size_tb", "properties.dataStorageSizeTb":
				if obj.Properties == nil {
					obj.Properties = &pb.AutonomousDatabaseProperties{}
				}
				if reqObj.Properties != nil {
					obj.Properties.DataStorageSizeTb = reqObj.Properties.DataStorageSizeTb
				}
			case "properties.data_storage_size_gb", "properties.dataStorageSizeGb":
				if obj.Properties == nil {
					obj.Properties = &pb.AutonomousDatabaseProperties{}
				}
				if reqObj.Properties != nil {
					obj.Properties.DataStorageSizeGb = reqObj.Properties.DataStorageSizeGb
				}
			case "properties.db_version", "properties.dbVersion":
				if obj.Properties == nil {
					obj.Properties = &pb.AutonomousDatabaseProperties{}
				}
				if reqObj.Properties != nil {
					obj.Properties.DbVersion = reqObj.Properties.DbVersion
				}
			case "properties.is_auto_scaling_enabled", "properties.isAutoScalingEnabled":
				if obj.Properties == nil {
					obj.Properties = &pb.AutonomousDatabaseProperties{}
				}
				if reqObj.Properties != nil {
					obj.Properties.IsAutoScalingEnabled = reqObj.Properties.IsAutoScalingEnabled
				}
			case "properties.is_storage_auto_scaling_enabled", "properties.isStorageAutoScalingEnabled":
				if obj.Properties == nil {
					obj.Properties = &pb.AutonomousDatabaseProperties{}
				}
				if reqObj.Properties != nil {
					obj.Properties.IsStorageAutoScalingEnabled = reqObj.Properties.IsStorageAutoScalingEnabled
				}
			case "properties.license_type", "properties.licenseType":
				if obj.Properties == nil {
					obj.Properties = &pb.AutonomousDatabaseProperties{}
				}
				if reqObj.Properties != nil {
					obj.Properties.LicenseType = reqObj.Properties.LicenseType
				}
			case "properties.maintenance_schedule_type", "properties.maintenanceScheduleType":
				if obj.Properties == nil {
					obj.Properties = &pb.AutonomousDatabaseProperties{}
				}
				if reqObj.Properties != nil {
					obj.Properties.MaintenanceScheduleType = reqObj.Properties.MaintenanceScheduleType
				}
			case "properties.mtls_connection_required", "properties.mtlsConnectionRequired":
				if obj.Properties == nil {
					obj.Properties = &pb.AutonomousDatabaseProperties{}
				}
				if reqObj.Properties != nil {
					obj.Properties.MtlsConnectionRequired = reqObj.Properties.MtlsConnectionRequired
				}
			case "properties.backup_retention_period_days", "properties.backupRetentionPeriodDays":
				if obj.Properties == nil {
					obj.Properties = &pb.AutonomousDatabaseProperties{}
				}
				if reqObj.Properties != nil {
					obj.Properties.BackupRetentionPeriodDays = reqObj.Properties.BackupRetentionPeriodDays
				}
			case "properties.local_data_guard_enabled", "properties.localDataGuardEnabled":
				if obj.Properties == nil {
					obj.Properties = &pb.AutonomousDatabaseProperties{}
				}
				if reqObj.Properties != nil {
					obj.Properties.LocalDataGuardEnabled = reqObj.Properties.LocalDataGuardEnabled
				}
			case "properties.local_adg_auto_failover_max_data_loss_limit_duration", "properties.localAdgAutoFailoverMaxDataLossLimitDuration":
				if obj.Properties == nil {
					obj.Properties = &pb.AutonomousDatabaseProperties{}
				}
				if reqObj.Properties != nil {
					obj.Properties.LocalAdgAutoFailoverMaxDataLossLimitDuration = reqObj.Properties.LocalAdgAutoFailoverMaxDataLossLimitDuration
				}
			case "properties.refreshable_clone", "properties.refreshableClone":
				if obj.Properties == nil {
					obj.Properties = &pb.AutonomousDatabaseProperties{}
				}
				if reqObj.Properties != nil {
					obj.Properties.RefreshableClone = reqObj.Properties.RefreshableClone
				}
			case "properties.encryption_key", "properties.encryptionKey":
				if obj.Properties == nil {
					obj.Properties = &pb.AutonomousDatabaseProperties{}
				}
				if reqObj.Properties != nil {
					obj.Properties.EncryptionKey = reqObj.Properties.EncryptionKey
				}
			default:
				if strings.HasPrefix(path, "labels.") {
					key := strings.TrimPrefix(path, "labels.")
					if obj.Labels == nil {
						obj.Labels = make(map[string]string)
					}
					if reqObj.Labels != nil {
						if val, ok := reqObj.Labels[key]; ok {
							obj.Labels[key] = val
						} else {
							delete(obj.Labels, key)
						}
					} else {
						delete(obj.Labels, key)
					}
				} else {
					return nil, status.Errorf(codes.InvalidArgument, "field %q not supported for update", path)
				}
			}
		}
	}

	populateDefaultsForAutonomousDatabase(obj, name.AutonomousDatabaseID)

	if err := s.storage.Update(ctx, fqn, obj); err != nil {
		return nil, err
	}

	lroMetadata := &pb.OperationMetadata{
		ApiVersion: "v1",
		CreateTime: timestamppb.New(now),
		Target:     fqn,
		Verb:       "update",
	}

	prefix := fmt.Sprintf("projects/%s/locations/%s", name.Project.ID, name.Location)
	return s.operations.StartLRO(ctx, prefix, lroMetadata, func() (proto.Message, error) {
		lroMetadata.EndTime = timestamppb.New(time.Now())
		return proto.Clone(obj).(*pb.AutonomousDatabase), nil
	})
}

func (s *oracleDatabaseServer) DeleteAutonomousDatabase(ctx context.Context, req *pb.DeleteAutonomousDatabaseRequest) (*longrunningpb.Operation, error) {
	name, err := s.parseAutonomousDatabaseName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	now := time.Now()

	oldObj := &pb.AutonomousDatabase{}
	if err := s.storage.Delete(ctx, fqn, oldObj); err != nil {
		if apierrors.IsNotFound(err) {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	lroMetadata := &pb.OperationMetadata{
		ApiVersion: "v1",
		CreateTime: timestamppb.New(now),
		Target:     fqn,
		Verb:       "delete",
	}

	prefix := fmt.Sprintf("projects/%s/locations/%s", name.Project.ID, name.Location)
	return s.operations.StartLRO(ctx, prefix, lroMetadata, func() (proto.Message, error) {
		lroMetadata.EndTime = timestamppb.New(time.Now())
		return &emptypb.Empty{}, nil
	})
}

func (s *oracleDatabaseServer) ListAutonomousDatabases(ctx context.Context, req *pb.ListAutonomousDatabasesRequest) (*pb.ListAutonomousDatabasesResponse, error) {
	parent, err := s.parseAutonomousDatabaseParent(req.GetParent())
	if err != nil {
		return nil, err
	}

	prefix := fmt.Sprintf("projects/%s/locations/%s/autonomousDatabases/", parent.Project.ID, parent.Location)
	var items []*pb.AutonomousDatabase

	findKind := (&pb.AutonomousDatabase{}).ProtoReflect().Descriptor()
	if err := s.storage.List(ctx, findKind, storage.ListOptions{Prefix: prefix}, func(obj proto.Message) error {
		item := proto.Clone(obj).(*pb.AutonomousDatabase)
		items = append(items, item)
		return nil
	}); err != nil {
		return nil, err
	}

	return &pb.ListAutonomousDatabasesResponse{
		AutonomousDatabases: items,
	}, nil
}
