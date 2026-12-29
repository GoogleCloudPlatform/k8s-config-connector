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

package mockoracledatabase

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
	apierrors "k8s.io/apimachinery/pkg/api/errors"

	pb "cloud.google.com/go/oracledatabase/apiv1/oracledatabasepb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
)

func (s *oracleDatabaseServer) GetDatabaseConnection(ctx context.Context, req *pb.GetDatabaseConnectionRequest) (*pb.DatabaseConnection, error) {
	name, err := s.parseDatabaseConnectionName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	obj := &pb.DatabaseConnection{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if apierrors.IsNotFound(err) {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	return obj, nil
}

func (s *oracleDatabaseServer) CreateDatabaseConnection(ctx context.Context, req *pb.CreateDatabaseConnectionRequest) (*longrunning.Operation, error) {
	reqName := req.GetParent() + "/databaseConnections/" + req.GetDatabaseConnectionId()
	name, err := s.parseDatabaseConnectionName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	now := time.Now()

	obj := proto.Clone(req.GetDatabaseConnection()).(*pb.DatabaseConnection)
	obj.Name = fqn
	obj.CreateTime = timestamppb.New(now)
	obj.UpdateTime = timestamppb.New(now)
	if obj.State == pb.DatabaseConnection_STATE_UNSPECIFIED {
		obj.State = pb.DatabaseConnection_ACTIVE
	}

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	lroMetadata := &pb.OperationMetadata{
		ApiVersion: "v1",
		CreateTime: timestamppb.New(now),
		Target:     fqn,
		Verb:       "create",
	}

	prefix := fmt.Sprintf("projects/%s/locations/%s", name.Project.ID, name.Location)
	return s.operations.StartLRO(ctx, prefix, lroMetadata, func() (proto.Message, error) {
		lroMetadata.EndTime = timestamppb.New(time.Now())
		return obj, nil
	})
}

func (s *oracleDatabaseServer) UpdateDatabaseConnection(ctx context.Context, req *pb.UpdateDatabaseConnectionRequest) (*longrunning.Operation, error) {
	reqObj := req.GetDatabaseConnection()
	if reqObj == nil {
		return nil, status.Errorf(codes.InvalidArgument, "database_connection is required")
	}

	name, err := s.parseDatabaseConnectionName(reqObj.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	now := time.Now()

	obj := &pb.DatabaseConnection{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if apierrors.IsNotFound(err) {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	paths := req.GetUpdateMask().GetPaths()
	if len(paths) == 0 {
		obj = proto.Clone(reqObj).(*pb.DatabaseConnection)
	} else {
		for _, path := range paths {
			switch path {
			case "labels":
				obj.Labels = reqObj.Labels
			case "password_secret_version", "passwordSecretVersion":
				obj.PasswordSecretVersion = reqObj.PasswordSecretVersion
			case "wallet_secret_version", "walletSecretVersion":
				obj.WalletSource = reqObj.WalletSource
			default:
				if strings.HasPrefix(path, "labels.") {
					key := strings.TrimPrefix(path, "labels.")
					if obj.Labels == nil {
						obj.Labels = make(map[string]string)
					}
					if reqObj.Labels != nil {
						if val, ok := reqObj.Labels[key]; ok {
							obj.Labels[key] = val
						} else {
							delete(obj.Labels, key)
						}
					} else {
						delete(obj.Labels, key)
					}
				} else {
					return nil, status.Errorf(codes.InvalidArgument, "field %q is not updatable", path)
				}
			}
		}
	}

	obj.UpdateTime = timestamppb.New(now)

	if err := s.storage.Update(ctx, fqn, obj); err != nil {
		return nil, err
	}

	lroMetadata := &pb.OperationMetadata{
		ApiVersion: "v1",
		CreateTime: timestamppb.New(now),
		Target:     fqn,
		Verb:       "update",
	}

	prefix := fmt.Sprintf("projects/%s/locations/%s", name.Project.ID, name.Location)
	return s.operations.StartLRO(ctx, prefix, lroMetadata, func() (proto.Message, error) {
		lroMetadata.EndTime = timestamppb.New(time.Now())
		return obj, nil
	})
}

func (s *oracleDatabaseServer) DeleteDatabaseConnection(ctx context.Context, req *pb.DeleteDatabaseConnectionRequest) (*longrunning.Operation, error) {
	name, err := s.parseDatabaseConnectionName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	now := time.Now()

	oldObj := &pb.DatabaseConnection{}
	if err := s.storage.Delete(ctx, fqn, oldObj); err != nil {
		if apierrors.IsNotFound(err) {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	lroMetadata := &pb.OperationMetadata{
		ApiVersion: "v1",
		CreateTime: timestamppb.New(now),
		Target:     fqn,
		Verb:       "delete",
	}

	prefix := fmt.Sprintf("projects/%s/locations/%s", name.Project.ID, name.Location)
	return s.operations.StartLRO(ctx, prefix, lroMetadata, func() (proto.Message, error) {
		lroMetadata.EndTime = timestamppb.New(time.Now())
		return &emptypb.Empty{}, nil
	})
}

func (s *oracleDatabaseServer) ListDatabaseConnections(ctx context.Context, req *pb.ListDatabaseConnectionsRequest) (*pb.ListDatabaseConnectionsResponse, error) {
	parent, err := s.parseDatabaseConnectionParent(req.GetParent())
	if err != nil {
		return nil, err
	}

	response := &pb.ListDatabaseConnectionsResponse{}
	prefix := parent.Parent() + "/databaseConnections/"
	findKind := (&pb.DatabaseConnection{}).ProtoReflect().Descriptor()
	if err := s.storage.List(ctx, findKind, storage.ListOptions{
		Prefix: prefix,
	}, func(obj proto.Message) error {
		item := obj.(*pb.DatabaseConnection)
		response.DatabaseConnections = append(response.DatabaseConnections, item)
		return nil
	}); err != nil {
		return nil, err
	}
	return response, nil
}
