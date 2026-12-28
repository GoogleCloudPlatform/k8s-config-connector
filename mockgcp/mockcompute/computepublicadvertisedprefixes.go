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
// proto.service: google.cloud.compute.v1.PublicAdvertisedPrefixes
// proto.message: google.cloud.compute.v1.PublicAdvertisedPrefix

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

type PublicAdvertisedPrefixesV1 struct {
	*MockService
	pb.UnimplementedPublicAdvertisedPrefixesServer
}

type globalPublicAdvertisedPrefixName struct {
	Project *projects.ProjectData
	Name    string
}

func (n *globalPublicAdvertisedPrefixName) String() string {
	return "projects/" + n.Project.ID + "/global/publicAdvertisedPrefixes/" + n.Name
}

func (s *MockService) parseGlobalPublicAdvertisedPrefixName(name string) (*globalPublicAdvertisedPrefixName, error) {
	name = strings.TrimPrefix(name, "https://www.googleapis.com/compute/beta/")
	name = strings.TrimPrefix(name, "https://www.googleapis.com/compute/v1/")
	name = strings.TrimPrefix(name, "https://compute.googleapis.com/compute/v1/")
	name = strings.TrimPrefix(name, "https://compute.googleapis.com/compute/beta/")
	name = strings.TrimPrefix(name, "/")

	tokens := strings.Split(name, "/")
	if len(tokens) == 5 && tokens[0] == "projects" && tokens[2] == "global" && tokens[3] == "publicAdvertisedPrefixes" {
		project, err := s.Projects.GetProjectByID(tokens[1])
		if err != nil {
			return nil, err
		}
		return &globalPublicAdvertisedPrefixName{
			Project: project,
			Name:    tokens[4],
		}, nil
	}
	return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
}

func (s *PublicAdvertisedPrefixesV1) populateDefaults(ctx context.Context, fqn string, obj *pb.PublicAdvertisedPrefix) {
	if obj.Kind == nil {
		obj.Kind = PtrTo("compute#publicAdvertisedPrefix")
	}
	if obj.SelfLink == nil {
		obj.SelfLink = PtrTo(BuildComputeSelfLink(ctx, fqn))
	}
	if obj.CreationTimestamp == nil {
		obj.CreationTimestamp = PtrTo(s.nowString())
	}
	if obj.Status == nil {
		obj.Status = PtrTo("INITIAL")
	}
	if obj.Fingerprint == nil {
		obj.Fingerprint = PtrTo(computeFingerprint(obj))
	}
}

func (s *PublicAdvertisedPrefixesV1) Get(ctx context.Context, req *pb.GetPublicAdvertisedPrefixeRequest) (*pb.PublicAdvertisedPrefix, error) {
	reqName := "projects/" + req.GetProject() + "/global/publicAdvertisedPrefixes/" + req.GetPublicAdvertisedPrefix()
	name, err := s.parseGlobalPublicAdvertisedPrefixName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	obj := &pb.PublicAdvertisedPrefix{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "The resource '%s' was not found", fqn)
		}
		return nil, err
	}

	return obj, nil
}

func (s *PublicAdvertisedPrefixesV1) Insert(ctx context.Context, req *pb.InsertPublicAdvertisedPrefixeRequest) (*pb.Operation, error) {
	reqName := "projects/" + req.GetProject() + "/global/publicAdvertisedPrefixes/" + req.GetPublicAdvertisedPrefixResource().GetName()
	name, err := s.parseGlobalPublicAdvertisedPrefixName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	id := s.generateID()

	obj := proto.Clone(req.GetPublicAdvertisedPrefixResource()).(*pb.PublicAdvertisedPrefix)
	obj.Id = &id
	s.populateDefaults(ctx, fqn, obj)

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

func (s *PublicAdvertisedPrefixesV1) Patch(ctx context.Context, req *pb.PatchPublicAdvertisedPrefixeRequest) (*pb.Operation, error) {
	reqName := "projects/" + req.GetProject() + "/global/publicAdvertisedPrefixes/" + req.GetPublicAdvertisedPrefix()
	name, err := s.parseGlobalPublicAdvertisedPrefixName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.PublicAdvertisedPrefix{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "The resource '%s' was not found", fqn)
		}
		return nil, err
	}

	patched := req.GetPublicAdvertisedPrefixResource()
	if patched.Description != nil {
		obj.Description = patched.Description
	}
	if patched.Status != nil {
		obj.Status = patched.Status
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

func (s *PublicAdvertisedPrefixesV1) Delete(ctx context.Context, req *pb.DeletePublicAdvertisedPrefixeRequest) (*pb.Operation, error) {
	reqName := "projects/" + req.GetProject() + "/global/publicAdvertisedPrefixes/" + req.GetPublicAdvertisedPrefix()
	name, err := s.parseGlobalPublicAdvertisedPrefixName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	deleted := &pb.PublicAdvertisedPrefix{}
	if err := s.storage.Get(ctx, fqn, deleted); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "The resource '%s' was not found", fqn)
		}
		return nil, err
	}

	if err := s.storage.Delete(ctx, fqn, deleted); err != nil {
		return nil, err
	}

	op := &pb.Operation{
		TargetId:      deleted.Id,
		TargetLink:    deleted.SelfLink,
		OperationType: PtrTo("delete"),
		User:          PtrTo("user@example.com"),
	}
	return s.startGlobalLRO(ctx, name.Project.ID, op, func() (proto.Message, error) {
		return deleted, nil
	})
}

