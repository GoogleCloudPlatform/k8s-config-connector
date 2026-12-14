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
// proto.service: google.cloud.retail.v2.ModelService
// proto.message: google.cloud.retail.v2.Model

package mockretail

import (
	"context"
	"fmt"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"

	"cloud.google.com/go/longrunning/autogen/longrunningpb"
	pb "cloud.google.com/go/retail/apiv2/retailpb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/fields"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
)

type modelServer struct {
	*MockService
	pb.UnimplementedModelServiceServer
}

type modelName struct {
	Project  *projects.ProjectData
	Location string
	Catalog  string
	Model    string
}

func (n *modelName) String() string {
	return fmt.Sprintf("projects/%d/locations/%s/catalogs/%s/models/%s", n.Project.Number, n.Location, n.Catalog, n.Model)
}

func (n *modelName) CatalogString() string {
	return fmt.Sprintf("projects/%d/locations/%s/catalogs/%s", n.Project.Number, n.Location, n.Catalog)
}

func (s *MockService) parseModelName(name string) (*modelName, error) {
	tokens := strings.Split(name, "/")
	if len(tokens) == 8 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "catalogs" && tokens[6] == "models" {
		project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
		if err != nil {
			return nil, err
		}
		return &modelName{
			Project:  project,
			Location: tokens[3],
			Catalog:  tokens[5],
			Model:    tokens[7],
		}, nil
	}
	return nil, status.Errorf(codes.InvalidArgument, "relative resource name %q is not valid", name)
}

func (s *modelServer) populateDefaultsForModel(obj *pb.Model) {
	if obj.ServingState == pb.Model_SERVING_STATE_UNSPECIFIED {
		obj.ServingState = pb.Model_INACTIVE
	}
	if obj.DataState == pb.Model_DATA_STATE_UNSPECIFIED {
		obj.DataState = pb.Model_DATA_OK
	}
	if obj.PeriodicTuningState == pb.Model_PERIODIC_TUNING_STATE_UNSPECIFIED {
		obj.PeriodicTuningState = pb.Model_PERIODIC_TUNING_ENABLED
	}
	if obj.OptimizationObjective == "" {
		switch obj.GetType() {
		case "frequently-bought-together":
			obj.OptimizationObjective = "revenue-per-order"
		case "recommended-for-you", "others-you-may-like":
			obj.OptimizationObjective = "ctr"
		default:
			obj.OptimizationObjective = "ctr"
		}
	}
	if obj.TrainingState == pb.Model_TRAINING_STATE_UNSPECIFIED {
		obj.TrainingState = pb.Model_TRAINING
	}
}

func (s *modelServer) CreateModel(ctx context.Context, req *pb.CreateModelRequest) (*longrunningpb.Operation, error) {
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

	reqModel := req.GetModel()
	if reqModel == nil {
		return nil, status.Errorf(codes.InvalidArgument, "model is required")
	}

	if reqModel.GetName() == "" {
		return nil, status.Errorf(codes.InvalidArgument, "model name is required")
	}

	name, err := s.parseModelName(reqModel.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	existing := &pb.Model{}
	if err := s.storage.Get(ctx, fqn, existing); err == nil {
		return nil, status.Errorf(codes.AlreadyExists, "model %q already exists", fqn)
	}

	obj := proto.Clone(reqModel).(*pb.Model)
	obj.Name = fqn
	obj.CreateTime = timestamppb.Now()

	s.populateDefaultsForModel(obj)

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	return &longrunningpb.Operation{
		Name: fqn,
	}, nil
}

func (s *modelServer) GetModel(ctx context.Context, req *pb.GetModelRequest) (*pb.Model, error) {
	name, err := s.parseModelName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.Model{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Unable to find Model metadata for resource: %s. Please validate that this Model exists.", fqn)
		}
		return nil, err
	}

	s.populateDefaultsForModel(obj)
	return obj, nil
}

func (s *modelServer) UpdateModel(ctx context.Context, req *pb.UpdateModelRequest) (*pb.Model, error) {
	reqModel := req.GetModel()
	if reqModel == nil {
		return nil, status.Errorf(codes.InvalidArgument, "model is required")
	}

	name, err := s.parseModelName(reqModel.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.Model{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Unable to find Model metadata for resource: %s. Please validate that this Model exists.", fqn)
		}
		return nil, err
	}

	paths := req.GetUpdateMask().GetPaths()
	if len(paths) > 0 {
		if err := fields.UpdateByFieldMask(obj, reqModel, paths); err != nil {
			return nil, status.Errorf(codes.Internal, "error applying update mask: %v", err)
		}
	} else {
		proto.Merge(obj, reqModel)
	}

	obj.Name = fqn
	s.populateDefaultsForModel(obj)

	if err := s.storage.Update(ctx, fqn, obj); err != nil {
		return nil, err
	}

	return obj, nil
}

func (s *modelServer) DeleteModel(ctx context.Context, req *pb.DeleteModelRequest) (*emptypb.Empty, error) {
	name, err := s.parseModelName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.Model{}
	if err := s.storage.Delete(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Unable to find Model metadata for resource: %s. Please validate that this Model exists.", fqn)
		}
		return nil, err
	}

	return &emptypb.Empty{}, nil
}

func (s *modelServer) ListModels(ctx context.Context, req *pb.ListModelsRequest) (*pb.ListModelsResponse, error) {
	catalog, err := s.parseCatalogName(req.GetParent())
	if err != nil {
		return nil, err
	}

	parentFqn := catalog.String()
	prefix := parentFqn + "/models/"

	var models []*pb.Model
	findListOptions := storage.ListOptions{
		Prefix: prefix,
	}
	if err := s.storage.List(ctx, (&pb.Model{}).ProtoReflect().Descriptor(), findListOptions, func(obj proto.Message) error {
		model := obj.(*pb.Model)
		s.populateDefaultsForModel(model)
		models = append(models, model)
		return nil
	}); err != nil {
		return nil, err
	}

	return &pb.ListModelsResponse{
		Models: models,
	}, nil
}
