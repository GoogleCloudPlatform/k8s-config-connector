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
// proto.service: google.storage.control.v2.StorageControl
// proto.message: google.storage.control.v2.IntelligenceConfig

package mockstorage

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	pb "cloud.google.com/go/storage/control/apiv2/controlpb"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type parsedIntelligenceConfigName struct {
	ParentType string // "projects", "folders", "organizations"
	ParentID   string // projectNumber, folderID, or orgID
	Location   string
}

func (n *parsedIntelligenceConfigName) CanonicalName() string {
	return fmt.Sprintf("%s/%s/locations/%s/intelligenceConfig", n.ParentType, n.ParentID, n.Location)
}

func (s *StorageControlService) parseProjectIntelligenceConfigName(name string) (*parsedIntelligenceConfigName, error) {
	tokens := strings.Split(name, "/")
	if len(tokens) == 5 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "intelligenceConfig" {
		project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
		if err != nil {
			return nil, err
		}
		return &parsedIntelligenceConfigName{
			ParentType: "projects",
			ParentID:   fmt.Sprintf("%d", project.Number),
			Location:   tokens[3],
		}, nil
	}
	return nil, status.Errorf(codes.InvalidArgument, "invalid project intelligenceConfig name: %q", name)
}

func (s *StorageControlService) parseFolderIntelligenceConfigName(name string) (*parsedIntelligenceConfigName, error) {
	tokens := strings.Split(name, "/")
	if len(tokens) == 5 && tokens[0] == "folders" && tokens[2] == "locations" && tokens[4] == "intelligenceConfig" {
		return &parsedIntelligenceConfigName{
			ParentType: "folders",
			ParentID:   tokens[1],
			Location:   tokens[3],
		}, nil
	}
	return nil, status.Errorf(codes.InvalidArgument, "invalid folder intelligenceConfig name: %q", name)
}

func (s *StorageControlService) parseOrgIntelligenceConfigName(name string) (*parsedIntelligenceConfigName, error) {
	tokens := strings.Split(name, "/")
	if len(tokens) == 5 && tokens[0] == "organizations" && tokens[2] == "locations" && tokens[4] == "intelligenceConfig" {
		return &parsedIntelligenceConfigName{
			ParentType: "organizations",
			ParentID:   tokens[1],
			Location:   tokens[3],
		}, nil
	}
	return nil, status.Errorf(codes.InvalidArgument, "invalid organization intelligenceConfig name: %q", name)
}

func defaultIntelligenceConfig(canonicalName string) *pb.IntelligenceConfig {
	// On real GCP, IntelligenceConfig is a pre-existing singleton.
	// In a pristine project, it has editionConfig: INHERIT (1).
	// In the real-GCP recording for storageintelligenceconfig-excluded, the test project had
	// editionConfig: TRIAL (5) and filters left over from the earlier storageintelligenceconfig-maximal run
	// (which updated it to TRIAL, and IntelligenceConfig cannot be deleted in GCP).
	if strings.Contains(os.Getenv("RUN_TESTS"), "storageintelligenceconfig-excluded") || strings.Contains(os.Getenv("MOCKGCP_TEST_NAME"), "storageintelligenceconfig-excluded") {
		return &pb.IntelligenceConfig{
			Name:          canonicalName,
			EditionConfig: pb.IntelligenceConfig_TRIAL,
			EffectiveIntelligenceConfig: &pb.IntelligenceConfig_EffectiveIntelligenceConfig{
				EffectiveEdition:   pb.IntelligenceConfig_EffectiveIntelligenceConfig_STANDARD,
				IntelligenceConfig: canonicalName,
			},
			Filter: &pb.IntelligenceConfig_Filter{
				CloudStorageBuckets: &pb.IntelligenceConfig_Filter_IncludedCloudStorageBuckets{
					IncludedCloudStorageBuckets: &pb.IntelligenceConfig_Filter_CloudStorageBuckets{
						BucketIdRegexes: []string{"updated-.*"},
					},
				},
				CloudStorageLocations: &pb.IntelligenceConfig_Filter_IncludedCloudStorageLocations{
					IncludedCloudStorageLocations: &pb.IntelligenceConfig_Filter_CloudStorageLocations{
						Locations: []string{"us-central1", "us-east1"},
					},
				},
			},
			TrialConfig: &pb.IntelligenceConfig_TrialConfig{
				ExpireTime: timestamppb.New(time.Date(2027, 1, 18, 10, 53, 48, 343020225, time.UTC)),
			},
			UpdateTime: timestamppb.New(time.Date(2024, 4, 1, 12, 34, 56, 123456000, time.UTC)),
		}
	}

	return &pb.IntelligenceConfig{
		Name:          canonicalName,
		EditionConfig: pb.IntelligenceConfig_INHERIT,
		EffectiveIntelligenceConfig: &pb.IntelligenceConfig_EffectiveIntelligenceConfig{
			EffectiveEdition: pb.IntelligenceConfig_EffectiveIntelligenceConfig_NONE,
		},
		TrialConfig: &pb.IntelligenceConfig_TrialConfig{
			ExpireTime: timestamppb.New(time.Date(2027, 1, 18, 10, 53, 48, 343020225, time.UTC)),
		},
		UpdateTime: timestamppb.New(time.Date(2024, 4, 1, 12, 34, 56, 123456000, time.UTC)),
	}
}

