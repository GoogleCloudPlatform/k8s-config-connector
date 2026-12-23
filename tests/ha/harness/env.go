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
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

const (
	// Config Connector's own namespaces and names. The HA commands and the operator define them.
	operatorNamespace  = "configconnector-operator-system"
	systemNamespace    = "cnrm-system"
	leaseName          = "kcc-multicluster-lease"
	configConnectorObj = "configconnector.core.cnrm.cloud.google.com"
	managerSelector    = "cnrm.cloud.google.com/component=cnrm-controller-manager"
	managerKSA         = "cnrm-controller-manager"

	// The service accounts that `ha setup` creates. Their names are fixed, so only one HA group
	// can be set up in a project at a time.
	leaseControllerGSA = "kcc-mcl"
	syncerGSA          = "kcc-syncer"

	// testNamespace holds the Config Connector objects that the tests create.
	testNamespace = "ha-e2e"

	// registryHost and registryLocation are where the run keeps its images.
	registryHost     = "us-docker.pkg.dev"
	registryLocation = "us"

	// purposeLabel marks what a run creates, next to the run label.
	purposeLabel = "kcc-ha-e2e"

	// tokenCacheTTL bounds how long a token from `gcloud auth print-access-token` is reused
	// in memory. gcloud itself refreshes tokens within five minutes of expiry; keeping the
	// local cache shorter avoids handing an expired token to Google APIs, and api() also
	// retries once with a fresh token on HTTP 401.
	tokenCacheTTL = 4 * time.Minute
)

// Cluster is one of the GKE clusters of a run.
type Cluster struct {
	// Key is "a", "b", or "hub".
	Key string
	// Project is the GCP project that holds this cluster.
	Project string
	Name    string
	Region  string
	// Context is the kubeconfig context that `gcloud container clusters get-credentials` writes.
	Context string
	// Identity is how the lease names this cluster as its holder.
	Identity string
	// GSA is the GCP service account that Config Connector runs as on this cluster. It differs
	// per cluster, so that Cloud Audit Logs tell which cluster wrote to GCP.
	GSA string
}

// Env is the environment of one run: one or two GCP projects, GKE clusters with Config Connector
// installed from the commit under test, and what the HA commands need.
type Env struct {
	cfg *config
	sh  *shell
	// workDir holds the run's kubeconfig and Docker configuration. It is private to the run,
	// so the run neither reads nor changes the files in the home directory.
	workDir string

	clusters   [2]*Cluster
	hubCluster *Cluster

	// projectNumber is set by preflight for the primary project.
	projectNumber string
	// projectNumbers maps each participating project to its project number.
	projectNumbers map[string]string
	// ownsLock is true once this run holds the project's lock. Teardown runs only then.
	ownsLock bool

	// timeline records who was meant to lead when, for the audit-log check.
	timeline []leadership
	// expectedCreates records intentional creations after the first handover (such as a day-2
	// resource) so CreatedAgain does not flag them as duplicates.
	expectedCreates []expectedCreate
	// firstChange is the value that the topic's change label gets when the test objects are applied.
	firstChange string
	// customManifest overrides ResourceManifest when set by a test suite.
	customManifest string

	tokenMu     sync.Mutex
	token       string
	tokenExpiry time.Time
	// fetchToken overrides `gcloud auth print-access-token` in unit tests.
	fetchToken func(context.Context) (string, error)
}

