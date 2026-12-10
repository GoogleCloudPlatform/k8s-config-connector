// Copyright 2026 Google LLC
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package e2e

import (
	"context"
	"fmt"
	"os"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/GoogleCloudPlatform/k8s-config-connector/config/tests/samples/create"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/kccmanager"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/k8s"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/test"
	testcontroller "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/test/controller"
	testgcp "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/test/gcp"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/test/resourcefixture"
	testvariable "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/test/resourcefixture/variable"
	testyaml "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/test/yaml"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
)

// haFailoverFixtures are the fixtures that TestHAFailover applies, by their directory under
// pkg/test/resourcefixture/testdata. Together they cover each type of controller, kinds whose
// ID the service generates, and one plain kind.
var haFailoverFixtures = []string{
	// Terraform-based; the ID is the object's name. The plain case.
	"basic/pubsub/v1beta1/pubsubtopic/pubsubtopic",
	// DCL-based; the service generates the ID. The kind that was created twice in the field.
	"basic/monitoring/v1beta1/monitoringgroup",
	// Terraform-based; the service generates the ID.
	"basic/monitoring/v1beta1/monitoringnotificationchannel/monitoringnotificationchannel",
	// Direct controllers. The service generates the connection's ID; the dashboard's ID is
	// its name.
	"basic/monitoring/v1beta1/monitoringdashboard/monitoringdashboardbasic",
	"basic/bigqueryconnection/v1beta1/bigqueryconnectionconnection/bigqueryconnectionconnectionbasic",
	// Terraform-based with a generated ID, and an IAMPolicy among its dependencies.
	"basic/storage/v1beta1/storagenotification/storagenotificationbase",
}

// haViolation is one way in which a cluster did not behave as a member of an HA group must.
type haViolation struct {
	// check is the assertion that failed: one of the haCheck constants.
	check string
	// kind is the kind of the object concerned. It is "" for a violation that is a request to
	// GCP: the request's URL, in detail, says what it was about.
	kind string
	// object is the object concerned as the cluster has it, if the test knows it.
	object *unstructured.Unstructured
	// detail says what happened.
	detail string
}

const (
	// A new leader only reads from GCP for what the previous leader already reconciled.
	haCheckNoWrites = "no-writes-after-takeover"
	// A new leader finds nothing to change.
	haCheckNoDiff = "no-diff-after-takeover"
	// A new leader manages the same GCP resource as the previous one.
	haCheckSameIdentity = "same-identity"
	// A new leader's objects carry Config Connector's finalizers.
	haCheckFinalizers = "finalizers"
	// A cluster sends nothing to GCP while it does not hold the lease.
	haCheckFencing = "fencing"
)

// haKnownIssue is an open bug that the test reaches.
type haKnownIssue struct {
	id      string
	what    string
	matches func(v haViolation) bool
}

// haKnownIssues are the open bugs that TestHAFailover reaches. While a bug is open, its
// violations are logged and do not fail the test. Two rules keep the list honest:
//   - An entry names one check and one cause.
//   - An entry that matches nothing fails the test. The bug is fixed, or the test no longer
//     reaches it; either way the entry must be deleted.
var haKnownIssues = []haKnownIssue{
	{
		id:   "iam-finalizers",
		what: "IAMPolicy and IAMPartialPolicy objects get no finalizers on a cluster that starts leading, so a later delete leaves the IAM policy in GCP",
		matches: func(v haViolation) bool {
			return v.check == haCheckFinalizers && (v.kind == "IAMPolicy" || v.kind == "IAMPartialPolicy")
		},
	},
	{
		id:   "reconcile-interval-0-finalizers",
		what: "an object with reconcile-interval-in-seconds 0 is skipped by a cluster that starts leading, because the status copied from the previous leader says that it is up to date; it gets no finalizers there",
		matches: func(v haViolation) bool {
			return v.check == haCheckFinalizers && v.object != nil &&
				v.object.GetAnnotations()[k8s.ReconcileIntervalInSecondsAnnotation] == "0"
		},
	},
}

