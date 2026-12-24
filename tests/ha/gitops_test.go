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

package ha_test

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/GoogleCloudPlatform/k8s-config-connector/tests/ha/harness"
)

// TestGitOps runs the HA commands in namespaced mode (3 namespaces) with shared-VPC PrivateIP
// across two private GKE clusters plus a hub cluster running Gitea, Argo CD, and OSS Config Sync.
func TestGitOps(t *testing.T) {
	ctx := context.Background()

	gitopsNamespaces := []string{"gitops-ns-1", "gitops-ns-2", "gitops-ns-3"}
	e := harness.NewEnv(t,
		harness.WithExtraAPIs("bigqueryconnection.googleapis.com"),
		harness.WithExtraManagerRoles("roles/bigquery.connectionAdmin"),
		harness.WithPrivateClusters(),
		harness.WithNetworkTopology(harness.TopologySharedVPC),
		harness.WithHubCluster(),
		harness.WithNamespaces(gitopsNamespaces...),
	)
	s := harness.NewSteps(t)
	started := time.Now()

	if e.HasPhase(harness.PhaseBringup) {
		bringUpGitOps(ctx, e, s)
	} else {
		s.Assume("bringup/")
		if err := e.Resume(ctx, t); err != nil {
			t.Fatal(err)
		}
	}

	if e.HasPhase(harness.PhaseChecks) {
		checkGitOps(ctx, e, s, started, gitopsNamespaces)
		e.CollectEvidence(ctx, t)
	}

	if e.HasPhase(harness.PhaseTeardown) {
		tearDown(ctx, e, s)
	}
}

