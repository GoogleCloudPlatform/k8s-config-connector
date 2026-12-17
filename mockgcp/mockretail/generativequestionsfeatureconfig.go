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

package mockretail

import (
	"context"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	pb "cloud.google.com/go/retail/apiv2/retailpb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/fields"
)

type generativeQuestionServer struct {
	*MockService
	pb.UnimplementedGenerativeQuestionServiceServer
}

func (s *generativeQuestionServer) GetGenerativeQuestionsFeatureConfig(ctx context.Context, req *pb.GetGenerativeQuestionsFeatureConfigRequest) (*pb.GenerativeQuestionsFeatureConfig, error) {
	name, err := s.parseCatalogName(req.GetCatalog())
	if err != nil {
		return nil, err
	}

	fqn := name.String() + "/generativeQuestionFeature"

	obj := &pb.GenerativeQuestionsFeatureConfig{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			obj = &pb.GenerativeQuestionsFeatureConfig{
				Catalog:         name.String(),
				MinimumProducts: 3,
			}
			if err := s.storage.Create(ctx, fqn, obj); err != nil {
				return nil, err
			}
		} else {
			return nil, err
		}
	}
	return obj, nil
}

func (s *generativeQuestionServer) UpdateGenerativeQuestionsFeatureConfig(ctx context.Context, req *pb.UpdateGenerativeQuestionsFeatureConfigRequest) (*pb.GenerativeQuestionsFeatureConfig, error) {
	featureConfig := req.GetGenerativeQuestionsFeatureConfig()
	if featureConfig == nil {
		return nil, status.Errorf(codes.InvalidArgument, "generative_questions_feature_config is required")
	}

	name, err := s.parseCatalogName(featureConfig.GetCatalog())
	if err != nil {
		return nil, err
	}

	fqn := name.String() + "/generativeQuestionFeature"

	existing := &pb.GenerativeQuestionsFeatureConfig{}
	if err := s.storage.Get(ctx, fqn, existing); err != nil {
		if status.Code(err) == codes.NotFound {
			existing = &pb.GenerativeQuestionsFeatureConfig{
				Catalog:         name.String(),
				MinimumProducts: 3,
			}
		} else {
			return nil, err
		}
	}

	updated := proto.Clone(existing).(*pb.GenerativeQuestionsFeatureConfig)

	if req.GetUpdateMask() != nil && len(req.GetUpdateMask().GetPaths()) > 0 {
		if err := fields.UpdateByFieldMask(updated, featureConfig, req.GetUpdateMask().GetPaths()); err != nil {
			return nil, err
		}
	} else {
		// TODO: proto3 zero-value gap: checking against non-zero values prevents resetting fields to proto3 zero values (e.g. featureEnabled: false, minimumProducts: 0)
		if featureConfig.FeatureEnabled {
			updated.FeatureEnabled = featureConfig.FeatureEnabled
		}
		if featureConfig.MinimumProducts != 0 {
			updated.MinimumProducts = featureConfig.MinimumProducts
		}
	}

	updated.Catalog = name.String()

	if err := s.storage.Update(ctx, fqn, updated); err != nil {
		if status.Code(err) == codes.NotFound {
			if err := s.storage.Create(ctx, fqn, updated); err != nil {
				return nil, err
			}
		} else {
			return nil, err
		}
	}

	return updated, nil
}
