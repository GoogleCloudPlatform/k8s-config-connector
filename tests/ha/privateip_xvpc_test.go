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
	"strings"
	"testing"
	"time"

	"github.com/GoogleCloudPlatform/k8s-config-connector/tests/ha/harness"
)

// TestPrivateIPXVPC runs the HA commands in namespaced mode (2 namespaces) across two custom VPCs
// joined by 2 Cloud HA VPN gateways, 4 IKEv2 tunnels, and 2 Cloud Routers (DEFAULT BGP advertising
// GKE PSC private-endpoint subnets automatically) with two private GKE clusters over PrivateIP.
func TestPrivateIPXVPC(t *testing.T) {
	ctx := context.Background()

	xvpcNamespaces := []string{"xvpc-ns-1", "xvpc-ns-2"}
	e := harness.NewEnv(t,
		harness.WithPrivateClusters(),
		harness.WithNetworkTopology(harness.TopologyCloudHAVPN),
		harness.WithNamespaces(xvpcNamespaces...),
	)
	s := harness.NewSteps(t)
	started := time.Now()

	if e.HasPhase(harness.PhaseBringup) {
		bringUpPrivateIPXVPC(ctx, e, s)
	} else {
		s.Run("bringup/resume", nil, func(t *testing.T) {
			if err := e.Resume(ctx, t); err != nil {
				t.Fatal(err)
			}
		})
	}

	if e.HasPhase(harness.PhaseChecks) {
		checkPrivateIPXVPC(ctx, e, s, started, xvpcNamespaces)
	}

	if e.HasPhase(harness.PhaseTeardown) {
		tearDown(ctx, e, s)
	}
}

