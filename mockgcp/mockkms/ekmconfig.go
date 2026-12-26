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
// proto.service: google.cloud.kms.v1.EkmService
// proto.message: google.cloud.kms.v1.EkmConfig

package mockkms

import (
	"context"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	pb "cloud.google.com/go/kms/apiv1/kmspb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
)

type EkmConfigName struct {
	Project  *projects.ProjectData
	Location string
}

func (n *EkmConfigName) String() string {
	return "projects/" + n.Project.ID + "/locations/" + n.Location + "/ekmConfig"
}

// parseEkmConfigName parses a string into an EkmConfigName.
// The expected form is `projects/*/locations/*/ekmConfig`.
func (r *ekmServer) parseEkmConfigName(name string) (*EkmConfigName, error) {
	tokens := strings.Split(name, "/")

	if len(tokens) == 5 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "ekmConfig" {
		project, err := r.Projects.GetProjectByIDOrNumber(tokens[1])
		if err != nil {
			return nil, err
		}

		return &EkmConfigName{
			Project:  project,
			Location: tokens[3],
		}, nil
	}

	return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
}

func (r *ekmServer) GetEkmConfig(ctx context.Context, req *pb.GetEkmConfigRequest) (*pb.EkmConfig, error) {
	name, err := r.parseEkmConfigName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.EkmConfig{}
	if err := r.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			// EkmConfig is a singleton resource that exists by default with empty configuration
			return &pb.EkmConfig{
				Name: fqn,
			}, nil
		}
		return nil, err
	}

	return obj, nil
}

func (r *ekmServer) UpdateEkmConfig(ctx context.Context, req *pb.UpdateEkmConfigRequest) (*pb.EkmConfig, error) {
	if req.GetEkmConfig() == nil {
		return nil, status.Errorf(codes.InvalidArgument, "ekm_config is required")
	}

	name, err := r.parseEkmConfigName(req.GetEkmConfig().GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.EkmConfig{}
	exists := true
	if err := r.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			exists = false
			obj = &pb.EkmConfig{
				Name: fqn,
			}
		} else {
			return nil, err
		}
	}

	paths := req.GetUpdateMask().GetPaths()
	if len(paths) == 0 {
		obj.DefaultEkmConnection = req.GetEkmConfig().GetDefaultEkmConnection()
	} else {
		for _, path := range paths {
			switch path {
			case "default_ekm_connection", "defaultEkmConnection":
				obj.DefaultEkmConnection = req.GetEkmConfig().GetDefaultEkmConnection()
			default:
				return nil, status.Errorf(codes.InvalidArgument, "unsupported update_mask path: %s", path)
			}
		}
	}

	if exists {
		if err := r.storage.Update(ctx, fqn, obj); err != nil {
			return nil, err
		}
	} else {
		if err := r.storage.Create(ctx, fqn, obj); err != nil {
			return nil, err
		}
	}

	return proto.Clone(obj).(*pb.EkmConfig), nil
}
