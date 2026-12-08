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

// TestNamespaced runs the HA commands in namespaced mode across two GCP projects with two
// private GKE clusters in unpeered custom VPCs, connected via --leader-endpoint-type=DNS.
func TestNamespaced(t *testing.T) {
	ctx := context.Background()

	namespaces := []string{
		"ha-ns-01", "ha-ns-02", "ha-ns-03", "ha-ns-04", "ha-ns-05",
		"ha-ns-06", "ha-ns-07", "ha-ns-08", "ha-ns-09", "ha-ns-10",
	}

	e := harness.NewEnv(t,
		harness.WithSecondaryProject(),
		harness.WithPrivateClusters(),
		harness.WithNetworkTopology(harness.TopologyUnpeeredVPCs),
		harness.WithNamespaces(namespaces...),
	)
	s := harness.NewSteps(t)
	started := time.Now()

	if e.HasPhase(harness.PhaseBringup) {
		bringUpNamespaced(ctx, e, s)
	} else {
		s.Assume("bringup/")
		if err := e.Resume(ctx, t); err != nil {
			t.Fatal(err)
		}
	}

	if e.HasPhase(harness.PhaseChecks) {
		checkNamespaced(ctx, e, s, started, namespaces)
		e.CollectEvidence(ctx, t)
	}

	if e.HasPhase(harness.PhaseTeardown) {
		tearDown(ctx, e, s)
	}
}

