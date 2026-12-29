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

type goldengateConnectionAssignmentName struct {
	Project                          *projects.ProjectData
	Location                         string
	GoldengateConnectionAssignmentID string
}

func (n *goldengateConnectionAssignmentName) String() string {
	return "projects/" + n.Project.ID + "/locations/" + n.Location + "/goldengateConnectionAssignments/" + n.GoldengateConnectionAssignmentID
}

func (n *goldengateConnectionAssignmentName) ParentString() string {
	return "projects/" + n.Project.ID + "/locations/" + n.Location
}

func (n *goldengateConnectionAssignmentName) LROPrefix() string {
	return "projects/" + n.Project.ID + "/locations/" + n.Location
}

func (s *oracleDatabaseServer) parseGoldengateConnectionAssignmentName(name string) (*goldengateConnectionAssignmentName, error) {
	tokens := strings.Split(name, "/")
	if len(tokens) == 6 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "goldengateConnectionAssignments" {
		projectName, err := projects.ParseProjectName("projects/" + tokens[1])
		if err != nil {
			return nil, err
		}

		project, err := s.Projects.GetProject(projectName)
		if err != nil {
			return nil, err
		}

		return &goldengateConnectionAssignmentName{
			Project:                          project,
			Location:                         tokens[3],
			GoldengateConnectionAssignmentID: tokens[5],
		}, nil
	}
	return nil, status.Errorf(
		codes.InvalidArgument,
		"name %q is not valid. expected format is projects/<projectID>/locations/<location>/goldengateConnectionAssignments/<id>",
		name,
	)
}

func (s *oracleDatabaseServer) parseGoldengateConnectionAssignmentParent(parent string) (*goldengateConnectionAssignmentName, error) {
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

		return &goldengateConnectionAssignmentName{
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

func populateDefaultsForGoldengateConnectionAssignment(obj *pb.GoldengateConnectionAssignment, id string) {
	if obj.CreateTime == nil {
		obj.CreateTime = timestamppb.Now()
	}
	if obj.EntitlementId == "" {
		obj.EntitlementId = "entitlement-" + id
	}
	if obj.Properties == nil {
		obj.Properties = &pb.GoldengateConnectionAssignmentProperties{}
	}
	if obj.Properties.Ocid == "" {
		obj.Properties.Ocid = fmt.Sprintf("ocid1.goldengateconnectionassignment.oc1..%s", id)
	}
	if obj.Properties.Alias == "" {
		obj.Properties.Alias = "alias_" + strings.ReplaceAll(id, "-", "_")
	}
	if obj.Properties.State == pb.GoldengateConnectionAssignmentProperties_STATE_UNSPECIFIED {
		obj.Properties.State = pb.GoldengateConnectionAssignmentProperties_ACTIVE
	}
}

func (s *oracleDatabaseServer) GetGoldengateConnectionAssignment(ctx context.Context, req *pb.GetGoldengateConnectionAssignmentRequest) (*pb.GoldengateConnectionAssignment, error) {
	name, err := s.parseGoldengateConnectionAssignmentName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.GoldengateConnectionAssignment{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "%s does not exist", fqn)
		}
		return nil, err
	}

	res := proto.Clone(obj).(*pb.GoldengateConnectionAssignment)
	populateDefaultsForGoldengateConnectionAssignment(res, name.GoldengateConnectionAssignmentID)
	return res, nil
}

func (s *oracleDatabaseServer) CreateGoldengateConnectionAssignment(ctx context.Context, req *pb.CreateGoldengateConnectionAssignmentRequest) (*longrunningpb.Operation, error) {
	parent, err := s.parseGoldengateConnectionAssignmentParent(req.GetParent())
	if err != nil {
		return nil, err
	}

	id := req.GetGoldengateConnectionAssignmentId()
	if id == "" {
		return nil, status.Errorf(codes.InvalidArgument, "goldengateConnectionAssignmentId is required")
	}

	reqName := parent.ParentString() + "/goldengateConnectionAssignments/" + id
	name, err := s.parseGoldengateConnectionAssignmentName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	existing := &pb.GoldengateConnectionAssignment{}
	if err := s.storage.Get(ctx, fqn, existing); err == nil {
		return nil, status.Errorf(codes.AlreadyExists, "%s already exists", fqn)
	}

	obj := proto.Clone(req.GetGoldengateConnectionAssignment()).(*pb.GoldengateConnectionAssignment)
	obj.Name = fqn
	populateDefaultsForGoldengateConnectionAssignment(obj, id)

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
		return proto.Clone(obj).(*pb.GoldengateConnectionAssignment), nil
	})
}

