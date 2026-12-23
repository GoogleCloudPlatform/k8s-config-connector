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

// TestDisaster runs disaster recovery end-to-end tests across two regional GKE clusters in cluster mode,
// including leader whole-stack outage, lease bucket access loss, >10-minute manager outage,
// and active leader cluster deletion while the standby takes over and reconciles.
func TestDisaster(t *testing.T) {
	ctx := context.Background()

	e := harness.NewEnv(t)
	s := harness.NewSteps(t)
	started := time.Now()

	if e.HasPhase(harness.PhaseBringup) {
		bringUpDisaster(ctx, e, s)
	} else {
		s.Assume("bringup/")
		if err := e.Resume(ctx, t); err != nil {
			t.Fatal(err)
		}
	}

	if e.HasPhase(harness.PhaseChecks) {
		checkDisaster(ctx, e, s, started)
		e.CollectEvidence(ctx, t)
	}

	if e.HasPhase(harness.PhaseTeardown) {
		tearDown(ctx, e, s)
	}
}

func bringUpDisaster(ctx context.Context, e *harness.Env, s *harness.Steps) {
	s.Run("bringup/preflight", nil, func(t *testing.T) {
		err := e.Preflight(ctx, t)
		if errors.Is(err, harness.ErrBusy) {
			t.Skipf("%v. This run created nothing.", err)
		}
		if err != nil {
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
		for _, c := range e.ClustersStandbyFirst() {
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
		if err != nil {
			t.Fatalf("getting leader nodes: %v", err)
		}
		t.Cleanup(func() {
			for _, node := range strings.Fields(nodesRes.Stdout) {
				_, _ = e.Kubectl(ctx, leader, "uncordon", node)
			}
			_, _ = e.WaitHealthy(ctx, t, e.CurrentLeader(), healthyAfterFullStack)
		})

		for _, node := range strings.Fields(nodesRes.Stdout) {
			if _, err := e.Kubectl(ctx, leader, "cordon", node); err != nil {
				t.Fatalf("cordoning node %s: %v", node, err)
			}
		}

		// Force-delete all pods in cnrm-system on leader
		if _, err := e.Kubectl(ctx, leader, "-n", harness.SystemNamespace(), "delete", "pods", "--all", "--force", "--grace-period=0"); err != nil {
			t.Fatalf("force-deleting pods in cnrm-system: %v", err)
		}

		// Automatic lease expiry and standby takeover (do not invoke ha failover)
		begin := time.Now()
		err = harness.Poll(ctx, t, "standby "+standby.Key+" to automatically take over after leader outage", 4*time.Minute, 5*time.Second, func() (bool, string, error) {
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
			t.Fatalf("standby did not take over: %v", err)
		}
		e.HandedOver(time.Now())
		e.Leads(standby, begin)
		t.Logf("standby takeover after leader stack outage succeeded")

		// Recovery: uncordon all nodes on former leader
		for _, node := range strings.Fields(nodesRes.Stdout) {
			if _, err := e.Kubectl(ctx, leader, "uncordon", node); err != nil {
				t.Fatalf("uncordoning node %s: %v", node, err)
			}
		}
		if _, err := e.WaitHealthy(ctx, t, standby, healthyAfterFullStack); err != nil {
			t.Fatalf("not healthy after former leader uncordoned: %v", err)
		}
		at, err := e.ChangeTopic(ctx, t, harness.ChangeValue("stack-outage-takeover"))
		if err != nil {
			t.Fatalf("new leader failed to reconcile mutation after stack outage: %v", err)
		}
		lastChange = at
	})

	// 2. Lease bucket access loss and restoration isolated to the leader
	s.Run("disaster/lease-bucket-access-loss-and-restoration", []string{"disaster/leader-whole-stack-outage-and-recovery"}, func(t *testing.T) {
		leader := e.CurrentLeader()
		standby := e.Other(leader)

		// Save original container args of leader MCL deployment
		argsRes, err := e.Kubectl(ctx, leader, "-n", harness.SystemNamespace(), "get", "deployment", "multiclusterlease-controller-manager", "-o", "jsonpath={.spec.template.spec.containers[0].args}")
		if err != nil {
			t.Fatalf("getting leader MCL args: %v", err)
		}
		savedArgs := strings.TrimSpace(argsRes.Stdout)

		t.Cleanup(func() {
			patchRestore := fmt.Sprintf(`{"spec":{"template":{"spec":{"containers":[{"name":"manager","args":%s}]}}}}`, savedArgs)
			_, _ = e.Kubectl(ctx, leader, "-n", harness.SystemNamespace(), "patch", "deployment", "multiclusterlease-controller-manager", "--type=strategic", "-p", patchRestore)
			_, _ = e.WaitHealthy(ctx, t, e.CurrentLeader(), healthyAfterFault)
		})

		// Point leader MCL controller to an unreachable bucket so it cannot renew its lease
		unreachableBkt := fmt.Sprintf("kcc-ha-unreachable-%s", e.RunID())
		patchBroken := fmt.Sprintf(`{"spec":{"template":{"spec":{"containers":[{"name":"manager","args":["--gcs-bucket=%s"]}]}}}}`, unreachableBkt)
		if _, err := e.Kubectl(ctx, leader, "-n", harness.SystemNamespace(), "patch", "deployment", "multiclusterlease-controller-manager", "--type=strategic", "-p", patchBroken); err != nil {
			t.Fatalf("patching leader MCL deployment to unreachable bucket: %v", err)
		}

		// Wait for the standby to automatically take over leadership after leader's lease expires
		begin := time.Now()
		err = harness.Poll(ctx, t, "standby "+standby.Key+" to take over after leader lease bucket loss", 4*time.Minute, 5*time.Second, func() (bool, string, error) {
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
			t.Fatalf("standby did not take over: %v", err)
		}
		e.HandedOver(time.Now())
		e.Leads(standby, begin)
		t.Logf("standby cluster %s automatically took over after leader lease bucket loss", standby.Key)

		// Verify ha status reports ERROR
		err = harness.Poll(ctx, t, "ha status to report ERROR", 2*time.Minute, 5*time.Second, func() (bool, string, error) {
			res, _ := e.HA(ctx, time.Minute, "status", "--contexts="+e.Contexts())
			if res.ExitCode != 0 || strings.Contains(res.Stdout+res.Stderr, "ERROR") {
				return true, "reported ERROR", nil
			}
			return false, "waiting for ERROR", nil
		})
		if err != nil {
			t.Errorf("ha status did not report ERROR when leader MCL was broken: %v", err)
		}

		// New leader reconciles a mutation
		at, err := e.ChangeTopic(ctx, t, harness.ChangeValue("lease-loss-takeover"))
		if err != nil {
			t.Fatalf("new leader failed to reconcile mutation: %v", err)
		}
		lastChange = at

		// Restore former leader's MCL deployment
		patchRestore := fmt.Sprintf(`{"spec":{"template":{"spec":{"containers":[{"name":"manager","args":%s}]}}}}`, savedArgs)
		if _, err := e.Kubectl(ctx, leader, "-n", harness.SystemNamespace(), "patch", "deployment", "multiclusterlease-controller-manager", "--type=strategic", "-p", patchRestore); err != nil {
			t.Fatalf("restoring leader MCL deployment: %v", err)
		}

		// Wait for HEALTHY with the new leader (standby)
		if _, err := e.WaitHealthy(ctx, t, standby, healthyAfterFault); err != nil {
			t.Fatalf("not healthy after leader MCL restoration: %v", err)
		}
	})

	// 3. >10-minute manager outage and recovery
	s.Run("disaster/manager-long-outage-and-recovery", []string{"disaster/lease-bucket-access-loss-and-restoration"}, func(t *testing.T) {
		leader := e.CurrentLeader()
		standby := e.Other(leader)

		t.Cleanup(func() {
			_, _ = e.Kubectl(ctx, leader, "-n", harness.SystemNamespace(), "scale", "statefulset", "cnrm-controller-manager", "--replicas=1")
			_, _ = e.WaitHealthy(ctx, t, e.CurrentLeader(), healthyAfterFault)
		})

		if _, err := e.Kubectl(ctx, leader, "-n", harness.SystemNamespace(), "scale", "statefulset", "cnrm-controller-manager", "--replicas=0"); err != nil {
			t.Fatalf("scaling down manager: %v", err)
		}

		outageDuration := 11 * time.Minute
		if v := os.Getenv("HA_E2E_DISASTER_OUTAGE_DURATION"); v != "" {
			if d, err := time.ParseDuration(v); err == nil {
				outageDuration = d
			}
		}

		// During the outage, standby automatically takes over leadership
		begin := time.Now()
		err := harness.Poll(ctx, t, "standby "+standby.Key+" to automatically take over during long outage", 4*time.Minute, 5*time.Second, func() (bool, string, error) {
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
			t.Fatalf("standby did not take over: %v", err)
		}
		e.HandedOver(time.Now())
		e.Leads(standby, begin)
		t.Logf("standby cluster %s took over leadership during long outage", standby.Key)

		// Sleep remainder of outage duration if needed
		elapsed := time.Since(begin)
		if elapsed < outageDuration {
			remaining := outageDuration - elapsed
			t.Logf("sleeping %s to complete %s outage duration", remaining.Round(time.Second), outageDuration)
			time.Sleep(remaining)
		}

		// Scale former leader manager back up
		if _, err := e.Kubectl(ctx, leader, "-n", harness.SystemNamespace(), "scale", "statefulset", "cnrm-controller-manager", "--replicas=1"); err != nil {
			t.Fatalf("scaling up manager: %v", err)
		}

		// Verify former leader recovers and group becomes HEALTHY
		if _, err := e.WaitHealthy(ctx, t, standby, healthyAfterFault); err != nil {
			t.Fatalf("not healthy after former leader recovered: %v", err)
		}
		at, err := e.ChangeTopic(ctx, t, harness.ChangeValue("long-outage-takeover"))
		if err != nil {
			t.Fatalf("new leader failed to reconcile mutation after long outage: %v", err)
		}
		lastChange = at
	})

	// 4. Active leader GKE cluster deletion while standby takes over and continues reconciling
	s.Run("disaster/active-leader-cluster-deletion-and-standby-takeover", []string{"disaster/manager-long-outage-and-recovery"}, func(t *testing.T) {
		leader := e.CurrentLeader()
		standby := e.Other(leader)

		// Initiate async deletion of the active leader cluster
		if _, err := e.GCloud(ctx, "container", "clusters", "delete", leader.Name, "--project="+leader.Project, "--location="+leader.Region, "--quiet", "--async"); err != nil {
			t.Fatalf("deleting active leader GKE cluster: %v", err)
		}

		// Wait for automatic standby takeover
		begin := time.Now()
		err := harness.Poll(ctx, t, "standby "+standby.Key+" to automatically take over after leader cluster deletion", 6*time.Minute, 5*time.Second, func() (bool, string, error) {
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
			t.Fatalf("standby did not automatically take over after leader cluster deletion: %v", err)
		}
		e.HandedOver(time.Now())
		e.Leads(standby, begin)
		t.Logf("standby cluster %s automatically took over after active leader deletion", standby.Key)

		// Verify surviving standby cluster reconciles a live mutation to GCP on the surviving cluster only
		at, err := e.ChangeTopicOn(ctx, t, []*harness.Cluster{standby}, harness.ChangeValue("active-leader-deleted"))
		if err != nil {
			t.Fatalf("surviving cluster failed to reconcile live mutation: %v", err)
		}
		lastChange = at
		expectOneEach(ctx, t, e)
	})

	// Single-writer and created-once audit checks
	var writes []harness.Write
	s.Run("audit/single-writer", []string{"disaster/active-leader-cluster-deletion-and-standby-takeover"}, func(t *testing.T) {
		var err error
		writes, err = e.AuditedWrites(ctx, t, started, lastChange)
		if err != nil {
			t.Fatal(err)
		}
		if problems := e.SingleWriter(t, writes); len(problems) > 0 {
			t.Fatalf("not every write to GCP was the leader's:\n  %s", strings.Join(problems, "\n  "))
		}
	})

	s.Run("audit/created-once", []string{"audit/single-writer"}, func(t *testing.T) {
		if writes == nil {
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
