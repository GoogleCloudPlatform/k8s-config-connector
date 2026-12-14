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

package mockdeveloperconnect

import (
	"context"
	"strings"

	"google.golang.org/genproto/googleapis/longrunning"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "cloud.google.com/go/developerconnect/apiv1/developerconnectpb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
)

func (s *DeveloperConnectServer) GetGitRepositoryLink(ctx context.Context, req *pb.GetGitRepositoryLinkRequest) (*pb.GitRepositoryLink, error) {
	name, err := s.parseGitRepositoryLinkName(req.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.GitRepositoryLink{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	return obj, nil
}

func (s *DeveloperConnectServer) CreateGitRepositoryLink(ctx context.Context, req *pb.CreateGitRepositoryLinkRequest) (*longrunning.Operation, error) {
	gitRepositoryLinkID := req.GitRepositoryLinkId
	if gitRepositoryLinkID == "" {
		tokens := strings.Split(req.GetGitRepositoryLink().GetName(), "/")
		gitRepositoryLinkID = tokens[len(tokens)-1]
	}
	reqName := req.Parent + "/gitRepositoryLinks/" + gitRepositoryLinkID
	name, err := s.parseGitRepositoryLinkName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := proto.Clone(req.GitRepositoryLink).(*pb.GitRepositoryLink)
	obj.Name = fqn

	now := timestamppb.Now()
	obj.CreateTime = now
	obj.UpdateTime = now

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	metadata := constructOperationMetadata(fqn, "create")
	return s.operations.StartLRO(ctx, "projects/"+name.Project.ID+"/locations/"+name.Location, metadata, func() (proto.Message, error) {
		result := proto.Clone(obj).(*pb.GitRepositoryLink)
		metadata.EndTime = timestamppb.Now()
		return result, nil
	})
}

func (s *DeveloperConnectServer) DeleteGitRepositoryLink(ctx context.Context, req *pb.DeleteGitRepositoryLinkRequest) (*longrunning.Operation, error) {
	name, err := s.parseGitRepositoryLinkName(req.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.GitRepositoryLink{}
	if err := s.storage.Delete(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	metadata := constructOperationMetadata(fqn, "delete")
	return s.operations.StartLRO(ctx, "projects/"+name.Project.ID+"/locations/"+name.Location, metadata, func() (proto.Message, error) {
		metadata.EndTime = timestamppb.Now()
		return &emptypb.Empty{}, nil
	})
}

func (s *DeveloperConnectServer) ListGitRepositoryLinks(ctx context.Context, req *pb.ListGitRepositoryLinksRequest) (*pb.ListGitRepositoryLinksResponse, error) {
	response := &pb.ListGitRepositoryLinksResponse{}
	findPrefix := req.Parent + "/gitRepositoryLinks/"
	kind := (&pb.GitRepositoryLink{}).ProtoReflect().Descriptor()
	if err := s.storage.List(ctx, kind, storage.ListOptions{
		Prefix: findPrefix,
	}, func(obj proto.Message) error {
		item := obj.(*pb.GitRepositoryLink)
		response.GitRepositoryLinks = append(response.GitRepositoryLinks, item)
		return nil
	}); err != nil {
		return nil, err
	}
	return response, nil
}
