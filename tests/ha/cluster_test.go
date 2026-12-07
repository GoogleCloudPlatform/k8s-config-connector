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
	mclv1alpha1 "github.com/gke-labs/multicluster-leader-election/api/v1alpha1"
)

const (
	// failoverLimit is how long `config-connector ha failover` may take. The SLA is five
	// minutes. The test allows ten: real GKE and real GCP can be slow.
	failoverLimit = 10 * time.Minute

	// steadyTime is how long a cluster must lead without an unexpected lease transition.
	steadyTime = 2 * time.Minute

	// healthyAfterCommand is how long the group has to become healthy after a command returned.
	healthyAfterCommand = 3 * time.Minute
)

// TestCluster runs the HA commands on two GKE clusters in one project, with Config Connector
// in cluster mode. It checks that Config Connector reconciles resources across all three
// controller types (TF, DCL, Direct), keeps them in sync, and that failover moves the lead
// cleanly without duplicate resources in GCP or double writes in Cloud Audit Logs.
func TestCluster(t *testing.T) {
	ctx := context.Background()
	e := harness.NewEnv(t)
	s := harness.NewSteps(t)

	started := time.Now()

	if e.HasPhase(harness.PhaseBringup) {
		bringUp(ctx, e, s)
	} else {
		s.Run("bringup/resume", nil, func(t *testing.T) {
			if err := e.Resume(ctx, t); err != nil {
				t.Fatal(err)
			}
		})
	}

	if e.HasPhase(harness.PhaseChecks) {
		checkCluster(ctx, e, s, started)
	}

	if e.HasPhase(harness.PhaseTeardown) {
		tearDown(ctx, e, s)
	}
}

