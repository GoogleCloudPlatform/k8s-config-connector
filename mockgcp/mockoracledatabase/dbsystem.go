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

	longrunningpb "google.golang.org/genproto/googleapis/longrunning"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	emptypb "google.golang.org/protobuf/types/known/emptypb"
	timestamppb "google.golang.org/protobuf/types/known/timestamppb"

	pb "cloud.google.com/go/oracledatabase/apiv1/oracledatabasepb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
)

type dbSystemName struct {
	Project    *projects.ProjectData
	Location   string
	DbSystemID string
}

func (n *dbSystemName) String() string {
	return "projects/" + n.Project.ID + "/locations/" + n.Location + "/dbSystems/" + n.DbSystemID
}

func (n *dbSystemName) ParentString() string {
	return "projects/" + n.Project.ID + "/locations/" + n.Location
}

func (n *dbSystemName) LROPrefix() string {
	return "projects/" + n.Project.ID + "/locations/" + n.Location
}

func (s *oracleDatabaseServer) parseDbSystemName(name string) (*dbSystemName, error) {
	tokens := strings.Split(name, "/")
	if len(tokens) == 6 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "dbSystems" {
		projectName, err := projects.ParseProjectName("projects/" + tokens[1])
		if err != nil {
			return nil, err
		}

		project, err := s.Projects.GetProject(projectName)
		if err != nil {
			return nil, err
		}

		return &dbSystemName{
			Project:    project,
			Location:   tokens[3],
			DbSystemID: tokens[5],
		}, nil
	}
	return nil, status.Errorf(
		codes.InvalidArgument,
		"name %q is not valid. expected format is projects/<projectID>/locations/<location>/dbSystems/<id>",
		name,
	)
}

