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

package mockredis

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"google.golang.org/genproto/googleapis/longrunning"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "cloud.google.com/go/redis/cluster/apiv1/clusterpb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
)

type tokenAuthUserName struct {
	Project  *projects.ProjectData
	Location string
	Cluster  string
	Name     string
}

func (n *tokenAuthUserName) String() string {
	return "projects/" + n.Project.ID + "/locations/" + n.Location + "/clusters/" + n.Cluster + "/tokenAuthUsers/" + n.Name
}

func (n *tokenAuthUserName) ClusterName() string {
	return "projects/" + n.Project.ID + "/locations/" + n.Location + "/clusters/" + n.Cluster
}

func (r *clusterServer) parseTokenAuthUserName(name string) (*tokenAuthUserName, error) {
	tokens := strings.Split(name, "/")

	if len(tokens) == 8 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "clusters" && tokens[6] == "tokenAuthUsers" {
		project, err := r.Projects.GetProjectByID(tokens[1])
		if err != nil {
			return nil, err
		}

		name := &tokenAuthUserName{
			Project:  project,
			Location: tokens[3],
			Cluster:  tokens[5],
			Name:     tokens[7],
		}

		return name, nil
	}

	return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
}

func (r *clusterServer) GetTokenAuthUser(ctx context.Context, req *pb.GetTokenAuthUserRequest) (*pb.TokenAuthUser, error) {
	name, err := r.parseTokenAuthUserName(req.GetName())
	if err != nil {
		return nil, err
	}

	clusterObj := &pb.Cluster{}
	if err := r.storage.Get(ctx, name.ClusterName(), clusterObj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", name.ClusterName())
		}
		return nil, err
	}

	fqn := name.String()

	obj := &pb.TokenAuthUser{}
	if err := r.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	return proto.CloneOf(obj), nil
}

func (r *clusterServer) AddTokenAuthUser(ctx context.Context, req *pb.AddTokenAuthUserRequest) (*longrunning.Operation, error) {
	clusterName, err := r.parseClusterName(req.GetCluster())
	if err != nil {
		return nil, err
	}

	clusterObj := &pb.Cluster{}
	if err := r.storage.Get(ctx, clusterName.String(), clusterObj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", clusterName.String())
		}
		return nil, err
	}

	if req.GetTokenAuthUser() == "" {
		return nil, status.Errorf(codes.InvalidArgument, "token_auth_user is required")
	}

	fqn := fmt.Sprintf("%s/tokenAuthUsers/%s", clusterName.String(), req.GetTokenAuthUser())

	now := time.Now()

	obj := &pb.TokenAuthUser{
		Name:  fqn,
		State: pb.TokenAuthUser_ACTIVE,
	}

	if err := r.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	tokenFQN := fmt.Sprintf("%s/authTokens/version-1", fqn)
	tokenObj := &pb.AuthToken{
		Name:       tokenFQN,
		State:      pb.AuthToken_ACTIVE,
		CreateTime: timestamppb.New(now),
		Token:      uuid.New().String(),
	}
	if err := r.storage.Create(ctx, tokenFQN, tokenObj); err != nil {
		return nil, err
	}

	metadata := &pb.OperationMetadata{
		ApiVersion: "v1",
		CreateTime: timestamppb.New(now),
		Target:     clusterName.String(),
		Verb:       "update",
	}
	prefix := fmt.Sprintf("projects/%s/locations/%s", clusterName.Project.ID, clusterName.Location)
	return r.operations.StartLRO(ctx, prefix, metadata, func() (proto.Message, error) {
		metadata.EndTime = timestamppb.Now()

		latestCluster := &pb.Cluster{}
		if err := r.storage.Get(ctx, clusterName.String(), latestCluster); err != nil {
			return nil, err
		}

		retObj := proto.CloneOf(latestCluster)
		retObj.PscConfigs = nil
		retObj.ImportSources = nil
		return retObj, nil
	})
}

func (r *clusterServer) DeleteTokenAuthUser(ctx context.Context, req *pb.DeleteTokenAuthUserRequest) (*longrunning.Operation, error) {
	name, err := r.parseTokenAuthUserName(req.GetName())
	if err != nil {
		return nil, err
	}

	clusterObj := &pb.Cluster{}
	if err := r.storage.Get(ctx, name.ClusterName(), clusterObj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", name.ClusterName())
		}
		return nil, err
	}

	fqn := name.String()

	now := time.Now()

	obj := &pb.TokenAuthUser{}
	if err := r.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	if err := r.storage.Delete(ctx, fqn, obj); err != nil {
		return nil, err
	}

	// Delete any child auth tokens
	parentPrefix := fqn + "/authTokens/"
	var toDelete []*pb.AuthToken
	findTokenKind := (&pb.AuthToken{}).ProtoReflect().Descriptor()
	if err := r.storage.List(ctx, findTokenKind, storage.ListOptions{
		Prefix: parentPrefix,
	}, func(tokenMsg proto.Message) error {
		tok := tokenMsg.(*pb.AuthToken)
		toDelete = append(toDelete, tok)
		return nil
	}); err != nil {
		return nil, err
	}
	for _, tok := range toDelete {
		if err := r.storage.Delete(ctx, tok.GetName(), tok); err != nil {
			return nil, err
		}
	}

	metadata := &pb.OperationMetadata{
		ApiVersion: "v1",
		CreateTime: timestamppb.New(now),
		Target:     fqn,
		Verb:       "delete",
	}
	prefix := fmt.Sprintf("projects/%s/locations/%s", name.Project.ID, name.Location)
	return r.operations.StartLRO(ctx, prefix, metadata, func() (proto.Message, error) {
		metadata.EndTime = timestamppb.Now()
		return &emptypb.Empty{}, nil
	})
}

func (r *clusterServer) ListTokenAuthUsers(ctx context.Context, req *pb.ListTokenAuthUsersRequest) (*pb.ListTokenAuthUsersResponse, error) {
	clusterName, err := r.parseClusterName(req.GetParent())
	if err != nil {
		return nil, err
	}

	clusterObj := &pb.Cluster{}
	if err := r.storage.Get(ctx, clusterName.String(), clusterObj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", clusterName.String())
		}
		return nil, err
	}

	parentPrefix := clusterName.String() + "/tokenAuthUsers/"

	var users []*pb.TokenAuthUser
	findKind := (&pb.TokenAuthUser{}).ProtoReflect().Descriptor()
	if err := r.storage.List(ctx, findKind, storage.ListOptions{
		Prefix: parentPrefix,
	}, func(obj proto.Message) error {
		users = append(users, obj.(*pb.TokenAuthUser))
		return nil
	}); err != nil {
		return nil, err
	}

	return &pb.ListTokenAuthUsersResponse{
		TokenAuthUsers: users,
	}, nil
}
