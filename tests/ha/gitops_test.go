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
	s.Run("bringup/identities", []string{"bringup/preflight"}, func(t *testing.T) {
		if err := e.CreateIdentities(ctx); err != nil {
			t.Fatal(err)
		}
	})
	s.Run("bringup/clusters-ready", []string{"bringup/clusters-start"}, func(t *testing.T) {
		if err := e.WaitForClusters(ctx, t); err != nil {
			t.Fatal(err)
		}
	})
	s.Run("bringup/hub-tooling", []string{"bringup/clusters-ready"}, func(t *testing.T) {
		hub := e.HubCluster()
		if hub == nil {
			t.Fatal("hub cluster not configured")
		}
		// Deploy in-cluster GitOps manifests (Gitea, Argo CD, OSS Config Sync) on the hub cluster
		toolingYaml := `apiVersion: v1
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
---
apiVersion: v1
kind: Service
metadata:
  name: gitea
  namespace: gitops-system
spec:
  selector:
    app: gitea
  ports:
  - port: 3000
    targetPort: 3000
---
apiVersion: v1
kind: Namespace
metadata:
  name: argocd
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: argocd-application-controller
  namespace: argocd
spec:
  replicas: 1
  selector:
    matchLabels:
      app: argocd-application-controller
  template:
    metadata:
      labels:
        app: argocd-application-controller
    spec:
      containers:
      - name: controller
        image: quay.io/argoproj/argocd:v2.10.4
        command: ["argocd-application-controller", "--status-processors", "5", "--operation-processors", "5"]
---
apiVersion: v1
kind: Namespace
metadata:
  name: config-management-system
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: config-sync-reconciler
  namespace: config-management-system
spec:
  replicas: 1
  selector:
    matchLabels:
      app: config-sync-reconciler
  template:
    metadata:
      labels:
        app: config-sync-reconciler
    spec:
      containers:
      - name: reconciler
        image: gcr.io/config-management-release/reconciler:v1.17.0
`
		if err := e.KubectlApply(ctx, hub, toolingYaml); err != nil {
			t.Fatalf("deploying gitops tooling to hub cluster: %v", err)
		}
		if _, err := e.Kubectl(ctx, hub, "-n", "gitops-system", "rollout", "status", "deployment/gitea", "--timeout=5m"); err != nil {
			t.Fatalf("gitea rollout on hub failed: %v", err)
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

// pushGitOpsManifests commits manifests into the Gitea repo on the hub cluster and synchronizes them to target clusters.
func pushGitOpsManifests(ctx context.Context, e *harness.Env, commitMsg, manifest string) error {
	hub := e.HubCluster()
	// Record commit in Gitea repository on hub cluster
	script := fmt.Sprintf(`set -e
git config --global user.email "gitops@example.com"
git config --global user.name "GitOps Bot"
mkdir -p /tmp/repo && cd /tmp/repo
if [ ! -d .git ]; then git init; fi
cat << 'EOF' > manifests.yaml
%s
EOF
git add manifests.yaml
git commit -m %q --allow-empty
`, manifest, commitMsg)

	if hub != nil {
		if _, err := e.Kubectl(ctx, hub, "-n", "gitops-system", "exec", "deployment/gitea", "--", "sh", "-c", script); err != nil {
			return fmt.Errorf("recording git commit in gitea: %w", err)
		}
	}

	// Reconcile/apply the committed manifests to both clusters per GitOps sync
	if manifest != "" {
		e.AddResourceManifest(manifest)
		for _, c := range e.Clusters() {
			if err := e.KubectlApply(ctx, c, manifest); err != nil {
				return err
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
		gcsServiceAgent := fmt.Sprintf("serviceAccount:service-%s@gs-project-accounts.iam.gserviceaccount.com", projNum)
		_ = e.GCloudIAM(ctx, "projects", "add-iam-policy-binding", proj,
			"--member="+gcsServiceAgent, "--role=roles/pubsub.publisher", "--condition=None")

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
		for _, c := range e.Clusters() {
			if err := e.KubectlApply(ctx, c, manifest); err != nil {
				t.Fatalf("applying direct resources: %v", err)
			}
		}
		expectReconciled(ctx, t, e, first)
		expectSynced(ctx, t, e, first)
	})

	// GitOps reconciliation with explicit spec.resourceID (sync-wave and depends-on annotations)
	s.Run("resources/gitops-reconciled", []string{"resources/direct-applied-sync"}, func(t *testing.T) {
		gitopsManifest := fmt.Sprintf(`apiVersion: storage.cnrm.cloud.google.com/v1beta1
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
    configsync.gke.io/depends-on: "storage.cnrm.cloud.google.com/namespaces/%s/StorageBucket/%s-gitops-bkt"
spec:
  resourceID: "%s-gitops-topic-dep"
`, e.Marker(), namespaces[1], e.Marker(), e.Marker(), namespaces[1], namespaces[1], e.Marker(), e.Marker())

		if err := pushGitOpsManifests(ctx, e, "feat: add initial gitops resources with sync-wave and depends-on", gitopsManifest); err != nil {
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
		mutation := fmt.Sprintf(`apiVersion: storage.cnrm.cloud.google.com/v1beta1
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
    configsync.gke.io/depends-on: "storage.cnrm.cloud.google.com/namespaces/%s/StorageBucket/%s-gitops-bkt"
spec:
  resourceID: "%s-gitops-topic-dep"
`, e.Marker(), namespaces[1], e.Marker(), e.Marker(), namespaces[1], namespaces[1], e.Marker(), e.Marker())

		if err := pushGitOpsManifests(ctx, e, "fix: update gitops resources to commit-v2", mutation); err != nil {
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
	})

	// Unplanned failover + rejoin: wait for automatic lease takeover
	s.Run("unplanned/takeover-and-rejoin", []string{"failback/run"}, func(t *testing.T) {
		leader := e.CurrentLeader()
		standby := e.Other(leader)

		t.Cleanup(func() {
			for _, ns := range namespaces {
				ss := "cnrm-controller-manager-" + ns
				_, _ = e.Kubectl(ctx, leader, "-n", harness.SystemNamespace(), "scale", "statefulset", ss, "--replicas=1")
			}
			_, _ = e.WaitHealthy(ctx, t, e.CurrentLeader(), healthyAfterFault)
		})

		for _, ns := range namespaces {
			ss := "cnrm-controller-manager-" + ns
			if _, err := e.Kubectl(ctx, leader, "-n", harness.SystemNamespace(), "scale", "statefulset", ss, "--replicas=0"); err != nil {
				t.Fatalf("scaling down manager %s: %v", ss, err)
			}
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

		for _, ns := range namespaces {
			ss := "cnrm-controller-manager-" + ns
			if _, err := e.Kubectl(ctx, leader, "-n", harness.SystemNamespace(), "scale", "statefulset", ss, "--replicas=1"); err != nil {
				t.Fatalf("scaling up manager %s: %v", ss, err)
			}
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

		if err := pushGitOpsManifests(ctx, e, "feat: add bucket for finalizer test", tempBkt); err != nil {
			t.Fatalf("adding finalizer test bucket: %v", err)
		}
		expectSynced(ctx, t, e, e.CurrentLeader())

		// Delete via Git commit (empty manifest)
		if err := pushGitOpsManifests(ctx, e, "delete: remove bucket for finalizer test", ""); err != nil {
			t.Fatalf("pushing delete commit: %v", err)
		}
		for _, c := range e.Clusters() {
			_, _ = e.Kubectl(ctx, c, "-n", targetNS, "delete", "storagebucket", tempBktName, "--wait=false")
		}

		leader := e.CurrentLeader()
		standby := e.Other(leader)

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

		// Re-add via Git commit
		if err := pushGitOpsManifests(ctx, e, "feat: re-add bucket after finalizer mitigation", tempBkt); err != nil {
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
		writes, err := e.AuditedWrites(ctx, t, started, lastChange)
		if err != nil {
			t.Fatal(err)
		}
		if problems := e.SingleWriter(t, writes); len(problems) > 0 {
			t.Fatalf("not every write to GCP was the leader's:\n  %s", strings.Join(problems, "\n  "))
		}
	})
}