func (s *oracleDatabaseServer) parseDbSystemParent(parent string) (*dbSystemName, error) {
	tokens := strings.Split(parent, "/")
	if len(tokens) == 4 && tokens[0] == "projects" && tokens[2] == "locations" {
		projectName, err := projects.ParseProjectName("projects/" + tokens[1])
		if err != nil {
			return nil, err
		}

		project, err := s.Projects.GetProject(projectName)
		if err != nil {
			return nil, err
		}

		return &dbSystemName{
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

func populateDefaultsForDbSystem(obj *pb.DbSystem, id string, location string) {
	if obj.CreateTime == nil {
		obj.CreateTime = timestamppb.Now()
	}
	if obj.EntitlementId == "" {
		obj.EntitlementId = "entitlement-" + id
	}
	if obj.GcpOracleZone == "" {
		obj.GcpOracleZone = location + "-b-r2"
	}
	if obj.OciUrl == "" {
		obj.OciUrl = fmt.Sprintf("https://cloud.oracle.com/db/dbsystems/ocid1.dbsystem.oc1..%s", id)
	}

	if obj.Properties == nil {
		obj.Properties = &pb.DbSystemProperties{}
	}
	if obj.Properties.LifecycleState == pb.DbSystemProperties_DB_SYSTEM_LIFECYCLE_STATE_UNSPECIFIED {
		obj.Properties.LifecycleState = pb.DbSystemProperties_AVAILABLE
	}
	if obj.Properties.Hostname == "" {
		prefix := obj.Properties.HostnamePrefix
		if prefix == "" {
			prefix = "dbsys"
		}
		domain := obj.Properties.Domain
		if domain == "" {
			domain = "oracle.com"
		}
		obj.Properties.Hostname = fmt.Sprintf("%s-%s.%s", prefix, id, domain)
	}
	if obj.Properties.Ocid == "" {
		obj.Properties.Ocid = fmt.Sprintf("ocid1.dbsystem.oc1..%s", id)
	}
	if obj.Properties.MemorySizeGb == 0 {
		computeCount := obj.Properties.ComputeCount
		if computeCount <= 0 {
			computeCount = 2
		}
		obj.Properties.MemorySizeGb = computeCount * 16
	}
	if obj.Properties.DataStorageSizeGb == 0 && obj.Properties.InitialDataStorageSizeGb > 0 {
		obj.Properties.DataStorageSizeGb = obj.Properties.InitialDataStorageSizeGb
	}
	if obj.Properties.RecoStorageSizeGb == 0 && obj.Properties.DataStorageSizeGb > 0 {
		obj.Properties.RecoStorageSizeGb = obj.Properties.DataStorageSizeGb / 2
	}
	if obj.Properties.NodeCount == 0 {
		obj.Properties.NodeCount = 1
	}

	if obj.Properties.DbHome != nil {
		dbHome := obj.Properties.DbHome
		if dbHome.Database != nil {
			db := dbHome.Database
			if db.Name == "" {
				dbName := db.DbName
				if dbName == "" {
					dbName = "db"
				}
				db.Name = fmt.Sprintf("projects/%s/locations/%s/databases/%s", strings.Split(obj.Name, "/")[1], location, dbName)
			}
			if db.CreateTime == nil {
				db.CreateTime = timestamppb.Now()
			}
			if db.OciUrl == "" {
				db.OciUrl = fmt.Sprintf("https://cloud.oracle.com/db/databases/ocid1.database.oc1..%s", id)
			}
			if db.GcpOracleZone == "" {
				db.GcpOracleZone = obj.GcpOracleZone
			}
			if db.Properties == nil {
				db.Properties = &pb.DatabaseProperties{}
			}
			if db.Properties.State == pb.DatabaseProperties_DATABASE_LIFECYCLE_STATE_UNSPECIFIED {
				db.Properties.State = pb.DatabaseProperties_AVAILABLE
			}
			if db.Properties.DbVersion == "" && dbHome.DbVersion != "" {
				db.Properties.DbVersion = dbHome.DbVersion
			}
		}
	}
}

func (s *oracleDatabaseServer) GetDbSystem(ctx context.Context, req *pb.GetDbSystemRequest) (*pb.DbSystem, error) {
	name, err := s.parseDbSystemName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.DbSystem{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "%s does not exist", fqn)
		}
		return nil, err
	}

	res := proto.Clone(obj).(*pb.DbSystem)
	populateDefaultsForDbSystem(res, name.DbSystemID, name.Location)
	return res, nil
}

func (s *oracleDatabaseServer) CreateDbSystem(ctx context.Context, req *pb.CreateDbSystemRequest) (*longrunningpb.Operation, error) {
	parent, err := s.parseDbSystemParent(req.GetParent())
	if err != nil {
		return nil, err
	}

	id := req.GetDbSystemId()
	if id == "" {
		return nil, status.Errorf(codes.InvalidArgument, "dbSystemId is required")
	}

	if req.GetDbSystem() == nil {
		return nil, status.Errorf(codes.InvalidArgument, "dbSystem is required")
	}

	name := &dbSystemName{
		Project:    parent.Project,
		Location:   parent.Location,
		DbSystemID: id,
	}

	fqn := name.String()

	existing := &pb.DbSystem{}
	if err := s.storage.Get(ctx, fqn, existing); err == nil {
		return nil, status.Errorf(codes.AlreadyExists, "resource %q already exists", fqn)
	}

	obj := proto.Clone(req.GetDbSystem()).(*pb.DbSystem)
	obj.Name = fqn
	populateDefaultsForDbSystem(obj, id, name.Location)

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	now := timestamppb.Now()
	metadata := &pb.OperationMetadata{
		ApiVersion:            "v1",
		CreateTime:            now,
		Target:                fqn,
		Verb:                  "create",
		RequestedCancellation: false,
	}

	return s.operations.StartLRO(ctx, name.LROPrefix(), metadata, func() (proto.Message, error) {
		metadata.EndTime = timestamppb.Now()
		return proto.Clone(obj).(*pb.DbSystem), nil
	})
}

func (s *oracleDatabaseServer) UpdateDbSystem(ctx context.Context, req *pb.UpdateDbSystemRequest) (*longrunningpb.Operation, error) {
	if req.GetDbSystem() == nil {
		return nil, status.Errorf(codes.InvalidArgument, "dbSystem is required")
	}

	name, err := s.parseDbSystemName(req.GetDbSystem().GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	existing := &pb.DbSystem{}
	if err := s.storage.Get(ctx, fqn, existing); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "%s does not exist", fqn)
		}
		return nil, err
	}

	updated := proto.Clone(existing).(*pb.DbSystem)

	paths := req.GetUpdateMask().GetPaths()
	if len(paths) == 0 {
		updated.Labels = req.GetDbSystem().GetLabels()
	} else {
		for _, path := range paths {
			switch path {
			case "labels":
				updated.Labels = req.GetDbSystem().GetLabels()
			default:
				if strings.HasPrefix(path, "labels.") {
					key := strings.TrimPrefix(path, "labels.")
					if updated.Labels == nil {
						updated.Labels = make(map[string]string)
					}
					if val, ok := req.GetDbSystem().GetLabels()[key]; ok {
						updated.Labels[key] = val
					} else {
						delete(updated.Labels, key)
					}
				} else {
					return nil, status.Errorf(codes.InvalidArgument, "field %q is not supported for update (only labels can be updated)", path)
				}
			}
		}
	}

	populateDefaultsForDbSystem(updated, name.DbSystemID, name.Location)

	if err := s.storage.Update(ctx, fqn, updated); err != nil {
		return nil, err
	}

	metadata := &pb.OperationMetadata{
		ApiVersion:            "v1",
		CreateTime:            timestamppb.Now(),
		Target:                fqn,
		Verb:                  "update",
		RequestedCancellation: false,
	}

	return s.operations.StartLRO(ctx, name.LROPrefix(), metadata, func() (proto.Message, error) {
		metadata.EndTime = timestamppb.Now()
		return proto.Clone(updated).(*pb.DbSystem), nil
	})
}

