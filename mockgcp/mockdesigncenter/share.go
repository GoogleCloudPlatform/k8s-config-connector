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

package mockdesigncenter

import (
	"context"
	"fmt"
	"time"

	"google.golang.org/genproto/googleapis/longrunning"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "cloud.google.com/go/designcenter/apiv1/designcenterpb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
)

func (s *DesignCenterServer) GetShare(ctx context.Context, req *pb.GetShareRequest) (*pb.Share, error) {
	name, err := s.parseShareName(req.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.Share{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	return s.populateShare(obj), nil
}

func (s *DesignCenterServer) CreateShare(ctx context.Context, req *pb.CreateShareRequest) (*longrunning.Operation, error) {
	parent, err := s.parseCatalogName(req.Parent)
	if err != nil {
		return nil, err
	}

	// Reject if parent catalog does not exist
	parentCatalog := &pb.Catalog{}
	if err := s.storage.Get(ctx, parent.String(), parentCatalog); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", parent.String())
		}
		return nil, err
	}

	if req.ShareId == "" {
		return nil, status.Errorf(codes.InvalidArgument, "shareId is required")
	}

	if req.Share == nil {
		return nil, status.Errorf(codes.InvalidArgument, "share is required")
	}

	shareID := req.ShareId
	fqn := fmt.Sprintf("%s/shares/%s", parent.String(), shareID)

	name, err := s.parseShareName(fqn)
	if err != nil {
		return nil, err
	}

	now := time.Now()
	obj := proto.Clone(req.Share).(*pb.Share)
	obj.Name = name.String()
	obj.CreateTime = timestamppb.New(now)
	if obj.State == pb.Share_STATE_UNSPECIFIED {
		obj.State = pb.Share_IN_SYNC
	}

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	metadata := &pb.OperationMetadata{
		ApiVersion:            "v1",
		CreateTime:            timestamppb.Now(),
		Target:                fqn,
		Verb:                  "create",
		RequestedCancellation: false,
	}
	prefix := fmt.Sprintf("projects/%s/locations/%s", name.Project.ID, name.Location)
	return s.operations.StartLRO(ctx, prefix, metadata, func() (proto.Message, error) {
		metadata.EndTime = timestamppb.Now()
		return nil, nil
	})
}

func (s *DesignCenterServer) DeleteShare(ctx context.Context, req *pb.DeleteShareRequest) (*longrunning.Operation, error) {
	name, err := s.parseShareName(req.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	deleted := &pb.Share{}
	if err := s.storage.Delete(ctx, fqn, deleted); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	metadata := &pb.OperationMetadata{
		ApiVersion:            "v1",
		CreateTime:            timestamppb.Now(),
		Target:                fqn,
		Verb:                  "delete",
		RequestedCancellation: false,
	}
	prefix := fmt.Sprintf("projects/%s/locations/%s", name.Project.ID, name.Location)
	return s.operations.StartLRO(ctx, prefix, metadata, func() (proto.Message, error) {
		metadata.EndTime = timestamppb.Now()
		return &emptypb.Empty{}, nil
	})
}

func (s *DesignCenterServer) ListShares(ctx context.Context, req *pb.ListSharesRequest) (*pb.ListSharesResponse, error) {
	parent, err := s.parseCatalogName(req.Parent)
	if err != nil {
		return nil, err
	}

	prefix := parent.String() + "/shares/"
	response := &pb.ListSharesResponse{}
	findOptions := storage.ListOptions{
		Prefix: prefix,
	}
	shareKind := (&pb.Share{}).ProtoReflect().Descriptor()
	if err := s.storage.List(ctx, shareKind, findOptions, func(obj proto.Message) error {
		item := obj.(*pb.Share)
		response.Shares = append(response.Shares, s.populateShare(item))
		return nil
	}); err != nil {
		return nil, err
	}
	return response, nil
}

func (s *DesignCenterServer) populateShare(obj *pb.Share) *pb.Share {
	if obj.State == pb.Share_STATE_UNSPECIFIED {
		obj.State = pb.Share_IN_SYNC
	}
	return obj
}