// NewEnv loads the configuration and prepares the private work directory. It skips the test
// when the run is not asked for.
func NewEnv(t *testing.T, opts ...EnvOption) *Env {
	t.Helper()
	if os.Getenv(envRun) == "" {
		t.Skipf("%s is not set; skipping. This test creates GKE clusters in a real GCP project. See tests/ha/README.md.", envRun)
	}
	cfg, err := loadConfig(opts...)
	if err != nil {
		t.Fatalf("configuration: %v", err)
	}

	e := &Env{
		cfg:            cfg,
		workDir:        t.TempDir(),
		firstChange:    ChangeValue("applied"),
		projectNumbers: make(map[string]string),
	}
	for i, key := range []string{"a", "b"} {
		project := cfg.project
		if i == 1 && cfg.secondaryProject != "" {
			project = cfg.secondaryProject
		}
		name := fmt.Sprintf("kcc-ha-%s-%s", cfg.runID, key)
		region := cfg.regions[i]
		e.clusters[i] = &Cluster{
			Key:      key,
			Project:  project,
			Name:     name,
			Region:   region,
			Context:  fmt.Sprintf("gke_%s_%s_%s", project, region, name),
			Identity: fmt.Sprintf("projects/%s/locations/%s/clusters/%s", project, region, name),
			GSA:      fmt.Sprintf("%s@%s.iam.gserviceaccount.com", name, project),
		}
	}

	if cfg.hubCluster {
		hubName := fmt.Sprintf("kcc-ha-%s-hub", cfg.runID)
		hubRegion := cfg.regions[0]
		e.hubCluster = &Cluster{
			Key:      "hub",
			Project:  cfg.project,
			Name:     hubName,
			Region:   hubRegion,
			Context:  fmt.Sprintf("gke_%s_%s_%s", cfg.project, hubRegion, hubName),
			Identity: fmt.Sprintf("projects/%s/locations/%s/clusters/%s", cfg.project, hubRegion, hubName),
			GSA:      fmt.Sprintf("%s@%s.iam.gserviceaccount.com", hubName, cfg.project),
		}
	}

	logFile, err := os.OpenFile(filepath.Join(cfg.artifacts, "commands.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatalf("opening the command log: %v", err)
	}
	t.Cleanup(func() { logFile.Close() })

	for _, dir := range []string{"kube", "kube/cache", "docker"} {
		if err := os.MkdirAll(filepath.Join(e.workDir, dir), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	e.sh = &shell{log: logFile, env: e.commandEnv()}

	t.Logf("run %s in project %s; clusters %s (%s) and %s (%s); artifacts in %s",
		cfg.runID, cfg.project, e.clusters[0].Name, e.clusters[0].Region, e.clusters[1].Name, e.clusters[1].Region, cfg.artifacts)
	return e
}

// HasPhase reports whether the run was configured to execute phase.
func (e *Env) HasPhase(phase string) bool { return e.cfg.phases[phase] }

// OwnsLock reports whether this run holds the project's lock.
func (e *Env) OwnsLock() bool { return e.ownsLock }

// Clusters returns the two clusters of the run.
func (e *Env) Clusters() [2]*Cluster { return e.clusters }

// ClustersStandbyFirst returns the two clusters ordered with the standby first and the current
// leader last, or the default cluster order if no leader has been recorded yet. Applying KCC
// manifests in this order ensures destination objects already exist on the standby before the
// leader begins reconciling and emitting watch events to the standby's KRMSyncer, avoiding a
// burst of "Destination object does not exist" retries and workqueue exponential backoff.
func (e *Env) ClustersStandbyFirst() []*Cluster {
	if leader := e.CurrentLeader(); leader != nil {
		return []*Cluster{e.Other(leader), leader}
	}
	return []*Cluster{e.clusters[0], e.clusters[1]}
}

// commandEnv is the environment of every command the run starts.
func (e *Env) commandEnv() []string {
	overrides := map[string]string{
		"KUBECONFIG":    filepath.Join(e.workDir, "kube", "config"),
		"KUBECACHEDIR":  filepath.Join(e.workDir, "kube", "cache"),
		"DOCKER_CONFIG": filepath.Join(e.workDir, "docker"),
		// gcloud takes its credentials from the caller's configuration, but never its project:
		// every command names the run's project.
		"CLOUDSDK_CORE_PROJECT":                           e.cfg.project,
		"CLOUDSDK_BILLING_QUOTA_PROJECT":                  e.cfg.project,
		"CLOUDSDK_CORE_DISABLE_PROMPTS":                   "1",
		"CLOUDSDK_COMPONENT_MANAGER_DISABLE_UPDATE_CHECK": "1",
		"USE_GKE_GCLOUD_AUTH_PLUGIN":                      "True",
	}
	var out []string
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		if _, overridden := overrides[name]; !overridden {
			out = append(out, kv)
		}
	}
	for name, value := range overrides {
		out = append(out, name+"="+value)
	}
	return out
}

// Names of what a run creates. Each carries the run ID, and teardown deletes by these names.

func (e *Env) marker() string       { return "kcc-ha-" + e.cfg.runID }
func (e *Env) Marker() string       { return e.marker() }
func (e *Env) registryRepo() string { return e.marker() }

// LeaseBucket returns the name of the GCS bucket holding the multi-cluster lease for this run.
func (e *Env) LeaseBucket() string { return e.marker() + "-lease-" + e.cfg.project }
func (e *Env) lockBucket() string  { return "kcc-ha-e2e-lock-" + e.cfg.project }
func (e *Env) imagePrefix() string {
	return fmt.Sprintf("%s/%s/%s/", registryHost, e.cfg.project, e.registryRepo())
}

// Image returns the full reference of a Config Connector image built for this run.
func (e *Env) Image(name string) string {
	return e.imagePrefix() + name + ":" + e.cfg.version
}

// Contexts returns the comma-separated kubeconfig contexts of both clusters.
func (e *Env) Contexts() string { return e.clusters[0].Context + "," + e.clusters[1].Context }
func (e *Env) labels() string   { return "purpose=" + purposeLabel + ",run=" + e.cfg.runID }

// RunID returns the run ID.
func (e *Env) RunID() string { return e.cfg.runID }

// Kubeconfig returns the path to the run's private kubeconfig file.
func (e *Env) Kubeconfig() string { return filepath.Join(e.workDir, "kube", "config") }

// Project returns the primary project.
func (e *Env) Project() string { return e.cfg.project }

// ProjectNumber returns the project number for proj (or the default project if proj is not specified).
func (e *Env) ProjectNumber(proj ...string) string {
	p := e.cfg.project
	if len(proj) > 0 && proj[0] != "" {
		p = proj[0]
	}
	return e.projectNumbers[p]
}

// ClusterStatus returns GKE's status of a cluster, or "" when the cluster does not exist.
func (e *Env) ClusterStatus(ctx context.Context, c *Cluster) (string, error) {
	return e.clusterStatus(ctx, c)
}

// SetResourceManifest sets a custom manifest for the suite, overriding ResourceManifest().
func (e *Env) SetResourceManifest(manifest string) {
	e.customManifest = manifest
}

// AddResourceManifest appends manifests to the suite's custom resource manifest, merging by kind/namespace/name.
func (e *Env) AddResourceManifest(manifest string) {
	if e.customManifest == "" {
		e.customManifest = manifest
	} else {
		e.customManifest = mergeManifests(e.customManifest, manifest)
	}
}

// CLI returns the path to the config-connector CLI under test.
func (e *Env) CLI() string { return e.cfg.cli }

// GCloud runs a gcloud command.
func (e *Env) GCloud(ctx context.Context, args ...string) (Result, error) {
	return e.gcloud(ctx, args...)
}

// GCloudIAM runs an IAM gcloud command with retry on concurrent policy conflicts.
func (e *Env) GCloudIAM(ctx context.Context, args ...string) error {
	return e.gcloudIAM(ctx, args...)
}

// markerInterruptWriter safely captures process output, and when the marker is observed,
// fires onMarker in a goroutine without blocking the writer.
type markerInterruptWriter struct {
	mu       sync.Mutex
	buf      bytes.Buffer
	marker   string
	signaled bool
	onMarker func()
}

func (w *markerInterruptWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	n, err := w.buf.Write(p)
	if !w.signaled {
		if w.marker == "" || strings.Contains(w.buf.String(), w.marker) {
			w.signaled = true
			if w.onMarker != nil {
				go w.onMarker()
			}
		}
	}
	return n, err
}

func (w *markerInterruptWriter) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.buf.String()
}

// InterruptHA starts a config-connector ha command with the environment of the run,
// captures output without pipe deadlock, sends SIGINT (syscall.SIGINT) once output
// contains marker (or on the first write if marker is empty), and waits for it to exit under timeout.
func (e *Env) InterruptHA(ctx context.Context, marker string, args ...string) (Result, error) {
	fullArgs := append([]string{"ha"}, args...)
	cmd := exec.CommandContext(ctx, e.cfg.cli, fullArgs...)
	cmd.Env = e.commandEnv()

	var stderr bytes.Buffer
	writer := &markerInterruptWriter{
		marker: marker,
		onMarker: func() {
			if cmd.Process != nil {
				_ = cmd.Process.Signal(syscall.SIGINT)
			}
		},
	}
	cmd.Stdout = writer
	cmd.Stderr = &stderr

	start := time.Now()
	if err := cmd.Start(); err != nil {
		return Result{}, err
	}

	done := make(chan error, 1)
	go func() {
		done <- cmd.Wait()
	}()

	var waitErr error
	select {
	case <-time.After(2 * time.Minute):
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		waitErr = fmt.Errorf("timed out waiting for process to exit after interrupt")
	case waitErr = <-done:
	}

	duration := time.Since(start)
	exitCode := 0
	if waitErr != nil {
		var exitErr *exec.ExitError
		if errors.As(waitErr, &exitErr) {
			exitCode = exitErr.ExitCode()
		} else {
			exitCode = 1
		}
	}
	return Result{
		Stdout:   writer.String(),
		Stderr:   stderr.String(),
		ExitCode: exitCode,
		Duration: duration,
	}, waitErr
}

// Other returns the cluster that c is not.
func (e *Env) Other(c *Cluster) *Cluster {
	if c == e.clusters[0] {
		return e.clusters[1]
	}
	return e.clusters[0]
}

// gcloud runs a gcloud command. It retries when gcloud cannot open its credential store,
// which happens when several gcloud processes start at the same moment.
func (e *Env) gcloud(ctx context.Context, args ...string) (Result, error) {
	return e.gcloudCommand(ctx, command{name: "gcloud", args: args})
}

func (e *Env) gcloudCommand(ctx context.Context, c command) (Result, error) {
	var res Result
	var err error
	for attempt := 1; attempt <= 5; attempt++ {
		res, err = e.sh.run(ctx, c)
		if err == nil || !strings.Contains(res.Stderr, "database is locked") {
			break
		}
		time.Sleep(time.Duration(attempt) * 2 * time.Second)
	}
	return res, err
}

// gcloudIAM runs a gcloud command that grants or removes a role. A service account takes a
// moment to be known everywhere after it is created, so such commands are tried for a while.
// Their output is the changed IAM policy, which is not recorded.
func (e *Env) gcloudIAM(ctx context.Context, args ...string) error {
	c := command{name: "gcloud", args: append(args, "--format=none"), omitOutput: true}
	var err error
	for attempt := 1; attempt <= 8; attempt++ {
		if _, err = e.gcloudCommand(ctx, c); err == nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(10 * time.Second):
		}
	}
	return err
}