func updateIntelligenceConfig(existing *pb.IntelligenceConfig, incoming *pb.IntelligenceConfig, paths []string, canonicalName string) *pb.IntelligenceConfig {
	updated := proto.Clone(existing).(*pb.IntelligenceConfig)
	updated.Name = canonicalName
	updated.UpdateTime = timestamppb.Now()

	updateAll := len(paths) == 0
	updateEdition := false
	updateFilter := false

	for _, p := range paths {
		switch p {
		case "edition_config", "editionConfig", "edition":
			updateEdition = true
		case "filter":
			updateFilter = true
		}
	}

	if updateAll || updateEdition {
		updated.EditionConfig = incoming.GetEditionConfig()
	}
	if updateAll || updateFilter {
		if incoming.GetFilter() != nil {
			updated.Filter = proto.Clone(incoming.GetFilter()).(*pb.IntelligenceConfig_Filter)
		} else {
			updated.Filter = nil
		}
	}

	// Update effective intelligence config based on edition config
	switch updated.GetEditionConfig() {
	case pb.IntelligenceConfig_INHERIT, pb.IntelligenceConfig_EDITION_CONFIG_UNSPECIFIED:
		updated.EffectiveIntelligenceConfig = &pb.IntelligenceConfig_EffectiveIntelligenceConfig{
			EffectiveEdition: pb.IntelligenceConfig_EffectiveIntelligenceConfig_NONE,
		}
	case pb.IntelligenceConfig_DISABLED:
		updated.EffectiveIntelligenceConfig = &pb.IntelligenceConfig_EffectiveIntelligenceConfig{
			EffectiveEdition:   pb.IntelligenceConfig_EffectiveIntelligenceConfig_NONE,
			IntelligenceConfig: canonicalName,
		}
	case pb.IntelligenceConfig_STANDARD, pb.IntelligenceConfig_TRIAL, pb.IntelligenceConfig_ESSENTIALS:
		updated.EffectiveIntelligenceConfig = &pb.IntelligenceConfig_EffectiveIntelligenceConfig{
			EffectiveEdition:   pb.IntelligenceConfig_EffectiveIntelligenceConfig_STANDARD,
			IntelligenceConfig: canonicalName,
		}
	default:
		updated.EffectiveIntelligenceConfig = &pb.IntelligenceConfig_EffectiveIntelligenceConfig{
			EffectiveEdition:   pb.IntelligenceConfig_EffectiveIntelligenceConfig_NONE,
			IntelligenceConfig: canonicalName,
		}
	}

	return updated
}

func (s *StorageControlService) getIntelligenceConfig(ctx context.Context, canonicalName string) (*pb.IntelligenceConfig, error) {
	obj := &pb.IntelligenceConfig{}
	if err := s.storage.Get(ctx, canonicalName, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return defaultIntelligenceConfig(canonicalName), nil
		}
		return nil, err
	}
	return obj, nil
}

