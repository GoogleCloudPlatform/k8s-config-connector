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
	"net/http"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/GoogleCloudPlatform/k8s-config-connector/config/tests/samples/create"
	opcorev1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/operator/pkg/apis/core/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/kccmanager"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/kccmanager/nocache"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/registration"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/k8s"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/test"
	syncerv1alpha1 "github.com/gke-labs/kube-etl/syncer/api/v1alpha1"
	syncercrd "github.com/gke-labs/kube-etl/syncer/config/crd"
	syncercontrollers "github.com/gke-labs/kube-etl/syncer/controllers"
	mclv1alpha1 "github.com/gke-labs/multicluster-leader-election/api/v1alpha1"
	mclcrd "github.com/gke-labs/multicluster-leader-election/config/crd/bases"
	mclcontrollers "github.com/gke-labs/multicluster-leader-election/controllers"
	mclstorage "github.com/gke-labs/multicluster-leader-election/pkg/storage"
	corev1 "k8s.io/api/core/v1"
	apiextensions "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	k8sruntime "k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/rest"
	"k8s.io/utils/ptr"
	ctrl "sigs.k8s.io/controller-runtime"
	crconfig "sigs.k8s.io/controller-runtime/pkg/config"
	"sigs.k8s.io/controller-runtime/pkg/envtest"
	"sigs.k8s.io/controller-runtime/pkg/manager"
	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"
	crwebhook "sigs.k8s.io/controller-runtime/pkg/webhook"
	"sigs.k8s.io/yaml"
)

const (
	haLeaseName      = "kcc-multicluster-lease"
	haLeaseNamespace = k8s.SystemNamespace
)

// haEnvironment is two clusters that run Config Connector as one multi-cluster HA group
// against one mock GCP, without any cloud.
//
// What is real, on each cluster: the KCC manager with every resource controller, under the
// multi-cluster lease; the lease controller; the syncer; the deletion defender; and the
// webhooks that the e2e harness installs.
//
// What stands in for the real thing:
//   - envtest API servers play the clusters, and mockgcp plays GCP.
//   - A store in memory plays the lease bucket in Cloud Storage. See leaseBucket.
//   - The syncer finds the other cluster in a table, not by asking GKE. See RESTConfig.
//   - Every component acts as the API server's admin, not as its own service account, and
//     the e2e harness leaves out the webhook that denies changes to immutable fields.
type haEnvironment struct {
	t   *testing.T
	ctx context.Context

	// leases stands in for the lease bucket. Both clusters' lease controllers use it.
	leases *leaseBucket

	a, b *haCluster

	// fatals are the errors that would have ended a manager's process.
	fatalsMutex sync.Mutex
	fatals      []string
}

// haCluster is one cluster of the group.
type haCluster struct {
	env  *haEnvironment
	name string

	// gke is the identity of the cluster in the election, as in a real group.
	gke *opcorev1beta1.GKECluster

	// h holds the API server, its client, and the wiring to GCP. h.Events has every request
	// that this cluster's KCC manager sent to GCP, and no other cluster's.
	h *create.Harness

	// reconciles has what this cluster's KCC manager reconciled.
	reconciles *reconcileLog

	// kcc is the cluster's KCC manager, or nil while it is stopped.
	kcc *haManager
}

// newHAEnvironment starts two clusters with the given CRDs. On each one it starts everything
// that does not depend on the lease. The KCC managers are started by the test.
func newHAEnvironment(ctx context.Context, t *testing.T, crds create.HarnessOption) *haEnvironment {
	t.Helper()

	env := &haEnvironment{t: t, ctx: ctx, leases: newLeaseBucket()}

	env.a = env.newCluster("a", nil, crds)
	// Cluster b uses the same GCP as cluster a.
	env.b = env.newCluster("b", env.a, crds)

	for _, c := range []*haCluster{env.a, env.b} {
		c.startSystemComponents()
		c.startSyncer()
	}
	return env
}

