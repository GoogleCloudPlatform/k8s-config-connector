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
// proto.service: google.cloud.apihub.v1.HostProjectRegistrationService
// proto.message: google.cloud.apihub.v1.HostProjectRegistration

package mockapihub

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	pb "cloud.google.com/go/apihub/apiv1/apihubpb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func (s *ApiHubServer) GetHostProjectRegistration(ctx context.Context, req *pb.GetHostProjectRegistrationRequest) (*pb.HostProjectRegistration, error) {
	name, err := s.parseHostProjectRegistrationName(req.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.HostProjectRegistration{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", req.Name)
		}
		return nil, err
	}

	// Real GCP echoes the name format from req.Name
	obj.Name = req.Name

	return obj, nil
}

func (s *ApiHubServer) CreateHostProjectRegistration(ctx context.Context, req *pb.CreateHostProjectRegistrationRequest) (*pb.HostProjectRegistration, error) {
	reqName := req.Parent + "/hostProjectRegistrations/" + req.HostProjectRegistrationId
	name, err := s.parseHostProjectRegistrationName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := proto.Clone(req.HostProjectRegistration).(*pb.HostProjectRegistration)
	obj.Name = name.StringWithProjectNumber()

	now := timestamppb.Now()
	obj.CreateTime = now

	// Normalize gcp_project to projects/<projectNumber> as real GCP returns project number in output
	if obj.GcpProject != "" {
		gcpProjectToken := strings.TrimPrefix(obj.GcpProject, "projects/")
		projectData, err := s.Projects.GetProjectByIDOrNumber(gcpProjectToken)
		if err == nil && projectData != nil {
			obj.GcpProject = fmt.Sprintf("projects/%d", projectData.Number)
		} else if n, err := strconv.ParseInt(gcpProjectToken, 10, 64); err == nil {
			obj.GcpProject = fmt.Sprintf("projects/%d", n)
		}
	}

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	return obj, nil
}

func (s *ApiHubServer) ListHostProjectRegistrations(ctx context.Context, req *pb.ListHostProjectRegistrationsRequest) (*pb.ListHostProjectRegistrationsResponse, error) {
	name, err := s.parseHostProjectRegistrationName(req.Parent + "/hostProjectRegistrations/dummy")
	if err != nil {
		return nil, err
	}

	response := &pb.ListHostProjectRegistrationsResponse{}
	findPrefix := fmt.Sprintf("projects/%s/locations/%s/hostProjectRegistrations/", name.Project.ID, name.Location)
	findPrefixWithNumber := fmt.Sprintf("projects/%d/locations/%s/hostProjectRegistrations/", name.Project.Number, name.Location)

	kind := (&pb.HostProjectRegistration{}).ProtoReflect().Descriptor()
	if err := s.storage.List(ctx, kind, storage.ListOptions{}, func(obj proto.Message) error {
		item := obj.(*pb.HostProjectRegistration)
		if strings.HasPrefix(item.GetName(), findPrefix) || strings.HasPrefix(item.GetName(), findPrefixWithNumber) {
			response.HostProjectRegistrations = append(response.HostProjectRegistrations, item)
		}
		return nil
	}); err != nil {
		return nil, err
	}

	return response, nil
}
