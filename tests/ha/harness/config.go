// Copyright 2026 Google LLC
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package harness

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Environment variables that configure a run. dev/ci/periodics/ha-e2e sets most of them.
const (
	// envRun must be set, or every suite is skipped. The suites create GKE clusters in a real
	// GCP project, take hours and cost money.
	envRun = "RUN_HA_E2E"
	// envProject is the GCP project the run uses. The Go test package assumes the project
	// already exists so project provisioning stays decoupled from the test suite: local runs
	// point at an existing developer project, while scheduled CI runs create and delete an
	// ephemeral project in dev/ci/periodics/ha-e2e before invoking `go test`.
	envProject = "HA_E2E_PROJECT"
	// envSecondaryProject is the second GCP project used by two-project suites like namespaced.
	envSecondaryProject = "HA_E2E_SECONDARY_PROJECT"
	// envRunID names everything the run creates. Optional; a random one is the default.
	// Set it to run single phases against the environment of an earlier invocation.
	envRunID = "HA_E2E_RUN_ID"
	// envPhases is a comma-separated subset of bringup, checks and teardown. Optional; all
	// three is the default.
	envPhases = "HA_E2E_PHASES"
	// envRegions holds the regions of the two clusters, comma-separated. Optional.
	envRegions = "HA_E2E_REGIONS"
	// envCLI is the path of the config-connector binary under test.
	envCLI = "HA_E2E_CLI"
	// envPrebuiltImages is the name prefix of Config Connector images that already are in the
	// local Docker daemon, tagged with the version in version/VERSION. Optional. When it is
	// set, the run pushes those images and does not build.
	envPrebuiltImages = "HA_E2E_PREBUILT_IMAGES"
	// envArtifacts is where logs and evidence go. Prow sets it.
	envArtifacts = "ARTIFACTS"
)

const (
	PhaseBringup  = "bringup"
	PhaseChecks   = "checks"
	PhaseTeardown = "teardown"
)

var runIDPattern = regexp.MustCompile(`^[a-z][a-z0-9]{3,9}$`)

// NetworkTopology specifies how the clusters' VPC networks and endpoints are structured.
type NetworkTopology string

const (
	TopologyDefault      NetworkTopology = "default"
	TopologyUnpeeredVPCs NetworkTopology = "unpeered-vpcs"
	TopologySharedVPC    NetworkTopology = "shared-vpc"
	TopologyCloudHAVPN   NetworkTopology = "cloud-ha-vpn"
)

// EnvOption configures optional characteristics of an HA test environment.
type EnvOption func(*config)

// WithSecondaryProject enables two-project mode and requires HA_E2E_SECONDARY_PROJECT to be set.
func WithSecondaryProject() EnvOption {
	return func(c *config) {
		c.multiProject = true
	}
}

// WithExtraAPIs specifies additional APIs that must be enabled in the participating projects.
func WithExtraAPIs(apis ...string) EnvOption {
	return func(c *config) {
		c.extraAPIs = append(c.extraAPIs, apis...)
	}
}

// WithPrivateClusters configures private GKE clusters.
func WithPrivateClusters() EnvOption {
	return func(c *config) {
		c.privateClusters = true
	}
}

// WithNetworkTopology configures the network topology for the clusters.
func WithNetworkTopology(topology NetworkTopology) EnvOption {
	return func(c *config) {
		c.networkTopology = topology
	}
}

// WithHubCluster configures a third cluster as the GitOps tooling hub cluster.
func WithHubCluster() EnvOption {
	return func(c *config) {
		c.hubCluster = true
	}
}

// WithNamespaces configures Config Connector to run in namespaced mode across the given namespaces.
func WithNamespaces(namespaces ...string) EnvOption {
	return func(c *config) {
		c.namespaces = append(c.namespaces, namespaces...)
	}
}

// WithExtraManagerRoles specifies additional IAM roles to grant to Config Connector's service account.
func WithExtraManagerRoles(roles ...string) EnvOption {
	return func(c *config) {
		c.extraManagerRoles = append(c.extraManagerRoles, roles...)
	}
}