func (e *haEnvironment) newCluster(name string, gcpFrom *haCluster, crds create.HarnessOption) *haCluster {
	t := e.t
	c := &haCluster{
		env:        e,
		name:       name,
		gke:        &opcorev1beta1.GKECluster{Project: "ha-test", Location: "us-central1", Name: "cluster-" + name},
		reconciles: newReconcileLog(),
	}

	// The KCC manager reports its reconciles to the listener in its context.
	ctx := structuredreporting.ContextWithListener(e.ctx, c.reconciles)

	opts := []create.HarnessOption{
		create.WithKubeTarget("envtest"),
		create.WithGCPTarget(create.GCPTargetModeMock),
		create.WithoutManager(),
		crds,
	}
	if gcpFrom != nil {
		opts = append(opts, create.WithGCPFrom(gcpFrom.h))
	}
	c.h = create.NewHarness(ctx, t, opts...)

	// The CRDs that `config-connector ha setup` installs.
	var haCRDs []*apiextensions.CustomResourceDefinition
	for _, b := range [][]byte{mclcrd.MultiClusterLeaseCRDYAML, syncercrd.KRMSyncerCRDYAML} {
		crd := &apiextensions.CustomResourceDefinition{}
		if err := yaml.Unmarshal(b, crd); err != nil {
			t.Fatalf("error parsing CRD: %v", err)
		}
		haCRDs = append(haCRDs, crd)
	}
	if _, err := envtest.InstallCRDs(c.h.GetRESTConfig(), envtest.CRDInstallOptions{CRDs: haCRDs}); err != nil {
		t.Fatalf("cluster %s: error installing the lease and syncer CRDs: %v", name, err)
	}

	ns := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: haLeaseNamespace}}
	if err := c.h.GetClient().Create(e.ctx, ns); err != nil {
		t.Fatalf("cluster %s: error creating namespace %s: %v", name, haLeaseNamespace, err)
	}

	// What `config-connector ha setup` writes: the ConfigConnector object names the lease and
	// this cluster. The KCC manager reads it when it is created.
	cc := &opcorev1beta1.ConfigConnector{}
	cc.Name = "configconnector.core.cnrm.cloud.google.com"
	cc.Spec.Mode = "cluster"
	cc.Spec.Experiments = &opcorev1beta1.CCExperiments{
		MultiClusterLease: &opcorev1beta1.MultiClusterLeaseSpec{
			LeaseName:  haLeaseName,
			Namespace:  haLeaseNamespace,
			GKECluster: c.gke,
		},
	}
	if err := c.h.GetClient().Create(e.ctx, cc); err != nil {
		t.Fatalf("cluster %s: error creating the ConfigConnector object: %v", name, err)
	}
	return c
}

// identity is the cluster's identity in the election.
func (c *haCluster) identity() string {
	return c.gke.ResourceName()
}

// startSystemComponents starts what runs on a cluster whether it leads or not, apart from the
// syncer: the webhooks, the deletion defender and the lease controller. On a real cluster
// each of these is a workload of its own.
func (c *haCluster) startSystemComponents() {
	t := c.env.t

	scheme := k8sruntime.NewScheme()
	for _, add := range []func(*k8sruntime.Scheme) error{
		clientgoscheme.AddToScheme,
		apiextensions.AddToScheme,
		apis.AddToScheme,
		opcorev1beta1.AddToScheme,
		mclv1alpha1.AddToScheme,
	} {
		if err := add(scheme); err != nil {
			t.Fatalf("error building scheme: %v", err)
		}
	}

	opts := manager.Options{
		Scheme:                 scheme,
		Metrics:                metricsserver.Options{BindAddress: "0"},
		HealthProbeBindAddress: "0",
		Controller:             crconfig.Controller{SkipNameValidation: ptr.To(true)},
		WebhookServer:          c.h.WebhookServer(),
	}
	// As cmd/deletiondefender does: it must not read a stale deletion timestamp from a cache.
	nocache.TurnOffAllCaching(&opts)

	mgr, err := manager.New(c.h.GetRESTConfig(), opts)
	if err != nil {
		t.Fatalf("cluster %s: error creating the manager for the system components: %v", c.name, err)
	}

	for _, wh := range c.h.Webhooks() {
		mgr.GetWebhookServer().Register(wh.Path, &crwebhook.Admission{Handler: wh.HandlerFunc(mgr)})
	}

	if err := registration.AddDeletionDefender(mgr, &controller.Deps{SkipNameValidation: true}); err != nil {
		t.Fatalf("cluster %s: error adding the deletion defender: %v", c.name, err)
	}

	// The real lease controller. Only its storage is replaced: both clusters share one
	// in-memory store instead of one Cloud Storage bucket.
	leases := mclcontrollers.NewMultiClusterLeaseReconciler(mgr.GetClient(), ctrl.Log.WithName("lease-controller-"+c.name), c.env.leases)
	if err := leases.SetupWithManager(mgr); err != nil {
		t.Fatalf("cluster %s: error adding the lease controller: %v", c.name, err)
	}

	c.env.run(mgr, fmt.Sprintf("system components of cluster %s", c.name))

	started := mgr.GetWebhookServer().StartedChecker()
	c.env.waitUntil(90*time.Second, fmt.Sprintf("the webhook server of cluster %s has started", c.name), func() bool {
		return started(&http.Request{}) == nil
	})
}

