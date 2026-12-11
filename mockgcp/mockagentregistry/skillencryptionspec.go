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

package mockagentregistry

import (
	"context"
	"fmt"
	"strings"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	pb "github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/generated/mockgcp/cloud/agentregistry/v1"
	longrunningpb "google.golang.org/genproto/googleapis/longrunning"
)

type skillEncryptionSpecName struct {
	Project  *projects.ProjectData
	Location string
}

func (s *AgentRegistryServer) parseSkillEncryptionSpecName(name string) (*skillEncryptionSpecName, error) {
	if name == "" {
		return nil, status.Errorf(codes.InvalidArgument, "name must be provided")
	}
	parts := strings.Split(name, "/")
	if len(parts) != 5 || parts[0] != "projects" || parts[2] != "locations" || parts[4] != "skillEncryptionSpec" {
		return nil, status.Errorf(codes.InvalidArgument, "invalid name format %q", name)
	}
	project, err := s.Projects.GetProjectByIDOrNumber(parts[1])
	if err != nil {
		return nil, err
	}
	return &skillEncryptionSpecName{
		Project:  project,
		Location: parts[3],
	}, nil
}

func (n *skillEncryptionSpecName) String() string {
	return fmt.Sprintf("projects/%s/locations/%s/skillEncryptionSpec", n.Project.ID, n.Location)
}

func (s *AgentRegistryServer) defaultSkillEncryptionSpec(name *skillEncryptionSpecName) *pb.SkillEncryptionSpec {
	now := time.Now()
	return &pb.SkillEncryptionSpec{
		Name:       name.String(),
		CreateTime: timestamppb.New(now),
		UpdateTime: timestamppb.New(now),
	}
}

func (s *AgentRegistryServer) GetSkillEncryptionSpec(ctx context.Context, req *pb.GetSkillEncryptionSpecRequest) (*pb.SkillEncryptionSpec, error) {
	name, err := s.parseSkillEncryptionSpecName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	obj := &pb.SkillEncryptionSpec{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			// On real GCP, skillEncryptionSpec is a regional singleton that exists by default.
			obj = s.defaultSkillEncryptionSpec(name)
			if err := s.storage.Create(ctx, fqn, obj); err != nil {
				return nil, err
			}
			return obj, nil
		}
		return nil, err
	}

	return obj, nil
}

func (s *AgentRegistryServer) UpdateSkillEncryptionSpec(ctx context.Context, req *pb.UpdateSkillEncryptionSpecRequest) (*longrunningpb.Operation, error) {
	spec := req.GetSkillEncryptionSpec()
	if spec == nil {
		return nil, status.Errorf(codes.InvalidArgument, "skill_encryption_spec must be provided")
	}

	name, err := s.parseSkillEncryptionSpecName(spec.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	existing := &pb.SkillEncryptionSpec{}
	if err := s.storage.Get(ctx, fqn, existing); err != nil {
		if status.Code(err) == codes.NotFound {
			existing = s.defaultSkillEncryptionSpec(name)
			if err := s.storage.Create(ctx, fqn, existing); err != nil {
				return nil, err
			}
		} else {
			return nil, err
		}
	}

	obj := proto.Clone(existing).(*pb.SkillEncryptionSpec)

	paths := req.GetUpdateMask().GetPaths()
	if len(paths) == 0 {
		paths = []string{"crypto_key_name"}
	}

	for _, path := range paths {
		switch path {
		case "crypto_key_name", "cryptoKeyName":
			obj.CryptoKeyName = spec.GetCryptoKeyName()
		default:
			return nil, status.Errorf(codes.InvalidArgument, "unsupported update_mask path %q", path)
		}
	}

	now := time.Now()
	obj.UpdateTime = timestamppb.New(now)

	if err := s.storage.Update(ctx, fqn, obj); err != nil {
		return nil, err
	}

	prefix := fmt.Sprintf("projects/%s/locations/%s", name.Project.ID, name.Location)
	lroMetadata := &pb.OperationMetadata{
		Target:     name.String(),
		Verb:       "update",
		ApiVersion: "v1",
		CreateTime: timestamppb.New(now),
	}
	return s.operations.StartLRO(ctx, prefix, lroMetadata, func() (proto.Message, error) {
		lroMetadata.EndTime = timestamppb.Now()
		return obj, nil
	})
}
