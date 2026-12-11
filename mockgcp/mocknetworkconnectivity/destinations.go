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

package mocknetworkconnectivity

import (
	"context"
	"fmt"
	"strings"
	"time"

	"cloud.google.com/go/longrunning/autogen/longrunningpb"
	networkconnectivitypb "cloud.google.com/go/networkconnectivity/apiv1/networkconnectivitypb"
	"google.golang.org/genproto/googleapis/longrunning"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/fieldmaskpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/generated/mockgcp/cloud/networkconnectivity/v1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
)

type destinationsServer struct {
	*MockService
	pb.UnimplementedProjectsLocationsMulticloudDataTransferConfigsDestinationsServerServer
	networkconnectivitypb.UnimplementedDataTransferServiceServer
}

func (s *destinationsServer) GetDestination(ctx context.Context, req *networkconnectivitypb.GetDestinationRequest) (*networkconnectivitypb.Destination, error) {
	name, err := s.parseDestinationName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &networkconnectivitypb.Destination{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	return obj, nil
}

func (s *destinationsServer) CreateDestination(ctx context.Context, req *networkconnectivitypb.CreateDestinationRequest) (*longrunningpb.Operation, error) {
	parentName, err := s.parseMulticloudDataTransferConfigName(req.GetParent())
	if err != nil {
		return nil, err
	}
	parentFQN := parentName.String()
	parentObj := &pb.MulticloudDataTransferConfig{}
	if err := s.storage.Get(ctx, parentFQN, parentObj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", parentFQN)
		}
		return nil, err
	}

	reqName := fmt.Sprintf("%s/destinations/%s", req.GetParent(), req.GetDestinationId())
	name, err := s.parseDestinationName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	now := time.Now()

	obj := proto.Clone(req.GetDestination()).(*networkconnectivitypb.Destination)
	obj.Name = fqn
	obj.CreateTime = timestamppb.New(now)
	obj.UpdateTime = timestamppb.New(now)
	if obj.Uid == "" {
		obj.Uid = "111111111111111111111"
	}
	obj.Etag = computeEtag(obj)

	for _, ep := range obj.Endpoints {
		if ep.State == networkconnectivitypb.Destination_DestinationEndpoint_STATE_UNSPECIFIED {
			ep.State = networkconnectivitypb.Destination_DestinationEndpoint_VALID
		}
		if ep.UpdateTime == nil {
			ep.UpdateTime = timestamppb.New(now)
		}
	}

	if obj.StateTimeline == nil {
		obj.StateTimeline = &networkconnectivitypb.StateTimeline{
			States: []*networkconnectivitypb.StateTimeline_StateMetadata{
				{
					EffectiveTime: timestamppb.New(now.Add(24 * time.Hour)),
					State:         networkconnectivitypb.StateTimeline_StateMetadata_ADDING,
				},
			},
		}
	}

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	metadata := &networkconnectivitypb.OperationMetadata{
		ApiVersion:            "v1",
		RequestedCancellation: false,
		CreateTime:            timestamppb.New(now),
		Target:                fqn,
		Verb:                  "create",
	}
	prefix := fmt.Sprintf("projects/%s/locations/%s", name.Project.ID, name.Location)
	return s.operations.StartLRO(ctx, prefix, metadata, func() (proto.Message, error) {
		metadata.EndTime = timestamppb.Now()

		if err := s.storage.Update(ctx, fqn, obj); err != nil {
			return nil, err
		}

		return obj, nil
	})
}

func (s *destinationsServer) DeleteDestination(ctx context.Context, req *networkconnectivitypb.DeleteDestinationRequest) (*longrunningpb.Operation, error) {
	name, err := s.parseDestinationName(req.GetName())
	if err != nil {
		return nil, err
	}
	fqn := name.String()

	now := time.Now()

	oldObj := &networkconnectivitypb.Destination{}
	if err := s.storage.Delete(ctx, fqn, oldObj); err != nil {
		return nil, err
	}

	metadata := &networkconnectivitypb.OperationMetadata{
		ApiVersion:            "v1",
		RequestedCancellation: false,
		CreateTime:            timestamppb.New(now),
		Target:                fqn,
		Verb:                  "delete",
	}
	prefix := fmt.Sprintf("projects/%s/locations/%s", name.Project.ID, name.Location)
	return s.operations.StartLRO(ctx, prefix, metadata, func() (proto.Message, error) {
		metadata.EndTime = timestamppb.Now()
		return &emptypb.Empty{}, nil
	})
}

