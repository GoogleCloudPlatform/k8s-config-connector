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
// proto.service: google.logging.v2.ConfigServiceV2
// proto.message: google.logging.v2.CmekSettings

package mocklogging

import (
	"context"
	"fmt"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	pb "cloud.google.com/go/logging/apiv2/loggingpb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
)

type cmekSettingsName struct {
	project        *projects.ProjectData
	folder         string
	organization   string
	billingAccount string
}

func (n *cmekSettingsName) String() string {
	if n.project != nil {
		return fmt.Sprintf("projects/%s/cmekSettings", n.project.ID)
	}
	if n.folder != "" {
		return fmt.Sprintf("folders/%s/cmekSettings", n.folder)
	}
	if n.organization != "" {
		return fmt.Sprintf("organizations/%s/cmekSettings", n.organization)
	}
	if n.billingAccount != "" {
		return fmt.Sprintf("billingAccounts/%s/cmekSettings", n.billingAccount)
	}
	return ""
}

func (s *configServiceV2) parseCmekSettingsName(name string) (*cmekSettingsName, error) {
	name = strings.TrimSuffix(name, "/cmekSettings")
	tokens := strings.Split(name, "/")
	if len(tokens) == 2 {
		switch tokens[0] {
		case "projects":
			project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
			if err != nil {
				return nil, err
			}
			return &cmekSettingsName{project: project}, nil
		case "folders":
			return &cmekSettingsName{folder: tokens[1]}, nil
		case "organizations":
			return &cmekSettingsName{organization: tokens[1]}, nil
		case "billingAccounts":
			return &cmekSettingsName{billingAccount: tokens[1]}, nil
		}
	}
	return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
}

func (s *configServiceV2) defaultCmekSettings(name *cmekSettingsName) *pb.CmekSettings {
	obj := &pb.CmekSettings{
		Name: name.String(),
	}
	if name.project != nil {
		obj.ServiceAccountId = fmt.Sprintf("service-%d@gcp-sa-logging.iam.gserviceaccount.com", name.project.Number)
	} else if name.folder != "" {
		obj.ServiceAccountId = fmt.Sprintf("service-folder-%s@gcp-sa-logging.iam.gserviceaccount.com", name.folder)
	} else if name.organization != "" {
		obj.ServiceAccountId = fmt.Sprintf("service-org-%s@gcp-sa-logging.iam.gserviceaccount.com", name.organization)
	} else if name.billingAccount != "" {
		obj.ServiceAccountId = fmt.Sprintf("service-billing-%s@gcp-sa-logging.iam.gserviceaccount.com", name.billingAccount)
	}
	return obj
}

func (s *configServiceV2) GetCmekSettings(ctx context.Context, req *pb.GetCmekSettingsRequest) (*pb.CmekSettings, error) {
	name, err := s.parseCmekSettingsName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	obj := &pb.CmekSettings{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			// CmekSettings is a singleton resource that exists by default
			obj = s.defaultCmekSettings(name)
			if err := s.storage.Create(ctx, fqn, obj); err != nil {
				return nil, err
			}
			return obj, nil
		}
		return nil, err
	}

	return obj, nil
}

func (s *configServiceV2) UpdateCmekSettings(ctx context.Context, req *pb.UpdateCmekSettingsRequest) (*pb.CmekSettings, error) {
	name, err := s.parseCmekSettingsName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	existing := &pb.CmekSettings{}
	if err := s.storage.Get(ctx, fqn, existing); err != nil {
		if status.Code(err) == codes.NotFound {
			existing = s.defaultCmekSettings(name)
			if err := s.storage.Create(ctx, fqn, existing); err != nil {
				return nil, err
			}
		} else {
			return nil, err
		}
	}

	updated := proto.CloneOf(existing)
	paths := req.GetUpdateMask().GetPaths()
	if len(paths) == 0 {
		if req.GetCmekSettings().GetKmsKeyName() != "" {
			updated.KmsKeyName = req.GetCmekSettings().GetKmsKeyName()
		}
		if req.GetCmekSettings().GetKmsKeyVersionName() != "" {
			updated.KmsKeyVersionName = req.GetCmekSettings().GetKmsKeyVersionName()
		}
	} else {
		for _, path := range paths {
			switch path {
			case "kms_key_name", "kmsKeyName":
				updated.KmsKeyName = req.GetCmekSettings().GetKmsKeyName()
			case "kms_key_version_name", "kmsKeyVersionName":
				updated.KmsKeyVersionName = req.GetCmekSettings().GetKmsKeyVersionName()
			default:
				return nil, status.Errorf(codes.InvalidArgument, "update_mask path %q not supported by mockgcp", path)
			}
		}
	}

	if err := s.storage.Update(ctx, fqn, updated); err != nil {
		return nil, err
	}

	return updated, nil
}