// config is one run's settings.
type config struct {
	project          string
	secondaryProject string
	runID            string
	phases           map[string]bool
	regions          [2]string
	cli              string
	prebuiltImages   string
	artifacts        string
	// repoRoot is the root of the repository checkout that the tests run from.
	repoRoot string
	// version is the Config Connector version in version/VERSION. The operator's manifests
	// name images by this tag.
	version string

	// Options configured by EnvOption
	multiProject      bool
	extraAPIs         []string
	extraManagerRoles []string
	privateClusters   bool
	hubCluster        bool
	networkTopology   NetworkTopology
	namespaces        []string
}

func loadConfig(opts ...EnvOption) (*config, error) {
	c := &config{
		project:         os.Getenv(envProject),
		runID:           os.Getenv(envRunID),
		cli:             os.Getenv(envCLI),
		prebuiltImages:  os.Getenv(envPrebuiltImages),
		artifacts:       os.Getenv(envArtifacts),
		regions:         [2]string{"us-east1", "us-west1"},
		networkTopology: TopologyDefault,
	}
	for _, opt := range opts {
		opt(c)
	}

	if c.project == "" {
		return nil, fmt.Errorf("%s is not set: name the GCP project to run in", envProject)
	}
	if c.multiProject {
		c.secondaryProject = os.Getenv(envSecondaryProject)
		if c.secondaryProject == "" {
			return nil, fmt.Errorf("%s is not set: name the secondary GCP project to run in", envSecondaryProject)
		}
		if c.secondaryProject == c.project {
			return nil, fmt.Errorf("%s must be distinct from %s", envSecondaryProject, envProject)
		}
	}
	if c.cli == "" {
		return nil, fmt.Errorf("%s is not set: give the path of the config-connector binary under test", envCLI)
	}
	if _, err := os.Stat(c.cli); err != nil {
		return nil, fmt.Errorf("%s: %w", envCLI, err)
	}
	if c.runID == "" {
		suffix := make([]byte, 3)
		if _, err := rand.Read(suffix); err != nil {
			return nil, err
		}
		c.runID = "e" + hex.EncodeToString(suffix)
	}
	if !runIDPattern.MatchString(c.runID) {
		return nil, fmt.Errorf("%s=%q: want a lowercase letter followed by 3 to 9 lowercase letters or digits", envRunID, c.runID)
	}

	c.phases = map[string]bool{PhaseBringup: true, PhaseChecks: true, PhaseTeardown: true}
	if v := os.Getenv(envPhases); v != "" {
		c.phases = map[string]bool{}
		for _, phase := range strings.Split(v, ",") {
			switch phase = strings.TrimSpace(phase); phase {
			case PhaseBringup, PhaseChecks, PhaseTeardown:
				c.phases[phase] = true
			default:
				return nil, fmt.Errorf("%s: unknown phase %q; want %s, %s or %s", envPhases, phase, PhaseBringup, PhaseChecks, PhaseTeardown)
			}
		}
	}

	if v := os.Getenv(envRegions); v != "" {
		regions := strings.Split(v, ",")
		if len(regions) != 2 || regions[0] == regions[1] {
			return nil, fmt.Errorf("%s=%q: want two different regions, comma-separated", envRegions, v)
		}
		c.regions = [2]string{strings.TrimSpace(regions[0]), strings.TrimSpace(regions[1])}
	}

	root, err := findRepoRoot()
	if err != nil {
		return nil, err
	}
	c.repoRoot = root
	version, err := os.ReadFile(filepath.Join(root, "version", "VERSION"))
	if err != nil {
		return nil, err
	}
	c.version = strings.TrimSpace(string(version))

	if c.artifacts == "" {
		c.artifacts = filepath.Join(root, "artifactz", "ha")
	}
	c.artifacts, err = filepath.Abs(c.artifacts)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(c.artifacts, 0o755); err != nil {
		return nil, err
	}
	return c, nil
}

// findRepoRoot walks up from the working directory to the directory that holds go.mod and
// version/VERSION.
func findRepoRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "version", "VERSION")); err == nil {
			if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
				return dir, nil
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("repository root not found above the working directory")
		}
		dir = parent
	}
}
