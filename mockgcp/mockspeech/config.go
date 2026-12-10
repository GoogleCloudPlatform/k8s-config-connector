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
// proto.service: google.cloud.speech.v2.Speech
// proto.message: google.cloud.speech.v2.Config

package mockspeech

import (
	"context"
	"fmt"
	"strings"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "cloud.google.com/go/speech/apiv2/speechpb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
)

// configName represents the fully qualified name of a Config.
type configName struct {
	Project  *projects.ProjectData
	Location string
}

func (n *configName) String() string {
	return fmt.Sprintf("projects/%d/locations/%s/config", n.Project.Number, n.Location)
}

// parseConfigName parses a string into a configName.
// The expected form is `projects/{project}/locations/{location}/config`.
func (s *SpeechV2) parseConfigName(name string) (*configName, error) {
	tokens := strings.Split(name, "/")

	if len(tokens) == 5 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "config" {
		project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
		if err != nil {
			return nil, status.Errorf(codes.InvalidArgument, "project %q not found: %v", tokens[1], err)
		}

		nameObj := &configName{
			Project:  project,
			Location: tokens[3],
		}
		if nameObj.Location == "" {
			return nil, status.Errorf(codes.InvalidArgument, "name %q has empty location", name)
		}

		return nameObj, nil
	}

	return nil, status.Errorf(codes.InvalidArgument, "name %q is not in the expected format projects/{project}/locations/{location}/config", name)
}

// GetConfig returns the requested Config.
func (s *SpeechV2) GetConfig(ctx context.Context, req *pb.GetConfigRequest) (*pb.Config, error) {
	name, err := s.parseConfigName(req.GetName())
	if err != nil {
		return nil, err
	}
	if name.Location != "global" {
		return nil, status.Errorf(codes.InvalidArgument, "Expected resource location to be global")
	}

	fqn := name.String()

	obj := &pb.Config{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			now := time.Now()
			obj = &pb.Config{
				Name:       fqn,
				UpdateTime: timestamppb.New(now),
			}
			if err := s.storage.Create(ctx, fqn, obj); err != nil {
				return nil, err
			}
			return obj, nil
		}
		return nil, err
	}

	return obj, nil
}

// UpdateConfig updates the Config.
func (s *SpeechV2) UpdateConfig(ctx context.Context, req *pb.UpdateConfigRequest) (*pb.Config, error) {
	if req.GetConfig() == nil {
		return nil, status.Errorf(codes.InvalidArgument, "config is required")
	}

	name, err := s.parseConfigName(req.GetConfig().GetName())
	if err != nil {
		return nil, err
	}
	if name.Location != "global" {
		return nil, status.Errorf(codes.InvalidArgument, "Expected resource location to be global")
	}

	fqn := name.String()
	now := time.Now()

	obj := &pb.Config{}
	exists := true
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			exists = false
			obj = &pb.Config{
				Name: fqn,
			}
		} else {
			return nil, err
		}
	}

	paths := req.GetUpdateMask().GetPaths()
	if len(paths) == 0 {
		obj.KmsKeyName = req.GetConfig().GetKmsKeyName()
	} else {
		for _, path := range paths {
			switch path {
			case "kmsKeyName", "kms_key_name":
				obj.KmsKeyName = req.GetConfig().GetKmsKeyName()
			default:
				return nil, status.Errorf(codes.InvalidArgument, "update_mask path %q not valid for Config update", path)
			}
		}
	}

	obj.UpdateTime = timestamppb.New(now)

	if exists {
		if err := s.storage.Update(ctx, fqn, obj); err != nil {
			return nil, err
		}
	} else {
		if err := s.storage.Create(ctx, fqn, obj); err != nil {
			return nil, err
		}
	}

	return proto.Clone(obj).(*pb.Config), nil
}
