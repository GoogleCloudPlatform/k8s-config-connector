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

package harness

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	syncerv1alpha1 "github.com/gke-labs/kube-etl/syncer/api/v1alpha1"
	mclv1alpha1 "github.com/gke-labs/multicluster-leader-election/api/v1alpha1"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// failoverAnnotation is what `ha failover` puts on a manager that it stopped. It must be gone
// when the command is done.
const failoverAnnotation = "cnrm.cloud.google.com/ha-failover-replicas"

// scopedNamespaceLabel identifies the namespace managed by a namespaced-mode controller manager StatefulSet.
const scopedNamespaceLabel = "cnrm.cloud.google.com/scoped-namespace"

// managers returns the StatefulSets of Config Connector's controller manager on a cluster.
func (e *Env) managers(ctx context.Context, c *Cluster) ([]appsv1.StatefulSet, error) {
	var list appsv1.StatefulSetList
	if err := e.kubectlJSON(ctx, c, &list, "-n", systemNamespace, "get", "statefulsets", "-l", managerSelector); err != nil {
		return nil, err
	}
	return list.Items, nil
}

// managerForNamespace finds the manager StatefulSet for namespace (or cluster-mode manager when namespace is empty).
func managerForNamespace(managers []appsv1.StatefulSet, namespace string) (*appsv1.StatefulSet, bool) {
	for i := range managers {
		m := &managers[i]
		if namespace == "" {
			if m.Labels[scopedNamespaceLabel] == "" {
				return m, true
			}
			continue
		}
		if m.Labels[scopedNamespaceLabel] == namespace {
			return m, true
		}
	}
	return nil, false
}

// ManagerStatefulSet returns the name of the controller manager StatefulSet for namespace on cluster c.
// In namespaced mode the operator generates a hashed StatefulSet name and stores the namespace in
// cnrm.cloud.google.com/scoped-namespace.
func (e *Env) ManagerStatefulSet(ctx context.Context, c *Cluster, namespace string) (string, error) {
	managers, err := e.managers(ctx, c)
	if err != nil {
		return "", err
	}
	m, ok := managerForNamespace(managers, namespace)
	if !ok {
		return "", fmt.Errorf("no controller manager StatefulSet found on cluster %s for namespace %q", c.Key, namespace)
	}
	return m.Name, nil
}

// WaitManagerReady waits until the controller manager StatefulSet for namespace on cluster c has a ready pod.
func (e *Env) WaitManagerReady(ctx context.Context, t *testing.T, c *Cluster, namespace string, timeout time.Duration) error {
	t.Helper()
	return Poll(ctx, t, fmt.Sprintf("manager for namespace %s on cluster %s", namespace, c.Key), timeout, 5*time.Second, func() (bool, string, error) {
		managers, err := e.managers(ctx, c)
		if err != nil {
			return false, "", err
		}
		m, ok := managerForNamespace(managers, namespace)
		if !ok {
			return false, "waiting for statefulset", nil
		}
		return m.Status.ReadyReplicas == 1, fmt.Sprintf("%s readyReplicas=%d", m.Name, m.Status.ReadyReplicas), nil
	})
}

// ScaleAllManagers scales every Config Connector controller manager StatefulSet on cluster c to replicas.
func (e *Env) ScaleAllManagers(ctx context.Context, c *Cluster, replicas int) error {
	managers, err := e.managers(ctx, c)
	if err != nil {
		return err
	}
	if len(managers) == 0 {
		return fmt.Errorf("no controller manager StatefulSets found on cluster %s", c.Key)
	}
	args := []string{"-n", systemNamespace, "scale", "statefulset"}
	for _, m := range managers {
		args = append(args, m.Name)
	}
	args = append(args, fmt.Sprintf("--replicas=%d", replicas))
	_, err = e.kubectl(ctx, c, args...)
	return err
}