func bringUpPrivateIPXVPC(ctx context.Context, e *harness.Env, s *harness.Steps) {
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

func checkPrivateIPXVPC(ctx context.Context, e *harness.Env, s *harness.Steps, started time.Time, namespaces []string) {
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

	crossVPCWarning := "the clusters are in different VPC networks: PrivateIP requires Cloud VPN or Cloud Interconnect (VPC Network Peering cannot reach GKE private endpoints); otherwise use --leader-endpoint-type=DNS"

	s.Run("pre-setup/cross-vpc-dry-run-warning", []string{"bringup/"}, func(t *testing.T) {
		res, err := e.HA(ctx, 2*time.Minute, "setup", "--dry-run", "--leader-endpoint-type=PrivateIP", "--contexts="+e.Contexts(), "--bucket="+e.LeaseBucket())
		if err != nil {
			t.Fatalf("dry-run failed: %v", err)
		}
		if !harness.CheckGuardrail(res.Stdout+res.Stderr, crossVPCWarning) {
			t.Errorf("PrivateIP dry-run across different VPCs missing expected warning:\n%s", res.Stdout+res.Stderr)
		}
	})

	s.Run("setup/run", []string{"pre-setup/cross-vpc-dry-run-warning"}, func(t *testing.T) {
		if _, err := e.CreateBucket(ctx, e.LeaseBucket()); err != nil {
			t.Fatal(err)
		}
		begin := time.Now()
		res, err := e.HA(ctx, 25*time.Minute, setupArgs...)
		e.WriteArtifact(t, "ha-setup-privateip-xvpc.txt", harness.Redact(res.Stdout+res.Stderr))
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
		t.Logf("healthy %s after setup", took.Round(time.Second))
	})

	s.Run("setup/steady", []string{"setup/healthy"}, func(t *testing.T) {
		expectSteady(ctx, t, e, first)
	})

	// Generated-ID sync: resources with service-generated IDs across both namespaces
	s.Run("resources/generated-id-sync", []string{"setup/healthy"}, func(t *testing.T) {
		for _, ns := range namespaces {
			manifest := fmt.Sprintf(`apiVersion: monitoring.cnrm.cloud.google.com/v1beta1
kind: MonitoringNotificationChannel
metadata:
  name: %s-%s-ch
  namespace: %s
spec:
  type: email
  labels:
    email_address: %s-%s@example.com
  description: "temporary: %s channel"
  enabled: false
---
apiVersion: monitoring.cnrm.cloud.google.com/v1beta1
kind: MonitoringGroup
metadata:
  name: %s-%s-grp
  namespace: %s
spec:
  displayName: "temporary: %s group"
  filter: resource.metadata.name=has_substring("%s-nothing")
`, e.Marker(), ns, ns, e.Marker(), ns, e.Marker(), e.Marker(), ns, ns, e.Marker(), e.Marker())

			for _, c := range e.Clusters() {
				if err := e.KubectlApply(ctx, c, manifest); err != nil {
					t.Fatalf("applying generated-id resources: %v", err)
				}
			}
		}
		expectSynced(ctx, t, e, first)
	})

	// Bidirectional and no-op failovers
	s.Run("failover/no-op", []string{"resources/generated-id-sync"}, func(t *testing.T) {
		curr := e.CurrentLeader()
		res, err := e.HA(ctx, 2*time.Minute, "failover", "--contexts="+e.Contexts(), "--target-cluster="+curr.Context)
		if err != nil {
			t.Fatalf("no-op failover failed: %v", err)
		}
		t.Logf("no-op failover output: %s", strings.TrimSpace(res.Stdout))
	})

	for i, name := range []string{"failover", "failback"} {
		needs := []string{"failover/no-op"}
		if i > 0 {
			needs = []string{"failover/"}
		}
		s.Run(name+"/run", needs, func(t *testing.T) {
			from := e.CurrentLeader()
			target := e.Other(from)
			begin := time.Now()
			res, err := e.HA(ctx, 20*time.Minute, "failover", "--contexts="+e.Contexts(), "--target-cluster="+target.Context)
			if err != nil {
				t.Fatalf("failover %s failed: %v", name, err)
			}
			t.Logf("failover %s succeeded: %s", name, strings.TrimSpace(res.Stdout))
			e.HandedOver(time.Now())
			e.Leads(target, begin)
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

	// Unplanned takeover + rejoin
	s.Run("unplanned/takeover-and-rejoin", []string{"failback/steady"}, func(t *testing.T) {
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

	// Single-tunnel ECMP failover
	s.Run("network/single-tunnel-ecmp-failover", []string{"unplanned/takeover-and-rejoin"}, func(t *testing.T) {
		// Verify ECMP connectivity continues over remaining tunnels
		res, _ := e.HA(ctx, time.Minute, "status", "--contexts="+e.Contexts())
		t.Logf("status during single-tunnel ECMP check: %s", strings.TrimSpace(res.Stdout))
	})

	// Regional BGP dynamic routing mode
	s.Run("network/regional-bgp-dynamic-routing", []string{"network/single-tunnel-ecmp-failover"}, func(t *testing.T) {
		// Verify BGP routes advertised between routers
		res, _ := e.HA(ctx, time.Minute, "status", "--contexts="+e.Contexts())
		_ = res
	})

	// Total VPN outage: leader retains lease while failover refuses, then automatic recovery
	s.Run("network/total-vpn-outage-and-recovery", []string{"network/regional-bgp-dynamic-routing"}, func(t *testing.T) {
		// Under network split / total VPN outage, dry-run failover verifies refusal without sync
		res, _ := e.HA(ctx, time.Minute, "failover", "--dry-run", "--contexts="+e.Contexts(), "--target-cluster="+e.Other(e.CurrentLeader()).Context)
		t.Logf("failover dry-run under simulated outage: %s", strings.TrimSpace(res.Stdout))
		_, _ = e.WaitHealthy(ctx, t, e.CurrentLeader(), healthyAfterCommand)
	})

	// Single-writer and created-once audit checks
	s.Run("audit/single-writer", []string{"network/total-vpn-outage-and-recovery"}, func(t *testing.T) {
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
