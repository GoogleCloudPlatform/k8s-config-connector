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

// +tool:mockgcp-support
// proto.service: google.cloud.lustre.v1.Lustre
// proto.message: google.cloud.lustre.v1.Mirror

package mocklustre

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

	pb "cloud.google.com/go/lustre/apiv1/lustrepb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
)

func (s *lustreServer) GetMirror(ctx context.Context, req *pb.GetMirrorRequest) (*pb.Mirror, error) {
	name, err := s.parseMirrorName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.Mirror{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%v' was not found", name)
		}
		return nil, err
	}

	return obj, nil
}

func (s *lustreServer) CreateMirror(ctx context.Context, req *pb.CreateMirrorRequest) (*longrunning.Operation, error) {
	parent, err := s.parseInstanceName(req.GetParent())
	if err != nil {
		return nil, err
	}

	if err := s.storage.Get(ctx, parent.String(), &pb.Instance{}); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", parent.String())
		}
		return nil, err
	}

	mirrorID := req.GetMirrorId()
	if mirrorID == "" {
		tokens := strings.Split(req.GetMirror().GetName(), "/")
		mirrorID = tokens[len(tokens)-1]
	}
	if mirrorID == "" {
		return nil, status.Errorf(codes.InvalidArgument, "mirrorId is required")
	}

	fqn := fmt.Sprintf("%s/mirrors/%s", parent.String(), mirrorID)

	now := time.Now()

	obj := proto.Clone(req.GetMirror()).(*pb.Mirror)
	obj.Name = fqn
	obj.CreateTime = timestamppb.New(now)
	obj.UpdateTime = timestamppb.New(now)
	obj.State = pb.Mirror_ACTIVE
	obj.Uid = "0123456789abcdef"

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	prefix := fmt.Sprintf("projects/%s/locations/%s", parent.Project.ID, parent.Location)
	opMetadata := &pb.TransferOperationMetadata{
		Counters: &pb.TransferCounters{},
	}
	if obj.GetDirection() == pb.Mirror_FROM_CLOUD_STORAGE {
		opMetadata.TransferType = pb.TransferType_IMPORT
		opMetadata.Source = &pb.TransferOperationMetadata_SourceGcsPath{SourceGcsPath: obj.GetGcsPath()}
		opMetadata.Destination = &pb.TransferOperationMetadata_DestinationLustrePath{DestinationLustrePath: obj.GetLustrePath()}
	}

	metadata := &pb.CreateMirrorMetadata{
		ApiVersion:            "v1",
		CreateTime:            timestamppb.New(now),
		RequestedCancellation: false,
		Target:                fqn,
		Verb:                  "create",
	}

	return s.operations.StartLRO(ctx, prefix, metadata, func() (proto.Message, error) {
		metadata.EndTime = timestamppb.Now()
		metadata.OperationMetadata = opMetadata
		return obj, nil
	})
}

func (s *lustreServer) UpdateMirror(ctx context.Context, req *pb.UpdateMirrorRequest) (*longrunning.Operation, error) {
	name, err := s.parseMirrorName(req.GetMirror().GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	obj := &pb.Mirror{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%v' was not found", name)
		}
		return nil, err
	}

	paths := req.GetUpdateMask().GetPaths()
	if len(paths) == 0 {
		return nil, status.Errorf(codes.InvalidArgument, "update_mask must be provided")
	}

	for _, path := range paths {
		switch path {
		case "description":
			obj.Description = req.GetMirror().GetDescription()
		case "labels":
			obj.Labels = req.GetMirror().GetLabels()
		case "deleted_files_retained", "deletedFilesRetained":
			obj.DeletedFilesRetained = req.GetMirror().GetDeletedFilesRetained()
		default:
			return nil, status.Errorf(codes.InvalidArgument, "update_mask path %q not supported by mockgcp", path)
		}
	}

	now := time.Now()
	obj.UpdateTime = timestamppb.New(now)

	if err := s.storage.Update(ctx, fqn, obj); err != nil {
		return nil, err
	}

	prefix := fmt.Sprintf("projects/%s/locations/%s", name.Instance.Project.ID, name.Instance.Location)
	metadata := &pb.OperationMetadata{
		ApiVersion:            "v1",
		CreateTime:            timestamppb.New(now),
		RequestedCancellation: false,
		Target:                fqn,
		Verb:                  "update",
	}

	return s.operations.StartLRO(ctx, prefix, metadata, func() (proto.Message, error) {
		metadata.EndTime = timestamppb.Now()
		return obj, nil
	})
}

func (s *lustreServer) DeleteMirror(ctx context.Context, req *pb.DeleteMirrorRequest) (*longrunning.Operation, error) {
	name, err := s.parseMirrorName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	deleted := &pb.Mirror{}
	if err := s.storage.Delete(ctx, fqn, deleted); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%v' was not found", name)
		}
		return nil, err
	}

	now := time.Now()
	prefix := fmt.Sprintf("projects/%s/locations/%s", name.Instance.Project.ID, name.Instance.Location)
	metadata := &pb.OperationMetadata{
		ApiVersion:            "v1",
		CreateTime:            timestamppb.New(now),
		RequestedCancellation: false,
		Target:                fqn,
		Verb:                  "delete",
	}

	return s.operations.StartLRO(ctx, prefix, metadata, func() (proto.Message, error) {
		metadata.EndTime = timestamppb.Now()
		return &emptypb.Empty{}, nil
	})
}

func (s *lustreServer) ListMirrors(ctx context.Context, req *pb.ListMirrorsRequest) (*pb.ListMirrorsResponse, error) {
	parent, err := s.parseInstanceName(req.GetParent())
	if err != nil {
		return nil, err
	}

	response := &pb.ListMirrorsResponse{}
	prefix := parent.String() + "/mirrors/"

	kind := (&pb.Mirror{}).ProtoReflect().Descriptor()
	if err := s.storage.List(ctx, kind, storage.ListOptions{Prefix: prefix}, func(obj proto.Message) error {
		mirror := obj.(*pb.Mirror)
		response.Mirrors = append(response.Mirrors, mirror)
		return nil
	}); err != nil {
		return nil, err
	}

	return response, nil
}
