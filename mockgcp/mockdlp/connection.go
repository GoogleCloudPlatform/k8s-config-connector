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

package mockdlp

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"strings"

	pb "cloud.google.com/go/dlp/apiv2/dlppb"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/fields"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
)

type connectionName struct {
	Project      *projects.ProjectData
	Location     string
	ConnectionID string
}

func (n *connectionName) String() string {
	return "projects/" + n.Project.ID + "/locations/" + n.Location + "/connections/" + n.ConnectionID
}

func (s *dlpServiceServer) parseConnectionName(name string) (*connectionName, error) {
	tokens := strings.Split(name, "/")
	if len(tokens) == 6 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "connections" {
		projectName, err := projects.ParseProjectName("projects/" + tokens[1])
		if err != nil {
			return nil, err
		}

		project, err := s.Projects.GetProject(projectName)
		if err != nil {
			return nil, err
		}

		return &connectionName{
			Project:      project,
			Location:     tokens[3],
			ConnectionID: tokens[5],
		}, nil
	}
	return nil, status.Errorf(
		codes.InvalidArgument,
		"name %q is not valid. expected format is projects/<projectID>/locations/<location>/connections/<connectionID>",
		name,
	)
}

func populateDefaultsForConnection(obj *pb.Connection) {
	if obj.State == pb.ConnectionState_CONNECTION_STATE_UNSPECIFIED {
		obj.State = pb.ConnectionState_AVAILABLE
	}
}

// CreateConnection creates a Connection.
func (s *dlpServiceServer) CreateConnection(ctx context.Context, req *pb.CreateConnectionRequest) (*pb.Connection, error) {
	if req.GetConnection() == nil {
		return nil, status.Errorf(codes.InvalidArgument, "connection is required")
	}

	parent, err := s.parseParent(req.GetParent())
	if err != nil {
		return nil, err
	}

	hasher := md5.New()
	hasher.Write([]byte(parent.String()))
	connectionID := "csql-" + hex.EncodeToString(hasher.Sum(nil))[:16]

	name := &connectionName{
		Project:      parent.Project,
		Location:     parent.Location,
		ConnectionID: connectionID,
	}

	fqn := name.String()

	existing := &pb.Connection{}
	if err := s.storage.Get(ctx, fqn, existing); err == nil {
		return nil, status.Errorf(codes.AlreadyExists, "Connection with name %s already exists.", fqn)
	}

	obj := proto.Clone(req.GetConnection()).(*pb.Connection)
	obj.Name = fqn

	populateDefaultsForConnection(obj)

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	return obj, nil
}

// GetConnection gets a Connection.
func (s *dlpServiceServer) GetConnection(ctx context.Context, req *pb.GetConnectionRequest) (*pb.Connection, error) {
	name, err := s.parseConnectionName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.Connection{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		return nil, err
	}

	populateDefaultsForConnection(obj)

	return obj, nil
}

// UpdateConnection updates a Connection.
func (s *dlpServiceServer) UpdateConnection(ctx context.Context, req *pb.UpdateConnectionRequest) (*pb.Connection, error) {
	reqName := req.GetName()
	if reqName == "" && req.GetConnection() != nil {
		reqName = req.GetConnection().GetName()
	}

	name, err := s.parseConnectionName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	existing := &pb.Connection{}
	if err := s.storage.Get(ctx, fqn, existing); err != nil {
		return nil, err
	}

	updated := proto.Clone(existing).(*pb.Connection)

	paths := req.GetUpdateMask().GetPaths()
	if len(paths) == 0 {
		paths = fields.ComputeImpliedFieldMask(ctx, req.GetConnection())
	}

	if err := fields.UpdateByFieldMask(updated, req.GetConnection(), paths); err != nil {
		return nil, err
	}

	populateDefaultsForConnection(updated)

	if err := s.storage.Update(ctx, fqn, updated); err != nil {
		return nil, err
	}

	return updated, nil
}

// DeleteConnection deletes a Connection.
func (s *dlpServiceServer) DeleteConnection(ctx context.Context, req *pb.DeleteConnectionRequest) (*emptypb.Empty, error) {
	name, err := s.parseConnectionName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	existing := &pb.Connection{}
	if err := s.storage.Delete(ctx, fqn, existing); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Connection with name %s not found.", fqn)
		}
		return nil, err
	}

	return &emptypb.Empty{}, nil
}

// ListConnections lists Connections.
func (s *dlpServiceServer) ListConnections(ctx context.Context, req *pb.ListConnectionsRequest) (*pb.ListConnectionsResponse, error) {
	parent, err := s.parseParent(req.GetParent())
	if err != nil {
		return nil, err
	}

	findPrefix := parent.String() + "/connections/"

	var items []*pb.Connection
	findKind := (&pb.Connection{}).ProtoReflect().Descriptor()
	if err := s.storage.List(ctx, findKind, storage.ListOptions{
		Prefix: findPrefix,
	}, func(obj proto.Message) error {
		item := proto.Clone(obj).(*pb.Connection)
		populateDefaultsForConnection(item)
		items = append(items, item)
		return nil
	}); err != nil {
		return nil, err
	}

	return &pb.ListConnectionsResponse{
		Connections: items,
	}, nil
}

// SearchConnections searches Connections.
func (s *dlpServiceServer) SearchConnections(ctx context.Context, req *pb.SearchConnectionsRequest) (*pb.SearchConnectionsResponse, error) {
	parent, err := s.parseParent(req.GetParent())
	if err != nil {
		return nil, err
	}

	findPrefix := parent.String() + "/connections/"

	var items []*pb.Connection
	findKind := (&pb.Connection{}).ProtoReflect().Descriptor()
	if err := s.storage.List(ctx, findKind, storage.ListOptions{
		Prefix: findPrefix,
	}, func(obj proto.Message) error {
		item := proto.Clone(obj).(*pb.Connection)
		populateDefaultsForConnection(item)
		items = append(items, item)
		return nil
	}); err != nil {
		return nil, err
	}

	return &pb.SearchConnectionsResponse{
		Connections: items,
	}, nil
}