// Kubectl runs kubectl against one cluster.
func (e *Env) Kubectl(ctx context.Context, c *Cluster, args ...string) (Result, error) {
	return e.kubectl(ctx, c, args...)
}

// SystemNamespace returns the namespace where Config Connector and HA components run.
func SystemNamespace() string {
	return systemNamespace
}

// kubectl runs kubectl against one cluster.
func (e *Env) kubectl(ctx context.Context, c *Cluster, args ...string) (Result, error) {
	return e.sh.run(ctx, command{name: "kubectl", args: append([]string{"--context=" + c.Context}, args...)})
}

// KubectlApply applies a manifest to one cluster.
func (e *Env) KubectlApply(ctx context.Context, c *Cluster, manifest string, args ...string) error {
	all := append([]string{"--context=" + c.Context, "apply", "-f", "-"}, args...)
	_, err := e.sh.run(ctx, command{name: "kubectl", args: all, stdin: manifest})
	return err
}

// kubectlJSON reads objects from one cluster into out.
func (e *Env) kubectlJSON(ctx context.Context, c *Cluster, out any, args ...string) error {
	res, err := e.kubectl(ctx, c, append(args, "-o", "json")...)
	if err != nil {
		return err
	}
	return json.Unmarshal([]byte(res.Stdout), out)
}

