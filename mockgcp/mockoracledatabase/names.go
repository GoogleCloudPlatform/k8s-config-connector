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

package mockoracledatabase

import (
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
)

// exascaleDbStorageVaultName is a parsed exascaleDbStorageVault name
type exascaleDbStorageVaultName struct {
	Project                *projects.ProjectData
	Location               string
	ExascaleDbStorageVault string
}

func (n *exascaleDbStorageVaultName) String() string {
	return "projects/" + n.Project.ID + "/locations/" + n.Location + "/exascaleDbStorageVaults/" + n.ExascaleDbStorageVault
}

func (n *exascaleDbStorageVaultName) Parent() string {
	return "projects/" + n.Project.ID + "/locations/" + n.Location
}

// parseExascaleDbStorageVaultName parses a string into an exascaleDbStorageVaultName.
// The expected form is projects/<projectID>/locations/<location>/exascaleDbStorageVaults/<id>
func (s *MockService) parseExascaleDbStorageVaultName(name string) (*exascaleDbStorageVaultName, error) {
	tokens := strings.Split(name, "/")

	if len(tokens) == 6 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "exascaleDbStorageVaults" {
		project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
		if err != nil {
			return nil, err
		}

		name := &exascaleDbStorageVaultName{
			Project:                project,
			Location:               tokens[3],
			ExascaleDbStorageVault: tokens[5],
		}

		return name, nil
	}
	return nil, status.Errorf(codes.InvalidArgument, "name %q is malformed", name)
}

// odbNetworkName is a parsed odbNetwork name
type odbNetworkName struct {
	Project    *projects.ProjectData
	Location   string
	OdbNetwork string
}

func (n *odbNetworkName) String() string {
	return "projects/" + n.Project.ID + "/locations/" + n.Location + "/odbNetworks/" + n.OdbNetwork
}

func (n *odbNetworkName) Parent() string {
	return "projects/" + n.Project.ID + "/locations/" + n.Location
}

// parseOdbNetworkName parses a string into an odbNetworkName.
// The expected form is projects/<projectID>/locations/<location>/odbNetworks/<id>
func (s *MockService) parseOdbNetworkName(name string) (*odbNetworkName, error) {
	tokens := strings.Split(name, "/")

	if len(tokens) == 6 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "odbNetworks" {
		project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
		if err != nil {
			return nil, err
		}

		name := &odbNetworkName{
			Project:    project,
			Location:   tokens[3],
			OdbNetwork: tokens[5],
		}

		return name, nil
	}
	return nil, status.Errorf(codes.InvalidArgument, "name %q is malformed", name)
}

// parseOdbNetworkParent parses a parent string into an odbNetworkName.
// The expected form is projects/<projectID>/locations/<location>
func (s *MockService) parseOdbNetworkParent(parent string) (*odbNetworkName, error) {
	tokens := strings.Split(parent, "/")

	if len(tokens) == 4 && tokens[0] == "projects" && tokens[2] == "locations" {
		project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
		if err != nil {
			return nil, err
		}

		name := &odbNetworkName{
			Project:  project,
			Location: tokens[3],
		}

		return name, nil
	}
	return nil, status.Errorf(codes.InvalidArgument, "parent %q is malformed", parent)
}

// goldengateConnectionName is a parsed goldengateConnection name
type goldengateConnectionName struct {
	Project              *projects.ProjectData
	Location             string
	GoldengateConnection string
}

func (n *goldengateConnectionName) String() string {
	return "projects/" + n.Project.ID + "/locations/" + n.Location + "/goldengateConnections/" + n.GoldengateConnection
}

func (n *goldengateConnectionName) Parent() string {
	return "projects/" + n.Project.ID + "/locations/" + n.Location
}

// parseGoldengateConnectionName parses a string into a goldengateConnectionName.
// The expected form is projects/<projectID>/locations/<location>/goldengateConnections/<id>
func (s *MockService) parseGoldengateConnectionName(name string) (*goldengateConnectionName, error) {
	tokens := strings.Split(name, "/")

	if len(tokens) == 6 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "goldengateConnections" {
		project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
		if err != nil {
			return nil, err
		}

		name := &goldengateConnectionName{
			Project:              project,
			Location:             tokens[3],
			GoldengateConnection: tokens[5],
		}

		return name, nil
	}
	return nil, status.Errorf(codes.InvalidArgument, "name %q is malformed", name)
}

