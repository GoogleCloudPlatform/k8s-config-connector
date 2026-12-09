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
		s.Assume("bringup/")
		if err := e.Resume(ctx, t); err != nil {
			t.Fatal(err)
		}
	}

	if e.HasPhase(harness.PhaseChecks) {
		checkPrivateIPXVPC(ctx, e, s, started, xvpcNamespaces)
		e.CollectEvidence(ctx, t)
	}

	if e.HasPhase(harness.PhaseTeardown) {
		tearDown(ctx, e, s)
	}
}

func bringUpPrivateIPXVPC(ctx context.Context, e *harness.Env, s *harness.Steps) {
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
		var allManifests []string
		for _, ns := range namespaces {
			m := fmt.Sprintf(`apiVersion: pubsub.cnrm.cloud.google.com/v1beta1
kind: PubSubTopic
metadata:
  name: %s-%s-topic
  namespace: %s
  labels:
    purpose: temporary
    change: initial
---
apiVersion: monitoring.cnrm.cloud.google.com/v1beta1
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
`, e.Marker(), ns, ns, e.Marker(), ns, ns, e.Marker(), ns, e.Marker(), e.Marker(), ns, ns, e.Marker(), e.Marker())
			allManifests = append(allManifests, m)
		}
		manifest := strings.Join(allManifests, "\n---\n")
		e.SetResourceManifest(manifest)

		for _, c := range e.Clusters() {
			if err := e.KubectlApply(ctx, c, manifest); err != nil {
				t.Fatalf("applying generated-id resources: %v", err)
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

	// Unplanned takeover + rejoin: wait for automatic lease takeover
	s.Run("unplanned/takeover-and-rejoin", []string{"failback/steady"}, func(t *testing.T) {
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

	// Single-tunnel ECMP failover
	s.Run("network/single-tunnel-ecmp-failover", []string{"unplanned/takeover-and-rejoin"}, func(t *testing.T) {
		rA := fmt.Sprintf("%s-router-a", e.Marker())
		regionA := e.Clusters()[0].Region
		peerA0 := fmt.Sprintf("%s-peer-a0", e.Marker())
		ifA0 := fmt.Sprintf("%s-if-a0", e.Marker())
		proj := e.Clusters()[0].Project

		t.Cleanup(func() {
			_, _ = e.GCloud(ctx, "compute", "routers", "add-bgp-peer", rA, "--project="+proj,
				"--region="+regionA, "--interface-name="+ifA0, "--peer-name="+peerA0,
				"--peer-ip-address=169.254.0.2", "--peer-asn=65002", "--advertisement-mode=DEFAULT")
			_, _ = e.WaitHealthy(ctx, t, e.CurrentLeader(), healthyAfterCommand)
		})

		// Remove one BGP peer on router A to disable one tunnel
		if _, err := e.GCloud(ctx, "compute", "routers", "remove-bgp-peer", rA, "--project="+proj, "--peer-name="+peerA0, "--region="+regionA, "--quiet"); err != nil {
			t.Fatalf("disabling BGP peer for single-tunnel ECMP check: %v", err)
		}

		// Verify ECMP failover keeps ha status HEALTHY
		if _, err := e.WaitHealthy(ctx, t, e.CurrentLeader(), healthyAfterCommand); err != nil {
			t.Fatalf("group not healthy during ECMP failover: %v", err)
		}

		// Verify sync working across a live mutation
		at, err := e.ChangeTopic(ctx, t, harness.ChangeValue("ecmp-failover"))
		if err != nil {
			t.Fatalf("mutation failed during ECMP failover: %v", err)
		}
		lastChange = at
		expectSynced(ctx, t, e, e.CurrentLeader())

		// Restore BGP peer
		if _, err := e.GCloud(ctx, "compute", "routers", "add-bgp-peer", rA, "--project="+proj,
			"--region="+regionA, "--interface-name="+ifA0, "--peer-name="+peerA0,
			"--peer-ip-address=169.254.0.2", "--peer-asn=65002", "--advertisement-mode=DEFAULT"); err != nil {
			t.Fatalf("restoring BGP peer: %v", err)
		}
		if _, err := e.WaitHealthy(ctx, t, e.CurrentLeader(), healthyAfterCommand); err != nil {
			t.Fatalf("waiting for healthy after restoring BGP peer: %v", err)
		}
	})

	// Regional BGP dynamic routing mode
	s.Run("network/regional-bgp-dynamic-routing", []string{"network/single-tunnel-ecmp-failover"}, func(t *testing.T) {
		netA := fmt.Sprintf("%s-net-a", e.Marker())
		netB := fmt.Sprintf("%s-net-b", e.Marker())
		proj := e.Clusters()[0].Project

		t.Cleanup(func() {
			_, _ = e.GCloud(ctx, "compute", "networks", "update", netA, "--project="+proj, "--bgp-routing-mode=GLOBAL")
			_, _ = e.GCloud(ctx, "compute", "networks", "update", netB, "--project="+proj, "--bgp-routing-mode=GLOBAL")
			_, _ = e.WaitHealthy(ctx, t, e.CurrentLeader(), healthyAfterCommand)
		})

		// Switch VPC dynamic routing mode to REGIONAL
		if _, err := e.GCloud(ctx, "compute", "networks", "update", netA, "--project="+proj, "--bgp-routing-mode=REGIONAL"); err != nil {
			t.Fatalf("switching netA to REGIONAL routing: %v", err)
		}
		if _, err := e.GCloud(ctx, "compute", "networks", "update", netB, "--project="+proj, "--bgp-routing-mode=REGIONAL"); err != nil {
			t.Fatalf("switching netB to REGIONAL routing: %v", err)
		}

		// Verify connectivity and sync
		res, _ := e.HA(ctx, time.Minute, "status", "--contexts="+e.Contexts())
		t.Logf("ha status with REGIONAL routing: exit %d\n%s", res.ExitCode, strings.TrimSpace(res.Stdout))
		expectSynced(ctx, t, e, e.CurrentLeader())

		// Restore dynamic routing mode to GLOBAL
		if _, err := e.GCloud(ctx, "compute", "networks", "update", netA, "--project="+proj, "--bgp-routing-mode=GLOBAL"); err != nil {
			t.Fatalf("restoring netA to GLOBAL routing: %v", err)
		}
		if _, err := e.GCloud(ctx, "compute", "networks", "update", netB, "--project="+proj, "--bgp-routing-mode=GLOBAL"); err != nil {
			t.Fatalf("restoring netB to GLOBAL routing: %v", err)
		}
		if _, err := e.WaitHealthy(ctx, t, e.CurrentLeader(), healthyAfterCommand); err != nil {
			t.Fatalf("waiting for healthy after restoring GLOBAL routing: %v", err)
		}
	})

	// Total VPN outage: leader retains lease while failover refuses, then automatic recovery
	s.Run("network/total-vpn-outage-and-recovery", []string{"network/regional-bgp-dynamic-routing"}, func(t *testing.T) {
		leader := e.CurrentLeader()
		standby := e.Other(leader)
		proj := e.Clusters()[0].Project
		regionA := e.Clusters()[0].Region
		rA := fmt.Sprintf("%s-router-a", e.Marker())
		peerA0 := fmt.Sprintf("%s-peer-a0", e.Marker())
		peerA1 := fmt.Sprintf("%s-peer-a1", e.Marker())
		ifA0 := fmt.Sprintf("%s-if-a0", e.Marker())
		ifA1 := fmt.Sprintf("%s-if-a1", e.Marker())

		t.Cleanup(func() {
			_, _ = e.GCloud(ctx, "compute", "routers", "add-bgp-peer", rA, "--project="+proj,
				"--region="+regionA, "--interface-name="+ifA0, "--peer-name="+peerA0,
				"--peer-ip-address=169.254.0.2", "--peer-asn=65002", "--advertisement-mode=DEFAULT")
			_, _ = e.GCloud(ctx, "compute", "routers", "add-bgp-peer", rA, "--project="+proj,
				"--region="+regionA, "--interface-name="+ifA1, "--peer-name="+peerA1,
				"--peer-ip-address=169.254.1.2", "--peer-asn=65002", "--advertisement-mode=DEFAULT")
			_, _ = e.WaitHealthy(ctx, t, leader, healthyAfterCommand)
		})

		// Disable all BGP sessions by removing both BGP peers on router A
		if _, err := e.GCloud(ctx, "compute", "routers", "remove-bgp-peer", rA, "--project="+proj, "--region="+regionA, "--peer-name="+peerA0, "--quiet"); err != nil {
			t.Fatalf("removing peer A0: %v", err)
		}
		if _, err := e.GCloud(ctx, "compute", "routers", "remove-bgp-peer", rA, "--project="+proj, "--region="+regionA, "--peer-name="+peerA1, "--quiet"); err != nil {
			t.Fatalf("removing peer A1: %v", err)
		}

		// Wait for standby KRMSyncer to report Ready=False
		err := harness.Poll(ctx, t, "standby KRMSyncer to report Ready=False under total VPN outage", 3*time.Minute, 10*time.Second, func() (bool, string, error) {
			res, err := e.Kubectl(ctx, standby, "-n", harness.SystemNamespace(), "get", "krmsyncer", "-o", "jsonpath={.items[*].status.conditions[?(@.type==\"Ready\")].status}")
			if err != nil {
				return false, "", err
			}
			statuses := strings.Fields(res.Stdout)
			for _, st := range statuses {
				if st == "False" {
					return true, "KRMSyncer Ready=False", nil
				}
			}
			return false, "waiting for Ready=False", nil
		})
		if err != nil {
			t.Fatalf("standby KRMSyncer did not report Ready=False: %v", err)
		}

		// Verify leader retains the lease
		currLeader, err := e.Leader(ctx)
		if err != nil || currLeader.Key != leader.Key {
			t.Errorf("leader lost lease during network outage: %v, currLeader: %v", err, currLeader)
		}

		// Verify ha failover without --skip-sync-check refuses
		failoverRes, err := e.HA(ctx, time.Minute, "failover", "--contexts="+e.Contexts(), "--target-cluster="+standby.Context)
		if err == nil && failoverRes.ExitCode == 0 {
			t.Errorf("ha failover should have refused during total VPN outage without --skip-sync-check, but succeeded")
		} else {
			t.Logf("ha failover correctly refused during outage: %s", strings.TrimSpace(failoverRes.Stdout+failoverRes.Stderr))
		}

		// Restore BGP peers
		if _, err := e.GCloud(ctx, "compute", "routers", "add-bgp-peer", rA, "--project="+proj,
			"--region="+regionA, "--interface-name="+ifA0, "--peer-name="+peerA0,
			"--peer-ip-address=169.254.0.2", "--peer-asn=65002", "--advertisement-mode=DEFAULT"); err != nil {
			t.Fatalf("restoring peer A0: %v", err)
		}
		if _, err := e.GCloud(ctx, "compute", "routers", "add-bgp-peer", rA, "--project="+proj,
			"--region="+regionA, "--interface-name="+ifA1, "--peer-name="+peerA1,
			"--peer-ip-address=169.254.1.2", "--peer-asn=65002", "--advertisement-mode=DEFAULT"); err != nil {
			t.Fatalf("restoring peer A1: %v", err)
		}

		// Wait for automatic recovery to HEALTHY
		if _, err := e.WaitHealthy(ctx, t, leader, healthyAfterCommand); err != nil {
			t.Fatalf("not healthy after VPN restoration: %v", err)
		}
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