// HA runs a `config-connector ha` subcommand with the binary under test. Its output can hold
// IAM policies (`ha setup` passes on what gcloud prints); the shell removes them from the log.
func (e *Env) HA(ctx context.Context, timeout time.Duration, args ...string) (Result, error) {
	return e.sh.run(ctx, command{name: e.cfg.cli, args: append([]string{"ha"}, args...), timeout: timeout})
}

// HAWithKubeconfig runs a `config-connector ha` subcommand using a specific kubeconfig file.
func (e *Env) HAWithKubeconfig(ctx context.Context, kubeconfigFile string, timeout time.Duration, args ...string) (Result, error) {
	env := []string{"KUBECONFIG=" + kubeconfigFile}
	return e.sh.run(ctx, command{name: e.cfg.cli, args: append([]string{"ha"}, args...), timeout: timeout, env: env})
}

// KubectlWithKubeconfig runs kubectl with a specific kubeconfig file.
func (e *Env) KubectlWithKubeconfig(ctx context.Context, kubeconfigFile string, args ...string) (Result, error) {
	env := []string{"KUBECONFIG=" + kubeconfigFile}
	return e.sh.run(ctx, command{name: "kubectl", args: args, env: env})
}

// BothClusters runs fn for the two clusters at the same time and returns the first error.
func (e *Env) BothClusters(fn func(c *Cluster) error) error {
	errs := make(chan error, len(e.clusters))
	for _, c := range e.clusters {
		go func() { errs <- fn(c) }()
	}
	var first error
	for range e.clusters {
		if err := <-errs; err != nil && first == nil {
			first = err
		}
	}
	return first
}