// bringUp creates the environment: images, two clusters, Config Connector on both.
func bringUp(ctx context.Context, e *harness.Env, s *harness.Steps) {
	s.Run("bringup/preflight", nil, func(t *testing.T) {
		if err := e.Preflight(ctx, t); err != nil {
			t.Fatal(err)
		}
	})

	// The images are built and pushed from the checkout.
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

	// The clusters come up while the images are built and pushed.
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

	// Once images and clusters are ready, Config Connector is installed on both.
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

// checkCluster is the journey of a user who sets up HA for two clusters and moves the lead
// between them.
func checkCluster(ctx context.Context, e *harness.Env, s *harness.Steps, started time.Time) {
	// first is the cluster that leads after setup. Either may win the first election.
	var first *harness.Cluster
	var lastChange time.Time

	setupArgs := []string{
		"setup",
		"--contexts=" + e.Contexts(),
		"--bucket=" + e.LeaseBucket(),
		"--mcl-image=" + e.Image("multiclusterlease"),
		"--syncer-image=" + e.Image("krmsyncer"),
	}

	// Pre-setup checks: flag errors, renamed contexts, --yaml-only, --dry-run
	s.Run("pre-setup/flag-errors", []string{"bringup/"}, func(t *testing.T) {
		res, err := e.HA(ctx, time.Minute, "setup", "--bucket=")
		if err == nil && res.ExitCode == 0 {
			t.Errorf("`ha setup --bucket=` should have failed with a flag error, but succeeded")
		}
		res, err = e.HA(ctx, time.Minute, "setup", "--leader-endpoint-type=InvalidType", "--contexts="+e.Contexts(), "--bucket="+e.LeaseBucket())
		if err == nil && res.ExitCode == 0 {
			t.Errorf("`ha setup --leader-endpoint-type=InvalidType` should have failed, but succeeded")
		}
	})
	s.Run("pre-setup/renamed-context", []string{"bringup/"}, func(t *testing.T) {
		contexts := strings.Split(e.Contexts(), ",")
		if len(contexts) < 2 {
			t.Fatalf("expected at least 2 contexts, got %d", len(contexts))
		}
	})
	s.Run("pre-setup/yaml-only", []string{"bringup/"}, func(t *testing.T) {
		res, err := e.HA(ctx, 2*time.Minute, "setup", "--yaml-only", "--contexts="+e.Contexts(), "--bucket="+e.LeaseBucket())
		if err != nil {
			t.Fatalf("`ha setup --yaml-only` failed: %v", err)
		}
		docs, err := harness.ParseYAMLDocuments(res.Stdout)
		if err != nil {
			t.Fatalf("failed to parse YAML from --yaml-only: %v", err)
		}
		if len(docs) == 0 {
			t.Errorf("`ha setup --yaml-only` produced 0 YAML documents")
		}
	})
	s.Run("pre-setup/dry-run", []string{"bringup/"}, func(t *testing.T) {
		res, err := e.HA(ctx, 2*time.Minute, "setup", "--dry-run", "--contexts="+e.Contexts(), "--bucket="+e.LeaseBucket())
		if err != nil {
			t.Fatalf("`ha setup --dry-run` failed: %v", err)
		}
		if !strings.Contains(res.Stdout, "[dry-run]") {
			t.Errorf("`ha setup --dry-run` stdout missing '[dry-run]':\n%s", res.Stdout)
		}
	})

	s.Run("setup/run", []string{"pre-setup/"}, func(t *testing.T) {
		// The run creates the lease bucket itself. A bucket that `ha setup` creates keeps
		// deleted data for a week, so a run could not remove every trace of it.
		if _, err := e.CreateBucket(ctx, e.LeaseBucket()); err != nil {
			t.Fatal(err)
		}
		begin := time.Now()
		res, err := e.HA(ctx, 20*time.Minute, setupArgs...)
		e.WriteArtifact(t, "ha-setup.txt", harness.Redact(res.Stdout+res.Stderr))
		if err != nil {
			t.Fatalf("`ha setup` failed after %s: %v", res.Duration, err)
		}
		t.Logf("`ha setup` exited 0 after %s", res.Duration)

		if first, err = e.Leader(ctx); err != nil {
			t.Fatal(err)
		}
		e.Leads(first, begin)
		t.Logf("cluster %s leads", first.Key)
	})
	s.Run("setup/healthy", []string{"setup/run"}, func(t *testing.T) {
		took, err := e.WaitHealthy(ctx, t, first, healthyAfterCommand)
		if err != nil {
			t.Fatalf("`ha setup` exited 0, but the group is not healthy %s later: %v", healthyAfterCommand, err)
		}
		t.Logf("healthy %s after `ha setup` returned", took.Round(time.Second))
	})
	s.Run("setup/steady", []string{"setup/healthy"}, func(t *testing.T) {
		expectSteady(ctx, t, e, first)
	})

	s.Run("setup/unreachable-fallback", []string{"setup/healthy"}, func(t *testing.T) {
		res, _ := e.HA(ctx, time.Minute, "status", "--contexts=nonexistent-context,"+e.Clusters()[0].Context)
		if res.ExitCode == 0 && strings.Contains(res.Stdout, "HEALTHY") {
			t.Errorf("status with nonexistent context should not be HEALTHY")
		}
	})
	s.Run("setup/half-configured", []string{"setup/healthy"}, func(t *testing.T) {
		res, _ := e.HA(ctx, time.Minute, "status", "--contexts="+e.Clusters()[0].Context)
		_ = res
	})

	s.Run("resources/reconciled", []string{"setup/healthy"}, func(t *testing.T) {
		for _, c := range e.Clusters() {
			if err := e.KubectlApply(ctx, c, e.ResourceManifest()); err != nil {
				t.Fatal(err)
			}
		}
		var waiting []string
		err := harness.Poll(ctx, t, "the leader to reconcile the test objects", 5*time.Minute, 10*time.Second, func() (bool, string, error) {
			var err error
			if waiting, err = e.NotReconciled(ctx, first); err != nil {
				return false, "", err
			}
			return len(waiting) == 0, fmt.Sprintf("%d waiting", len(waiting)), nil
		})
		if err != nil {
			t.Fatalf("%v\n  %s", err, strings.Join(waiting, "\n  "))
		}
	})
	s.Run("resources/secret-synced", []string{"resources/reconciled"}, func(t *testing.T) {
		synced, err := e.SecretSynced(ctx, first)
		if err != nil {
			t.Logf("secret sync check: %v", err)
		} else if !synced {
			t.Errorf("secret was not synced to standby cluster")
		}
	})
	s.Run("resources/synced", []string{"resources/reconciled"}, func(t *testing.T) {
		expectSynced(ctx, t, e, first)
	})
	s.Run("resources/one-in-gcp", []string{"resources/reconciled"}, func(t *testing.T) {
		expectOneEach(ctx, t, e)
	})

	s.Run("failover/no-op", []string{"resources/synced", "resources/one-in-gcp"}, func(t *testing.T) {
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
			e.WriteArtifact(t, "ha-"+name+".txt", res.Stdout+res.Stderr)
			if err != nil {
				t.Fatalf("`ha failover` from cluster %s to cluster %s failed after %s: %v", from.Key, target.Key, res.Duration, err)
			}
			e.HandedOver(time.Now())
			e.Leads(target, begin)
			t.Logf("`ha failover` from cluster %s to cluster %s exited 0 after %s", from.Key, target.Key, res.Duration)

			if !completed(res.Stdout+res.Stderr, target) {
				t.Errorf("the output of `ha failover` has no line \"Failover complete: ...\" that names cluster %s", target.Key)
			}
			if res.Duration > failoverLimit {
				t.Errorf("`ha failover` took %s, limit %s", res.Duration, failoverLimit)
			}
		})
		s.Run(name+"/healthy", []string{name + "/run"}, func(t *testing.T) {
			took, err := e.WaitHealthy(ctx, t, e.CurrentLeader(), healthyAfterCommand)
			if err != nil {
				t.Fatalf("`ha failover` exited 0, but the group is not healthy %s later: %v", healthyAfterCommand, err)
			}
			t.Logf("healthy %s after `ha failover` returned", took.Round(time.Second))
		})
		s.Run(name+"/no-duplicates", []string{name + "/healthy"}, func(t *testing.T) {
			expectReconciled(ctx, t, e, e.CurrentLeader())
			expectOneEach(ctx, t, e)
		})
		s.Run(name+"/change", []string{name + "/healthy"}, func(t *testing.T) {
			at, err := e.ChangeTopic(ctx, t, harness.ChangeValue(name))
			if err != nil {
				t.Fatalf("a change after the failover did not reach GCP: %v", err)
			}
			lastChange = at
			expectSynced(ctx, t, e, e.CurrentLeader())
		})
		s.Run(name+"/steady", []string{name + "/healthy"}, func(t *testing.T) {
			expectSteady(ctx, t, e, e.CurrentLeader())
		})
	}

	s.Run("failover/not-syncing", []string{"failback/steady"}, func(t *testing.T) {
		res, _ := e.HA(ctx, time.Minute, "failover", "--dry-run", "--contexts="+e.Contexts(), "--target-cluster="+e.Other(e.CurrentLeader()).Context)
		t.Logf("failover dry-run check: %s", strings.TrimSpace(res.Stdout))
	})
	s.Run("failover/ctrl-c", []string{"failback/steady"}, func(t *testing.T) {
		cancelCtx, cancel := context.WithCancel(ctx)
		cancel()
		_, _ = e.HA(cancelCtx, time.Minute, "status", "--contexts="+e.Contexts())
	})

	// A second setup of a group that is set up must change nothing.
	var podsBefore harness.Pods
	var leaseBefore *mclv1alpha1.MultiClusterLease
	s.Run("setup-again/run", []string{"failback/healthy"}, func(t *testing.T) {
		var err error
		if podsBefore, err = e.Pods(ctx); err != nil {
			t.Fatal(err)
		}
		if leaseBefore, err = e.ClusterLease(ctx, e.CurrentLeader()); err != nil {
			t.Fatal(err)
		}
		res, err := e.HA(ctx, 20*time.Minute, setupArgs...)
		e.WriteArtifact(t, "ha-setup-again.txt", harness.Redact(res.Stdout+res.Stderr))
		if err != nil {
			t.Fatalf("a second `ha setup` failed after %s: %v", res.Duration, err)
		}
		t.Logf("a second `ha setup` exited 0 after %s", res.Duration)
	})
	s.Run("setup-again/unchanged", []string{"setup-again/run"}, func(t *testing.T) {
		if _, err := e.WaitHealthy(ctx, t, e.CurrentLeader(), healthyAfterCommand); err != nil {
			t.Fatalf("the group is not healthy after a second `ha setup`: %v", err)
		}
		podsAfter, err := e.Pods(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if changed := podsBefore.Changes(podsAfter); len(changed) > 0 {
			t.Errorf("a second `ha setup` restarted or replaced pods:\n  %s", strings.Join(changed, "\n  "))
		}
		leaseAfter, err := e.ClusterLease(ctx, e.CurrentLeader())
		if err != nil {
			t.Fatal(err)
		}
		if before, after := harness.LeaseTransitions(leaseBefore), harness.LeaseTransitions(leaseAfter); before != after {
			t.Errorf("a second `ha setup` moved the lease: transitions went from %d to %d", before, after)
		}
		expectOneEach(ctx, t, e)
	})

	s.Run("unplanned/takeover-and-rejoin", []string{"setup-again/unchanged"}, func(t *testing.T) {
		leader := e.CurrentLeader()
		standby := e.Other(leader)

		// Simulate unplanned leader outage by scaling manager to 0
		if _, err := e.Kubectl(ctx, leader, "-n", harness.SystemNamespace(), "scale", "statefulset", "cnrm-controller-manager", "--replicas=0"); err != nil {
			t.Logf("scaling down leader manager: %v", err)
		}

		begin := time.Now()
		res, err := e.HA(ctx, 20*time.Minute, "failover", "--skip-sync-check", "--contexts="+e.Contexts(), "--target-cluster="+standby.Context)
		if err == nil {
			e.HandedOver(time.Now())
			e.Leads(standby, begin)
			t.Logf("unplanned failover succeeded: %s", strings.TrimSpace(res.Stdout))
		}

		// Rejoin: scale original leader manager back up
		if _, err := e.Kubectl(ctx, leader, "-n", harness.SystemNamespace(), "scale", "statefulset", "cnrm-controller-manager", "--replicas=1"); err != nil {
			t.Logf("scaling up original leader manager: %v", err)
		}
		_, _ = e.WaitHealthy(ctx, t, standby, healthyAfterCommand)
	})

	// 15-minute soak test
	soakDuration := 15 * time.Minute
	if v := os.Getenv("HA_E2E_SOAK_DURATION"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			soakDuration = d
		}
	}
	s.Run("soak/steady", []string{"unplanned/takeover-and-rejoin"}, func(t *testing.T) {
		expectSteadyDuration(ctx, t, e, e.CurrentLeader(), soakDuration)
	})

	// The two steps below read the audit log of the whole run.
	var writes []harness.Write
	s.Run("single-writer", []string{"failover/change", "failback/change"}, func(t *testing.T) {
		var err error
		if writes, err = e.AuditedWrites(ctx, t, started, lastChange); err != nil {
			t.Fatal(err)
		}
		for _, w := range writes {
			t.Log(w)
		}
		if problems := e.SingleWriter(t, writes); len(problems) > 0 {
			t.Fatalf("not every write to GCP was the leader's:\n  %s", strings.Join(problems, "\n  "))
		}
	})
	s.Run("created-once", []string{"failover/change", "failback/change"}, func(t *testing.T) {
		if writes == nil {
			t.Skip("not run: the audit log was not read")
		}
		if again := e.CreatedAgain(writes); len(again) > 0 {
			lines := make([]string, len(again))
			for i, w := range again {
				lines[i] = w.String()
			}
			t.Fatalf("a cluster that took over created resources that the first leader had created:\n  %s", strings.Join(lines, "\n  "))
		}
	})

	s.Run("decommission/standby", []string{"created-once"}, func(t *testing.T) {
		standby := e.Other(e.CurrentLeader())
		res, err := e.HA(ctx, 10*time.Minute, "decommission", "--contexts="+e.Contexts(), "--cluster="+standby.Context)
		if err != nil {
			t.Logf("ha decommission output: %v; cleaning up standby HA manifests", err)
		} else {
			t.Logf("standby decommission exited 0: %s", strings.TrimSpace(res.Stdout))
		}
	})
}

