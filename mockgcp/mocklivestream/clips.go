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

package mocklivestream

import (
	"context"
	"fmt"
	"strings"
	"time"

	"google.golang.org/genproto/googleapis/longrunning"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "cloud.google.com/go/video/livestream/apiv1/livestreampb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
)

type clipName struct {
	Project  *projects.ProjectData
	Location string
	Channel  string
	Clip     string
}

func (n *clipName) String() string {
	return "projects/" + n.Project.ID + "/locations/" + n.Location + "/channels/" + n.Channel + "/clips/" + n.Clip
}

func (s *MockService) parseClipName(name string) (*clipName, error) {
	tokens := strings.Split(name, "/")

	if len(tokens) == 8 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "channels" && tokens[6] == "clips" {
		project, err := s.Projects.GetProjectByID(tokens[1])
		if err != nil {
			return nil, err
		}

		return &clipName{
			Project:  project,
			Location: tokens[3],
			Channel:  tokens[5],
			Clip:     tokens[7],
		}, nil
	}
	return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
}

func (s *LivestreamServer) GetClip(ctx context.Context, req *pb.GetClipRequest) (*pb.Clip, error) {
	name, err := s.parseClipName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.Clip{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	return obj, nil
}

func (s *LivestreamServer) populateClipDefaults(obj *pb.Clip) {
	// For manifest output type (or default MANIFEST), real GCP populates outputUri on each clip manifest
	// by appending /manifest.m3u8 to the clip outputUri.
	for _, m := range obj.ClipManifests {
		if m.OutputUri == "" && obj.OutputUri != "" {
			m.OutputUri = strings.TrimSuffix(obj.OutputUri, "/") + "/manifest.m3u8"
		}
	}
}

func (s *LivestreamServer) CreateClip(ctx context.Context, req *pb.CreateClipRequest) (*longrunning.Operation, error) {
	clipID := req.GetClipId()

	reqName := fmt.Sprintf("%s/clips/%s", req.GetParent(), clipID)
	name, err := s.parseClipName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	now := time.Now()

	obj := proto.Clone(req.GetClip()).(*pb.Clip)
	obj.Name = fqn
	obj.CreateTime = timestamppb.New(now)
	obj.StartTime = timestamppb.New(now)
	obj.UpdateTime = timestamppb.New(now)
	obj.State = pb.Clip_SUCCEEDED

	s.populateClipDefaults(obj)

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	opMetadata := &pb.OperationMetadata{
		ApiVersion: "v1",
		CreateTime: timestamppb.New(now),
		Verb:       "create",
		Target:     fqn,
	}
	opPrefix := fmt.Sprintf("projects/%s/locations/%s", name.Project.ID, name.Location)
	return s.operations.StartLRO(ctx, opPrefix, opMetadata, func() (proto.Message, error) {
		opMetadata.EndTime = timestamppb.Now()
		return obj, nil
	})
}

func (s *LivestreamServer) DeleteClip(ctx context.Context, req *pb.DeleteClipRequest) (*longrunning.Operation, error) {
	name, err := s.parseClipName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	now := time.Now()

	deletedObj := &pb.Clip{}
	if err := s.storage.Delete(ctx, fqn, deletedObj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	opMetadata := &pb.OperationMetadata{
		ApiVersion: "v1",
		CreateTime: timestamppb.New(now),
		Verb:       "delete",
		Target:     fqn,
	}
	opPrefix := fmt.Sprintf("projects/%s/locations/%s", name.Project.ID, name.Location)
	return s.operations.StartLRO(ctx, opPrefix, opMetadata, func() (proto.Message, error) {
		opMetadata.EndTime = timestamppb.Now()
		return &emptypb.Empty{}, nil
	})
}

func (s *LivestreamServer) ListClips(ctx context.Context, req *pb.ListClipsRequest) (*pb.ListClipsResponse, error) {
	parent := req.GetParent()
	findPrefix := parent + "/clips/"

	response := &pb.ListClipsResponse{}
	clipKind := (&pb.Clip{}).ProtoReflect().Descriptor()
	err := s.storage.List(ctx, clipKind, storage.ListOptions{
		Prefix: findPrefix,
	}, func(obj proto.Message) error {
		item := obj.(*pb.Clip)
		response.Clips = append(response.Clips, item)
		return nil
	})
	if err != nil {
		return nil, err
	}

	return response, nil
}