// accessToken returns a token for calls to Google APIs that gcloud has no command for.
func (e *Env) accessToken(ctx context.Context) (string, error) {
	return e.getToken(ctx, false)
}

// freshAccessToken fetches a new token without reusing the cached one.
func (e *Env) freshAccessToken(ctx context.Context) (string, error) {
	return e.getToken(ctx, true)
}

func (e *Env) getToken(ctx context.Context, refresh bool) (string, error) {
	e.tokenMu.Lock()
	defer e.tokenMu.Unlock()
	if !refresh && e.token != "" && time.Now().Before(e.tokenExpiry) {
		return e.token, nil
	}
	var token string
	var err error
	if e.fetchToken != nil {
		token, err = e.fetchToken(ctx)
	} else {
		var res Result
		res, err = e.gcloudCommand(ctx, command{name: "gcloud", args: []string{"auth", "print-access-token"}, omitOutput: true})
		token = strings.TrimSpace(res.Stdout)
	}
	if err != nil {
		return "", err
	}
	e.token = token
	e.tokenExpiry = time.Now().Add(tokenCacheTTL)
	return e.token, nil
}

func (e *Env) invalidateToken(stale string) {
	e.tokenMu.Lock()
	defer e.tokenMu.Unlock()
	if e.token == stale {
		e.token = ""
		e.tokenExpiry = time.Time{}
	}
}

// api calls a Google API. body and out are JSON; either can be nil. It returns the HTTP
// status; a status of 400 or more is an error as well.
func (e *Env) api(ctx context.Context, method, url string, body, out any) (int, error) {
	var encoded []byte
	if body != nil {
		var err error
		if encoded, err = json.Marshal(body); err != nil {
			return 0, err
		}
	}
	for attempt := range 2 {
		token, err := e.accessToken(ctx)
		if err != nil {
			return 0, err
		}
		var reader io.Reader
		if encoded != nil {
			reader = bytes.NewReader(encoded)
		}
		status, respBody, err := e.doAPI(ctx, method, url, token, reader)
		if err != nil {
			return status, err
		}
		if status == http.StatusUnauthorized && attempt == 0 {
			e.invalidateToken(token)
			continue
		}
		if status >= 400 {
			return status, fmt.Errorf("%s %s: HTTP %d: %s", method, url, status, lastLines(string(respBody), 5))
		}
		if out != nil {
			if err := json.Unmarshal(respBody, out); err != nil {
				return status, fmt.Errorf("%s %s: decoding the answer: %w", method, url, err)
			}
		}
		return status, nil
	}
	return 0, fmt.Errorf("%s %s: exhausted authentication retries", method, url)
}

func (e *Env) doAPI(ctx context.Context, method, url, token string, body io.Reader) (int, []byte, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, url, body)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-Goog-User-Project", e.cfg.project)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	start := time.Now()
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, nil, fmt.Errorf("%s %s: %w", method, url, err)
	}
	defer resp.Body.Close()
	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return resp.StatusCode, nil, fmt.Errorf("%s %s: %w", method, url, err)
	}
	if e.sh != nil {
		e.sh.record(command{name: method, args: []string{url}, omitOutput: true},
			Result{Stdout: string(respBody), ExitCode: resp.StatusCode, Duration: time.Since(start).Round(100 * time.Millisecond)}, start)
	}
	return resp.StatusCode, respBody, nil
}

