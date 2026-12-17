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
// proto.service: google.iam.v3.PrincipalAccessBoundaryPolicies
// proto.message: google.iam.v3.PrincipalAccessBoundaryPolicy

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

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
)

type IAMV3PrincipalAccessBoundaryPoliciesServer struct {
	*MockService
	iampb.UnimplementedPrincipalAccessBoundaryPoliciesServer
}

func computePABPolicyEtag(obj *iampb.PrincipalAccessBoundaryPolicy) string {
	clone := proto.Clone(obj).(*iampb.PrincipalAccessBoundaryPolicy)
	clone.Etag = ""
	data, _ := proto.Marshal(clone)
	h := md5.Sum(data)
	return hex.EncodeToString(h[:8]) + "A="
}

func (s *IAMV3PrincipalAccessBoundaryPoliciesServer) CreatePrincipalAccessBoundaryPolicy(ctx context.Context, req *iampb.CreatePrincipalAccessBoundaryPolicyRequest) (*longrunningpb.Operation, error) {
	if req.GetParent() == "" {
		return nil, status.Errorf(codes.InvalidArgument, "parent is required")
	}
	if req.GetPrincipalAccessBoundaryPolicyId() == "" {
		return nil, status.Errorf(codes.InvalidArgument, "principal_access_boundary_policy_id is required")
	}
	if req.GetPrincipalAccessBoundaryPolicy() == nil {
		return nil, status.Errorf(codes.InvalidArgument, "principal_access_boundary_policy is required")
	}

	fqn := fmt.Sprintf("%s/principalAccessBoundaryPolicies/%s", req.GetParent(), req.GetPrincipalAccessBoundaryPolicyId())

	now := time.Now()
	obj := proto.Clone(req.GetPrincipalAccessBoundaryPolicy()).(*iampb.PrincipalAccessBoundaryPolicy)
	obj.Name = fqn
	obj.CreateTime = timestamppb.New(now)
	obj.UpdateTime = timestamppb.New(now)
	obj.Uid = UIDPlaceholder
	obj.Etag = computePABPolicyEtag(obj)

	if obj.Details != nil && obj.Details.EnforcementVersion == "" {
		obj.Details.EnforcementVersion = "4"
	}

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

func (s *IAMV3PrincipalAccessBoundaryPoliciesServer) GetPrincipalAccessBoundaryPolicy(ctx context.Context, req *iampb.GetPrincipalAccessBoundaryPolicyRequest) (*iampb.PrincipalAccessBoundaryPolicy, error) {
	if req.GetName() == "" {
		return nil, status.Errorf(codes.InvalidArgument, "name is required")
	}

	fqn := req.GetName()

	obj := &iampb.PrincipalAccessBoundaryPolicy{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource %q was not found", fqn)
		}
		return nil, err
	}

	return obj, nil
}

func (s *IAMV3PrincipalAccessBoundaryPoliciesServer) UpdatePrincipalAccessBoundaryPolicy(ctx context.Context, req *iampb.UpdatePrincipalAccessBoundaryPolicyRequest) (*longrunningpb.Operation, error) {
	if req.GetPrincipalAccessBoundaryPolicy() == nil {
		return nil, status.Errorf(codes.InvalidArgument, "principal_access_boundary_policy is required")
	}
	if req.GetPrincipalAccessBoundaryPolicy().GetName() == "" {
		return nil, status.Errorf(codes.InvalidArgument, "name is required")
	}

	fqn := req.GetPrincipalAccessBoundaryPolicy().GetName()

	existing := &iampb.PrincipalAccessBoundaryPolicy{}
	if err := s.storage.Get(ctx, fqn, existing); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource %q was not found", fqn)
		}
		return nil, err
	}

	updated := proto.Clone(existing).(*iampb.PrincipalAccessBoundaryPolicy)
	now := time.Now()
	updated.UpdateTime = timestamppb.New(now)

	paths := req.GetUpdateMask().GetPaths()
	if len(paths) == 0 {
		paths = []string{"display_name", "annotations", "details"}
	}

	for _, path := range paths {
		switch path {
		case "display_name", "displayName":
			updated.DisplayName = req.GetPrincipalAccessBoundaryPolicy().GetDisplayName()
		case "annotations":
			updated.Annotations = req.GetPrincipalAccessBoundaryPolicy().GetAnnotations()
		case "details":
			updated.Details = req.GetPrincipalAccessBoundaryPolicy().GetDetails()
		}
	}

	updated.Etag = computePABPolicyEtag(updated)

	if err := s.storage.Update(ctx, fqn, updated); err != nil {
		return nil, err
	}

	parent := fqn[:strings.LastIndex(fqn, "/principalAccessBoundaryPolicies/")]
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

func (s *IAMV3PrincipalAccessBoundaryPoliciesServer) DeletePrincipalAccessBoundaryPolicy(ctx context.Context, req *iampb.DeletePrincipalAccessBoundaryPolicyRequest) (*longrunningpb.Operation, error) {
	if req.GetName() == "" {
		return nil, status.Errorf(codes.InvalidArgument, "name is required")
	}

	fqn := req.GetName()

	existing := &iampb.PrincipalAccessBoundaryPolicy{}
	if err := s.storage.Get(ctx, fqn, existing); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource %q was not found", fqn)
		}
		return nil, err
	}

	deleted := &iampb.PrincipalAccessBoundaryPolicy{}
	if err := s.storage.Delete(ctx, fqn, deleted); err != nil {
		return nil, err
	}

	now := time.Now()
	parent := fqn[:strings.LastIndex(fqn, "/principalAccessBoundaryPolicies/")]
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

func (s *IAMV3PrincipalAccessBoundaryPoliciesServer) ListPrincipalAccessBoundaryPolicies(ctx context.Context, req *iampb.ListPrincipalAccessBoundaryPoliciesRequest) (*iampb.ListPrincipalAccessBoundaryPoliciesResponse, error) {
	if req.GetParent() == "" {
		return nil, status.Errorf(codes.InvalidArgument, "parent is required")
	}

	response := &iampb.ListPrincipalAccessBoundaryPoliciesResponse{}
	prefix := req.GetParent() + "/principalAccessBoundaryPolicies/"
	kind := (&iampb.PrincipalAccessBoundaryPolicy{}).ProtoReflect().Descriptor()

	if err := s.storage.List(ctx, kind, storage.ListOptions{Prefix: prefix}, func(obj proto.Message) error {
		pab := obj.(*iampb.PrincipalAccessBoundaryPolicy)
		response.PrincipalAccessBoundaryPolicies = append(response.PrincipalAccessBoundaryPolicies, proto.Clone(pab).(*iampb.PrincipalAccessBoundaryPolicy))
		return nil
	}); err != nil {
		return nil, status.Errorf(codes.Internal, "error listing principal access boundary policies: %v", err)
	}

	return response, nil
}

func (s *IAMV3PrincipalAccessBoundaryPoliciesServer) SearchPrincipalAccessBoundaryPolicyBindings(ctx context.Context, req *iampb.SearchPrincipalAccessBoundaryPolicyBindingsRequest) (*iampb.SearchPrincipalAccessBoundaryPolicyBindingsResponse, error) {
	return &iampb.SearchPrincipalAccessBoundaryPolicyBindingsResponse{}, nil
}