func (s *oracleDatabaseServer) DeleteDbSystem(ctx context.Context, req *pb.DeleteDbSystemRequest) (*longrunningpb.Operation, error) {
	name, err := s.parseDbSystemName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	existing := &pb.DbSystem{}
	if err := s.storage.Get(ctx, fqn, existing); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "%s does not exist", fqn)
		}
		return nil, err
	}

	deleted := &pb.DbSystem{}
	if err := s.storage.Delete(ctx, fqn, deleted); err != nil {
		return nil, err
	}

	now := timestamppb.Now()
	metadata := &pb.OperationMetadata{
		ApiVersion:            "v1",
		CreateTime:            now,
		Target:                fqn,
		Verb:                  "delete",
		RequestedCancellation: false,
	}

	return s.operations.StartLRO(ctx, name.LROPrefix(), metadata, func() (proto.Message, error) {
		metadata.EndTime = timestamppb.Now()
		return &emptypb.Empty{}, nil
	})
}

func (s *oracleDatabaseServer) ListDbSystems(ctx context.Context, req *pb.ListDbSystemsRequest) (*pb.ListDbSystemsResponse, error) {
	parent, err := s.parseDbSystemParent(req.GetParent())
	if err != nil {
		return nil, err
	}

	response := &pb.ListDbSystemsResponse{}
	findPrefix := parent.ParentString() + "/dbSystems/"

	dbSystemKind := (&pb.DbSystem{}).ProtoReflect().Descriptor()
	if err := s.storage.List(ctx, dbSystemKind, storage.ListOptions{
		Prefix: findPrefix,
	}, func(obj proto.Message) error {
		dbSys := obj.(*pb.DbSystem)
		response.DbSystems = append(response.DbSystems, dbSys)
		return nil
	}); err != nil {
		return nil, err
	}

	return response, nil
}
