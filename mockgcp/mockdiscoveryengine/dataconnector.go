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
// proto.service: google.cloud.discoveryengine.v1.DataConnectorService
// proto.message: google.cloud.discoveryengine.v1.DataConnector

package mockdiscoveryengine

import (
	"context"
	"fmt"
	"strings"
	"time"

	"google.golang.org/genproto/googleapis/longrunning"
	statuspb "google.golang.org/genproto/googleapis/rpc/status"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "cloud.google.com/go/discoveryengine/apiv1/discoveryenginepb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/fields"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
)

type dataConnectorService struct {
	*MockService
	pb.UnimplementedDataConnectorServiceServer
}

type collectionService struct {
	*MockService
	pb.UnimplementedCollectionServiceServer
}

type dataConnectorName struct {
	Project    *projects.ProjectData
	Location   string
	Collection string
}

func (n *dataConnectorName) String() string {
	return fmt.Sprintf("projects/%d/locations/%s/collections/%s/dataConnector", n.Project.Number, n.Location, n.Collection)
}

func (n *dataConnectorName) CollectionString() string {
	return fmt.Sprintf("projects/%d/locations/%s/collections/%s", n.Project.Number, n.Location, n.Collection)
}

func (s *MockService) parseDataConnectorName(name string) (*dataConnectorName, error) {
	tokens := strings.Split(name, "/")
	if len(tokens) == 7 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "collections" && tokens[6] == "dataConnector" {
		project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
		if err != nil {
			return nil, err
		}
		return &dataConnectorName{
			Project:    project,
			Location:   tokens[3],
			Collection: tokens[5],
		}, nil
	}
	return nil, status.Errorf(codes.InvalidArgument, "invalid data connector name: %q", name)
}

func (s *MockService) parseCollectionName(name string) (*dataConnectorName, error) {
	tokens := strings.Split(name, "/")
	if len(tokens) == 6 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "collections" {
		project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
		if err != nil {
			return nil, err
		}
		return &dataConnectorName{
			Project:    project,
			Location:   tokens[3],
			Collection: tokens[5],
		}, nil
	}
	return nil, status.Errorf(codes.InvalidArgument, "invalid collection name: %q", name)
}

func (s *dataConnectorService) SetUpDataConnector(ctx context.Context, req *pb.SetUpDataConnectorRequest) (*longrunning.Operation, error) {
	tokens := strings.Split(req.GetParent(), "/")
	if len(tokens) != 4 || tokens[0] != "projects" || tokens[2] != "locations" {
		return nil, status.Errorf(codes.InvalidArgument, "invalid parent: %q", req.GetParent())
	}
	project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
	if err != nil {
		return nil, err
	}

	name := &dataConnectorName{
		Project:    project,
		Location:   tokens[3],
		Collection: req.GetCollectionId(),
	}

	fqn := name.String()
	obj := proto.Clone(req.GetDataConnector()).(*pb.DataConnector)
	if obj == nil {
		obj = &pb.DataConnector{}
	}
	obj.Name = fqn
	now := time.Now()
	obj.CreateTime = timestamppb.New(now)
	obj.UpdateTime = timestamppb.New(now)
	obj.State = pb.DataConnector_CREATING
	if obj.GetDataSource() == "google_drive" {
		obj.ConnectorType = pb.ConnectorType_GOOGLE_DRIVE
	}
	if obj.GetTag() == "" {
		obj.Tag = name.Collection
	}

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	collObj := &pb.Collection{
		Name:        name.CollectionString(),
		DisplayName: req.GetCollectionDisplayName(),
	}
	if err := s.storage.Create(ctx, name.CollectionString(), collObj); err != nil {
		// Ignore if collection already exists
	}

	prefix := name.CollectionString()
	return s.operations.DoneLRO(ctx, prefix, nil, &pb.DataConnector{})
}

func (s *dataConnectorService) GetDataConnector(ctx context.Context, req *pb.GetDataConnectorRequest) (*pb.DataConnector, error) {
	name, err := s.parseDataConnectorName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	obj := &pb.DataConnector{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Data connector %s not found.", fqn)
		}
		return nil, err
	}

	ret := proto.Clone(obj).(*pb.DataConnector)

	// Simulate async initialization failure on subsequent reads after CREATING
	if obj.GetState() == pb.DataConnector_CREATING {
		obj.State = pb.DataConnector_INITIALIZATION_FAILED
		obj.Errors = []*statuspb.Status{
			{
				Code:    13,
				Message: "Initialize connector failed due to pipeline failure. Please delete connector and retry creation.",
			},
		}
		_ = s.storage.Update(ctx, fqn, obj)
	}

	return ret, nil
}

func (s *dataConnectorService) UpdateDataConnector(ctx context.Context, req *pb.UpdateDataConnectorRequest) (*pb.DataConnector, error) {
	reqObj := req.GetDataConnector()
	name, err := s.parseDataConnectorName(reqObj.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	existing := &pb.DataConnector{}
	if err := s.storage.Get(ctx, fqn, existing); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Data connector %s not found.", fqn)
		}
		return nil, err
	}

	updated := proto.Clone(existing).(*pb.DataConnector)
	if mask := req.GetUpdateMask(); mask != nil && len(mask.GetPaths()) > 0 {
		for _, path := range mask.GetPaths() {
			switch path {
			case "refresh_interval":
				updated.RefreshInterval = reqObj.GetRefreshInterval()
			case "json_params":
				updated.DataConnectorParams = reqObj.GetDataConnectorParams()
			case "params":
				updated.DataConnectorParams = reqObj.GetDataConnectorParams()
			case "remove_param_keys":
				updated.RemoveParamKeys = reqObj.GetRemoveParamKeys()
			default:
				if err := fields.UpdateByFieldMask(updated, reqObj, []string{path}); err != nil {
					return nil, status.Errorf(codes.Internal, "applying update mask: %v", err)
				}
			}
		}
	} else {
		updated = proto.Clone(reqObj).(*pb.DataConnector)
		updated.Name = fqn
	}

	updated.UpdateTime = timestamppb.New(time.Now())
	updated.State = pb.DataConnector_INITIALIZATION_FAILED
	updated.Errors = []*statuspb.Status{
		{
			Code:    13,
			Message: "Initialize connector failed due to pipeline failure. Please delete connector and retry creation.",
		},
	}
	updated.ActionConfig = &pb.ActionConfig{}
	updated.IdentityScheduleConfig = &pb.IdentityScheduleConfig{
		RefreshInterval: durationpb.New(86400 * time.Second),
	}
	if err := s.storage.Update(ctx, fqn, updated); err != nil {
		return nil, err
	}

	return updated, nil
}

func (s *collectionService) DeleteCollection(ctx context.Context, req *pb.DeleteCollectionRequest) (*longrunning.Operation, error) {
	name, err := s.parseCollectionName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.CollectionString()
	dataConnectorFQN := name.String()

	deletedColl := &pb.Collection{}
	if err := s.storage.Delete(ctx, fqn, deletedColl); err != nil && status.Code(err) != codes.NotFound {
		return nil, err
	}

	deletedDC := &pb.DataConnector{}
	_ = s.storage.Delete(ctx, dataConnectorFQN, deletedDC)

	prefix := fmt.Sprintf("projects/%d/locations/%s", name.Project.Number, name.Location)
	return s.operations.DoneLRO(ctx, prefix, nil, &emptypb.Empty{})
}