// haFixture is a fixture as applied to both clusters.
type haFixture struct {
	key string
	// objects are the dependencies, then the primary object.
	objects []*unstructured.Unstructured
	primary *unstructured.Unstructured
}

func loadHAFixtures(t *testing.T) []resourcefixture.ResourceFixture {
	t.Helper()
	wanted := make(map[string]bool)
	for _, key := range haFailoverFixtures {
		wanted[key] = false
	}
	fixtures := resourcefixture.LoadWithPathFilter(t, func(path string) bool {
		for key := range wanted {
			if strings.HasSuffix(path, "/testdata/"+key) {
				return true
			}
		}
		return false
	}, nil, nil)
	for _, f := range fixtures {
		wanted[f.TestKey] = true
	}
	for key, found := range wanted {
		if !found {
			t.Fatalf("fixture %q not found", key)
		}
	}
	sort.Slice(fixtures, func(i, j int) bool { return fixtures[i].TestKey < fixtures[j].TestKey })
	return fixtures
}

func instantiateHAFixture(t *testing.T, fixture resourcefixture.ResourceFixture, project testgcp.GCPProject) *haFixture {
	t.Helper()
	uniqueID := testvariable.NewUniqueID()
	f := &haFixture{key: fixture.TestKey}
	if fixture.Dependencies != nil {
		for _, b := range testyaml.SplitYAML(t, fixture.Dependencies) {
			f.objects = append(f.objects, bytesToUnstructured(t, b, uniqueID, project))
		}
	}
	f.primary = bytesToUnstructured(t, fixture.Create, uniqueID, project)
	f.objects = append(f.objects, f.primary)
	return f
}

// isKCCObject reports whether Config Connector reconciles the object. A fixture can also hold
// plain Kubernetes objects, such as a Secret.
func isKCCObject(u *unstructured.Unstructured) bool {
	return strings.HasSuffix(u.GroupVersionKind().Group, ".cnrm.cloud.google.com")
}

// get reads the cluster's copy of an object.
func (c *haCluster) get(ctx context.Context, obj *unstructured.Unstructured) (*unstructured.Unstructured, error) {
	u := &unstructured.Unstructured{}
	u.SetGroupVersionKind(obj.GroupVersionKind())
	err := c.h.GetClient().Get(ctx, types.NamespacedName{Namespace: obj.GetNamespace(), Name: obj.GetName()}, u)
	return u, err
}

func (c *haCluster) mustGet(ctx context.Context, obj *unstructured.Unstructured) *unstructured.Unstructured {
	u, err := c.get(ctx, obj)
	if err != nil {
		c.env.t.Fatalf("FAIL: cluster %s: error reading %s: %v", c.name, keyOf(obj), err)
	}
	return u
}

// kindsWithSyncedResourceID returns the kinds whose spec.resourceID the cluster's KRMSyncer
// copies from the leader, as the cluster's KCC manager configured it. These are the kinds whose
// ID the service generates.
func (c *haCluster) kindsWithSyncedResourceID(ctx context.Context) (map[schema.GroupKind]bool, bool, error) {
	syncer := &unstructured.Unstructured{}
	syncer.SetGroupVersionKind(kccmanager.KRMSyncerGVK)
	if err := c.h.GetClient().Get(ctx, types.NamespacedName{Namespace: haLeaseNamespace, Name: haLeaseName}, syncer); err != nil {
		return nil, false, err
	}
	kinds := make(map[schema.GroupKind]bool)
	rules, _, _ := unstructured.NestedSlice(syncer.Object, "spec", "rules")
	for _, r := range rules {
		rule, ok := r.(map[string]interface{})
		if !ok {
			continue
		}
		fields, _, _ := unstructured.NestedStringSlice(rule, "syncFields")
		for _, f := range fields {
			if f == "spec.resourceID" {
				group, _ := rule["group"].(string)
				kind, _ := rule["kind"].(string)
				kinds[schema.GroupKind{Group: group, Kind: kind}] = true
			}
		}
	}
	ready := false
	conditions, _, _ := unstructured.NestedSlice(syncer.Object, "status", "conditions")
	for _, cond := range conditions {
		if m, ok := cond.(map[string]interface{}); ok && m["type"] == "Ready" && m["status"] == "True" {
			ready = true
		}
	}
	return kinds, ready, nil
}