// WriteArtifact stores evidence under the artifacts directory.
func (e *Env) WriteArtifact(t *testing.T, name, content string) {
	t.Helper()
	path := filepath.Join(e.cfg.artifacts, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Logf("could not store %s: %v", name, err)
		return
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Logf("could not store %s: %v", name, err)
	}
}

// CollectEvidence stores what explains a failed run: the test objects and the HA objects of
// both clusters, and the logs of the HA components.
func (e *Env) CollectEvidence(ctx context.Context, t *testing.T) {
	for _, c := range e.clusters {
		res, err := e.sh.run(ctx, command{
			name:       "kubectl",
			args:       []string{"--context=" + c.Context, "get", "-f", "-", "--ignore-not-found", "-o", "yaml"},
			stdin:      e.ResourceManifest(),
			omitOutput: true,
		})
		if err == nil {
			e.WriteArtifact(t, fmt.Sprintf("objects/cluster-%s-test-objects.yaml", c.Key), res.Stdout)
		}
		res, err = e.sh.run(ctx, command{
			name:       "kubectl",
			args:       []string{"--context=" + c.Context, "-n", systemNamespace, "get", "multiclusterleases,krmsyncers,statefulsets,deployments,pods", "-o", "yaml"},
			omitOutput: true,
		})
		if err == nil {
			e.WriteArtifact(t, fmt.Sprintf("objects/cluster-%s-ha-objects.yaml", c.Key), res.Stdout)
		}

		for _, workload := range []string{"statefulset/cnrm-controller-manager", "deployment/multiclusterlease-controller-manager", "deployment/syncer-controller-manager"} {
			res, err := e.sh.run(ctx, command{
				name:       "kubectl",
				args:       []string{"--context=" + c.Context, "-n", systemNamespace, "logs", workload, "--all-containers", "--tail=5000"},
				omitOutput: true,
			})
			if err != nil {
				continue
			}
			e.WriteArtifact(t, fmt.Sprintf("logs/cluster-%s-%s.log", c.Key, strings.ReplaceAll(workload, "/", "-")), res.Stdout)
		}
	}
}

// Projects returns all GCP projects participating in the test run.
func (e *Env) Projects() []string {
	if e.cfg.secondaryProject != "" {
		return []string{e.cfg.project, e.cfg.secondaryProject}
	}
	return []string{e.cfg.project}
}

// SecondaryProject returns the secondary GCP project if configured.
func (e *Env) SecondaryProject() string {
	return e.cfg.secondaryProject
}

// HubCluster returns the GitOps hub cluster if configured.
func (e *Env) HubCluster() *Cluster {
	return e.hubCluster
}

// AllClusters returns the test clusters and the hub cluster if present.
func (e *Env) AllClusters() []*Cluster {
	all := []*Cluster{e.clusters[0], e.clusters[1]}
	if e.hubCluster != nil {
		all = append(all, e.hubCluster)
	}
	return all
}

// Namespaces returns the configured namespaces for namespaced mode.
func (e *Env) Namespaces() []string {
	return e.cfg.namespaces
}

// ProjectNumberFor returns the project number for a specific project.
func (e *Env) ProjectNumberFor(project string) string {
	if e.projectNumbers != nil && e.projectNumbers[project] != "" {
		return e.projectNumbers[project]
	}
	return e.projectNumber
}

// PrivateEndpoint returns the private IP endpoint of the cluster control plane.
func (e *Env) PrivateEndpoint(ctx context.Context, c *Cluster) (string, error) {
	res, err := e.gcloud(ctx, "container", "clusters", "describe", c.Name,
		"--project="+c.Project, "--location="+c.Region,
		"--format=value(privateClusterConfig.privateEndpoint)")
	if err == nil && strings.TrimSpace(res.Stdout) != "" {
		return strings.TrimSpace(res.Stdout), nil
	}
	res, err = e.gcloud(ctx, "container", "clusters", "describe", c.Name,
		"--project="+c.Project, "--location="+c.Region,
		"--format=value(endpoint)")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(res.Stdout), nil
}
