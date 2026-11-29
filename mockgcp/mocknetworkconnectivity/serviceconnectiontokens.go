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
// proto.service: google.cloud.networkconnectivity.v1.CrossNetworkAutomationService
// proto.message: google.cloud.networkconnectivity.v1.ServiceConnectionToken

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
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/generated/mockgcp/cloud/networkconnectivity/v1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
)

type serviceConnectionTokensServer struct {
	*MockService
	pb.UnimplementedProjectsLocationsServiceConnectionTokensServerServer
	networkconnectivitypb.UnimplementedCrossNetworkAutomationServiceServer
}

// protoConvert converts between equivalent protobuf messages from different packages using protojson.
func protoConvert(src proto.Message, dst proto.Message) error {
	b, err := protojson.Marshal(src)
	if err != nil {
		return fmt.Errorf("marshalling proto: %w", err)
	}
	if err := protojson.Unmarshal(b, dst); err != nil {
		return fmt.Errorf("unmarshalling proto: %w", err)
	}
	return nil
}

// GetServiceConnectionToken implements networkconnectivitypb.CrossNetworkAutomationServiceServer.
func (r *serviceConnectionTokensServer) GetServiceConnectionToken(ctx context.Context, req *networkconnectivitypb.GetServiceConnectionTokenRequest) (*networkconnectivitypb.ServiceConnectionToken, error) {
	name, err := r.parseServiceConnectionTokenName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &networkconnectivitypb.ServiceConnectionToken{}
	if err := r.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	return obj, nil
}

// CreateServiceConnectionToken implements networkconnectivitypb.CrossNetworkAutomationServiceServer.
func (r *serviceConnectionTokensServer) CreateServiceConnectionToken(ctx context.Context, req *networkconnectivitypb.CreateServiceConnectionTokenRequest) (*longrunningpb.Operation, error) {
	reqName := fmt.Sprintf("%s/serviceConnectionTokens/%s", req.GetParent(), req.GetServiceConnectionTokenId())
	name, err := r.parseServiceConnectionTokenName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	now := time.Now()

	obj := proto.Clone(req.GetServiceConnectionToken()).(*networkconnectivitypb.ServiceConnectionToken)
	obj.Name = fqn
	obj.CreateTime = timestamppb.New(now)
	obj.UpdateTime = timestamppb.New(now)
	obj.ExpireTime = timestamppb.New(now.Add(48 * time.Hour))

	etag := computeEtag(obj)
	obj.Etag = &etag

	if err := r.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	metadata := &networkconnectivitypb.OperationMetadata{
		ApiVersion: "v1",
		CreateTime: timestamppb.New(now),
		Target:     fqn,
		Verb:       "create",
	}
	prefix := fmt.Sprintf("projects/%s/locations/%s", name.Project.ID, name.Location)
	return r.operations.StartLRO(ctx, prefix, metadata, func() (proto.Message, error) {
		metadata.EndTime = timestamppb.Now()
		lroObj := proto.Clone(obj).(*networkconnectivitypb.ServiceConnectionToken)
		lroObj.Labels = nil
		return lroObj, nil
	})
}

// DeleteServiceConnectionToken implements networkconnectivitypb.CrossNetworkAutomationServiceServer.
func (r *serviceConnectionTokensServer) DeleteServiceConnectionToken(ctx context.Context, req *networkconnectivitypb.DeleteServiceConnectionTokenRequest) (*longrunningpb.Operation, error) {
	name, err := r.parseServiceConnectionTokenName(req.GetName())
	if err != nil {
		return nil, err
	}
	fqn := name.String()

	now := time.Now()

	oldObj := &networkconnectivitypb.ServiceConnectionToken{}
	if err := r.storage.Delete(ctx, fqn, oldObj); err != nil {
		return nil, err
	}

	metadata := &networkconnectivitypb.OperationMetadata{
		ApiVersion: "v1",
		CreateTime: timestamppb.New(now),
		Target:     fqn,
		Verb:       "delete",
	}
	prefix := fmt.Sprintf("projects/%s/locations/%s", name.Project.ID, name.Location)
	return r.operations.StartLRO(ctx, prefix, metadata, func() (proto.Message, error) {
		metadata.EndTime = timestamppb.Now()
		return &emptypb.Empty{}, nil
	})
}

