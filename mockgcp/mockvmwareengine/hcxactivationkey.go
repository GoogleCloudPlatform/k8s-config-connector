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
// proto.service: google.cloud.vmwareengine.v1.VmwareEngine
// proto.message: google.cloud.vmwareengine.v1.HcxActivationKey

package mockvmwareengine

import (
	"context"
	"fmt"
	"strings"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	timestamppb "google.golang.org/protobuf/types/known/timestamppb"

	pb "cloud.google.com/go/vmwareengine/apiv1/vmwareenginepb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
	"github.com/google/uuid"
	longrunningpb "google.golang.org/genproto/googleapis/longrunning"
)

type hcxActivationKeyName struct {
	Project            *projects.ProjectData
	Location           string
	PrivateCloudID     string
	HcxActivationKeyID string
}

func (n *hcxActivationKeyName) String() string {
	return fmt.Sprintf("projects/%s/locations/%s/privateClouds/%s/hcxActivationKeys/%s",
		n.Project.ID, n.Location, n.PrivateCloudID, n.HcxActivationKeyID)
}

func (s *MockService) parseHcxActivationKeyName(name string) (*hcxActivationKeyName, error) {
	tokens := strings.Split(name, "/")

	if len(tokens) == 8 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "privateClouds" && tokens[6] == "hcxActivationKeys" {
		project, err := s.Projects.GetProjectByID(tokens[1])
		if err != nil {
			return nil, err
		}

		name := &hcxActivationKeyName{
			Project:            project,
			Location:           tokens[3],
			PrivateCloudID:     tokens[5],
			HcxActivationKeyID: tokens[7],
		}

		return name, nil
	}

	return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
}

func (s *VMwareEngineV1) GetHcxActivationKey(ctx context.Context, req *pb.GetHcxActivationKeyRequest) (*pb.HcxActivationKey, error) {
	name, err := s.parseHcxActivationKeyName(req.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.HcxActivationKey{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	return obj, nil
}

func (s *VMwareEngineV1) CreateHcxActivationKey(ctx context.Context, req *pb.CreateHcxActivationKeyRequest) (*longrunningpb.Operation, error) {
	reqName := req.Parent + "/hcxActivationKeys/" + req.HcxActivationKeyId
	name, err := s.parseHcxActivationKeyName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	now := time.Now()

	obj := proto.Clone(req.GetHcxActivationKey()).(*pb.HcxActivationKey)
	if obj == nil {
		obj = &pb.HcxActivationKey{}
	}
	obj.Name = fqn
	obj.CreateTime = timestamppb.New(now)
	obj.State = pb.HcxActivationKey_AVAILABLE
	obj.ActivationKey = strings.ToUpper(uuid.New().String())
	obj.Uid = uuid.New().String()

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	prefix := fmt.Sprintf("projects/%s/locations/%s", name.Project.ID, name.Location)
	metadata := &pb.OperationMetadata{
		ApiVersion: "v1",
		CreateTime: timestamppb.New(now),
		Target:     name.String(),
		Verb:       "create",
	}
	return s.operations.StartLRO(ctx, prefix, metadata, func() (proto.Message, error) {
		metadata.EndTime = timestamppb.Now()
		return obj, nil
	})
}

func (s *VMwareEngineV1) ListHcxActivationKeys(ctx context.Context, req *pb.ListHcxActivationKeysRequest) (*pb.ListHcxActivationKeysResponse, error) {
	parent := req.Parent
	tokens := strings.Split(parent, "/")
	if len(tokens) != 6 || tokens[0] != "projects" || tokens[2] != "locations" || tokens[4] != "privateClouds" {
		return nil, status.Errorf(codes.InvalidArgument, "parent %q is not valid", parent)
	}

	response := &pb.ListHcxActivationKeysResponse{}
	findPrefix := parent + "/hcxActivationKeys/"

	var keys []string
	keyKind := (&pb.HcxActivationKey{}).ProtoReflect().Descriptor()
	if err := s.storage.List(ctx, keyKind, storage.ListOptions{
		Prefix: findPrefix,
	}, func(obj proto.Message) error {
		item := obj.(*pb.HcxActivationKey)
		keys = append(keys, item.Name)
		return nil
	}); err != nil {
		return nil, err
	}

	for _, k := range keys {
		item := &pb.HcxActivationKey{}
		if err := s.storage.Get(ctx, k, item); err != nil {
			return nil, err
		}
		response.HcxActivationKeys = append(response.HcxActivationKeys, item)
	}

	return response, nil
}
