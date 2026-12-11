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

package mockartifactregistry

import (
	"context"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pb "cloud.google.com/go/artifactregistry/apiv1/artifactregistrypb"
)

func (s *ArtifactRegistryV1) GetProjectSettings(ctx context.Context, req *pb.GetProjectSettingsRequest) (*pb.ProjectSettings, error) {
	name, err := s.parseProjectSettingsName(req.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.ProjectSettings{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			// In GCP, projectSettings exists by default with REDIRECTION_FROM_GCR_IO_ENABLED (2).
			obj = &pb.ProjectSettings{
				LegacyRedirectionState: pb.ProjectSettings_REDIRECTION_FROM_GCR_IO_ENABLED,
			}
			return obj, nil
		}
		return nil, err
	}

	return obj, nil
}

func (s *ArtifactRegistryV1) UpdateProjectSettings(ctx context.Context, req *pb.UpdateProjectSettingsRequest) (*pb.ProjectSettings, error) {
	reqObj := req.GetProjectSettings()
	if reqObj == nil {
		return nil, status.Errorf(codes.InvalidArgument, "project_settings is required")
	}

	reqName := reqObj.GetName()
	if reqName == "" {
		return nil, status.Errorf(codes.InvalidArgument, "name is required")
	}

	name, err := s.parseProjectSettingsName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.ProjectSettings{}
	var exists bool
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			exists = false
			obj = &pb.ProjectSettings{
				LegacyRedirectionState: pb.ProjectSettings_REDIRECTION_FROM_GCR_IO_ENABLED,
			}
		} else {
			return nil, err
		}
	} else {
		exists = true
	}

	paths := req.GetUpdateMask().GetPaths()
	if len(paths) == 0 {
		obj.LegacyRedirectionState = reqObj.GetLegacyRedirectionState()
		obj.PullPercent = reqObj.GetPullPercent()
	} else {
		for _, path := range paths {
			switch path {
			case "legacy_redirection_state", "legacyRedirectionState":
				obj.LegacyRedirectionState = reqObj.GetLegacyRedirectionState()
			case "pull_percent", "pullPercent":
				obj.PullPercent = reqObj.GetPullPercent()
			default:
				return nil, status.Errorf(codes.InvalidArgument, "update_mask path %q is not valid", path)
			}
		}
	}

	if exists {
		if err := s.storage.Update(ctx, fqn, obj); err != nil {
			return nil, err
		}
	} else {
		if err := s.storage.Create(ctx, fqn, obj); err != nil {
			return nil, err
		}
	}

	return obj, nil
}
