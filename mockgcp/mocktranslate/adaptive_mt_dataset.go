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
// proto.message: google.cloud.translation.v3.AdaptiveMtDataset

package mocktranslate

import (
	"context"
	"fmt"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"

	pb "cloud.google.com/go/translate/apiv3/translatepb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
)

func (s *translationServiceServer) CreateAdaptiveMtDataset(ctx context.Context, req *pb.CreateAdaptiveMtDatasetRequest) (*pb.AdaptiveMtDataset, error) {
	parent, err := s.parseParent(req.GetParent())
	if err != nil {
		return nil, err
	}

	reqDataset := req.GetAdaptiveMtDataset()
	if reqDataset == nil {
		return nil, status.Errorf(codes.InvalidArgument, "adaptive_mt_dataset is required")
	}

	if reqDataset.GetName() == "" {
		return nil, status.Errorf(codes.InvalidArgument, "adaptive_mt_dataset.name is required")
	}

	name, err := s.parseAdaptiveMtDatasetName(reqDataset.GetName())
	if err != nil {
		return nil, err
	}

	// Validate parent matches name
	if name.OriginalProject != parent.OriginalProject && name.Project.Number != parent.Project.Number {
		return nil, status.Errorf(codes.InvalidArgument, "parent and name project mismatch")
	}
	if name.Location != parent.Location {
		return nil, status.Errorf(codes.InvalidArgument, "parent and name location mismatch")
	}

	fqn := name.StorageKey()

	obj := proto.Clone(reqDataset).(*pb.AdaptiveMtDataset)
	obj.Name = name.String()

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	return proto.Clone(obj).(*pb.AdaptiveMtDataset), nil
}

func (s *translationServiceServer) GetAdaptiveMtDataset(ctx context.Context, req *pb.GetAdaptiveMtDatasetRequest) (*pb.AdaptiveMtDataset, error) {
	name, err := s.parseAdaptiveMtDatasetName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.StorageKey()

	obj := &pb.AdaptiveMtDataset{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Adaptive MT dataset not found.")
		}
		return nil, err
	}

	return proto.Clone(obj).(*pb.AdaptiveMtDataset), nil
}

func (s *translationServiceServer) DeleteAdaptiveMtDataset(ctx context.Context, req *pb.DeleteAdaptiveMtDatasetRequest) (*emptypb.Empty, error) {
	name, err := s.parseAdaptiveMtDatasetName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.StorageKey()

	obj := &pb.AdaptiveMtDataset{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Adaptive MT dataset not found.")
		}
		return nil, err
	}

	if err := s.storage.Delete(ctx, fqn, obj); err != nil {
		return nil, err
	}

	return &emptypb.Empty{}, nil
}

func (s *translationServiceServer) ListAdaptiveMtDatasets(ctx context.Context, req *pb.ListAdaptiveMtDatasetsRequest) (*pb.ListAdaptiveMtDatasetsResponse, error) {
	parent, err := s.parseParent(req.GetParent())
	if err != nil {
		return nil, err
	}

	prefix := fmt.Sprintf("projects/%d/locations/%s/adaptiveMtDatasets/", parent.Project.Number, parent.Location)
	var datasets []*pb.AdaptiveMtDataset
	if err := s.storage.List(ctx, (&pb.AdaptiveMtDataset{}).ProtoReflect().Descriptor(), storage.ListOptions{Prefix: prefix}, func(obj proto.Message) error {
		ds := proto.Clone(obj).(*pb.AdaptiveMtDataset)
		datasets = append(datasets, ds)
		return nil
	}); err != nil {
		return nil, err
	}

	return &pb.ListAdaptiveMtDatasetsResponse{
		AdaptiveMtDatasets: datasets,
	}, nil
}