func (s *destinationsServer) UpdateDestination(ctx context.Context, req *networkconnectivitypb.UpdateDestinationRequest) (*longrunningpb.Operation, error) {
	name, err := s.parseDestinationName(req.GetDestination().GetName())
	if err != nil {
		return nil, err
	}
	fqn := name.String()

	now := time.Now()

	obj := &networkconnectivitypb.Destination{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	reqResource := req.GetDestination()

	paths := req.GetUpdateMask().GetPaths()
	if len(paths) == 0 {
		paths = []string{"description", "labels", "endpoints"}
	}

	for _, path := range paths {
		switch path {
		case "description":
			obj.Description = reqResource.GetDescription()
		case "labels":
			obj.Labels = reqResource.GetLabels()
		case "endpoints":
			obj.Endpoints = reqResource.GetEndpoints()
			for _, ep := range obj.Endpoints {
				if ep.State == networkconnectivitypb.Destination_DestinationEndpoint_STATE_UNSPECIFIED {
					ep.State = networkconnectivitypb.Destination_DestinationEndpoint_VALID
				}
				ep.UpdateTime = timestamppb.New(now)
			}
		default:
			return nil, status.Errorf(codes.InvalidArgument, "update_mask path %q not supported", path)
		}
	}

	obj.UpdateTime = timestamppb.New(now)
	obj.Etag = computeEtag(obj)

	if err := s.storage.Update(ctx, fqn, obj); err != nil {
		return nil, err
	}

	metadata := &networkconnectivitypb.OperationMetadata{
		ApiVersion:            "v1",
		RequestedCancellation: false,
		CreateTime:            timestamppb.New(now),
		Target:                fqn,
		Verb:                  "update",
	}
	prefix := fmt.Sprintf("projects/%s/locations/%s", name.Project.ID, name.Location)
	return s.operations.StartLRO(ctx, prefix, metadata, func() (proto.Message, error) {
		metadata.EndTime = timestamppb.Now()
		return obj, nil
	})
}

func (s *destinationsServer) ListDestinations(ctx context.Context, req *networkconnectivitypb.ListDestinationsRequest) (*networkconnectivitypb.ListDestinationsResponse, error) {
	tokens := strings.Split(req.GetParent(), "/")
	if len(tokens) != 6 || tokens[0] != "projects" || tokens[2] != "locations" || tokens[4] != "multicloudDataTransferConfigs" {
		return nil, status.Errorf(codes.InvalidArgument, "parent %q is not valid", req.GetParent())
	}
	project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
	if err != nil {
		return nil, err
	}

	prefix := fmt.Sprintf("projects/%s/locations/%s/multicloudDataTransferConfigs/%s/destinations/", project.ID, tokens[3], tokens[5])
	var items []*networkconnectivitypb.Destination
	if err := s.storage.List(ctx, (&networkconnectivitypb.Destination{}).ProtoReflect().Descriptor(), storage.ListOptions{Prefix: prefix}, func(msg proto.Message) error {
		items = append(items, msg.(*networkconnectivitypb.Destination))
		return nil
	}); err != nil {
		return nil, err
	}

	return &networkconnectivitypb.ListDestinationsResponse{
		Destinations: items,
	}, nil
}

// GetProjectsLocationsMulticloudDataTransferConfigsDestination implements pb.ProjectsLocationsMulticloudDataTransferConfigsDestinationsServerServer.
func (s *destinationsServer) GetProjectsLocationsMulticloudDataTransferConfigsDestination(ctx context.Context, req *pb.GetProjectsLocationsMulticloudDataTransferConfigsDestinationRequest) (*pb.Destination, error) {
	dest, err := s.GetDestination(ctx, &networkconnectivitypb.GetDestinationRequest{
		Name: req.GetName(),
	})
	if err != nil {
		return nil, err
	}
	res := &pb.Destination{}
	if err := protoConvert(dest, res); err != nil {
		return nil, err
	}
	return res, nil
}

// CreateProjectsLocationsMulticloudDataTransferConfigsDestination implements pb.ProjectsLocationsMulticloudDataTransferConfigsDestinationsServerServer.
func (s *destinationsServer) CreateProjectsLocationsMulticloudDataTransferConfigsDestination(ctx context.Context, req *pb.CreateProjectsLocationsMulticloudDataTransferConfigsDestinationRequest) (*longrunning.Operation, error) {
	reqProto := &networkconnectivitypb.CreateDestinationRequest{
		Parent:        req.GetParent(),
		DestinationId: req.GetDestinationId(),
	}
	if req.GetProjectsLocationsMulticloudDataTransferConfigsDestination() != nil {
		dest := &networkconnectivitypb.Destination{}
		if err := protoConvert(req.GetProjectsLocationsMulticloudDataTransferConfigsDestination(), dest); err != nil {
			return nil, err
		}
		reqProto.Destination = dest
	}
	op, err := s.CreateDestination(ctx, reqProto)
	if err != nil {
		return nil, err
	}
	resOp := &longrunning.Operation{}
	if err := protoConvert(op, resOp); err != nil {
		return nil, err
	}
	return resOp, nil
}

// DeleteProjectsLocationsMulticloudDataTransferConfigsDestination implements pb.ProjectsLocationsMulticloudDataTransferConfigsDestinationsServerServer.
func (s *destinationsServer) DeleteProjectsLocationsMulticloudDataTransferConfigsDestination(ctx context.Context, req *pb.DeleteProjectsLocationsMulticloudDataTransferConfigsDestinationRequest) (*longrunning.Operation, error) {
	op, err := s.DeleteDestination(ctx, &networkconnectivitypb.DeleteDestinationRequest{
		Name: req.GetName(),
	})
	if err != nil {
		return nil, err
	}
	resOp := &longrunning.Operation{}
	if err := protoConvert(op, resOp); err != nil {
		return nil, err
	}
	return resOp, nil
}

// ListProjectsLocationsMulticloudDataTransferConfigsDestinations implements pb.ProjectsLocationsMulticloudDataTransferConfigsDestinationsServerServer.
func (s *destinationsServer) ListProjectsLocationsMulticloudDataTransferConfigsDestinations(ctx context.Context, req *pb.ListProjectsLocationsMulticloudDataTransferConfigsDestinationsRequest) (*pb.ListDestinationsResponse, error) {
	resp, err := s.ListDestinations(ctx, &networkconnectivitypb.ListDestinationsRequest{
		Parent: req.GetParent(),
	})
	if err != nil {
		return nil, err
	}
	res := &pb.ListDestinationsResponse{}
	if err := protoConvert(resp, res); err != nil {
		return nil, err
	}
	return res, nil
}

// PatchProjectsLocationsMulticloudDataTransferConfigsDestination implements pb.ProjectsLocationsMulticloudDataTransferConfigsDestinationsServerServer.
func (s *destinationsServer) PatchProjectsLocationsMulticloudDataTransferConfigsDestination(ctx context.Context, req *pb.PatchProjectsLocationsMulticloudDataTransferConfigsDestinationRequest) (*longrunning.Operation, error) {
	reqProto := &networkconnectivitypb.UpdateDestinationRequest{}
	if mask := req.GetUpdateMask(); mask != "" {
		reqProto.UpdateMask = &fieldmaskpb.FieldMask{Paths: strings.Split(mask, ",")}
	}
	if req.GetProjectsLocationsMulticloudDataTransferConfigsDestination() != nil {
		dest := &networkconnectivitypb.Destination{}
		if err := protoConvert(req.GetProjectsLocationsMulticloudDataTransferConfigsDestination(), dest); err != nil {
			return nil, err
		}
		reqProto.Destination = dest
	}
	op, err := s.UpdateDestination(ctx, reqProto)
	if err != nil {
		return nil, err
	}
	resOp := &longrunning.Operation{}
	if err := protoConvert(op, resOp); err != nil {
		return nil, err
	}
	return resOp, nil
}
