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

package ha

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/GoogleCloudPlatform/k8s-config-connector/tests/ha/harness"
	mclv1alpha1 "github.com/gke-labs/multicluster-leader-election/api/v1alpha1"
)

// Limits on how long things may take. They come from runs by hand on GKE, with a margin.
const (
	// healthyAfterCommand is how soon the group must be healthy after `ha setup` or
	// `ha failover` returned. Both commands wait for health themselves.
	healthyAfterCommand = time.Minute
	// failoverLimit is how long `ha failover` may take. Runs by hand took 50 to 102 seconds.
	failoverLimit = 3 * time.Minute
	// steadyTime is how long the group is watched after a change of state. A leader that
	// loses the lease while it starts, or a syncer that cannot serve its rules, restarts
	// within two minutes.
	steadyTime = 3 * time.Minute
)

// TestCluster runs the HA commands on two GKE clusters in one project, with Config Connector
// in cluster mode: set up, create resources, fail over and back, set up again.
func TestCluster(t *testing.T) {
	e := harness.NewEnv(t)
	ctx := context.Background()
	s := harness.NewSteps(t)
	started := time.Now()

	if e.HasPhase(harness.PhaseBringup) {
		bringUp(ctx, e, s)
	} else {
		s.Assume("bringup/")
		if err := e.Resume(ctx, t); err != nil {
			t.Fatal(err)
		}
	}
	if e.HasPhase(harness.PhaseChecks) {
		checkCluster(ctx, e, s, started)
		e.CollectEvidence(ctx, t)
	}
	if e.HasPhase(harness.PhaseTeardown) {
		tearDown(ctx, e, s)
	}
}

// bringUp creates the environment: images, two clusters, Config Connector on both.
func bringUp(ctx context.Context, e *harness.Env, s *harness.Steps) {
	s.Run("bringup/preflight", nil, func(t *testing.T) {
		err := e.Preflight(ctx, t)
		if errors.Is(err, harness.ErrBusy) {
			t.Skipf("%v. This run created nothing.", err)
		}
		if err != nil {
			t.Fatal(err)
		}
	})
	s.Run("bringup/registry", []string{"bringup/"}, func(t *testing.T) {
		if err := e.CreateRegistry(ctx); err != nil {
			t.Fatal(err)
		}
	})
	// The clusters come up while the images are built and pushed.
	s.Run("bringup/clusters-start", []string{"bringup/"}, func(t *testing.T) {
		if err := e.StartClusters(ctx); err != nil {
			t.Fatal(err)
		}
	})
	s.Run("bringup/images", []string{"bringup/"}, func(t *testing.T) {
		if err := e.PublishImages(ctx, t); err != nil {
			t.Fatal(err)
		}
	})
	s.Run("bringup/identities", []string{"bringup/"}, func(t *testing.T) {
		if err := e.CreateIdentities(ctx); err != nil {
			t.Fatal(err)
		}
	})
	s.Run("bringup/clusters-ready", []string{"bringup/"}, func(t *testing.T) {
		if err := e.WaitForClusters(ctx, t); err != nil {
			t.Fatal(err)
		}
	})
	s.Run("bringup/config-connector", []string{"bringup/"}, func(t *testing.T) {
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
		// The images of an unreleased commit are not where the defaults point.
		"--mcl-image=" + e.Image("multiclusterlease"),
		"--syncer-image=" + e.Image("krmsyncer"),
	}

	s.Run("setup/run", []string{"bringup/"}, func(t *testing.T) {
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
	s.Run("resources/synced", []string{"resources/reconciled"}, func(t *testing.T) {
		expectSynced(ctx, t, e, first)
	})
	s.Run("resources/one-in-gcp", []string{"resources/reconciled"}, func(t *testing.T) {
		expectOneEach(ctx, t, e)
	})

	for i, name := range []string{"failover", "failback"} {
		needs := []string{"resources/"}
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
			// The new leader must find the resources of the old one, not create its own.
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
	t.Helper()
	moved, err := e.Steady(ctx, t, leader, steadyTime)
	if err != nil {
		t.Fatal(err)
	}
	if len(moved) > 0 {
		t.Fatalf("not steady over %s:\n  %s", steadyTime, strings.Join(moved, "\n  "))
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
