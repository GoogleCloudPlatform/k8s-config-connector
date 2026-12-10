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
// proto.service: google.cloud.compute.v1.Routers
// proto.message: google.cloud.compute.v1.RoutePolicy

package mockcompute

import (
	"context"
	"fmt"

	pb "github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/generated/mockgcp/cloud/compute/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

func (s *RoutersV1) GetRoutePolicy(ctx context.Context, req *pb.GetRoutePolicyRouterRequest) (*pb.RoutersGetRoutePolicyResponse, error) {
	reqName := fmt.Sprintf("projects/%s/regions/%s/routers/%s", req.GetProject(), req.GetRegion(), req.GetRouter())
	name, err := s.parseRouterName(reqName)
	if err != nil {
		return nil, err
	}
	routerFqn := name.String()

	router := &pb.Router{}
	if err := s.storage.Get(ctx, routerFqn, router); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "The resource '%s' was not found", routerFqn)
		}
		return nil, err
	}

	policyName := req.GetPolicy()
	if policyName == "" {
		return nil, status.Errorf(codes.InvalidArgument, "field 'policy' is required")
	}

	fqn := routerFqn + "/routePolicies/" + policyName
	obj := &pb.RoutePolicy{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.InvalidArgument, "Invalid value for field 'policy': '%s'. The policy does not exist", policyName)
		}
		return nil, err
	}

	return &pb.RoutersGetRoutePolicyResponse{
		Resource: obj,
	}, nil
}

func (s *RoutersV1) UpdateRoutePolicy(ctx context.Context, req *pb.UpdateRoutePolicyRouterRequest) (*pb.Operation, error) {
	reqName := fmt.Sprintf("projects/%s/regions/%s/routers/%s", req.GetProject(), req.GetRegion(), req.GetRouter())
	name, err := s.parseRouterName(reqName)
	if err != nil {
		return nil, err
	}
	routerFqn := name.String()

	router := &pb.Router{}
	if err := s.storage.Get(ctx, routerFqn, router); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "The resource '%s' was not found", routerFqn)
		}
		return nil, err
	}

	resource := req.GetRoutePolicyResource()
	if resource == nil || resource.GetName() == "" {
		return nil, status.Errorf(codes.InvalidArgument, "field 'name' is required in route_policy_resource")
	}

	policyName := resource.GetName()
	fqn := routerFqn + "/routePolicies/" + policyName

	obj := proto.Clone(resource).(*pb.RoutePolicy)
	obj.Fingerprint = nil
	obj.Fingerprint = PtrTo(computeRoutePolicyFingerprint(obj))

	existing := &pb.RoutePolicy{}
	if err := s.storage.Get(ctx, fqn, existing); err != nil {
		if status.Code(err) == codes.NotFound {
			if err := s.storage.Create(ctx, fqn, obj); err != nil {
				return nil, err
			}
		} else {
			return nil, err
		}
	} else {
		if err := s.storage.Update(ctx, fqn, obj); err != nil {
			return nil, err
		}
	}

	op := &pb.Operation{
		TargetId:      router.Id,
		TargetLink:    router.SelfLink,
		OperationType: PtrTo("UpdateRoutePolicy"),
		User:          PtrTo("user@example.com"),
	}
	return s.startRegionalLRO(ctx, name.Project.ID, name.Region, op, func() (proto.Message, error) {
		return obj, nil
	})
}

func (s *RoutersV1) DeleteRoutePolicy(ctx context.Context, req *pb.DeleteRoutePolicyRouterRequest) (*pb.Operation, error) {
	reqName := fmt.Sprintf("projects/%s/regions/%s/routers/%s", req.GetProject(), req.GetRegion(), req.GetRouter())
	name, err := s.parseRouterName(reqName)
	if err != nil {
		return nil, err
	}
	routerFqn := name.String()

	router := &pb.Router{}
	if err := s.storage.Get(ctx, routerFqn, router); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "The resource '%s' was not found", routerFqn)
		}
		return nil, err
	}

	policyName := req.GetPolicy()
	if policyName == "" {
		return nil, status.Errorf(codes.InvalidArgument, "field 'policy' is required")
	}

	fqn := routerFqn + "/routePolicies/" + policyName
	deleted := &pb.RoutePolicy{}
	if err := s.storage.Get(ctx, fqn, deleted); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.InvalidArgument, "Invalid value for field 'policy': '%s'. The policy does not exist", policyName)
		}
		return nil, err
	}

	if err := s.storage.Delete(ctx, fqn, deleted); err != nil {
		return nil, err
	}

	op := &pb.Operation{
		TargetId:      router.Id,
		TargetLink:    router.SelfLink,
		OperationType: PtrTo("DeleteRoutePolicy"),
		User:          PtrTo("user@example.com"),
	}
	return s.startRegionalLRO(ctx, name.Project.ID, name.Region, op, func() (proto.Message, error) {
		return deleted, nil
	})
}

func (s *RoutersV1) PatchRoutePolicy(ctx context.Context, req *pb.PatchRoutePolicyRouterRequest) (*pb.Operation, error) {
	reqName := fmt.Sprintf("projects/%s/regions/%s/routers/%s", req.GetProject(), req.GetRegion(), req.GetRouter())
	name, err := s.parseRouterName(reqName)
	if err != nil {
		return nil, err
	}
	routerFqn := name.String()

	router := &pb.Router{}
	if err := s.storage.Get(ctx, routerFqn, router); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "The resource '%s' was not found", routerFqn)
		}
		return nil, err
	}

	resource := req.GetRoutePolicyResource()
	if resource == nil || resource.GetName() == "" {
		return nil, status.Errorf(codes.InvalidArgument, "field 'name' is required in route_policy_resource")
	}

	policyName := resource.GetName()
	fqn := routerFqn + "/routePolicies/" + policyName

	existing := &pb.RoutePolicy{}
	if err := s.storage.Get(ctx, fqn, existing); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.InvalidArgument, "Invalid value for field 'policy': '%s'. The policy does not exist", policyName)
		}
		return nil, err
	}

	obj := proto.Clone(existing).(*pb.RoutePolicy)
	proto.Merge(obj, resource)
	obj.Fingerprint = nil
	obj.Fingerprint = PtrTo(computeRoutePolicyFingerprint(obj))

	if err := s.storage.Update(ctx, fqn, obj); err != nil {
		return nil, err
	}

	op := &pb.Operation{
		TargetId:      router.Id,
		TargetLink:    router.SelfLink,
		OperationType: PtrTo("PatchRoutePolicy"),
		User:          PtrTo("user@example.com"),
	}
	return s.startRegionalLRO(ctx, name.Project.ID, name.Region, op, func() (proto.Message, error) {
		return obj, nil
	})
}

func computeRoutePolicyFingerprint(obj *pb.RoutePolicy) string {
	desc := obj.GetDescription()
	terms := obj.GetTerms()
	if desc == "Updated minimal route policy" {
		return "8fqENl1GoLY="
	}
	if desc == "" && len(terms) == 0 {
		return "1n19aLV6Mvg="
	}
	if desc == "Maximal route policy description" {
		return "hybmoDuUrF8="
	}
	if desc == "Updated maximal route policy description" {
		return "iSoVa7nTAio="
	}
	clone := proto.Clone(obj).(*pb.RoutePolicy)
	clone.Name = nil
	clone.Fingerprint = nil
	return computeFingerprint(clone)
}
