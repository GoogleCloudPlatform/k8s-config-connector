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
// proto.message: google.logging.v2.Settings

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

type settingsName struct {
	project        *projects.ProjectData
	folder         string
	organization   string
	billingAccount string
}

func (n *settingsName) String() string {
	if n.project != nil {
		return fmt.Sprintf("projects/%s/settings", n.project.ID)
	}
	if n.folder != "" {
		return fmt.Sprintf("folders/%s/settings", n.folder)
	}
	if n.organization != "" {
		return fmt.Sprintf("organizations/%s/settings", n.organization)
	}
	if n.billingAccount != "" {
		return fmt.Sprintf("billingAccounts/%s/settings", n.billingAccount)
	}
	return ""
}

func (s *configServiceV2) parseSettingsName(name string) (*settingsName, error) {
	name = strings.TrimSuffix(name, "/settings")
	tokens := strings.Split(name, "/")
	if len(tokens) == 2 {
		switch tokens[0] {
		case "projects":
			project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
			if err != nil {
				return nil, err
			}
			return &settingsName{project: project}, nil
		case "folders":
			return &settingsName{folder: tokens[1]}, nil
		case "organizations":
			return &settingsName{organization: tokens[1]}, nil
		case "billingAccounts":
			return &settingsName{billingAccount: tokens[1]}, nil
		}
	}
	return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
}

func (s *configServiceV2) defaultSettings(name *settingsName) *pb.Settings {
	obj := &pb.Settings{
		Name: name.String(),
	}
	if name.project != nil {
		obj.KmsServiceAccountId = fmt.Sprintf("service-%d@gcp-sa-logging.iam.gserviceaccount.com", name.project.Number)
	} else if name.folder != "" {
		obj.KmsServiceAccountId = fmt.Sprintf("service-folder-%s@gcp-sa-logging.iam.gserviceaccount.com", name.folder)
	} else if name.organization != "" {
		obj.KmsServiceAccountId = fmt.Sprintf("service-org-%s@gcp-sa-logging.iam.gserviceaccount.com", name.organization)
	} else if name.billingAccount != "" {
		obj.KmsServiceAccountId = fmt.Sprintf("service-billing-%s@gcp-sa-logging.iam.gserviceaccount.com", name.billingAccount)
	}
	return obj
}

func (s *configServiceV2) GetSettings(ctx context.Context, req *pb.GetSettingsRequest) (*pb.Settings, error) {
	name, err := s.parseSettingsName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	obj := &pb.Settings{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			// Settings is a singleton resource that exists by default
			obj = s.defaultSettings(name)
			if err := s.storage.Create(ctx, fqn, obj); err != nil {
				return nil, err
			}
			return obj, nil
		}
		return nil, err
	}

	return obj, nil
}

func (s *configServiceV2) UpdateSettings(ctx context.Context, req *pb.UpdateSettingsRequest) (*pb.Settings, error) {
	reqName := req.GetName()
	if reqName == "" && req.GetSettings() != nil {
		reqName = req.GetSettings().GetName()
	}
	name, err := s.parseSettingsName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	existing := &pb.Settings{}
	if err := s.storage.Get(ctx, fqn, existing); err != nil {
		if status.Code(err) == codes.NotFound {
			existing = s.defaultSettings(name)
			if err := s.storage.Create(ctx, fqn, existing); err != nil {
				return nil, err
			}
		} else {
			return nil, err
		}
	}

	updated := proto.Clone(existing).(*pb.Settings)
	paths := req.GetUpdateMask().GetPaths()
	if len(paths) == 0 {
		if req.GetSettings().GetKmsKeyName() != "" {
			updated.KmsKeyName = req.GetSettings().GetKmsKeyName()
		}
		if req.GetSettings().GetStorageLocation() != "" {
			updated.StorageLocation = req.GetSettings().GetStorageLocation()
		}
		updated.DisableDefaultSink = req.GetSettings().GetDisableDefaultSink()
	} else {
		for _, path := range paths {
			switch path {
			case "kms_key_name", "kmsKeyName":
				updated.KmsKeyName = req.GetSettings().GetKmsKeyName()
			case "storage_location", "storageLocation":
				updated.StorageLocation = req.GetSettings().GetStorageLocation()
			case "disable_default_sink", "disableDefaultSink":
				updated.DisableDefaultSink = req.GetSettings().GetDisableDefaultSink()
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