// pullsFrom reports whether the cluster's KRMSyncer pulls from the given cluster.
func (c *haCluster) pullsFrom(ctx context.Context, leader *haCluster) bool {
	syncer := &unstructured.Unstructured{}
	syncer.SetGroupVersionKind(kccmanager.KRMSyncerGVK)
	if err := c.h.GetClient().Get(ctx, types.NamespacedName{Namespace: haLeaseNamespace, Name: haLeaseName}, syncer); err != nil {
		return false
	}
	name, _, _ := unstructured.NestedString(syncer.Object, "spec", "remote", "gkeCluster", "name")
	suspended, _, _ := unstructured.NestedBool(syncer.Object, "spec", "suspend")
	return name == leader.gke.Name && !suspended
}

// standbyGaps returns what the standby's copies lack to take over from the leader: the
// leader's status, and spec.resourceID for the kinds whose ID the service generates.
func standbyGaps(ctx context.Context, leader, standby *haCluster, objects []*unstructured.Unstructured, idKinds map[schema.GroupKind]bool) []string {
	var gaps []string
	for _, obj := range objects {
		onLeader, err := leader.get(ctx, obj)
		if err != nil {
			gaps = append(gaps, fmt.Sprintf("%s: cannot read the leader's copy: %v", keyOf(obj), err))
			continue
		}
		onStandby, err := standby.get(ctx, obj)
		if err != nil {
			gaps = append(gaps, fmt.Sprintf("%s: cannot read the standby's copy: %v", keyOf(obj), err))
			continue
		}
		if !reflect.DeepEqual(onLeader.Object["status"], onStandby.Object["status"]) {
			gaps = append(gaps, fmt.Sprintf("%s: the standby does not have the leader's status", keyOf(obj)))
		}
		// The leader's controller writes a generated ID to spec.resourceID, or keeps it only in
		// the status (status.externalRef), which is compared above.
		if idKinds[obj.GroupVersionKind().GroupKind()] {
			want, _, _ := unstructured.NestedString(onLeader.Object, "spec", "resourceID")
			got, _, _ := unstructured.NestedString(onStandby.Object, "spec", "resourceID")
			if want != "" && got != want {
				gaps = append(gaps, fmt.Sprintf("%s: spec.resourceID is %q on the standby, %q on the leader", keyOf(obj), got, want))
			}
		}
	}
	return gaps
}

// gcpIdentity is what ties an object to its GCP resource.
type gcpIdentity struct {
	resourceID  string
	externalRef string
}

func identityOf(u *unstructured.Unstructured) gcpIdentity {
	var id gcpIdentity
	id.resourceID, _, _ = unstructured.NestedString(u.Object, "spec", "resourceID")
	id.externalRef, _, _ = unstructured.NestedString(u.Object, "status", "externalRef")
	return id
}

func describeRequest(e *test.LogEntry) string {
	return e.Request.Method + " " + e.Request.URL
}

// waitUntilQuiet waits until the cluster's KCC manager runs no reconcile and has sent nothing
// to GCP for two seconds.
func (e *haEnvironment) waitUntilQuiet(c *haCluster) {
	e.t.Helper()
	last := -1
	lastChange := time.Now()
	e.waitUntil(2*time.Minute, fmt.Sprintf("cluster %s is quiet", c.name), func() bool {
		n := len(c.gcpRequests())
		if n != last || c.reconciles.running() > 0 {
			last = n
			lastChange = time.Now()
			return false
		}
		return time.Since(lastChange) > 2*time.Second
	})
}

