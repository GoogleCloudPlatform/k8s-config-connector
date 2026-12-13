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
// proto.service: google.iam.v3.AccessPolicies
// proto.message: google.iam.v3.AccessPolicy

package mockiam

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"

	iampb "cloud.google.com/go/iam/apiv3/iampb"
	longrunningpb "google.golang.org/genproto/googleapis/longrunning"
)

type IAMV3AccessPoliciesServer struct {
	*MockService
	iampb.UnimplementedAccessPoliciesServer
}

func computeAccessPolicyEtag(obj *iampb.AccessPolicy) string {
	clone := proto.Clone(obj).(*iampb.AccessPolicy)
	clone.Etag = ""
	data, _ := proto.Marshal(clone)
	h := md5.Sum(data)
	return hex.EncodeToString(h[:8]) + "A="
}

func (s *IAMV3AccessPoliciesServer) CreateAccessPolicy(ctx context.Context, req *iampb.CreateAccessPolicyRequest) (*longrunningpb.Operation, error) {
	if req.GetParent() == "" {
		return nil, status.Errorf(codes.InvalidArgument, "parent is required")
	}
	if req.GetAccessPolicyId() == "" {
		return nil, status.Errorf(codes.InvalidArgument, "access_policy_id is required")
	}
	if req.GetAccessPolicy() == nil {
		return nil, status.Errorf(codes.InvalidArgument, "access_policy is required")
	}

	fqn := fmt.Sprintf("%s/accessPolicies/%s", req.GetParent(), req.GetAccessPolicyId())

	now := time.Now()
	obj := proto.Clone(req.GetAccessPolicy()).(*iampb.AccessPolicy)
	obj.Name = fqn
	obj.CreateTime = timestamppb.New(now)
	obj.UpdateTime = timestamppb.New(now)
	obj.Uid = UIDPlaceholder
	obj.Etag = computeAccessPolicyEtag(obj)

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	lroMetadata := &iampb.OperationMetadata{
		ApiVersion: "v3",
		CreateTime: timestamppb.New(now),
		Target:     fqn,
		Verb:       "create",
	}

	return s.operations.StartLRO(ctx, req.GetParent(), lroMetadata, func() (proto.Message, error) {
		lroMetadata.EndTime = timestamppb.New(now)
		return obj, nil
	})
}

func (s *IAMV3AccessPoliciesServer) GetAccessPolicy(ctx context.Context, req *iampb.GetAccessPolicyRequest) (*iampb.AccessPolicy, error) {
	fqn := req.GetName()

	obj := &iampb.AccessPolicy{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource %q was not found", fqn)
		}
		return nil, err
	}

	return obj, nil
}

func (s *IAMV3AccessPoliciesServer) UpdateAccessPolicy(ctx context.Context, req *iampb.UpdateAccessPolicyRequest) (*longrunningpb.Operation, error) {
	if req.GetAccessPolicy() == nil {
		return nil, status.Errorf(codes.InvalidArgument, "access_policy is required")
	}

	fqn := req.GetAccessPolicy().GetName()

	existing := &iampb.AccessPolicy{}
	if err := s.storage.Get(ctx, fqn, existing); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource %q was not found", fqn)
		}
		return nil, err
	}

	updated := proto.Clone(existing).(*iampb.AccessPolicy)
	now := time.Now()
	updated.UpdateTime = timestamppb.New(now)

	updated.DisplayName = req.GetAccessPolicy().GetDisplayName()
	updated.Annotations = req.GetAccessPolicy().GetAnnotations()
	updated.Details = req.GetAccessPolicy().GetDetails()

	updated.Etag = computeAccessPolicyEtag(updated)

	if err := s.storage.Update(ctx, fqn, updated); err != nil {
		return nil, err
	}

	parent := fqn[:strings.LastIndex(fqn, "/accessPolicies/")]
	lroMetadata := &iampb.OperationMetadata{
		ApiVersion: "v3",
		CreateTime: timestamppb.New(now),
		Target:     fqn,
		Verb:       "update",
	}

	return s.operations.StartLRO(ctx, parent, lroMetadata, func() (proto.Message, error) {
		lroMetadata.EndTime = timestamppb.New(now)
		return updated, nil
	})
}

func (s *IAMV3AccessPoliciesServer) DeleteAccessPolicy(ctx context.Context, req *iampb.DeleteAccessPolicyRequest) (*longrunningpb.Operation, error) {
	fqn := req.GetName()

	existing := &iampb.AccessPolicy{}
	if err := s.storage.Get(ctx, fqn, existing); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource %q was not found", fqn)
		}
		return nil, err
	}

	deleted := &iampb.AccessPolicy{}
	if err := s.storage.Delete(ctx, fqn, deleted); err != nil {
		return nil, err
	}

	now := time.Now()
	parent := fqn[:strings.LastIndex(fqn, "/accessPolicies/")]
	lroMetadata := &iampb.OperationMetadata{
		ApiVersion: "v3",
		CreateTime: timestamppb.New(now),
		Target:     fqn,
		Verb:       "delete",
	}

	return s.operations.StartLRO(ctx, parent, lroMetadata, func() (proto.Message, error) {
		lroMetadata.EndTime = timestamppb.New(now)
		return &emptypb.Empty{}, nil
	})
}

func (s *IAMV3AccessPoliciesServer) ListAccessPolicies(ctx context.Context, req *iampb.ListAccessPoliciesRequest) (*iampb.ListAccessPoliciesResponse, error) {
	return &iampb.ListAccessPoliciesResponse{}, nil
}

func (s *IAMV3AccessPoliciesServer) SearchAccessPolicyBindings(ctx context.Context, req *iampb.SearchAccessPolicyBindingsRequest) (*iampb.SearchAccessPolicyBindingsResponse, error) {
	return &iampb.SearchAccessPolicyBindingsResponse{}, nil
}