func (s *MockService) parseGoldengateConnectionParent(parent string) (*goldengateConnectionName, error) {
	tokens := strings.Split(parent, "/")
	if len(tokens) == 4 && tokens[0] == "projects" && tokens[2] == "locations" {
		project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
		if err != nil {
			return nil, err
		}

		return &goldengateConnectionName{
			Project:  project,
			Location: tokens[3],
		}, nil
	}
	return nil, status.Errorf(
		codes.InvalidArgument,
		"parent %q is not valid. expected format is projects/<projectID>/locations/<location>",
		parent,
	)
}

// odbSubnetName is a parsed odbSubnet name
type odbSubnetName struct {
	Project    *projects.ProjectData
	Location   string
	OdbNetwork string
	OdbSubnet  string
}

func (n *odbSubnetName) String() string {
	return "projects/" + n.Project.ID + "/locations/" + n.Location + "/odbNetworks/" + n.OdbNetwork + "/odbSubnets/" + n.OdbSubnet
}

func (n *odbSubnetName) Parent() string {
	return "projects/" + n.Project.ID + "/locations/" + n.Location + "/odbNetworks/" + n.OdbNetwork
}

// parseOdbSubnetName parses a string into an odbSubnetName.
// The expected form is projects/<projectID>/locations/<location>/odbNetworks/<odbNetworkID>/odbSubnets/<id>
func (s *MockService) parseOdbSubnetName(name string) (*odbSubnetName, error) {
	tokens := strings.Split(name, "/")

	if len(tokens) == 8 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "odbNetworks" && tokens[6] == "odbSubnets" {
		project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
		if err != nil {
			return nil, err
		}

		name := &odbSubnetName{
			Project:    project,
			Location:   tokens[3],
			OdbNetwork: tokens[5],
			OdbSubnet:  tokens[7],
		}

		return name, nil
	}
	return nil, status.Errorf(codes.InvalidArgument, "name %q is malformed", name)
}

// parseOdbSubnetParent parses a parent string into an odbSubnetName.
// The expected form is projects/<projectID>/locations/<location>/odbNetworks/<odbNetworkID>
func (s *MockService) parseOdbSubnetParent(parent string) (*odbSubnetName, error) {
	tokens := strings.Split(parent, "/")

	if len(tokens) == 6 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "odbNetworks" {
		project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
		if err != nil {
			return nil, err
		}

		name := &odbSubnetName{
			Project:    project,
			Location:   tokens[3],
			OdbNetwork: tokens[5],
		}

		return name, nil
	}
	return nil, status.Errorf(codes.InvalidArgument, "parent %q is malformed", parent)
}

// databaseConnectionName is a parsed databaseConnection name
type databaseConnectionName struct {
	Project            *projects.ProjectData
	Location           string
	DatabaseConnection string
}

func (n *databaseConnectionName) String() string {
	return "projects/" + n.Project.ID + "/locations/" + n.Location + "/databaseConnections/" + n.DatabaseConnection
}

func (n *databaseConnectionName) Parent() string {
	return "projects/" + n.Project.ID + "/locations/" + n.Location
}

// parseDatabaseConnectionName parses a string into a databaseConnectionName.
// The expected form is projects/<projectID>/locations/<location>/databaseConnections/<id>
func (s *MockService) parseDatabaseConnectionName(name string) (*databaseConnectionName, error) {
	tokens := strings.Split(name, "/")

	if len(tokens) == 6 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "databaseConnections" {
		project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
		if err != nil {
			return nil, err
		}

		name := &databaseConnectionName{
			Project:            project,
			Location:           tokens[3],
			DatabaseConnection: tokens[5],
		}

		return name, nil
	}
	return nil, status.Errorf(codes.InvalidArgument, "name %q is malformed", name)
}

func (s *MockService) parseDatabaseConnectionParent(parent string) (*databaseConnectionName, error) {
	tokens := strings.Split(parent, "/")
	if len(tokens) == 4 && tokens[0] == "projects" && tokens[2] == "locations" {
		project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
		if err != nil {
			return nil, err
		}

		return &databaseConnectionName{
			Project:  project,
			Location: tokens[3],
		}, nil
	}
	return nil, status.Errorf(
		codes.InvalidArgument,
		"parent %q is not valid. expected format is projects/<projectID>/locations/<location>",
		parent,
	)
}
