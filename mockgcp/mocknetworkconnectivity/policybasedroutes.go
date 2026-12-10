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
// proto.service: google.cloud.networkconnectivity.v1.PolicyBasedRoutingService
// proto.message: google.cloud.networkconnectivity.v1.PolicyBasedRoute

package mocknetworkconnectivity

import (
	"context"
	"fmt"
	"strings"
	"time"

	"cloud.google.com/go/longrunning/autogen/longrunningpb"
	networkconnectivitypb "cloud.google.com/go/networkconnectivity/apiv1/networkconnectivitypb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type policyBasedRoutesServer struct {
	*MockService
	networkconnectivitypb.UnimplementedPolicyBasedRoutingServiceServer
}

func (s *policyBasedRoutesServer) populateDefaultsForPolicyBasedRoute(obj *networkconnectivitypb.PolicyBasedRoute) {
	if obj.Kind == "" {
		obj.Kind = "networkconnectivity#policyBasedRoute"
	}
	if obj.Priority == 0 {
		obj.Priority = 1000
	}
	if obj.Filter == nil {
		obj.Filter = &networkconnectivitypb.PolicyBasedRoute_Filter{}
	}
	if obj.Filter.DestRange == "" {
		obj.Filter.DestRange = "0.0.0.0/0"
	}
	if obj.Filter.SrcRange == "" {
		obj.Filter.SrcRange = "0.0.0.0/0"
	}
	if obj.Filter.IpProtocol == "" {
		obj.Filter.IpProtocol = "ALL"
	}
}

func (s *policyBasedRoutesServer) GetPolicyBasedRoute(ctx context.Context, req *networkconnectivitypb.GetPolicyBasedRouteRequest) (*networkconnectivitypb.PolicyBasedRoute, error) {
	name, err := s.parsePolicyBasedRouteName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &networkconnectivitypb.PolicyBasedRoute{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	return obj, nil
}

func (s *policyBasedRoutesServer) CreatePolicyBasedRoute(ctx context.Context, req *networkconnectivitypb.CreatePolicyBasedRouteRequest) (*longrunningpb.Operation, error) {
	reqName := req.GetParent() + "/policyBasedRoutes/" + req.GetPolicyBasedRouteId()
	name, err := s.parsePolicyBasedRouteName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	now := time.Now()

	obj := proto.Clone(req.GetPolicyBasedRoute()).(*networkconnectivitypb.PolicyBasedRoute)
	obj.Name = fqn
	obj.CreateTime = timestamppb.New(now)
	obj.UpdateTime = timestamppb.New(now)

	s.populateDefaultsForPolicyBasedRoute(obj)

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	lroObj := proto.Clone(obj).(*networkconnectivitypb.PolicyBasedRoute)
	// Real GCP LRO response does not return labels (unlike GET / Create response)
	lroObj.Labels = nil

	prefix := fmt.Sprintf("projects/%s/locations/global", name.Project.ID)
	metadata := &networkconnectivitypb.OperationMetadata{
		CreateTime: timestamppb.New(now),
		Target:     fqn,
		Verb:       "create",
		ApiVersion: "v1",
	}
	return s.operations.StartLRO(ctx, prefix, metadata, func() (proto.Message, error) {
		metadata.EndTime = timestamppb.Now()
		return lroObj, nil
	})
}

func (s *policyBasedRoutesServer) DeletePolicyBasedRoute(ctx context.Context, req *networkconnectivitypb.DeletePolicyBasedRouteRequest) (*longrunningpb.Operation, error) {
	name, err := s.parsePolicyBasedRouteName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	now := time.Now()

	oldObj := &networkconnectivitypb.PolicyBasedRoute{}
	if err := s.storage.Delete(ctx, fqn, oldObj); err != nil {
		return nil, err
	}

	prefix := fmt.Sprintf("projects/%s/locations/global", name.Project.ID)
	metadata := &networkconnectivitypb.OperationMetadata{
		CreateTime: timestamppb.New(now),
		Target:     fqn,
		Verb:       "delete",
		ApiVersion: "v1",
	}
	return s.operations.StartLRO(ctx, prefix, metadata, func() (proto.Message, error) {
		metadata.EndTime = timestamppb.Now()
		return &emptypb.Empty{}, nil
	})
}

func (s *policyBasedRoutesServer) ListPolicyBasedRoutes(ctx context.Context, req *networkconnectivitypb.ListPolicyBasedRoutesRequest) (*networkconnectivitypb.ListPolicyBasedRoutesResponse, error) {
	tokens := strings.Split(req.GetParent(), "/")
	if len(tokens) != 4 || tokens[0] != "projects" || tokens[2] != "locations" {
		return nil, status.Errorf(codes.InvalidArgument, "parent %q is not valid", req.GetParent())
	}
	project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
	if err != nil {
		return nil, err
	}

	findPrefix := fmt.Sprintf("projects/%s/locations/%s/policyBasedRoutes/", project.ID, tokens[3])

	response := &networkconnectivitypb.ListPolicyBasedRoutesResponse{}
	kind := (&networkconnectivitypb.PolicyBasedRoute{}).ProtoReflect().Descriptor()
	if err := s.storage.List(ctx, kind, storage.ListOptions{Prefix: findPrefix}, func(obj proto.Message) error {
		cloned := proto.Clone(obj).(*networkconnectivitypb.PolicyBasedRoute)
		response.PolicyBasedRoutes = append(response.PolicyBasedRoutes, cloned)
		return nil
	}); err != nil {
		return nil, err
	}

	return response, nil
}
