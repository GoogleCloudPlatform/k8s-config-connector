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

package mockmigrationcenter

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
	pb "github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/generated/mockgcp/cloud/migrationcenter/v1"
	longrunningpb "google.golang.org/genproto/googleapis/longrunning"
)

type settingsName struct {
	Project  *projects.ProjectData
	Location string
}

func (n *settingsName) String() string {
	return fmt.Sprintf("projects/%s/locations/%s/settings", n.Project.ID, n.Location)
}

func (s *MockService) parseSettingsName(name string) (*settingsName, error) {
	tokens := strings.Split(name, "/")
	if len(tokens) == 5 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "settings" {
		project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
		if err != nil {
			return nil, err
		}
		return &settingsName{
			Project:  project,
			Location: tokens[3],
		}, nil
	}
	return nil, status.Errorf(codes.InvalidArgument, "name %q is not in expected format", name)
}

func (s *MockService) formatProjectNumberInPreferenceSet(preferenceSet string) string {
	name, err := s.parsePreferenceSetName(preferenceSet)
	if err == nil {
		if name.Project.Number != 0 {
			return fmt.Sprintf("projects/%d/locations/%s/preferenceSets/%s", name.Project.Number, name.Location, name.PreferenceSetID)
		}
		return fmt.Sprintf("projects/%s/locations/%s/preferenceSets/%s", name.Project.ID, name.Location, name.PreferenceSetID)
	}
	return preferenceSet
}

func (s *MockService) canonicalizePreferenceSetName(preferenceSet string) (string, error) {
	if preferenceSet == "" {
		return "", nil
	}
	name, err := s.parsePreferenceSetName(preferenceSet)
	if err != nil {
		return "", err
	}
	return name.String(), nil
}

func (s *MigrationCenterV1) GetSettings(ctx context.Context, req *pb.GetSettingsRequest) (*pb.Settings, error) {
	name, err := s.parseSettingsName(req.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.Settings{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			obj = &pb.Settings{
				Name: fqn,
			}
			return obj, nil
		}
		return nil, err
	}

	return obj, nil
}

func (s *MigrationCenterV1) UpdateSettings(ctx context.Context, req *pb.UpdateSettingsRequest) (*longrunningpb.Operation, error) {
	if req.GetSettings() == nil {
		return nil, status.Errorf(codes.InvalidArgument, "settings is required")
	}
	name, err := s.parseSettingsName(req.GetSettings().GetName())
	if err != nil {
		return nil, err
	}
	fqn := name.String()

	obj := &pb.Settings{}
	exists := true
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			exists = false
			obj = &pb.Settings{
				Name: fqn,
			}
		} else {
			return nil, err
		}
	}

	paths := req.GetUpdateMask().GetPaths()
	if len(paths) == 0 {
		prefSet, err := s.canonicalizePreferenceSetName(req.GetSettings().GetPreferenceSet())
		if err != nil {
			return nil, err
		}
		obj.PreferenceSet = prefSet
	} else {
		for _, path := range paths {
			switch path {
			case "preference_set", "preferenceSet":
				prefSet, err := s.canonicalizePreferenceSetName(req.GetSettings().GetPreferenceSet())
				if err != nil {
					return nil, err
				}
				obj.PreferenceSet = prefSet
			default:
				return nil, status.Errorf(codes.InvalidArgument, "update_mask path %q not valid/supported in mock", path)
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

	now := time.Now()
	lroPrefix := fmt.Sprintf("projects/%s/locations/%s", name.Project.ID, name.Location)
	lroMetadata := &pb.OperationMetadata{
		CreateTime: timestamppb.New(now),
		Target:     name.String(),
		Verb:       "update",
		ApiVersion: "v1",
	}
	return s.operations.StartLRO(ctx, lroPrefix, lroMetadata, func() (proto.Message, error) {
		lroMetadata.EndTime = timestamppb.Now()
		lroObj := proto.Clone(obj).(*pb.Settings)
		if lroObj.PreferenceSet != "" {
			lroObj.PreferenceSet = s.formatProjectNumberInPreferenceSet(lroObj.PreferenceSet)
		}
		return lroObj, nil
	})
}
