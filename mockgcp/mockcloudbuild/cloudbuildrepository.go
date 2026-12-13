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

package mockcloudbuild

import (
	"context"
	"strings"

	pbv2 "cloud.google.com/go/cloudbuild/apiv2/cloudbuildpb"
	"cloud.google.com/go/longrunning/autogen/longrunningpb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/fields"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func (s *CloudBuildConnectionServer) GetRepository(ctx context.Context, req *pbv2.GetRepositoryRequest) (*pbv2.Repository, error) {
	name, err := s.parseRepositoryName(req.GetName())
	if err != nil {
		return nil, err
	}
	fqn := name.String()

	obj := &pbv2.Repository{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}
	return obj, nil
}

func (s *CloudBuildConnectionServer) CreateRepository(ctx context.Context, req *pbv2.CreateRepositoryRequest) (*longrunningpb.Operation, error) {
	reqName := req.GetParent() + "/repositories/" + req.GetRepositoryId()
	name, err := s.parseRepositoryName(reqName)
	if err != nil {
		return nil, err
	}
	fqn := name.String()
	now := timestamppb.Now()

	obj := proto.Clone(req.GetRepository()).(*pbv2.Repository)
	obj.Name = fqn
	obj.CreateTime = now
	obj.UpdateTime = now
	obj.Etag = fields.ComputeWeakEtag(obj)

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	metadata := &pbv2.OperationMetadata{
		ApiVersion: "v2",
		CreateTime: now,
		Target:     fqn,
		Verb:       "create",
	}
	return s.operations.StartLRO(ctx, name.LocationParent(), metadata, func() (proto.Message, error) {
		return obj, nil
	})
}

func (s *CloudBuildConnectionServer) DeleteRepository(ctx context.Context, req *pbv2.DeleteRepositoryRequest) (*longrunningpb.Operation, error) {
	name, err := s.parseRepositoryName(req.GetName())
	if err != nil {
		return nil, err
	}
	fqn := name.String()
	now := timestamppb.Now()

	oldObj := &pbv2.Repository{}
	if err := s.storage.Delete(ctx, fqn, oldObj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	metadata := &pbv2.OperationMetadata{
		ApiVersion: "v2",
		CreateTime: now,
		Target:     fqn,
		Verb:       "delete",
	}
	return s.operations.StartLRO(ctx, name.LocationParent(), metadata, func() (proto.Message, error) {
		return &emptypb.Empty{}, nil
	})
}

func (s *CloudBuildConnectionServer) ListRepositories(ctx context.Context, req *pbv2.ListRepositoriesRequest) (*pbv2.ListRepositoriesResponse, error) {
	parent := req.GetParent()

	response := &pbv2.ListRepositoriesResponse{}
	repositoryKind := (&pbv2.Repository{}).ProtoReflect().Descriptor()
	if err := s.storage.List(ctx, repositoryKind, storage.ListOptions{
		Prefix: parent + "/repositories",
	}, func(obj proto.Message) error {
		repository := obj.(*pbv2.Repository)
		response.Repositories = append(response.Repositories, repository)
		return nil
	}); err != nil {
		return nil, err
	}

	return response, nil
}

type repositoryName struct {
	Project      *projects.ProjectData
	Location     string
	ConnectionID string
	RepositoryID string
}

func (n *repositoryName) String() string {
	return n.Parent() + "/repositories/" + n.RepositoryID
}

func (n *repositoryName) Parent() string {
	return "projects/" + n.Project.ID + "/locations/" + n.Location + "/connections/" + n.ConnectionID
}

func (n *repositoryName) LocationParent() string {
	return "projects/" + n.Project.ID + "/locations/" + n.Location
}

func (s *MockService) parseRepositoryName(name string) (*repositoryName, error) {
	tokens := strings.Split(name, "/")

	if len(tokens) == 8 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "connections" && tokens[6] == "repositories" {
		project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
		if err != nil {
			return nil, err
		}
		rn := &repositoryName{
			Project:      project,
			Location:     tokens[3],
			ConnectionID: tokens[5],
			RepositoryID: tokens[7],
		}
		return rn, nil
	} else {
		return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
	}
}