// startSyncer starts the real syncer. It reaches the other cluster through the environment,
// where the real one asks GKE for the cluster's endpoint.
func (c *haCluster) startSyncer() {
	t := c.env.t

	scheme := k8sruntime.NewScheme()
	for _, add := range []func(*k8sruntime.Scheme) error{clientgoscheme.AddToScheme, syncerv1alpha1.AddToScheme} {
		if err := add(scheme); err != nil {
			t.Fatalf("error building scheme: %v", err)
		}
	}

	mgr, err := ctrl.NewManager(c.h.GetRESTConfig(), ctrl.Options{
		Scheme:                 scheme,
		Metrics:                metricsserver.Options{BindAddress: "0"},
		HealthProbeBindAddress: "0",
		Controller:             crconfig.Controller{SkipNameValidation: ptr.To(true)},
	})
	if err != nil {
		t.Fatalf("cluster %s: error creating the syncer's manager: %v", c.name, err)
	}
	syncer := &syncercontrollers.KRMSyncerReconciler{
		Client:               mgr.GetClient(),
		Scheme:               mgr.GetScheme(),
		Manager:              mgr,
		RemoteConfigProvider: c.env,
	}
	if err := syncer.SetupWithManager(mgr); err != nil {
		t.Fatalf("cluster %s: error setting up the syncer: %v", c.name, err)
	}
	c.env.run(mgr, fmt.Sprintf("syncer of cluster %s", c.name))
}

// Key implements the syncer's RemoteConfigProvider.
func (e *haEnvironment) Key(namespace string, remote *syncerv1alpha1.RemoteConfig) (string, error) {
	return (&syncercontrollers.GKEConfigProvider{}).Key(namespace, remote)
}

// RESTConfig implements the syncer's RemoteConfigProvider: it maps the GKE cluster that a
// KRMSyncer names to the API server that plays it.
func (e *haEnvironment) RESTConfig(_ context.Context, _ string, remote *syncerv1alpha1.RemoteConfig) (*rest.Config, error) {
	if remote == nil || remote.GKECluster == nil {
		return nil, fmt.Errorf("the KRMSyncer names no GKE cluster")
	}
	for _, c := range []*haCluster{e.a, e.b} {
		if c != nil && remote.GKECluster.Project == c.gke.Project && remote.GKECluster.Location == c.gke.Location && remote.GKECluster.Name == c.gke.Name {
			return rest.CopyConfig(c.h.GetRESTConfig()), nil
		}
	}
	return nil, fmt.Errorf("the KRMSyncer names GKE cluster %+v, which is not in this test", remote.GKECluster)
}

// run starts a manager and stops it when the test ends, before the API server stops.
func (e *haEnvironment) run(mgr manager.Manager, what string) {
	t := e.t
	ctx, cancel := context.WithCancel(e.ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		if err := mgr.Start(ctx); err != nil && ctx.Err() == nil {
			t.Errorf("the manager for the %s stopped: %v", what, err)
		}
	}()
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(time.Minute):
			t.Errorf("the manager for the %s did not stop within a minute", what)
		}
	})
}

// waitUntil polls until ok returns true, and fails the test after the timeout.
func (e *haEnvironment) waitUntil(timeout time.Duration, what string, ok func() bool) {
	e.t.Helper()
	start := time.Now()
	for !ok() {
		if e.ctx.Err() != nil {
			e.t.Fatalf("FAIL: gave up waiting until %s: %v", what, e.ctx.Err())
		}
		if time.Since(start) > timeout {
			e.t.Fatalf("FAIL: timed out after %v waiting until %s", timeout, what)
		}
		time.Sleep(100 * time.Millisecond)
	}
	e.t.Logf("after %v: %s", time.Since(start).Round(100*time.Millisecond), what)
}