// ClusterLease reads the MultiClusterLease object as one cluster sees it.
func (e *Env) ClusterLease(ctx context.Context, c *Cluster) (*mclv1alpha1.MultiClusterLease, error) {
	var l mclv1alpha1.MultiClusterLease
	if err := e.kubectlJSON(ctx, c, &l, "-n", systemNamespace, "get", "multiclusterlease", leaseName); err != nil {
		return nil, err
	}
	return &l, nil
}

func leaseHolderIdentity(l *mclv1alpha1.MultiClusterLease) string {
	if l == nil || l.Status.GlobalHolderIdentity == nil {
		return ""
	}
	return *l.Status.GlobalHolderIdentity
}

// LeaseTransitions returns the global lease transition count reported by a MultiClusterLease.
func LeaseTransitions(l *mclv1alpha1.MultiClusterLease) int32 {
	if l == nil || l.Status.GlobalLeaseTransitions == nil {
		return 0
	}
	return *l.Status.GlobalLeaseTransitions
}

// leaseHolder returns the holder that the lease object in the bucket names. The bucket is
// what the clusters agree through, so this is the ground truth.
func (e *Env) leaseHolder(ctx context.Context) (string, error) {
	var object struct {
		HolderIdentity string `json:"holderIdentity"`
	}
	url := fmt.Sprintf("https://storage.googleapis.com/storage/v1/b/%s/o/leases%%2F%s%%2F%s?alt=media", e.LeaseBucket(), systemNamespace, leaseName)
	if _, err := e.api(ctx, "GET", url, nil, &object); err != nil {
		return "", fmt.Errorf("reading the lease object: %w", err)
	}
	return object.HolderIdentity, nil
}

// Leader returns the cluster that holds the lease according to the bucket.
func (e *Env) Leader(ctx context.Context) (*Cluster, error) {
	holder, err := e.leaseHolder(ctx)
	if err != nil {
		return nil, err
	}
	for _, c := range e.clusters {
		if c.Identity == holder {
			return c, nil
		}
	}
	return nil, fmt.Errorf("the lease is held by %q, which is neither cluster of this run", holder)
}

// haStatus is what `config-connector ha status` reported.
type haStatus struct {
	exitCode int
	// state is HEALTHY, ERROR or NOT DETECTED.
	state string
	// roles maps a kubeconfig context to the role in its row: Leader or Standby.
	roles  map[string]string
	output string
}

func (e *Env) status(ctx context.Context) haStatus {
	res, _ := e.HA(ctx, 2*time.Minute, "status", "--contexts="+e.Contexts())
	return parseStatus(res)
}

func parseStatus(res Result) haStatus {
	s := haStatus{exitCode: res.ExitCode, roles: map[string]string{}, output: res.Stdout + res.Stderr}
	for _, line := range strings.Split(res.Stdout, "\n") {
		if state, ok := strings.CutPrefix(line, "HA Status: "); ok {
			s.state = strings.TrimSpace(state)
			continue
		}
		// Rows are: CONTEXT PROJECT LOCATION HA ROLE.
		if fields := strings.Fields(line); len(fields) == 5 && fields[0] != "CONTEXT" {
			s.roles[fields[0]] = fields[4]
		}
	}
	return s
}

// syncerSource is the cluster that the syncer copies from, in the form of a cluster's identity.
func syncerSource(s syncerv1alpha1.KRMSyncer) string {
	if s.Spec.Remote == nil || s.Spec.Remote.GKECluster == nil {
		return ""
	}
	remote := s.Spec.Remote.GKECluster
	return fmt.Sprintf("projects/%s/locations/%s/clusters/%s", remote.Project, remote.Location, remote.Name)
}

