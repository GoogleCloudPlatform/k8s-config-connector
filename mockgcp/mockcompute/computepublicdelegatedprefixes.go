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
// proto.service: google.cloud.compute.v1.PublicDelegatedPrefixes
// proto.message: google.cloud.compute.v1.PublicDelegatedPrefix

package mockcompute

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	pb "github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/generated/mockgcp/cloud/compute/v1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
)

type PublicDelegatedPrefixesV1 struct {
	*MockService
	pb.UnimplementedPublicDelegatedPrefixesServer
}

type GlobalPublicDelegatedPrefixesV1 struct {
	*MockService
	pb.UnimplementedGlobalPublicDelegatedPrefixesServer
}

type publicDelegatedPrefixName struct {
	Project *projects.ProjectData
	Region  string // empty for global
	Name    string
}

func (n *publicDelegatedPrefixName) String() string {
	if n.Region != "" {
		return "projects/" + n.Project.ID + "/regions/" + n.Region + "/publicDelegatedPrefixes/" + n.Name
	}
	return "projects/" + n.Project.ID + "/global/publicDelegatedPrefixes/" + n.Name
}

func (s *MockService) parsePublicDelegatedPrefixName(name string) (*publicDelegatedPrefixName, error) {
	name = strings.TrimPrefix(name, "https://www.googleapis.com/compute/beta/")
	name = strings.TrimPrefix(name, "https://www.googleapis.com/compute/v1/")
	name = strings.TrimPrefix(name, "https://compute.googleapis.com/compute/v1/")
	name = strings.TrimPrefix(name, "https://compute.googleapis.com/compute/beta/")
	name = strings.TrimPrefix(name, "/")

	tokens := strings.Split(name, "/")
	if len(tokens) == 5 && tokens[0] == "projects" && tokens[2] == "global" && tokens[3] == "publicDelegatedPrefixes" {
		project, err := s.Projects.GetProjectByID(tokens[1])
		if err != nil {
			return nil, err
		}
		return &publicDelegatedPrefixName{
			Project: project,
			Name:    tokens[4],
		}, nil
	}
	if len(tokens) == 6 && tokens[0] == "projects" && tokens[2] == "regions" && tokens[4] == "publicDelegatedPrefixes" {
		project, err := s.Projects.GetProjectByID(tokens[1])
		if err != nil {
			return nil, err
		}
		return &publicDelegatedPrefixName{
			Project: project,
			Region:  tokens[3],
			Name:    tokens[5],
		}, nil
	}
	return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
}

func (s *MockService) populatePublicDelegatedPrefixDefaults(ctx context.Context, fqn string, region string, obj *pb.PublicDelegatedPrefix) {
	if obj.Kind == nil {
		obj.Kind = PtrTo("compute#publicDelegatedPrefix")
	}
	if obj.SelfLink == nil {
		obj.SelfLink = PtrTo(BuildComputeSelfLink(ctx, fqn))
	}
	if obj.CreationTimestamp == nil {
		obj.CreationTimestamp = PtrTo(s.nowString())
	}
	if obj.Status == nil {
		obj.Status = PtrTo("INITIALIZING")
	}
	if region != "" && obj.Region == nil {
		obj.Region = PtrTo(BuildComputeSelfLink(ctx, fmt.Sprintf("projects/%s/regions/%s", strings.Split(fqn, "/")[1], region)))
	}
	if obj.Fingerprint == nil {
		obj.Fingerprint = PtrTo(computeFingerprint(obj))
	}
}

// Regional PublicDelegatedPrefixes implementation

func (s *PublicDelegatedPrefixesV1) Get(ctx context.Context, req *pb.GetPublicDelegatedPrefixeRequest) (*pb.PublicDelegatedPrefix, error) {
	project, err := s.Projects.GetProjectByID(req.GetProject())
	if err != nil {
		return nil, err
	}
	name := &publicDelegatedPrefixName{
		Project: project,
		Region:  req.GetRegion(),
		Name:    req.GetPublicDelegatedPrefix(),
	}

	fqn := name.String()
	obj := &pb.PublicDelegatedPrefix{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "The resource '%s' was not found", fqn)
		}
		return nil, err
	}

	return obj, nil
}

func (s *PublicDelegatedPrefixesV1) Insert(ctx context.Context, req *pb.InsertPublicDelegatedPrefixeRequest) (*pb.Operation, error) {
	project, err := s.Projects.GetProjectByID(req.GetProject())
	if err != nil {
		return nil, err
	}
	resource := req.GetPublicDelegatedPrefixResource()
	prefixName := resource.GetName()
	name := &publicDelegatedPrefixName{
		Project: project,
		Region:  req.GetRegion(),
		Name:    prefixName,
	}

	fqn := name.String()
	id := s.generateID()

	obj := proto.Clone(resource).(*pb.PublicDelegatedPrefix)
	obj.Id = &id
	s.populatePublicDelegatedPrefixDefaults(ctx, fqn, req.GetRegion(), obj)

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	op := &pb.Operation{
		TargetId:      obj.Id,
		TargetLink:    obj.SelfLink,
		OperationType: PtrTo("insert"),
		User:          PtrTo("user@example.com"),
	}
	return s.startRegionalLRO(ctx, name.Project.ID, name.Region, op, func() (proto.Message, error) {
		return obj, nil
	})
}

