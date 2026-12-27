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
	"strings"

	longrunningpb "google.golang.org/genproto/googleapis/longrunning"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	emptypb "google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "cloud.google.com/go/oracledatabase/apiv1/oracledatabasepb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
)

type odbDnsZoneName struct {
	Project      *projects.ProjectData
	Location     string
	OdbNetwork   string
	OdbDnsZoneID string
}

func (n *odbDnsZoneName) String() string {
	return "projects/" + n.Project.ID + "/locations/" + n.Location + "/odbNetworks/" + n.OdbNetwork + "/odbDnsZones/" + n.OdbDnsZoneID
}

func (n *odbDnsZoneName) ParentString() string {
	return "projects/" + n.Project.ID + "/locations/" + n.Location + "/odbNetworks/" + n.OdbNetwork
}

func (n *odbDnsZoneName) LROPrefix() string {
	return "projects/" + n.Project.ID + "/locations/" + n.Location
}

func (s *oracleDatabaseServer) parseOdbDnsZoneName(name string) (*odbDnsZoneName, error) {
	tokens := strings.Split(name, "/")
	if len(tokens) == 8 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "odbNetworks" && tokens[6] == "odbDnsZones" {
		projectName, err := projects.ParseProjectName("projects/" + tokens[1])
		if err != nil {
			return nil, err
		}

		project, err := s.Projects.GetProject(projectName)
		if err != nil {
			return nil, err
		}

		return &odbDnsZoneName{
			Project:      project,
			Location:     tokens[3],
			OdbNetwork:   tokens[5],
			OdbDnsZoneID: tokens[7],
		}, nil
	}
	return nil, status.Errorf(
		codes.InvalidArgument,
		"name %q is not valid. expected format is projects/<projectID>/locations/<location>/odbNetworks/<odbNetwork>/odbDnsZones/<odbDnsZoneID>",
		name,
	)
}

func (s *oracleDatabaseServer) parseOdbDnsZoneParent(parent string) (*odbDnsZoneName, error) {
	tokens := strings.Split(parent, "/")
	if len(tokens) == 6 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "odbNetworks" {
		projectName, err := projects.ParseProjectName("projects/" + tokens[1])
		if err != nil {
			return nil, err
		}

		project, err := s.Projects.GetProject(projectName)
		if err != nil {
			return nil, err
		}

		return &odbDnsZoneName{
			Project:    project,
			Location:   tokens[3],
			OdbNetwork: tokens[5],
		}, nil
	}
	return nil, status.Errorf(
		codes.InvalidArgument,
		"parent %q is not valid. expected format is projects/<projectID>/locations/<location>/odbNetworks/<odbNetwork>",
		parent,
	)
}

func populateDefaultsForOdbDnsZone(obj *pb.OdbDnsZone) {
	if obj.CreateTime == nil {
		obj.CreateTime = timestamppb.Now()
	}
	if obj.State == pb.OdbDnsZone_STATE_UNSPECIFIED {
		obj.State = pb.OdbDnsZone_AVAILABLE
	}
}

func (s *oracleDatabaseServer) GetOdbDnsZone(ctx context.Context, req *pb.GetOdbDnsZoneRequest) (*pb.OdbDnsZone, error) {
	name, err := s.parseOdbDnsZoneName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.OdbDnsZone{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "%s does not exist", fqn)
		}
		return nil, err
	}

	res := proto.Clone(obj).(*pb.OdbDnsZone)
	populateDefaultsForOdbDnsZone(res)
	return res, nil
}

func (s *oracleDatabaseServer) CreateOdbDnsZone(ctx context.Context, req *pb.CreateOdbDnsZoneRequest) (*longrunningpb.Operation, error) {
	parent, err := s.parseOdbDnsZoneParent(req.GetParent())
	if err != nil {
		return nil, err
	}

	id := req.GetOdbDnsZoneId()
	if id == "" {
		return nil, status.Errorf(codes.InvalidArgument, "odbDnsZoneId is required")
	}

	if req.GetOdbDnsZone() == nil {
		return nil, status.Errorf(codes.InvalidArgument, "odbDnsZone is required")
	}

	name := &odbDnsZoneName{
		Project:      parent.Project,
		Location:     parent.Location,
		OdbNetwork:   parent.OdbNetwork,
		OdbDnsZoneID: id,
	}

	fqn := name.String()

	now := timestamppb.Now()
	obj := proto.Clone(req.GetOdbDnsZone()).(*pb.OdbDnsZone)
	obj.Name = fqn
	obj.CreateTime = now
	obj.State = pb.OdbDnsZone_AVAILABLE

	populateDefaultsForOdbDnsZone(obj)

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	metadata := &pb.OperationMetadata{
		ApiVersion:            "v1",
		CreateTime:            now,
		Target:                fqn,
		Verb:                  "create",
		RequestedCancellation: false,
	}

	return s.operations.StartLRO(ctx, name.LROPrefix(), metadata, func() (proto.Message, error) {
		metadata.EndTime = timestamppb.Now()
		return proto.Clone(obj).(*pb.OdbDnsZone), nil
	})
}

func (s *oracleDatabaseServer) UpdateOdbDnsZone(ctx context.Context, req *pb.UpdateOdbDnsZoneRequest) (*longrunningpb.Operation, error) {
	if req.GetOdbDnsZone() == nil {
		return nil, status.Errorf(codes.InvalidArgument, "odbDnsZone is required")
	}

	name, err := s.parseOdbDnsZoneName(req.GetOdbDnsZone().GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	existing := &pb.OdbDnsZone{}
	if err := s.storage.Get(ctx, fqn, existing); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "%s does not exist", fqn)
		}
		return nil, err
	}

	updated := proto.Clone(existing).(*pb.OdbDnsZone)

	paths := req.GetUpdateMask().GetPaths()
	if len(paths) == 0 {
		// As per proto: "Not providing labels and update_mask will not update the labels."
		// But if update_mask is empty and no field mask, keep existing or check paths
		updated.Labels = req.GetOdbDnsZone().GetLabels()
	} else {
		for _, path := range paths {
			switch path {
			case "labels":
				updated.Labels = req.GetOdbDnsZone().GetLabels()
			default:
				return nil, status.Errorf(codes.InvalidArgument, "field %q not supported for update", path)
			}
		}
	}

	populateDefaultsForOdbDnsZone(updated)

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
		return proto.Clone(updated).(*pb.OdbDnsZone), nil
	})
}

func (s *oracleDatabaseServer) DeleteOdbDnsZone(ctx context.Context, req *pb.DeleteOdbDnsZoneRequest) (*longrunningpb.Operation, error) {
	name, err := s.parseOdbDnsZoneName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	existing := &pb.OdbDnsZone{}
	if err := s.storage.Get(ctx, fqn, existing); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "%s does not exist", fqn)
		}
		return nil, err
	}

	deleted := &pb.OdbDnsZone{}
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