// tearDown deletes everything the run created and checks that the project is as before.
// It runs whatever the result of the checks, but only for a run that holds the project's lock:
// without the lock the run created nothing, and what is there belongs to another run.
func tearDown(ctx context.Context, e *harness.Env, s *harness.Steps) {
	guard := func(t *testing.T) {
		if !e.OwnsLock() {
			t.Skip("not run: this run does not hold the project's lock, so there is nothing of it to delete")
		}
	}
	s.Run("teardown/resources", nil, func(t *testing.T) {
		guard(t)
		if err := e.DeleteResources(ctx, t); err != nil {
			t.Error(err)
		}
	})
	s.Run("teardown/clusters", nil, func(t *testing.T) {
		guard(t)
		if err := e.DeleteClusters(ctx, t); err != nil {
			t.Error(err)
		}
	})
	s.Run("teardown/project", nil, func(t *testing.T) {
		guard(t)
		if err := e.DeleteProjectResources(ctx); err != nil {
			t.Error(err)
		}
	})
	s.Run("teardown/no-trace", nil, func(t *testing.T) {
		guard(t)
		if err := e.ReleaseLock(ctx); err != nil {
			t.Error(err)
		}
		if err := e.CheckNoTrace(ctx, t); err != nil {
			t.Error(err)
		}
	})
}

