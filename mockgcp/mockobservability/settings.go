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
// proto.service: google.cloud.observability.v1.Observability
// proto.message: google.cloud.observability.v1.Settings

package mockobservability

import (
	"context"
	"fmt"
	"strings"

	"cloud.google.com/go/longrunning/autogen/longrunningpb"
	pb "cloud.google.com/go/observability/apiv1/observabilitypb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type settingsName struct {
	project      *projects.ProjectData
	folder       string
	organization string
	location     string
}

func (n *settingsName) String() string {
	if n.project != nil {
		return fmt.Sprintf("projects/%s/locations/%s/settings", n.project.ID, n.location)
	}
	if n.folder != "" {
		return fmt.Sprintf("folders/%s/locations/%s/settings", n.folder, n.location)
	}
	if n.organization != "" {
		return fmt.Sprintf("organizations/%s/locations/%s/settings", n.organization, n.location)
	}
	return ""
}

func (n *settingsName) LROPrefix() string {
	if n.project != nil {
		return fmt.Sprintf("projects/%s/locations/%s", n.project.ID, n.location)
	}
	if n.folder != "" {
		return fmt.Sprintf("folders/%s/locations/%s", n.folder, n.location)
	}
	if n.organization != "" {
		return fmt.Sprintf("organizations/%s/locations/%s", n.organization, n.location)
	}
	return ""
}

func (s *observabilityServer) parseSettingsName(name string) (*settingsName, error) {
	tokens := strings.Split(name, "/")
	if len(tokens) == 5 && tokens[2] == "locations" && tokens[4] == "settings" {
		switch tokens[0] {
		case "projects":
			project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
			if err != nil {
				return nil, err
			}
			return &settingsName{
				project:  project,
				location: tokens[3],
			}, nil
		case "folders":
			return &settingsName{
				folder:   tokens[1],
				location: tokens[3],
			}, nil
		case "organizations":
			return &settingsName{
				organization: tokens[1],
				location:     tokens[3],
			}, nil
		}
	}
	return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
}

func (s *observabilityServer) defaultSettings(name *settingsName) *pb.Settings {
	obj := &pb.Settings{
		Name:                   name.String(),
		DefaultStorageLocation: "us-east1",
	}
	if name.project != nil {
		obj.ServiceAccountId = fmt.Sprintf("service-%d@gcp-sa-observability.iam.gserviceaccount.com", name.project.Number)
	} else if name.folder != "" {
		obj.ServiceAccountId = fmt.Sprintf("service-folder-%s@gcp-sa-observability.iam.gserviceaccount.com", name.folder)
	} else if name.organization != "" {
		obj.ServiceAccountId = fmt.Sprintf("service-org-%s@gcp-sa-observability.iam.gserviceaccount.com", name.organization)
	}
	return obj
}

func (s *observabilityServer) GetSettings(ctx context.Context, req *pb.GetSettingsRequest) (*pb.Settings, error) {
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

func (s *observabilityServer) UpdateSettings(ctx context.Context, req *pb.UpdateSettingsRequest) (*longrunningpb.Operation, error) {
	if req.GetSettings() == nil {
		return nil, status.Errorf(codes.InvalidArgument, "settings is required")
	}

	name, err := s.parseSettingsName(req.GetSettings().GetName())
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
		if req.GetSettings().GetDefaultStorageLocation() != "" {
			updated.DefaultStorageLocation = req.GetSettings().GetDefaultStorageLocation()
		}
		if req.GetSettings().GetKmsKeyName() != "" {
			updated.KmsKeyName = req.GetSettings().GetKmsKeyName()
		}
	} else {
		for _, path := range paths {
			switch path {
			case "default_storage_location", "defaultStorageLocation":
				updated.DefaultStorageLocation = req.GetSettings().GetDefaultStorageLocation()
			case "kms_key_name", "kmsKeyName":
				updated.KmsKeyName = req.GetSettings().GetKmsKeyName()
			default:
				return nil, status.Errorf(codes.InvalidArgument, "field %q not supported for update", path)
			}
		}
	}

	if err := s.storage.Update(ctx, fqn, updated); err != nil {
		return nil, err
	}

	now := timestamppb.Now()
	metadata := &pb.OperationMetadata{
		ApiVersion:            "v1",
		CreateTime:            now,
		Target:                fqn,
		Verb:                  "update",
		RequestedCancellation: false,
	}

	return s.operations.StartLRO(ctx, name.LROPrefix(), metadata, func() (proto.Message, error) {
		metadata.EndTime = timestamppb.Now()
		return proto.Clone(updated).(*pb.Settings), nil
	})
}
