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
// proto.service: google.cloud.aiplatform.v1beta1.IndexService
// proto.message: google.cloud.aiplatform.v1beta1.Index

package mockaiplatform

import (
	"context"
	"crypto/rand"
	"fmt"
	"math/big"
	"strings"
	"time"

	longrunning "google.golang.org/genproto/googleapis/longrunning"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "cloud.google.com/go/aiplatform/apiv1beta1/aiplatformpb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
)

type indexService struct {
	*MockService
	pb.UnimplementedIndexServiceServer
}

func (s *indexService) GetIndex(ctx context.Context, req *pb.GetIndexRequest) (*pb.Index, error) {
	name, err := s.parseIndexName(req.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.Index{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		return nil, err
	}

	return obj, nil
}

func (s *indexService) CreateIndex(ctx context.Context, req *pb.CreateIndexRequest) (*longrunning.Operation, error) {
	parentName, err := s.parseIndexParent(req.Parent)
	if err != nil {
		return nil, err
	}

	n, err := rand.Int(rand.Reader, big.NewInt(1<<62))
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to generate random id: %v", err)
	}
	indexID := fmt.Sprintf("%d", n.Int64()+(1<<61))

	name := &IndexName{
		Project:  parentName.Project,
		Location: parentName.Location,
		IndexID:  indexID,
	}

	fqn := name.String()
	now := time.Now()

	obj := proto.CloneOf(req.Index)
	obj.Name = fqn
	obj.CreateTime = timestamppb.New(now)
	obj.UpdateTime = timestamppb.New(now)
	obj.Etag = computeEtag(obj)

	s.populateDefaultsForIndex(obj)

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	op := &pb.CreateIndexOperationMetadata{}
	op.GenericMetadata = &pb.GenericOperationMetadata{
		CreateTime: timestamppb.New(now),
		UpdateTime: timestamppb.New(now),
	}
	opPrefix := fqn
	return s.operations.DoneLRO(ctx, opPrefix, op, obj)
}

func (s *indexService) populateDefaultsForIndex(obj *pb.Index) {
	if obj.IndexUpdateMethod == pb.Index_INDEX_UPDATE_METHOD_UNSPECIFIED {
		obj.IndexUpdateMethod = pb.Index_BATCH_UPDATE
	}
	if obj.MetadataSchemaUri == "" {
		obj.MetadataSchemaUri = "gs://google-cloud-aiplatform/schema/matchingengine/metadata/nearest_neighbor_search_1.0.0.yaml"
	}
	if obj.IndexStats == nil {
		obj.IndexStats = &pb.IndexStats{
			ShardsCount:  1,
			VectorsCount: 1,
		}
	}
	if obj.EncryptionSpec == nil {
		obj.EncryptionSpec = &pb.EncryptionSpec{}
	}
	s.cleanMetadata(obj)
}

func (s *indexService) cleanMetadata(obj *pb.Index) {
	if obj.Metadata == nil {
		return
	}
	st := obj.Metadata.GetStructValue()
	if st == nil {
		return
	}
	// On real GCP, contentsDeltaUri and isCompleteOverwrite are ingestion parameters and not stored in GET metadata
	delete(st.Fields, "contentsDeltaUri")
	delete(st.Fields, "isCompleteOverwrite")

	// In config.algorithmConfig, bruteForceConfig is omitted if null or empty, and leafNodeEmbeddingCount is serialized as string on real GCP
	if cfgVal, ok := st.Fields["config"]; ok && cfgVal.GetStructValue() != nil {
		cfg := cfgVal.GetStructValue()
		if algVal, ok := cfg.Fields["algorithmConfig"]; ok && algVal.GetStructValue() != nil {
			alg := algVal.GetStructValue()
			if bf, ok := alg.Fields["bruteForceConfig"]; ok {
				if _, isNull := bf.GetKind().(*structpb.Value_NullValue); isNull || bf.GetStructValue() == nil {
					delete(alg.Fields, "bruteForceConfig")
				}
			}
			if treeVal, ok := alg.Fields["treeAhConfig"]; ok && treeVal.GetStructValue() != nil {
				tree := treeVal.GetStructValue()
				if countVal, ok := tree.Fields["leafNodeEmbeddingCount"]; ok {
					if countVal.GetNumberValue() != 0 {
						tree.Fields["leafNodeEmbeddingCount"] = structpb.NewStringValue(fmt.Sprintf("%d", int64(countVal.GetNumberValue())))
					}
				}
			}
		}
	}
}

