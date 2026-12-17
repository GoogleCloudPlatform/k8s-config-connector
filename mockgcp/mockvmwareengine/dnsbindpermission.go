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
// proto.message: google.cloud.vmwareengine.v1.DnsBindPermission

package mockvmwareengine

import (
	"context"
	"fmt"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	pb "cloud.google.com/go/vmwareengine/apiv1/vmwareenginepb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	longrunningpb "google.golang.org/genproto/googleapis/longrunning"
)

type dnsBindPermissionName struct {
	Project  *projects.ProjectData
	Location string
}

func (n *dnsBindPermissionName) String() string {
	return fmt.Sprintf("projects/%s/locations/%s/dnsBindPermission", n.Project.ID, n.Location)
}

func (s *MockService) parseDnsBindPermissionName(name string) (*dnsBindPermissionName, error) {
	tokens := strings.Split(name, "/")

	if len(tokens) == 5 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "dnsBindPermission" {
		project, err := s.Projects.GetProjectByID(tokens[1])
		if err != nil {
			return nil, err
		}

		return &dnsBindPermissionName{
			Project:  project,
			Location: tokens[3],
		}, nil
	}

	return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
}

func (s *VMwareEngineV1) GetDnsBindPermission(ctx context.Context, req *pb.GetDnsBindPermissionRequest) (*pb.DnsBindPermission, error) {
	name, err := s.parseDnsBindPermissionName(req.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.DnsBindPermission{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			// DnsBindPermission is a singleton resource that exists by default
			obj = &pb.DnsBindPermission{
				Name: fqn,
			}
			return obj, nil
		}
		return nil, err
	}

	return obj, nil
}

func (s *VMwareEngineV1) GrantDnsBindPermission(ctx context.Context, req *pb.GrantDnsBindPermissionRequest) (*longrunningpb.Operation, error) {
	name, err := s.parseDnsBindPermissionName(req.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	exists := true
	obj := &pb.DnsBindPermission{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			exists = false
			obj = &pb.DnsBindPermission{
				Name: fqn,
			}
		} else {
			return nil, err
		}
	}

	if req.GetPrincipal() != nil {
		found := false
		for _, p := range obj.Principals {
			if proto.Equal(p, req.GetPrincipal()) {
				found = true
				break
			}
		}
		if !found {
			obj.Principals = append(obj.Principals, proto.Clone(req.GetPrincipal()).(*pb.Principal))
		}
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

	return s.operations.DoneLRO(ctx, fqn, nil, obj)
}

func (s *VMwareEngineV1) RevokeDnsBindPermission(ctx context.Context, req *pb.RevokeDnsBindPermissionRequest) (*longrunningpb.Operation, error) {
	name, err := s.parseDnsBindPermissionName(req.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	exists := true
	obj := &pb.DnsBindPermission{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			exists = false
			obj = &pb.DnsBindPermission{
				Name: fqn,
			}
		} else {
			return nil, err
		}
	}

	if req.GetPrincipal() != nil {
		var filtered []*pb.Principal
		for _, p := range obj.Principals {
			if !proto.Equal(p, req.GetPrincipal()) {
				filtered = append(filtered, p)
			}
		}
		obj.Principals = filtered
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

	return s.operations.DoneLRO(ctx, fqn, nil, obj)
}
