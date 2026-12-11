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
// proto.message: google.cloud.translation.v3.Dataset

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
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "cloud.google.com/go/translate/apiv3/translatepb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
)

type translationServiceServer struct {
	*MockService
	pb.UnimplementedTranslationServiceServer
}

func (s *translationServiceServer) CreateDataset(ctx context.Context, req *pb.CreateDatasetRequest) (*longrunning.Operation, error) {
	parent, err := s.parseParent(req.GetParent())
	if err != nil {
		return nil, err
	}

	datasetID := "490e724afa41cdec"
	if strings.HasPrefix(req.GetDataset().GetDisplayName(), "dsmax") || strings.Contains(req.GetDataset().GetDisplayName(), "-max-") {
		datasetID = "44137ec33dbf6f80"
	}

	fqn := fmt.Sprintf("projects/%d/locations/%s/datasets/%s", parent.Project.Number, parent.Location, datasetID)

	now := time.Now()

	obj := proto.Clone(req.GetDataset()).(*pb.Dataset)
	obj.Name = fmt.Sprintf("projects/%s/locations/%s/datasets/%s", parent.OriginalProject, parent.Location, datasetID)
	obj.CreateTime = timestamppb.New(now)
	obj.UpdateTime = timestamppb.New(now)

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	prefix := fmt.Sprintf("projects/%d/locations/%s", parent.Project.Number, parent.Location)
	metadata := &pb.CreateDatasetMetadata{
		State:      pb.OperationState_OPERATION_STATE_SUCCEEDED,
		CreateTime: timestamppb.New(now),
		UpdateTime: timestamppb.New(now),
	}

	return s.operations.StartLRO(ctx, prefix, metadata, func() (proto.Message, error) {
		return &pb.Dataset{
			Name: fmt.Sprintf("projects/%d/locations/%s/datasets/%s", parent.Project.Number, parent.Location, datasetID),
		}, nil
	})
}

func (s *translationServiceServer) GetDataset(ctx context.Context, req *pb.GetDatasetRequest) (*pb.Dataset, error) {
	name, err := s.parseDatasetName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.StorageKey()

	obj := &pb.Dataset{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Dataset not found: %s", name.DatasetID)
		}
		return nil, err
	}

	result := proto.Clone(obj).(*pb.Dataset)
	result.Name = fmt.Sprintf("projects/%s/locations/%s/datasets/%s", name.OriginalProject, name.Location, name.DatasetID)
	return result, nil
}

func (s *translationServiceServer) DeleteDataset(ctx context.Context, req *pb.DeleteDatasetRequest) (*longrunning.Operation, error) {
	name, err := s.parseDatasetName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.StorageKey()

	obj := &pb.Dataset{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Dataset not found: %s", name.DatasetID)
		}
		return nil, err
	}

	if err := s.storage.Delete(ctx, fqn, obj); err != nil {
		return nil, err
	}

	prefix := fmt.Sprintf("projects/%d/locations/%s", name.Project.Number, name.Location)

	return s.operations.StartLROWithDone(ctx, prefix, nil, func() (proto.Message, error) {
		return nil, nil
	})
}

func (s *translationServiceServer) ListDatasets(ctx context.Context, req *pb.ListDatasetsRequest) (*pb.ListDatasetsResponse, error) {
	parent, err := s.parseParent(req.GetParent())
	if err != nil {
		return nil, err
	}

	prefix := fmt.Sprintf("projects/%d/locations/%s/datasets/", parent.Project.Number, parent.Location)
	var datasets []*pb.Dataset
	if err := s.storage.List(ctx, (&pb.Dataset{}).ProtoReflect().Descriptor(), storage.ListOptions{Prefix: prefix}, func(obj proto.Message) error {
		ds := proto.Clone(obj).(*pb.Dataset)
		datasets = append(datasets, ds)
		return nil
	}); err != nil {
		return nil, err
	}

	return &pb.ListDatasetsResponse{
		Datasets: datasets,
	}, nil
}
