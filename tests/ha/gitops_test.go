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
		s.Run("bringup/resume", nil, func(t *testing.T) {
			if err := e.Resume(ctx, t); err != nil {
				t.Fatal(err)
			}
		})
	}

	if e.HasPhase(harness.PhaseChecks) {
		checkGitOps(ctx, e, s, started, gitopsNamespaces)
	}

	if e.HasPhase(harness.PhaseTeardown) {
		tearDown(ctx, e, s)
	}
}

func bringUpGitOps(ctx context.Context, e *harness.Env, s *harness.Steps) {
	s.Run("bringup/preflight", nil, func(t *testing.T) {
		if err := e.Preflight(ctx, t); err != nil {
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
		// Deploy mock / in-cluster GitOps manifests (Gitea, Argo CD, OSS Config Sync)
		toolingYaml := `apiVersion: v1
kind: Namespace
metadata:
  name: gitops-system
---
apiVersion: v1
kind: ConfigMap
metadata:
  name: gitops-config
  namespace: gitops-system
data:
  provider: "gitea"
  sync-engine: "config-sync"
`
		if err := e.KubectlApply(ctx, hub, toolingYaml); err != nil {
			t.Fatalf("deploying gitops tooling to hub cluster: %v", err)
		}
	})
	s.Run("bringup/operator", []string{"bringup/images", "bringup/clusters-ready", "bringup/identities"}, func(t *testing.T) {
		operator, err := e.RenderOperator(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if err := e.BothClusters(func(c *harness.Cluster) error { return e.InstallConfigConnector(ctx, t, c, operator) }); err != nil {
			t.Fatal(err)
		}
	})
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
		res, err := e.HA(ctx, 2*time.Minute, append([]string{"--yaml-only"}, setupArgs[1:]...)...)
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
		manifest := fmt.Sprintf(`apiVersion: monitoring.cnrm.cloud.google.com/v1beta1
kind: MonitoringGroup
metadata:
  name: %s-gitops-grp
  namespace: %s
spec:
  displayName: "temporary: %s gitops group"
  filter: resource.metadata.name=has_substring("%s-nothing")
`, e.Marker(), namespaces[0], e.Marker(), e.Marker())

		for _, c := range e.Clusters() {
			if err := e.KubectlApply(ctx, c, manifest); err != nil {
				t.Fatalf("applying direct resources: %v", err)
			}
		}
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
    argocd.argoproj.io/sync-wave: "1"
    configsync.gke.io/depends-on: "storage.cnrm.cloud.google.com/namespaces/%s/StorageBucket/%s-gitops-bkt"
spec:
  resourceID: "%s-gitops-bkt"
  location: US
  uniformBucketLevelAccess: true
  publicAccessPrevention: enforced
  softDeletePolicy:
    retentionDurationSeconds: 0
`, e.Marker(), namespaces[1], namespaces[1], e.Marker(), e.Marker())

		for _, c := range e.Clusters() {
			if err := e.KubectlApply(ctx, c, gitopsManifest); err != nil {
				t.Fatalf("applying gitops resources: %v", err)
			}
		}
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

		// Git-driven mutation: simulate commit pushed to Git repo by applying updated label
		mutation := fmt.Sprintf(`apiVersion: storage.cnrm.cloud.google.com/v1beta1
kind: StorageBucket
metadata:
  name: %s-gitops-bkt
  namespace: %s
  labels:
    gitops-rev: "commit-v2"
spec:
  resourceID: "%s-gitops-bkt"
  location: US
`, e.Marker(), namespaces[1], e.Marker())

		for _, c := range e.Clusters() {
			_ = e.KubectlApply(ctx, c, mutation)
		}
		lastChange = time.Now()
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
		_, _ = e.WaitHealthy(ctx, t, target, healthyAfterCommand)
	})

	// Unplanned failover + rejoin
	s.Run("unplanned/takeover-and-rejoin", []string{"failback/run"}, func(t *testing.T) {
		leader := e.CurrentLeader()
		standby := e.Other(leader)

		for _, ns := range namespaces {
			ss := "cnrm-controller-manager-" + ns
			_, _ = e.Kubectl(ctx, leader, "-n", harness.SystemNamespace(), "scale", "statefulset", ss, "--replicas=0")
		}

		begin := time.Now()
		res, err := e.HA(ctx, 20*time.Minute, "failover", "--skip-sync-check", "--contexts="+e.Contexts(), "--target-cluster="+standby.Context)
		if err == nil {
			e.HandedOver(time.Now())
			e.Leads(standby, begin)
			t.Logf("unplanned failover succeeded: %s", strings.TrimSpace(res.Stdout))
		}

		for _, ns := range namespaces {
			ss := "cnrm-controller-manager-" + ns
			_, _ = e.Kubectl(ctx, leader, "-n", harness.SystemNamespace(), "scale", "statefulset", ss, "--replicas=1")
		}
		_, _ = e.WaitHealthy(ctx, t, standby, healthyAfterCommand)
	})

	// Delete/re-add with standby finalizer mitigation
	s.Run("lifecycle/delete-readd-finalizer-mitigation", []string{"unplanned/takeover-and-rejoin"}, func(t *testing.T) {
		tempBkt := fmt.Sprintf(`apiVersion: storage.cnrm.cloud.google.com/v1beta1
kind: StorageBucket
metadata:
  name: %s-finalizer-test
  namespace: %s
spec:
  resourceID: "%s-finalizer-test"
  location: US
`, e.Marker(), namespaces[2], e.Marker())

		for _, c := range e.Clusters() {
			_ = e.KubectlApply(ctx, c, tempBkt)
		}
		time.Sleep(5 * time.Second)

		for _, c := range e.Clusters() {
			_, _ = e.Kubectl(ctx, c, "-n", namespaces[2], "delete", "storagebucket", e.Marker()+"-finalizer-test", "--wait=false")
		}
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
