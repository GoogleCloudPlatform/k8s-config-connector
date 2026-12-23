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
	"path/filepath"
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

	// healthyAfterFault is how long the group has to become healthy after fault injection / container restart.
	healthyAfterFault = 6 * time.Minute

	// healthyAfterFullStack is how long the group has to become healthy after node cordoning and full stack restart.
	healthyAfterFullStack = 8 * time.Minute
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

	// Once images and clusters are ready, Config Connector is installed on both.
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

// checkCluster is the journey of a user who sets up HA for two clusters and moves the lead
// between them.
func checkCluster(ctx context.Context, e *harness.Env, s *harness.Steps, started time.Time) {
	// first is the cluster that leads after setup. Either may win the first election.
	var first *harness.Cluster
	var lastChange time.Time

	// changeAfterTakeover makes the cluster that took the lead write to GCP. The audit of the
	// writes wants a write of every leader, and it waits for the last change of the last one:
	// a step that moves the lead has to make a change afterwards.
	changeAfterTakeover := func(t *testing.T, what string) {
		t.Helper()
		at, err := e.ChangeTopic(ctx, t, harness.ChangeValue(what))
		if err != nil {
			t.Fatalf("a change after the lead moved did not reach GCP: %v", err)
		}
		lastChange = at
	}

	c0 := e.Clusters()[0]
	c1 := e.Clusters()[1]
	aliasA := "alias-" + c0.Key + "-" + e.Marker()
	aliasB := "alias-" + c1.Key + "-" + e.Marker()

	setupArgs := []string{
		"setup",
		"--contexts=" + aliasA + "," + aliasB,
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
		if _, err := e.Kubectl(ctx, c0, "config", "set-context", aliasA, "--cluster="+c0.Context, "--user="+c0.Context); err != nil {
			t.Fatalf("creating context alias A: %v", err)
		}
		if _, err := e.Kubectl(ctx, c1, "config", "set-context", aliasB, "--cluster="+c1.Context, "--user="+c1.Context); err != nil {
			t.Fatalf("creating context alias B: %v", err)
		}

		// `ha setup` rejects a context that does not resolve to a GKE cluster. The context goes
		// into a temporary copy of the kubeconfig, so that the run's own kubeconfig stays as it is.
		tmpKubeconfig := filepath.Join(t.TempDir(), "config")
		data, err := os.ReadFile(e.Kubeconfig())
		if err != nil {
			t.Fatalf("reading kubeconfig: %v", err)
		}
		if err := os.WriteFile(tmpKubeconfig, data, 0600); err != nil {
			t.Fatalf("writing temp kubeconfig: %v", err)
		}
		for _, args := range [][]string{
			{"config", "set-cluster", "non-gke-cluster", "--server=https://127.0.0.1:6443"},
			{"config", "set-context", "non-gke-ctx", "--cluster=non-gke-cluster"},
		} {
			if _, err := e.KubectlWithKubeconfig(ctx, tmpKubeconfig, args...); err != nil {
				t.Fatalf("adding a non-GKE context to the temporary kubeconfig: %v", err)
			}
		}
		res, _ := e.HAWithKubeconfig(ctx, tmpKubeconfig, time.Minute, "setup", "--dry-run", "--contexts="+aliasB+",non-gke-ctx", "--bucket="+e.LeaseBucket())
		if res.ExitCode == 0 {
			t.Errorf("`ha setup --dry-run` should have rejected the non-GKE context, but exited 0")
		}
		if out := res.Stdout + res.Stderr; !strings.Contains(out, "does not match an accepted GKE context format") {
			t.Errorf("`ha setup --dry-run` with a non-GKE context did not say that the context is not a GKE context:\n%s", out)
		}

		// `ha setup` rejects two contexts that resolve to the same GKE cluster: c0.Context and
		// aliasA. `ha status` has no such check: it reports on whatever contexts it is given.
		dupRes, _ := e.HA(ctx, time.Minute, "setup", "--dry-run", "--contexts="+c0.Context+","+aliasA, "--bucket="+e.LeaseBucket())
		if dupRes.ExitCode == 0 {
			t.Errorf("`ha setup --dry-run` should have rejected duplicate resolved clusters (%s and %s), but exited 0", c0.Context, aliasA)
		}
		dupOut := dupRes.Stdout + dupRes.Stderr
		for _, want := range []string{c0.Context, aliasA, "resolve to the same GKE cluster"} {
			if !strings.Contains(dupOut, want) {
				t.Errorf("`ha setup --dry-run` with duplicate resolved clusters did not print %q:\n%s", want, dupOut)
			}
		}

		// Pre-setup ha status with renamed aliases exits 0 with NOT DETECTED
		statusRes, err := e.HA(ctx, time.Minute, "status", "--contexts="+aliasA+","+aliasB)
		if err != nil || statusRes.ExitCode != 0 {
			t.Fatalf("pre-setup ha status with renamed aliases failed (exit %d): %v\n%s", statusRes.ExitCode, err, statusRes.Stdout+statusRes.Stderr)
		}
		if !strings.Contains(statusRes.Stdout, "NOT DETECTED") {
			t.Errorf("pre-setup ha status with renamed aliases want NOT DETECTED, got:\n%s", statusRes.Stdout)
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
		standby := e.Other(first)
		ccRes, err := e.Kubectl(ctx, standby, "get", "configconnector", "configconnector.core.cnrm.cloud.google.com", "-o", "jsonpath={.spec.experiments}")
		if err != nil {
			t.Fatalf("reading experiments from standby: %v", err)
		}
		savedExperiments := strings.TrimSpace(ccRes.Stdout)

		t.Cleanup(func() {
			patchRestore := fmt.Sprintf(`{"spec":{"experiments":%s}}`, savedExperiments)
			_, _ = e.Kubectl(ctx, standby, "patch", "configconnector", "configconnector.core.cnrm.cloud.google.com", "--type=merge", "-p", patchRestore)
			_ = e.WaitOperatorReconciled(ctx, t, standby, healthyAfterFault)
			_, _ = e.WaitHealthy(ctx, t, first, healthyAfterFault)
		})

		patchRemove := `[{"op": "remove", "path": "/spec/experiments"}]`
		if _, err := e.Kubectl(ctx, standby, "patch", "configconnector", "configconnector.core.cnrm.cloud.google.com", "--type=json", "-p", patchRemove); err != nil {
			t.Fatalf("removing experiments on standby: %v", err)
		}

		// Poll ha status after removing /spec/experiments rather than checking once immediately
		err = harness.Poll(ctx, t, "ha status to report ERROR or Not configured", time.Minute, 5*time.Second, func() (bool, string, error) {
			statusRes, _ := e.HA(ctx, time.Minute, "status", "--contexts="+e.Contexts())
			if statusRes.ExitCode != 0 && (strings.Contains(statusRes.Stdout+statusRes.Stderr, "ERROR") || strings.Contains(statusRes.Stdout+statusRes.Stderr, "Not configured")) {
				return true, "reported ERROR / Not configured", nil
			}
			return false, fmt.Sprintf("exit code %d: %s", statusRes.ExitCode, statusRes.Stdout), nil
		})
		if err != nil {
			t.Fatalf("ha status did not report ERROR or Not configured: %v", err)
		}

		failoverRes, err := e.HA(ctx, time.Minute, "failover", "--dry-run", "--contexts="+e.Contexts(), "--target-cluster="+standby.Context)
		if err == nil && failoverRes.ExitCode == 0 {
			t.Errorf("expected ha failover --dry-run to refuse on half-configured group, but succeeded")
		}

		patchRestore := fmt.Sprintf(`{"spec":{"experiments":%s}}`, savedExperiments)
		if _, err := e.Kubectl(ctx, standby, "patch", "configconnector", "configconnector.core.cnrm.cloud.google.com", "--type=merge", "-p", patchRestore); err != nil {
			t.Fatalf("restoring experiments on standby: %v", err)
		}

		// The operator restarts the standby's manager for the spec without experiments, and
		// again for the restored one. In between, that manager reconciles on its own, without
		// the lease. `ha status` does not see any of that, so wait for the operator here, before
		// the next steps create resources and fail over to this cluster.
		if err := e.WaitOperatorReconciled(ctx, t, standby, healthyAfterFault); err != nil {
			t.Fatalf("the operator did not finish with the restored experiments on the standby: %v", err)
		}
		if _, err := e.WaitHealthy(ctx, t, first, healthyAfterFault); err != nil {
			t.Fatalf("waiting for healthy after restoring standby config: %v", err)
		}
	})

	s.Run("resources/reconciled", []string{"setup/healthy"}, func(t *testing.T) {
		for _, c := range e.ClustersStandbyFirst() {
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
			t.Fatalf("channel referencing secret is not Ready on leader: %v", err)
		} else if !synced {
			t.Fatalf("channel referencing secret was not Ready on leader")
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
			if ok, err := e.SecretSynced(ctx, e.CurrentLeader()); err != nil || !ok {
				t.Fatalf("channel referencing secret is not Ready on new leader after failover: %v", err)
			}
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
		leader := e.CurrentLeader()
		standby := e.Other(leader)

		// The standby's syncer reads the leader's objects as a subject of this binding on the
		// leader. Without the subjects it is refused and cannot sync. The fault is on the
		// leader's side because a standby's manager repairs its own KRMSyncer every minute:
		// a change to the KRMSyncer would be gone before the checks below have run.
		const peersBinding = "cnrm-syncer-peers"
		subjectsRes, err := e.Kubectl(ctx, leader, "get", "clusterrolebinding", peersBinding, "-o", "jsonpath={.subjects}")
		if err != nil {
			t.Fatalf("reading the subjects of %s on the leader: %v", peersBinding, err)
		}
		savedSubjects := strings.TrimSpace(subjectsRes.Stdout)
		if !strings.HasPrefix(savedSubjects, "[{") {
			t.Fatalf("%s on the leader has no subjects to take away: %q", peersBinding, savedSubjects)
		}

		// The syncer keeps the watches that it has, and one that was refused gives up only
		// after two minutes. A new pod asks again at once. The pod is deleted and not restarted
		// with `kubectl rollout restart`: that changes the Deployment, and the second
		// `ha setup` further down would change it back and replace the pod once more.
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
			res, err := e.Kubectl(ctx, standby, "-n", harness.SystemNamespace(), "get", "krmsyncer", "kcc-multicluster-lease", "-o", "jsonpath={.status.conditions[?(@.type==\"Ready\")].status}")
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
		res, err := e.HA(ctx, 20*time.Minute, "failover", "--contexts="+e.Contexts(), "--target-cluster="+standby.Context)
		if err == nil && res.ExitCode == 0 {
			// The lead has moved. Record it, so that the steps after this one know who leads.
			e.HandedOver(time.Now())
			e.Leads(standby, begin)
			t.Fatalf("ha failover should have refused without --skip-sync-check when standby is not syncing, but succeeded")
		}
		refusal := strings.TrimSpace(res.Stdout + res.Stderr)
		t.Logf("ha failover correctly refused without --skip-sync-check: %s", refusal)
		// A refusal for another reason, a manager that restarts for example, is not this check.
		if !strings.Contains(refusal, "KRMSyncer") {
			t.Errorf("ha failover refused, but not because the standby's KRMSyncer does not sync:\n%s", refusal)
		}
		if holder, err := e.Leader(ctx); err != nil || holder != leader {
			t.Fatalf("ha failover refused, but the lease is not with cluster %s any more: holder=%v, err=%v", leader.Key, holder, err)
		}

		// ha failover with --dry-run --skip-sync-check must succeed
		dryRes, err := e.HA(ctx, time.Minute, "failover", "--dry-run", "--skip-sync-check", "--contexts="+e.Contexts(), "--target-cluster="+standby.Context)
		if err != nil || dryRes.ExitCode != 0 {
			t.Errorf("ha failover --dry-run --skip-sync-check should have succeeded, got error %v:\n%s", err, dryRes.Stdout+dryRes.Stderr)
		}

		// Give the subjects back
		if err := restore(); err != nil {
			t.Fatalf("giving the subjects of %s back on the leader: %v", peersBinding, err)
		}
		restored = true
		if _, err := e.WaitHealthy(ctx, t, leader, healthyAfterFault); err != nil {
			t.Fatalf("waiting for healthy after restoring syncer: %v", err)
		}
	})
	s.Run("failover/ctrl-c", []string{"failback/steady"}, func(t *testing.T) {
		leader := e.CurrentLeader()
		standby := e.Other(leader)

		begin := time.Now()
		// Run real ha failover and interrupt when leader manager is scaled down
		res, _ := e.InterruptHA(ctx, "No cluster reconciles resources", "failover", "--contexts="+e.Contexts(), "--target-cluster="+standby.Context)
		if res.ExitCode == 0 {
			t.Errorf("interrupted ha failover should have exited with non-zero code, got 0")
		}
		if !strings.Contains(res.Stdout, "No cluster reconciles resources") {
			t.Errorf("interrupted ha failover did not see expected handoff marker, stdout:\n%s", res.Stdout)
		}
		t.Logf("interrupted ha failover exited %d: %s", res.ExitCode, strings.TrimSpace(res.Stdout))

		// Verify leader manager StatefulSet returns to replicas=1 with ha-failover-replicas cleared
		ssRes, err := e.Kubectl(ctx, leader, "-n", harness.SystemNamespace(), "get", "statefulset", "cnrm-controller-manager", "-o", "jsonpath={.spec.replicas},{.metadata.annotations.cnrm\\.cloud\\.google\\.com/ha-failover-replicas}")
		if err != nil {
			t.Fatalf("getting leader manager statefulset: %v", err)
		}
		parts := strings.Split(strings.TrimSpace(ssRes.Stdout), ",")
		if len(parts) > 0 && parts[0] != "1" {
			t.Errorf("leader manager replicas = %s, want 1", parts[0])
		}
		if len(parts) > 1 && parts[1] != "" {
			t.Errorf("ha-failover-replicas annotation not cleared: %s", parts[1])
		}

		// Wait for HEALTHY with any leader, updating e.HandedOver / e.Leads if leadership shifted
		actual, took, err := e.WaitHealthyAnyLeader(ctx, t, healthyAfterFault)
		if err != nil {
			t.Fatalf("group not healthy after Ctrl-C interrupt: %v", err)
		}
		if actual.Key != leader.Key {
			e.HandedOver(time.Now())
			e.Leads(actual, begin)
			changeAfterTakeover(t, "ctrl-c")
		}
		t.Logf("healthy with leader %s (%s) after Ctrl-C interrupt", actual.Key, took.Round(time.Second))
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

	s.Run("unplanned/kill-manager", []string{"setup-again/unchanged"}, func(t *testing.T) {
		leader := e.CurrentLeader()
		begin := time.Now()
		if _, err := e.Kubectl(ctx, leader, "-n", harness.SystemNamespace(), "delete", "pod", "-l", "cnrm.cloud.google.com/component=cnrm-controller-manager", "--wait=true"); err != nil {
			t.Fatalf("deleting leader manager pod: %v", err)
		}
		// The leader keeps the lease when its new pod runs before the lease expires. When the
		// pod is slow to start, the standby takes over. Both are right, and the audit of the
		// writes needs to know which it was.
		actual, took, err := e.WaitHealthyAnyLeader(ctx, t, healthyAfterFault)
		if err != nil {
			t.Fatalf("group not healthy after leader manager pod killed: %v", err)
		}
		if actual != leader {
			e.HandedOver(time.Now())
			e.Leads(actual, begin)
			changeAfterTakeover(t, "kill-manager")
		}
		t.Logf("healthy %s after the leader's manager pod was deleted: cluster %s leads, before it cluster %s", took.Round(time.Second), actual.Key, leader.Key)
	})

	s.Run("unplanned/takeover-and-rejoin", []string{"unplanned/kill-manager"}, func(t *testing.T) {
		leader := e.CurrentLeader()
		standby := e.Other(leader)

		t.Cleanup(func() {
			_, _ = e.Kubectl(ctx, leader, "-n", harness.SystemNamespace(), "scale", "statefulset", "cnrm-controller-manager", "--replicas=1")
			_, _ = e.WaitHealthy(ctx, t, e.CurrentLeader(), healthyAfterFault)
		})

		// Simulate unplanned leader outage by scaling leader manager StatefulSet to 0
		if _, err := e.Kubectl(ctx, leader, "-n", harness.SystemNamespace(), "scale", "statefulset", "cnrm-controller-manager", "--replicas=0"); err != nil {
			t.Fatalf("scaling down leader manager: %v", err)
		}

		begin := time.Now()
		// Wait for automatic lease expiry and standby takeover
		err := harness.Poll(ctx, t, "standby "+standby.Key+" to automatically take over after leader manager outage", 4*time.Minute, 5*time.Second, func() (bool, string, error) {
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
			t.Fatalf("standby did not automatically take over: %v", err)
		}
		e.HandedOver(time.Now())
		e.Leads(standby, begin)
		t.Logf("standby cluster %s automatically took over leadership", standby.Key)

		// Rejoin: scale original leader manager back up
		if _, err := e.Kubectl(ctx, leader, "-n", harness.SystemNamespace(), "scale", "statefulset", "cnrm-controller-manager", "--replicas=1"); err != nil {
			t.Fatalf("scaling up original leader manager: %v", err)
		}
		if _, err := e.WaitHealthy(ctx, t, standby, healthyAfterFault); err != nil {
			t.Fatalf("group not healthy after leader rejoined: %v", err)
		}
		changeAfterTakeover(t, "takeover")
		expectSynced(ctx, t, e, standby)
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
	s.Run("single-writer", []string{"soak/steady"}, func(t *testing.T) {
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
	s.Run("created-once", []string{"soak/steady"}, func(t *testing.T) {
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
		leader := e.CurrentLeader()
		standby := e.Other(leader)

		// Collect evidence before deleting standby cluster
		e.CollectEvidence(ctx, t)

		// Delete standby GKE cluster while leader holds the lease
		if _, err := e.GCloud(ctx, "container", "clusters", "delete", standby.Name, "--project="+standby.Project, "--location="+standby.Region, "--quiet", "--async"); err != nil {
			t.Fatalf("deleting standby GKE cluster: %v", err)
		}

		// Wait for standby cluster deletion to finish before mutating surviving leader
		err := harness.Poll(ctx, t, "standby cluster "+standby.Name+" to be deleted", 30*time.Minute, 20*time.Second, func() (bool, string, error) {
			status, err := e.ClusterStatus(ctx, standby)
			if err != nil {
				return false, "", err
			}
			return status == "", status, nil
		})
		if err != nil {
			t.Fatalf("waiting for standby cluster deletion: %v", err)
		}

		// Verify surviving leader retains the lease
		currLeader, err := e.Leader(ctx)
		if err != nil || currLeader.Key != leader.Key {
			t.Fatalf("surviving leader did not retain lease: leader=%v, err=%v", currLeader, err)
		}

		// Reconcile a live mutation to GCP on the surviving leader only
		at, err := e.ChangeTopicOn(ctx, t, []*harness.Cluster{leader}, harness.ChangeValue("after-decommission"))
		if err != nil {
			t.Fatalf("surviving leader failed to reconcile mutation: %v", err)
		}
		lastChange = at
		expectOneEach(ctx, t, e)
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
