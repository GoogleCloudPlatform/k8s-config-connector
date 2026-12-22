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

package mocknetworkservices

import (
	"context"
	"fmt"
	"strings"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"

	pb "cloud.google.com/go/networkservices/apiv1/networkservicespb"
	longrunningpb "google.golang.org/genproto/googleapis/longrunning"
)

func (s *NetworkServicesServer) GetEndpointPolicy(ctx context.Context, req *pb.GetEndpointPolicyRequest) (*pb.EndpointPolicy, error) {
	name, err := s.parseEndpointPolicyName(req.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.EndpointPolicy{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	return obj, nil
}

func (s *NetworkServicesServer) ListEndpointPolicies(ctx context.Context, req *pb.ListEndpointPoliciesRequest) (*pb.ListEndpointPoliciesResponse, error) {
	response := &pb.ListEndpointPoliciesResponse{}

	prefixName, err := s.parseEndpointPolicyName(req.Parent + "/endpointPolicies/placeholder-name")
	if err != nil {
		return nil, err
	}
	prefix := strings.TrimSuffix(prefixName.String(), "placeholder-name")

	findKind := (&pb.EndpointPolicy{}).ProtoReflect().Descriptor()
	if err := s.storage.List(ctx, findKind, storage.ListOptions{
		Prefix: prefix,
	}, func(obj proto.Message) error {
		endpointPolicy := obj.(*pb.EndpointPolicy)
		response.EndpointPolicies = append(response.EndpointPolicies, endpointPolicy)
		return nil
	}); err != nil {
		return nil, err
	}

	return response, nil
}

func (s *NetworkServicesServer) CreateEndpointPolicy(ctx context.Context, req *pb.CreateEndpointPolicyRequest) (*longrunningpb.Operation, error) {
	reqName := req.Parent + "/endpointPolicies/" + req.EndpointPolicyId
	name, err := s.parseEndpointPolicyName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	now := time.Now()

	obj := proto.CloneOf(req.EndpointPolicy)
	obj.Name = fqn
	obj.CreateTime = timestamppb.New(now)
	obj.UpdateTime = timestamppb.New(now)

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	lroPrefix := fmt.Sprintf("projects/%s/locations/%s", name.Project.ID, name.Location)
	apiVersion := getAPIVersion(ctx)
	lroMetadata := &pb.OperationMetadata{
		CreateTime:            timestamppb.New(now),
		Target:                name.String(),
		Verb:                  "create",
		ApiVersion:            apiVersion,
		RequestedCancellation: false,
	}
	return s.operations.StartLRO(ctx, lroPrefix, lroMetadata, func() (proto.Message, error) {
		lroMetadata.EndTime = timestamppb.New(time.Now())
		return proto.CloneOf(obj), nil
	})
}

func (s *NetworkServicesServer) UpdateEndpointPolicy(ctx context.Context, req *pb.UpdateEndpointPolicyRequest) (*longrunningpb.Operation, error) {
	reqName := req.GetEndpointPolicy().GetName()

	name, err := s.parseEndpointPolicyName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	obj := &pb.EndpointPolicy{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	now := time.Now()
	paths := req.GetUpdateMask().GetPaths()
	if len(paths) == 0 {
		req.EndpointPolicy.CreateTime = obj.CreateTime
		req.EndpointPolicy.UpdateTime = timestamppb.New(now)
		req.EndpointPolicy.Name = fqn
		obj = proto.CloneOf(req.EndpointPolicy)
	} else {
		for _, path := range paths {
			topLevel := strings.Split(path, ".")[0]
			switch topLevel {
			case "name", "create_time", "createTime", "update_time", "updateTime":
				// ignore
			case "description":
				obj.Description = req.GetEndpointPolicy().GetDescription()
			case "labels":
				obj.Labels = req.GetEndpointPolicy().GetLabels()
			case "type":
				obj.Type = req.GetEndpointPolicy().GetType()
			case "trafficPortSelector", "traffic_port_selector":
				obj.TrafficPortSelector = req.GetEndpointPolicy().GetTrafficPortSelector()
			case "endpointMatcher", "endpoint_matcher":
				obj.EndpointMatcher = req.GetEndpointPolicy().GetEndpointMatcher()
			case "authorizationPolicy", "authorization_policy":
				obj.AuthorizationPolicy = req.GetEndpointPolicy().GetAuthorizationPolicy()
			case "serverTlsPolicy", "server_tls_policy":
				obj.ServerTlsPolicy = req.GetEndpointPolicy().GetServerTlsPolicy()
			case "clientTlsPolicy", "client_tls_policy":
				obj.ClientTlsPolicy = req.GetEndpointPolicy().GetClientTlsPolicy()
			default:
				return nil, status.Errorf(codes.InvalidArgument, "field %q is not yet handled in mock", path)
			}
		}
		obj.UpdateTime = timestamppb.New(now)
	}

	if err := s.storage.Update(ctx, fqn, obj); err != nil {
		return nil, err
	}

	lroPrefix := fmt.Sprintf("projects/%s/locations/%s", name.Project.ID, name.Location)
	apiVersion := getAPIVersion(ctx)
	lroMetadata := &pb.OperationMetadata{
		CreateTime:            timestamppb.New(now),
		Target:                name.String(),
		Verb:                  "update",
		ApiVersion:            apiVersion,
		RequestedCancellation: false,
	}
	return s.operations.StartLRO(ctx, lroPrefix, lroMetadata, func() (proto.Message, error) {
		lroMetadata.EndTime = timestamppb.New(time.Now())
		return proto.CloneOf(obj), nil
	})
}

func (s *NetworkServicesServer) DeleteEndpointPolicy(ctx context.Context, req *pb.DeleteEndpointPolicyRequest) (*longrunningpb.Operation, error) {
	name, err := s.parseEndpointPolicyName(req.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	deleted := &pb.EndpointPolicy{}
	if err := s.storage.Delete(ctx, fqn, deleted); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	now := time.Now()
	apiVersion := getAPIVersion(ctx)
	lroMetadata := &pb.OperationMetadata{
		CreateTime:            timestamppb.New(now),
		Target:                name.String(),
		Verb:                  "delete",
		ApiVersion:            apiVersion,
		RequestedCancellation: false,
	}
	lroPrefix := fmt.Sprintf("projects/%s/locations/%s", name.Project.ID, name.Location)
	return s.operations.StartLRO(ctx, lroPrefix, lroMetadata, func() (proto.Message, error) {
		lroMetadata.EndTime = timestamppb.New(time.Now())
		return &emptypb.Empty{}, nil
	})
}

type endpointPolicyName struct {
	Project            *projects.ProjectData
	Location           string
	EndpointPolicyName string
}

func (n *endpointPolicyName) String() string {
	return "projects/" + n.Project.ID + "/locations/" + n.Location + "/endpointPolicies/" + n.EndpointPolicyName
}

func (s *NetworkServicesServer) parseEndpointPolicyName(name string) (*endpointPolicyName, error) {
	tokens := strings.Split(name, "/")

	if len(tokens) == 6 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "endpointPolicies" {
		project, err := s.Projects.GetProjectByID(tokens[1])
		if err != nil {
			return nil, err
		}

		name := &endpointPolicyName{
			Project:            project,
			Location:           tokens[3],
			EndpointPolicyName: tokens[5],
		}

		return name, nil
	} else {
		return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
	}
}
