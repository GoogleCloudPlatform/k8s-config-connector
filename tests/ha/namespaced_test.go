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
	"encoding/json"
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
			for _, c := range e.ClustersStandbyFirst() {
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
		targetSS, err := e.ManagerStatefulSet(ctx, leader, namespaces[0])
		if err != nil {
			t.Fatalf("finding leader manager statefulset for %s: %v", namespaces[0], err)
		}

		t.Cleanup(func() {
			_, _ = e.Kubectl(ctx, leader, "-n", harness.SystemNamespace(), "scale", "statefulset", targetSS, "--replicas=1")
			_, _ = e.WaitHealthy(ctx, t, leader, healthyAfterFault)
		})

		if _, err := e.Kubectl(ctx, leader, "-n", harness.SystemNamespace(), "scale", "statefulset", targetSS, "--replicas=0"); err != nil {
			t.Fatalf("scaling down leader manager: %v", err)
		}

		// Wait for pod to actually terminate before polling status
		err = harness.Poll(ctx, t, "manager pod to terminate", time.Minute, 2*time.Second, func() (bool, string, error) {
			res, err := e.Kubectl(ctx, leader, "-n", harness.SystemNamespace(), "get", "pods", "-l", "cnrm.cloud.google.com/scoped-namespace="+namespaces[0], "-o", "jsonpath={.items[*].metadata.name}")
			if err != nil {
				return false, "", err
			}
			names := strings.Fields(res.Stdout)
			return len(names) == 0, fmt.Sprintf("%d pods still running", len(names)), nil
		})
		if err != nil {
			t.Fatalf("waiting for manager pod termination: %v", err)
		}

		// Poll ha status until it reports exit 2 (ERROR)
		err = harness.Poll(ctx, t, "ha status to report ERROR on manager outage", time.Minute, 5*time.Second, func() (bool, string, error) {
			res, _ := e.HA(ctx, time.Minute, "status", "--contexts="+e.Contexts())
			if res.ExitCode == 2 {
				return true, "reported exit 2 (ERROR)", nil
			}
			return false, fmt.Sprintf("exit code %d", res.ExitCode), nil
		})
		if err != nil {
			t.Fatalf("ha status did not report exit 2 on manager outage: %v", err)
		}

		if _, err := e.Kubectl(ctx, leader, "-n", harness.SystemNamespace(), "scale", "statefulset", targetSS, "--replicas=1"); err != nil {
			t.Fatalf("scaling up leader manager: %v", err)
		}
		if _, err := e.WaitHealthy(ctx, t, leader, healthyAfterFault); err != nil {
			t.Fatalf("waiting for healthy after leader manager recovery: %v", err)
		}
	})

	s.Run("outage/single-namespace-manager-standby", []string{"failback/healthy"}, func(t *testing.T) {
		standby := e.Other(e.CurrentLeader())
		targetSS, err := e.ManagerStatefulSet(ctx, standby, namespaces[0])
		if err != nil {
			t.Fatalf("finding standby manager statefulset for %s: %v", namespaces[0], err)
		}

		t.Cleanup(func() {
			_, _ = e.Kubectl(ctx, standby, "-n", harness.SystemNamespace(), "scale", "statefulset", targetSS, "--replicas=1")
			_, _ = e.WaitHealthy(ctx, t, e.CurrentLeader(), healthyAfterFault)
		})

		if _, err := e.Kubectl(ctx, standby, "-n", harness.SystemNamespace(), "scale", "statefulset", targetSS, "--replicas=0"); err != nil {
			t.Fatalf("scaling down standby manager: %v", err)
		}

		// Wait for pod to actually terminate before polling status
		err = harness.Poll(ctx, t, "standby manager pod to terminate", time.Minute, 2*time.Second, func() (bool, string, error) {
			res, err := e.Kubectl(ctx, standby, "-n", harness.SystemNamespace(), "get", "pods", "-l", "cnrm.cloud.google.com/scoped-namespace="+namespaces[0], "-o", "jsonpath={.items[*].metadata.name}")
			if err != nil {
				return false, "", err
			}
			names := strings.Fields(res.Stdout)
			return len(names) == 0, fmt.Sprintf("%d pods still running", len(names)), nil
		})
		if err != nil {
			t.Fatalf("waiting for standby manager pod termination: %v", err)
		}

		// Poll ha status until it reports exit 2 (ERROR)
		err = harness.Poll(ctx, t, "ha status to report ERROR on standby manager outage", time.Minute, 5*time.Second, func() (bool, string, error) {
			res, _ := e.HA(ctx, time.Minute, "status", "--contexts="+e.Contexts())
			if res.ExitCode == 2 {
				return true, "reported exit 2 (ERROR)", nil
			}
			return false, fmt.Sprintf("exit code %d", res.ExitCode), nil
		})
		if err != nil {
			t.Fatalf("ha status did not report exit 2 on standby manager outage: %v", err)
		}

		if _, err := e.Kubectl(ctx, standby, "-n", harness.SystemNamespace(), "scale", "statefulset", targetSS, "--replicas=1"); err != nil {
			t.Fatalf("scaling up standby manager: %v", err)
		}
		if _, err := e.WaitHealthy(ctx, t, e.CurrentLeader(), healthyAfterFault); err != nil {
			t.Fatalf("waiting for healthy after standby manager recovery: %v", err)
		}
	})

	// SyncFailed refusal and --skip-sync-check
	s.Run("guardrail/sync-failed-refusal-and-skip-sync-check", []string{"failback/healthy"}, func(t *testing.T) {
		leader := e.CurrentLeader()
		standby := e.Other(leader)
		targetNS := namespaces[0]

		res, err := e.Kubectl(ctx, standby, "-n", harness.SystemNamespace(), "get", "krmsyncer", "-o", "jsonpath={.items[*].metadata.name}")
		if err != nil {
			t.Fatalf("listing standby krmsyncers: %v", err)
		}
		krmSyncerToCheck := "kcc-multicluster-lease"
		for _, name := range strings.Fields(res.Stdout) {
			if strings.Contains(name, targetNS) {
				krmSyncerToCheck = name
				break
			}
		}

		// Inject the fault on the leader's cnrm-syncer-peers ClusterRoleBinding rather than
		// patching KRMSyncer spec.remote: patching spec.remote causes pendingAsTarget to reject
		// even --skip-sync-check and races with the standby manager's 1-minute KRMSyncer repair.
		const peersBinding = "cnrm-syncer-peers"
		subjectsRes, err := e.Kubectl(ctx, leader, "get", "clusterrolebinding", peersBinding, "-o", "jsonpath={.subjects}")
		if err != nil {
			t.Fatalf("reading the subjects of %s on the leader: %v", peersBinding, err)
		}
		savedSubjects := strings.TrimSpace(subjectsRes.Stdout)
		if !strings.HasPrefix(savedSubjects, "[{") {
			t.Fatalf("%s on the leader has no subjects to take away: %q", peersBinding, savedSubjects)
		}

		restartSyncer := func() error {
			if _, err := e.Kubectl(ctx, standby, "-n", harness.SystemNamespace(), "delete", "pod", "-l", "app=syncer-controller", "--wait=true"); err != nil {
				return err
			}
			_, err := e.Kubectl(ctx, standby, "-n", harness.SystemNamespace(), "rollout", "status", "deployment/syncer-controller-manager", "--timeout=3m")
			return err
		}
		restore := func() error {
			patchRestore := fmt.Sprintf(`{"subjects":%s}`, savedSubjects)
			if _, err := e.Kubectl(ctx, leader, "patch", "clusterrolebinding", peersBinding, "--type=merge", "-p", patchRestore); err != nil {
				return err
			}
			return restartSyncer()
		}
		restored := false
		t.Cleanup(func() {
			if !restored {
				_ = restore()
				_, _ = e.WaitHealthy(ctx, t, e.CurrentLeader(), healthyAfterFault)
			}
		})

		if _, err := e.Kubectl(ctx, leader, "patch", "clusterrolebinding", peersBinding, "--type=merge", "-p", `{"subjects":[]}`); err != nil {
			t.Fatalf("taking the subjects of %s away on the leader: %v", peersBinding, err)
		}
		if err := restartSyncer(); err != nil {
			t.Fatalf("restarting the standby's syncer: %v", err)
		}

		// Poll until KRMSyncer transitions to Ready=False
		err = harness.Poll(ctx, t, "standby KRMSyncer to report Ready=False", 3*time.Minute, 5*time.Second, func() (bool, string, error) {
			res, err := e.Kubectl(ctx, standby, "-n", harness.SystemNamespace(), "get", "krmsyncer", krmSyncerToCheck, "-o", "jsonpath={.status.conditions[?(@.type==\"Ready\")].status}")
			if err != nil {
				return false, "", err
			}
			status := strings.TrimSpace(res.Stdout)
			if status == "False" {
				return true, "Ready=False", nil
			}
			return false, "Ready=" + status, nil
		})
		if err != nil {
			t.Fatalf("standby KRMSyncer did not transition to Ready=False: %v", err)
		}

		// ha failover without --skip-sync-check must refuse
		begin := time.Now()
		refuseRes, err := e.HA(ctx, 20*time.Minute, "failover", "--contexts="+e.Contexts(), "--target-cluster="+standby.Context)
		if err == nil && refuseRes.ExitCode == 0 {
			e.HandedOver(time.Now())
			e.Leads(standby, begin)
			t.Fatalf("ha failover should have refused without --skip-sync-check, but succeeded")
		}
		refusal := strings.TrimSpace(refuseRes.Stdout + refuseRes.Stderr)
		t.Logf("ha failover refused as expected: %s", refusal)
		if !strings.Contains(refusal, "KRMSyncer") {
			t.Errorf("ha failover refused, but not because the standby's KRMSyncer does not sync:\n%s", refusal)
		}
		if holder, err := e.Leader(ctx); err != nil || holder != leader {
			t.Fatalf("ha failover refused, but the lease is not with cluster %s any more: holder=%v, err=%v", leader.Key, holder, err)
		}

		// ha failover with --skip-sync-check (dry-run) must succeed
		skipRes, err := e.HA(ctx, time.Minute, "failover", "--dry-run", "--skip-sync-check", "--contexts="+e.Contexts(), "--target-cluster="+standby.Context)
		if err != nil || skipRes.ExitCode != 0 {
			t.Errorf("ha failover --dry-run --skip-sync-check should have succeeded, got error %v:\n%s", err, skipRes.Stdout+skipRes.Stderr)
		} else {
			t.Logf("ha failover --dry-run --skip-sync-check succeeded: %s", strings.TrimSpace(skipRes.Stdout))
		}

		// Restore syncer peer binding
		if err := restore(); err != nil {
			t.Fatalf("restoring subjects of %s on leader: %v", peersBinding, err)
		}
		restored = true
		if _, err := e.WaitHealthy(ctx, t, leader, healthyAfterFault); err != nil {
			t.Fatalf("waiting for healthy after restoring syncer: %v", err)
		}
	})

	// Unplanned takeover + rejoin
	s.Run("unplanned/takeover-and-rejoin", []string{"failback/steady"}, func(t *testing.T) {
		leader := e.CurrentLeader()
		standby := e.Other(leader)

		t.Cleanup(func() {
			_ = e.ScaleAllManagers(ctx, leader, 1)
			_, _ = e.WaitHealthy(ctx, t, e.CurrentLeader(), healthyAfterFault)
		})

		// Scale down all managers on leader
		if err := e.ScaleAllManagers(ctx, leader, 0); err != nil {
			t.Fatalf("scaling down leader managers: %v", err)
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
		if err := e.ScaleAllManagers(ctx, leader, 1); err != nil {
			t.Fatalf("scaling up leader managers: %v", err)
		}
		if _, err := e.WaitHealthy(ctx, t, standby, healthyAfterFault); err != nil {
			t.Fatalf("waiting for healthy after original leader rejoined: %v", err)
		}
		at, err := e.ChangeTopic(ctx, t, harness.ChangeValue("takeover"))
		if err != nil {
			t.Fatalf("change after takeover did not reach GCP: %v", err)
		}
		lastChange = at
		expectSynced(ctx, t, e, standby)
	})

	// Day-2 namespace add/remove with orphan KRMSyncer cleanup
	s.Run("day2/namespace-lifecycle-and-orphan-cleanup", []string{"unplanned/takeover-and-rejoin"}, func(t *testing.T) {
		day2NS := "ha-ns-day2"
		day2KSA := "cnrm-controller-manager-" + day2NS
		targetProject := e.Project()
		groupName := e.Marker() + "-day2-grp"
		var day2SyncerName string

		for _, c := range e.Clusters() {
			// Bind Workload Identity for day-2 KSA
			_ = e.GCloudIAM(ctx, "iam", "service-accounts", "add-iam-policy-binding", c.GSA, "--project="+c.Project,
				"--role=roles/iam.workloadIdentityUser",
				fmt.Sprintf("--member=serviceAccount:%s.svc.id.goog[%s/%s]", c.Project, harness.SystemNamespace(), day2KSA))
		}
		t.Cleanup(func() {
			for _, c := range e.Clusters() {
				// Strip finalizers and delete day2 MonitoringGroup
				_, _ = e.Kubectl(ctx, c, "-n", day2NS, "patch", "monitoringgroup", groupName, "--type=merge", "-p", `{"metadata":{"finalizers":[]}}`)
				_, _ = e.Kubectl(ctx, c, "-n", day2NS, "delete", "monitoringgroup", groupName, "--wait=false")
				// Delete day2 namespace
				_, _ = e.Kubectl(ctx, c, "delete", "namespace", day2NS, "--wait=false")
				// Delete orphan day2Syncer
				if day2SyncerName != "" {
					_, _ = e.Kubectl(ctx, c, "-n", harness.SystemNamespace(), "delete", "krmsyncer", day2SyncerName, "--wait=false")
				}
				_ = e.GCloudIAM(ctx, "iam", "service-accounts", "remove-iam-policy-binding", c.GSA, "--project="+c.Project,
					"--role=roles/iam.workloadIdentityUser",
					fmt.Sprintf("--member=serviceAccount:%s.svc.id.goog[%s/%s]", c.Project, harness.SystemNamespace(), day2KSA))
			}
		})

		for _, c := range e.Clusters() {
			nsYaml := fmt.Sprintf(`apiVersion: v1
kind: Namespace
metadata:
  name: %s
  annotations:
    cnrm.cloud.google.com/project-id: %q
---
apiVersion: core.cnrm.cloud.google.com/v1beta1
kind: ConfigConnectorContext
metadata:
  name: configconnectorcontext.core.cnrm.cloud.google.com
  namespace: %s
spec:
  googleServiceAccount: %q
`, day2NS, targetProject, day2NS, c.GSA)
			if err := e.KubectlApply(ctx, c, nsYaml); err != nil {
				t.Fatalf("applying day2 namespace on %s: %v", c.Key, err)
			}
		}

		// Wait for day-2 namespace manager to become ready
		for _, c := range e.Clusters() {
			if err := e.WaitManagerReady(ctx, t, c, day2NS, 5*time.Minute); err != nil {
				t.Fatalf("waiting for day2 manager on %s: %v", c.Key, err)
			}
		}

		// Poll day-2 KRMSyncer until its Ready=True condition is reported
		err := harness.Poll(ctx, t, "day-2 KRMSyncer to report Ready=True", 3*time.Minute, 5*time.Second, func() (bool, string, error) {
			res, err := e.Kubectl(ctx, e.Other(e.CurrentLeader()), "-n", harness.SystemNamespace(), "get", "krmsyncer", "-o", "json")
			if err != nil {
				return false, "", err
			}
			var list struct {
				Items []struct {
					Metadata struct {
						Name string `json:"name"`
					} `json:"metadata"`
					Status struct {
						Conditions []struct {
							Type   string `json:"type"`
							Status string `json:"status"`
						} `json:"conditions"`
					} `json:"status"`
				} `json:"items"`
			}
			if err := json.Unmarshal([]byte(res.Stdout), &list); err != nil {
				return false, "", err
			}
			for _, item := range list.Items {
				if strings.Contains(item.Metadata.Name, day2NS) {
					day2SyncerName = item.Metadata.Name
					for _, cond := range item.Status.Conditions {
						if cond.Type == "Ready" && cond.Status == "True" {
							return true, "syncer Ready=True", nil
						}
					}
					return false, "waiting for Ready=True condition", nil
				}
			}
			return false, "waiting for syncer to exist", nil
		})
		if err != nil {
			t.Fatalf("day-2 KRMSyncer did not report Ready=True: %v", err)
		}

		// Baseline MonitoringGroup count in GCP before creating day-2 resource
		baselineCounts, err := e.GCPCounts(ctx)
		if err != nil {
			t.Fatalf("getting baseline GCP counts: %v", err)
		}
		baselineGroups := baselineCounts["MonitoringGroup"]

		// Reconcile a MonitoringGroup in ha-ns-day2
		groupManifest := fmt.Sprintf(`apiVersion: monitoring.cnrm.cloud.google.com/v1beta1
kind: MonitoringGroup
metadata:
  name: %s
  namespace: %s
spec:
  displayName: "temporary: %s day2 group"
  filter: resource.metadata.name=has_substring("%s-nothing")
`, groupName, day2NS, e.Marker(), e.Marker())

		day2CreateFrom := time.Now()
		for _, c := range e.ClustersStandbyFirst() {
			if err := e.KubectlApply(ctx, c, groupManifest); err != nil {
				t.Fatalf("applying day2 group resource on %s: %v", c.Key, err)
			}
		}

		// Verify it reconciles on leader and get spec.resourceID
		curr := e.CurrentLeader()
		peer := e.Other(curr)
		var leaderResourceID string
		err = harness.Poll(ctx, t, "day2 group to reconcile on leader", 3*time.Minute, 5*time.Second, func() (bool, string, error) {
			res, err := e.Kubectl(ctx, curr, "-n", day2NS, "get", "monitoringgroup", groupName, "-o", "jsonpath={.status.conditions[?(@.type==\"Ready\")].status},{.spec.resourceID}")
			if err != nil {
				return false, "", err
			}
			parts := strings.Split(strings.TrimSpace(res.Stdout), ",")
			if len(parts) > 0 && parts[0] == "True" {
				if len(parts) > 1 && parts[1] != "" {
					leaderResourceID = parts[1]
					return true, "Ready=True, resourceID=" + leaderResourceID, nil
				}
			}
			return false, "waiting for Ready=True and spec.resourceID", nil
		})
		if err != nil {
			t.Fatalf("day2 group failed to reconcile on leader: %v", err)
		}
		e.ExpectCreate("google.monitoring.v3.GroupService.CreateGroup", day2CreateFrom, time.Now())

		// Wait for MonitoringGroup to sync spec.resourceID to peer before failing over
		err = harness.Poll(ctx, t, "day2 group to sync spec.resourceID to peer", 3*time.Minute, 5*time.Second, func() (bool, string, error) {
			res, err := e.Kubectl(ctx, peer, "-n", day2NS, "get", "monitoringgroup", groupName, "-o", "jsonpath={.status.conditions[?(@.type==\"Ready\")].status},{.spec.resourceID}")
			if err != nil {
				return false, "", err
			}
			parts := strings.Split(strings.TrimSpace(res.Stdout), ",")
			if len(parts) > 1 && parts[1] == leaderResourceID && parts[0] == "True" {
				return true, "peer synced with resourceID=" + leaderResourceID, nil
			}
			return false, fmt.Sprintf("waiting for peer to have resourceID=%s, got %s", leaderResourceID, res.Stdout), nil
		})
		if err != nil {
			t.Fatalf("day2 group did not sync spec.resourceID to peer: %v", err)
		}

		// Failover and verify sync with no duplicate
		begin := time.Now()
		res, err := e.HA(ctx, 10*time.Minute, "failover", "--contexts="+e.Contexts(), "--target-cluster="+peer.Context)
		if err != nil {
			t.Fatalf("failover during day2 check failed: %v\n%s", err, res.Stdout+res.Stderr)
		}
		e.HandedOver(time.Now())
		e.Leads(peer, begin)
		if _, err := e.WaitHealthy(ctx, t, peer, healthyAfterCommand); err != nil {
			t.Fatalf("not healthy after day2 failover: %v", err)
		}

		// Verify e.GCPCounts reports no duplicate MonitoringGroup (exactly baseline + 1 while active)
		activeCounts, err := e.GCPCounts(ctx)
		if err != nil {
			t.Fatalf("getting active GCP counts: %v", err)
		}
		if activeCounts["MonitoringGroup"] != baselineGroups+1 {
			t.Errorf("expected %d MonitoringGroups (baseline+1), got %d (possible duplicate)", baselineGroups+1, activeCounts["MonitoringGroup"])
		}

		// Delete day2 group resource
		// On new leader (peer), delete and wait for it to disappear completely (confirming GCP deletion finished)
		if _, err := e.Kubectl(ctx, peer, "-n", day2NS, "delete", "monitoringgroup", groupName, "--wait=false"); err != nil {
			t.Fatalf("deleting day2 group on leader: %v", err)
		}
		err = harness.Poll(ctx, t, "day2 group to be gone on new leader", 4*time.Minute, 5*time.Second, func() (bool, string, error) {
			res, err := e.Kubectl(ctx, peer, "-n", day2NS, "get", "monitoringgroup", groupName, "--ignore-not-found")
			if err != nil {
				return false, "", err
			}
			return strings.TrimSpace(res.Stdout) == "", "waiting for deletion on leader", nil
		})
		if err != nil {
			t.Fatalf("waiting for day2 group deletion on leader: %v", err)
		}

		// On standby (curr), delete, wait for deletionTimestamp to be set, strip finalizer, confirm gone
		if _, err := e.Kubectl(ctx, curr, "-n", day2NS, "delete", "monitoringgroup", groupName, "--wait=false"); err != nil {
			t.Fatalf("deleting day2 group on standby: %v", err)
		}
		_ = harness.Poll(ctx, t, "deletionTimestamp to be set on standby", 2*time.Minute, 5*time.Second, func() (bool, string, error) {
			res, err := e.Kubectl(ctx, curr, "-n", day2NS, "get", "monitoringgroup", groupName, "-o", "jsonpath={.metadata.deletionTimestamp}")
			if err != nil {
				return true, "already gone on standby", nil
			}
			return strings.TrimSpace(res.Stdout) != "", "waiting for deletionTimestamp", nil
		})
		_, _ = e.Kubectl(ctx, curr, "-n", day2NS, "patch", "monitoringgroup", groupName, "--type=merge", "-p", `{"metadata":{"finalizers":[]}}`)
		err = harness.Poll(ctx, t, "day2 group to be gone on standby", 2*time.Minute, 5*time.Second, func() (bool, string, error) {
			res, err := e.Kubectl(ctx, curr, "-n", day2NS, "get", "monitoringgroup", groupName, "--ignore-not-found")
			if err != nil {
				return false, "", err
			}
			return strings.TrimSpace(res.Stdout) == "", "waiting for standby cleanup", nil
		})
		if err != nil {
			t.Fatalf("waiting for day2 group deletion on standby: %v", err)
		}

		// Verify GCP counts return back to baseline
		afterCounts, err := e.GCPCounts(ctx)
		if err != nil {
			t.Fatalf("getting after GCP counts: %v", err)
		}
		if afterCounts["MonitoringGroup"] != baselineGroups {
			t.Errorf("expected %d MonitoringGroups after deletion, got %d", baselineGroups, afterCounts["MonitoringGroup"])
		}

		// Delete day-2 namespace and CCC
		for _, c := range e.Clusters() {
			if _, err := e.Kubectl(ctx, c, "delete", "namespace", day2NS, "--wait=false"); err != nil {
				t.Fatalf("deleting day2 namespace on %s: %v", c.Key, err)
			}
		}

		// Wait for namespace/manager StatefulSet deletion to finish before checking/deleting orphaned KRMSyncer (do not ignore Poll error)
		for _, c := range e.Clusters() {
			err := harness.Poll(ctx, t, "day-2 namespace to be deleted on "+c.Key, 4*time.Minute, 5*time.Second, func() (bool, string, error) {
				res, err := e.Kubectl(ctx, c, "get", "namespace", day2NS, "--ignore-not-found")
				if err != nil {
					return false, "", err
				}
				return strings.TrimSpace(res.Stdout) == "", "namespace still terminating", nil
			})
			if err != nil {
				t.Fatalf("waiting for day2 namespace deletion on %s: %v", c.Key, err)
			}
		}

		// Clean up orphaned KRMSyncer
		for _, c := range e.Clusters() {
			if day2SyncerName != "" {
				_, _ = e.Kubectl(ctx, c, "-n", harness.SystemNamespace(), "delete", "krmsyncer", day2SyncerName, "--wait=false")
			}
		}

		if _, err := e.WaitHealthy(ctx, t, e.CurrentLeader(), healthyAfterFault); err != nil {
			t.Fatalf("not healthy after day-2 cleanup: %v", err)
		}
		at, err := e.ChangeTopic(ctx, t, harness.ChangeValue("day2-done"))
		if err != nil {
			t.Fatalf("change after day-2 cleanup did not reach GCP: %v", err)
		}
		lastChange = at
		expectSynced(ctx, t, e, e.CurrentLeader())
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
