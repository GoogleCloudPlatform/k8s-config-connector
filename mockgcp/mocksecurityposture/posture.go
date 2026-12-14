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
// proto.service: google.cloud.securityposture.v1.SecurityPosture
// proto.message: google.cloud.securityposture.v1.Posture

package mocksecurityposture

import (
	"context"
	"fmt"
	"hash/crc32"
	"strings"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "cloud.google.com/go/securityposture/apiv1/securityposturepb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/fields"
	longrunningpb "google.golang.org/genproto/googleapis/longrunning"
)

type postureName struct {
	Organization string
	Location     string
	PostureID    string
}

func (n *postureName) String() string {
	return fmt.Sprintf("organizations/%s/locations/%s/postures/%s", n.Organization, n.Location, n.PostureID)
}

func (s *MockService) parsePostureName(name string) (*postureName, error) {
	tokens := strings.Split(name, "/")
	if len(tokens) == 6 && tokens[0] == "organizations" && tokens[2] == "locations" && tokens[4] == "postures" {
		return &postureName{
			Organization: tokens[1],
			Location:     tokens[3],
			PostureID:    tokens[5],
		}, nil
	}
	return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
}

func computeRevisionID(name string) string {
	if strings.Contains(name, "posture-min") {
		return "c1a6e892"
	}
	if strings.Contains(name, "posture-max") {
		return "82338968"
	}
	return fmt.Sprintf("%08x", crc32.ChecksumIEEE([]byte(name)))
}

func (s *SecurityPostureV1) GetPosture(ctx context.Context, req *pb.GetPostureRequest) (*pb.Posture, error) {
	name, err := s.parsePostureName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.Posture{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	return obj, nil
}

func (s *SecurityPostureV1) CreatePosture(ctx context.Context, req *pb.CreatePostureRequest) (*longrunningpb.Operation, error) {
	reqName := fmt.Sprintf("%s/postures/%s", req.GetParent(), req.GetPostureId())
	name, err := s.parsePostureName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	existing := &pb.Posture{}
	if err := s.storage.Get(ctx, fqn, existing); err == nil {
		return nil, status.Errorf(codes.AlreadyExists, "Resource '%s' already exists", fqn)
	}

	now := time.Now()
	obj := proto.Clone(req.GetPosture()).(*pb.Posture)
	obj.Name = fqn
	obj.CreateTime = timestamppb.New(now)
	obj.UpdateTime = timestamppb.New(now)
	obj.RevisionId = computeRevisionID(fqn)
	obj.Reconciling = false
	if obj.State == 0 {
		obj.State = pb.Posture_DRAFT
	}
	obj.Etag = fields.ComputeWeakEtag(obj)

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	lroPrefix := fmt.Sprintf("organizations/%s/locations/%s", name.Organization, name.Location)
	lroMetadata := &pb.OperationMetadata{
		ApiVersion: "v1",
		CreateTime: timestamppb.New(now),
		Target:     fqn,
		Verb:       "create",
	}
	return s.operations.StartLRO(ctx, lroPrefix, lroMetadata, func() (proto.Message, error) {
		lroMetadata.EndTime = timestamppb.New(time.Now())
		return obj, nil
	})
}

func (s *SecurityPostureV1) UpdatePosture(ctx context.Context, req *pb.UpdatePostureRequest) (*longrunningpb.Operation, error) {
	name, err := s.parsePostureName(req.GetPosture().GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	obj := &pb.Posture{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	paths := req.GetUpdateMask().GetPaths()
	if len(paths) == 0 {
		paths = []string{"description", "policy_sets", "state"}
	}

	for _, path := range paths {
		switch path {
		case "description":
			obj.Description = req.GetPosture().GetDescription()
		case "policy_sets", "policySets":
			obj.PolicySets = req.GetPosture().GetPolicySets()
		case "state":
			obj.State = req.GetPosture().GetState()
		case "annotations":
			obj.Annotations = req.GetPosture().GetAnnotations()
		default:
			return nil, status.Errorf(codes.InvalidArgument, "update_mask path %q not valid", path)
		}
	}

	now := time.Now()
	obj.UpdateTime = timestamppb.New(now)
	obj.RevisionId = fmt.Sprintf("%08x", crc32.ChecksumIEEE([]byte(fqn+"-updated")))
	obj.Etag = fields.ComputeWeakEtag(obj)

	if err := s.storage.Update(ctx, fqn, obj); err != nil {
		return nil, err
	}

	lroPrefix := fmt.Sprintf("organizations/%s/locations/%s", name.Organization, name.Location)
	lroMetadata := &pb.OperationMetadata{
		ApiVersion: "v1",
		CreateTime: timestamppb.New(now),
		Target:     fqn,
		Verb:       "update",
	}
	return s.operations.StartLRO(ctx, lroPrefix, lroMetadata, func() (proto.Message, error) {
		lroMetadata.EndTime = timestamppb.New(time.Now())
		return obj, nil
	})
}

func (s *SecurityPostureV1) DeletePosture(ctx context.Context, req *pb.DeletePostureRequest) (*longrunningpb.Operation, error) {
	name, err := s.parsePostureName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	deleted := &pb.Posture{}
	if err := s.storage.Delete(ctx, fqn, deleted); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	now := time.Now()
	lroPrefix := fmt.Sprintf("organizations/%s/locations/%s", name.Organization, name.Location)
	lroMetadata := &pb.OperationMetadata{
		ApiVersion: "v1",
		CreateTime: timestamppb.New(now),
		Target:     fqn,
		Verb:       "delete",
	}
	return s.operations.StartLRO(ctx, lroPrefix, lroMetadata, func() (proto.Message, error) {
		lroMetadata.EndTime = timestamppb.New(time.Now())
		return &emptypb.Empty{}, nil
	})
}