// problems returns what is wrong with the HA group when leader is meant to lead. It reads
// `ha status`, and it reads the clusters and the bucket directly: the command is under test
// too, so its word is not taken alone.
func (e *Env) problems(ctx context.Context, leader *Cluster) []string {
	var found []string
	add := func(format string, args ...any) { found = append(found, fmt.Sprintf(format, args...)) }

	status := e.status(ctx)
	if status.exitCode != 0 || status.state != "HEALTHY" {
		add("`ha status` exited %d with state %q: %s", status.exitCode, status.state, lastLines(status.output, 6))
	}
	for _, c := range e.clusters {
		want := "Standby"
		if c == leader {
			want = "Leader"
		}
		if got := status.roles[c.Context]; got != want {
			add("`ha status` shows cluster %s as %q, want %s", c.Key, got, want)
		}
	}

	if holder, err := e.leaseHolder(ctx); err != nil {
		add("the lease object cannot be read: %v", err)
	} else if holder != leader.Identity {
		add("the lease object names %q as holder, want cluster %s", holder, leader.Key)
	}

	for _, c := range e.clusters {
		if l, err := e.ClusterLease(ctx, c); err != nil {
			add("cluster %s: the MultiClusterLease cannot be read: %v", c.Key, err)
		} else if holder := leaseHolderIdentity(l); holder != leader.Identity {
			add("cluster %s: its MultiClusterLease names %q as holder, want cluster %s", c.Key, holder, leader.Key)
		}

		managers, err := e.managers(ctx, c)
		if err != nil {
			add("cluster %s: the managers cannot be read: %v", c.Key, err)
		} else if len(managers) == 0 {
			add("cluster %s: no manager StatefulSet", c.Key)
		}
		for _, m := range managers {
			want := int32(1)
			if m.Spec.Replicas != nil {
				want = *m.Spec.Replicas
			}
			if want < 1 || m.Status.ReadyReplicas != want {
				add("cluster %s: manager %s has %d ready pods of %d", c.Key, m.Name, m.Status.ReadyReplicas, want)
			}
			if _, stopped := m.Annotations[failoverAnnotation]; stopped {
				add("cluster %s: manager %s still has the annotation %s", c.Key, m.Name, failoverAnnotation)
			}
		}

		for _, name := range []string{"multiclusterlease-controller-manager", "syncer-controller-manager"} {
			var deployment appsv1.Deployment
			if err := e.kubectlJSON(ctx, c, &deployment, "-n", systemNamespace, "get", "deployment", name); err != nil {
				add("cluster %s: deployment %s cannot be read: %v", c.Key, name, err)
			} else if deployment.Status.ReadyReplicas < 1 {
				add("cluster %s: deployment %s has no ready pod", c.Key, name)
			}
		}

		var syncers syncerv1alpha1.KRMSyncerList
		if err := e.kubectlJSON(ctx, c, &syncers, "-n", systemNamespace, "get", "krmsyncers"); err != nil {
			add("cluster %s: the KRMSyncers cannot be read: %v", c.Key, err)
			continue
		}
		if len(syncers.Items) == 0 {
			add("cluster %s: no KRMSyncer", c.Key)
		}
		for _, s := range syncers.Items {
			found = append(found, checkSyncer(c, leader, s)...)
		}
	}
	return found
}

// checkSyncer verifies that a KRMSyncer's spec and status match whether c is leading or standing by.
func checkSyncer(c, leader *Cluster, s syncerv1alpha1.KRMSyncer) []string {
	var problems []string
	ready := apimeta.FindStatusCondition(s.Status.Conditions, syncerv1alpha1.ConditionReady)
	switch {
	case c == leader && !s.Spec.Suspend:
		problems = append(problems, fmt.Sprintf("cluster %s leads, but its KRMSyncer %s is not suspended", c.Key, s.Name))
	case c != leader && (s.Spec.Suspend || ready == nil || ready.Status != metav1.ConditionTrue || ready.Reason != syncerv1alpha1.ReasonSyncing || s.Status.FailedObjects != 0):
		status, reason, msg := "", "", ""
		if ready != nil {
			status, reason, msg = string(ready.Status), ready.Reason, ready.Message
		}
		problems = append(problems, fmt.Sprintf("cluster %s stands by, but its KRMSyncer %s is suspend=%t, Ready=%s (%s), %d failed objects: %s",
			c.Key, s.Name, s.Spec.Suspend, status, reason, s.Status.FailedObjects, msg))
	case c != leader && syncerSource(s) != leader.Identity:
		problems = append(problems, fmt.Sprintf("cluster %s stands by, but its KRMSyncer %s copies from %s, not from the leader", c.Key, s.Name, syncerSource(s)))
	}
	return problems
}

