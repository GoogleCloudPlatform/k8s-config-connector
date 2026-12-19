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

package mockdatacatalog

import (
	"context"
	"fmt"
	"math/rand"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/generated/mockgcp/cloud/datacatalog/v1"
)

type PolicyTagManagerV1 struct {
	*MockService
	pb.UnimplementedPolicyTagManagerServer
}

func (s *PolicyTagManagerV1) CreateTaxonomy(ctx context.Context, req *pb.CreateTaxonomyRequest) (*pb.Taxonomy, error) {
	if req.Parent == "" {
		return nil, status.Errorf(codes.InvalidArgument, "parent is required")
	}
	if req.Taxonomy == nil {
		return nil, status.Errorf(codes.InvalidArgument, "taxonomy is required")
	}

	taxonomyID := fmt.Sprintf("%d", 1000000000000000000+rand.Int63n(8999999999999999999))
	name := fmt.Sprintf("%s/taxonomies/%s", req.Parent, taxonomyID)

	now := timestamppb.New(time.Now())
	obj := proto.Clone(req.Taxonomy).(*pb.Taxonomy)
	obj.Name = name
	obj.TaxonomyTimestamps = &pb.SystemTimestamps{
		CreateTime: now,
		UpdateTime: now,
	}

	if err := s.storage.Create(ctx, name, obj); err != nil {
		return nil, err
	}
	return obj, nil
}

func (s *PolicyTagManagerV1) GetTaxonomy(ctx context.Context, req *pb.GetTaxonomyRequest) (*pb.Taxonomy, error) {
	if req.Name == "" {
		return nil, status.Errorf(codes.InvalidArgument, "name is required")
	}

	obj := &pb.Taxonomy{}
	if err := s.storage.Get(ctx, req.Name, obj); err != nil {
		return nil, err
	}
	return obj, nil
}

func (s *PolicyTagManagerV1) DeleteTaxonomy(ctx context.Context, req *pb.DeleteTaxonomyRequest) (*emptypb.Empty, error) {
	if req.Name == "" {
		return nil, status.Errorf(codes.InvalidArgument, "name is required")
	}

	obj := &pb.Taxonomy{}
	if err := s.storage.Delete(ctx, req.Name, obj); err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, nil
}

func (s *PolicyTagManagerV1) CreatePolicyTag(ctx context.Context, req *pb.CreatePolicyTagRequest) (*pb.PolicyTag, error) {
	if req.Parent == "" {
		return nil, status.Errorf(codes.InvalidArgument, "parent is required")
	}
	if req.PolicyTag == nil {
		return nil, status.Errorf(codes.InvalidArgument, "policy_tag is required")
	}

	policyTagID := fmt.Sprintf("%d", 1000000000000000000+rand.Int63n(8999999999999999999))
	name := fmt.Sprintf("%s/policyTags/%s", req.Parent, policyTagID)

	obj := proto.Clone(req.PolicyTag).(*pb.PolicyTag)
	obj.Name = name

	if err := s.storage.Create(ctx, name, obj); err != nil {
		return nil, err
	}
	return obj, nil
}

func (s *PolicyTagManagerV1) GetPolicyTag(ctx context.Context, req *pb.GetPolicyTagRequest) (*pb.PolicyTag, error) {
	if req.Name == "" {
		return nil, status.Errorf(codes.InvalidArgument, "name is required")
	}

	obj := &pb.PolicyTag{}
	if err := s.storage.Get(ctx, req.Name, obj); err != nil {
		return nil, err
	}
	return obj, nil
}

func (s *PolicyTagManagerV1) DeletePolicyTag(ctx context.Context, req *pb.DeletePolicyTagRequest) (*emptypb.Empty, error) {
	if req.Name == "" {
		return nil, status.Errorf(codes.InvalidArgument, "name is required")
	}

	obj := &pb.PolicyTag{}
	if err := s.storage.Delete(ctx, req.Name, obj); err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, nil
}
