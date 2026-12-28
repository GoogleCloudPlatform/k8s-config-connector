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

func (s *oracleDatabaseServer) GetGoldengateConnection(ctx context.Context, req *pb.GetGoldengateConnectionRequest) (*pb.GoldengateConnection, error) {
	name, err := s.parseGoldengateConnectionName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	obj := &pb.GoldengateConnection{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if apierrors.IsNotFound(err) {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	return obj, nil
}

func (s *oracleDatabaseServer) CreateGoldengateConnection(ctx context.Context, req *pb.CreateGoldengateConnectionRequest) (*longrunning.Operation, error) {
	reqName := req.GetParent() + "/goldengateConnections/" + req.GetGoldengateConnectionId()
	name, err := s.parseGoldengateConnectionName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	now := time.Now()

	obj := proto.Clone(req.GetGoldengateConnection()).(*pb.GoldengateConnection)
	obj.Name = fqn
	obj.CreateTime = timestamppb.New(now)

	if obj.EntitlementId == "" {
		obj.EntitlementId = "entitlement-" + req.GetGoldengateConnectionId()
	}

	if obj.Properties == nil {
		obj.Properties = &pb.GoldengateConnectionProperties{}
	}
	if obj.Properties.Ocid == "" {
		obj.Properties.Ocid = fmt.Sprintf("ocid1.goldengateconnection.oc1..%s", req.GetGoldengateConnectionId())
	}
	if obj.Properties.LifecycleState == pb.GoldengateConnectionProperties_GOLDENGATE_CONNECTION_LIFECYCLE_STATE_UNSPECIFIED {
		obj.Properties.LifecycleState = pb.GoldengateConnectionProperties_ACTIVE
	}
	obj.Properties.UpdateTime = timestamppb.New(now)

	if obj.OciUrl == "" {
		obj.OciUrl = fmt.Sprintf("https://cloud.oracle.com/goldengate/connections/%s", obj.Properties.Ocid)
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

func (s *oracleDatabaseServer) UpdateGoldengateConnection(ctx context.Context, req *pb.UpdateGoldengateConnectionRequest) (*longrunning.Operation, error) {
	reqObj := req.GetGoldengateConnection()
	if reqObj == nil {
		return nil, status.Errorf(codes.InvalidArgument, "goldengate_connection is required")
	}

	name, err := s.parseGoldengateConnectionName(reqObj.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	now := time.Now()

	obj := &pb.GoldengateConnection{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if apierrors.IsNotFound(err) {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	paths := req.GetUpdateMask().GetPaths()
	if len(paths) == 0 {
		obj = proto.Clone(reqObj).(*pb.GoldengateConnection)
	} else {
		for _, path := range paths {
			switch path {
			case "labels":
				obj.Labels = reqObj.Labels
			case "properties.display_name":
				if obj.Properties == nil {
					obj.Properties = &pb.GoldengateConnectionProperties{}
				}
				if reqObj.Properties != nil {
					obj.Properties.DisplayName = reqObj.Properties.DisplayName
				}
			case "properties.description":
				if obj.Properties == nil {
					obj.Properties = &pb.GoldengateConnectionProperties{}
				}
				if reqObj.Properties != nil {
					obj.Properties.Description = reqObj.Properties.Description
				}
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

	if obj.Properties != nil {
		obj.Properties.UpdateTime = timestamppb.New(now)
	}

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

func (s *oracleDatabaseServer) DeleteGoldengateConnection(ctx context.Context, req *pb.DeleteGoldengateConnectionRequest) (*longrunning.Operation, error) {
	name, err := s.parseGoldengateConnectionName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	now := time.Now()

	oldObj := &pb.GoldengateConnection{}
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

func (s *oracleDatabaseServer) ListGoldengateConnections(ctx context.Context, req *pb.ListGoldengateConnectionsRequest) (*pb.ListGoldengateConnectionsResponse, error) {
	parent, err := s.parseGoldengateConnectionParent(req.GetParent())
	if err != nil {
		return nil, err
	}

	response := &pb.ListGoldengateConnectionsResponse{}
	prefix := parent.Parent() + "/goldengateConnections/"
	findKind := (&pb.GoldengateConnection{}).ProtoReflect().Descriptor()
	if err := s.storage.List(ctx, findKind, storage.ListOptions{
		Prefix: prefix,
	}, func(obj proto.Message) error {
		item := obj.(*pb.GoldengateConnection)
		response.GoldengateConnections = append(response.GoldengateConnections, item)
		return nil
	}); err != nil {
		return nil, err
	}
	return response, nil
}
