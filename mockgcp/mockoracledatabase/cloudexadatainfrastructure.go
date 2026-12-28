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
)

type cloudExadataInfrastructureName struct {
	Project                      *projects.ProjectData
	Location                     string
	CloudExadataInfrastructureID string
}

func (n *cloudExadataInfrastructureName) String() string {
	return "projects/" + n.Project.ID + "/locations/" + n.Location + "/cloudExadataInfrastructures/" + n.CloudExadataInfrastructureID
}

func (n *cloudExadataInfrastructureName) ParentString() string {
	return "projects/" + n.Project.ID + "/locations/" + n.Location
}

func (n *cloudExadataInfrastructureName) LROPrefix() string {
	return "projects/" + n.Project.ID + "/locations/" + n.Location
}

func (s *oracleDatabaseServer) parseCloudExadataInfrastructureName(name string) (*cloudExadataInfrastructureName, error) {
	tokens := strings.Split(name, "/")
	if len(tokens) == 6 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "cloudExadataInfrastructures" {
		projectName, err := projects.ParseProjectName("projects/" + tokens[1])
		if err != nil {
			return nil, err
		}

		project, err := s.Projects.GetProject(projectName)
		if err != nil {
			return nil, err
		}

		return &cloudExadataInfrastructureName{
			Project:                      project,
			Location:                     tokens[3],
			CloudExadataInfrastructureID: tokens[5],
		}, nil
	}
	return nil, status.Errorf(
		codes.InvalidArgument,
		"name %q is not valid. expected format is projects/<projectID>/locations/<location>/cloudExadataInfrastructures/<id>",
		name,
	)
}

func (s *oracleDatabaseServer) parseCloudExadataInfrastructureParent(parent string) (*cloudExadataInfrastructureName, error) {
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

		return &cloudExadataInfrastructureName{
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

func populateDefaultsForCloudExadataInfrastructure(obj *pb.CloudExadataInfrastructure, id string) {
	if obj.CreateTime == nil {
		obj.CreateTime = timestamppb.Now()
	}
	if obj.EntitlementId == "" {
		obj.EntitlementId = "entitlement-" + id
	}
	if obj.Properties == nil {
		obj.Properties = &pb.CloudExadataInfrastructureProperties{}
	}
	if obj.Properties.State == pb.CloudExadataInfrastructureProperties_STATE_UNSPECIFIED {
		obj.Properties.State = pb.CloudExadataInfrastructureProperties_AVAILABLE
	}
	if obj.Properties.Ocid == "" {
		obj.Properties.Ocid = fmt.Sprintf("ocid1.cloudexadatainfrastructure.oc1..%s", id)
	}
	if obj.Properties.OciUrl == "" {
		obj.Properties.OciUrl = fmt.Sprintf("https://cloud.oracle.com/exadata/infrastructures/%s", obj.Properties.Ocid)
	}
	if obj.Properties.AvailableStorageSizeGb == 0 && obj.Properties.TotalStorageSizeGb > 0 {
		obj.Properties.AvailableStorageSizeGb = obj.Properties.TotalStorageSizeGb
	}
	if obj.Properties.MaxCpuCount == 0 && obj.Properties.ComputeCount > 0 {
		obj.Properties.MaxCpuCount = obj.Properties.ComputeCount * 126
	}
}

func (s *oracleDatabaseServer) GetCloudExadataInfrastructure(ctx context.Context, req *pb.GetCloudExadataInfrastructureRequest) (*pb.CloudExadataInfrastructure, error) {
	name, err := s.parseCloudExadataInfrastructureName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.CloudExadataInfrastructure{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "%s does not exist", fqn)
		}
		return nil, err
	}

	res := proto.Clone(obj).(*pb.CloudExadataInfrastructure)
	populateDefaultsForCloudExadataInfrastructure(res, name.CloudExadataInfrastructureID)
	return res, nil
}

func (s *oracleDatabaseServer) CreateCloudExadataInfrastructure(ctx context.Context, req *pb.CreateCloudExadataInfrastructureRequest) (*longrunningpb.Operation, error) {
	parent, err := s.parseCloudExadataInfrastructureParent(req.GetParent())
	if err != nil {
		return nil, err
	}

	id := req.GetCloudExadataInfrastructureId()
	if id == "" {
		return nil, status.Errorf(codes.InvalidArgument, "cloudExadataInfrastructureId is required")
	}

	if req.GetCloudExadataInfrastructure() == nil {
		return nil, status.Errorf(codes.InvalidArgument, "cloudExadataInfrastructure is required")
	}

	name := &cloudExadataInfrastructureName{
		Project:                      parent.Project,
		Location:                     parent.Location,
		CloudExadataInfrastructureID: id,
	}

	fqn := name.String()

	existing := &pb.CloudExadataInfrastructure{}
	if err := s.storage.Get(ctx, fqn, existing); err == nil {
		return nil, status.Errorf(codes.AlreadyExists, "resource %q already exists", fqn)
	}

	obj := proto.Clone(req.GetCloudExadataInfrastructure()).(*pb.CloudExadataInfrastructure)
	obj.Name = fqn
	populateDefaultsForCloudExadataInfrastructure(obj, id)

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
		return proto.Clone(obj).(*pb.CloudExadataInfrastructure), nil
	})
}

func (s *oracleDatabaseServer) UpdateCloudExadataInfrastructure(ctx context.Context, req *pb.UpdateCloudExadataInfrastructureRequest) (*longrunningpb.Operation, error) {
	if req.GetCloudExadataInfrastructure() == nil {
		return nil, status.Errorf(codes.InvalidArgument, "cloudExadataInfrastructure is required")
	}

	name, err := s.parseCloudExadataInfrastructureName(req.GetCloudExadataInfrastructure().GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	existing := &pb.CloudExadataInfrastructure{}
	if err := s.storage.Get(ctx, fqn, existing); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "%s does not exist", fqn)
		}
		return nil, err
	}

	updated := proto.Clone(existing).(*pb.CloudExadataInfrastructure)

	paths := req.GetUpdateMask().GetPaths()
	if len(paths) == 0 {
		updated.Labels = req.GetCloudExadataInfrastructure().GetLabels()
	} else {
		for _, path := range paths {
			switch path {
			case "labels":
				updated.Labels = req.GetCloudExadataInfrastructure().GetLabels()
			default:
				return nil, status.Errorf(codes.InvalidArgument, "field %q not supported for update", path)
			}
		}
	}

	populateDefaultsForCloudExadataInfrastructure(updated, name.CloudExadataInfrastructureID)

	if err := s.storage.Update(ctx, fqn, updated); err != nil {
		return nil, err
	}

	now := timestamppb.Now()
	metadata := &pb.OperationMetadata{
		ApiVersion:            "v1",
		CreateTime:            now,
		Target:                fqn,
		Verb:                  "update",
		RequestedCancellation: false,
	}

	return s.operations.StartLRO(ctx, name.LROPrefix(), metadata, func() (proto.Message, error) {
		metadata.EndTime = timestamppb.Now()
		return proto.Clone(updated).(*pb.CloudExadataInfrastructure), nil
	})
}

func (s *oracleDatabaseServer) DeleteCloudExadataInfrastructure(ctx context.Context, req *pb.DeleteCloudExadataInfrastructureRequest) (*longrunningpb.Operation, error) {
	name, err := s.parseCloudExadataInfrastructureName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	existing := &pb.CloudExadataInfrastructure{}
	if err := s.storage.Get(ctx, fqn, existing); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "%s does not exist", fqn)
		}
		return nil, err
	}

	deleted := &pb.CloudExadataInfrastructure{}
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
