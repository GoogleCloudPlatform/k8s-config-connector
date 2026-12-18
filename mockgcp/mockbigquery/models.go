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

package mockbigquery

import (
	"context"
	"net/http"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/httpmux"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	pb "github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/generated/mockgcp/cloud/bigquery/v2"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
	"github.com/golang/protobuf/ptypes/empty"
)

type modelsServer struct {
	*MockService
	pb.UnimplementedModelsServerServer
}

func (s *modelsServer) GetModel(ctx context.Context, req *pb.GetModelRequest) (*pb.Model, error) {
	name, err := s.buildModelName(req.GetProjectId(), req.GetDatasetId(), req.GetModelId())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.Model{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Not found: Model %s:%s.%s", name.Project.ID, name.DatasetID, name.ModelID)
		}
		return nil, err
	}

	return obj, nil
}

func (s *modelsServer) PatchModel(ctx context.Context, req *pb.PatchModelRequest) (*pb.Model, error) {
	name, err := s.buildModelName(req.GetProjectId(), req.GetDatasetId(), req.GetModelId())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	existing := &pb.Model{}
	if err := s.storage.Get(ctx, fqn, existing); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Not found: Model %s:%s.%s", name.Project.ID, name.DatasetID, name.ModelID)
		}
		return nil, err
	}

	now := time.Now()
	updated := proto.CloneOf(existing)
	updated.LastModifiedTime = PtrTo(now.UnixMilli())

	patch := req.GetModel()
	if patch != nil {
		if patch.Description != nil {
			updated.Description = patch.Description
		}
		if patch.FriendlyName != nil {
			updated.FriendlyName = patch.FriendlyName
		}
		if patch.Labels != nil {
			updated.Labels = patch.Labels
		}
		if patch.ExpirationTime != nil {
			updated.ExpirationTime = patch.ExpirationTime
		}
		if patch.EncryptionConfiguration != nil {
			updated.EncryptionConfiguration = patch.EncryptionConfiguration
		}
	}

	updated.Etag = PtrTo(computeEtag(updated))

	if err := s.storage.Update(ctx, fqn, updated); err != nil {
		return nil, err
	}

	// In real GCP, PATCH returns the updated model, but Location is not returned on PATCH responses.
	resp := proto.CloneOf(updated)
	resp.Location = nil

	return resp, nil
}

func (s *modelsServer) DeleteModel(ctx context.Context, req *pb.DeleteModelRequest) (*empty.Empty, error) {
	name, err := s.buildModelName(req.GetProjectId(), req.GetDatasetId(), req.GetModelId())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	deleted := &pb.Model{}
	if err := s.storage.Delete(ctx, fqn, deleted); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Not found: Model %s:%s.%s", name.Project.ID, name.DatasetID, name.ModelID)
		}
		return nil, err
	}

	httpmux.SetStatusCode(ctx, http.StatusNoContent)
	return &empty.Empty{}, nil
}

func (s *modelsServer) ListModels(ctx context.Context, req *pb.ListModelsRequest) (*pb.ListModelsResponse, error) {
	datasetName, err := s.buildDatasetName(req.GetProjectId(), req.GetDatasetId())
	if err != nil {
		return nil, err
	}
	if err := s.storage.Get(ctx, datasetName.String(), &pb.Dataset{}); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Not found: Dataset %s:%s", datasetName.Project.ID, datasetName.DatasetID)
		}
		return nil, err
	}

	resp := &pb.ListModelsResponse{}
	maxResults := req.GetMaxResults()
	prefix := datasetName.String() + "/models/"
	if err := s.storage.List(ctx, (&pb.Model{}).ProtoReflect().Descriptor(), storage.ListOptions{
		Prefix: prefix,
	}, func(obj proto.Message) error {
		if maxResults > 0 && int32(len(resp.Models)) >= maxResults {
			return nil
		}
		resp.Models = append(resp.Models, proto.CloneOf(obj.(*pb.Model)))
		return nil
	}); err != nil {
		return nil, err
	}

	return resp, nil
}

type modelName struct {
	Project   *projects.ProjectData
	DatasetID string
	ModelID   string
}

func (n *modelName) String() string {
	return "projects/" + n.Project.ID + "/datasets/" + n.DatasetID + "/models/" + n.ModelID
}

func (s *MockService) buildModelName(projectName string, datasetID string, modelID string) (*modelName, error) {
	project, err := s.Projects.GetProjectByID(projectName)
	if err != nil {
		return nil, err
	}

	return &modelName{
		Project:   project,
		DatasetID: datasetID,
		ModelID:   modelID,
	}, nil
}
