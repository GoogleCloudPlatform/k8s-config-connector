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
	"sort"
	"strconv"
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

type authTokenName struct {
	Project       *projects.ProjectData
	Location      string
	Instance      string
	TokenAuthUser string
	AuthToken     string
}

func (n *authTokenName) String() string {
	return fmt.Sprintf("projects/%s/locations/%s/instances/%s/tokenAuthUsers/%s/authTokens/%s",
		n.Project.ID, n.Location, n.Instance, n.TokenAuthUser, n.AuthToken)
}

func (n *authTokenName) TokenAuthUserName() string {
	return fmt.Sprintf("projects/%s/locations/%s/instances/%s/tokenAuthUsers/%s",
		n.Project.ID, n.Location, n.Instance, n.TokenAuthUser)
}

func (n *authTokenName) InstanceName() string {
	return fmt.Sprintf("projects/%s/locations/%s/instances/%s",
		n.Project.ID, n.Location, n.Instance)
}

func (r *instanceServer) parseAuthTokenName(name string) (*authTokenName, error) {
	tokens := strings.Split(name, "/")

	if len(tokens) == 10 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "instances" && tokens[6] == "tokenAuthUsers" && tokens[8] == "authTokens" {
		project, err := r.Projects.GetProjectByIDOrNumber(tokens[1])
		if err != nil {
			return nil, err
		}

		name := &authTokenName{
			Project:       project,
			Location:      tokens[3],
			Instance:      tokens[5],
			TokenAuthUser: tokens[7],
			AuthToken:     tokens[9],
		}

		return name, nil
	}

	return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
}

func parseVersionNumber(name string) int {
	idx := strings.LastIndex(name, "/version-")
	if idx != -1 {
		v, err := strconv.Atoi(name[idx+len("/version-"):])
		if err == nil {
			return v
		}
	}
	return 0
}

func (r *instanceServer) GetAuthToken(ctx context.Context, req *pb.GetAuthTokenRequest) (*pb.AuthToken, error) {
	name, err := r.parseAuthTokenName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.AuthToken{}
	if err := r.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	return proto.Clone(obj).(*pb.AuthToken), nil
}

func (r *instanceServer) ListAuthTokens(ctx context.Context, req *pb.ListAuthTokensRequest) (*pb.ListAuthTokensResponse, error) {
	userName, err := r.parseTokenAuthUserName(req.GetParent())
	if err != nil {
		return nil, err
	}

	userObj := &pb.TokenAuthUser{}
	if err := r.storage.Get(ctx, userName.String(), userObj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", userName.String())
		}
		return nil, err
	}

	parentPrefix := userName.String() + "/authTokens/"

	var tokens []*pb.AuthToken
	findKind := (&pb.AuthToken{}).ProtoReflect().Descriptor()
	if err := r.storage.List(ctx, findKind, storage.ListOptions{
		Prefix: parentPrefix,
	}, func(obj proto.Message) error {
		tokens = append(tokens, proto.Clone(obj).(*pb.AuthToken))
		return nil
	}); err != nil {
		return nil, err
	}

	sort.Slice(tokens, func(i, j int) bool {
		vi := parseVersionNumber(tokens[i].GetName())
		vj := parseVersionNumber(tokens[j].GetName())
		if vi != vj {
			return vi < vj
		}
		return tokens[i].GetName() < tokens[j].GetName()
	})

	return &pb.ListAuthTokensResponse{
		AuthTokens: tokens,
	}, nil
}

func (r *instanceServer) AddAuthToken(ctx context.Context, req *pb.AddAuthTokenRequest) (*longrunning.Operation, error) {
	userName, err := r.parseTokenAuthUserName(req.GetTokenAuthUser())
	if err != nil {
		return nil, err
	}

	userObj := &pb.TokenAuthUser{}
	if err := r.storage.Get(ctx, userName.String(), userObj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", userName.String())
		}
		return nil, err
	}

	highestVersion := 0
	parentPrefix := userName.String() + "/authTokens/"
	findKind := (&pb.AuthToken{}).ProtoReflect().Descriptor()
	if err := r.storage.List(ctx, findKind, storage.ListOptions{
		Prefix: parentPrefix,
	}, func(obj proto.Message) error {
		t := obj.(*pb.AuthToken)
		v := parseVersionNumber(t.GetName())
		if v > highestVersion {
			highestVersion = v
		}
		return nil
	}); err != nil {
		return nil, err
	}
	nextVersion := fmt.Sprintf("version-%d", highestVersion+1)

	now := time.Now()
	tokenName := fmt.Sprintf("%s/authTokens/%s", userName.String(), nextVersion)
	obj := &pb.AuthToken{
		Name:       tokenName,
		Token:      uuid.New().String(),
		CreateTime: timestamppb.New(now),
		State:      pb.AuthToken_ACTIVE,
	}

	if err := r.storage.Create(ctx, tokenName, obj); err != nil {
		return nil, err
	}

	metadata := &pb.OperationMetadata{
		ApiVersion: "v1",
		CreateTime: timestamppb.New(now),
		Target:     userName.String(),
		Verb:       "update",
	}
	prefix := fmt.Sprintf("projects/%s/locations/%s", userName.Project.ID, userName.Location)
	return r.operations.StartLRO(ctx, prefix, metadata, func() (proto.Message, error) {
		metadata.EndTime = timestamppb.Now()

		latestUser := &pb.TokenAuthUser{}
		if err := r.storage.Get(ctx, userName.String(), latestUser); err != nil {
			return nil, err
		}

		retObj := proto.Clone(latestUser).(*pb.TokenAuthUser)
		return retObj, nil
	})
}

func (r *instanceServer) DeleteAuthToken(ctx context.Context, req *pb.DeleteAuthTokenRequest) (*longrunning.Operation, error) {
	name, err := r.parseAuthTokenName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	now := time.Now()

	obj := &pb.AuthToken{}
	if err := r.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	if err := r.storage.Delete(ctx, fqn, obj); err != nil {
		return nil, err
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
