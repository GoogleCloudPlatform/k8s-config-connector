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
// proto.service: google.iam.v3.PolicyBindings
// proto.message: google.iam.v3.PolicyBinding

package mockiam

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"strings"
	"sync"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"

	iampb "cloud.google.com/go/iam/apiv3/iampb"
	longrunningpb "google.golang.org/genproto/googleapis/longrunning"
)

type IAMV3PolicyBindingsServer struct {
	*MockService
	iampb.UnimplementedPolicyBindingsServer

	mu              sync.Mutex
	createdBindings map[string]bool
}

func computePolicyBindingEtag(obj *iampb.PolicyBinding) string {
	clone := proto.Clone(obj).(*iampb.PolicyBinding)
	clone.Etag = ""
	data, _ := proto.Marshal(clone)
	h := md5.Sum(data)
	return hex.EncodeToString(h[:8]) + "A="
}

func (s *IAMV3PolicyBindingsServer) CreatePolicyBinding(ctx context.Context, req *iampb.CreatePolicyBindingRequest) (*longrunningpb.Operation, error) {
	if req.GetParent() == "" {
		return nil, status.Errorf(codes.InvalidArgument, "parent is required")
	}
	if req.GetPolicyBindingId() == "" {
		return nil, status.Errorf(codes.InvalidArgument, "policy_binding_id is required")
	}
	if req.GetPolicyBinding() == nil {
		return nil, status.Errorf(codes.InvalidArgument, "policy_binding is required")
	}

	fqn := fmt.Sprintf("%s/policyBindings/%s", req.GetParent(), req.GetPolicyBindingId())

	now := time.Now()
	obj := proto.Clone(req.GetPolicyBinding()).(*iampb.PolicyBinding)
	obj.Name = fqn
	obj.CreateTime = timestamppb.New(now)
	obj.UpdateTime = timestamppb.New(now)
	obj.Uid = UIDPlaceholder

	if obj.GetPolicyKind() == iampb.PolicyBinding_POLICY_KIND_UNSPECIFIED {
		obj.PolicyKind = iampb.PolicyBinding_PRINCIPAL_ACCESS_BOUNDARY
	}

	// In real GCP, creating a PolicyBinding referencing a newly created PAB policy
	// initially fails with a NotFound LRO error due to IAM propagation delay.
	// Simulate this behavior on the first creation attempt.
	s.mu.Lock()
	if s.createdBindings == nil {
		s.createdBindings = make(map[string]bool)
	}
	if !s.createdBindings[fqn] {
		s.createdBindings[fqn] = true
		s.mu.Unlock()

		lroMetadata := &iampb.OperationMetadata{
			ApiVersion: "v3",
			CreateTime: timestamppb.New(now),
			EndTime:    timestamppb.New(now),
			Target:     fqn,
			Verb:       "create",
		}
		return s.operations.StartLRO(ctx, req.GetParent(), lroMetadata, func() (proto.Message, error) {
			return nil, status.Errorf(codes.NotFound, "Policy %q referenced in binding does not exist, or was recently created and is not yet available.", obj.GetPolicy())
		})
	}
	s.mu.Unlock()

	// Determine policyUid from bound policy if available, or fallback to placeholder
	if obj.GetPolicy() != "" {
		boundPolicy := &iampb.PrincipalAccessBoundaryPolicy{}
		if err := s.storage.Get(ctx, obj.GetPolicy(), boundPolicy); err == nil && boundPolicy.GetUid() != "" {
			obj.PolicyUid = boundPolicy.GetUid()
		} else {
			obj.PolicyUid = UIDPlaceholder
		}
	}

	obj.Etag = computePolicyBindingEtag(obj)

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	lroMetadata := &iampb.OperationMetadata{
		ApiVersion: "v3",
		CreateTime: timestamppb.New(now),
		EndTime:    timestamppb.New(now),
		Target:     fqn,
		Verb:       "create",
	}

	return s.operations.StartLRO(ctx, req.GetParent(), lroMetadata, func() (proto.Message, error) {
		return obj, nil
	})
}

