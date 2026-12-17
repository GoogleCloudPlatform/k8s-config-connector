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

package mockservicemanagement

import (
	"context"
	"fmt"
	"strings"

	pb "cloud.google.com/go/servicemanagement/apiv1/servicemanagementpb"
	serviceconfig "google.golang.org/genproto/googleapis/api/serviceconfig"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

func (s *MockService) serviceConfigFQN(serviceName, configID string) string {
	serviceName = strings.TrimPrefix(serviceName, "services/")
	return fmt.Sprintf("services/%s/configs/%s", serviceName, configID)
}

func (s *serviceManagerServer) GetServiceConfig(ctx context.Context, req *pb.GetServiceConfigRequest) (*serviceconfig.Service, error) {
	serviceName := req.GetServiceName()
	if serviceName == "" {
		return nil, status.Errorf(codes.InvalidArgument, "service_name is required")
	}
	configID := req.GetConfigId()
	if configID == "" {
		return nil, status.Errorf(codes.InvalidArgument, "config_id is required")
	}

	fqn := s.serviceConfigFQN(serviceName, configID)
	obj := &serviceconfig.Service{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Service configuration '%s' not found.", fqn)
		}
		return nil, err
	}

	s.populateServiceConfigDefaults(obj)

	return obj, nil
}

func (s *serviceManagerServer) CreateServiceConfig(ctx context.Context, req *pb.CreateServiceConfigRequest) (*serviceconfig.Service, error) {
	serviceName := req.GetServiceName()
	if serviceName == "" {
		return nil, status.Errorf(codes.InvalidArgument, "service_name is required")
	}
	cfg := req.GetServiceConfig()
	if cfg == nil {
		return nil, status.Errorf(codes.InvalidArgument, "service_config is required")
	}

	// Verify parent service exists
	parentFQN := s.fqn(serviceName)
	parent := &pb.ManagedService{}
	if err := s.storage.Get(ctx, parentFQN, parent); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.PermissionDenied, "Service '%s' not found or permission denied.", serviceName)
		}
		return nil, err
	}

	configID := cfg.GetId()
	if configID == "" {
		return nil, status.Errorf(codes.InvalidArgument, "service_config.id is required")
	}

	fqn := s.serviceConfigFQN(serviceName, configID)
	obj := proto.Clone(cfg).(*serviceconfig.Service)

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	// Real GCP does not return sourceInfo or usage on Create (POST) responses;
	// those defaults are populated on GetServiceConfig (GET) responses.
	return proto.Clone(cfg).(*serviceconfig.Service), nil
}

func (s *MockService) populateServiceConfigDefaults(obj *serviceconfig.Service) {
	if obj.SourceInfo == nil {
		obj.SourceInfo = &serviceconfig.SourceInfo{}
	}
	if obj.Usage == nil {
		obj.Usage = &serviceconfig.Usage{}
	}
}