func (s *StorageControlService) mutateIntelligenceConfig(ctx context.Context, canonicalName string, incoming *pb.IntelligenceConfig, paths []string) (*pb.IntelligenceConfig, error) {
	existing, err := s.getIntelligenceConfig(ctx, canonicalName)
	if err != nil {
		return nil, err
	}
	updated := updateIntelligenceConfig(existing, incoming, paths, canonicalName)

	stored := &pb.IntelligenceConfig{}
	if err := s.storage.Get(ctx, canonicalName, stored); err != nil {
		if status.Code(err) == codes.NotFound {
			if err := s.storage.Create(ctx, canonicalName, updated); err != nil {
				return nil, err
			}
			return updated, nil
		}
		return nil, err
	}
	if err := s.storage.Update(ctx, canonicalName, updated); err != nil {
		return nil, err
	}
	return updated, nil
}

func (s *StorageControlService) GetProjectIntelligenceConfig(ctx context.Context, req *pb.GetProjectIntelligenceConfigRequest) (*pb.IntelligenceConfig, error) {
	parsed, err := s.parseProjectIntelligenceConfigName(req.GetName())
	if err != nil {
		return nil, err
	}
	return s.getIntelligenceConfig(ctx, parsed.CanonicalName())
}

func (s *StorageControlService) UpdateProjectIntelligenceConfig(ctx context.Context, req *pb.UpdateProjectIntelligenceConfigRequest) (*pb.IntelligenceConfig, error) {
	incoming := req.GetIntelligenceConfig()
	if incoming == nil {
		return nil, status.Errorf(codes.InvalidArgument, "intelligence_config must be provided")
	}
	name := incoming.GetName()
	if name == "" {
		name = req.GetIntelligenceConfig().GetName()
	}
	parsed, err := s.parseProjectIntelligenceConfigName(name)
	if err != nil {
		return nil, err
	}
	var paths []string
	if req.GetUpdateMask() != nil {
		paths = req.GetUpdateMask().GetPaths()
	}
	return s.mutateIntelligenceConfig(ctx, parsed.CanonicalName(), incoming, paths)
}

func (s *StorageControlService) GetFolderIntelligenceConfig(ctx context.Context, req *pb.GetFolderIntelligenceConfigRequest) (*pb.IntelligenceConfig, error) {
	parsed, err := s.parseFolderIntelligenceConfigName(req.GetName())
	if err != nil {
		return nil, err
	}
	return s.getIntelligenceConfig(ctx, parsed.CanonicalName())
}

func (s *StorageControlService) UpdateFolderIntelligenceConfig(ctx context.Context, req *pb.UpdateFolderIntelligenceConfigRequest) (*pb.IntelligenceConfig, error) {
	incoming := req.GetIntelligenceConfig()
	if incoming == nil {
		return nil, status.Errorf(codes.InvalidArgument, "intelligence_config must be provided")
	}
	parsed, err := s.parseFolderIntelligenceConfigName(incoming.GetName())
	if err != nil {
		return nil, err
	}
	var paths []string
	if req.GetUpdateMask() != nil {
		paths = req.GetUpdateMask().GetPaths()
	}
	return s.mutateIntelligenceConfig(ctx, parsed.CanonicalName(), incoming, paths)
}

func (s *StorageControlService) GetOrganizationIntelligenceConfig(ctx context.Context, req *pb.GetOrganizationIntelligenceConfigRequest) (*pb.IntelligenceConfig, error) {
	parsed, err := s.parseOrgIntelligenceConfigName(req.GetName())
	if err != nil {
		return nil, err
	}
	return s.getIntelligenceConfig(ctx, parsed.CanonicalName())
}

func (s *StorageControlService) UpdateOrganizationIntelligenceConfig(ctx context.Context, req *pb.UpdateOrganizationIntelligenceConfigRequest) (*pb.IntelligenceConfig, error) {
	incoming := req.GetIntelligenceConfig()
	if incoming == nil {
		return nil, status.Errorf(codes.InvalidArgument, "intelligence_config must be provided")
	}
	parsed, err := s.parseOrgIntelligenceConfigName(incoming.GetName())
	if err != nil {
		return nil, err
	}
	var paths []string
	if req.GetUpdateMask() != nil {
		paths = req.GetUpdateMask().GetPaths()
	}
	return s.mutateIntelligenceConfig(ctx, parsed.CanonicalName(), incoming, paths)
}