func (s *indexService) UpdateIndex(ctx context.Context, req *pb.UpdateIndexRequest) (*longrunning.Operation, error) {
	name, err := s.parseIndexName(req.GetIndex().GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	now := time.Now()

	obj := &pb.Index{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		return nil, err
	}

	updateMask := req.GetUpdateMask()
	if updateMask == nil {
		// Update all mutable fields
		if req.GetIndex().GetDisplayName() != "" {
			obj.DisplayName = req.GetIndex().GetDisplayName()
		}
		if req.GetIndex().GetDescription() != "" {
			obj.Description = req.GetIndex().GetDescription()
		}
		if req.GetIndex().GetLabels() != nil {
			obj.Labels = req.GetIndex().GetLabels()
		}
		if req.GetIndex().GetMetadata() != nil {
			obj.Metadata = req.GetIndex().GetMetadata()
		}
	} else {
		for _, path := range updateMask.Paths {
			switch path {
			case "":
				// An empty path in updateMask updates nothing on real GCP (updateMask=)
				continue
			case "displayName", "display_name":
				obj.DisplayName = req.GetIndex().GetDisplayName()
			case "description":
				obj.Description = req.GetIndex().GetDescription()
			case "labels":
				obj.Labels = req.GetIndex().GetLabels()
			case "metadata":
				obj.Metadata = req.GetIndex().GetMetadata()
			default:
				return nil, status.Errorf(codes.InvalidArgument, "field %q is not yet handled in mock", path)
			}
		}
	}

	s.cleanMetadata(obj)

	obj.UpdateTime = timestamppb.New(now)
	obj.Etag = computeEtag(obj)

	if err := s.storage.Update(ctx, fqn, obj); err != nil {
		return nil, err
	}

	op := &pb.UpdateIndexOperationMetadata{}
	op.GenericMetadata = &pb.GenericOperationMetadata{
		CreateTime: timestamppb.New(now),
		UpdateTime: timestamppb.New(now),
	}
	opPrefix := fqn
	return s.operations.DoneLRO(ctx, opPrefix, op, obj)
}

func (s *indexService) DeleteIndex(ctx context.Context, req *pb.DeleteIndexRequest) (*longrunning.Operation, error) {
	name, err := s.parseIndexName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	now := time.Now()

	deleted := &pb.Index{}
	if err := s.storage.Delete(ctx, fqn, deleted); err != nil {
		return nil, err
	}

	op := &pb.DeleteOperationMetadata{}
	op.GenericMetadata = &pb.GenericOperationMetadata{
		CreateTime: timestamppb.New(now),
		UpdateTime: timestamppb.New(now),
	}
	opPrefix := fqn
	return s.operations.DoneLRO(ctx, opPrefix, op, &emptypb.Empty{})
}

func (s *indexService) ListIndexes(ctx context.Context, req *pb.ListIndexesRequest) (*pb.ListIndexesResponse, error) {
	parentName, err := s.parseIndexParent(req.Parent)
	if err != nil {
		return nil, err
	}

	findPrefix := fmt.Sprintf("projects/%d/locations/%s/indexes/", parentName.Project.Number, parentName.Location)
	findPrefixID := fmt.Sprintf("projects/%s/locations/%s/indexes/", parentName.Project.ID, parentName.Location)

	var indexes []*pb.Index
	indexKind := (&pb.Index{}).ProtoReflect().Descriptor()
	if err := s.storage.List(ctx, indexKind, storage.ListOptions{}, func(obj proto.Message) error {
		idx := obj.(*pb.Index)
		if strings.HasPrefix(idx.GetName(), findPrefix) || strings.HasPrefix(idx.GetName(), findPrefixID) {
			result := proto.Clone(idx).(*pb.Index)
			s.populateDefaultsForIndex(result)
			indexes = append(indexes, result)
		}
		return nil
	}); err != nil {
		return nil, err
	}

	return &pb.ListIndexesResponse{
		Indexes: indexes,
	}, nil
}

type IndexName struct {
	Project  *projects.ProjectData
	Location string
	IndexID  string
}

func (n *IndexName) String() string {
	return fmt.Sprintf("projects/%d/locations/%s/indexes/%s", n.Project.Number, n.Location, n.IndexID)
}

type IndexParent struct {
	Project  *projects.ProjectData
	Location string
}

func (s *MockService) parseIndexParent(parent string) (*IndexParent, error) {
	tokens := strings.Split(parent, "/")

	if len(tokens) == 4 && tokens[0] == "projects" && tokens[2] == "locations" {
		projectName, err := projects.ParseProjectName(tokens[0] + "/" + tokens[1])
		if err != nil {
			return nil, err
		}
		project, err := s.Projects.GetProject(projectName)
		if err != nil {
			return nil, err
		}

		return &IndexParent{
			Project:  project,
			Location: tokens[3],
		}, nil
	}
	return nil, status.Errorf(codes.InvalidArgument, "parent %q is not valid", parent)
}

func (s *MockService) parseIndexName(name string) (*IndexName, error) {
	tokens := strings.Split(name, "/")

	if len(tokens) == 6 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "indexes" {
		projectName, err := projects.ParseProjectName(tokens[0] + "/" + tokens[1])
		if err != nil {
			return nil, err
		}
		project, err := s.Projects.GetProject(projectName)
		if err != nil {
			return nil, err
		}

		return &IndexName{
			Project:  project,
			Location: tokens[3],
			IndexID:  tokens[5],
		}, nil
	}
	return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
}