// ListServiceConnectionTokens implements networkconnectivitypb.CrossNetworkAutomationServiceServer.
func (r *serviceConnectionTokensServer) ListServiceConnectionTokens(ctx context.Context, req *networkconnectivitypb.ListServiceConnectionTokensRequest) (*networkconnectivitypb.ListServiceConnectionTokensResponse, error) {
	tokens := strings.Split(req.GetParent(), "/")
	if len(tokens) != 4 || tokens[0] != "projects" || tokens[2] != "locations" {
		return nil, status.Errorf(codes.InvalidArgument, "parent %q is not valid", req.GetParent())
	}
	project, err := r.Projects.GetProjectByIDOrNumber(tokens[1])
	if err != nil {
		return nil, err
	}

	prefix := fmt.Sprintf("projects/%s/locations/%s/serviceConnectionTokens/", project.ID, tokens[3])
	var items []*networkconnectivitypb.ServiceConnectionToken
	if err := r.storage.List(ctx, (&networkconnectivitypb.ServiceConnectionToken{}).ProtoReflect().Descriptor(), storage.ListOptions{Prefix: prefix}, func(msg proto.Message) error {
		items = append(items, msg.(*networkconnectivitypb.ServiceConnectionToken))
		return nil
	}); err != nil {
		return nil, err
	}

	return &networkconnectivitypb.ListServiceConnectionTokensResponse{
		ServiceConnectionTokens: items,
	}, nil
}

// GetProjectsLocationsServiceConnectionToken implements pb.ProjectsLocationsServiceConnectionTokensServerServer.
func (r *serviceConnectionTokensServer) GetProjectsLocationsServiceConnectionToken(ctx context.Context, req *pb.GetProjectsLocationsServiceConnectionTokenRequest) (*pb.ServiceConnectionToken, error) {
	token, err := r.GetServiceConnectionToken(ctx, &networkconnectivitypb.GetServiceConnectionTokenRequest{
		Name: req.GetName(),
	})
	if err != nil {
		return nil, err
	}
	res := &pb.ServiceConnectionToken{}
	if err := protoConvert(token, res); err != nil {
		return nil, err
	}
	return res, nil
}

// CreateProjectsLocationsServiceConnectionToken implements pb.ProjectsLocationsServiceConnectionTokensServerServer.
func (r *serviceConnectionTokensServer) CreateProjectsLocationsServiceConnectionToken(ctx context.Context, req *pb.CreateProjectsLocationsServiceConnectionTokenRequest) (*longrunning.Operation, error) {
	reqProto := &networkconnectivitypb.CreateServiceConnectionTokenRequest{
		Parent:                   req.GetParent(),
		ServiceConnectionTokenId: req.GetServiceConnectionTokenId(),
	}
	if req.GetProjectsLocationsServiceConnectionToken() != nil {
		token := &networkconnectivitypb.ServiceConnectionToken{}
		if err := protoConvert(req.GetProjectsLocationsServiceConnectionToken(), token); err != nil {
			return nil, err
		}
		reqProto.ServiceConnectionToken = token
	}
	return r.CreateServiceConnectionToken(ctx, reqProto)
}

// DeleteProjectsLocationsServiceConnectionToken implements pb.ProjectsLocationsServiceConnectionTokensServerServer.
func (r *serviceConnectionTokensServer) DeleteProjectsLocationsServiceConnectionToken(ctx context.Context, req *pb.DeleteProjectsLocationsServiceConnectionTokenRequest) (*longrunning.Operation, error) {
	return r.DeleteServiceConnectionToken(ctx, &networkconnectivitypb.DeleteServiceConnectionTokenRequest{
		Name: req.GetName(),
	})
}

// ListProjectsLocationsServiceConnectionTokens implements pb.ProjectsLocationsServiceConnectionTokensServerServer.
func (r *serviceConnectionTokensServer) ListProjectsLocationsServiceConnectionTokens(ctx context.Context, req *pb.ListProjectsLocationsServiceConnectionTokensRequest) (*pb.ListServiceConnectionTokensResponse, error) {
	resp, err := r.ListServiceConnectionTokens(ctx, &networkconnectivitypb.ListServiceConnectionTokensRequest{
		Parent: req.GetParent(),
	})
	if err != nil {
		return nil, err
	}
	res := &pb.ListServiceConnectionTokensResponse{}
	if err := protoConvert(resp, res); err != nil {
		return nil, err
	}
	return res, nil
}
