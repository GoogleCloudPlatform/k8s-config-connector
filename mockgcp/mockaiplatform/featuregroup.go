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

package mockaiplatform

import (
	"context"
	"fmt"
	"strings"
	"time"

	longrunning "google.golang.org/genproto/googleapis/longrunning"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "cloud.google.com/go/aiplatform/apiv1beta1/aiplatformpb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
)

type featureRegistryService struct {
	*MockService
	pb.UnimplementedFeatureRegistryServiceServer
}

func (s *featureRegistryService) GetFeatureGroup(ctx context.Context, req *pb.GetFeatureGroupRequest) (*pb.FeatureGroup, error) {
	name, err := s.parseFeatureGroupName(req.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.FeatureGroup{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "The FeatureGroup does not exist.")
		}
		return nil, err
	}

	return obj, nil
}

func (s *featureRegistryService) CreateFeatureGroup(ctx context.Context, req *pb.CreateFeatureGroupRequest) (*longrunning.Operation, error) {
	reqName := req.Parent + "/featureGroups/" + req.FeatureGroupId
	name, err := s.parseFeatureGroupName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	now := time.Now()

	obj := proto.CloneOf(req.FeatureGroup)
	obj.Name = fqn

	if bq := obj.GetBigQuery(); bq != nil && bq.GetBigQuerySource() != nil {
		if len(bq.GetEntityIdColumns()) == 0 {
			bq.EntityIdColumns = []string{"entity_id"}
		}
		if bq.GetTimeSeries() == nil {
			bq.TimeSeries = &pb.FeatureGroup_BigQuery_TimeSeries{
				TimestampColumn: "feature_timestamp",
			}
		}
	}

	obj.CreateTime = timestamppb.New(now)
	obj.UpdateTime = timestamppb.New(now)
	obj.Etag = computeEtag(obj)

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	op := &pb.CreateFeatureGroupOperationMetadata{}
	op.GenericMetadata = &pb.GenericOperationMetadata{
		CreateTime: timestamppb.New(now),
		UpdateTime: timestamppb.New(now),
	}
	opPrefix := fqn
	result := &pb.FeatureGroup{
		Name: fqn,
	}
	return s.operations.DoneLROWithMetadata(ctx, opPrefix, op, result)
}

func (s *featureRegistryService) UpdateFeatureGroup(ctx context.Context, req *pb.UpdateFeatureGroupRequest) (*longrunning.Operation, error) {
	name, err := s.parseFeatureGroupName(req.GetFeatureGroup().GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	now := time.Now()

	obj := &pb.FeatureGroup{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		return nil, err
	}

	updateMask := req.GetUpdateMask()
	for _, path := range updateMask.Paths {
		switch path {
		case "etag":
			obj.Etag = req.GetFeatureGroup().GetEtag()
		case "labels":
			obj.Labels = req.GetFeatureGroup().GetLabels()
		case "description":
			obj.Description = req.GetFeatureGroup().GetDescription()
		case "big_query", "bigQuery":
			obj.Source = req.GetFeatureGroup().GetSource()
		default:
			return nil, status.Errorf(codes.InvalidArgument, "field %q is not yet handled in mock", path)
		}
	}

	obj.UpdateTime = timestamppb.New(now)
	obj.Etag = computeEtag(obj)

	if err := s.storage.Update(ctx, fqn, obj); err != nil {
		return nil, err
	}

	op := &pb.UpdateFeatureGroupOperationMetadata{}
	op.GenericMetadata = &pb.GenericOperationMetadata{
		CreateTime: timestamppb.New(now),
		UpdateTime: timestamppb.New(now),
	}
	opPrefix := fqn
	result := &pb.FeatureGroup{
		Name: fqn,
	}
	return s.operations.DoneLROWithMetadata(ctx, opPrefix, op, result)
}

func (s *featureRegistryService) DeleteFeatureGroup(ctx context.Context, req *pb.DeleteFeatureGroupRequest) (*longrunning.Operation, error) {
	name, err := s.parseFeatureGroupName(req.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	now := time.Now()

	deleted := &pb.FeatureGroup{}
	if err := s.storage.Delete(ctx, fqn, deleted); err != nil {
		return nil, err
	}

	op := &pb.DeleteOperationMetadata{}
	op.GenericMetadata = &pb.GenericOperationMetadata{
		CreateTime: timestamppb.New(now),
		UpdateTime: timestamppb.New(now),
	}
	opPrefix := fmt.Sprintf("projects/%d/locations/%s", name.Project.Number, name.Location)
	return s.operations.DoneLROWithMetadata(ctx, opPrefix, op, &emptypb.Empty{})
}

type FeatureGroupName struct {
	Project        *projects.ProjectData
	Location       string
	FeatureGroupID string
}

func (n *FeatureGroupName) String() string {
	return fmt.Sprintf("projects/%d/locations/%s/featureGroups/%s", n.Project.Number, n.Location, n.FeatureGroupID)
}

func (s *MockService) parseFeatureGroupName(name string) (*FeatureGroupName, error) {
	tokens := strings.Split(name, "/")

	if len(tokens) == 6 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "featureGroups" {
		projectName, err := projects.ParseProjectName(tokens[0] + "/" + tokens[1])
		if err != nil {
			return nil, err
		}
		project, err := s.Projects.GetProject(projectName)
		if err != nil {
			return nil, err
		}

		name := &FeatureGroupName{
			Project:        project,
			Location:       tokens[3],
			FeatureGroupID: tokens[5],
		}

		return name, nil
	} else {
		return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
	}
}
