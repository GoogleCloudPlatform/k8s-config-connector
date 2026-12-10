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

package mocktranscoder

import (
	"context"
	"fmt"
	"strings"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/emptypb"

	pb "cloud.google.com/go/video/transcoder/apiv1/transcoderpb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
)

type TranscoderServer struct {
	*MockService
	pb.UnimplementedTranscoderServiceServer
}

func (s *TranscoderServer) GetJobTemplate(ctx context.Context, req *pb.GetJobTemplateRequest) (*pb.JobTemplate, error) {
	name, err := s.parseJobTemplateName(req.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.JobTemplate{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", req.Name)
		}
		return nil, err
	}

	ret := proto.Clone(obj).(*pb.JobTemplate)
	s.populateDefaultsForJobTemplate(ret)
	return ret, nil
}

func (s *TranscoderServer) CreateJobTemplate(ctx context.Context, req *pb.CreateJobTemplateRequest) (*pb.JobTemplate, error) {
	project, location, err := s.parseParent(req.Parent)
	if err != nil {
		return nil, err
	}

	id := req.JobTemplateId
	if id == "" {
		return nil, status.Errorf(codes.InvalidArgument, "job_template_id is required")
	}

	fqn := fmt.Sprintf("projects/%d/locations/%s/jobTemplates/%s", project.Number, location, id)

	var obj *pb.JobTemplate
	if req.JobTemplate != nil {
		obj = proto.Clone(req.JobTemplate).(*pb.JobTemplate)
	} else {
		obj = &pb.JobTemplate{}
	}
	obj.Name = fqn

	s.populateDefaultsForJobTemplate(obj)

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	ret := proto.Clone(obj).(*pb.JobTemplate)
	return ret, nil
}

func (s *TranscoderServer) DeleteJobTemplate(ctx context.Context, req *pb.DeleteJobTemplateRequest) (*emptypb.Empty, error) {
	name, err := s.parseJobTemplateName(req.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	oldObj := &pb.JobTemplate{}
	if err := s.storage.Get(ctx, fqn, oldObj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", req.Name)
		}
		return nil, err
	}

	if err := s.storage.Delete(ctx, fqn, oldObj); err != nil {
		return nil, err
	}

	return &emptypb.Empty{}, nil
}

func (s *TranscoderServer) ListJobTemplates(ctx context.Context, req *pb.ListJobTemplatesRequest) (*pb.ListJobTemplatesResponse, error) {
	project, location, err := s.parseParent(req.Parent)
	if err != nil {
		return nil, err
	}

	parentPrefix := fmt.Sprintf("projects/%d/locations/%s/jobTemplates/", project.Number, location)

	var jobTemplates []*pb.JobTemplate
	findList := &pb.JobTemplate{}
	if err := s.storage.List(ctx, findList.ProtoReflect().Descriptor(), storage.ListOptions{
		Prefix: parentPrefix,
	}, func(obj proto.Message) error {
		jt := proto.Clone(obj).(*pb.JobTemplate)
		s.populateDefaultsForJobTemplate(jt)
		jobTemplates = append(jobTemplates, jt)
		return nil
	}); err != nil {
		return nil, err
	}

	return &pb.ListJobTemplatesResponse{
		JobTemplates: jobTemplates,
	}, nil
}

func (s *MockService) populateDefaultsForJobTemplate(obj *pb.JobTemplate) {
	if obj.Config == nil {
		obj.Config = &pb.JobConfig{}
	}

	if len(obj.Config.Inputs) == 0 {
		obj.Config.Inputs = []*pb.Input{
			{
				Key: "input0",
			},
		}
	}

	if len(obj.Config.EditList) == 0 {
		obj.Config.EditList = []*pb.EditAtom{
			{
				Key:             "atom0",
				Inputs:          []string{"input0"},
				StartTimeOffset: durationpb.New(0),
			},
		}
	}

	if obj.Config.Output == nil {
		obj.Config.Output = &pb.Output{}
	}

	for _, muxStream := range obj.Config.MuxStreams {
		if muxStream.FileName == "" && muxStream.Key != "" && muxStream.Container != "" {
			muxStream.FileName = fmt.Sprintf("%s.%s", muxStream.Key, muxStream.Container)
		}
	}

	for _, elementaryStream := range obj.Config.ElementaryStreams {
		if videoStream := elementaryStream.GetVideoStream(); videoStream != nil {
			if h264 := videoStream.GetH264(); h264 != nil {
				if h264.PixelFormat == "" {
					h264.PixelFormat = "yuv420p"
				}
				if h264.RateControlMode == "" {
					h264.RateControlMode = "vbr"
				}
				if h264.CrfLevel == 0 {
					h264.CrfLevel = 21
				}
				if h264.VbvSizeBits == 0 && h264.BitrateBps > 0 {
					h264.VbvSizeBits = h264.BitrateBps
				}
				if h264.VbvFullnessBits == 0 && h264.VbvSizeBits > 0 {
					h264.VbvFullnessBits = int32(float64(h264.VbvSizeBits) * 0.9)
				}
				if h264.EntropyCoder == "" {
					h264.EntropyCoder = "cabac"
				}
				if h264.Profile == "" {
					h264.Profile = "high"
				}
				if h264.Preset == "" {
					h264.Preset = "veryfast"
				}
				if h264.FrameRateConversionStrategy == pb.VideoStream_FRAME_RATE_CONVERSION_STRATEGY_UNSPECIFIED {
					h264.FrameRateConversionStrategy = pb.VideoStream_DOWNSAMPLE
				}
				if h264.GopMode == nil {
					h264.GopMode = &pb.VideoStream_H264CodecSettings_GopDuration{
						GopDuration: durationpb.New(3 * time.Second),
					}
				}
			}
		}
	}

	for _, overlay := range obj.Config.Overlays {
		if overlay.Image != nil {
			if overlay.Image.Alpha == 0 {
				overlay.Image.Alpha = 1.0
			}
			if overlay.Image.Resolution == nil {
				overlay.Image.Resolution = &pb.Overlay_NormalizedCoordinate{}
			}
		}
	}

	for _, spriteSheet := range obj.Config.SpriteSheets {
		if spriteSheet.Quality == 0 {
			spriteSheet.Quality = 100
		}
		if spriteSheet.Format == "" {
			spriteSheet.Format = "jpeg"
		}
		if spriteSheet.StartTimeOffset == nil {
			spriteSheet.StartTimeOffset = durationpb.New(0)
		}
	}
}

type jobTemplateName struct {
	Project       *projects.ProjectData
	Location      string
	JobTemplateID string
}

func (n *jobTemplateName) String() string {
	return fmt.Sprintf("projects/%d/locations/%s/jobTemplates/%s", n.Project.Number, n.Location, n.JobTemplateID)
}

func (s *MockService) parseJobTemplateName(name string) (*jobTemplateName, error) {
	tokens := strings.Split(name, "/")

	if len(tokens) == 6 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "jobTemplates" {
		project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
		if err != nil {
			return nil, err
		}

		return &jobTemplateName{
			Project:       project,
			Location:      tokens[3],
			JobTemplateID: tokens[5],
		}, nil
	}
	return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
}

func (s *MockService) parseParent(parent string) (*projects.ProjectData, string, error) {
	tokens := strings.Split(parent, "/")
	if len(tokens) == 4 && tokens[0] == "projects" && tokens[2] == "locations" {
		project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
		if err != nil {
			return nil, "", err
		}
		return project, tokens[3], nil
	}
	return nil, "", status.Errorf(codes.InvalidArgument, "parent %q is not valid", parent)
}