// waitUntilLeads waits until the cluster holds the lease and its KCC manager has started its
// controllers.
func (e *haEnvironment) waitUntilLeads(c *haCluster) {
	e.t.Helper()
	e.waitUntil(3*time.Minute, fmt.Sprintf("cluster %s holds the lease and its KCC manager runs", c.name), func() bool {
		return e.leases.holder() == c.identity() && c.kcc != nil && c.kcc.isLeading()
	})
}

// TestHAFailover checks, without any cloud, that a cluster that takes over the multi-cluster
// lease only reads from GCP for the resources that the previous leader already reconciled:
// it creates nothing a second time, changes nothing and deletes nothing.
//
// Two envtest API servers play the clusters and mockgcp plays GCP. On both clusters the real
// KCC manager, lease controller, syncer, webhooks and deletion defender run. A store in memory
// plays the lease bucket; haEnvironment lists everything that stands in for the real thing.
// Leadership moves as with `config-connector ha failover`: the leader's manager stops, its
// lease expires, and the other cluster takes it.
//
// The flow:
//  1. Cluster a leads. The same manifests are applied to both clusters, as GitOps does.
//  2. Cluster a creates the resources. The syncer copies status and generated IDs to cluster b.
//  3. Cluster a's manager stops. Cluster b takes the lease and reconciles every object.
//  4. Objects are deleted on both clusters, as GitOps does (no sync). Cluster b deletes the
//     resources from GCP and locally. The lease moves back to cluster a, which finalizes
//     deletion locally with no re-creation after failover.
func TestHAFailover(t *testing.T) {
	if os.Getenv("RUN_E2E") == "" {
		t.Skip("RUN_E2E not set; skipping")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 14*time.Minute)
	t.Cleanup(cancel)

	loaded := loadHAFixtures(t)

	// Install only the CRDs that the fixtures use.
	keepCRDs := map[schema.GroupKind]bool{}
	for _, fixture := range loaded {
		for _, obj := range instantiateHAFixture(t, fixture, testgcp.GCPProject{ProjectID: "test-skip", ProjectNumber: 123456789}).objects {
			keepCRDs[obj.GroupVersionKind().GroupKind()] = true
		}
	}

	env := newHAEnvironment(ctx, t, buildCRDFilter(keepCRDs))
	a, b := env.a, env.b
	project := a.h.Project

	var fixtures []*haFixture
	var objects []*unstructured.Unstructured // every Config Connector object, of every fixture
	var gvks []schema.GroupVersionKind
	for _, fixture := range loaded {
		f := instantiateHAFixture(t, fixture, project)
		fixtures = append(fixtures, f)
		for _, obj := range f.objects {
			if isKCCObject(obj) {
				objects = append(objects, obj)
				gvks = append(gvks, obj.GroupVersionKind())
			}
		}
	}

	var violations []haViolation
	report := func(check string, obj *unstructured.Unstructured, format string, args ...interface{}) {
		v := haViolation{check: check, object: obj, detail: fmt.Sprintf(format, args...)}
		if obj != nil {
			v.kind = obj.GetKind()
		}
		violations = append(violations, v)
	}

	// Cluster a leads. Cluster b's manager is created only once cluster a's controllers are
	// registered: the models of the direct controllers are one set per process, and a manager
	// that is created replaces them. A registered controller keeps the model that it was
	// registered with, so each cluster's controllers end up with their own cluster's clients.
	a.startKCCManager()
	env.waitUntilLeads(a)
	if err := create.WaitUntilControllersAreRegistered(ctx, t, a.kcc.mgr, gvks); err != nil {
		t.Fatalf("FAIL: cluster a: error waiting for the controllers: %v", err)
	}
	b.startKCCManager()

	// The same manifests on both clusters.
	for _, f := range fixtures {
		for _, c := range []*haCluster{a, b} {
			testcontroller.SetupNamespaceForProject(t, c.h.GetClient(), f.primary.GetNamespace(), project.ProjectID)
			for _, obj := range f.objects {
				if err := c.h.GetClient().Create(ctx, obj.DeepCopy()); err != nil {
					t.Fatalf("FAIL: cluster %s: error creating %s: %v", c.name, keyOf(obj), err)
				}
			}
		}
	}

	// The leader creates the resources.
	{
		var copies []*unstructured.Unstructured
		for _, obj := range objects {
			copies = append(copies, obj.DeepCopy())
		}
		create.WaitForReady(a.h, 4*time.Minute, copies...)
		if t.Failed() {
			t.Fatalf("FAIL: the leader did not create every resource")
		}
	}
	env.waitUntilQuiet(a)

	// The standby has what it needs to take over, and has sent nothing to GCP.
	var idKinds map[schema.GroupKind]bool
	env.waitUntil(2*time.Minute, "cluster b's KRMSyncer is ready", func() bool {
		kinds, ready, err := b.kindsWithSyncedResourceID(ctx)
		idKinds = kinds
		return err == nil && ready
	})
	{
		var gaps []string
		start := time.Now()
		for {
			gaps = standbyGaps(ctx, a, b, objects, idKinds)
			if len(gaps) == 0 || time.Since(start) > 2*time.Minute || ctx.Err() != nil {
				break
			}
			time.Sleep(200 * time.Millisecond)
		}
		if len(gaps) > 0 {
			t.Fatalf("FAIL: cluster b cannot take over:\n  %s", strings.Join(gaps, "\n  "))
		}
		t.Logf("after %v: cluster b has the leader's status and generated IDs", time.Since(start).Round(100*time.Millisecond))
	}
	for _, e := range b.gcpRequests() {
		report(haCheckFencing, nil, "cluster b sent a request while cluster a led: %s", describeRequest(e))
	}

	// What does the leader itself do when it reconciles again? A kind that writes on every
	// reconcile also writes after a takeover. That is a bug of the kind, not of the takeover,
	// and the fixture tests' re-reconcile check is where it is tracked.
	writesOnReconcile := make(map[string]bool)
	diffsOnReconcile := make(map[string]bool)
	{
		before := a.reconciles.successes()
		requestsBefore := len(a.gcpRequests())
		diffsBefore := a.reconciles.diffCount()
		for _, obj := range objects {
			touchObject(a.h, obj)
		}
		// Best effort: a controller may ignore a change that is only an annotation.
		again := 0
		deadline := time.Now().Add(20 * time.Second)
		for time.Now().Before(deadline) {
			again = 0
			after := a.reconciles.successes()
			for _, obj := range objects {
				if after[keyOf(obj)] > before[keyOf(obj)] {
					again++
				}
			}
			if again == len(objects) {
				break
			}
			time.Sleep(200 * time.Millisecond)
		}
		env.waitUntilQuiet(a)
		t.Logf("cluster a reconciled %d of %d objects again and sent %d requests to GCP for that", again, len(objects), len(a.gcpRequests())-requestsBefore)
		for _, e := range a.gcpRequests()[requestsBefore:] {
			if !isReadOnlyRequest(e) {
				writesOnReconcile[describeRequest(e)] = true
				t.Logf("cluster a writes when it reconciles again: %s", describeRequest(e))
			}
		}
		for _, d := range a.reconciles.diffsSince(diffsBefore) {
			diffsOnReconcile[d] = true
			t.Logf("cluster a finds a diff when it reconciles again: %s", d)
		}
	}

	identities := make(map[string]gcpIdentity)
	for _, obj := range objects {
		identities[keyOf(obj)] = identityOf(a.mustGet(ctx, obj))
	}

	// checkTakeover checks a cluster that has just taken the lease from another.
	checkTakeover := func(leader, former *haCluster, requests []*test.LogEntry, diffs []string, formerRequestsAtTakeover int, deleted map[string]bool) {
		t.Helper()
		writes := 0
		for _, e := range requests {
			if isReadOnlyRequest(e) {
				continue
			}
			writes++
			if writesOnReconcile[describeRequest(e)] {
				t.Logf("cluster %s wrote after the takeover, as cluster a did when it reconciled again: %s", leader.name, describeRequest(e))
				continue
			}
			v := haViolation{check: haCheckNoWrites, detail: fmt.Sprintf("cluster %s sent %s", leader.name, describeRequest(e))}
			violations = append(violations, v)
		}
		t.Logf("cluster %s sent %d requests to GCP after it took the lease: %d reads and %d writes", leader.name, len(requests), len(requests)-writes, writes)
		for _, d := range diffs {
			if diffsOnReconcile[d] {
				continue
			}
			violations = append(violations, haViolation{check: haCheckNoDiff, kind: strings.SplitN(d, "/", 2)[0], detail: fmt.Sprintf("cluster %s found a diff: %s", leader.name, d)})
		}
		for _, obj := range objects {
			key := keyOf(obj)
			onLeader, err := leader.get(ctx, obj)
			if apierrors.IsNotFound(err) && deleted[key] {
				// Expected: deleted on both clusters before takeover and finalized after.
				continue
			}
			if err != nil {
				t.Errorf("FAIL: cluster %s: error reading %s: %v", leader.name, key, err)
				continue
			}
			if deleted[key] {
				continue
			}
			if got, want := identityOf(onLeader), identities[key]; got != want {
				report(haCheckSameIdentity, obj, "%s on cluster %s is %+v; before the lease moved it was %+v", key, leader.name, got, want)
			}
			finalizers := onLeader.GetFinalizers()
			for _, finalizer := range []string{k8s.ControllerFinalizerName, k8s.DeletionDefenderFinalizerName} {
				found := false
				for _, f := range finalizers {
					if f == finalizer {
						found = true
					}
				}
				if !found {
					report(haCheckFinalizers, onLeader, "%s on cluster %s has no finalizer %s", key, leader.name, finalizer)
				}
			}
		}
		for _, e := range former.gcpRequests()[formerRequestsAtTakeover:] {
			report(haCheckFencing, nil, "cluster %s sent a request after cluster %s took the lease: %s", former.name, leader.name, describeRequest(e))
		}
	}

	// waitUntilReconciled waits until the cluster has reconciled every object without an
	// error since the given counts. An object that was deleted may be gone instead.
	waitUntilReconciled := func(c *haCluster, since map[string]int, deleted map[string]bool) {
		t.Helper()
		env.waitUntil(4*time.Minute, fmt.Sprintf("cluster %s has reconciled every object", c.name), func() bool {
			now := c.reconciles.successes()
			for _, obj := range objects {
				key := keyOf(obj)
				if now[key] > since[key] {
					continue
				}
				if deleted[key] {
					if _, err := c.get(ctx, obj); apierrors.IsNotFound(err) {
						continue
					}
				}
				return false
			}
			return true
		})
		env.waitUntilQuiet(c)
	}

	// The lease moves from cluster a to cluster b.
	t.Logf("stopping the KCC manager of cluster a")
	stopped := time.Now()
	a.kcc.stop()
	env.waitUntilLeads(b)
	t.Logf("cluster b leads %v after cluster a's manager stopped", time.Since(stopped).Round(time.Second))
	requestsFromAAtTakeover := len(a.gcpRequests())
	waitUntilReconciled(b, nil, nil)
	checkTakeover(b, a, b.gcpRequests(), b.reconciles.diffsSince(0), requestsFromAAtTakeover, nil)

	// Objects are deleted on both clusters, as GitOps does. Cluster b, the current leader,
	// deletes them from GCP and its own API server. The standby cluster a marks them for
	// deletion locally; KRMSyncer does not sync or recreate them.
	deleted := make(map[string]bool)
	for _, f := range fixtures {
		for _, c := range []*haCluster{a, b} {
			if err := c.h.GetClient().Delete(ctx, f.primary.DeepCopy()); err != nil {
				t.Fatalf("FAIL: cluster %s: error deleting %s: %v", c.name, keyOf(f.primary), err)
			}
		}
		deleted[keyOf(f.primary)] = true
	}

	// Wait for the leader (cluster b) to delete the primary objects from GCP and its API server.
	for _, f := range fixtures {
		env.waitUntil(2*time.Minute, fmt.Sprintf("%s is deleted on leader cluster b", keyOf(f.primary)), func() bool {
			_, err := b.get(ctx, f.primary)
			return apierrors.IsNotFound(err)
		})
	}
	env.waitUntilQuiet(b)

	// The lease moves back to cluster a. Its new manager first runs as a standby.
	reconciledByA := a.reconciles.successes()
	requestsFromA := len(a.gcpRequests())
	diffsOfA := a.reconciles.diffCount()
	a.startKCCManager()
	env.waitUntil(2*time.Minute, "cluster a's KRMSyncer is ready", func() bool {
		_, ready, err := a.kindsWithSyncedResourceID(ctx)
		return err == nil && ready && a.pullsFrom(ctx, b)
	})
	for _, e := range a.gcpRequests()[requestsFromA:] {
		report(haCheckFencing, nil, "cluster a sent a request while cluster b led: %s", describeRequest(e))
	}
	t.Logf("stopping the KCC manager of cluster b")
	stopped = time.Now()
	b.kcc.stop()
	env.waitUntilLeads(a)
	t.Logf("cluster a leads %v after cluster b's manager stopped", time.Since(stopped).Round(time.Second))
	requestsFromBAtTakeover := len(b.gcpRequests())
	waitUntilReconciled(a, reconciledByA, deleted)
	checkTakeover(a, b, a.gcpRequests()[requestsFromA:], a.reconciles.diffsSince(diffsOfA), requestsFromBAtTakeover, deleted)

	// Ensure that after failover, every deleted object is also gone on cluster a (no re-creation)
	// and remains deleted on cluster b (no sync back).
	for _, f := range fixtures {
		env.waitUntil(2*time.Minute, fmt.Sprintf("%s is deleted on cluster a after takeover", keyOf(f.primary)), func() bool {
			_, err := a.get(ctx, f.primary)
			return apierrors.IsNotFound(err)
		})
		if _, err := b.get(ctx, f.primary); !apierrors.IsNotFound(err) {
			if err == nil {
				t.Errorf("FAIL: cluster b: %s was recreated or synced back", keyOf(f.primary))
			} else {
				t.Errorf("FAIL: cluster b: error reading %s: %v", keyOf(f.primary), err)
			}
		}
	}

	// The run itself went as planned.
	if got, want := env.leases.history(), []string{a.identity(), b.identity(), a.identity()}; !reflect.DeepEqual(got, want) {
		t.Errorf("FAIL: the lease was held by %v, want %v: a manager lost the lease during the test", got, want)
	}
	for _, fatal := range env.getFatals() {
		t.Errorf("FAIL: a KCC manager hit an error that ends its process: %s", fatal)
	}

	// Report. Known issues are logged; everything else fails the test.
	matched := make(map[string]int)
	for _, v := range violations {
		known := ""
		for _, issue := range haKnownIssues {
			if issue.matches(v) {
				known = issue.id
				matched[issue.id]++
				break
			}
		}
		what := v.check
		if v.kind != "" {
			what += " (" + v.kind + ")"
		}
		if known != "" {
			t.Logf("known issue %s: %s: %s", known, what, v.detail)
			continue
		}
		t.Errorf("FAIL: %s: %s", what, v.detail)
	}
	for _, issue := range haKnownIssues {
		if matched[issue.id] == 0 {
			t.Errorf("FAIL: known issue %s did not occur (%s). If it is fixed, delete its entry from haKnownIssues", issue.id, issue.what)
		}
	}
}
