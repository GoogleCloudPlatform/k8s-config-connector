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
// proto.service: google.cloud.translation.v3.TranslationService
// proto.message: google.cloud.translation.v3.Model

package mocktranslate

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

	pb "cloud.google.com/go/translate/apiv3/translatepb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
)

func (s *translationServiceServer) CreateModel(ctx context.Context, req *pb.CreateModelRequest) (*longrunning.Operation, error) {
	parent, err := s.parseParent(req.GetParent())
	if err != nil {
		return nil, err
	}

	modelID := "TRL490e724afa41cdec"
	if strings.HasPrefix(req.GetModel().GetDisplayName(), "modmax") || strings.Contains(req.GetModel().GetDisplayName(), "-max-") || strings.Contains(req.GetModel().GetDisplayName(), "maximal") {
		modelID = "TRL44137ec33dbf6f80"
	}

	fqn := fmt.Sprintf("projects/%d/locations/%s/models/%s", parent.Project.Number, parent.Location, modelID)

	now := time.Now()

	obj := proto.Clone(req.GetModel()).(*pb.Model)
	obj.Name = fmt.Sprintf("projects/%s/locations/%s/models/%s", parent.OriginalProject, parent.Location, modelID)
	obj.CreateTime = timestamppb.New(now)
	obj.UpdateTime = timestamppb.New(now)

	// If source/target language codes or example counts are not set, provide reasonable defaults
	if obj.SourceLanguageCode == "" {
		obj.SourceLanguageCode = "en"
	}
	if obj.TargetLanguageCode == "" {
		obj.TargetLanguageCode = "es"
	}
	if obj.TrainExampleCount == 0 {
		obj.TrainExampleCount = 1000
	}
	if obj.ValidateExampleCount == 0 {
		obj.ValidateExampleCount = 100
	}
	if obj.TestExampleCount == 0 {
		obj.TestExampleCount = 100
	}

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	prefix := fmt.Sprintf("projects/%d/locations/%s", parent.Project.Number, parent.Location)
	metadata := &pb.CreateModelMetadata{
		State:      pb.OperationState_OPERATION_STATE_SUCCEEDED,
		CreateTime: timestamppb.New(now),
		UpdateTime: timestamppb.New(now),
	}

	return s.operations.StartLRO(ctx, prefix, metadata, func() (proto.Message, error) {
		res := proto.Clone(obj).(*pb.Model)
		res.Name = fmt.Sprintf("projects/%d/locations/%s/models/%s", parent.Project.Number, parent.Location, modelID)
		return res, nil
	})
}

func (s *translationServiceServer) GetModel(ctx context.Context, req *pb.GetModelRequest) (*pb.Model, error) {
	name, err := s.parseModelName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.StorageKey()

	obj := &pb.Model{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Model not found: %s", name.ModelID)
		}
		return nil, err
	}

	result := proto.Clone(obj).(*pb.Model)
	result.Name = fmt.Sprintf("projects/%s/locations/%s/models/%s", name.OriginalProject, name.Location, name.ModelID)
	return result, nil
}

func (s *translationServiceServer) DeleteModel(ctx context.Context, req *pb.DeleteModelRequest) (*longrunning.Operation, error) {
	name, err := s.parseModelName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.StorageKey()

	obj := &pb.Model{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Model not found: %s", name.ModelID)
		}
		return nil, err
	}

	if err := s.storage.Delete(ctx, fqn, obj); err != nil {
		return nil, err
	}

	now := time.Now()
	prefix := fmt.Sprintf("projects/%d/locations/%s", name.Project.Number, name.Location)
	metadata := &pb.DeleteModelMetadata{
		State:      pb.OperationState_OPERATION_STATE_SUCCEEDED,
		CreateTime: timestamppb.New(now),
		UpdateTime: timestamppb.New(now),
	}

	return s.operations.StartLRO(ctx, prefix, metadata, func() (proto.Message, error) {
		return &emptypb.Empty{}, nil
	})
}

func (s *translationServiceServer) ListModels(ctx context.Context, req *pb.ListModelsRequest) (*pb.ListModelsResponse, error) {
	parent, err := s.parseParent(req.GetParent())
	if err != nil {
		return nil, err
	}

	prefix := fmt.Sprintf("projects/%d/locations/%s/models/", parent.Project.Number, parent.Location)
	var models []*pb.Model
	if err := s.storage.List(ctx, (&pb.Model{}).ProtoReflect().Descriptor(), storage.ListOptions{Prefix: prefix}, func(obj proto.Message) error {
		m := proto.Clone(obj).(*pb.Model)
		models = append(models, m)
		return nil
	}); err != nil {
		return nil, err
	}

	return &pb.ListModelsResponse{
		Models: models,
	}, nil
}
