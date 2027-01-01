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

package mocktranslate

import (
	"fmt"
	"strings"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type parentName struct {
	Project         *projects.ProjectData
	OriginalProject string
	Location        string
}

func (s *MockService) parseParent(parent string) (*parentName, error) {
	tokens := strings.Split(parent, "/")
	if len(tokens) == 4 && tokens[0] == "projects" && tokens[2] == "locations" {
		project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
		if err != nil {
			return nil, err
		}
		return &parentName{
			Project:         project,
			OriginalProject: tokens[1],
			Location:        tokens[3],
		}, nil
	}
	return nil, status.Errorf(codes.InvalidArgument, "parent %q is malformed", parent)
}

type datasetName struct {
	Project         *projects.ProjectData
	OriginalProject string
	Location        string
	DatasetID       string
}

func (n *datasetName) String() string {
	return fmt.Sprintf("projects/%s/locations/%s/datasets/%s", n.OriginalProject, n.Location, n.DatasetID)
}

func (n *datasetName) StorageKey() string {
	return fmt.Sprintf("projects/%d/locations/%s/datasets/%s", n.Project.Number, n.Location, n.DatasetID)
}

func (s *MockService) parseDatasetName(name string) (*datasetName, error) {
	tokens := strings.Split(name, "/")
	if len(tokens) == 6 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "datasets" {
		project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
		if err != nil {
			return nil, err
		}
		return &datasetName{
			Project:         project,
			OriginalProject: tokens[1],
			Location:        tokens[3],
			DatasetID:       tokens[5],
		}, nil
	}
	return nil, status.Errorf(codes.InvalidArgument, "name %q is malformed", name)
}

type glossaryName struct {
	Project         *projects.ProjectData
	OriginalProject string
	Location        string
	GlossaryID      string
}

func (n *glossaryName) String() string {
	return fmt.Sprintf("projects/%s/locations/%s/glossaries/%s", n.OriginalProject, n.Location, n.GlossaryID)
}

func (n *glossaryName) StorageKey() string {
	return fmt.Sprintf("projects/%d/locations/%s/glossaries/%s", n.Project.Number, n.Location, n.GlossaryID)
}

func (s *MockService) parseGlossaryName(name string) (*glossaryName, error) {
	tokens := strings.Split(name, "/")
	if len(tokens) == 6 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "glossaries" {
		project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
		if err != nil {
			return nil, err
		}
		return &glossaryName{
			Project:         project,
			OriginalProject: tokens[1],
			Location:        tokens[3],
			GlossaryID:      tokens[5],
		}, nil
	}
	return nil, status.Errorf(codes.InvalidArgument, "name %q is malformed", name)
}

type adaptiveMtDatasetName struct {
	Project         *projects.ProjectData
	OriginalProject string
	Location        string
	DatasetID       string
}

func (n *adaptiveMtDatasetName) String() string {
	return fmt.Sprintf("projects/%s/locations/%s/adaptiveMtDatasets/%s", n.OriginalProject, n.Location, n.DatasetID)
}

func (n *adaptiveMtDatasetName) StorageKey() string {
	return fmt.Sprintf("projects/%d/locations/%s/adaptiveMtDatasets/%s", n.Project.Number, n.Location, n.DatasetID)
}

func (s *MockService) parseAdaptiveMtDatasetName(name string) (*adaptiveMtDatasetName, error) {
	tokens := strings.Split(name, "/")
	if len(tokens) == 6 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "adaptiveMtDatasets" {
		project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
		if err != nil {
			return nil, err
		}
		return &adaptiveMtDatasetName{
			Project:         project,
			OriginalProject: tokens[1],
			Location:        tokens[3],
			DatasetID:       tokens[5],
		}, nil
	}
	return nil, status.Errorf(codes.InvalidArgument, "name %q is malformed", name)
}

type modelName struct {
	Project         *projects.ProjectData
	OriginalProject string
	Location        string
	ModelID         string
}

func (n *modelName) String() string {
	return fmt.Sprintf("projects/%s/locations/%s/models/%s", n.OriginalProject, n.Location, n.ModelID)
}

func (n *modelName) StorageKey() string {
	return fmt.Sprintf("projects/%d/locations/%s/models/%s", n.Project.Number, n.Location, n.ModelID)
}

func (s *MockService) parseModelName(name string) (*modelName, error) {
	tokens := strings.Split(name, "/")
	if len(tokens) == 6 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "models" {
		project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
		if err != nil {
			return nil, err
		}
		return &modelName{
			Project:         project,
			OriginalProject: tokens[1],
			Location:        tokens[3],
			ModelID:         tokens[5],
		}, nil
	}
	return nil, status.Errorf(codes.InvalidArgument, "name %q is malformed", name)
}