func bringUpGitOps(ctx context.Context, e *harness.Env, s *harness.Steps) {
	s.Run("bringup/preflight", nil, func(t *testing.T) {
		err := e.Preflight(ctx, t)
		if errors.Is(err, harness.ErrBusy) {
			t.Skipf("%v. This run created nothing.", err)
		}
		if err != nil {
			t.Fatal(err)
		}
	})
	s.Run("bringup/networking", []string{"bringup/preflight"}, func(t *testing.T) {
		if err := e.CreateNetworking(ctx); err != nil {
			t.Fatal(err)
		}
	})
	s.Run("bringup/registry", []string{"bringup/preflight"}, func(t *testing.T) {
		if err := e.CreateRegistry(ctx); err != nil {
			t.Fatal(err)
		}
	})
	s.Run("bringup/images", []string{"bringup/registry"}, func(t *testing.T) {
		if err := e.PublishImages(ctx, t); err != nil {
			t.Fatal(err)
		}
	})
	s.Run("bringup/clusters-start", []string{"bringup/networking"}, func(t *testing.T) {
		if err := e.StartClusters(ctx); err != nil {
			t.Fatal(err)
		}
	})
	s.Run("bringup/clusters-ready", []string{"bringup/clusters-start"}, func(t *testing.T) {
		if err := e.WaitForClusters(ctx, t); err != nil {
			t.Fatal(err)
		}
	})
	s.Run("bringup/identities", []string{"bringup/clusters-ready"}, func(t *testing.T) {
		if err := e.CreateIdentities(ctx); err != nil {
			t.Fatal(err)
		}
	})
	s.Run("bringup/hub-tooling", []string{"bringup/clusters-ready"}, func(t *testing.T) {
		hub := e.HubCluster()
		if hub == nil {
			t.Fatal("hub cluster not configured")
		}
		// 1. Deploy Gitea on the hub cluster with an Internal LoadBalancer Service in the shared VPC
		giteaYaml := `apiVersion: v1
kind: Namespace
metadata:
  name: gitops-system
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: gitea
  namespace: gitops-system
spec:
  replicas: 1
  selector:
    matchLabels:
      app: gitea
  template:
    metadata:
      labels:
        app: gitea
    spec:
      containers:
      - name: gitea
        image: gitea/gitea:1.22.0
        ports:
        - containerPort: 3000
        env:
        - name: GITEA__security__INSTALL_LOCK
          value: "true"
        - name: GITEA__service__DISABLE_REGISTRATION
          value: "true"
---
apiVersion: v1
kind: Service
metadata:
  name: gitea
  namespace: gitops-system
  annotations:
    networking.gke.io/load-balancer-type: "Internal"
    networking.gke.io/internal-load-balancer-allow-global-access: "true"
spec:
  type: LoadBalancer
  selector:
    app: gitea
  ports:
  - name: http
    port: 3000
    targetPort: 3000
`
		if err := e.KubectlApply(ctx, hub, giteaYaml); err != nil {
			t.Fatalf("deploying gitea to hub cluster: %v", err)
		}
		if _, err := e.Kubectl(ctx, hub, "-n", "gitops-system", "rollout", "status", "deployment/gitea", "--timeout=5m"); err != nil {
			t.Fatalf("gitea rollout on hub failed: %v", err)
		}

		// Wait for Gitea Internal LoadBalancer IP
		var giteaILBIP string
		err := harness.Poll(ctx, t, "Gitea Internal LoadBalancer IP", 5*time.Minute, 5*time.Second, func() (bool, string, error) {
			res, err := e.Kubectl(ctx, hub, "-n", "gitops-system", "get", "service", "gitea", "-o", "jsonpath={.status.loadBalancer.ingress[0].ip}")
			if err != nil {
				return false, "", err
			}
			ip := strings.TrimSpace(res.Stdout)
			if ip != "" {
				giteaILBIP = ip
				return true, "ILB IP=" + ip, nil
			}
			return false, "waiting for ILB IP", nil
		})
		if err != nil {
			t.Fatalf("Gitea Internal LoadBalancer did not get an IP: %v", err)
		}
		t.Logf("Gitea available via Internal LoadBalancer at %s:3000", giteaILBIP)

		// Wait for Gitea /api/healthz endpoint to return HTTP 200
		err = harness.Poll(ctx, t, "Gitea healthz", 2*time.Minute, 3*time.Second, func() (bool, string, error) {
			res, err := e.Kubectl(ctx, hub, "-n", "gitops-system", "exec", "deployment/gitea", "--", "curl", "-s", "-o", "/dev/null", "-w", "%{http_code}", "http://127.0.0.1:3000/api/healthz")
			if err != nil {
				return false, "gitea not ready: " + err.Error(), nil
			}
			code := strings.TrimSpace(res.Stdout)
			return code == "200", "http_code=" + code, nil
		})
		if err != nil {
			t.Fatalf("Gitea health check failed: %v", err)
		}

		// Create Gitea admin user as git user
		createUserCmd := `su-exec git gitea admin user create --username giteaadmin --password password123 --email admin@example.com --admin --must-change-password=false`
		res, err := e.Kubectl(ctx, hub, "-n", "gitops-system", "exec", "deployment/gitea", "--", "sh", "-c", createUserCmd)
		if err != nil && !strings.Contains(res.Stdout+res.Stderr, "user already exists") {
			t.Fatalf("creating gitea admin user: %v\n%s", err, res.Stdout+res.Stderr)
		}

		// Create Gitea repository
		createRepoCmd := `curl -s -k -X POST -H "Content-Type: application/json" -d '{"name":"ha-gitops","private":false,"auto_init":true}' -u giteaadmin:password123 -w "%{http_code}" http://127.0.0.1:3000/api/v1/user/repos`
		res, err = e.Kubectl(ctx, hub, "-n", "gitops-system", "exec", "deployment/gitea", "--", "sh", "-c", createRepoCmd)
		if err != nil {
			t.Fatalf("creating gitea repo: %v", err)
		}
		code := strings.TrimSpace(res.Stdout)
		if len(code) >= 3 {
			code = code[len(code)-3:]
		}
		if code != "201" && code != "409" {
			t.Fatalf("creating gitea repo returned HTTP %s: %s", code, res.Stdout)
		}

		// Initialize argocd/ and configsync/ placeholder files so Application and RootSync start clean
		initRepoCmd := `set -e
git config --global user.email "gitops@example.com"
git config --global user.name "GitOps Bot"
rm -rf /tmp/gitops-init && mkdir -p /tmp/gitops-init && cd /tmp/gitops-init
git clone http://giteaadmin:password123@127.0.0.1:3000/giteaadmin/ha-gitops.git .
mkdir -p argocd configsync
touch argocd/.gitkeep configsync/.gitkeep
git add -A
if ! git diff --cached --quiet; then
  git commit -m "chore: initialize gitops directories"
  git push origin main
fi
`
		if _, err := e.Kubectl(ctx, hub, "-n", "gitops-system", "exec", "deployment/gitea", "--", "sh", "-c", initRepoCmd); err != nil {
			t.Fatalf("initializing gitea placeholder files: %v", err)
		}

		// 2. Install full Argo CD release manifest on the hub cluster
		nsArgo := `apiVersion: v1
kind: Namespace
metadata:
  name: argocd
`
		if err := e.KubectlApply(ctx, hub, nsArgo); err != nil {
			t.Fatalf("creating argocd namespace on hub: %v", err)
		}
		if _, err := e.Kubectl(ctx, hub, "apply", "-n", "argocd", "-f", "https://raw.githubusercontent.com/argoproj/argo-cd/v2.10.4/manifests/install.yaml"); err != nil {
			t.Fatalf("installing Argo CD release manifest on hub: %v", err)
		}
		if _, err := e.Kubectl(ctx, hub, "-n", "argocd", "rollout", "status", "deployment/argocd-repo-server", "--timeout=5m"); err != nil {
			t.Fatalf("argocd-repo-server rollout failed: %v", err)
		}
		if _, err := e.Kubectl(ctx, hub, "-n", "argocd", "rollout", "status", "deployment/argocd-server", "--timeout=5m"); err != nil {
			t.Fatalf("argocd-server rollout failed: %v", err)
		}
		if _, err := e.Kubectl(ctx, hub, "-n", "argocd", "rollout", "status", "statefulset/argocd-application-controller", "--timeout=5m"); err != nil {
			t.Fatalf("argocd-application-controller rollout failed: %v", err)
		}

		// Register clusters a and b in Argo CD over their PrivateIP endpoints
		for _, c := range e.Clusters() {
			adminRBAC := `apiVersion: v1
kind: ServiceAccount
metadata:
  name: argocd-manager
  namespace: kube-system
---
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRoleBinding
metadata:
  name: argocd-manager-binding
roleRef:
  apiGroup: rbac.authorization.k8s.io
  kind: ClusterRole
  name: cluster-admin
subjects:
- kind: ServiceAccount
  name: argocd-manager
  namespace: kube-system
---
apiVersion: v1
kind: Secret
metadata:
  name: argocd-manager-token
  namespace: kube-system
  annotations:
    kubernetes.io/service-account.name: argocd-manager
type: kubernetes.io/service-account-token
`
			if err := e.KubectlApply(ctx, c, adminRBAC); err != nil {
				t.Fatalf("creating argocd admin SA on %s: %v", c.Key, err)
			}

			var token string
			err := harness.Poll(ctx, t, "argocd-manager-token on "+c.Key, 2*time.Minute, 2*time.Second, func() (bool, string, error) {
				tokRes, err := e.Kubectl(ctx, c, "-n", "kube-system", "get", "secret", "argocd-manager-token", "-o", "jsonpath={.data.token}")
				if err != nil {
					return false, "", err
				}
				tokBytes, err := base64.StdEncoding.DecodeString(strings.TrimSpace(tokRes.Stdout))
				if err == nil && len(tokBytes) > 0 {
					token = string(tokBytes)
					return true, "got token", nil
				}
				return false, "waiting for token", nil
			})
			if err != nil {
				t.Fatalf("fetching argocd token on %s: %v", c.Key, err)
			}

			ep, err := e.PrivateEndpoint(ctx, c)
			if err != nil {
				t.Fatalf("getting private endpoint of %s: %v", c.Key, err)
			}

			clusterSecret := fmt.Sprintf(`apiVersion: v1
kind: Secret
metadata:
  name: cluster-%s
  namespace: argocd
  labels:
    argocd.argoproj.io/secret-type: cluster
type: Opaque
stringData:
  name: %q
  server: "https://%s"
  config: |
    {"bearerToken":%q,"tlsClientConfig":{"insecure":true}}
`, c.Key, c.Key, ep, token)
			if err := e.KubectlApply(ctx, hub, clusterSecret); err != nil {
				t.Fatalf("registering cluster %s in Argo CD: %v", c.Key, err)
			}

			// Create Argo CD Application targeting gitops-ns-2 (e.Namespaces()[1])
			argoApp := fmt.Sprintf(`apiVersion: argoproj.io/v1alpha1
kind: Application
metadata:
  name: ha-gitops-%s
  namespace: argocd
spec:
  project: default
  source:
    repoURL: http://%s:3000/giteaadmin/ha-gitops.git
    targetRevision: main
    path: argocd
  destination:
    server: https://%s
    namespace: %s
  syncPolicy:
    automated:
      prune: true
      selfHeal: true
    syncOptions:
    - CreateNamespace=true
`, c.Key, giteaILBIP, ep, e.Namespaces()[1])
			if err := e.KubectlApply(ctx, hub, argoApp); err != nil {
				t.Fatalf("creating Argo CD Application for %s: %v", c.Key, err)
			}
		}

		// 3. Install OSS Config Sync on clusters a and b
		for _, c := range e.Clusters() {
			if _, err := e.Kubectl(ctx, c, "apply", "-f", "https://github.com/GoogleContainerTools/config-sync/releases/download/v1.17.0/config-sync-manifest.yaml"); err != nil {
				t.Fatalf("installing Config Sync on %s: %v", c.Key, err)
			}
			if _, err := e.Kubectl(ctx, c, "-n", "config-management-system", "rollout", "status", "deployment/reconciler-manager", "--timeout=5m"); err != nil {
				t.Fatalf("reconciler-manager rollout on %s failed: %v", c.Key, err)
			}

			// Create RootSync CR pointing to Gitea HTTP repo for Config Sync namespace
			rootSync := fmt.Sprintf(`apiVersion: configsync.gke.io/v1beta1
kind: RootSync
metadata:
  name: root-sync
  namespace: config-management-system
spec:
  sourceFormat: unstructured
  sourceType: git
  git:
    repo: http://%s:3000/giteaadmin/ha-gitops.git
    branch: main
    dir: configsync
    auth: none
    period: "15s"
`, giteaILBIP)
			if err := e.KubectlApply(ctx, c, rootSync); err != nil {
				t.Fatalf("creating RootSync on %s: %v", c.Key, err)
			}
		}
	})
	s.Run("bringup/config-connector", []string{"bringup/images", "bringup/clusters-ready", "bringup/identities"}, func(t *testing.T) {
		operator, err := e.RenderOperator(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if err := e.BothClusters(func(c *harness.Cluster) error { return e.InstallConfigConnector(ctx, t, c, operator) }); err != nil {
			t.Fatal(err)
		}
	})
}

// gitOpsUpdate specifies files to write or remove in Gitea repository.
type gitOpsUpdate struct {
	message      string
	files        map[string]string  // filepath relative to repo root -> content
	remove       []string           // filepaths to delete
	waitClusters []*harness.Cluster // if set, wait only on these clusters
}

// pushGitOps commits manifest updates into Gitea on the hub cluster and waits for Argo CD and Config Sync to apply the exact commit SHA.
func pushGitOps(ctx context.Context, t *testing.T, e *harness.Env, update gitOpsUpdate) error {
	hub := e.HubCluster()
	if hub == nil {
		return fmt.Errorf("hub cluster not configured")
	}

	var writeCommands []string
	touchesArgo := false
	touchesCS := false

	for path, content := range update.files {
		if strings.HasPrefix(path, "argocd/") {
			touchesArgo = true
		}
		if strings.HasPrefix(path, "configsync/") {
			touchesCS = true
		}
		e.AddResourceManifest(content)
		dir := path
		if idx := strings.LastIndex(path, "/"); idx != -1 {
			dir = path[:idx]
		}
		writeCommands = append(writeCommands, fmt.Sprintf("mkdir -p %q && cat << 'EOF' > %q\n%s\nEOF\n", dir, path, content))
	}
	for _, path := range update.remove {
		if strings.HasPrefix(path, "argocd/") {
			touchesArgo = true
		}
		if strings.HasPrefix(path, "configsync/") {
			touchesCS = true
		}
		writeCommands = append(writeCommands, fmt.Sprintf("rm -f %q\n", path))
	}

	script := fmt.Sprintf(`set -e
git config --global user.email "gitops@example.com"
git config --global user.name "GitOps Bot"
rm -rf /tmp/gitops-push && mkdir -p /tmp/gitops-push && cd /tmp/gitops-push
git clone http://giteaadmin:password123@127.0.0.1:3000/giteaadmin/ha-gitops.git .
%s
git add -A
git commit -m %q --allow-empty
git push origin main
git rev-parse HEAD
`, strings.Join(writeCommands, "\n"), update.message)

	res, err := e.Kubectl(ctx, hub, "-n", "gitops-system", "exec", "deployment/gitea", "--", "sh", "-c", script)
	if err != nil {
		return fmt.Errorf("committing to gitea: %w\n%s", err, res.Stdout+res.Stderr)
	}

	lines := strings.Fields(res.Stdout)
	if len(lines) == 0 {
		return fmt.Errorf("no commit SHA returned from git rev-parse HEAD: %s", res.Stdout)
	}
	pushedSHA := strings.TrimSpace(lines[len(lines)-1])
	t.Logf("GitOps pushed commit %s: %s", pushedSHA[:7], update.message)

	var clustersToWait []*harness.Cluster
	if len(update.waitClusters) > 0 {
		clustersToWait = update.waitClusters
	} else if leader := e.CurrentLeader(); leader != nil {
		// Wait on the leader first so sync-wave / depends-on resources reconcile and sync Ready=True to the standby.
		clustersToWait = []*harness.Cluster{leader, e.Other(leader)}
	} else {
		clustersToWait = []*harness.Cluster{e.Clusters()[0], e.Clusters()[1]}
	}

	// Trigger a hard refresh on all target Argo CD applications upfront so neither cluster waits
	// on Argo CD's default 3-minute reconciliation interval while the other is blocked on wave 0.
	// Refresh the standby first so wave-0 objects exist on the standby before the leader reconciles.
	if touchesArgo {
		refreshOrder := clustersToWait
		if len(update.waitClusters) == 0 {
			refreshOrder = e.ClustersStandbyFirst()
		}
		for _, c := range refreshOrder {
			appName := "ha-gitops-" + c.Key
			_, _ = e.Kubectl(ctx, hub, "-n", "argocd", "annotate", "application", appName, "argocd.argoproj.io/refresh=hard", "--overwrite")
		}
	}

	for _, c := range clustersToWait {
		if touchesArgo {
			appName := "ha-gitops-" + c.Key
			lastRefresh := time.Now()
			err := harness.Poll(ctx, t, "Argo CD application "+appName+" to sync "+pushedSHA[:7], 5*time.Minute, 5*time.Second, func() (bool, string, error) {
				res, err := e.Kubectl(ctx, hub, "-n", "argocd", "get", "application", appName, "-o", "jsonpath={.status.sync.status}|{.status.sync.revision}|{.status.operationState.phase}|{.status.conditions[*].message}")
				if err != nil {
					return false, "", err
				}
				parts := strings.SplitN(strings.TrimSpace(res.Stdout), "|", 4)
				status := parts[0]
				rev := ""
				if len(parts) > 1 {
					rev = parts[1]
				}
				phase := ""
				if len(parts) > 2 {
					phase = parts[2]
				}
				conds := ""
				if len(parts) > 3 {
					conds = strings.TrimSpace(parts[3])
				}
				if status == "Synced" && rev == pushedSHA {
					return true, "Synced at " + pushedSHA[:7], nil
				}
				if rev != pushedSHA && time.Since(lastRefresh) >= 30*time.Second {
					_, _ = e.Kubectl(ctx, hub, "-n", "argocd", "annotate", "application", appName, "argocd.argoproj.io/refresh=hard", "--overwrite")
					lastRefresh = time.Now()
				}
				state := fmt.Sprintf("status=%s rev=%s phase=%s want %s", status, rev, phase, pushedSHA[:7])
				if conds != "" {
					state += " conditions=" + conds
				}
				return false, state, nil
			})
			if err != nil {
				return fmt.Errorf("waiting for Argo CD application %s sync: %w", appName, err)
			}
		}

		if touchesCS {
			err := harness.Poll(ctx, t, "Config Sync root-sync on "+c.Key+" to sync "+pushedSHA[:7], 5*time.Minute, 5*time.Second, func() (bool, string, error) {
				res, err := e.Kubectl(ctx, c, "-n", "config-management-system", "get", "rootsync", "root-sync", "-o", "jsonpath={.status.sync.commit},{.status.conditions[?(@.type==\"Syncing\")].status},{.status.sync.errorSummary.totalCount}")
				if err != nil {
					return false, "", err
				}
				parts := strings.Split(strings.TrimSpace(res.Stdout), ",")
				commit := parts[0]
				syncing := ""
				if len(parts) > 1 {
					syncing = parts[1]
				}
				errCount := "0"
				if len(parts) > 2 && parts[2] != "" {
					errCount = parts[2]
				}
				if commit == pushedSHA && syncing == "False" && (errCount == "0" || errCount == "") {
					return true, "Synced at " + pushedSHA[:7], nil
				}
				return false, fmt.Sprintf("commit=%s syncing=%s errors=%s want %s", commit, syncing, errCount, pushedSHA[:7]), nil
			})
			if err != nil {
				return fmt.Errorf("waiting for Config Sync root-sync on %s: %w", c.Key, err)
			}
		}
	}
	return nil
}

func checkGitOps(ctx context.Context, e *harness.Env, s *harness.Steps, started time.Time, namespaces []string) {
	var first *harness.Cluster
	var lastChange time.Time

	setupArgs := []string{
		"setup",
		"--leader-endpoint-type=PrivateIP",
		"--contexts=" + e.Contexts(),
		"--bucket=" + e.LeaseBucket(),
		"--mcl-image=" + e.Image("multiclusterlease"),
		"--syncer-image=" + e.Image("krmsyncer"),
	}

	s.Run("pre-setup/yaml-only", []string{"bringup/"}, func(t *testing.T) {
		res, err := e.HA(ctx, 2*time.Minute, append([]string{"setup", "--yaml-only"}, setupArgs[1:]...)...)
		if err != nil {
			t.Fatalf("--yaml-only failed: %v", err)
		}
		docs, err := harness.ParseYAMLDocuments(res.Stdout)
		if err != nil || len(docs) == 0 {
			t.Fatalf("expected non-empty YAML documents from --yaml-only, got: %v", err)
		}
	})

	s.Run("setup/run", []string{"pre-setup/yaml-only"}, func(t *testing.T) {
		if _, err := e.CreateBucket(ctx, e.LeaseBucket()); err != nil {
			t.Fatal(err)
		}
		begin := time.Now()
		res, err := e.HA(ctx, 25*time.Minute, setupArgs...)
		e.WriteArtifact(t, "ha-setup-gitops.txt", harness.Redact(res.Stdout+res.Stderr))
		if err != nil {
			t.Fatalf("`ha setup` failed after %s: %v", res.Duration, err)
		}
		if first, err = e.Leader(ctx); err != nil {
			t.Fatal(err)
		}
		e.Leads(first, begin)
		t.Logf("cluster %s leads", first.Key)
	})

	s.Run("setup/healthy", []string{"setup/run"}, func(t *testing.T) {
		took, err := e.WaitHealthy(ctx, t, first, healthyAfterCommand)
		if err != nil {
			t.Fatalf("not healthy: %v", err)
		}
		t.Logf("healthy %s after `ha setup`", took.Round(time.Second))
	})

	s.Run("setup/steady", []string{"setup/healthy"}, func(t *testing.T) {
		expectSteady(ctx, t, e, first)
	})

	s.Run("setup-again/run", []string{"setup/healthy"}, func(t *testing.T) {
		res, err := e.HA(ctx, 20*time.Minute, setupArgs...)
		if err != nil {
			t.Fatalf("repeat setup failed: %v", err)
		}
		t.Logf("repeat setup exited 0 after %s", res.Duration)
	})

	// Direct-applied StorageNotification, BigQueryConnectionConnection, and MonitoringGroup sync
	s.Run("resources/direct-applied-sync", []string{"setup/healthy"}, func(t *testing.T) {
		proj := e.Project()
		projNum := e.ProjectNumber(proj)
		// Ensure the project's Cloud Storage service agent exists before binding IAM to it
		// (fresh ephemeral projects do not have it provisioned until requested).
		if _, err := e.GCloud(ctx, "storage", "service-agent", "--project="+proj); err != nil {
			t.Fatalf("initializing Cloud Storage service agent: %v", err)
		}
		gcsServiceAgent := fmt.Sprintf("serviceAccount:service-%s@gs-project-accounts.iam.gserviceaccount.com", projNum)
		if err := e.GCloudIAM(ctx, "projects", "add-iam-policy-binding", proj,
			"--member="+gcsServiceAgent, "--role=roles/pubsub.publisher", "--condition=None"); err != nil {
			t.Fatalf("granting roles/pubsub.publisher to Cloud Storage service agent: %v", err)
		}

		manifest := fmt.Sprintf(`apiVersion: storage.cnrm.cloud.google.com/v1beta1
kind: StorageBucket
metadata:
  name: %s-direct-bkt
  namespace: %s
spec:
  location: US
  uniformBucketLevelAccess: true
  publicAccessPrevention: enforced
  softDeletePolicy:
    retentionDurationSeconds: 0
---
apiVersion: pubsub.cnrm.cloud.google.com/v1beta1
kind: PubSubTopic
metadata:
  name: %s-direct-topic
  namespace: %s
---
apiVersion: storage.cnrm.cloud.google.com/v1beta1
kind: StorageNotification
metadata:
  name: %s-direct-notif
  namespace: %s
spec:
  bucketRef:
    name: %s-direct-bkt
  topicRef:
    name: %s-direct-topic
  payloadFormat: JSON_API_V1
---
apiVersion: bigqueryconnection.cnrm.cloud.google.com/v1beta1
kind: BigQueryConnectionConnection
metadata:
  name: %s-direct-bqconn
  namespace: %s
spec:
  location: us
  projectRef:
    external: %s
  friendlyName: "temporary: %s connection"
  description: "temporary: %s connection"
  cloudResource: {}
---
apiVersion: monitoring.cnrm.cloud.google.com/v1beta1
kind: MonitoringGroup
metadata:
  name: %s-direct-grp
  namespace: %s
spec:
  displayName: "temporary: %s gitops group"
  filter: resource.metadata.name=has_substring("%s-nothing")
`, e.Marker(), namespaces[0], e.Marker(), namespaces[0], e.Marker(), namespaces[0], e.Marker(), e.Marker(), e.Marker(), namespaces[0], proj, e.Marker(), e.Marker(), e.Marker(), namespaces[0], e.Marker(), e.Marker())

		e.AddResourceManifest(manifest)
		for _, c := range e.ClustersStandbyFirst() {
			if err := e.KubectlApply(ctx, c, manifest); err != nil {
				t.Fatalf("applying direct resources: %v", err)
			}
		}
		// Allow up to 5 minutes for IAM propagation on the Cloud Storage service agent.
		var waiting []string
		err := harness.Poll(ctx, t, "the leader to reconcile the direct-applied objects", 5*time.Minute, 10*time.Second, func() (bool, string, error) {
			var err error
			if waiting, err = e.NotReconciled(ctx, first); err != nil {
				return false, "", err
			}
			return len(waiting) == 0, fmt.Sprintf("%d waiting", len(waiting)), nil
		})
		if err != nil {
			t.Fatalf("%v\n  %s", err, strings.Join(waiting, "\n  "))
		}
		expectSynced(ctx, t, e, first)
	})

	// GitOps reconciliation with explicit spec.resourceID (sync-wave in namespaces[1] and depends-on in namespaces[2])
	s.Run("resources/gitops-reconciled", []string{"resources/direct-applied-sync"}, func(t *testing.T) {
		argoManifest := fmt.Sprintf(`apiVersion: storage.cnrm.cloud.google.com/v1beta1
kind: StorageBucket
metadata:
  name: %s-gitops-bkt
  namespace: %s
  annotations:
    argocd.argoproj.io/sync-wave: "0"
spec:
  resourceID: "%s-gitops-bkt"
  location: US
  uniformBucketLevelAccess: true
  publicAccessPrevention: enforced
  softDeletePolicy:
    retentionDurationSeconds: 0
---
apiVersion: pubsub.cnrm.cloud.google.com/v1beta1
kind: PubSubTopic
metadata:
  name: %s-gitops-topic-dep
  namespace: %s
  annotations:
    argocd.argoproj.io/sync-wave: "1"
spec:
  resourceID: "%s-gitops-topic-dep"
`, e.Marker(), namespaces[1], e.Marker(), e.Marker(), namespaces[1], e.Marker())

		csManifest := fmt.Sprintf(`apiVersion: storage.cnrm.cloud.google.com/v1beta1
kind: StorageBucket
metadata:
  name: %s-cs-bkt
  namespace: %s
spec:
  resourceID: "%s-cs-bkt"
  location: US
  uniformBucketLevelAccess: true
  publicAccessPrevention: enforced
  softDeletePolicy:
    retentionDurationSeconds: 0
---
apiVersion: pubsub.cnrm.cloud.google.com/v1beta1
kind: PubSubTopic
metadata:
  name: %s-cs-topic-dep
  namespace: %s
  annotations:
    config.kubernetes.io/depends-on: "storage.cnrm.cloud.google.com/namespaces/%s/StorageBucket/%s-cs-bkt"
spec:
  resourceID: "%s-cs-topic-dep"
`, e.Marker(), namespaces[2], e.Marker(), e.Marker(), namespaces[2], namespaces[2], e.Marker(), e.Marker())

		if err := pushGitOps(ctx, t, e, gitOpsUpdate{
			message: "feat: add initial gitops resources with sync-wave and depends-on",
			files: map[string]string{
				"argocd/manifests.yaml":     argoManifest,
				"configsync/manifests.yaml": csManifest,
			},
		}); err != nil {
			t.Fatalf("pushing gitops commit: %v", err)
		}
		expectReconciled(ctx, t, e, first)
		expectSynced(ctx, t, e, first)
	})

	// Planned failover + Git-driven mutation
	s.Run("failover/planned-and-git-mutation", []string{"resources/gitops-reconciled"}, func(t *testing.T) {
		from := e.CurrentLeader()
		target := e.Other(from)
		begin := time.Now()
		res, err := e.HA(ctx, 20*time.Minute, "failover", "--contexts="+e.Contexts(), "--target-cluster="+target.Context)
		if err != nil {
			t.Fatalf("failover failed: %v", err)
		}
		t.Logf("failover succeeded: %s", strings.TrimSpace(res.Stdout))
		e.HandedOver(time.Now())
		e.Leads(target, begin)

		// Git-driven mutation: push commit to Gitea repo and reconcile updated label
		argoMutation := fmt.Sprintf(`apiVersion: storage.cnrm.cloud.google.com/v1beta1
kind: StorageBucket
metadata:
  name: %s-gitops-bkt
  namespace: %s
  labels:
    gitops-rev: "commit-v2"
  annotations:
    argocd.argoproj.io/sync-wave: "0"
spec:
  resourceID: "%s-gitops-bkt"
  location: US
  uniformBucketLevelAccess: true
  publicAccessPrevention: enforced
  softDeletePolicy:
    retentionDurationSeconds: 0
---
apiVersion: pubsub.cnrm.cloud.google.com/v1beta1
kind: PubSubTopic
metadata:
  name: %s-gitops-topic-dep
  namespace: %s
  labels:
    gitops-rev: "commit-v2"
  annotations:
    argocd.argoproj.io/sync-wave: "1"
spec:
  resourceID: "%s-gitops-topic-dep"
`, e.Marker(), namespaces[1], e.Marker(), e.Marker(), namespaces[1], e.Marker())

		csMutation := fmt.Sprintf(`apiVersion: storage.cnrm.cloud.google.com/v1beta1
kind: StorageBucket
metadata:
  name: %s-cs-bkt
  namespace: %s
  labels:
    gitops-rev: "commit-v2"
spec:
  resourceID: "%s-cs-bkt"
  location: US
  uniformBucketLevelAccess: true
  publicAccessPrevention: enforced
  softDeletePolicy:
    retentionDurationSeconds: 0
---
apiVersion: pubsub.cnrm.cloud.google.com/v1beta1
kind: PubSubTopic
metadata:
  name: %s-cs-topic-dep
  namespace: %s
  labels:
    gitops-rev: "commit-v2"
  annotations:
    config.kubernetes.io/depends-on: "storage.cnrm.cloud.google.com/namespaces/%s/StorageBucket/%s-cs-bkt"
spec:
  resourceID: "%s-cs-topic-dep"
`, e.Marker(), namespaces[2], e.Marker(), e.Marker(), namespaces[2], namespaces[2], e.Marker(), e.Marker())

		if err := pushGitOps(ctx, t, e, gitOpsUpdate{
			message: "fix: update gitops resources to commit-v2",
			files: map[string]string{
				"argocd/manifests.yaml":     argoMutation,
				"configsync/manifests.yaml": csMutation,
			},
		}); err != nil {
			t.Fatalf("pushing gitops mutation: %v", err)
		}
		lastChange = time.Now()
		expectReconciled(ctx, t, e, target)
		expectSynced(ctx, t, e, target)
	})

	// Failback
	s.Run("failback/run", []string{"failover/planned-and-git-mutation"}, func(t *testing.T) {
		from := e.CurrentLeader()
		target := e.Other(from)
		begin := time.Now()
		res, err := e.HA(ctx, 20*time.Minute, "failover", "--contexts="+e.Contexts(), "--target-cluster="+target.Context)
		if err != nil {
			t.Fatalf("failback failed: %v", err)
		}
		t.Logf("failback succeeded: %s", strings.TrimSpace(res.Stdout))
		e.HandedOver(time.Now())
		e.Leads(target, begin)
		took, err := e.WaitHealthy(ctx, t, target, healthyAfterCommand)
		if err != nil {
			t.Fatalf("not healthy after failback: %v", err)
		}
		t.Logf("healthy %s after failback", took.Round(time.Second))

		// Reconcile a Git-driven mutation through the failed-back leader so every leadership
		// stretch has verified GCP writes for the single-writer audit check.
		argoMutation := fmt.Sprintf(`apiVersion: storage.cnrm.cloud.google.com/v1beta1
kind: StorageBucket
metadata:
  name: %s-gitops-bkt
  namespace: %s
  labels:
    gitops-rev: "commit-v3"
  annotations:
    argocd.argoproj.io/sync-wave: "0"
spec:
  resourceID: "%s-gitops-bkt"
  location: US
  uniformBucketLevelAccess: true
  publicAccessPrevention: enforced
  softDeletePolicy:
    retentionDurationSeconds: 0
---
apiVersion: pubsub.cnrm.cloud.google.com/v1beta1
kind: PubSubTopic
metadata:
  name: %s-gitops-topic-dep
  namespace: %s
  labels:
    gitops-rev: "commit-v3"
  annotations:
    argocd.argoproj.io/sync-wave: "1"
spec:
  resourceID: "%s-gitops-topic-dep"
`, e.Marker(), namespaces[1], e.Marker(), e.Marker(), namespaces[1], e.Marker())

		csMutation := fmt.Sprintf(`apiVersion: storage.cnrm.cloud.google.com/v1beta1
kind: StorageBucket
metadata:
  name: %s-cs-bkt
  namespace: %s
  labels:
    gitops-rev: "commit-v3"
spec:
  resourceID: "%s-cs-bkt"
  location: US
  uniformBucketLevelAccess: true
  publicAccessPrevention: enforced
  softDeletePolicy:
    retentionDurationSeconds: 0
---
apiVersion: pubsub.cnrm.cloud.google.com/v1beta1
kind: PubSubTopic
metadata:
  name: %s-cs-topic-dep
  namespace: %s
  labels:
    gitops-rev: "commit-v3"
  annotations:
    config.kubernetes.io/depends-on: "storage.cnrm.cloud.google.com/namespaces/%s/StorageBucket/%s-cs-bkt"
spec:
  resourceID: "%s-cs-topic-dep"
`, e.Marker(), namespaces[2], e.Marker(), e.Marker(), namespaces[2], namespaces[2], e.Marker(), e.Marker())

		if err := pushGitOps(ctx, t, e, gitOpsUpdate{
			message: "fix: update gitops resources to commit-v3 after failback",
			files: map[string]string{
				"argocd/manifests.yaml":     argoMutation,
				"configsync/manifests.yaml": csMutation,
			},
		}); err != nil {
			t.Fatalf("pushing gitops mutation after failback: %v", err)
		}
		lastChange = time.Now()
		expectReconciled(ctx, t, e, target)
		expectSynced(ctx, t, e, target)
	})

	// Unplanned failover + rejoin: wait for automatic lease takeover
	s.Run("unplanned/takeover-and-rejoin", []string{"failback/run"}, func(t *testing.T) {
		leader := e.CurrentLeader()
		standby := e.Other(leader)

		t.Cleanup(func() {
			_ = e.ScaleAllManagers(ctx, leader, 1)
			_, _ = e.WaitHealthy(ctx, t, e.CurrentLeader(), healthyAfterFault)
		})

		if err := e.ScaleAllManagers(ctx, leader, 0); err != nil {
			t.Fatalf("scaling down leader managers: %v", err)
		}

		begin := time.Now()
		err := harness.Poll(ctx, t, "standby "+standby.Key+" to automatically take over leadership", 4*time.Minute, 5*time.Second, func() (bool, string, error) {
			currLeader, err := e.Leader(ctx)
			if err != nil {
				return false, "election in progress", nil
			}
			if currLeader.Key == standby.Key {
				return true, standby.Key + " holds the lease", nil
			}
			return false, "current leader is " + currLeader.Key, nil
		})
		if err != nil {
			t.Fatalf("standby did not automatically take over leadership: %v", err)
		}
		e.HandedOver(time.Now())
		e.Leads(standby, begin)
		t.Logf("standby cluster %s automatically took over leadership", standby.Key)

		if err := e.ScaleAllManagers(ctx, leader, 1); err != nil {
			t.Fatalf("scaling up leader managers: %v", err)
		}
		if _, err := e.WaitHealthy(ctx, t, standby, healthyAfterFault); err != nil {
			t.Fatalf("not healthy after leader rejoined: %v", err)
		}
	})

	// Delete/re-add with standby finalizer mitigation
	s.Run("lifecycle/delete-readd-finalizer-mitigation", []string{"unplanned/takeover-and-rejoin"}, func(t *testing.T) {
		tempBktName := e.Marker() + "-finalizer-test"
		targetNS := namespaces[2]
		tempBkt := fmt.Sprintf(`apiVersion: storage.cnrm.cloud.google.com/v1beta1
kind: StorageBucket
metadata:
  name: %s
  namespace: %s
spec:
  resourceID: "%s"
  location: US
  softDeletePolicy:
    retentionDurationSeconds: 0
`, tempBktName, targetNS, tempBktName)

		if err := pushGitOps(ctx, t, e, gitOpsUpdate{
			message: "feat: add bucket for finalizer test",
			files: map[string]string{
				"configsync/temp-bucket.yaml": tempBkt,
			},
		}); err != nil {
			t.Fatalf("adding finalizer test bucket: %v", err)
		}
		expectSynced(ctx, t, e, e.CurrentLeader())

		leader := e.CurrentLeader()
		standby := e.Other(leader)

		// Delete via Git commit (remove only configsync/temp-bucket.yaml, waiting on leader first before stripping standby finalizer)
		if err := pushGitOps(ctx, t, e, gitOpsUpdate{
			message:      "delete: remove bucket for finalizer test",
			remove:       []string{"configsync/temp-bucket.yaml"},
			waitClusters: []*harness.Cluster{leader},
		}); err != nil {
			t.Fatalf("pushing delete commit: %v", err)
		}

		// Wait until object is completely gone on leader
		err := harness.Poll(ctx, t, "leader to delete bucket in GCP and Kubernetes", 5*time.Minute, 10*time.Second, func() (bool, string, error) {
			res, err := e.Kubectl(ctx, leader, "-n", targetNS, "get", "storagebucket", tempBktName, "--ignore-not-found")
			if err != nil {
				return false, "", err
			}
			if strings.TrimSpace(res.Stdout) == "" {
				return true, "gone on leader", nil
			}
			return false, "still present on leader", nil
		})
		if err != nil {
			t.Fatalf("waiting for bucket deletion on leader: %v", err)
		}

		// Wait for deletionTimestamp to be set on standby before stripping finalizer
		_ = harness.Poll(ctx, t, "deletionTimestamp to be set on standby", 2*time.Minute, 5*time.Second, func() (bool, string, error) {
			res, err := e.Kubectl(ctx, standby, "-n", targetNS, "get", "storagebucket", tempBktName, "-o", "jsonpath={.metadata.deletionTimestamp}")
			if err != nil {
				return true, "already gone on standby", nil
			}
			ts := strings.TrimSpace(res.Stdout)
			if ts != "" {
				return true, "deletionTimestamp=" + ts, nil
			}
			return false, "waiting for deletionTimestamp", nil
		})

		// Strip stuck standby finalizer
		_, _ = e.Kubectl(ctx, standby, "-n", targetNS, "patch", "storagebucket", tempBktName, "--type=merge", "-p", `{"metadata":{"finalizers":[]}}`)

		// Confirm object is gone on both clusters
		err = harness.Poll(ctx, t, "bucket to be gone on both clusters", 2*time.Minute, 5*time.Second, func() (bool, string, error) {
			resStandby, err := e.Kubectl(ctx, standby, "-n", targetNS, "get", "storagebucket", tempBktName, "--ignore-not-found")
			if err != nil {
				return false, "", err
			}
			if strings.TrimSpace(resStandby.Stdout) == "" {
				return true, "gone on both clusters", nil
			}
			return false, "still terminating on standby", nil
		})
		if err != nil {
			t.Fatalf("waiting for bucket deletion on standby: %v", err)
		}

		// Confirm standby Config Sync finishes syncing now that stuck finalizer was stripped
		err = harness.Poll(ctx, t, "standby rootsync to finish syncing after finalizer strip", 3*time.Minute, 5*time.Second, func() (bool, string, error) {
			res, err := e.Kubectl(ctx, standby, "-n", "config-management-system", "get", "rootsync", "root-sync", "-o", "jsonpath={.status.conditions[?(@.type==\"Syncing\")].status}")
			if err != nil {
				return false, "", err
			}
			return strings.TrimSpace(res.Stdout) == "False", "Syncing=" + strings.TrimSpace(res.Stdout), nil
		})
		if err != nil {
			t.Fatalf("standby rootsync did not finish syncing: %v", err)
		}

		// Re-add via Git commit
		lastChange = time.Now()
		if err := pushGitOps(ctx, t, e, gitOpsUpdate{
			message: "feat: re-add bucket after finalizer mitigation",
			files: map[string]string{
				"configsync/temp-bucket.yaml": tempBkt,
			},
		}); err != nil {
			t.Fatalf("re-adding finalizer test bucket: %v", err)
		}

		// Assert recreated resource reaches Ready=True on leader and standby
		err = harness.Poll(ctx, t, "recreated bucket to become Ready=True", 5*time.Minute, 10*time.Second, func() (bool, string, error) {
			res, err := e.Kubectl(ctx, leader, "-n", targetNS, "get", "storagebucket", tempBktName, "-o", "jsonpath={.status.conditions[?(@.type==\"Ready\")].status}")
			if err != nil {
				return false, "waiting for object", nil
			}
			status := strings.TrimSpace(res.Stdout)
			return status == "True", "Ready=" + status, nil
		})
		if err != nil {
			t.Fatalf("recreated bucket did not reach Ready=True: %v", err)
		}
		expectSynced(ctx, t, e, leader)
	})

	// 15-minute soak
	soakDuration := 15 * time.Minute
	if v := os.Getenv("HA_E2E_SOAK_DURATION"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			soakDuration = d
		}
	}
	s.Run("soak/steady", []string{"lifecycle/delete-readd-finalizer-mitigation"}, func(t *testing.T) {
		expectSteadyDuration(ctx, t, e, e.CurrentLeader(), soakDuration)
	})

	// Single-writer audit check
	s.Run("audit/single-writer", []string{"soak/steady"}, func(t *testing.T) {
		writes, err := e.AuditedWritesFor(ctx, t, started, lastChange, e.Marker()+"-finalizer-test")
		if err != nil {
			t.Fatal(err)
		}
		if problems := e.SingleWriter(t, writes); len(problems) > 0 {
			t.Fatalf("not every write to GCP was the leader's:\n  %s", strings.Join(problems, "\n  "))
		}
	})
}