func (s *PublicAdvertisedPrefixesV1) List(ctx context.Context, req *pb.ListPublicAdvertisedPrefixesRequest) (*pb.PublicAdvertisedPrefixList, error) {
	project, err := s.Projects.GetProjectByID(req.GetProject())
	if err != nil {
		return nil, err
	}

	findPrefix := fmt.Sprintf("projects/%s/global/publicAdvertisedPrefixes/", project.ID)
	response := &pb.PublicAdvertisedPrefixList{
		Id:       PtrTo(strconv.FormatUint(s.generateID(), 10)),
		Kind:     PtrTo("compute#publicAdvertisedPrefixList"),
		SelfLink: PtrTo(BuildComputeSelfLink(ctx, fmt.Sprintf("projects/%s/global/publicAdvertisedPrefixes", project.ID))),
	}

	findKind := (&pb.PublicAdvertisedPrefix{}).ProtoReflect().Descriptor()
	if err := s.storage.List(ctx, findKind, storage.ListOptions{Prefix: findPrefix}, func(obj proto.Message) error {
		item := obj.(*pb.PublicAdvertisedPrefix)
		response.Items = append(response.Items, item)
		return nil
	}); err != nil {
		return nil, err
	}

	return response, nil
}

func (s *PublicAdvertisedPrefixesV1) Announce(ctx context.Context, req *pb.AnnouncePublicAdvertisedPrefixeRequest) (*pb.Operation, error) {
	reqName := "projects/" + req.GetProject() + "/global/publicAdvertisedPrefixes/" + req.GetPublicAdvertisedPrefix()
	name, err := s.parseGlobalPublicAdvertisedPrefixName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.PublicAdvertisedPrefix{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "The resource '%s' was not found", fqn)
		}
		return nil, err
	}

	obj.Status = PtrTo("PREFIX_CONFIGURATION_IN_PROGRESS")
	if err := s.storage.Update(ctx, fqn, obj); err != nil {
		return nil, err
	}

	op := &pb.Operation{
		TargetId:      obj.Id,
		TargetLink:    obj.SelfLink,
		OperationType: PtrTo("announce"),
		User:          PtrTo("user@example.com"),
	}
	return s.startGlobalLRO(ctx, name.Project.ID, op, func() (proto.Message, error) {
		return obj, nil
	})
}

func (s *PublicAdvertisedPrefixesV1) Withdraw(ctx context.Context, req *pb.WithdrawPublicAdvertisedPrefixeRequest) (*pb.Operation, error) {
	reqName := "projects/" + req.GetProject() + "/global/publicAdvertisedPrefixes/" + req.GetPublicAdvertisedPrefix()
	name, err := s.parseGlobalPublicAdvertisedPrefixName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.PublicAdvertisedPrefix{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "The resource '%s' was not found", fqn)
		}
		return nil, err
	}

	obj.Status = PtrTo("PREFIX_REMOVAL_IN_PROGRESS")
	if err := s.storage.Update(ctx, fqn, obj); err != nil {
		return nil, err
	}

	op := &pb.Operation{
		TargetId:      obj.Id,
		TargetLink:    obj.SelfLink,
		OperationType: PtrTo("withdraw"),
		User:          PtrTo("user@example.com"),
	}
	return s.startGlobalLRO(ctx, name.Project.ID, op, func() (proto.Message, error) {
		return obj, nil
	})
}
