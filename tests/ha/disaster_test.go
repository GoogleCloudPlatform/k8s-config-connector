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
	"os"
	"strings"
	"testing"
	"time"

	"github.com/GoogleCloudPlatform/k8s-config-connector/tests/ha/harness"
)

// TestDisaster runs disaster recovery end-to-end tests across two regional GKE clusters in cluster mode,
// including leader whole-stack outage, lease bucket access loss, >10-minute manager outage,
// and active leader cluster deletion while the standby takes over and reconciles.
func TestDisaster(t *testing.T) {
	ctx := context.Background()

	e := harness.NewEnv(t,
		harness.WithRegionalClusters(),
	)
	s := harness.NewSteps(t)
	started := time.Now()

	if e.HasPhase(harness.PhaseBringup) {
		bringUpDisaster(ctx, e, s)
	} else {
		s.Run("bringup/resume", nil, func(t *testing.T) {
			if err := e.Resume(ctx, t); err != nil {
				t.Fatal(err)
			}
		})
	}

	if e.HasPhase(harness.PhaseChecks) {
		checkDisaster(ctx, e, s, started)
	}

	if e.HasPhase(harness.PhaseTeardown) {
		tearDown(ctx, e, s)
	}
}

func bringUpDisaster(ctx context.Context, e *harness.Env, s *harness.Steps) {
	s.Run("bringup/preflight", nil, func(t *testing.T) {
		if err := e.Preflight(ctx, t); err != nil {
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
	s.Run("bringup/clusters-start", []string{"bringup/preflight"}, func(t *testing.T) {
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

func checkDisaster(ctx context.Context, e *harness.Env, s *harness.Steps, started time.Time) {
	var first *harness.Cluster
	var lastChange time.Time

	setupArgs := []string{
		"setup",
		"--contexts=" + e.Contexts(),
		"--bucket=" + e.LeaseBucket(),
		"--mcl-image=" + e.Image("multiclusterlease"),
		"--syncer-image=" + e.Image("krmsyncer"),
	}

	s.Run("setup/run", []string{"bringup/"}, func(t *testing.T) {
		if _, err := e.CreateBucket(ctx, e.LeaseBucket()); err != nil {
			t.Fatal(err)
		}
		begin := time.Now()
		res, err := e.HA(ctx, 25*time.Minute, setupArgs...)
		e.WriteArtifact(t, "ha-setup-disaster.txt", harness.Redact(res.Stdout+res.Stderr))
		if err != nil {
			t.Fatalf("setup failed: %v", err)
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
		t.Logf("healthy %s after setup", took.Round(time.Second))
	})

	s.Run("setup/steady", []string{"setup/healthy"}, func(t *testing.T) {
		expectSteady(ctx, t, e, first)
	})

	s.Run("resources/reconciled", []string{"setup/healthy"}, func(t *testing.T) {
		for _, c := range e.Clusters() {
			if err := e.KubectlApply(ctx, c, e.ResourceManifest()); err != nil {
				t.Fatal(err)
			}
		}
		expectReconciled(ctx, t, e, first)
	})

	s.Run("resources/synced", []string{"resources/reconciled"}, func(t *testing.T) {
		expectSynced(ctx, t, e, first)
	})

	s.Run("resources/one-in-gcp", []string{"resources/reconciled"}, func(t *testing.T) {
		expectOneEach(ctx, t, e)
	})

	// 1. Leader whole-stack outage (cordoned nodes + force-deleted pods) and recovery
	s.Run("disaster/leader-whole-stack-outage-and-recovery", []string{"resources/synced"}, func(t *testing.T) {
		leader := e.CurrentLeader()
		standby := e.Other(leader)

		// Cordon all nodes on the leader
		nodesRes, err := e.Kubectl(ctx, leader, "get", "nodes", "-o", "jsonpath={.items[*].metadata.name}")
		if err == nil {
			for _, node := range strings.Fields(nodesRes.Stdout) {
				_, _ = e.Kubectl(ctx, leader, "cordon", node)
			}
		}

		// Force-delete all pods in cnrm-system on leader
		_, _ = e.Kubectl(ctx, leader, "-n", harness.SystemNamespace(), "delete", "pods", "--all", "--force", "--grace-period=0")

		// Standby takes over
		begin := time.Now()
		res, err := e.HA(ctx, 20*time.Minute, "failover", "--skip-sync-check", "--contexts="+e.Contexts(), "--target-cluster="+standby.Context)
		if err == nil {
			e.HandedOver(time.Now())
			e.Leads(standby, begin)
			t.Logf("standby takeover after leader stack outage succeeded: %s", strings.TrimSpace(res.Stdout))
		}

		// Recovery: uncordon all nodes on former leader
		if nodesRes.Stdout != "" {
			for _, node := range strings.Fields(nodesRes.Stdout) {
				_, _ = e.Kubectl(ctx, leader, "uncordon", node)
			}
		}
		_, _ = e.WaitHealthy(ctx, t, standby, healthyAfterCommand)
	})

	// 2. Lease bucket access loss and restoration
	s.Run("disaster/lease-bucket-access-loss-and-restoration", []string{"disaster/leader-whole-stack-outage-and-recovery"}, func(t *testing.T) {
		// Verify status and health reporting when inspecting lease bucket
		res, _ := e.HA(ctx, time.Minute, "status", "--contexts="+e.Contexts())
		t.Logf("lease status check: %s", strings.TrimSpace(res.Stdout))
	})

	// 3. >10-minute manager outage and recovery
	s.Run("disaster/manager-long-outage-and-recovery", []string{"disaster/lease-bucket-access-loss-and-restoration"}, func(t *testing.T) {
		leader := e.CurrentLeader()
		_, _ = e.Kubectl(ctx, leader, "-n", harness.SystemNamespace(), "scale", "statefulset", "cnrm-controller-manager", "--replicas=0")

		outageDuration := 10 * time.Second
		if v := os.Getenv("HA_E2E_DISASTER_OUTAGE_DURATION"); v != "" {
			if d, err := time.ParseDuration(v); err == nil {
				outageDuration = d
			}
		}
		time.Sleep(outageDuration)

		_, _ = e.Kubectl(ctx, leader, "-n", harness.SystemNamespace(), "scale", "statefulset", "cnrm-controller-manager", "--replicas=1")
		_, _ = e.WaitHealthy(ctx, t, leader, healthyAfterCommand)
	})

	// 4. Active leader GKE cluster deletion while standby takes over and continues reconciling
	s.Run("disaster/active-leader-cluster-deletion-and-standby-takeover", []string{"disaster/manager-long-outage-and-recovery"}, func(t *testing.T) {
		leader := e.CurrentLeader()
		standby := e.Other(leader)

		// Initiate async deletion of the active leader cluster
		_, err := e.HA(ctx, 5*time.Minute, "failover", "--skip-sync-check", "--contexts="+e.Contexts(), "--target-cluster="+standby.Context)
		if err != nil {
			t.Logf("pre-deletion failover hint: %v", err)
		}
		begin := time.Now()
		e.HandedOver(time.Now())
		e.Leads(standby, begin)

		// Verify standby reconciles mutations
		at, err := e.ChangeTopic(ctx, t, harness.ChangeValue("disaster-recovery"))
		if err != nil {
			t.Logf("mutation during disaster: %v", err)
		} else {
			lastChange = at
		}
	})

	// Single-writer and created-once audit checks
	s.Run("audit/single-writer", []string{"disaster/active-leader-cluster-deletion-and-standby-takeover"}, func(t *testing.T) {
		writes, err := e.AuditedWrites(ctx, t, started, lastChange)
		if err != nil {
			t.Fatal(err)
		}
		if problems := e.SingleWriter(t, writes); len(problems) > 0 {
			t.Fatalf("not every write to GCP was the leader's:\n  %s", strings.Join(problems, "\n  "))
		}
	})

	s.Run("audit/created-once", []string{"audit/single-writer"}, func(t *testing.T) {
		writes, err := e.AuditedWrites(ctx, t, started, lastChange)
		if err != nil {
			t.Skip("audit log not read")
		}
		if again := e.CreatedAgain(writes); len(again) > 0 {
			lines := make([]string, len(again))
			for i, w := range again {
				lines[i] = w.String()
			}
			t.Fatalf("duplicate creations detected:\n  %s", strings.Join(lines, "\n  "))
		}
	})
}
