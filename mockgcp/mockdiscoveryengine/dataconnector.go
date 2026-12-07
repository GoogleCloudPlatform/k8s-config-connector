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

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "cloud.google.com/go/discoveryengine/apiv1/discoveryenginepb"
	longrunningpb "google.golang.org/genproto/googleapis/longrunning"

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

func (s *dataConnectorService) SetUpDataConnector(ctx context.Context, req *pb.SetUpDataConnectorRequest) (*longrunningpb.Operation, error) {
	project, location, err := s.parseLocationName(req.GetParent())
	if err != nil {
		return nil, err
	}

	collectionID := req.GetCollectionId()
	if collectionID == "" {
		return nil, status.Errorf(codes.InvalidArgument, "collection_id is required")
	}

	name := &dataConnectorName{
		Project:    project,
		Location:   location,
		Collection: collectionID,
	}
	fqn := name.String()

	collName := &collectionName{
		Project:    project,
		Location:   location,
		Collection: collectionID,
	}
	collFQN := collName.String()

	now := time.Now()
	coll := &pb.Collection{
		Name:        collFQN,
		DisplayName: req.GetCollectionDisplayName(),
		CreateTime:  timestamppb.New(now),
	}
	if err := s.storage.Create(ctx, collFQN, coll); err != nil {
		return nil, err
	}

	obj := proto.Clone(req.GetDataConnector()).(*pb.DataConnector)
	obj.Name = fqn
	obj.CreateTime = timestamppb.New(now)
	obj.UpdateTime = timestamppb.New(now)
	obj.State = pb.DataConnector_CREATING

	if obj.ConnectorType == pb.ConnectorType_CONNECTOR_TYPE_UNSPECIFIED {
		obj.ConnectorType = pb.ConnectorType_THIRD_PARTY_FEDERATED
	}
	sanitizeDataConnectorParams(obj)

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	prefix := fmt.Sprintf("projects/%d/locations/%s/collections/%s", name.Project.Number, name.Location, name.Collection)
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
			return nil, status.Errorf(codes.NotFound, "Data connector %s not found.", name.String())
		}
		return nil, err
	}

	if obj.State == pb.DataConnector_CREATING {
		ret := proto.Clone(obj).(*pb.DataConnector)
		obj.State = pb.DataConnector_ACTIVE
		obj.ActionConfig = &pb.ActionConfig{}
		if err := s.storage.Update(ctx, fqn, obj); err != nil {
			return nil, err
		}
		return ret, nil
	}

	return obj, nil
}

func (s *dataConnectorService) UpdateDataConnector(ctx context.Context, req *pb.UpdateDataConnectorRequest) (*pb.DataConnector, error) {
	name, err := s.parseDataConnectorName(req.GetDataConnector().GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	obj := &pb.DataConnector{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Data connector %s not found.", name.String())
		}
		return nil, err
	}

	for _, path := range req.GetUpdateMask().GetPaths() {
		switch path {
		case "refresh_interval", "refreshInterval":
			obj.RefreshInterval = req.GetDataConnector().GetRefreshInterval()
		case "params":
			obj.DataConnectorParams = req.GetDataConnector().GetDataConnectorParams()
			sanitizeDataConnectorParams(obj)
		case "auto_run_disabled", "autoRunDisabled":
			obj.AutoRunDisabled = req.GetDataConnector().GetAutoRunDisabled()
		case "incremental_sync_disabled", "incrementalSyncDisabled":
			obj.IncrementalSyncDisabled = req.GetDataConnector().GetIncrementalSyncDisabled()
		case "incremental_refresh_interval", "incrementalRefreshInterval":
			obj.IncrementalRefreshInterval = req.GetDataConnector().GetIncrementalRefreshInterval()
		default:
			return nil, status.Errorf(codes.InvalidArgument, "field %q in update_mask is not supported", path)
		}
	}

	obj.UpdateTime = timestamppb.New(time.Now())
	if obj.IdentityScheduleConfig == nil {
		obj.IdentityScheduleConfig = &pb.IdentityScheduleConfig{
			RefreshInterval: &durationpb.Duration{Seconds: 86400},
		}
	}

	if err := s.storage.Update(ctx, fqn, obj); err != nil {
		return nil, err
	}

	return obj, nil
}

func (s *collectionService) DeleteCollection(ctx context.Context, req *pb.DeleteCollectionRequest) (*longrunningpb.Operation, error) {
	name, err := s.parseCollectionName(req.GetName())
	if err != nil {
		return nil, err
	}

	dataConnectorFQN := fmt.Sprintf("projects/%d/locations/%s/collections/%s/dataConnector", name.Project.Number, name.Location, name.Collection)
	deletedDC := &pb.DataConnector{}
	_ = s.storage.Delete(ctx, dataConnectorFQN, deletedDC)

	deletedColl := &pb.Collection{}
	if err := s.storage.Delete(ctx, name.String(), deletedColl); err != nil {
		if status.Code(err) != codes.NotFound {
			return nil, err
		}
	}

	prefix := fmt.Sprintf("projects/%d/locations/%s", name.Project.Number, name.Location)
	return s.operations.DoneLRO(ctx, prefix, nil, &emptypb.Empty{})
}

func sanitizeDataConnectorParams(dc *pb.DataConnector) {
	if params := dc.GetParams(); params != nil && params.Fields != nil {
		delete(params.Fields, "auth_type")
		delete(params.Fields, "client_id")
		delete(params.Fields, "client_secret")
		delete(params.Fields, "api_token")
		delete(params.Fields, "access_token")
		delete(params.Fields, "refresh_token")
	}
}

type collectionName struct {
	Project    *projects.ProjectData
	Location   string
	Collection string
}

func (n *collectionName) String() string {
	return fmt.Sprintf("projects/%d/locations/%s/collections/%s", n.Project.Number, n.Location, n.Collection)
}

func (s *MockService) parseCollectionName(name string) (*collectionName, error) {
	tokens := strings.Split(name, "/")
	if len(tokens) == 6 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "collections" {
		project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
		if err != nil {
			return nil, err
		}
		return &collectionName{
			Project:    project,
			Location:   tokens[3],
			Collection: tokens[5],
		}, nil
	}
	return nil, status.Errorf(codes.InvalidArgument, "invalid collection name %q", name)
}

type dataConnectorName struct {
	Project    *projects.ProjectData
	Location   string
	Collection string
}

func (n *dataConnectorName) String() string {
	return fmt.Sprintf("projects/%d/locations/%s/collections/%s/dataConnector", n.Project.Number, n.Location, n.Collection)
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
	return nil, status.Errorf(codes.InvalidArgument, "invalid dataConnector name %q", name)
}

func (s *MockService) parseLocationName(parent string) (*projects.ProjectData, string, error) {
	tokens := strings.Split(parent, "/")
	if len(tokens) == 4 && tokens[0] == "projects" && tokens[2] == "locations" {
		project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
		if err != nil {
			return nil, "", err
		}
		return project, tokens[3], nil
	}
	return nil, "", status.Errorf(codes.InvalidArgument, "invalid parent %q", parent)
}
