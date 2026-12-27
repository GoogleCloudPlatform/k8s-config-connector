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
// proto.service: google.cloud.vmwareengine.v1.VmwareEngine
// proto.message: google.cloud.vmwareengine.v1.Subnet

package mockvmwareengine

import (
	"context"
	"fmt"
	"strings"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	timestamppb "google.golang.org/protobuf/types/known/timestamppb"

	pb "cloud.google.com/go/vmwareengine/apiv1/vmwareenginepb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
	longrunningpb "google.golang.org/genproto/googleapis/longrunning"
)

type subnetName struct {
	Project        *projects.ProjectData
	Location       string
	PrivateCloudID string
	SubnetID       string
}

func (n *subnetName) String() string {
	return fmt.Sprintf("projects/%s/locations/%s/privateClouds/%s/subnets/%s", n.Project.ID, n.Location, n.PrivateCloudID, n.SubnetID)
}

func (s *MockService) parseSubnetName(name string) (*subnetName, error) {
	tokens := strings.Split(name, "/")

	if len(tokens) == 8 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "privateClouds" && tokens[6] == "subnets" {
		project, err := s.Projects.GetProjectByID(tokens[1])
		if err != nil {
			return nil, err
		}

		return &subnetName{
			Project:        project,
			Location:       tokens[3],
			PrivateCloudID: tokens[5],
			SubnetID:       tokens[7],
		}, nil
	}

	return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
}

func (s *VMwareEngineV1) GetSubnet(ctx context.Context, req *pb.GetSubnetRequest) (*pb.Subnet, error) {
	name, err := s.parseSubnetName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.Subnet{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource %q was not found", fqn)
		}
		return nil, err
	}

	return obj, nil
}

func (s *VMwareEngineV1) ListSubnets(ctx context.Context, req *pb.ListSubnetsRequest) (*pb.ListSubnetsResponse, error) {
	parent := req.GetParent()
	tokens := strings.Split(parent, "/")
	if len(tokens) != 6 || tokens[0] != "projects" || tokens[2] != "locations" || tokens[4] != "privateClouds" {
		return nil, status.Errorf(codes.InvalidArgument, "parent %q is not valid", parent)
	}

	response := &pb.ListSubnetsResponse{}
	findPrefix := parent + "/subnets/"

	var keys []string
	subnetKind := (&pb.Subnet{}).ProtoReflect().Descriptor()
	if err := s.storage.List(ctx, subnetKind, storage.ListOptions{
		Prefix: findPrefix,
	}, func(obj proto.Message) error {
		item := obj.(*pb.Subnet)
		keys = append(keys, item.GetName())
		return nil
	}); err != nil {
		return nil, err
	}

	for _, k := range keys {
		item := &pb.Subnet{}
		if err := s.storage.Get(ctx, k, item); err != nil {
			return nil, err
		}
		response.Subnets = append(response.Subnets, item)
	}

	return response, nil
}

func (s *VMwareEngineV1) UpdateSubnet(ctx context.Context, req *pb.UpdateSubnetRequest) (*longrunningpb.Operation, error) {
	reqObj := req.GetSubnet()
	if reqObj == nil {
		return nil, status.Errorf(codes.InvalidArgument, "subnet is required")
	}

	name, err := s.parseSubnetName(reqObj.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	now := time.Now()

	obj := &pb.Subnet{}
	exists := true
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			exists = false
			obj = &pb.Subnet{
				Name:   fqn,
				Type:   "userDefined",
				State:  pb.Subnet_ACTIVE,
				VlanId: 1001,
			}
		} else {
			return nil, err
		}
	}

	paths := req.GetUpdateMask().GetPaths()
	if len(paths) == 0 {
		if reqObj.GetIpCidrRange() != "" {
			obj.IpCidrRange = reqObj.GetIpCidrRange()
		}
		if reqObj.GetGatewayIp() != "" {
			obj.GatewayIp = reqObj.GetGatewayIp()
		}
	} else {
		for _, path := range paths {
			switch path {
			case "ip_cidr_range", "ipCidrRange":
				obj.IpCidrRange = reqObj.GetIpCidrRange()
			case "gateway_ip", "gatewayIp":
				obj.GatewayIp = reqObj.GetGatewayIp()
			default:
				return nil, status.Errorf(codes.InvalidArgument, "update_mask path %q not valid", path)
			}
		}
	}

	// Always ensure state is ACTIVE for user-defined subnet
	obj.State = pb.Subnet_ACTIVE
	if obj.Type == "" {
		obj.Type = "userDefined"
	}
	if obj.VlanId == 0 {
		obj.VlanId = 1001
	}

	if exists {
		if err := s.storage.Update(ctx, fqn, obj); err != nil {
			return nil, err
		}
	} else {
		if err := s.storage.Create(ctx, fqn, obj); err != nil {
			return nil, err
		}
	}

	prefix := fmt.Sprintf("projects/%s/locations/%s", name.Project.ID, name.Location)
	metadata := &pb.OperationMetadata{
		ApiVersion: "v1",
		CreateTime: timestamppb.New(now),
		Target:     fqn,
		Verb:       "update",
	}

	// Per GCP VMware Engine Subnet documentation:
	// "This API is synchronous and always returns a successful google.longrunning.Operation (LRO).
	// The returned LRO will only have done and response fields."
	return s.operations.StartLROWithDone(ctx, prefix, metadata, func() (proto.Message, error) {
		metadata.EndTime = timestamppb.New(now)
		return obj, nil
	})
}
