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
// proto.service: google.cloud.retail.v2.ServingConfigService
// proto.message: google.cloud.retail.v2.ServingConfig

package mockretail

import (
	"context"
	"fmt"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"

	pb "cloud.google.com/go/retail/apiv2/retailpb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/fields"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
)

type servingConfigServer struct {
	*MockService
	pb.UnimplementedServingConfigServiceServer
}

type servingConfigName struct {
	Project       *projects.ProjectData
	Location      string
	Catalog       string
	ServingConfig string
}

func (n *servingConfigName) String() string {
	return fmt.Sprintf("projects/%d/locations/%s/catalogs/%s/servingConfigs/%s", n.Project.Number, n.Location, n.Catalog, n.ServingConfig)
}

func (n *servingConfigName) CatalogString() string {
	return fmt.Sprintf("projects/%d/locations/%s/catalogs/%s", n.Project.Number, n.Location, n.Catalog)
}

func (s *MockService) parseServingConfigName(name string) (*servingConfigName, error) {
	tokens := strings.Split(name, "/")
	if len(tokens) == 8 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "catalogs" && tokens[6] == "servingConfigs" {
		project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
		if err != nil {
			return nil, err
		}
		return &servingConfigName{
			Project:       project,
			Location:      tokens[3],
			Catalog:       tokens[5],
			ServingConfig: tokens[7],
		}, nil
	}
	return nil, status.Errorf(codes.InvalidArgument, "relative resource name %q is not valid", name)
}

func (s *servingConfigServer) populateDefaultsForServingConfig(obj *pb.ServingConfig) {
	if len(obj.GetSolutionTypes()) == 0 {
		obj.SolutionTypes = []pb.SolutionType{pb.SolutionType_SOLUTION_TYPE_SEARCH}
	}
}

func (s *servingConfigServer) CreateServingConfig(ctx context.Context, req *pb.CreateServingConfigRequest) (*pb.ServingConfig, error) {
	catalog, err := s.parseCatalogName(req.GetParent())
	if err != nil {
		return nil, err
	}

	catalogFqn := catalog.String()
	catalogObj := &pb.Catalog{}
	if err := s.storage.Get(ctx, catalogFqn, catalogObj); err != nil {
		if status.Code(err) == codes.NotFound && catalog.Catalog != "default_catalog" {
			return nil, status.Errorf(codes.NotFound, "catalog %q not found", catalogFqn)
		}
	}

	servingConfigID := req.GetServingConfigId()
	if servingConfigID == "" {
		return nil, status.Errorf(codes.InvalidArgument, "serving_config_id is required")
	}

	reqName := fmt.Sprintf("%s/servingConfigs/%s", catalog.String(), servingConfigID)
	name, err := s.parseServingConfigName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	existing := &pb.ServingConfig{}
	if err := s.storage.Get(ctx, fqn, existing); err == nil {
		return nil, status.Errorf(codes.AlreadyExists, "servingConfig %q already exists", fqn)
	}

	reqServingConfig := req.GetServingConfig()
	if reqServingConfig == nil {
		return nil, status.Errorf(codes.InvalidArgument, "serving_config is required")
	}

	obj := proto.Clone(reqServingConfig).(*pb.ServingConfig)
	obj.Name = fqn

	s.populateDefaultsForServingConfig(obj)

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	return obj, nil
}

func (s *servingConfigServer) GetServingConfig(ctx context.Context, req *pb.GetServingConfigRequest) (*pb.ServingConfig, error) {
	name, err := s.parseServingConfigName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.ServingConfig{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			catalogFqn := name.CatalogString()
			return nil, status.Errorf(codes.NotFound, "servingConfig '%s' not found for catalog %s and project %d.", fqn, catalogFqn, name.Project.Number)
		}
		return nil, err
	}

	s.populateDefaultsForServingConfig(obj)
	return obj, nil
}

func (s *servingConfigServer) UpdateServingConfig(ctx context.Context, req *pb.UpdateServingConfigRequest) (*pb.ServingConfig, error) {
	reqServingConfig := req.GetServingConfig()
	if reqServingConfig == nil {
		return nil, status.Errorf(codes.InvalidArgument, "serving_config is required")
	}

	name, err := s.parseServingConfigName(reqServingConfig.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.ServingConfig{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			catalogFqn := name.CatalogString()
			return nil, status.Errorf(codes.NotFound, "servingConfig '%s' not found for catalog %s and project %d.", fqn, catalogFqn, name.Project.Number)
		}
		return nil, err
	}

	paths := req.GetUpdateMask().GetPaths()
	if len(paths) > 0 {
		if err := fields.UpdateByFieldMask(obj, reqServingConfig, paths); err != nil {
			return nil, status.Errorf(codes.Internal, "error applying update mask: %v", err)
		}
	} else {
		proto.Merge(obj, reqServingConfig)
	}

	obj.Name = fqn
	s.populateDefaultsForServingConfig(obj)

	if err := s.storage.Update(ctx, fqn, obj); err != nil {
		return nil, err
	}

	return obj, nil
}

func (s *servingConfigServer) DeleteServingConfig(ctx context.Context, req *pb.DeleteServingConfigRequest) (*emptypb.Empty, error) {
	name, err := s.parseServingConfigName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.ServingConfig{}
	if err := s.storage.Delete(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			catalogFqn := name.CatalogString()
			return nil, status.Errorf(codes.NotFound, "servingConfig '%s' not found for catalog %s and project %d.", fqn, catalogFqn, name.Project.Number)
		}
		return nil, err
	}

	return &emptypb.Empty{}, nil
}

func (s *servingConfigServer) ListServingConfigs(ctx context.Context, req *pb.ListServingConfigsRequest) (*pb.ListServingConfigsResponse, error) {
	catalog, err := s.parseCatalogName(req.GetParent())
	if err != nil {
		return nil, err
	}

	parentFqn := catalog.String()
	prefix := parentFqn + "/servingConfigs/"

	var servingConfigs []*pb.ServingConfig
	findListOptions := storage.ListOptions{
		Prefix: prefix,
	}
	if err := s.storage.List(ctx, (&pb.ServingConfig{}).ProtoReflect().Descriptor(), findListOptions, func(obj proto.Message) error {
		servingConfig := obj.(*pb.ServingConfig)
		s.populateDefaultsForServingConfig(servingConfig)
		servingConfigs = append(servingConfigs, servingConfig)
		return nil
	}); err != nil {
		return nil, err
	}

	return &pb.ListServingConfigsResponse{
		ServingConfigs: servingConfigs,
	}, nil
}
