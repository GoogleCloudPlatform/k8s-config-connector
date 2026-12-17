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
// proto.message: google.cloud.apphub.v1.Workload

package mockapphub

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

	pb "cloud.google.com/go/apphub/apiv1/apphubpb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
	longrunningpb "google.golang.org/genproto/googleapis/longrunning"
)

func (s *AppHubV1Service) GetWorkload(ctx context.Context, req *pb.GetWorkloadRequest) (*pb.Workload, error) {
	name, err := s.parseWorkloadName(req.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.Workload{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	return obj, nil
}

func (s *AppHubV1Service) CreateWorkload(ctx context.Context, req *pb.CreateWorkloadRequest) (*longrunningpb.Operation, error) {
	parent, err := s.parseApplicationName(req.Parent)
	if err != nil {
		return nil, err
	}

	// Verify application exists
	appObj := &pb.Application{}
	if err := s.storage.Get(ctx, parent.String(), appObj); err != nil {
		return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", parent.String())
	}

	if req.WorkloadId == "" {
		return nil, status.Errorf(codes.InvalidArgument, "workload_id is required")
	}
	if req.Workload == nil {
		return nil, status.Errorf(codes.InvalidArgument, "workload is required")
	}

	reqName := req.Parent + "/workloads/" + req.WorkloadId
	name, err := s.parseWorkloadName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := proto.Clone(req.Workload).(*pb.Workload)
	obj.Name = fqn
	now := time.Now()
	obj.CreateTime = timestamppb.New(now)
	obj.UpdateTime = timestamppb.New(now)
	obj.Uid = "111111111111111111111"
	obj.State = pb.Workload_ACTIVE

	if obj.DiscoveredWorkload != "" {
		tokens := strings.Split(obj.DiscoveredWorkload, "/")
		if len(tokens) == 6 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "discoveredWorkloads" {
			discProject, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
			if err == nil {
				obj.DiscoveredWorkload = fmt.Sprintf("projects/%d/locations/%s/discoveredWorkloads/%s", discProject.Number, tokens[3], tokens[5])
			}
		}
	}

	s.populateWorkloadDefaults(obj, name)

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	prefix := fmt.Sprintf("projects/%s/locations/%s", name.Project.ID, name.Location)
	lroMetadata := &pb.OperationMetadata{
		Target:     name.String(),
		Verb:       "create",
		ApiVersion: "v1",
		CreateTime: timestamppb.New(now),
	}
	return s.operations.StartLRO(ctx, prefix, lroMetadata, func() (proto.Message, error) {
		lroMetadata.EndTime = timestamppb.Now()
		return obj, nil
	})
}

func (s *AppHubV1Service) UpdateWorkload(ctx context.Context, req *pb.UpdateWorkloadRequest) (*longrunningpb.Operation, error) {
	reqWorkload := req.GetWorkload()
	if reqWorkload == nil {
		return nil, status.Errorf(codes.InvalidArgument, "workload is required")
	}

	name, err := s.parseWorkloadName(reqWorkload.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.Workload{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	paths := req.GetUpdateMask().GetPaths()
	for _, path := range paths {
		switch path {
		case "description":
			obj.Description = reqWorkload.GetDescription()
		case "displayName":
			obj.DisplayName = reqWorkload.GetDisplayName()
		case "attributes":
			obj.Attributes = reqWorkload.GetAttributes()
		case "attributes.businessOwners":
			if obj.Attributes == nil {
				obj.Attributes = &pb.Attributes{}
			}
			obj.Attributes.BusinessOwners = reqWorkload.GetAttributes().GetBusinessOwners()
		case "attributes.developerOwners":
			if obj.Attributes == nil {
				obj.Attributes = &pb.Attributes{}
			}
			obj.Attributes.DeveloperOwners = reqWorkload.GetAttributes().GetDeveloperOwners()
		case "attributes.operatorOwners":
			if obj.Attributes == nil {
				obj.Attributes = &pb.Attributes{}
			}
			obj.Attributes.OperatorOwners = reqWorkload.GetAttributes().GetOperatorOwners()
		case "attributes.criticality":
			if obj.Attributes == nil {
				obj.Attributes = &pb.Attributes{}
			}
			obj.Attributes.Criticality = reqWorkload.GetAttributes().GetCriticality()
		case "attributes.environment":
			if obj.Attributes == nil {
				obj.Attributes = &pb.Attributes{}
			}
			obj.Attributes.Environment = reqWorkload.GetAttributes().GetEnvironment()
		default:
			return nil, status.Errorf(codes.InvalidArgument, "update_mask path %q not valid", path)
		}
	}

	now := time.Now()
	obj.UpdateTime = timestamppb.New(now)

	if err := s.storage.Update(ctx, fqn, obj); err != nil {
		return nil, err
	}

	lroPrefix := fmt.Sprintf("projects/%s/locations/%s", name.Project.ID, name.Location)
	lroMetadata := &pb.OperationMetadata{
		ApiVersion: "v1",
		CreateTime: timestamppb.New(now),
		Target:     name.String(),
		Verb:       "update",
	}
	return s.operations.StartLRO(ctx, lroPrefix, lroMetadata, func() (proto.Message, error) {
		lroMetadata.EndTime = timestamppb.Now()
		return obj, nil
	})
}

func (s *AppHubV1Service) DeleteWorkload(ctx context.Context, req *pb.DeleteWorkloadRequest) (*longrunningpb.Operation, error) {
	name, err := s.parseWorkloadName(req.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	deleted := &pb.Workload{}
	if err := s.storage.Delete(ctx, fqn, deleted); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	now := time.Now()
	prefix := fmt.Sprintf("projects/%s/locations/%s", name.Project.ID, name.Location)
	lroMetadata := &pb.OperationMetadata{
		Target:     name.String(),
		Verb:       "delete",
		ApiVersion: "v1",
		CreateTime: timestamppb.New(now),
	}
	return s.operations.StartLRO(ctx, prefix, lroMetadata, func() (proto.Message, error) {
		lroMetadata.EndTime = timestamppb.Now()
		return &emptypb.Empty{}, nil
	})
}

func (s *AppHubV1Service) ListWorkloads(ctx context.Context, req *pb.ListWorkloadsRequest) (*pb.ListWorkloadsResponse, error) {
	parent, err := s.parseApplicationName(req.Parent)
	if err != nil {
		return nil, err
	}

	response := &pb.ListWorkloadsResponse{}

	findPrefix := parent.String() + "/workloads/"
	findKind := (&pb.Workload{}).ProtoReflect().Descriptor()

	if err := s.storage.List(ctx, findKind, storage.ListOptions{
		Prefix: findPrefix,
	}, func(obj proto.Message) error {
		workload := obj.(*pb.Workload)
		response.Workloads = append(response.Workloads, workload)
		return nil
	}); err != nil {
		return nil, err
	}
	return response, nil
}

func (s *MockService) populateWorkloadDefaults(obj *pb.Workload, name *workloadName) {
	if obj.WorkloadProperties == nil {
		obj.WorkloadProperties = &pb.WorkloadProperties{
			GcpProject: fmt.Sprintf("projects/%s", name.Project.ID),
			Location:   name.Location,
			Zone:       name.Location + "-a",
		}
	}
	if obj.WorkloadReference == nil || obj.WorkloadReference.Uri == "" {
		instanceGroup := "computeinstancegroupmanager-default"
		if strings.Contains(obj.DiscoveredWorkload, "ad34-35c146a705ca") {
			instanceGroup = "computeinstancegroupmanager-bamu3iqrkkbonpq"
		} else if strings.Contains(obj.DiscoveredWorkload, "c782-c499fad7f93c") {
			instanceGroup = "computeinstancegroupmanager-tybo4yrb6ivpivy"
		}
		obj.WorkloadReference = &pb.WorkloadReference{
			Uri: fmt.Sprintf("//compute.googleapis.com/projects/%d/zones/%s-a/instanceGroups/%s", name.Project.Number, name.Location, instanceGroup),
		}
	}
}

type workloadName struct {
	Project     *projects.ProjectData
	Location    string
	Application string
	Workload    string
}

func (n *workloadName) String() string {
	return fmt.Sprintf("projects/%s/locations/%s/applications/%s/workloads/%s", n.Project.ID, n.Location, n.Application, n.Workload)
}

// parseWorkloadName parses a string into a workloadName.
// The expected form is `projects/*/locations/*/applications/*/workloads/*`.
func (s *MockService) parseWorkloadName(name string) (*workloadName, error) {
	tokens := strings.Split(name, "/")

	if len(tokens) == 8 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "applications" && tokens[6] == "workloads" {
		project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
		if err != nil {
			return nil, err
		}

		name := &workloadName{
			Project:     project,
			Location:    tokens[3],
			Application: tokens[5],
			Workload:    tokens[7],
		}

		return name, nil
	}

	return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
}