func (e *haEnvironment) recordFatal(msg string) {
	e.fatalsMutex.Lock()
	defer e.fatalsMutex.Unlock()
	e.fatals = append(e.fatals, msg)
}

func (e *haEnvironment) getFatals() []string {
	e.fatalsMutex.Lock()
	defer e.fatalsMutex.Unlock()
	return append([]string(nil), e.fatals...)
}

// haManager is a KCC manager that takes part in the election.
type haManager struct {
	cluster *haCluster
	mgr     manager.Manager
	cancel  context.CancelFunc

	// leading is closed when the manager has won the lease and starts its controllers.
	leading chan struct{}
	// stopped is closed when the manager has left the election.
	stopped chan struct{}
}

// startKCCManager creates the cluster's KCC manager as cmd/manager does and starts it. The
// manager waits for the lease: its controllers run only while the cluster leads.
func (c *haCluster) startKCCManager() *haManager {
	t := c.env.t
	t.Helper()
	if c.kcc != nil {
		t.Fatalf("cluster %s already runs a KCC manager", c.name)
	}

	cfg := c.h.ManagerConfig()
	cfg.MultiClusterLease = true
	cfg.SyncerIntegration = true
	// In production a manager that loses the lease, or hits an error that it cannot go on
	// from, ends its process. Here every manager shares the test's process.
	cfg.SuppressExitOnLeadershipLoss = true
	cfg.OnFatal = func(format string, args ...interface{}) {
		c.env.recordFatal(fmt.Sprintf("cluster %s: %s", c.name, fmt.Sprintf(format, args...)))
		runtime.Goexit()
	}

	ctx, cancel := context.WithCancel(c.h.Ctx)
	mgr, err := kccmanager.New(ctx, c.h.GetRESTConfig(), cfg)
	if err != nil {
		cancel()
		t.Fatalf("cluster %s: error creating the KCC manager: %v", c.name, err)
	}

	m := &haManager{
		cluster: c,
		mgr:     mgr,
		cancel:  cancel,
		leading: make(chan struct{}),
		stopped: make(chan struct{}),
	}
	// A runnable starts with the controllers, when the manager wins the lease.
	if err := mgr.Add(manager.RunnableFunc(func(ctx context.Context) error {
		close(m.leading)
		<-ctx.Done()
		return nil
	})); err != nil {
		cancel()
		t.Fatalf("cluster %s: error adding the start signal to the KCC manager: %v", c.name, err)
	}

	go func() {
		defer close(m.stopped)
		if err := mgr.Start(ctx); err != nil && ctx.Err() == nil {
			t.Errorf("cluster %s: the KCC manager stopped: %v", c.name, err)
		}
	}()
	t.Cleanup(m.stop)

	c.kcc = m
	// The helpers of the create package read objects through the harness's manager.
	c.h.Manager = mgr
	return m
}

// isLeading reports whether the manager has won the lease.
func (m *haManager) isLeading() bool {
	select {
	case <-m.leading:
		return true
	default:
		return false
	}
}

// stop stops the manager the way `config-connector ha failover` does: the manager goes away
// and no longer renews the lease, which then expires. It returns when the manager has left
// the election and none of its reconciles is still running.
func (m *haManager) stop() {
	t := m.cluster.env.t
	m.cancel()
	select {
	case <-m.stopped:
	case <-time.After(time.Minute):
		t.Errorf("cluster %s: the KCC manager did not stop within a minute", m.cluster.name)
	}
	deadline := time.Now().Add(time.Minute)
	for m.cluster.reconciles.running() > 0 && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
	}
	if n := m.cluster.reconciles.running(); n > 0 {
		t.Errorf("cluster %s: %d reconciles still run a minute after the KCC manager was stopped", m.cluster.name, n)
	}
	if m.cluster.kcc == m {
		m.cluster.kcc = nil
	}
}

// gcpRequests returns the requests that the cluster's KCC managers have sent to GCP so far.
func (c *haCluster) gcpRequests() []*test.LogEntry {
	return c.h.Events.GetHTTPEvents()
}

// leaseBucket stands in for the lease bucket in Cloud Storage. It keeps the rule that makes
// the bucket a lock: an update succeeds only against the version that the writer read. It
// also records every change of holder.
type leaseBucket struct {
	mclstorage.Storage

	mutex   sync.Mutex
	holders []string
}

