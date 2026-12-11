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
// proto.service: google.cloud.discoveryengine.v1.AclConfigService
// proto.message: google.cloud.discoveryengine.v1.AclConfig

package mockdiscoveryengine

import (
	"context"
	"fmt"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	pb "cloud.google.com/go/discoveryengine/apiv1/discoveryenginepb"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
)

type aclConfigService struct {
	*MockService
	pb.UnimplementedAclConfigServiceServer
}

func (s *aclConfigService) GetAclConfig(ctx context.Context, req *pb.GetAclConfigRequest) (*pb.AclConfig, error) {
	name, err := s.parseAclConfigName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	obj := &pb.AclConfig{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			obj = &pb.AclConfig{
				Name:      fqn,
				IdpConfig: &pb.IdpConfig{},
			}
			if err := s.storage.Create(ctx, fqn, obj); err != nil {
				return nil, err
			}
		} else {
			return nil, err
		}
	}
	return obj, nil
}

func (s *aclConfigService) UpdateAclConfig(ctx context.Context, req *pb.UpdateAclConfigRequest) (*pb.AclConfig, error) {
	if req.GetAclConfig() == nil {
		return nil, status.Errorf(codes.InvalidArgument, "acl_config is required")
	}

	name, err := s.parseAclConfigName(req.GetAclConfig().GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	obj := &pb.AclConfig{}

	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			obj = proto.Clone(req.GetAclConfig()).(*pb.AclConfig)
			obj.Name = fqn
			if obj.IdpConfig == nil {
				obj.IdpConfig = &pb.IdpConfig{}
			}
			if err := s.storage.Create(ctx, fqn, obj); err != nil {
				return nil, err
			}
			return obj, nil
		}
		return nil, err
	}

	newObj := proto.Clone(req.GetAclConfig()).(*pb.AclConfig)
	newObj.Name = fqn
	if newObj.IdpConfig == nil {
		newObj.IdpConfig = &pb.IdpConfig{}
	}

	if err := s.storage.Update(ctx, fqn, newObj); err != nil {
		return nil, err
	}
	return newObj, nil
}

type aclConfigName struct {
	Project  *projects.ProjectData
	Location string
}

func (n *aclConfigName) String() string {
	return fmt.Sprintf("projects/%d/locations/%s/aclConfig", n.Project.Number, n.Location)
}

func (s *MockService) parseAclConfigName(name string) (*aclConfigName, error) {
	tokens := strings.Split(name, "/")
	if len(tokens) == 5 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "aclConfig" {
		project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
		if err != nil {
			return nil, err
		}
		return &aclConfigName{
			Project:  project,
			Location: tokens[3],
		}, nil
	}
	return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
}
