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
	"strconv"
	"strings"
	"time"

	pb "cloud.google.com/go/redis/cluster/apiv1/clusterpb"
	"github.com/google/uuid"
	"google.golang.org/genproto/googleapis/longrunning"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
)

type authTokenName struct {
	TokenAuthUser *tokenAuthUserName
	AuthToken     string
}

func (n *authTokenName) String() string {
	return n.TokenAuthUser.String() + "/authTokens/" + n.AuthToken
}

func (r *clusterServer) parseAuthTokenName(name string) (*authTokenName, error) {
	tokens := strings.Split(name, "/")

	if len(tokens) == 10 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "clusters" && tokens[6] == "tokenAuthUsers" && tokens[8] == "authTokens" {
		userName, err := r.parseTokenAuthUserName(strings.Join(tokens[:8], "/"))
		if err != nil {
			return nil, err
		}

		return &authTokenName{
			TokenAuthUser: userName,
			AuthToken:     tokens[9],
		}, nil
	}

	return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
}

func (r *clusterServer) GetAuthToken(ctx context.Context, req *pb.GetAuthTokenRequest) (*pb.AuthToken, error) {
	name, err := r.parseAuthTokenName(req.GetName())
	if err != nil {
		return nil, err
	}

	clusterObj := &pb.Cluster{}
	if err := r.storage.Get(ctx, name.TokenAuthUser.ClusterName(), clusterObj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", name.TokenAuthUser.ClusterName())
		}
		return nil, err
	}

	userObj := &pb.TokenAuthUser{}
	if err := r.storage.Get(ctx, name.TokenAuthUser.String(), userObj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", name.TokenAuthUser.String())
		}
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

	return proto.CloneOf(obj), nil
}

func (r *clusterServer) ListAuthTokens(ctx context.Context, req *pb.ListAuthTokensRequest) (*pb.ListAuthTokensResponse, error) {
	userName, err := r.parseTokenAuthUserName(req.GetParent())
	if err != nil {
		return nil, err
	}

	clusterObj := &pb.Cluster{}
	if err := r.storage.Get(ctx, userName.ClusterName(), clusterObj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", userName.ClusterName())
		}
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
		tokens = append(tokens, obj.(*pb.AuthToken))
		return nil
	}); err != nil {
		return nil, err
	}

	return &pb.ListAuthTokensResponse{
		AuthTokens: tokens,
	}, nil
}

func (r *clusterServer) AddAuthToken(ctx context.Context, req *pb.AddAuthTokenRequest) (*longrunning.Operation, error) {
	userName, err := r.parseTokenAuthUserName(req.GetTokenAuthUser())
	if err != nil {
		return nil, err
	}

	clusterObj := &pb.Cluster{}
	if err := r.storage.Get(ctx, userName.ClusterName(), clusterObj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", userName.ClusterName())
		}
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
	var existingTokens []*pb.AuthToken
	findKind := (&pb.AuthToken{}).ProtoReflect().Descriptor()
	if err := r.storage.List(ctx, findKind, storage.ListOptions{
		Prefix: parentPrefix,
	}, func(obj proto.Message) error {
		existingTokens = append(existingTokens, obj.(*pb.AuthToken))
		return nil
	}); err != nil {
		return nil, err
	}

	maxVersion := 0
	for _, tok := range existingTokens {
		parts := strings.Split(tok.GetName(), "/")
		tokenID := parts[len(parts)-1]
		if strings.HasPrefix(tokenID, "version-") {
			if num, err := strconv.Atoi(strings.TrimPrefix(tokenID, "version-")); err == nil {
				if num > maxVersion {
					maxVersion = num
				}
			}
		}
	}

	tokenID := fmt.Sprintf("version-%d", maxVersion+1)
	fqn := fmt.Sprintf("%s/authTokens/%s", userName.String(), tokenID)

	now := time.Now()
	tokenObj := &pb.AuthToken{
		Name:       fqn,
		State:      pb.AuthToken_ACTIVE,
		CreateTime: timestamppb.New(now),
		Token:      uuid.New().String(),
	}

	if err := r.storage.Create(ctx, fqn, tokenObj); err != nil {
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

		return proto.CloneOf(latestUser), nil
	})
}

func (r *clusterServer) DeleteAuthToken(ctx context.Context, req *pb.DeleteAuthTokenRequest) (*longrunning.Operation, error) {
	name, err := r.parseAuthTokenName(req.GetName())
	if err != nil {
		return nil, err
	}

	clusterObj := &pb.Cluster{}
	if err := r.storage.Get(ctx, name.TokenAuthUser.ClusterName(), clusterObj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", name.TokenAuthUser.ClusterName())
		}
		return nil, err
	}

	userObj := &pb.TokenAuthUser{}
	if err := r.storage.Get(ctx, name.TokenAuthUser.String(), userObj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", name.TokenAuthUser.String())
		}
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

	parentPrefix := name.TokenAuthUser.String() + "/authTokens/"
	var activeTokens int
	findKind := (&pb.AuthToken{}).ProtoReflect().Descriptor()
	if err := r.storage.List(ctx, findKind, storage.ListOptions{
		Prefix: parentPrefix,
	}, func(t proto.Message) error {
		tok := t.(*pb.AuthToken)
		if tok.GetState() == pb.AuthToken_ACTIVE {
			activeTokens++
		}
		return nil
	}); err != nil {
		return nil, err
	}

	if activeTokens < 2 {
		return nil, status.Errorf(codes.FailedPrecondition, "number of active auth tokens for tokenauthuser %s should be at least 2 before deletion", name.TokenAuthUser.String())
	}

	now := time.Now()

	if err := r.storage.Delete(ctx, fqn, obj); err != nil {
		return nil, err
	}

	metadata := &pb.OperationMetadata{
		ApiVersion: "v1",
		CreateTime: timestamppb.New(now),
		Target:     fqn,
		Verb:       "delete",
	}
	prefix := fmt.Sprintf("projects/%s/locations/%s", name.TokenAuthUser.Project.ID, name.TokenAuthUser.Location)
	return r.operations.StartLRO(ctx, prefix, metadata, func() (proto.Message, error) {
		metadata.EndTime = timestamppb.Now()
		return &emptypb.Empty{}, nil
	})
}
