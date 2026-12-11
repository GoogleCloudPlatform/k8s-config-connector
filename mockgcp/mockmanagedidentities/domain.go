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

package mockmanagedidentities

import (
	"context"
	"fmt"
	"strings"
	"time"

	"google.golang.org/genproto/googleapis/longrunning"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "cloud.google.com/go/managedidentities/apiv1/managedidentitiespb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
)

type domainServer struct {
	*MockService
	pb.UnimplementedManagedIdentitiesServiceServer
}

type domainName struct {
	Project  *projects.ProjectData
	Location string
	Domain   string
}

func (n *domainName) String() string {
	return fmt.Sprintf("projects/%s/locations/%s/domains/%s", n.Project.ID, n.Location, n.Domain)
}

func (s *MockService) parseDomainName(name string) (*domainName, error) {
	tokens := strings.Split(name, "/")
	if len(tokens) == 6 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "domains" {
		project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
		if err != nil {
			return nil, err
		}
		return &domainName{
			Project:  project,
			Location: tokens[3],
			Domain:   tokens[5],
		}, nil
	}
	return nil, status.Errorf(codes.InvalidArgument, "invalid domain name %q", name)
}

func (s *domainServer) GetDomain(ctx context.Context, req *pb.GetDomainRequest) (*pb.Domain, error) {
	name, err := s.parseDomainName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.Domain{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	return proto.CloneOf(obj), nil
}

func (s *domainServer) CreateMicrosoftAdDomain(ctx context.Context, req *pb.CreateMicrosoftAdDomainRequest) (*longrunning.Operation, error) {
	reqName := fmt.Sprintf("%s/domains/%s", req.GetParent(), req.GetDomainName())
	name, err := s.parseDomainName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	now := time.Now()

	obj := proto.CloneOf(req.GetDomain())
	obj.Name = fqn
	obj.CreateTime = timestamppb.New(now)
	obj.UpdateTime = timestamppb.New(now)
	obj.State = pb.Domain_READY

	s.populateDefaultsForDomain(name, obj)

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	metadata := &pb.OpMetadata{
		CreateTime: timestamppb.New(now),
		Target:     fqn,
		Verb:       "create",
	}
	prefix := fmt.Sprintf("projects/%s/locations/%s", name.Project.ID, name.Location)
	return s.operations.StartLRO(ctx, prefix, metadata, func() (proto.Message, error) {
		metadata.EndTime = timestamppb.Now()

		retObj := proto.CloneOf(obj)
		if err := s.storage.Update(ctx, fqn, retObj); err != nil {
			return nil, err
		}
		return retObj, nil
	})
}

func (s *domainServer) populateDefaultsForDomain(name *domainName, obj *pb.Domain) {
	if obj.Admin == "" {
		obj.Admin = "setupadmin"
	}
	if obj.Fqdn == "" {
		obj.Fqdn = name.Domain
	}
	if obj.State == pb.Domain_STATE_UNSPECIFIED {
		obj.State = pb.Domain_READY
	}
}

func (s *domainServer) UpdateDomain(ctx context.Context, req *pb.UpdateDomainRequest) (*longrunning.Operation, error) {
	reqDomain := req.GetDomain()
	if reqDomain == nil {
		return nil, status.Errorf(codes.InvalidArgument, "domain is required")
	}

	name, err := s.parseDomainName(reqDomain.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.Domain{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	mask := req.GetUpdateMask()
	if mask != nil && len(mask.GetPaths()) > 0 {
		for _, path := range mask.GetPaths() {
			switch path {
			case "labels":
				obj.Labels = reqDomain.GetLabels()
			case "locations":
				obj.Locations = reqDomain.GetLocations()
			case "authorized_networks":
				obj.AuthorizedNetworks = reqDomain.GetAuthorizedNetworks()
			default:
				return nil, status.Errorf(codes.InvalidArgument, "unsupported update field: %s", path)
			}
		}
	} else {
		obj.Labels = reqDomain.GetLabels()
		obj.Locations = reqDomain.GetLocations()
		obj.AuthorizedNetworks = reqDomain.GetAuthorizedNetworks()
	}

	now := time.Now()
	obj.UpdateTime = timestamppb.New(now)

	metadata := &pb.OpMetadata{
		CreateTime: timestamppb.New(now),
		Target:     fqn,
		Verb:       "update",
	}
	prefix := fmt.Sprintf("projects/%s/locations/%s", name.Project.ID, name.Location)
	return s.operations.StartLRO(ctx, prefix, metadata, func() (proto.Message, error) {
		metadata.EndTime = timestamppb.Now()

		retObj := proto.CloneOf(obj)
		if err := s.storage.Update(ctx, fqn, retObj); err != nil {
			return nil, err
		}
		return retObj, nil
	})
}

func (s *domainServer) DeleteDomain(ctx context.Context, req *pb.DeleteDomainRequest) (*longrunning.Operation, error) {
	name, err := s.parseDomainName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.Domain{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	now := time.Now()
	metadata := &pb.OpMetadata{
		CreateTime: timestamppb.New(now),
		Target:     fqn,
		Verb:       "delete",
	}
	prefix := fmt.Sprintf("projects/%s/locations/%s", name.Project.ID, name.Location)
	return s.operations.StartLRO(ctx, prefix, metadata, func() (proto.Message, error) {
		metadata.EndTime = timestamppb.Now()
		deletedObj := &pb.Domain{}
		if err := s.storage.Delete(ctx, fqn, deletedObj); err != nil {
			return nil, err
		}
		return &emptypb.Empty{}, nil
	})
}

func (s *domainServer) ListDomains(ctx context.Context, req *pb.ListDomainsRequest) (*pb.ListDomainsResponse, error) {
	tokens := strings.Split(req.GetParent(), "/")
	if len(tokens) != 4 || tokens[0] != "projects" || tokens[2] != "locations" {
		return nil, status.Errorf(codes.InvalidArgument, "invalid parent %q", req.GetParent())
	}
	project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
	if err != nil {
		return nil, err
	}
	location := tokens[3]

	domainKind := (&pb.Domain{}).ProtoReflect().Descriptor()
	var domains []*pb.Domain
	findPrefix := fmt.Sprintf("projects/%s/locations/%s/domains/", project.ID, location)
	if err := s.storage.List(ctx, domainKind, storage.ListOptions{Prefix: findPrefix}, func(obj proto.Message) error {
		domain := obj.(*pb.Domain)
		domains = append(domains, domain)
		return nil
	}); err != nil {
		return nil, err
	}

	return &pb.ListDomainsResponse{
		Domains: domains,
	}, nil
}
