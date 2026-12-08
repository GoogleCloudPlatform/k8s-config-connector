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

package mockdataform

import (
	"context"
	"fmt"
	"strings"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	gw_v1 "github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/generated/mockgcp/cloud/dataform/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type configName struct {
	Project  *projects.ProjectData
	Location string
}

func (n *configName) String() string {
	return fmt.Sprintf("projects/%s/locations/%s/config", n.Project.ID, n.Location)
}

func (s *MockService) parseDataformConfig(name string) (*configName, error) {
	tokens := strings.Split(name, "/")

	if len(tokens) == 5 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "config" {
		project, err := s.Projects.GetProjectByID(tokens[1])
		if err != nil {
			return nil, err
		}

		return &configName{
			Project:  project,
			Location: tokens[3],
		}, nil
	}
	return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
}

func (r *DataformV1) getConfigInternalMetadata(obj *gw_v1.Config) string {
	if obj != nil && obj.GetDefaultKmsKeyName() != "" {
		return `{"unique_ccfe_id":"042467dc-b38c-4d18-8157-36a5d24909f9"}`
	}
	return `{}`
}

func (r *DataformV1) GetConfig(ctx context.Context, request *gw_v1.GetConfigRequest) (*gw_v1.Config, error) {
	name, err := r.parseDataformConfig(request.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	obj := &gw_v1.Config{}
	if err := r.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			meta := r.getConfigInternalMetadata(nil)
			return &gw_v1.Config{
				Name:             fqn,
				InternalMetadata: &meta,
			}, nil
		}
		return nil, err
	}

	meta := r.getConfigInternalMetadata(obj)
	obj.InternalMetadata = &meta
	return obj, nil
}

func (r *DataformV1) UpdateConfig(ctx context.Context, request *gw_v1.UpdateConfigRequest) (*gw_v1.Config, error) {
	if request.GetConfig() == nil {
		return nil, status.Errorf(codes.InvalidArgument, "config is required")
	}

	name, err := r.parseDataformConfig(request.GetConfig().GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	obj := &gw_v1.Config{}
	exists := true
	if err := r.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			exists = false
			obj = &gw_v1.Config{
				Name: fqn,
			}
		} else {
			return nil, err
		}
	}

	paths := request.GetUpdateMask().GetPaths()
	if len(paths) == 0 {
		obj.DefaultKmsKeyName = request.GetConfig().GetDefaultKmsKeyName()
	} else {
		for _, path := range paths {
			switch path {
			case "default_kms_key_name", "defaultKmsKeyName":
				obj.DefaultKmsKeyName = request.GetConfig().GetDefaultKmsKeyName()
			default:
				return nil, status.Errorf(codes.InvalidArgument, "unsupported update_mask path: %s", path)
			}
		}
	}

	meta := r.getConfigInternalMetadata(obj)
	obj.InternalMetadata = &meta

	if exists {
		if err := r.storage.Update(ctx, fqn, obj); err != nil {
			return nil, err
		}
	} else {
		if err := r.storage.Create(ctx, fqn, obj); err != nil {
			return nil, err
		}
	}

	return obj, nil
}
