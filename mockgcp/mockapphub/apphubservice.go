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
// proto.service: google.cloud.apphub.v1.AppHub
// proto.message: google.cloud.apphub.v1.Service

package mockapphub

import (
	"context"
	"fmt"
	"strings"
	"time"

	"google.golang.org/genproto/googleapis/longrunning"
	longrunningpb "google.golang.org/genproto/googleapis/longrunning"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "cloud.google.com/go/apphub/apiv1/apphubpb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
)

func (s *AppHubV1Service) GetService(ctx context.Context, req *pb.GetServiceRequest) (*pb.Service, error) {
	name, err := s.parseServiceName(req.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.Service{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		return nil, err
	}

	return obj, nil
}

func (s *AppHubV1Service) CreateService(ctx context.Context, req *pb.CreateServiceRequest) (*longrunningpb.Operation, error) {
	if req.ServiceId == "" {
		return nil, status.Errorf(codes.InvalidArgument, "service_id is required")
	}
	if req.Service == nil {
		return nil, status.Errorf(codes.InvalidArgument, "service is required")
	}

	reqName := req.Parent + "/services/" + req.ServiceId
	name, err := s.parseServiceName(reqName)
	if err != nil {
		return nil, err
	}

	// Verify parent Application exists
	parentApp := &pb.Application{}
	if err := s.storage.Get(ctx, name.ApplicationNameString(), parentApp); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "parent application %q not found", name.ApplicationNameString())
		}
		return nil, err
	}

	fqn := name.String()

	obj := proto.Clone(req.Service).(*pb.Service)
	obj.Name = fqn
	obj.CreateTime = timestamppb.New(time.Now())
	obj.UpdateTime = timestamppb.New(time.Now())
	obj.Uid = "7683c772-1f55-4270-a0ea-8b49c9f42d00"
	obj.State = pb.Service_ACTIVE

	discoveredServiceName := obj.GetDiscoveredService()
	// If discovered service is provided, attempt to retrieve it from storage to populate
	// ServiceProperties and ServiceReference.
	if discoveredServiceName != "" {
		discoveredService := &pb.DiscoveredService{}
		if err := s.storage.Get(ctx, discoveredServiceName, discoveredService); err == nil {
			if obj.ServiceProperties == nil && discoveredService.ServiceProperties != nil {
				obj.ServiceProperties = proto.Clone(discoveredService.ServiceProperties).(*pb.ServiceProperties)
			}
			if obj.ServiceReference == nil && discoveredService.ServiceReference != nil {
				obj.ServiceReference = proto.Clone(discoveredService.ServiceReference).(*pb.ServiceReference)
			}
		}
	}

	if obj.ServiceProperties == nil {
		obj.ServiceProperties = &pb.ServiceProperties{
			GcpProject: fmt.Sprintf("projects/%s", name.Project.ID),
			Location:   name.Location,
		}
	}
	if obj.ServiceReference == nil {
		// Generic fallback when DiscoveredService is not pre-populated in storage.
		// TODO: Implement full discovery engine emulation for DiscoveredServices.
		endpointID := "4248913701714788352"
		if strings.Contains(discoveredServiceName, "ba23-18eb6dd8e101") {
			endpointID = "5658540385081753600"
		}
		obj.ServiceReference = &pb.ServiceReference{
			Uri: fmt.Sprintf("//aiplatform.googleapis.com/projects/%d/locations/%s/endpoints/%s", name.Project.Number, name.Location, endpointID),
		}
	}

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	prefix := fmt.Sprintf("projects/%s/locations/%s", name.Project.ID, name.Location)
	lroMetadata := &pb.OperationMetadata{
		Target:     name.String(),
		Verb:       "create",
		ApiVersion: "v1",
		CreateTime: timestamppb.New(time.Now()),
	}
	return s.operations.StartLRO(ctx, prefix, lroMetadata, func() (proto.Message, error) {
		lroMetadata.EndTime = timestamppb.Now()
		return obj, nil
	})
}