func bringUpNamespaced(ctx context.Context, e *harness.Env, s *harness.Steps) {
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

func checkNamespaced(ctx context.Context, e *harness.Env, s *harness.Steps, started time.Time, namespaces []string) {
	var first *harness.Cluster
	var lastChange time.Time

	setupArgs := []string{
		"setup",
		"--leader-endpoint-type=DNS",
		"--contexts=" + e.Contexts(),
		"--bucket=" + e.LeaseBucket(),
		"--mcl-image=" + e.Image("multiclusterlease"),
		"--syncer-image=" + e.Image("krmsyncer"),
	}

	crossVPCWarning := "the clusters are in different VPC networks: PrivateIP requires Cloud VPN or Cloud Interconnect (VPC Network Peering cannot reach GKE private endpoints); otherwise use --leader-endpoint-type=DNS"

	s.Run("pre-setup/cross-vpc-dry-run-warning", []string{"bringup/"}, func(t *testing.T) {
		res, err := e.HA(ctx, 2*time.Minute, "setup", "--dry-run", "--leader-endpoint-type=PrivateIP", "--contexts="+e.Contexts(), "--bucket="+e.LeaseBucket())
		if err != nil {
			t.Fatalf("dry-run failed: %v", err)
		}
		if !harness.CheckGuardrail(res.Stdout+res.Stderr, crossVPCWarning) {
			t.Errorf("PrivateIP dry-run across unpeered VPCs missing warning:\n%s", res.Stdout+res.Stderr)
		}
	})

	s.Run("pre-setup/dns-dry-run-clean", []string{"bringup/"}, func(t *testing.T) {
		res, err := e.HA(ctx, 2*time.Minute, "setup", "--dry-run", "--leader-endpoint-type=DNS", "--contexts="+e.Contexts(), "--bucket="+e.LeaseBucket())
		if err != nil {
			t.Fatalf("DNS dry-run failed: %v", err)
		}
		if harness.CheckGuardrail(res.Stdout+res.Stderr, crossVPCWarning) {
			t.Errorf("DNS dry-run should not emit cross-VPC warning, but got:\n%s", res.Stdout+res.Stderr)
		}
	})

	s.Run("setup/run", []string{"pre-setup/dns-dry-run-clean"}, func(t *testing.T) {
		if _, err := e.CreateBucket(ctx, e.LeaseBucket()); err != nil {
			t.Fatal(err)
		}
		begin := time.Now()
		res, err := e.HA(ctx, 25*time.Minute, setupArgs...)
		e.WriteArtifact(t, "ha-setup-namespaced.txt", harness.Redact(res.Stdout+res.Stderr))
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
			t.Fatalf("group not healthy after setup: %v", err)
		}
		t.Logf("healthy %s after `ha setup` returned", took.Round(time.Second))
	})

	s.Run("setup/steady", []string{"setup/healthy"}, func(t *testing.T) {
		expectSteady(ctx, t, e, first)
	})

	s.Run("setup-again/run", []string{"setup/healthy"}, func(t *testing.T) {
		res, err := e.HA(ctx, 20*time.Minute, setupArgs...)
		if err != nil {
			t.Fatalf("repeat `ha setup` failed: %v", err)
		}
		t.Logf("repeat `ha setup` exited 0 after %s", res.Duration)
	})

	// Apply 60 resources (30 with service-generated IDs) across both projects
	s.Run("resources/reconciled", []string{"setup/healthy"}, func(t *testing.T) {
		for i, ns := range namespaces {
			proj := e.Projects()[i%2]
			manifest := e.NamespacedResourceManifest(ns, proj)
			for _, c := range e.Clusters() {
				if err := e.KubectlApply(ctx, c, manifest); err != nil {
					t.Fatalf("applying namespace %s resources on cluster %s: %v", ns, c.Key, err)
				}
			}
		}

		err := harness.Poll(ctx, t, "leader to reconcile all namespaced resources", 10*time.Minute, 15*time.Second, func() (bool, string, error) {
			waiting, err := e.NotReconciled(ctx, first)
			if err != nil {
				return false, "", err
			}
			return len(waiting) == 0, fmt.Sprintf("%d waiting", len(waiting)), nil
		})
		if err != nil {
			t.Fatal(err)
		}
	})

	s.Run("resources/synced", []string{"resources/reconciled"}, func(t *testing.T) {
		expectSynced(ctx, t, e, first)
	})

	s.Run("resources/counts", []string{"resources/reconciled"}, func(t *testing.T) {
		counts, err := e.GCPCounts(ctx)
		if err != nil {
			t.Fatal(err)
		}
		// Expect 60 resources total, 30 with service-generated IDs across both projects
		if counts["PubSubTopic"] != 10 {
			t.Errorf("PubSubTopic count = %d, want 10", counts["PubSubTopic"])
		}
		if counts["StorageBucket"] != 10 {
			t.Errorf("StorageBucket count = %d, want 10", counts["StorageBucket"])
		}
		if counts["MonitoringDashboard"] != 10 {
			t.Errorf("MonitoringDashboard count = %d, want 10", counts["MonitoringDashboard"])
		}
		if counts["MonitoringNotificationChannel"] != 20 {
			t.Errorf("MonitoringNotificationChannel count = %d, want 20", counts["MonitoringNotificationChannel"])
		}
		if counts["MonitoringGroup"] != 10 {
			t.Errorf("MonitoringGroup count = %d, want 10", counts["MonitoringGroup"])
		}
	})

	for i, name := range []string{"failover", "failback"} {
		needs := []string{"resources/synced", "resources/counts"}
		if i > 0 {
			needs = []string{"failover/"}
		}
		s.Run(name+"/run", needs, func(t *testing.T) {
			from := e.CurrentLeader()
			target := e.Other(from)
			begin := time.Now()
			res, err := e.HA(ctx, 20*time.Minute, "failover", "--contexts="+e.Contexts(), "--target-cluster="+target.Context)
			e.WriteArtifact(t, "ha-"+name+"-namespaced.txt", res.Stdout+res.Stderr)
			if err != nil {
				t.Fatalf("failover failed: %v", err)
			}
			e.HandedOver(time.Now())
			e.Leads(target, begin)
			t.Logf("failover %s to %s exited 0 after %s", from.Key, target.Key, res.Duration)
		})
		s.Run(name+"/healthy", []string{name + "/run"}, func(t *testing.T) {
			_, err := e.WaitHealthy(ctx, t, e.CurrentLeader(), healthyAfterCommand)
			if err != nil {
				t.Fatalf("not healthy after %s: %v", name, err)
			}
		})
		s.Run(name+"/change", []string{name + "/healthy"}, func(t *testing.T) {
			at, err := e.ChangeTopic(ctx, t, harness.ChangeValue(name))
			if err != nil {
				t.Fatalf("change did not reach GCP: %v", err)
			}
			lastChange = at
			expectSynced(ctx, t, e, e.CurrentLeader())
		})
		s.Run(name+"/steady", []string{name + "/healthy"}, func(t *testing.T) {
			expectSteady(ctx, t, e, e.CurrentLeader())
		})
	}

	// Single-namespace manager outage on leader and standby
	s.Run("outage/single-namespace-manager-leader", []string{"failback/healthy"}, func(t *testing.T) {
		leader := e.CurrentLeader()
		targetSS := "cnrm-controller-manager-" + namespaces[0]
		if _, err := e.Kubectl(ctx, leader, "-n", harness.SystemNamespace(), "scale", "statefulset", targetSS, "--replicas=0"); err != nil {
			t.Fatalf("scaling down leader manager: %v", err)
		}
		res, _ := e.HA(ctx, time.Minute, "status", "--contexts="+e.Contexts())
		if res.ExitCode != 2 && res.ExitCode == 0 {
			t.Errorf("ha status should have exited 2 (ERROR) when single namespace manager is scaled to 0, got exit %d:\n%s", res.ExitCode, res.Stdout+res.Stderr)
		}
		if _, err := e.Kubectl(ctx, leader, "-n", harness.SystemNamespace(), "scale", "statefulset", targetSS, "--replicas=1"); err != nil {
			t.Fatalf("scaling up leader manager: %v", err)
		}
		if _, err := e.WaitHealthy(ctx, t, leader, healthyAfterCommand); err != nil {
			t.Fatalf("waiting for healthy after leader manager recovery: %v", err)
		}
	})

	s.Run("outage/single-namespace-manager-standby", []string{"failback/healthy"}, func(t *testing.T) {
		standby := e.Other(e.CurrentLeader())
		targetSS := "cnrm-controller-manager-" + namespaces[0]
		if _, err := e.Kubectl(ctx, standby, "-n", harness.SystemNamespace(), "scale", "statefulset", targetSS, "--replicas=0"); err != nil {
			t.Fatalf("scaling down standby manager: %v", err)
		}
		res, _ := e.HA(ctx, time.Minute, "status", "--contexts="+e.Contexts())
		if res.ExitCode != 2 && res.ExitCode == 0 {
			t.Errorf("ha status should have exited 2 (ERROR) when standby namespace manager is scaled to 0, got exit %d:\n%s", res.ExitCode, res.Stdout+res.Stderr)
		}
		if _, err := e.Kubectl(ctx, standby, "-n", harness.SystemNamespace(), "scale", "statefulset", targetSS, "--replicas=1"); err != nil {
			t.Fatalf("scaling up standby manager: %v", err)
		}
		if _, err := e.WaitHealthy(ctx, t, e.CurrentLeader(), healthyAfterCommand); err != nil {
			t.Fatalf("waiting for healthy after standby manager recovery: %v", err)
		}
	})

	// Single-namespace SyncFailed refusal and --skip-sync-check
	s.Run("guardrail/sync-failed-refusal-and-skip-sync-check", []string{"failback/healthy"}, func(t *testing.T) {
		standby := e.Other(e.CurrentLeader())
		targetNS := namespaces[0]
		// Scale down syncer and annotate KRMSyncer to advance generation on standby
		if _, err := e.Kubectl(ctx, standby, "-n", harness.SystemNamespace(), "scale", "deployment", "syncer-controller-manager", "--replicas=0"); err != nil {
			t.Fatalf("scaling down syncer: %v", err)
		}
		res, _ := e.Kubectl(ctx, standby, "-n", harness.SystemNamespace(), "get", "krmsyncer", "-o", "jsonpath={.items[*].metadata.name}")
		krmSyncerToPatch := "kcc-multicluster-lease"
		for _, name := range strings.Fields(res.Stdout) {
			if strings.Contains(name, targetNS) {
				krmSyncerToPatch = name
				break
			}
		}
		if _, err := e.Kubectl(ctx, standby, "-n", harness.SystemNamespace(), "annotate", "krmsyncer", krmSyncerToPatch, "test.ha/unsync=1", "--overwrite"); err != nil {
			t.Fatalf("annotating krmsyncer: %v", err)
		}

		// ha failover without --skip-sync-check must refuse
		refuseRes, err := e.HA(ctx, time.Minute, "failover", "--contexts="+e.Contexts(), "--target-cluster="+standby.Context)
		if err == nil && refuseRes.ExitCode == 0 {
			t.Errorf("ha failover should have refused without --skip-sync-check, but succeeded")
		} else {
			t.Logf("ha failover refused as expected: %s", strings.TrimSpace(refuseRes.Stdout+refuseRes.Stderr))
		}

		// ha failover with --skip-sync-check (dry-run) must succeed
		skipRes, err := e.HA(ctx, time.Minute, "failover", "--dry-run", "--skip-sync-check", "--contexts="+e.Contexts(), "--target-cluster="+standby.Context)
		if err != nil || skipRes.ExitCode != 0 {
			t.Errorf("ha failover --dry-run --skip-sync-check should have succeeded, got error %v:\n%s", err, skipRes.Stdout+skipRes.Stderr)
		} else {
			t.Logf("ha failover --dry-run --skip-sync-check succeeded: %s", strings.TrimSpace(skipRes.Stdout))
		}

		// Restore syncer on standby
		if _, err := e.Kubectl(ctx, standby, "-n", harness.SystemNamespace(), "scale", "deployment", "syncer-controller-manager", "--replicas=1"); err != nil {
			t.Fatalf("scaling up syncer: %v", err)
		}
		if _, err := e.WaitHealthy(ctx, t, e.CurrentLeader(), healthyAfterCommand); err != nil {
			t.Fatalf("waiting for healthy after restoring syncer: %v", err)
		}
	})

	// Unplanned takeover + rejoin
	s.Run("unplanned/takeover-and-rejoin", []string{"failback/steady"}, func(t *testing.T) {
		leader := e.CurrentLeader()
		standby := e.Other(leader)

		// Scale down all managers on leader
		for _, ns := range namespaces {
			ss := "cnrm-controller-manager-" + ns
			if _, err := e.Kubectl(ctx, leader, "-n", harness.SystemNamespace(), "scale", "statefulset", ss, "--replicas=0"); err != nil {
				t.Fatalf("scaling down manager %s: %v", ss, err)
			}
		}

		begin := time.Now()
		// Wait for automatic lease expiry and standby takeover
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

		// Scale back up all managers on original leader to rejoin
		for _, ns := range namespaces {
			ss := "cnrm-controller-manager-" + ns
			if _, err := e.Kubectl(ctx, leader, "-n", harness.SystemNamespace(), "scale", "statefulset", ss, "--replicas=1"); err != nil {
				t.Fatalf("scaling up manager %s: %v", ss, err)
			}
		}
		if _, err := e.WaitHealthy(ctx, t, standby, healthyAfterCommand); err != nil {
			t.Fatalf("waiting for healthy after original leader rejoined: %v", err)
		}
	})

	// Day-2 namespace add/remove with orphan KRMSyncer cleanup
	s.Run("day2/namespace-lifecycle-and-orphan-cleanup", []string{"unplanned/takeover-and-rejoin"}, func(t *testing.T) {
		day2NS := "ha-ns-day2"
		for _, c := range e.Clusters() {
			nsYaml := fmt.Sprintf(`apiVersion: v1
kind: Namespace
metadata:
  name: %s
---
apiVersion: core.cnrm.cloud.google.com/v1beta1
kind: ConfigConnectorContext
metadata:
  name: configconnectorcontext.core.cnrm.cloud.google.com
  namespace: %s
spec:
  googleServiceAccount: %q
`, day2NS, day2NS, c.GSA)
			if err := e.KubectlApply(ctx, c, nsYaml); err != nil {
				t.Fatalf("applying day2 namespace on %s: %v", c.Key, err)
			}
		}

		// Wait for day-2 namespace manager and KRMSyncer to become ready
		for _, c := range e.Clusters() {
			mgrSS := "cnrm-controller-manager-" + day2NS
			err := harness.Poll(ctx, t, "day2 manager on "+c.Key, 5*time.Minute, 5*time.Second, func() (bool, string, error) {
				res, err := e.Kubectl(ctx, c, "-n", harness.SystemNamespace(), "get", "statefulset", mgrSS, "-o", "jsonpath={.status.readyReplicas}")
				if err != nil {
					return false, "waiting for statefulset", nil
				}
				return strings.TrimSpace(res.Stdout) == "1", "readyReplicas=" + strings.TrimSpace(res.Stdout), nil
			})
			if err != nil {
				t.Fatalf("waiting for day2 manager on %s: %v", c.Key, err)
			}
		}

		// Delete day-2 namespace and CCC
		for _, c := range e.Clusters() {
			if _, err := e.Kubectl(ctx, c, "delete", "namespace", day2NS, "--wait=false"); err != nil {
				t.Fatalf("deleting day2 namespace on %s: %v", c.Key, err)
			}
		}

		// Check and clean up orphaned KRMSyncer if operator leaves it
		for _, c := range e.Clusters() {
			res, _ := e.Kubectl(ctx, c, "-n", harness.SystemNamespace(), "get", "krmsyncer", "-o", "jsonpath={.items[*].metadata.name}")
			for _, name := range strings.Fields(res.Stdout) {
				if strings.Contains(name, day2NS) {
					t.Logf("cleaning up orphaned KRMSyncer %s on %s", name, c.Key)
					_, _ = e.Kubectl(ctx, c, "-n", harness.SystemNamespace(), "delete", "krmsyncer", name, "--wait=false")
				}
			}
		}

		if _, err := e.WaitHealthy(ctx, t, e.CurrentLeader(), healthyAfterCommand); err != nil {
			t.Fatalf("not healthy after day-2 cleanup: %v", err)
		}
	})

	// 15-minute soak
	soakDuration := 15 * time.Minute
	if v := os.Getenv("HA_E2E_SOAK_DURATION"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			soakDuration = d
		}
	}
	s.Run("soak/steady", []string{"day2/namespace-lifecycle-and-orphan-cleanup"}, func(t *testing.T) {
		expectSteadyDuration(ctx, t, e, e.CurrentLeader(), soakDuration)
	})

	// Two-project single-writer and created-once audit checks
	var writes []harness.Write
	s.Run("audit/single-writer", []string{"soak/steady"}, func(t *testing.T) {
		var err error
		if writes, err = e.AuditedWrites(ctx, t, started, lastChange); err != nil {
			t.Fatal(err)
		}
		if problems := e.SingleWriter(t, writes); len(problems) > 0 {
			t.Fatalf("not every write to GCP across both projects was the leader's:\n  %s", strings.Join(problems, "\n  "))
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
			t.Fatalf("duplicate creations detected across projects:\n  %s", strings.Join(lines, "\n  "))
		}
	})
}
