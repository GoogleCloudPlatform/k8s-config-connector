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
// proto.message: google.cloud.lustre.v1.DirectoryPolicy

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

func (s *lustreServer) GetDirectoryPolicy(ctx context.Context, req *pb.GetDirectoryPolicyRequest) (*pb.DirectoryPolicy, error) {
	name, err := s.parseDirectoryPolicyName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.DirectoryPolicy{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%v' was not found", name)
		}
		return nil, err
	}

	return obj, nil
}

func (s *lustreServer) CreateDirectoryPolicy(ctx context.Context, req *pb.CreateDirectoryPolicyRequest) (*longrunning.Operation, error) {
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

	policyID := req.GetDirectoryPolicyId()
	if policyID == "" {
		tokens := strings.Split(req.GetDirectoryPolicy().GetName(), "/")
		policyID = tokens[len(tokens)-1]
	}
	if policyID == "" {
		return nil, status.Errorf(codes.InvalidArgument, "directoryPolicyId is required")
	}

	fqn := fmt.Sprintf("%s/directoryPolicies/%s", parent.String(), policyID)

	now := time.Now()

	obj := proto.Clone(req.GetDirectoryPolicy()).(*pb.DirectoryPolicy)
	obj.Name = fqn
	obj.State = pb.DirectoryPolicy_ACTIVE
	obj.Uid = "0123456789abcdef"
	obj.LustreProjectId = 1001

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	prefix := fmt.Sprintf("projects/%s/locations/%s", parent.Project.ID, parent.Location)
	metadata := &pb.OperationMetadata{
		ApiVersion:            "v1",
		CreateTime:            timestamppb.New(now),
		RequestedCancellation: false,
		Target:                fqn,
		Verb:                  "create",
	}

	return s.operations.StartLRO(ctx, prefix, metadata, func() (proto.Message, error) {
		metadata.EndTime = timestamppb.Now()
		return obj, nil
	})
}

func (s *lustreServer) DeleteDirectoryPolicy(ctx context.Context, req *pb.DeleteDirectoryPolicyRequest) (*longrunning.Operation, error) {
	name, err := s.parseDirectoryPolicyName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	deleted := &pb.DirectoryPolicy{}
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

func (s *lustreServer) ListDirectoryPolicies(ctx context.Context, req *pb.ListDirectoryPoliciesRequest) (*pb.ListDirectoryPoliciesResponse, error) {
	parent, err := s.parseInstanceName(req.GetParent())
	if err != nil {
		return nil, err
	}

	response := &pb.ListDirectoryPoliciesResponse{}
	prefix := parent.String() + "/directoryPolicies/"

	kind := (&pb.DirectoryPolicy{}).ProtoReflect().Descriptor()
	if err := s.storage.List(ctx, kind, storage.ListOptions{
		Prefix: prefix,
	}, func(obj proto.Message) error {
		policy := obj.(*pb.DirectoryPolicy)
		response.DirectoryPolicies = append(response.DirectoryPolicies, policy)
		return nil
	}); err != nil {
		return nil, err
	}

	return response, nil
}
