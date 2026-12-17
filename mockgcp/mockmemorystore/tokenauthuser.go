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

package mockmemorystore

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

	pb "cloud.google.com/go/memorystore/apiv1/memorystorepb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
	"github.com/google/uuid"
)

type tokenAuthUserName struct {
	Project  *projects.ProjectData
	Location string
	Instance string
	Name     string
}

func (n *tokenAuthUserName) String() string {
	return "projects/" + n.Project.ID + "/locations/" + n.Location + "/instances/" + n.Instance + "/tokenAuthUsers/" + n.Name
}

func (n *tokenAuthUserName) InstanceName() string {
	return "projects/" + n.Project.ID + "/locations/" + n.Location + "/instances/" + n.Instance
}

func (r *instanceServer) parseTokenAuthUserName(name string) (*tokenAuthUserName, error) {
	tokens := strings.Split(name, "/")

	if len(tokens) == 8 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "instances" && tokens[6] == "tokenAuthUsers" {
		project, err := r.Projects.GetProjectByIDOrNumber(tokens[1])
		if err != nil {
			return nil, err
		}

		name := &tokenAuthUserName{
			Project:  project,
			Location: tokens[3],
			Instance: tokens[5],
			Name:     tokens[7],
		}

		return name, nil
	}

	return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
}

func (r *instanceServer) GetTokenAuthUser(ctx context.Context, req *pb.GetTokenAuthUserRequest) (*pb.TokenAuthUser, error) {
	name, err := r.parseTokenAuthUserName(req.GetName())
	if err != nil {
		return nil, err
	}

	instanceObj := &pb.Instance{}
	if err := r.storage.Get(ctx, name.InstanceName(), instanceObj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", name.InstanceName())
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

func (r *instanceServer) AddTokenAuthUser(ctx context.Context, req *pb.AddTokenAuthUserRequest) (*longrunning.Operation, error) {
	instanceName, err := r.parseInstanceName(req.GetInstance())
	if err != nil {
		return nil, err
	}

	instanceObj := &pb.Instance{}
	if err := r.storage.Get(ctx, instanceName.String(), instanceObj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", instanceName.String())
		}
		return nil, err
	}

	if req.GetTokenAuthUser() == "" {
		return nil, status.Errorf(codes.InvalidArgument, "token_auth_user is required")
	}

	fqn := fmt.Sprintf("%s/tokenAuthUsers/%s", instanceName.String(), req.GetTokenAuthUser())

	now := time.Now()

	obj := &pb.TokenAuthUser{
		Name:  fqn,
		State: pb.TokenAuthUser_ACTIVE,
	}

	if err := r.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	// Real GCP Memorystore automatically generates an initial auth token (version-1) when a token auth user is created.
	token1 := &pb.AuthToken{
		Name:       fmt.Sprintf("%s/authTokens/version-1", fqn),
		Token:      uuid.New().String(),
		CreateTime: timestamppb.New(now),
		State:      pb.AuthToken_ACTIVE,
	}
	if err := r.storage.Create(ctx, token1.Name, token1); err != nil {
		return nil, err
	}

	metadata := &pb.OperationMetadata{
		ApiVersion: "v1",
		CreateTime: timestamppb.New(now),
		Target:     instanceName.String(),
		Verb:       "update",
	}
	prefix := fmt.Sprintf("projects/%s/locations/%s", instanceName.Project.ID, instanceName.Location)
	return r.operations.StartLRO(ctx, prefix, metadata, func() (proto.Message, error) {
		metadata.EndTime = timestamppb.Now()

		latestInstance := &pb.Instance{}
		if err := r.storage.Get(ctx, instanceName.String(), latestInstance); err != nil {
			return nil, err
		}

		retObj := proto.CloneOf(latestInstance)
		return retObj, nil
	})
}

func (r *instanceServer) DeleteTokenAuthUser(ctx context.Context, req *pb.DeleteTokenAuthUserRequest) (*longrunning.Operation, error) {
	name, err := r.parseTokenAuthUserName(req.GetName())
	if err != nil {
		return nil, err
	}

	instanceObj := &pb.Instance{}
	if err := r.storage.Get(ctx, name.InstanceName(), instanceObj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", name.InstanceName())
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

	// Delete all child auth tokens for this user
	tokenPrefix := fqn + "/authTokens/"
	var tokenNames []string
	findKind := (&pb.AuthToken{}).ProtoReflect().Descriptor()
	if err := r.storage.List(ctx, findKind, storage.ListOptions{
		Prefix: tokenPrefix,
	}, func(tokenObj proto.Message) error {
		tokenNames = append(tokenNames, tokenObj.(*pb.AuthToken).GetName())
		return nil
	}); err == nil {
		for _, name := range tokenNames {
			_ = r.storage.Delete(ctx, name, &pb.AuthToken{})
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

func (r *instanceServer) ListTokenAuthUsers(ctx context.Context, req *pb.ListTokenAuthUsersRequest) (*pb.ListTokenAuthUsersResponse, error) {
	instanceName, err := r.parseInstanceName(req.GetParent())
	if err != nil {
		return nil, err
	}

	instanceObj := &pb.Instance{}
	if err := r.storage.Get(ctx, instanceName.String(), instanceObj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", instanceName.String())
		}
		return nil, err
	}

	parentPrefix := instanceName.String() + "/tokenAuthUsers/"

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