func (s *oracleDatabaseServer) UpdateGoldengateConnectionAssignment(ctx context.Context, req *pb.UpdateGoldengateConnectionAssignmentRequest) (*longrunningpb.Operation, error) {
	if req.GetGoldengateConnectionAssignment() == nil {
		return nil, status.Errorf(codes.InvalidArgument, "goldengateConnectionAssignment is required")
	}

	name, err := s.parseGoldengateConnectionAssignmentName(req.GetGoldengateConnectionAssignment().GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	existing := &pb.GoldengateConnectionAssignment{}
	if err := s.storage.Get(ctx, fqn, existing); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "%s does not exist", fqn)
		}
		return nil, err
	}

	updated := proto.Clone(existing).(*pb.GoldengateConnectionAssignment)

	paths := req.GetUpdateMask().GetPaths()
	if len(paths) == 0 {
		updated.Labels = req.GetGoldengateConnectionAssignment().GetLabels()
	} else {
		for _, path := range paths {
			switch path {
			case "labels":
				updated.Labels = req.GetGoldengateConnectionAssignment().GetLabels()
			default:
				if strings.HasPrefix(path, "labels.") {
					key := strings.TrimPrefix(path, "labels.")
					if updated.Labels == nil {
						updated.Labels = make(map[string]string)
					}
					if req.GetGoldengateConnectionAssignment().GetLabels() != nil {
						updated.Labels[key] = req.GetGoldengateConnectionAssignment().GetLabels()[key]
					} else {
						delete(updated.Labels, key)
					}
				} else {
					return nil, status.Errorf(codes.InvalidArgument, "field %q not supported for update", path)
				}
			}
		}
	}

	populateDefaultsForGoldengateConnectionAssignment(updated, name.GoldengateConnectionAssignmentID)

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
		return proto.Clone(updated).(*pb.GoldengateConnectionAssignment), nil
	})
}

func (s *oracleDatabaseServer) DeleteGoldengateConnectionAssignment(ctx context.Context, req *pb.DeleteGoldengateConnectionAssignmentRequest) (*longrunningpb.Operation, error) {
	name, err := s.parseGoldengateConnectionAssignmentName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	existing := &pb.GoldengateConnectionAssignment{}
	if err := s.storage.Get(ctx, fqn, existing); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "%s does not exist", fqn)
		}
		return nil, err
	}

	deleted := &pb.GoldengateConnectionAssignment{}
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

func (s *oracleDatabaseServer) ListGoldengateConnectionAssignments(ctx context.Context, req *pb.ListGoldengateConnectionAssignmentsRequest) (*pb.ListGoldengateConnectionAssignmentsResponse, error) {
	parent, err := s.parseGoldengateConnectionAssignmentParent(req.GetParent())
	if err != nil {
		return nil, err
	}

	response := &pb.ListGoldengateConnectionAssignmentsResponse{}
	findPrefix := parent.ParentString() + "/goldengateConnectionAssignments/"

	kind := (&pb.GoldengateConnectionAssignment{}).ProtoReflect().Descriptor()
	if err := s.storage.List(ctx, kind, storage.ListOptions{
		Prefix: findPrefix,
	}, func(obj proto.Message) error {
		item := proto.Clone(obj).(*pb.GoldengateConnectionAssignment)
		response.GoldengateConnectionAssignments = append(response.GoldengateConnectionAssignments, item)
		return nil
	}); err != nil {
		return nil, err
	}

	return response, nil
}
