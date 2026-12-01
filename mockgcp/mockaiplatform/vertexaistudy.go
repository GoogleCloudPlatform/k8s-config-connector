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
// proto.service: google.cloud.aiplatform.v1.VizierService
// proto.message: google.cloud.aiplatform.v1.Study

package mockaiplatform

import (
	"context"
	"fmt"
	"hash/fnv"
	"strings"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "cloud.google.com/go/aiplatform/apiv1/aiplatformpb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
)

type vizierService struct {
	*MockService
	pb.UnimplementedVizierServiceServer
}

func (s *vizierService) GetStudy(ctx context.Context, req *pb.GetStudyRequest) (*pb.Study, error) {
	name, err := s.parseStudyName(req.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.StorageKey()

	obj := &pb.Study{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		return nil, err
	}

	result := proto.CloneOf(obj)
	result.Name = name.StringWithProjectNumber()
	return result, nil
}

func (s *vizierService) CreateStudy(ctx context.Context, req *pb.CreateStudyRequest) (*pb.Study, error) {
	parentProject, location, err := s.parseStudyParent(req.Parent)
	if err != nil {
		return nil, err
	}

	h := fnv.New64a()
	h.Write([]byte(req.GetStudy().GetDisplayName()))
	id := fmt.Sprintf("%d", h.Sum64())

	reqName := fmt.Sprintf("projects/%s/locations/%s/studies/%s", parentProject.ID, location, id)
	name, err := s.parseStudyName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.StorageKey()
	now := timestamppb.New(time.Now())

	obj := proto.CloneOf(req.GetStudy())
	obj.Name = name.StringWithProjectNumber()
	obj.State = pb.Study_ACTIVE
	obj.CreateTime = now

	if obj.StudySpec != nil {
		if obj.StudySpec.StudyStoppingConfig == nil {
			obj.StudySpec.StudyStoppingConfig = &pb.StudySpec_StudyStoppingConfig{}
		}
		obj.StudySpec.MeasurementSelectionType = pb.StudySpec_MEASUREMENT_SELECTION_TYPE_UNSPECIFIED
	}

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	return obj, nil
}

func (s *vizierService) DeleteStudy(ctx context.Context, req *pb.DeleteStudyRequest) (*emptypb.Empty, error) {
	name, err := s.parseStudyName(req.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.StorageKey()

	obj := &pb.Study{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		return nil, err
	}

	if err := s.storage.Delete(ctx, fqn, obj); err != nil {
		return nil, err
	}

	return &emptypb.Empty{}, nil
}

type StudyName struct {
	Project  *projects.ProjectData
	Location string
	Study    string
}

func (n *StudyName) String() string {
	return fmt.Sprintf("projects/%s/locations/%s/studies/%s", n.Project.ID, n.Location, n.Study)
}

func (n *StudyName) StringWithProjectNumber() string {
	return fmt.Sprintf("projects/%d/locations/%s/studies/%s", n.Project.Number, n.Location, n.Study)
}

func (n *StudyName) StorageKey() string {
	return fmt.Sprintf("projects/%d/locations/%s/studies/%s", n.Project.Number, n.Location, n.Study)
}

func (s *MockService) parseStudyName(name string) (*StudyName, error) {
	tokens := strings.Split(name, "/")

	if len(tokens) == 6 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "studies" {
		projectName, err := projects.ParseProjectName(tokens[0] + "/" + tokens[1])
		if err != nil {
			return nil, err
		}
		project, err := s.Projects.GetProject(projectName)
		if err != nil {
			return nil, err
		}

		studyID := tokens[5]

		return &StudyName{
			Project:  project,
			Location: tokens[3],
			Study:    studyID,
		}, nil
	}
	return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
}

func (s *MockService) parseStudyParent(parent string) (*projects.ProjectData, string, error) {
	tokens := strings.Split(parent, "/")

	if len(tokens) == 4 && tokens[0] == "projects" && tokens[2] == "locations" {
		projectName, err := projects.ParseProjectName(tokens[0] + "/" + tokens[1])
		if err != nil {
			return nil, "", err
		}
		project, err := s.Projects.GetProject(projectName)
		if err != nil {
			return nil, "", err
		}
		return project, tokens[3], nil
	}
	return nil, "", status.Errorf(codes.InvalidArgument, "parent %q is not valid", parent)
}