// WaitHealthy waits until the HA group is healthy with leader in the lead, and returns how
// long that took.
func (e *Env) WaitHealthy(ctx context.Context, t *testing.T, leader *Cluster, timeout time.Duration) (time.Duration, error) {
	t.Helper()
	start := time.Now()
	var last []string
	err := Poll(ctx, t, "healthy with cluster "+leader.Key+" as leader", timeout, 10*time.Second, func() (bool, string, error) {
		last = e.problems(ctx, leader)
		if len(last) == 0 {
			return true, "healthy", nil
		}
		return false, fmt.Sprintf("%d problems; first: %s", len(last), last[0]), nil
	})
	if err != nil {
		return time.Since(start), fmt.Errorf("%w\n  %s", err, strings.Join(last, "\n  "))
	}
	return time.Since(start), nil
}

// WaitHealthyAnyLeader waits until one of the clusters holds the lease and the group has no problems with that cluster leading.
// It returns the leader and how long that took.
func (e *Env) WaitHealthyAnyLeader(ctx context.Context, t *testing.T, timeout time.Duration) (*Cluster, time.Duration, error) {
	t.Helper()
	start := time.Now()
	var actual *Cluster
	var last []string
	err := Poll(ctx, t, "healthy with any cluster leading", timeout, 10*time.Second, func() (bool, string, error) {
		leader, err := e.Leader(ctx)
		if err != nil {
			return false, "election in progress: " + err.Error(), nil
		}
		actual = leader
		last = e.problems(ctx, actual)
		if len(last) == 0 {
			return true, "healthy with " + actual.Key + " leading", nil
		}
		return false, fmt.Sprintf("%s leading with %d problems; first: %s", actual.Key, len(last), last[0]), nil
	})
	if err != nil {
		return actual, time.Since(start), fmt.Errorf("%w\n  %s", err, strings.Join(last, "\n  "))
	}
	return actual, time.Since(start), nil
}

// WaitOperatorReconciled waits until the operator on a cluster has acted on the ConfigConnector
// object as it is now, and the cluster's managers run with multi-cluster leader election.
//
// `ha status` reads the ConfigConnector object, not what the operator has made of it. After a
// change to spec.experiments the group looks healthy to it before the operator has restarted
// the managers, so a step that changes spec.experiments waits here before the next step runs.
func (e *Env) WaitOperatorReconciled(ctx context.Context, t *testing.T, c *Cluster, timeout time.Duration) error {
	t.Helper()
	return Poll(ctx, t, "the operator on cluster "+c.Key+" to reconcile ConfigConnector", timeout, 5*time.Second, func() (bool, string, error) {
		var cc struct {
			Metadata struct {
				Generation int64 `json:"generation"`
			} `json:"metadata"`
			Status struct {
				Healthy            bool  `json:"healthy"`
				ObservedGeneration int64 `json:"observedGeneration"`
			} `json:"status"`
		}
		if err := e.kubectlJSON(ctx, c, &cc, "get", "configconnector", configConnectorObj); err != nil {
			return false, "", err
		}
		if !cc.Status.Healthy || cc.Status.ObservedGeneration < cc.Metadata.Generation {
			return false, fmt.Sprintf("ConfigConnector is at generation %d, the operator has observed %d (healthy=%t)",
				cc.Metadata.Generation, cc.Status.ObservedGeneration, cc.Status.Healthy), nil
		}
		managers, err := e.managers(ctx, c)
		if err != nil {
			return false, "", err
		}
		if len(managers) == 0 {
			return false, "no manager StatefulSet", nil
		}
		for _, m := range managers {
			if !electsAcrossClusters(m) {
				return false, fmt.Sprintf("manager %s runs without multi-cluster leader election", m.Name), nil
			}
			want := int32(1)
			if m.Spec.Replicas != nil {
				want = *m.Spec.Replicas
			}
			if want < 1 || m.Status.ObservedGeneration < m.Generation || m.Status.CurrentRevision != m.Status.UpdateRevision || m.Status.ReadyReplicas != want {
				return false, fmt.Sprintf("manager %s is rolling out: %d ready pods of %d", m.Name, m.Status.ReadyReplicas, want), nil
			}
		}
		return true, "reconciled", nil
	})
}

