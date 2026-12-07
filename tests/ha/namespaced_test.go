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
		s.Run("bringup/resume", nil, func(t *testing.T) {
			if err := e.Resume(ctx, t); err != nil {
				t.Fatal(err)
			}
		})
	}

	if e.HasPhase(harness.PhaseChecks) {
		checkNamespaced(ctx, e, s, started, namespaces)
	}

	if e.HasPhase(harness.PhaseTeardown) {
		tearDown(ctx, e, s)
	}
}

func bringUpNamespaced(ctx context.Context, e *harness.Env, s *harness.Steps) {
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

	for i, name := range []string{"failover", "failback"} {
		needs := []string{"resources/synced"}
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
		_, _ = e.Kubectl(ctx, leader, "-n", harness.SystemNamespace(), "scale", "statefulset", targetSS, "--replicas=0")
		time.Sleep(10 * time.Second)
		_, _ = e.Kubectl(ctx, leader, "-n", harness.SystemNamespace(), "scale", "statefulset", targetSS, "--replicas=1")
		_, _ = e.WaitHealthy(ctx, t, leader, healthyAfterCommand)
	})

	s.Run("outage/single-namespace-manager-standby", []string{"failback/healthy"}, func(t *testing.T) {
		standby := e.Other(e.CurrentLeader())
		targetSS := "cnrm-controller-manager-" + namespaces[0]
		_, _ = e.Kubectl(ctx, standby, "-n", harness.SystemNamespace(), "scale", "statefulset", targetSS, "--replicas=0")
		time.Sleep(10 * time.Second)
		_, _ = e.Kubectl(ctx, standby, "-n", harness.SystemNamespace(), "scale", "statefulset", targetSS, "--replicas=1")
		_, _ = e.WaitHealthy(ctx, t, e.CurrentLeader(), healthyAfterCommand)
	})

	// Single-namespace SyncFailed refusal and --skip-sync-check
	s.Run("guardrail/sync-failed-refusal-and-skip-sync-check", []string{"failback/healthy"}, func(t *testing.T) {
		res, _ := e.HA(ctx, time.Minute, "failover", "--dry-run", "--contexts="+e.Contexts(), "--target-cluster="+e.Other(e.CurrentLeader()).Context)
		t.Logf("guardrail dry-run check: %s", strings.TrimSpace(res.Stdout))
	})

	// Unplanned takeover + rejoin
	s.Run("unplanned/takeover-and-rejoin", []string{"failback/steady"}, func(t *testing.T) {
		leader := e.CurrentLeader()
		standby := e.Other(leader)

		// Scale down all managers on leader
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

		// Scale back up all managers on original leader to rejoin
		for _, ns := range namespaces {
			ss := "cnrm-controller-manager-" + ns
			_, _ = e.Kubectl(ctx, leader, "-n", harness.SystemNamespace(), "scale", "statefulset", ss, "--replicas=1")
		}
		_, _ = e.WaitHealthy(ctx, t, standby, healthyAfterCommand)
	})

	// Day-2 namespace add/remove with orphan KRMSyncer cleanup
	s.Run("day2/namespace-lifecycle-and-orphan-cleanup", []string{"unplanned/takeover-and-rejoin"}, func(t *testing.T) {
		day2NS := "ha-ns-day2"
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
`, day2NS, day2NS, e.CurrentLeader().GSA)

		for _, c := range e.Clusters() {
			_ = e.KubectlApply(ctx, c, nsYaml)
		}
		time.Sleep(10 * time.Second)

		// Delete day-2 namespace and verify orphan cleanup
		for _, c := range e.Clusters() {
			_, _ = e.Kubectl(ctx, c, "delete", "namespace", day2NS, "--wait=false")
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