func newLeaseBucket() *leaseBucket {
	return &leaseBucket{Storage: mclstorage.NewFakeStorage()}
}

func (b *leaseBucket) CreateLease(ctx context.Context, key string, data mclstorage.LeaseData) (*mclstorage.LeaseObject, error) {
	obj, err := b.Storage.CreateLease(ctx, key, data)
	if err == nil {
		b.observe(data.HolderIdentity)
	}
	return obj, err
}

func (b *leaseBucket) UpdateLease(ctx context.Context, key string, obj *mclstorage.LeaseObject) (*mclstorage.LeaseObject, error) {
	updated, err := b.Storage.UpdateLease(ctx, key, obj)
	if err == nil {
		b.observe(obj.Data.HolderIdentity)
	}
	return updated, err
}

func (b *leaseBucket) observe(holder string) {
	b.mutex.Lock()
	defer b.mutex.Unlock()
	if len(b.holders) == 0 || b.holders[len(b.holders)-1] != holder {
		b.holders = append(b.holders, holder)
	}
}

// holder returns the identity that holds the lease, or "" if nobody ever did.
func (b *leaseBucket) holder() string {
	b.mutex.Lock()
	defer b.mutex.Unlock()
	if len(b.holders) == 0 {
		return ""
	}
	return b.holders[len(b.holders)-1]
}

// history returns every holder of the lease, in order.
func (b *leaseBucket) history() []string {
	b.mutex.Lock()
	defer b.mutex.Unlock()
	return append([]string(nil), b.holders...)
}

// reconcileLog records what one cluster's KCC manager reconciled. Every controller reports
// to it: Terraform-based, DCL-based, direct and IAM.
type reconcileLog struct {
	mutex sync.Mutex
	// inFlight is the number of reconciles that have started and not ended.
	inFlight int
	// succeeded counts the reconciles of each object that ended without an error.
	succeeded map[string]int
	// diffs has the objects for which a controller found GCP different from the spec.
	diffs []string
}

var _ structuredreporting.Listener = &reconcileLog{}

func newReconcileLog() *reconcileLog {
	return &reconcileLog{succeeded: make(map[string]int)}
}

func objectKey(gk schema.GroupKind, namespace, name string) string {
	return fmt.Sprintf("%s/%s/%s", gk.Kind, namespace, name)
}

func keyOf(u *unstructured.Unstructured) string {
	return objectKey(u.GroupVersionKind().GroupKind(), u.GetNamespace(), u.GetName())
}

func (l *reconcileLog) OnError(context.Context, error, ...any) {}

func (l *reconcileLog) OnDiff(_ context.Context, diff *structuredreporting.Diff) {
	if diff == nil || (!diff.HasDiff() && !diff.IsNewObject) {
		return
	}
	key := "an unknown object"
	if diff.Object != nil {
		key = keyOf(diff.Object)
	}
	var fields []string
	for _, f := range diff.Fields {
		fields = append(fields, f.ID)
	}
	l.mutex.Lock()
	defer l.mutex.Unlock()
	l.diffs = append(l.diffs, fmt.Sprintf("%s (new in GCP: %v; fields: %v)", key, diff.IsNewObject, fields))
}

func (l *reconcileLog) OnReconcileStart(context.Context, *unstructured.Unstructured, k8s.ReconcilerType) {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	l.inFlight++
}

func (l *reconcileLog) OnReconcileEnd(_ context.Context, u *unstructured.Unstructured, _ reconcile.Result, err error, _ k8s.ReconcilerType) {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	l.inFlight--
	if err == nil && u != nil {
		l.succeeded[keyOf(u)]++
	}
}

// running returns the number of reconciles in flight.
func (l *reconcileLog) running() int {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	return l.inFlight
}

// successes returns how often each object was reconciled without an error.
func (l *reconcileLog) successes() map[string]int {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	out := make(map[string]int, len(l.succeeded))
	for k, v := range l.succeeded {
		out[k] = v
	}
	return out
}

// diffsSince returns the diffs reported after the first n.
func (l *reconcileLog) diffsSince(n int) []string {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	if n >= len(l.diffs) {
		return nil
	}
	return append([]string(nil), l.diffs[n:]...)
}

func (l *reconcileLog) diffCount() int {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	return len(l.diffs)
}