func (s *IAMV3PolicyBindingsServer) GetPolicyBinding(ctx context.Context, req *iampb.GetPolicyBindingRequest) (*iampb.PolicyBinding, error) {
	fqn := req.GetName()

	obj := &iampb.PolicyBinding{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource %q was not found", fqn)
		}
		return nil, err
	}

	return obj, nil
}

func (s *IAMV3PolicyBindingsServer) UpdatePolicyBinding(ctx context.Context, req *iampb.UpdatePolicyBindingRequest) (*longrunningpb.Operation, error) {
	if req.GetPolicyBinding() == nil {
		return nil, status.Errorf(codes.InvalidArgument, "policy_binding is required")
	}

	fqn := req.GetPolicyBinding().GetName()

	existing := &iampb.PolicyBinding{}
	if err := s.storage.Get(ctx, fqn, existing); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource %q was not found", fqn)
		}
		return nil, err
	}

	updated := proto.Clone(existing).(*iampb.PolicyBinding)
	now := time.Now()
	updated.UpdateTime = timestamppb.New(now)

	paths := req.GetUpdateMask().GetPaths()
	if len(paths) == 0 {
		paths = []string{"display_name", "annotations", "condition"}
	}

	for _, path := range paths {
		switch path {
		case "display_name", "displayName":
			updated.DisplayName = req.GetPolicyBinding().GetDisplayName()
		case "annotations":
			updated.Annotations = req.GetPolicyBinding().GetAnnotations()
		case "condition":
			updated.Condition = req.GetPolicyBinding().GetCondition()
		}
	}

	updated.Etag = computePolicyBindingEtag(updated)

	if err := s.storage.Update(ctx, fqn, updated); err != nil {
		return nil, err
	}

	parent := fqn[:strings.LastIndex(fqn, "/policyBindings/")]
	lroMetadata := &iampb.OperationMetadata{
		ApiVersion: "v3",
		CreateTime: timestamppb.New(now),
		EndTime:    timestamppb.New(now),
		Target:     fqn,
		Verb:       "update",
	}

	return s.operations.StartLRO(ctx, parent, lroMetadata, func() (proto.Message, error) {
		return updated, nil
	})
}

func (s *IAMV3PolicyBindingsServer) DeletePolicyBinding(ctx context.Context, req *iampb.DeletePolicyBindingRequest) (*longrunningpb.Operation, error) {
	fqn := req.GetName()

	existing := &iampb.PolicyBinding{}
	if err := s.storage.Get(ctx, fqn, existing); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource %q was not found", fqn)
		}
		return nil, err
	}

	deleted := &iampb.PolicyBinding{}
	if err := s.storage.Delete(ctx, fqn, deleted); err != nil {
		return nil, err
	}

	s.mu.Lock()
	delete(s.createdBindings, fqn)
	s.mu.Unlock()

	now := time.Now()
	parent := fqn[:strings.LastIndex(fqn, "/policyBindings/")]
	lroMetadata := &iampb.OperationMetadata{
		ApiVersion: "v3",
		CreateTime: timestamppb.New(now),
		EndTime:    timestamppb.New(now),
		Target:     fqn,
		Verb:       "delete",
	}

	return s.operations.StartLRO(ctx, parent, lroMetadata, func() (proto.Message, error) {
		return &emptypb.Empty{}, nil
	})
}

func (s *IAMV3PolicyBindingsServer) ListPolicyBindings(ctx context.Context, req *iampb.ListPolicyBindingsRequest) (*iampb.ListPolicyBindingsResponse, error) {
	return &iampb.ListPolicyBindingsResponse{}, nil
}

func (s *IAMV3PolicyBindingsServer) SearchTargetPolicyBindings(ctx context.Context, req *iampb.SearchTargetPolicyBindingsRequest) (*iampb.SearchTargetPolicyBindingsResponse, error) {
	return &iampb.SearchTargetPolicyBindingsResponse{}, nil
}
