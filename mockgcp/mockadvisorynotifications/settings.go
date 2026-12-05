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

package mockadvisorynotifications

import (
	"context"
	"fmt"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	pb "cloud.google.com/go/advisorynotifications/apiv1/advisorynotificationspb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
)

type advisoryNotificationsServer struct {
	*MockService
	pb.UnimplementedAdvisoryNotificationsServiceServer
}

type settingsName struct {
	Project      *projects.ProjectData
	Organization string
	Location     string
}

func (n *settingsName) String() string {
	if n.Project != nil {
		if n.Project.Number != 0 {
			return fmt.Sprintf("projects/%d/locations/%s/settings", n.Project.Number, n.Location)
		}
		return fmt.Sprintf("projects/%s/locations/%s/settings", n.Project.ID, n.Location)
	}
	return fmt.Sprintf("organizations/%s/locations/%s/settings", n.Organization, n.Location)
}

func (s *MockService) parseSettingsName(name string) (*settingsName, error) {
	tokens := strings.Split(name, "/")
	if len(tokens) == 5 && tokens[2] == "locations" && tokens[4] == "settings" {
		if tokens[0] == "projects" {
			project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
			if err != nil {
				return nil, err
			}
			return &settingsName{
				Project:  project,
				Location: tokens[3],
			}, nil
		}
		if tokens[0] == "organizations" {
			return &settingsName{
				Organization: tokens[1],
				Location:     tokens[3],
			}, nil
		}
	}
	return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
}

func (s *advisoryNotificationsServer) defaultSettings(name *settingsName) *pb.Settings {
	return &pb.Settings{
		Name: name.String(),
		Etag: "abcdef0123A=",
		NotificationSettings: map[string]*pb.NotificationSettings{
			"NOTIFICATION_TYPE_SECURITY_MSA": {
				Enabled: true,
			},
			"NOTIFICATION_TYPE_SECURITY_PRIVACY_ADVISORY": {
				Enabled: true,
			},
			"NOTIFICATION_TYPE_SENSITIVE_ACTIONS": {
				Enabled: false,
			},
			"NOTIFICATION_TYPE_THREAT_HORIZONS": {
				Enabled: false,
			},
		},
	}
}

func (s *advisoryNotificationsServer) GetSettings(ctx context.Context, req *pb.GetSettingsRequest) (*pb.Settings, error) {
	name, err := s.parseSettingsName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.Settings{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			obj = s.defaultSettings(name)
			if err := s.storage.Create(ctx, fqn, obj); err != nil {
				return nil, err
			}
		} else {
			return nil, err
		}
	}

	return obj, nil
}

func (s *advisoryNotificationsServer) UpdateSettings(ctx context.Context, req *pb.UpdateSettingsRequest) (*pb.Settings, error) {
	reqSettings := req.GetSettings()
	if reqSettings == nil {
		return nil, status.Errorf(codes.InvalidArgument, "settings is required")
	}

	name, err := s.parseSettingsName(reqSettings.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	created := false
	existing := &pb.Settings{}
	if err := s.storage.Get(ctx, fqn, existing); err != nil {
		if status.Code(err) == codes.NotFound {
			existing = s.defaultSettings(name)
			created = true
		} else {
			return nil, err
		}
	}

	if existing.NotificationSettings == nil {
		existing.NotificationSettings = make(map[string]*pb.NotificationSettings)
	}
	for k, v := range reqSettings.GetNotificationSettings() {
		existing.NotificationSettings[k] = proto.Clone(v).(*pb.NotificationSettings)
	}
	existing.Etag = "abcdef0123A="
	existing.Name = fqn

	if created {
		if err := s.storage.Create(ctx, fqn, existing); err != nil {
			return nil, err
		}
	} else {
		if err := s.storage.Update(ctx, fqn, existing); err != nil {
			return nil, err
		}
	}

	return existing, nil
}