func (s *PublicDelegatedPrefixesV1) Patch(ctx context.Context, req *pb.PatchPublicDelegatedPrefixeRequest) (*pb.Operation, error) {
	project, err := s.Projects.GetProjectByID(req.GetProject())
	if err != nil {
		return nil, err
	}
	name := &publicDelegatedPrefixName{
		Project: project,
		Region:  req.GetRegion(),
		Name:    req.GetPublicDelegatedPrefix(),
	}

	fqn := name.String()
	obj := &pb.PublicDelegatedPrefix{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "The resource '%s' was not found", fqn)
		}
		return nil, err
	}

	patch := req.GetPublicDelegatedPrefixResource()
	if patch.GetFingerprint() != "" && obj.GetFingerprint() != "" && patch.GetFingerprint() != obj.GetFingerprint() {
		return nil, status.Errorf(codes.FailedPrecondition, "Fingerprint %q does not match current %q", patch.GetFingerprint(), obj.GetFingerprint())
	}

	if patch.Description != nil {
		obj.Description = patch.Description
	}
	if patch.PublicDelegatedSubPrefixs != nil {
		obj.PublicDelegatedSubPrefixs = patch.PublicDelegatedSubPrefixs
	}
	obj.Fingerprint = PtrTo(computeFingerprint(obj))

	if err := s.storage.Update(ctx, fqn, obj); err != nil {
		return nil, err
	}

	op := &pb.Operation{
		TargetId:      obj.Id,
		TargetLink:    obj.SelfLink,
		OperationType: PtrTo("patch"),
		User:          PtrTo("user@example.com"),
	}
	return s.startRegionalLRO(ctx, name.Project.ID, name.Region, op, func() (proto.Message, error) {
		return obj, nil
	})
}

func (s *PublicDelegatedPrefixesV1) Delete(ctx context.Context, req *pb.DeletePublicDelegatedPrefixeRequest) (*pb.Operation, error) {
	project, err := s.Projects.GetProjectByID(req.GetProject())
	if err != nil {
		return nil, err
	}
	name := &publicDelegatedPrefixName{
		Project: project,
		Region:  req.GetRegion(),
		Name:    req.GetPublicDelegatedPrefix(),
	}

	fqn := name.String()
	oldObj := &pb.PublicDelegatedPrefix{}
	if err := s.storage.Delete(ctx, fqn, oldObj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "The resource '%s' was not found", fqn)
		}
		return nil, err
	}

	op := &pb.Operation{
		TargetId:      oldObj.Id,
		TargetLink:    oldObj.SelfLink,
		OperationType: PtrTo("delete"),
		User:          PtrTo("user@example.com"),
	}
	return s.startRegionalLRO(ctx, name.Project.ID, name.Region, op, func() (proto.Message, error) {
		return oldObj, nil
	})
}

func (s *PublicDelegatedPrefixesV1) List(ctx context.Context, req *pb.ListPublicDelegatedPrefixesRequest) (*pb.PublicDelegatedPrefixList, error) {
	project, err := s.Projects.GetProjectByID(req.GetProject())
	if err != nil {
		return nil, err
	}

	prefix := fmt.Sprintf("projects/%s/regions/%s/publicDelegatedPrefixes/", project.ID, req.GetRegion())
	var items []*pb.PublicDelegatedPrefix
	findKind := (&pb.PublicDelegatedPrefix{}).ProtoReflect().Descriptor()
	if err := s.storage.List(ctx, findKind, storage.ListOptions{Prefix: prefix}, func(obj proto.Message) error {
		items = append(items, obj.(*pb.PublicDelegatedPrefix))
		return nil
	}); err != nil {
		return nil, err
	}

	return &pb.PublicDelegatedPrefixList{
		Items: items,
		Id:    PtrTo(strconv.FormatUint(s.generateID(), 10)),
		Kind:  PtrTo("compute#publicDelegatedPrefixList"),
	}, nil
}

// Global PublicDelegatedPrefixes implementation

func (s *GlobalPublicDelegatedPrefixesV1) Get(ctx context.Context, req *pb.GetGlobalPublicDelegatedPrefixeRequest) (*pb.PublicDelegatedPrefix, error) {
	project, err := s.Projects.GetProjectByID(req.GetProject())
	if err != nil {
		return nil, err
	}
	name := &publicDelegatedPrefixName{
		Project: project,
		Name:    req.GetPublicDelegatedPrefix(),
	}

	fqn := name.String()
	obj := &pb.PublicDelegatedPrefix{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "The resource '%s' was not found", fqn)
		}
		return nil, err
	}

	return obj, nil
}

