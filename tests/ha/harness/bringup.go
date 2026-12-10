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
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// requiredAPIs must be enabled in the project. The run enables none: enabling an API changes
// the project for good.
var requiredAPIs = []string{
	"artifactregistry.googleapis.com",
	"cloudresourcemanager.googleapis.com",
	"compute.googleapis.com",
	"container.googleapis.com",
	"iam.googleapis.com",
	"iamcredentials.googleapis.com",
	"logging.googleapis.com",
	"monitoring.googleapis.com",
	"pubsub.googleapis.com",
	"storage.googleapis.com",
}

// managerRoles are the roles of the service accounts that Config Connector runs as. They
// cover the kinds in the test resources.
var managerRoles = []string{
	"roles/monitoring.editor",
	"roles/pubsub.admin",
	"roles/storage.admin",
}

// componentImages are the images that the operator and `ha setup` deploy. The build names
// them so, and the operator finds them under its image prefix by these names.
var componentImages = []string{
	"controller",
	"deletiondefender",
	"krmsyncer",
	"multiclusterlease",
	"operator",
	"recorder",
	"unmanageddetector",
	"webhook",
}

// ErrBusy means that another HA run uses the project.
var ErrBusy = errors.New("project busy")

// lockOwner returns the run that holds the project's lock, or "" when nobody does.
//
// The lock is a bucket with a fixed name. Bucket names are unique, so only one run can create
// it. The lock is needed because `ha setup` creates service accounts with fixed names: two
// runs in one project would share them, and the first to finish would delete them.
func (e *Env) lockOwner(ctx context.Context) (string, error) {
	var bucket struct {
		Labels      map[string]string `json:"labels"`
		TimeCreated string            `json:"timeCreated"`
	}
	status, err := e.api(ctx, "GET", "https://storage.googleapis.com/storage/v1/b/"+e.lockBucket()+"?fields=labels,timeCreated", nil, &bucket)
	if status == 404 {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("reading the lock gs://%s: %w", e.lockBucket(), err)
	}
	owner := bucket.Labels["run"]
	if owner == "" {
		owner = "an unnamed run"
	}
	return owner, nil
}

// CreateBucket creates a bucket that leaves nothing behind when it is deleted: with soft
// delete off, deleted objects and the deleted bucket are gone at once. It reports whether the
// bucket existed already.
func (e *Env) CreateBucket(ctx context.Context, name string) (existed bool, err error) {
	body := map[string]any{
		"name":     name,
		"location": "US",
		"labels":   map[string]string{"purpose": purposeLabel, "run": e.cfg.runID},
		"iamConfiguration": map[string]any{
			"uniformBucketLevelAccess": map[string]any{"enabled": true},
			"publicAccessPrevention":   "enforced",
		},
		"softDeletePolicy": map[string]any{"retentionDurationSeconds": "0"},
	}
	status, err := e.api(ctx, "POST", "https://storage.googleapis.com/storage/v1/b?project="+e.cfg.project, body, nil)
	if status == 409 {
		return true, nil
	}
	return false, err
}