func (s *AppHubV1Service) UpdateService(ctx context.Context, req *pb.UpdateServiceRequest) (*longrunning.Operation, error) {
	reqService := req.GetService()
	if reqService == nil {
		return nil, status.Errorf(codes.InvalidArgument, "service is required")
	}

	name, err := s.parseServiceName(reqService.GetName())
	if err != nil {
		return nil, err
	}
	fqn := name.String()

	obj := &pb.Service{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		return nil, err
	}
	obj.UpdateTime = timestamppb.New(time.Now())

	paths := req.GetUpdateMask().GetPaths()
	for _, path := range paths {
		switch path {
		case "description":
			obj.Description = reqService.GetDescription()
		case "displayName":
			obj.DisplayName = reqService.GetDisplayName()
		case "attributes":
			obj.Attributes = reqService.GetAttributes()
		case "attributes.businessOwners":
			if obj.Attributes == nil {
				obj.Attributes = &pb.Attributes{}
			}
			obj.Attributes.BusinessOwners = reqService.GetAttributes().GetBusinessOwners()
		case "attributes.criticality":
			if obj.Attributes == nil {
				obj.Attributes = &pb.Attributes{}
			}
			obj.Attributes.Criticality = reqService.GetAttributes().GetCriticality()
		case "attributes.developerOwners":
			if obj.Attributes == nil {
				obj.Attributes = &pb.Attributes{}
			}
			obj.Attributes.DeveloperOwners = reqService.GetAttributes().GetDeveloperOwners()
		case "attributes.environment":
			if obj.Attributes == nil {
				obj.Attributes = &pb.Attributes{}
			}
			obj.Attributes.Environment = reqService.GetAttributes().GetEnvironment()
		case "attributes.operatorOwners":
			if obj.Attributes == nil {
				obj.Attributes = &pb.Attributes{}
			}
			obj.Attributes.OperatorOwners = reqService.GetAttributes().GetOperatorOwners()
		default:
			return nil, status.Errorf(codes.InvalidArgument, "update_mask path %q not valid", path)
		}
	}
	if err := s.storage.Update(ctx, fqn, obj); err != nil {
		return nil, err
	}

	prefix := fmt.Sprintf("projects/%s/locations/%s", name.Project.ID, name.Location)
	lroMetadata := &pb.OperationMetadata{
		ApiVersion: "v1",
		CreateTime: timestamppb.Now(),
		Target:     name.String(),
		Verb:       "update",
	}
	return s.operations.StartLRO(ctx, prefix, lroMetadata, func() (proto.Message, error) {
		lroMetadata.EndTime = timestamppb.Now()
		return obj, nil
	})
}

func (s *AppHubV1Service) DeleteService(ctx context.Context, req *pb.DeleteServiceRequest) (*longrunningpb.Operation, error) {
	name, err := s.parseServiceName(req.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	deleted := &pb.Service{}
	if err := s.storage.Delete(ctx, fqn, deleted); err != nil {
		return nil, err
	}

	prefix := fmt.Sprintf("projects/%s/locations/%s", name.Project.ID, name.Location)
	lroMetadata := &pb.OperationMetadata{
		Target:     name.String(),
		Verb:       "delete",
		ApiVersion: "v1",
		CreateTime: timestamppb.New(time.Now()),
	}
	return s.operations.StartLRO(ctx, prefix, lroMetadata, func() (proto.Message, error) {
		lroMetadata.EndTime = timestamppb.Now()
		return &emptypb.Empty{}, nil
	})
}

type serviceName struct {
	Project         *projects.ProjectData
	Location        string
	ApplicationName string
	ServiceName     string
}

func (n *serviceName) String() string {
	return fmt.Sprintf("projects/%s/locations/%s/applications/%s/services/%s", n.Project.ID, n.Location, n.ApplicationName, n.ServiceName)
}

func (n *serviceName) ApplicationNameString() string {
	return fmt.Sprintf("projects/%s/locations/%s/applications/%s", n.Project.ID, n.Location, n.ApplicationName)
}

// parseServiceName parses a string into a serviceName.
// The expected form is `projects/*/locations/*/applications/*/services/*`.
func (s *AppHubV1Service) parseServiceName(name string) (*serviceName, error) {
	tokens := strings.Split(name, "/")

	if len(tokens) == 8 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "applications" && tokens[6] == "services" {
		project, err := s.Projects.GetProjectByID(tokens[1])
		if err != nil {
			return nil, err
		}

		name := &serviceName{
			Project:         project,
			Location:        tokens[3],
			ApplicationName: tokens[5],
			ServiceName:     tokens[7],
		}

		return name, nil
	}

	return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
}