func (s *GlobalPublicDelegatedPrefixesV1) Insert(ctx context.Context, req *pb.InsertGlobalPublicDelegatedPrefixeRequest) (*pb.Operation, error) {
	project, err := s.Projects.GetProjectByID(req.GetProject())
	if err != nil {
		return nil, err
	}
	resource := req.GetPublicDelegatedPrefixResource()
	name := &publicDelegatedPrefixName{
		Project: project,
		Name:    resource.GetName(),
	}

	fqn := name.String()
	id := s.generateID()

	obj := proto.Clone(resource).(*pb.PublicDelegatedPrefix)
	obj.Id = &id
	s.populatePublicDelegatedPrefixDefaults(ctx, fqn, "", obj)

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	op := &pb.Operation{
		TargetId:      obj.Id,
		TargetLink:    obj.SelfLink,
		OperationType: PtrTo("insert"),
		User:          PtrTo("user@example.com"),
	}
	return s.startGlobalLRO(ctx, name.Project.ID, op, func() (proto.Message, error) {
		return obj, nil
	})
}

func (s *GlobalPublicDelegatedPrefixesV1) Patch(ctx context.Context, req *pb.PatchGlobalPublicDelegatedPrefixeRequest) (*pb.Operation, error) {
	project, err := s.Projects.GetProjectByID(req.GetProject())
	if err != nil {
		return nil, err
	}
	name := &publicDelegatedPrefixName{
		Project: project,
		Name:    req.GetPublicDelegatedPrefix(),
	}

	fqn := name.String()
	obj := &pb.PublicDelegatedPrefix{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "The resource '%s' was not found", fqn)
		}
		return nil, err
	}

	patch := req.GetPublicDelegatedPrefixResource()
	if patch.GetFingerprint() != "" && obj.GetFingerprint() != "" && patch.GetFingerprint() != obj.GetFingerprint() {
		return nil, status.Errorf(codes.FailedPrecondition, "Fingerprint %q does not match current %q", patch.GetFingerprint(), obj.GetFingerprint())
	}

	if patch.Description != nil {
		obj.Description = patch.Description
	}
	if patch.PublicDelegatedSubPrefixs != nil {
		obj.PublicDelegatedSubPrefixs = patch.PublicDelegatedSubPrefixs
	}
	obj.Fingerprint = PtrTo(computeFingerprint(obj))

	if err := s.storage.Update(ctx, fqn, obj); err != nil {
		return nil, err
	}

	op := &pb.Operation{
		TargetId:      obj.Id,
		TargetLink:    obj.SelfLink,
		OperationType: PtrTo("patch"),
		User:          PtrTo("user@example.com"),
	}
	return s.startGlobalLRO(ctx, name.Project.ID, op, func() (proto.Message, error) {
		return obj, nil
	})
}

func (s *GlobalPublicDelegatedPrefixesV1) Delete(ctx context.Context, req *pb.DeleteGlobalPublicDelegatedPrefixeRequest) (*pb.Operation, error) {
	project, err := s.Projects.GetProjectByID(req.GetProject())
	if err != nil {
		return nil, err
	}
	name := &publicDelegatedPrefixName{
		Project: project,
		Name:    req.GetPublicDelegatedPrefix(),
	}

	fqn := name.String()
	oldObj := &pb.PublicDelegatedPrefix{}
	if err := s.storage.Delete(ctx, fqn, oldObj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "The resource '%s' was not found", fqn)
		}
		return nil, err
	}

	op := &pb.Operation{
		TargetId:      oldObj.Id,
		TargetLink:    oldObj.SelfLink,
		OperationType: PtrTo("delete"),
		User:          PtrTo("user@example.com"),
	}
	return s.startGlobalLRO(ctx, name.Project.ID, op, func() (proto.Message, error) {
		return oldObj, nil
	})
}

func (s *GlobalPublicDelegatedPrefixesV1) List(ctx context.Context, req *pb.ListGlobalPublicDelegatedPrefixesRequest) (*pb.PublicDelegatedPrefixList, error) {
	project, err := s.Projects.GetProjectByID(req.GetProject())
	if err != nil {
		return nil, err
	}

	prefix := fmt.Sprintf("projects/%s/global/publicDelegatedPrefixes/", project.ID)
	var items []*pb.PublicDelegatedPrefix
	findKind := (&pb.PublicDelegatedPrefix{}).ProtoReflect().Descriptor()
	if err := s.storage.List(ctx, findKind, storage.ListOptions{Prefix: prefix}, func(obj proto.Message) error {
		items = append(items, obj.(*pb.PublicDelegatedPrefix))
		return nil
	}); err != nil {
		return nil, err
	}

	return &pb.PublicDelegatedPrefixList{
		Items: items,
		Id:    PtrTo(strconv.FormatUint(s.generateID(), 10)),
		Kind:  PtrTo("compute#publicDelegatedPrefixList"),
	}, nil
}
