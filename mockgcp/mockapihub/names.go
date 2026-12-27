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

package mockapihub

import (
	"fmt"
	"strings"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type apiName struct {
	Project  *projects.ProjectData
	Location string
	ApiName  string
}

func (n *apiName) String() string {
	return "projects/" + n.Project.ID + "/locations/" + n.Location + "/apis/" + n.ApiName
}

// parseApiName parses a string into an apiName.
// The expected form is projects/<projectID>/locations/<location>/apis/<apiName>
func (s *MockService) parseApiName(name string) (*apiName, error) {
	tokens := strings.Split(name, "/")

	if len(tokens) == 6 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "apis" {
		project, err := s.Projects.GetProjectByID(tokens[1])
		if err != nil {
			return nil, err
		}

		return &apiName{
			Project:  project,
			Location: tokens[3],
			ApiName:  tokens[5],
		}, nil
	} else {
		return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
	}
}

type attributeName struct {
	Project       *projects.ProjectData
	Location      string
	AttributeName string
}

func (n *attributeName) String() string {
	return "projects/" + n.Project.ID + "/locations/" + n.Location + "/attributes/" + n.AttributeName
}

// parseAttributeName parses a string into an attributeName.
// The expected form is projects/<projectID>/locations/<location>/attributes/<attributeName>
func (s *MockService) parseAttributeName(name string) (*attributeName, error) {
	tokens := strings.Split(name, "/")

	if len(tokens) == 6 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "attributes" {
		project, err := s.Projects.GetProjectByID(tokens[1])
		if err != nil {
			return nil, err
		}

		return &attributeName{
			Project:       project,
			Location:      tokens[3],
			AttributeName: tokens[5],
		}, nil
	} else {
		return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
	}
}

type deploymentName struct {
	Project        *projects.ProjectData
	Location       string
	DeploymentName string
}

func (n *deploymentName) String() string {
	return "projects/" + n.Project.ID + "/locations/" + n.Location + "/deployments/" + n.DeploymentName
}

// parseDeploymentName parses a string into a deploymentName.
// The expected form is projects/<projectID>/locations/<location>/deployments/<deploymentName>
func (s *MockService) parseDeploymentName(name string) (*deploymentName, error) {
	tokens := strings.Split(name, "/")

	if len(tokens) == 6 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "deployments" {
		project, err := s.Projects.GetProjectByID(tokens[1])
		if err != nil {
			return nil, err
		}

		return &deploymentName{
			Project:        project,
			Location:       tokens[3],
			DeploymentName: tokens[5],
		}, nil
	} else {
		return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
	}
}

type externalApiName struct {
	Project         *projects.ProjectData
	Location        string
	ExternalApiName string
}

func (n *externalApiName) String() string {
	return "projects/" + n.Project.ID + "/locations/" + n.Location + "/externalApis/" + n.ExternalApiName
}

// parseExternalApiName parses a string into an externalApiName.
// The expected form is projects/<projectID>/locations/<location>/externalApis/<externalApiName>
func (s *MockService) parseExternalApiName(name string) (*externalApiName, error) {
	tokens := strings.Split(name, "/")

	if len(tokens) == 6 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "externalApis" {
		project, err := s.Projects.GetProjectByID(tokens[1])
		if err != nil {
			return nil, err
		}

		return &externalApiName{
			Project:         project,
			Location:        tokens[3],
			ExternalApiName: tokens[5],
		}, nil
	} else {
		return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
	}
}

type dependencyName struct {
	Project        *projects.ProjectData
	Location       string
	DependencyName string
}

func (n *dependencyName) String() string {
	return "projects/" + n.Project.ID + "/locations/" + n.Location + "/dependencies/" + n.DependencyName
}

// parseDependencyName parses a string into a dependencyName.
// The expected form is projects/<projectID>/locations/<location>/dependencies/<dependencyName>
func (s *MockService) parseDependencyName(name string) (*dependencyName, error) {
	tokens := strings.Split(name, "/")

	if len(tokens) == 6 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "dependencies" {
		project, err := s.Projects.GetProjectByID(tokens[1])
		if err != nil {
			return nil, err
		}

		return &dependencyName{
			Project:        project,
			Location:       tokens[3],
			DependencyName: tokens[5],
		}, nil
	} else {
		return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
	}
}

type versionName struct {
	Project     *projects.ProjectData
	Location    string
	ApiName     string
	VersionName string
}

func (n *versionName) String() string {
	return "projects/" + n.Project.ID + "/locations/" + n.Location + "/apis/" + n.ApiName + "/versions/" + n.VersionName
}

// parseVersionName parses a string into a versionName.
// The expected form is projects/<projectID>/locations/<location>/apis/<apiName>/versions/<versionName>
func (s *MockService) parseVersionName(name string) (*versionName, error) {
	tokens := strings.Split(name, "/")

	if len(tokens) == 8 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "apis" && tokens[6] == "versions" {
		project, err := s.Projects.GetProjectByID(tokens[1])
		if err != nil {
			return nil, err
		}

		return &versionName{
			Project:     project,
			Location:    tokens[3],
			ApiName:     tokens[5],
			VersionName: tokens[7],
		}, nil
	} else {
		return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
	}
}

type pluginName struct {
	Project    *projects.ProjectData
	Location   string
	PluginName string
}

func (n *pluginName) String() string {
	return "projects/" + n.Project.ID + "/locations/" + n.Location + "/plugins/" + n.PluginName
}

// parsePluginName parses a string into a pluginName.
// The expected form is projects/<projectID>/locations/<location>/plugins/<pluginName>
func (s *MockService) parsePluginName(name string) (*pluginName, error) {
	tokens := strings.Split(name, "/")

	if len(tokens) == 6 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "plugins" {
		project, err := s.Projects.GetProjectByID(tokens[1])
		if err != nil {
			return nil, err
		}

		return &pluginName{
			Project:    project,
			Location:   tokens[3],
			PluginName: tokens[5],
		}, nil
	} else {
		return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
	}
}

type pluginInstanceName struct {
	Project            *projects.ProjectData
	Location           string
	PluginName         string
	PluginInstanceName string
}

func (n *pluginInstanceName) String() string {
	return "projects/" + n.Project.ID + "/locations/" + n.Location + "/plugins/" + n.PluginName + "/instances/" + n.PluginInstanceName
}

// parsePluginInstanceName parses a string into a pluginInstanceName.
// The expected form is projects/<projectID>/locations/<location>/plugins/<pluginName>/instances/<instanceName>
func (s *MockService) parsePluginInstanceName(name string) (*pluginInstanceName, error) {
	tokens := strings.Split(name, "/")

	if len(tokens) == 8 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "plugins" && tokens[6] == "instances" {
		project, err := s.Projects.GetProjectByID(tokens[1])
		if err != nil {
			return nil, err
		}

		return &pluginInstanceName{
			Project:            project,
			Location:           tokens[3],
			PluginName:         tokens[5],
			PluginInstanceName: tokens[7],
		}, nil
	} else {
		return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
	}
}

type specName struct {
	Project     *projects.ProjectData
	Location    string
	ApiName     string
	VersionName string
	SpecName    string
}

func (n *specName) String() string {
	return "projects/" + n.Project.ID + "/locations/" + n.Location + "/apis/" + n.ApiName + "/versions/" + n.VersionName + "/specs/" + n.SpecName
}

// parseSpecName parses a string into a specName.
// The expected form is projects/<projectID>/locations/<location>/apis/<apiName>/versions/<versionName>/specs/<specName>
func (s *MockService) parseSpecName(name string) (*specName, error) {
	tokens := strings.Split(name, "/")

	if len(tokens) == 10 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "apis" && tokens[6] == "versions" && tokens[8] == "specs" {
		project, err := s.Projects.GetProjectByID(tokens[1])
		if err != nil {
			return nil, err
		}

		return &specName{
			Project:     project,
			Location:    tokens[3],
			ApiName:     tokens[5],
			VersionName: tokens[7],
			SpecName:    tokens[9],
		}, nil
	} else {
		return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
	}
}

type apiHubInstanceName struct {
	Project            *projects.ProjectData
	Location           string
	ApiHubInstanceName string
}

func (n *apiHubInstanceName) String() string {
	return "projects/" + n.Project.ID + "/locations/" + n.Location + "/apiHubInstances/" + n.ApiHubInstanceName
}

// parseApiHubInstanceName parses a string into an apiHubInstanceName.
// The expected form is projects/<projectID>/locations/<location>/apiHubInstances/<apiHubInstanceName>
func (s *MockService) parseApiHubInstanceName(name string) (*apiHubInstanceName, error) {
	tokens := strings.Split(name, "/")

	if len(tokens) == 6 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "apiHubInstances" {
		project, err := s.Projects.GetProjectByID(tokens[1])
		if err != nil {
			return nil, err
		}

		return &apiHubInstanceName{
			Project:            project,
			Location:           tokens[3],
			ApiHubInstanceName: tokens[5],
		}, nil
	} else {
		return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
	}
}

type runtimeProjectAttachmentName struct {
	Project                      *projects.ProjectData
	Location                     string
	RuntimeProjectAttachmentName string
}

func (n *runtimeProjectAttachmentName) String() string {
	return "projects/" + n.Project.ID + "/locations/" + n.Location + "/runtimeProjectAttachments/" + n.RuntimeProjectAttachmentName
}

func (n *runtimeProjectAttachmentName) StringWithProjectNumber() string {
	return fmt.Sprintf("projects/%d/locations/%s/runtimeProjectAttachments/%s", n.Project.Number, n.Location, n.RuntimeProjectAttachmentName)
}

// parseRuntimeProjectAttachmentName parses a string into a runtimeProjectAttachmentName.
// The expected form is projects/<projectIDOrNumber>/locations/<location>/runtimeProjectAttachments/<attachmentName>
func (s *MockService) parseRuntimeProjectAttachmentName(name string) (*runtimeProjectAttachmentName, error) {
	tokens := strings.Split(name, "/")

	if len(tokens) == 6 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "runtimeProjectAttachments" {
		project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
		if err != nil {
			return nil, err
		}

		return &runtimeProjectAttachmentName{
			Project:                      project,
			Location:                     tokens[3],
			RuntimeProjectAttachmentName: tokens[5],
		}, nil
	} else {
		return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
	}
}

type styleGuideName struct {
	Project    *projects.ProjectData
	Location   string
	PluginName string
}

func (n *styleGuideName) String() string {
	return "projects/" + n.Project.ID + "/locations/" + n.Location + "/plugins/" + n.PluginName + "/styleGuide"
}

// parseStyleGuideName parses a string into a styleGuideName.
// The expected form is projects/<projectID>/locations/<location>/plugins/<pluginName>/styleGuide
func (s *MockService) parseStyleGuideName(name string) (*styleGuideName, error) {
	tokens := strings.Split(name, "/")

	if len(tokens) == 7 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "plugins" && tokens[6] == "styleGuide" {
		project, err := s.Projects.GetProjectByID(tokens[1])
		if err != nil {
			return nil, err
		}

		return &styleGuideName{
			Project:    project,
			Location:   tokens[3],
			PluginName: tokens[5],
		}, nil
	} else {
		return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
	}
}

type hostProjectRegistrationName struct {
	Project                     *projects.ProjectData
	Location                    string
	HostProjectRegistrationName string
}

func (n *hostProjectRegistrationName) String() string {
	return "projects/" + n.Project.ID + "/locations/" + n.Location + "/hostProjectRegistrations/" + n.HostProjectRegistrationName
}

func (n *hostProjectRegistrationName) StringWithProjectNumber() string {
	return fmt.Sprintf("projects/%d/locations/%s/hostProjectRegistrations/%s", n.Project.Number, n.Location, n.HostProjectRegistrationName)
}

// parseHostProjectRegistrationName parses a string into a hostProjectRegistrationName.
// The expected form is projects/<projectIDOrNumber>/locations/<location>/hostProjectRegistrations/<hostProjectRegistrationName>
func (s *MockService) parseHostProjectRegistrationName(name string) (*hostProjectRegistrationName, error) {
	tokens := strings.Split(name, "/")

	if len(tokens) == 6 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "hostProjectRegistrations" {
		project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
		if err != nil {
			return nil, err
		}

		return &hostProjectRegistrationName{
			Project:                     project,
			Location:                    tokens[3],
			HostProjectRegistrationName: tokens[5],
		}, nil
	} else {
		return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
	}
}
