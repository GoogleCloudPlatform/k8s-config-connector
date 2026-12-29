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

func populateDefaultsForOdbSubnet(obj *pb.OdbSubnet) {
	if obj.CreateTime == nil {
		obj.CreateTime = timestamppb.Now()
	}
	if obj.State == pb.OdbSubnet_STATE_UNSPECIFIED {
		obj.State = pb.OdbSubnet_AVAILABLE
	}
}

func (s *oracleDatabaseServer) GetOdbSubnet(ctx context.Context, req *pb.GetOdbSubnetRequest) (*pb.OdbSubnet, error) {
	name, err := s.parseOdbSubnetName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	obj := &pb.OdbSubnet{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if apierrors.IsNotFound(err) {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	return obj, nil
}

func (s *oracleDatabaseServer) CreateOdbSubnet(ctx context.Context, req *pb.CreateOdbSubnetRequest) (*longrunning.Operation, error) {
	reqName := req.GetParent() + "/odbSubnets/" + req.GetOdbSubnetId()
	name, err := s.parseOdbSubnetName(reqName)
	if err != nil {
		return nil, err
	}

	if req.GetOdbSubnet() == nil {
		return nil, status.Errorf(codes.InvalidArgument, "odbSubnet is required")
	}

	fqn := name.String()
	now := time.Now()

	obj := proto.Clone(req.GetOdbSubnet()).(*pb.OdbSubnet)
	obj.Name = fqn
	obj.CreateTime = timestamppb.New(now)
	populateDefaultsForOdbSubnet(obj)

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

func (s *oracleDatabaseServer) UpdateOdbSubnet(ctx context.Context, req *pb.UpdateOdbSubnetRequest) (*longrunning.Operation, error) {
	if req.GetOdbSubnet() == nil {
		return nil, status.Errorf(codes.InvalidArgument, "odbSubnet is required")
	}

	name, err := s.parseOdbSubnetName(req.GetOdbSubnet().GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	now := time.Now()

	obj := &pb.OdbSubnet{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if apierrors.IsNotFound(err) {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	paths := req.GetUpdateMask().GetPaths()
	if len(paths) == 0 {
		if req.GetOdbSubnet().GetLabels() != nil {
			obj.Labels = req.GetOdbSubnet().GetLabels()
		}
	} else {
		for _, path := range paths {
			switch path {
			case "labels":
				obj.Labels = req.GetOdbSubnet().GetLabels()
			default:
				if strings.HasPrefix(path, "labels.") {
					key := strings.TrimPrefix(path, "labels.")
					if obj.Labels == nil {
						obj.Labels = make(map[string]string)
					}
					if req.GetOdbSubnet().GetLabels() != nil {
						obj.Labels[key] = req.GetOdbSubnet().GetLabels()[key]
					} else {
						delete(obj.Labels, key)
					}
				} else {
					return nil, status.Errorf(codes.InvalidArgument, "field %q is not updatable", path)
				}
			}
		}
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

func (s *oracleDatabaseServer) DeleteOdbSubnet(ctx context.Context, req *pb.DeleteOdbSubnetRequest) (*longrunning.Operation, error) {
	name, err := s.parseOdbSubnetName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	now := time.Now()

	oldObj := &pb.OdbSubnet{}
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

func (s *oracleDatabaseServer) ListOdbSubnets(ctx context.Context, req *pb.ListOdbSubnetsRequest) (*pb.ListOdbSubnetsResponse, error) {
	parent, err := s.parseOdbSubnetParent(req.GetParent())
	if err != nil {
		return nil, err
	}

	prefix := fmt.Sprintf("projects/%s/locations/%s/odbNetworks/%s/odbSubnets/", parent.Project.ID, parent.Location, parent.OdbNetwork)
	var items []*pb.OdbSubnet

	findKind := (&pb.OdbSubnet{}).ProtoReflect().Descriptor()
	if err := s.storage.List(ctx, findKind, storage.ListOptions{Prefix: prefix}, func(obj proto.Message) error {
		item := proto.Clone(obj).(*pb.OdbSubnet)
		items = append(items, item)
		return nil
	}); err != nil {
		return nil, err
	}

	return &pb.ListOdbSubnetsResponse{
		OdbSubnets: items,
	}, nil
}