// Preflight checks that the run can start, records the state of the project and takes the
// project's lock. It returns ErrBusy when another HA run uses the project.
func (e *Env) Preflight(ctx context.Context, t *testing.T) error {
	tools := []string{"gcloud", "kubectl", "gke-gcloud-auth-plugin", "docker"}
	for _, tool := range tools {
		if _, err := exec.LookPath(tool); err != nil {
			return fmt.Errorf("%s is not installed: %w", tool, err)
		}
	}

	res, err := e.gcloud(ctx, "projects", "describe", e.cfg.project, "--format=value(projectNumber)")
	if err != nil {
		return err
	}
	e.projectNumber = strings.TrimSpace(res.Stdout)

	res, err = e.gcloud(ctx, "services", "list", "--enabled", "--project="+e.cfg.project, "--format=value(config.name)")
	if err != nil {
		return err
	}
	enabled := toSet(nonEmptyLines(res.Stdout))
	var missing []string
	for _, api := range requiredAPIs {
		if !enabled[api] {
			missing = append(missing, api)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("these APIs are not enabled in %s: %s. The run does not enable APIs; enable them, or use another project", e.cfg.project, strings.Join(missing, ", "))
	}

	owner, err := e.lockOwner(ctx)
	if err != nil {
		return err
	}
	switch owner {
	case e.cfg.runID:
		// An earlier invocation of this run took the lock.
		e.ownsLock = true
		t.Logf("continuing run %s: it holds the lock gs://%s", e.cfg.runID, e.lockBucket())
		return nil
	case "":
	default:
		return fmt.Errorf("%w: run %s holds the lock gs://%s", ErrBusy, owner, e.lockBucket())
	}

	// Runs that do not know the lock, such as a setup by hand, show by what they create. The
	// lists are filtered here and not by gcloud: a gcloud filter that matches nothing by
	// mistake would let the run start in a project that is in use.
	res, err = e.gcloud(ctx, "container", "clusters", "list", "--project="+e.cfg.project, "--format=value(name)")
	if err != nil {
		return err
	}
	var clusters []string
	for _, name := range nonEmptyLines(res.Stdout) {
		if strings.HasPrefix(name, "kcc-ha-") {
			clusters = append(clusters, name)
		}
	}
	if len(clusters) > 0 {
		return fmt.Errorf("%w: clusters of another HA run exist: %s", ErrBusy, strings.Join(clusters, ", "))
	}
	accounts, err := e.serviceAccounts(ctx)
	if err != nil {
		return err
	}
	for _, account := range e.ownAccounts() {
		if accounts[account] {
			return fmt.Errorf("%w: the service account %s exists; `ha setup` creates it, so an HA group is set up in this project", ErrBusy, account)
		}
	}

	state, err := e.readProjectState(ctx)
	if err != nil {
		return err
	}
	if err := e.saveState(state); err != nil {
		return err
	}

	existed, err := e.CreateBucket(ctx, e.lockBucket())
	if err != nil {
		return fmt.Errorf("taking the lock gs://%s: %w", e.lockBucket(), err)
	}
	if existed {
		return fmt.Errorf("%w: another run took the lock gs://%s a moment ago", ErrBusy, e.lockBucket())
	}
	e.ownsLock = true
	t.Logf("took the lock gs://%s", e.lockBucket())
	return nil
}

// CreateRegistry creates the run's image repository and lets the clusters' nodes pull from it.
func (e *Env) CreateRegistry(ctx context.Context) error {
	project := "--project=" + e.cfg.project
	location := "--location=" + registryLocation
	if _, err := e.gcloud(ctx, "artifacts", "repositories", "describe", e.registryRepo(), project, location, "--format=value(name)"); err != nil {
		if _, err := e.gcloud(ctx, "artifacts", "repositories", "create", e.registryRepo(), project, location,
			"--repository-format=docker",
			"--description=temporary: Config Connector HA end-to-end run "+e.cfg.runID,
			"--labels="+e.labels()); err != nil {
			return err
		}
	}
	// The nodes run as the project's default compute service account. The grant is on the
	// repository, so it goes away with it.
	return e.gcloudIAM(ctx, "artifacts", "repositories", "add-iam-policy-binding", e.registryRepo(), project, location,
		"--member=serviceAccount:"+e.projectNumber+"-compute@developer.gserviceaccount.com",
		"--role=roles/artifactregistry.reader")
}

// StartClusters asks GKE to create the two clusters and does not wait for them.
func (e *Env) StartClusters(ctx context.Context) error {
	for _, c := range e.clusters {
		if status, err := e.clusterStatus(ctx, c); err != nil {
			return err
		} else if status != "" {
			continue
		}
		if _, err := e.gcloud(ctx, "container", "clusters", "create", c.Name,
			"--project="+e.cfg.project,
			"--location="+c.Region,
			"--num-nodes=1",
			"--machine-type=e2-standard-4",
			"--disk-type=pd-balanced",
			"--disk-size=50",
			"--network=default",
			"--enable-ip-alias",
			"--workload-pool="+e.cfg.project+".svc.id.goog",
			"--release-channel=regular",
			"--logging=NONE",
			"--monitoring=NONE",
			"--no-enable-managed-prometheus",
			"--labels="+e.labels(),
			"--async"); err != nil {
			return err
		}
	}
	return nil
}

// clusterStatus returns GKE's status of a cluster, or "" when the cluster does not exist.
func (e *Env) clusterStatus(ctx context.Context, c *Cluster) (string, error) {
	res, err := e.gcloud(ctx, "container", "clusters", "list", "--project="+e.cfg.project, "--filter=name="+c.Name, "--format=value(status)")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(res.Stdout), nil
}

// WaitForClusters waits until both clusters run and writes their credentials to the run's kubeconfig.
func (e *Env) WaitForClusters(ctx context.Context, t *testing.T) error {
	for _, c := range e.clusters {
		err := Poll(ctx, t, "cluster "+c.Name, 40*time.Minute, 20*time.Second, func() (bool, string, error) {
			status, err := e.clusterStatus(ctx, c)
			if err != nil {
				return false, "", err
			}
			switch status {
			case "RUNNING":
				return true, status, nil
			case "ERROR", "DEGRADED":
				return false, status, fmt.Errorf("cluster %s is %s", c.Name, status)
			case "":
				return false, "not found", nil
			}
			return false, status, nil
		})
		if err != nil {
			return err
		}
	}
	return e.getCredentials(ctx)
}

// getCredentials writes the credentials of the clusters that run to the run's kubeconfig.
func (e *Env) getCredentials(ctx context.Context) error {
	for _, c := range e.clusters {
		status, err := e.clusterStatus(ctx, c)
		if err != nil {
			return err
		}
		if status != "RUNNING" {
			continue
		}
		if _, err := e.gcloud(ctx, "container", "clusters", "get-credentials", c.Name, "--project="+e.cfg.project, "--location="+c.Region); err != nil {
			return err
		}
		// The first call fetches a token for the cluster. Make it here, one cluster after the
		// other, and not from the steps that work on both clusters at once.
		if _, err := e.kubectl(ctx, c, "get", "namespaces", "--request-timeout=30s"); err != nil {
			return err
		}
	}
	return nil
}

// serviceAccounts returns the emails of the project's service accounts.
func (e *Env) serviceAccounts(ctx context.Context) (map[string]bool, error) {
	res, err := e.gcloud(ctx, "iam", "service-accounts", "list", "--project="+e.cfg.project, "--format=value(email)")
	if err != nil {
		return nil, err
	}
	return toSet(nonEmptyLines(res.Stdout)), nil
}

// CreateIdentities creates one service account per cluster for Config Connector to run as.
func (e *Env) CreateIdentities(ctx context.Context) error {
	project := "--project=" + e.cfg.project
	existing, err := e.serviceAccounts(ctx)
	if err != nil {
		return err
	}
	for _, c := range e.clusters {
		if existing[c.GSA] {
			continue
		}
		if _, err := e.gcloud(ctx, "iam", "service-accounts", "create", c.Name, project,
			"--display-name=temporary: Config Connector on "+c.Name,
			"--description=Config Connector HA end-to-end run "+e.cfg.runID+". Safe to delete."); err != nil {
			return err
		}
	}
	for _, c := range e.clusters {
		for _, role := range managerRoles {
			if err := e.gcloudIAM(ctx, "projects", "add-iam-policy-binding", e.cfg.project,
				"--member=serviceAccount:"+c.GSA, "--role="+role, "--condition=None"); err != nil {
				return err
			}
		}
		if err := e.gcloudIAM(ctx, "iam", "service-accounts", "add-iam-policy-binding", c.GSA, project,
			"--role=roles/iam.workloadIdentityUser",
			fmt.Sprintf("--member=serviceAccount:%s.svc.id.goog[%s/%s]", e.cfg.project, systemNamespace, managerKSA)); err != nil {
			return err
		}
	}
	return nil
}

var sidecarImagePattern = regexp.MustCompile(`image:\s*(\S+/prometheus-to-sd:\S+)`)

// sidecarImage returns the image of the metrics sidecar that the operator's manifests name.
// Config Connector does not build it, so the run copies it into its repository.
func (e *Env) sidecarImage() (string, error) {
	path := filepath.Join(e.cfg.repoRoot, "operator", "config", "channels", "cluster-workload-identity", "manager_sidecar_patch.yaml")
	content, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	match := sidecarImagePattern.FindSubmatch(content)
	if match == nil {
		return "", fmt.Errorf("%s names no prometheus-to-sd image", path)
	}
	return string(match[1]), nil
}

// PublishImages builds the images of the commit under test and pushes them to the run's
// repository. With envPrebuiltImages it pushes images that are in the local Docker daemon.
func (e *Env) PublishImages(ctx context.Context, t *testing.T) error {
	docker := func(timeout time.Duration, args ...string) error {
		_, err := e.sh.run(ctx, command{name: "docker", args: args, timeout: timeout})
		return err
	}

	if e.cfg.prebuiltImages == "" {
		// The operator's manifests name the images by the version in version/VERSION.
		//
		// The build runs with the caller's Docker configuration, not with the run's own:
		// Docker keeps its plugins and its builders there. The run's own configuration only
		// holds the login to the registry.
		args := []string{"-u", "DOCKER_CONFIG"}
		if own, ok := os.LookupEnv("DOCKER_CONFIG"); ok {
			args = []string{"DOCKER_CONFIG=" + own}
		}
		build := command{
			name:       "env",
			args:       append(args, "IMAGE_PREFIX="+e.imagePrefix(), "IMAGE_TAG="+e.cfg.version, filepath.Join(e.cfg.repoRoot, "dev", "tasks", "build-images")),
			timeout:    2 * time.Hour,
			omitOutput: true,
		}
		start := time.Now()
		res, err := e.sh.run(ctx, build)
		e.WriteArtifact(t, "build-images.log", res.Stdout+res.Stderr)
		if err != nil {
			return err
		}
		t.Logf("built the images in %s", time.Since(start).Round(time.Second))
	} else {
		for _, name := range componentImages {
			if err := docker(time.Minute, "tag", e.cfg.prebuiltImages+name+":"+e.cfg.version, e.Image(name)); err != nil {
				return err
			}
		}
	}
	pushed := make([]string, 0, len(componentImages)+1)
	for _, name := range componentImages {
		pushed = append(pushed, e.Image(name))
	}

	sidecar, err := e.sidecarImage()
	if err != nil {
		return err
	}
	sidecarCopy := e.imagePrefix() + sidecar[strings.LastIndex(sidecar, "/")+1:]
	hadSidecar := docker(time.Minute, "image", "inspect", "--format={{.Id}}", sidecar) == nil
	if !hadSidecar {
		if err := docker(10*time.Minute, "pull", "--quiet", sidecar); err != nil {
			return err
		}
	}
	if err := docker(time.Minute, "tag", sidecar, sidecarCopy); err != nil {
		return err
	}
	pushed = append(pushed, sidecarCopy)

	token, err := e.freshAccessToken(ctx)
	if err != nil {
		return err
	}
	login := command{name: "docker", args: []string{"login", "--username=oauth2accesstoken", "--password-stdin", "https://" + registryHost}, stdin: token, omitOutput: true}
	if _, err := e.sh.run(ctx, login); err != nil {
		return err
	}
	start := time.Now()
	for _, image := range pushed {
		if err := docker(20*time.Minute, "push", "--quiet", image); err != nil {
			return err
		}
	}
	t.Logf("pushed %d images to %s in %s", len(pushed), e.imagePrefix(), time.Since(start).Round(time.Second))
	if err := docker(time.Minute, "logout", "https://"+registryHost); err != nil {
		return err
	}

	// The pushed names are only needed in the repository. Remove them from the local daemon.
	if err := docker(5*time.Minute, append([]string{"image", "rm"}, pushed...)...); err != nil {
		return err
	}
	if !hadSidecar {
		return docker(time.Minute, "image", "rm", sidecar)
	}
	return nil
}

// RenderOperator returns the operator's manifest with the run's operator image and
// --image-prefix flag. It builds from operator/config/default on a temporary copy so the
// checkout stays clean.
func (e *Env) RenderOperator(ctx context.Context) (string, error) {
	dir := filepath.Join(e.workDir, "operator-config")
	if err := os.RemoveAll(dir); err != nil {
		return "", err
	}
	if err := os.CopyFS(dir, os.DirFS(filepath.Join(e.cfg.repoRoot, "operator", "config"))); err != nil {
		return "", err
	}
	template, err := os.ReadFile(filepath.Join(dir, "manager", "manager_image_patch_template.yaml"))
	if err != nil {
		return "", err
	}
	patch := strings.ReplaceAll(string(template), "IMAGE_URL", e.Image("operator"))
	if err := os.WriteFile(filepath.Join(dir, "manager", "manager_image_patch.yaml"), []byte(patch), 0o644); err != nil {
		return "", err
	}

	overlayDir := filepath.Join(dir, "ha-overlay")
	if err := os.MkdirAll(overlayDir, 0o755); err != nil {
		return "", err
	}
	overlay := fmt.Sprintf(`apiVersion: kustomize.config.k8s.io/v1beta1
kind: Kustomization
resources:
- ../default
patches:
- target:
    kind: StatefulSet
    name: configconnector-operator
  patch: |-
    - op: add
      path: /spec/template/spec/containers/0/args/-
      value: --image-prefix=%s
`, e.imagePrefix())
	if err := os.WriteFile(filepath.Join(overlayDir, "kustomization.yaml"), []byte(overlay), 0o644); err != nil {
		return "", err
	}

	res, err := e.sh.run(ctx, command{name: "kubectl", args: []string{"kustomize", overlayDir}, omitOutput: true})
	if err != nil {
		return "", err
	}
	manifest := res.Stdout
	if !strings.Contains(manifest, "image: "+e.Image("operator")) {
		return "", fmt.Errorf("the operator's manifest does not name the image %s", e.Image("operator"))
	}
	if !strings.Contains(manifest, "--image-prefix="+e.imagePrefix()) {
		return "", fmt.Errorf("the operator's manifest does not pass --image-prefix=%s", e.imagePrefix())
	}
	return manifest, nil
}

// InstallConfigConnector installs the operator and Config Connector in cluster mode on one
// cluster and waits until Config Connector runs.
func (e *Env) InstallConfigConnector(ctx context.Context, t *testing.T, c *Cluster, operator string) error {
	if err := e.KubectlApply(ctx, c, operator, "--server-side"); err != nil {
		return err
	}
	if _, err := e.kubectl(ctx, c, "-n", operatorNamespace, "rollout", "status", "statefulset/configconnector-operator", "--timeout=10m"); err != nil {
		return err
	}
	if _, err := e.kubectl(ctx, c, "wait", "--for=condition=Established", "crd/configconnectors.core.cnrm.cloud.google.com", "--timeout=2m"); err != nil {
		return err
	}

	configConnector := fmt.Sprintf(`apiVersion: core.cnrm.cloud.google.com/v1beta1
kind: ConfigConnector
metadata:
  name: %s
spec:
  mode: cluster
  googleServiceAccount: %q
  stateIntoSpec: Absent
---
apiVersion: v1
kind: Namespace
metadata:
  name: %s
  annotations:
    cnrm.cloud.google.com/project-id: %s
`, configConnectorObj, c.GSA, testNamespace, e.cfg.project)
	if err := e.KubectlApply(ctx, c, configConnector, "--server-side"); err != nil {
		return err
	}

	err := Poll(ctx, t, "Config Connector on "+c.Name, 15*time.Minute, 10*time.Second, func() (bool, string, error) {
		managers, err := e.managers(ctx, c)
		if err != nil || len(managers) == 0 {
			// The operator creates the namespace and the manager a moment after it starts.
			return false, "no manager yet", nil
		}
		for _, m := range managers {
			if m.Status.ReadyReplicas < 1 {
				return false, fmt.Sprintf("manager %s has no ready pod", m.Name), nil
			}
		}
		return true, "manager ready", nil
	})
	if err != nil {
		return err
	}
	if _, err := e.kubectl(ctx, c, "-n", systemNamespace, "rollout", "status", "deployment/cnrm-webhook-manager", "--timeout=10m"); err != nil {
		return err
	}
	crds := []string{"wait", "--for=condition=Established", "--timeout=10m"}
	for _, r := range testResources {
		crds = append(crds, "crd/"+r.crd)
	}
	_, err = e.kubectl(ctx, c, crds...)
	return err
}