// electsAcrossClusters reports whether a manager runs with multi-cluster leader election.
func electsAcrossClusters(m appsv1.StatefulSet) bool {
	for _, container := range m.Spec.Template.Spec.Containers {
		if container.Name == "manager" && slices.Contains(container.Args, "--leader-election-type=multicluster") {
			return true
		}
	}
	return false
}

// Pods maps every container of Config Connector on both clusters to its pod's UID and its
// restart count.
type Pods map[string]string

// Pods snapshots every container of Config Connector on both clusters.
func (e *Env) Pods(ctx context.Context) (Pods, error) {
	states := Pods{}
	for _, c := range e.clusters {
		var list corev1.PodList
		if err := e.kubectlJSON(ctx, c, &list, "-n", systemNamespace, "get", "pods"); err != nil {
			return nil, err
		}
		for _, pod := range list.Items {
			// The webhook scales with load. Its pods come and go.
			if strings.HasPrefix(pod.Name, "cnrm-webhook-manager-") {
				continue
			}
			for _, container := range pod.Status.ContainerStatuses {
				key := fmt.Sprintf("cluster %s, pod %s, container %s", c.Key, pod.Name, container.Name)
				states[key] = fmt.Sprintf("uid %s, %d restarts", pod.UID, container.RestartCount)
			}
		}
	}
	return states, nil
}

// Changes returns the containers that restarted, were replaced, went away or are new.
func (before Pods) Changes(after Pods) []string {
	var found []string
	for key, was := range before {
		if is, ok := after[key]; !ok {
			found = append(found, key+": gone")
		} else if is != was {
			found = append(found, fmt.Sprintf("%s: was %s, is %s", key, was, is))
		}
	}
	for key := range after {
		if _, ok := before[key]; !ok {
			found = append(found, key+": new")
		}
	}
	sort.Strings(found)
	return found
}

// Steady watches the HA group for the given time. It returns what moved: a steady state has
// the same leader, no further lease transition, and no restarted or replaced pod.
func (e *Env) Steady(ctx context.Context, t *testing.T, leader *Cluster, duration time.Duration) ([]string, error) {
	t.Helper()
	podsBefore, err := e.Pods(ctx)
	if err != nil {
		return nil, err
	}
	leaseBefore, err := e.ClusterLease(ctx, leader)
	if err != nil {
		return nil, err
	}
	t.Logf("watching for %s: %d containers, %d lease transitions so far", duration, len(podsBefore), LeaseTransitions(leaseBefore))

	var moved []string
	deadline := time.Now().Add(duration)
	for time.Now().Before(deadline) {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(30 * time.Second):
		}
		if holder, err := e.leaseHolder(ctx); err != nil {
			return nil, err
		} else if holder != leader.Identity {
			moved = append(moved, fmt.Sprintf("the lease moved to %q", holder))
			break
		}
	}

	podsAfter, err := e.Pods(ctx)
	if err != nil {
		return nil, err
	}
	moved = append(moved, podsBefore.Changes(podsAfter)...)
	leaseAfter, err := e.ClusterLease(ctx, leader)
	if err != nil {
		return nil, err
	}
	if LeaseTransitions(leaseAfter) != LeaseTransitions(leaseBefore) {
		moved = append(moved, fmt.Sprintf("lease transitions went from %d to %d", LeaseTransitions(leaseBefore), LeaseTransitions(leaseAfter)))
	}
	return moved, nil
}