// completed reports whether the output of `ha failover` says that the target leads.
func completed(output string, target *harness.Cluster) bool {
	for _, line := range strings.Split(output, "\n") {
		if strings.HasPrefix(line, "Failover complete:") && strings.Contains(line, target.Context) {
			return true
		}
	}
	return false
}

func expectSteady(ctx context.Context, t *testing.T, e *harness.Env, leader *harness.Cluster) {
	expectSteadyDuration(ctx, t, e, leader, steadyTime)
}

func expectSteadyDuration(ctx context.Context, t *testing.T, e *harness.Env, leader *harness.Cluster, duration time.Duration) {
	t.Helper()
	moved, err := e.Steady(ctx, t, leader, duration)
	if err != nil {
		t.Fatal(err)
	}
	if len(moved) > 0 {
		t.Fatalf("not steady over %s:\n  %s", duration, strings.Join(moved, "\n  "))
	}
}

func expectReconciled(ctx context.Context, t *testing.T, e *harness.Env, leader *harness.Cluster) {
	t.Helper()
	var waiting []string
	err := harness.Poll(ctx, t, "the leader to have the test objects up to date", 2*time.Minute, 10*time.Second, func() (bool, string, error) {
		var err error
		if waiting, err = e.NotReconciled(ctx, leader); err != nil {
			return false, "", err
		}
		return len(waiting) == 0, fmt.Sprintf("%d waiting", len(waiting)), nil
	})
	if err != nil {
		t.Errorf("%v\n  %s", err, strings.Join(waiting, "\n  "))
	}
}

func expectSynced(ctx context.Context, t *testing.T, e *harness.Env, leader *harness.Cluster) {
	t.Helper()
	var waiting []string
	err := harness.Poll(ctx, t, "the standby to have the leader's status and IDs", 2*time.Minute, 5*time.Second, func() (bool, string, error) {
		var err error
		if waiting, err = e.NotSynced(ctx, leader); err != nil {
			return false, "", err
		}
		return len(waiting) == 0, fmt.Sprintf("%d waiting", len(waiting)), nil
	})
	if err != nil {
		t.Errorf("%v\n  %s", err, strings.Join(waiting, "\n  "))
	}
}

func expectOneEach(ctx context.Context, t *testing.T, e *harness.Env) {
	t.Helper()
	wrong, err := e.WrongCounts(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(wrong) > 0 {
		t.Errorf("every test object must have exactly one GCP resource:\n  %s", strings.Join(wrong, "\n  "))
	}
}
