// Copyright 2022 Google LLC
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

package mockspanner

import (
	"strings"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (n *spannerDatabaseName) String() string {
	return "projects/" + n.Project.ID + "/instances/" + n.InstanceName + "/databases/" + n.DatabaseName
}

// parseDatabaseName parses a string into a spannerDatabaseName.
// The expected form is projects/<projectID>/instances/<instanceName>/databases/<databaseName>
func (s *MockService) parseDatabaseName(name string) (*spannerDatabaseName, error) {
	tokens := strings.Split(name, "/")

	if len(tokens) == 6 && tokens[0] == "projects" && tokens[2] == "instances" && tokens[4] == "databases" {
		project, err := s.Projects.GetProjectByID(tokens[1])
		if err != nil {
			return nil, err
		}

		name := &spannerDatabaseName{
			Project:      project,
			InstanceName: tokens[3],
			DatabaseName: tokens[5],
		}

		return name, nil
	} else {
		return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
	}
}

func (n *spannerInstanceName) String() string {
	return "projects/" + n.Project.ID + "/instances/" + n.InstanceName
}

func (s *MockService) parseInstanceName(name string) (*spannerInstanceName, error) {
	tokens := strings.Split(name, "/")

	if len(tokens) == 4 && tokens[0] == "projects" && tokens[2] == "instances" {
		project, err := s.Projects.GetProjectByID(tokens[1])
		if err != nil {
			return nil, err
		}

		name := &spannerInstanceName{
			Project:      project,
			InstanceName: tokens[3],
		}

		return name, nil
	} else {
		return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
	}
}

type spannerInstancePartitionName struct {
	Project               *projects.ProjectData
	InstanceName          string
	InstancePartitionName string
}

func (n *spannerInstancePartitionName) String() string {
	return "projects/" + n.Project.ID + "/instances/" + n.InstanceName + "/instancePartitions/" + n.InstancePartitionName
}

func (s *MockService) parseInstancePartitionName(name string) (*spannerInstancePartitionName, error) {
	tokens := strings.Split(name, "/")

	if len(tokens) == 6 && tokens[0] == "projects" && tokens[2] == "instances" && tokens[4] == "instancePartitions" {
		project, err := s.Projects.GetProjectByID(tokens[1])
		if err != nil {
			return nil, err
		}

		name := &spannerInstancePartitionName{
			Project:               project,
			InstanceName:          tokens[3],
			InstancePartitionName: tokens[5],
		}

		return name, nil
	} else {
		return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
	}
}

type spannerBackupName struct {
	Project      *projects.ProjectData
	InstanceName string
	BackupName   string
}

func (n *spannerBackupName) String() string {
	return "projects/" + n.Project.ID + "/instances/" + n.InstanceName + "/backups/" + n.BackupName
}

func (s *MockService) parseBackupName(name string) (*spannerBackupName, error) {
	tokens := strings.Split(name, "/")

	if len(tokens) == 6 && tokens[0] == "projects" && tokens[2] == "instances" && tokens[4] == "backups" {
		project, err := s.Projects.GetProjectByID(tokens[1])
		if err != nil {
			return nil, err
		}

		name := &spannerBackupName{
			Project:      project,
			InstanceName: tokens[3],
			BackupName:   tokens[5],
		}

		return name, nil
	} else {
		return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
	}
}
