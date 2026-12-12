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

package configconnector

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	corev1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/operator/pkg/apis/core/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/operator/pkg/controllers"
	"github.com/GoogleCloudPlatform/k8s-config-connector/operator/pkg/k8s"
	cnrmmanifest "github.com/GoogleCloudPlatform/k8s-config-connector/operator/pkg/manifest"
	testcontroller "github.com/GoogleCloudPlatform/k8s-config-connector/operator/pkg/test/controller"
	testmain "github.com/GoogleCloudPlatform/k8s-config-connector/operator/pkg/test/main"
	testmocks "github.com/GoogleCloudPlatform/k8s-config-connector/operator/pkg/test/mocks"

	"github.com/go-logr/logr"
	corev1 "k8s.io/api/core/v1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/wait"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/metadata"
	metadatafake "k8s.io/client-go/metadata/fake"
	k8stesting "k8s.io/client-go/testing"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/controller"
	"sigs.k8s.io/controller-runtime/pkg/event"
	"sigs.k8s.io/controller-runtime/pkg/manager"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"
	"sigs.k8s.io/kubebuilder-declarative-pattern/pkg/patterns/declarative"
	"sigs.k8s.io/kubebuilder-declarative-pattern/pkg/patterns/declarative/pkg/applier"
	"sigs.k8s.io/kubebuilder-declarative-pattern/pkg/patterns/declarative/pkg/manifest"
	"sigs.k8s.io/yaml"
)

type testCRDSpec struct {
	Name        string
	Group       string
	Kind        string
	Plural      string
	Singular    string
	Labels      map[string]string
	Annotations map[string]string
}

var (
	storageBucketSpec = testCRDSpec{
		Name:     "storagebuckets.storage.cnrm.cloud.google.com",
		Group:    "storage.cnrm.cloud.google.com",
		Kind:     "StorageBucket",
		Plural:   "storagebuckets",
		Singular: "storagebucket",
	}
	storageNotificationSpec = testCRDSpec{
		Name:     "storagenotifications.storage.cnrm.cloud.google.com",
		Group:    "storage.cnrm.cloud.google.com",
		Kind:     "StorageNotification",
		Plural:   "storagenotifications",
		Singular: "storagenotification",
	}
	pubsubTopicSpec = testCRDSpec{
		Name:     "pubsubtopics.pubsub.cnrm.cloud.google.com",
		Group:    "pubsub.cnrm.cloud.google.com",
		Kind:     "PubSubTopic",
		Plural:   "pubsubtopics",
		Singular: "pubsubtopic",
	}
	pubsubSubscriptionSpec = testCRDSpec{
		Name:     "pubsubsubscriptions.pubsub.cnrm.cloud.google.com",
		Group:    "pubsub.cnrm.cloud.google.com",
		Kind:     "PubSubSubscription",
		Plural:   "pubsubsubscriptions",
		Singular: "pubsubsubscription",
	}
	bigQueryDatasetSpec = testCRDSpec{
		Name:     "bigquerydatasets.bigquery.cnrm.cloud.google.com",
		Group:    "bigquery.cnrm.cloud.google.com",
		Kind:     "BigQueryDataset",
		Plural:   "bigquerydatasets",
		Singular: "bigquerydataset",
	}
)

func makeKCCCRD(spec testCRDSpec) *apiextensionsv1.CustomResourceDefinition {
	lbls := map[string]string{
		k8s.KCCSystemLabelSelectorRaw: "true",
		k8s.ManagedByKCCLabel:         "true",
	}
	if spec.Labels != nil {
		lbls = spec.Labels
	}
	return &apiextensionsv1.CustomResourceDefinition{
		TypeMeta: metav1.TypeMeta{
			APIVersion: apiextensionsv1.SchemeGroupVersion.String(),
			Kind:       "CustomResourceDefinition",
		},
		ObjectMeta: metav1.ObjectMeta{
			Name:        spec.Name,
			Labels:      lbls,
			Annotations: spec.Annotations,
		},
		Spec: apiextensionsv1.CustomResourceDefinitionSpec{
			Group: spec.Group,
			Names: apiextensionsv1.CustomResourceDefinitionNames{
				Kind:     spec.Kind,
				ListKind: spec.Kind + "List",
				Plural:   spec.Plural,
				Singular: spec.Singular,
			},
			Scope: apiextensionsv1.NamespaceScoped,
			Versions: []apiextensionsv1.CustomResourceDefinitionVersion{
				{
					Name:    "v1beta1",
					Served:  true,
					Storage: true,
					Schema: &apiextensionsv1.CustomResourceValidation{
						OpenAPIV3Schema: &apiextensionsv1.JSONSchemaProps{
							Type: "object",
							Properties: map[string]apiextensionsv1.JSONSchemaProps{
								"spec": {
									Type:                   "object",
									XPreserveUnknownFields: ptr.To(true),
								},
								"status": {
									Type:                   "object",
									XPreserveUnknownFields: ptr.To(true),
								},
							},
						},
					},
				},
			},
		},
	}
}

func crdsToManifestYAML(t *testing.T, crds ...*apiextensionsv1.CustomResourceDefinition) string {
	t.Helper()
	var parts []string
	for _, crd := range crds {
		b, err := yaml.Marshal(crd)
		if err != nil {
			t.Fatalf("failed to marshal CRD %s: %v", crd.Name, err)
		}
		parts = append(parts, string(b))
	}
	return strings.Join(parts, "---\n")
}

func createTempChannelRepo(t *testing.T, crds ...*apiextensionsv1.CustomResourceDefinition) string {
	t.Helper()
	root := t.TempDir()
	const ver = "1.0.0"

	stableYAML := fmt.Sprintf("manifests:\n - version: %s\n", ver)
	if err := os.WriteFile(filepath.Join(root, "stable"), []byte(stableYAML), 0o600); err != nil {
		t.Fatalf("failed writing stable channel: %v", err)
	}

	pkgDir := filepath.Join(root, "packages", "configconnector", ver)
	nsDir := filepath.Join(pkgDir, "namespaced")
	wiDir := filepath.Join(pkgDir, "cluster", "workload-identity")
	for _, dir := range []string{nsDir, wiDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("failed creating directory %s: %v", dir, err)
		}
	}

	crdsYAML := crdsToManifestYAML(t, crds...)
	if err := os.WriteFile(filepath.Join(pkgDir, "crds.yaml"), []byte(crdsYAML), 0o600); err != nil {
		t.Fatalf("failed writing crds.yaml: %v", err)
	}

	namespacedSystemYAML := `apiVersion: v1
kind: Namespace
metadata:
  name: cnrm-system
  annotations:
    cnrm.cloud.google.com/version: 1.0.0
`
	if err := os.WriteFile(filepath.Join(nsDir, "0-cnrm-system.yaml"), []byte(namespacedSystemYAML), 0o600); err != nil {
		t.Fatalf("failed writing namespaced 0-cnrm-system.yaml: %v", err)
	}

	clusterWISystemYAML := `apiVersion: v1
kind: Namespace
metadata:
  name: cnrm-system
  annotations:
    cnrm.cloud.google.com/version: 1.0.0
---
apiVersion: v1
kind: ServiceAccount
metadata:
  name: cnrm-controller-manager
  namespace: cnrm-system
`
	if err := os.WriteFile(filepath.Join(wiDir, "0-cnrm-system.yaml"), []byte(clusterWISystemYAML), 0o600); err != nil {
		t.Fatalf("failed writing cluster 0-cnrm-system.yaml: %v", err)
	}

	return root
}

func waitForCRDEstablished(ctx context.Context, t *testing.T, c client.Client, crdName string) {
	t.Helper()
	err := wait.PollUntilContextTimeout(ctx, 50*time.Millisecond, 15*time.Second, true, func(ctx context.Context) (bool, error) {
		var crd apiextensionsv1.CustomResourceDefinition
		if err := c.Get(ctx, types.NamespacedName{Name: crdName}, &crd); err != nil {
			if apierrors.IsNotFound(err) {
				return false, nil
			}
			return false, err
		}
		for _, cond := range crd.Status.Conditions {
			if cond.Type == apiextensionsv1.Established && cond.Status == apiextensionsv1.ConditionTrue {
				return true, nil
			}
		}
		return false, nil
	})
	if err != nil {
		t.Fatalf("CRD %s did not become Established: %v", crdName, err)
	}
}

func createCRDAndWait(ctx context.Context, t *testing.T, c client.Client, crd *apiextensionsv1.CustomResourceDefinition) {
	t.Helper()
	if err := c.Create(ctx, crd.DeepCopy()); err != nil {
		t.Fatalf("failed creating CRD %s: %v", crd.Name, err)
	}
	waitForCRDEstablished(ctx, t, c, crd.Name)
}

func assertCRDExists(ctx context.Context, t *testing.T, c client.Client, crdName string) {
	t.Helper()
	var crd apiextensionsv1.CustomResourceDefinition
	if err := c.Get(ctx, types.NamespacedName{Name: crdName}, &crd); err != nil {
		t.Errorf("expected CRD %s to exist, got error: %v", crdName, err)
	}
}

func assertCRDExistsNotTerminating(ctx context.Context, t *testing.T, c client.Client, crdName string) {
	t.Helper()
	var crd apiextensionsv1.CustomResourceDefinition
	if err := c.Get(ctx, types.NamespacedName{Name: crdName}, &crd); err != nil {
		t.Errorf("expected CRD %s to exist, got error: %v", crdName, err)
		return
	}
	if !crd.DeletionTimestamp.IsZero() {
		t.Errorf("expected CRD %s to be active (not terminating), got DeletionTimestamp=%v", crdName, crd.DeletionTimestamp)
	}
}

func startEnvTest(t *testing.T) (context.Context, manager.Manager) {
	t.Helper()
	mgr, stop := testmain.StartTestManagerFromNewTestEnv()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(func() {
		// Cancel active watches (e.g., customizationWatcher) before stopping
		// kube-apiserver so envtest shuts down promptly without hitting ControlPlaneStopTimeout.
		cancel()
		stop()
	})
	return ctx, mgr
}

func assertCRDDeleted(ctx context.Context, t *testing.T, c client.Client, crdName string) {
	t.Helper()
	var lastErr error
	err := wait.PollUntilContextTimeout(ctx, 25*time.Millisecond, 10*time.Second, true, func(ctx context.Context) (bool, error) {
		var crd apiextensionsv1.CustomResourceDefinition
		lastErr = c.Get(ctx, types.NamespacedName{Name: crdName}, &crd)
		if apierrors.IsNotFound(lastErr) {
			return true, nil
		}
		return false, nil
	})
	if err != nil {
		t.Errorf("expected CRD %s to be deleted (NotFound), got err=%v (poll err=%v)", crdName, lastErr, err)
	}
}

var allTestCRDSpecs = []testCRDSpec{
	storageBucketSpec,
	storageNotificationSpec,
	pubsubTopicSpec,
	pubsubSubscriptionSpec,
	bigQueryDatasetSpec,
}

func resetEnvTestCluster(ctx context.Context, t *testing.T, c client.Client, specs ...testCRDSpec) {
	t.Helper()

	// 1. Delete singleton ConfigConnector if present.
	var cc corev1beta1.ConfigConnector
	if err := c.Get(ctx, controllers.ValidConfigConnectorNamespacedName, &cc); err == nil {
		if len(cc.Finalizers) > 0 {
			cc.Finalizers = nil
			if err := c.Update(ctx, &cc); err != nil && !apierrors.IsNotFound(err) {
				t.Fatalf("reset: failed clearing CC finalizers: %v", err)
			}
		}
		if err := c.Delete(ctx, &cc); err != nil && !apierrors.IsNotFound(err) {
			t.Fatalf("reset: failed deleting CC: %v", err)
		}
		if err := wait.PollUntilContextTimeout(ctx, 25*time.Millisecond, 10*time.Second, true, func(ctx context.Context) (bool, error) {
			var check corev1beta1.ConfigConnector
			err := c.Get(ctx, controllers.ValidConfigConnectorNamespacedName, &check)
			return apierrors.IsNotFound(err), nil
		}); err != nil {
			t.Fatalf("reset: timed out waiting for CC deletion: %v", err)
		}
	}

	// 2. Delete all ConfigConnectorContext objects across all namespaces.
	var cccList corev1beta1.ConfigConnectorContextList
	if err := c.List(ctx, &cccList); err != nil {
		t.Fatalf("reset: failed listing CCCs: %v", err)
	}
	for i := range cccList.Items {
		ccc := &cccList.Items[i]
		if len(ccc.Finalizers) > 0 {
			ccc.Finalizers = nil
			if err := c.Update(ctx, ccc); err != nil && !apierrors.IsNotFound(err) {
				t.Fatalf("reset: failed clearing CCC finalizers %s/%s: %v", ccc.Namespace, ccc.Name, err)
			}
		}
		if err := c.Delete(ctx, ccc); err != nil && !apierrors.IsNotFound(err) {
			t.Fatalf("reset: failed deleting CCC %s/%s: %v", ccc.Namespace, ccc.Name, err)
		}
	}
	if len(cccList.Items) > 0 {
		if err := wait.PollUntilContextTimeout(ctx, 25*time.Millisecond, 10*time.Second, true, func(ctx context.Context) (bool, error) {
			var remaining corev1beta1.ConfigConnectorContextList
			if err := c.List(ctx, &remaining); err != nil {
				return false, err
			}
			return len(remaining.Items) == 0, nil
		}); err != nil {
			t.Fatalf("reset: timed out waiting for CCC deletion: %v", err)
		}
	}

	// 3. Delete any CRs and test CRDs so each subtest starts with a clean CRD state.
	for _, spec := range specs {
		var crd apiextensionsv1.CustomResourceDefinition
		if err := c.Get(ctx, types.NamespacedName{Name: spec.Name}, &crd); err != nil {
			if apierrors.IsNotFound(err) {
				continue
			}
			t.Fatalf("reset: failed getting CRD %s: %v", spec.Name, err)
		}

		// Clear any custom CRs (and their finalizers) before deleting the CRD.
		var crList unstructured.UnstructuredList
		crList.SetAPIVersion(spec.Group + "/v1beta1")
		crList.SetKind(spec.Kind + "List")
		if err := c.List(ctx, &crList); err == nil {
			for i := range crList.Items {
				item := &crList.Items[i]
				if len(item.GetFinalizers()) > 0 {
					item.SetFinalizers(nil)
					_ = c.Update(ctx, item)
				}
				_ = c.Delete(ctx, item)
			}
		}

		// Strip any custom test finalizers on the CRD (preserving built-in cleanup finalizer).
		var keptFinalizers []string
		for _, f := range crd.Finalizers {
			if f == apiextensionsv1.CustomResourceCleanupFinalizer {
				keptFinalizers = append(keptFinalizers, f)
			}
		}
		if len(keptFinalizers) != len(crd.Finalizers) {
			crd.Finalizers = keptFinalizers
			_ = c.Update(ctx, &crd)
		}
		if crd.DeletionTimestamp.IsZero() {
			if err := c.Delete(ctx, &crd); err != nil && !apierrors.IsNotFound(err) {
				t.Fatalf("reset: failed deleting CRD %s: %v", spec.Name, err)
			}
		}
		assertCRDDeleted(ctx, t, c, spec.Name)
	}

	// 4. Delete cluster-mode controller manager ServiceAccount if present.
	sa := &corev1.ServiceAccount{
		ObjectMeta: metav1.ObjectMeta{
			Name:      k8s.KCCControllerManagerComponent,
			Namespace: k8s.CNRMSystemNamespace,
		},
	}
	if err := c.Delete(ctx, sa); err != nil && !apierrors.IsNotFound(err) {
		t.Fatalf("reset: failed deleting ServiceAccount %s/%s: %v", sa.Namespace, sa.Name, err)
	}
}

func createUnstructuredCR(ctx context.Context, t *testing.T, c client.Client, spec testCRDSpec, ns, name string, finalizers []string) *unstructured.Unstructured {
	t.Helper()
	var created *unstructured.Unstructured
	var lastErr error
	err := wait.PollUntilContextTimeout(ctx, 50*time.Millisecond, 15*time.Second, true, func(ctx context.Context) (bool, error) {
		u := &unstructured.Unstructured{
			Object: map[string]interface{}{
				"apiVersion": spec.Group + "/v1beta1",
				"kind":       spec.Kind,
				"metadata": map[string]interface{}{
					"name":      name,
					"namespace": ns,
				},
				"spec": map[string]interface{}{},
			},
		}
		if len(finalizers) > 0 {
			u.SetFinalizers(finalizers)
		}
		lastErr = c.Create(ctx, u)
		if lastErr == nil {
			created = u
			return true, nil
		}
		if meta.IsNoMatchError(lastErr) || apierrors.IsNotFound(lastErr) {
			return false, nil
		}
		return false, lastErr
	})
	if err != nil {
		t.Fatalf("failed creating CR %s/%s (%s): %v (lastErr=%v)", ns, name, spec.Kind, err, lastErr)
	}
	return created
}

func buildSingletonCC(mode string, uninstall *bool, rs *corev1beta1.ResourceSettings) *corev1beta1.ConfigConnector {
	cc := &corev1beta1.ConfigConnector{
		TypeMeta: metav1.TypeMeta{
			APIVersion: corev1beta1.GroupVersion.String(),
			Kind:       "ConfigConnector",
		},
		ObjectMeta: metav1.ObjectMeta{
			Name: corev1beta1.ConfigConnectorAllowedName,
		},
		Spec: corev1beta1.ConfigConnectorSpec{
			Mode: mode,
		},
	}
	if mode == k8s.ClusterMode {
		cc.Spec.GoogleServiceAccount = "test-gsa@test-project.iam.gserviceaccount.com"
	}
	if uninstall != nil || rs != nil {
		cc.Spec.Experiments = &corev1beta1.CCExperiments{
			UninstallUnusedCRDs: uninstall,
			ResourceSettings:    rs,
		}
	}
	return cc
}

func buildCCC(ns string, rs *corev1beta1.ResourceSettings) *corev1beta1.ConfigConnectorContext {
	ccc := &corev1beta1.ConfigConnectorContext{
		TypeMeta: metav1.TypeMeta{
			APIVersion: corev1beta1.GroupVersion.String(),
			Kind:       "ConfigConnectorContext",
		},
		ObjectMeta: metav1.ObjectMeta{
			Name:      corev1beta1.ConfigConnectorContextAllowedName,
			Namespace: ns,
		},
		Spec: corev1beta1.ConfigConnectorContextSpec{
			GoogleServiceAccount: "test-gsa@test-project.iam.gserviceaccount.com",
		},
	}
	if rs != nil {
		ccc.Spec.Experiments = &corev1beta1.Experiments{
			ResourceSettings: rs,
		}
	}
	return ccc
}

func buildCRDManifest(ctx context.Context, t *testing.T, crds ...*apiextensionsv1.CustomResourceDefinition) *manifest.Objects {
	t.Helper()
	var docs []string
	for _, crd := range crds {
		b, err := yaml.Marshal(crd)
		if err != nil {
			t.Fatalf("failed to marshal CRD %s: %v", crd.Name, err)
		}
		docs = append(docs, string(b))
	}
	return testcontroller.ParseObjects(ctx, t, docs)
}

func manifestCRDNames(m *manifest.Objects) map[string]bool {
	out := make(map[string]bool)
	for _, obj := range m.Items {
		if obj.Kind == "CustomResourceDefinition" {
			out[obj.UnstructuredObject().GetName()] = true
		}
	}
	return out
}

func newTestScheme() *runtime.Scheme {
	return controllers.BuildScheme()
}

func newMetaScheme(t *testing.T) *runtime.Scheme {
	t.Helper()
	s := metadatafake.NewTestScheme()
	if err := metav1.AddMetaToScheme(s); err != nil {
		t.Fatalf("failed adding meta to scheme: %v", err)
	}
	return s
}

// ---------------------------------------------------------------------------
// Pure Unit Tests: ShouldUninstallUnusedCRDs, Truth Table, Predicate (T1.3, T3.4, T3.9)
// ---------------------------------------------------------------------------

func TestShouldUninstallUnusedCRDs(t *testing.T) {
	t.Parallel()

	var nilCC *corev1beta1.ConfigConnector
	if nilCC.ShouldUninstallUnusedCRDs() {
		t.Error("expected false for nil ConfigConnector")
	}
	if (&corev1beta1.ConfigConnector{}).ShouldUninstallUnusedCRDs() {
		t.Error("expected false when Experiments is nil")
	}
	if (&corev1beta1.ConfigConnector{
		Spec: corev1beta1.ConfigConnectorSpec{Experiments: &corev1beta1.CCExperiments{}},
	}).ShouldUninstallUnusedCRDs() {
		t.Error("expected false when UninstallUnusedCRDs is nil")
	}
	if (&corev1beta1.ConfigConnector{
		Spec: corev1beta1.ConfigConnectorSpec{
			Experiments: &corev1beta1.CCExperiments{UninstallUnusedCRDs: ptr.To(false)},
		},
	}).ShouldUninstallUnusedCRDs() {
		t.Error("expected false when UninstallUnusedCRDs is false")
	}
	if !(&corev1beta1.ConfigConnector{
		Spec: corev1beta1.ConfigConnectorSpec{
			Experiments: &corev1beta1.CCExperiments{UninstallUnusedCRDs: ptr.To(true)},
		},
	}).ShouldUninstallUnusedCRDs() {
		t.Error("expected true when UninstallUnusedCRDs is true")
	}
}

// TestComputeActiveCRDFilterTruthTable covers all 9 (CC, CCC) combinations,
// cluster mode, exact case-sensitive matching, group-only vs group+kind, and invalid modes.
func TestComputeActiveCRDFilterTruthTable(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	scheme := newTestScheme()

	storageFilter := corev1beta1.ResourceFilter{
		Group: ptr.To(storageBucketSpec.Group),
		Kind:  ptr.To(storageBucketSpec.Kind),
	}
	pubsubFilter := corev1beta1.ResourceFilter{
		Group: ptr.To(pubsubTopicSpec.Group),
		Kind:  ptr.To(pubsubTopicSpec.Kind),
	}
	pubsubGroupFilter := corev1beta1.ResourceFilter{
		Group: ptr.To(pubsubTopicSpec.Group),
	}

	tests := []struct {
		name              string
		cc                *corev1beta1.ConfigConnector
		cccs              []*corev1beta1.ConfigConnectorContext
		wantSkipSubstr    string
		wantSkipNotSubstr string
		wantActive        []testCRDSpec
		wantInactive      []testCRDSpec
	}{
		{
			name:       "Row 1: namespaced CC=nil, CCC=nil -> keep all",
			cc:         buildSingletonCC(k8s.NamespacedMode, ptr.To(true), nil),
			cccs:       []*corev1beta1.ConfigConnectorContext{buildCCC("ns-a", nil)},
			wantActive: []testCRDSpec{storageBucketSpec, pubsubTopicSpec, bigQueryDatasetSpec},
		},
		{
			name: "Row 2 (T3.4): namespaced CC=nil, CCC=exclude -> keep all",
			cc:   buildSingletonCC(k8s.NamespacedMode, ptr.To(true), nil),
			cccs: []*corev1beta1.ConfigConnectorContext{
				buildCCC("ns-a", &corev1beta1.ResourceSettings{
					Mode:      corev1beta1.ResourceSettingsModeExclude,
					Resources: []corev1beta1.ResourceFilter{storageFilter},
				}),
			},
			wantActive: []testCRDSpec{storageBucketSpec, pubsubTopicSpec, bigQueryDatasetSpec},
		},
		{
			name: "Row 3 (T3.4): namespaced CC=nil, CCC=include -> keep all",
			cc:   buildSingletonCC(k8s.NamespacedMode, ptr.To(true), nil),
			cccs: []*corev1beta1.ConfigConnectorContext{
				buildCCC("ns-a", &corev1beta1.ResourceSettings{
					Mode:      corev1beta1.ResourceSettingsModeInclude,
					Resources: []corev1beta1.ResourceFilter{storageFilter},
				}),
			},
			wantActive: []testCRDSpec{storageBucketSpec, pubsubTopicSpec, bigQueryDatasetSpec},
		},
		{
			name: "Row 4: namespaced CC=exclude(default empty mode), CCC=nil -> exclude CC only",
			cc: buildSingletonCC(k8s.NamespacedMode, ptr.To(true), &corev1beta1.ResourceSettings{
				Resources: []corev1beta1.ResourceFilter{pubsubFilter},
			}),
			cccs:         []*corev1beta1.ConfigConnectorContext{buildCCC("ns-a", nil)},
			wantActive:   []testCRDSpec{storageBucketSpec, pubsubSubscriptionSpec, bigQueryDatasetSpec},
			wantInactive: []testCRDSpec{pubsubTopicSpec},
		},
		{
			name: "Row 5: namespaced CC=exclude(PubSubTopic), CCC=exclude(StorageBucket) -> exclude CC only",
			cc: buildSingletonCC(k8s.NamespacedMode, ptr.To(true), &corev1beta1.ResourceSettings{
				Mode:      corev1beta1.ResourceSettingsModeExclude,
				Resources: []corev1beta1.ResourceFilter{pubsubFilter},
			}),
			cccs: []*corev1beta1.ConfigConnectorContext{
				buildCCC("ns-a", &corev1beta1.ResourceSettings{
					Mode:      corev1beta1.ResourceSettingsModeExclude,
					Resources: []corev1beta1.ResourceFilter{storageFilter},
				}),
			},
			wantActive:   []testCRDSpec{storageBucketSpec, bigQueryDatasetSpec},
			wantInactive: []testCRDSpec{pubsubTopicSpec},
		},
		{
			name: "Row 6: namespaced CC=include(StorageBucket), CCC=nil -> keep StorageBucket only",
			cc: buildSingletonCC(k8s.NamespacedMode, ptr.To(true), &corev1beta1.ResourceSettings{
				Mode:      corev1beta1.ResourceSettingsModeInclude,
				Resources: []corev1beta1.ResourceFilter{storageFilter},
			}),
			cccs:         []*corev1beta1.ConfigConnectorContext{buildCCC("ns-a", nil)},
			wantActive:   []testCRDSpec{storageBucketSpec},
			wantInactive: []testCRDSpec{storageNotificationSpec, pubsubTopicSpec, bigQueryDatasetSpec},
		},
		{
			name: "Row 7: namespaced CC=include(StorageBucket), CCC=include(pubsub group) -> union",
			cc: buildSingletonCC(k8s.NamespacedMode, ptr.To(true), &corev1beta1.ResourceSettings{
				Mode:      corev1beta1.ResourceSettingsModeInclude,
				Resources: []corev1beta1.ResourceFilter{storageFilter},
			}),
			cccs: []*corev1beta1.ConfigConnectorContext{
				buildCCC("ns-a", &corev1beta1.ResourceSettings{
					Mode:      corev1beta1.ResourceSettingsModeInclude,
					Resources: []corev1beta1.ResourceFilter{pubsubGroupFilter},
				}),
			},
			wantActive:   []testCRDSpec{storageBucketSpec, pubsubTopicSpec, pubsubSubscriptionSpec},
			wantInactive: []testCRDSpec{storageNotificationSpec, bigQueryDatasetSpec},
		},
		{
			name: "Row 8: mode conflict CC=exclude, CCC=include -> fail closed",
			cc: buildSingletonCC(k8s.NamespacedMode, ptr.To(true), &corev1beta1.ResourceSettings{
				Mode:      corev1beta1.ResourceSettingsModeExclude,
				Resources: []corev1beta1.ResourceFilter{pubsubFilter},
			}),
			cccs: []*corev1beta1.ConfigConnectorContext{
				buildCCC("ns-conflict", &corev1beta1.ResourceSettings{
					Mode:      corev1beta1.ResourceSettingsModeInclude,
					Resources: []corev1beta1.ResourceFilter{pubsubFilter},
				}),
			},
			wantSkipSubstr: "ns-conflict",
			wantActive:     []testCRDSpec{storageBucketSpec, pubsubTopicSpec, bigQueryDatasetSpec},
		},
		{
			name: "Row 9: mode conflict CC=include, CCC=exclude -> fail closed",
			cc: buildSingletonCC(k8s.NamespacedMode, ptr.To(true), &corev1beta1.ResourceSettings{
				Mode:      corev1beta1.ResourceSettingsModeInclude,
				Resources: []corev1beta1.ResourceFilter{storageFilter},
			}),
			cccs: []*corev1beta1.ConfigConnectorContext{
				buildCCC("ns-conflict", &corev1beta1.ResourceSettings{
					Mode:      corev1beta1.ResourceSettingsModeExclude,
					Resources: []corev1beta1.ResourceFilter{pubsubFilter},
				}),
			},
			wantSkipSubstr: "ns-conflict",
			wantActive:     []testCRDSpec{storageBucketSpec, pubsubTopicSpec, bigQueryDatasetSpec},
		},
		{
			name: "case-sensitive exact match: wrong case and Kind-only never match",
			cc: buildSingletonCC(k8s.ClusterMode, ptr.To(true), &corev1beta1.ResourceSettings{
				Mode: corev1beta1.ResourceSettingsModeExclude,
				Resources: []corev1beta1.ResourceFilter{
					{Group: ptr.To("Storage.cnrm.cloud.google.com"), Kind: ptr.To("StorageBucket")},
					{Group: ptr.To(pubsubTopicSpec.Group), Kind: ptr.To("pubsubtopic")},
					{Group: ptr.To(" " + bigQueryDatasetSpec.Group), Kind: ptr.To(bigQueryDatasetSpec.Kind)},
					{Kind: ptr.To(storageNotificationSpec.Kind)},
				},
			}),
			wantActive: []testCRDSpec{storageBucketSpec, storageNotificationSpec, pubsubTopicSpec, bigQueryDatasetSpec},
		},
		{
			name: "T5.8 invalid CC mode -> fail closed",
			cc: buildSingletonCC(k8s.ClusterMode, ptr.To(true), &corev1beta1.ResourceSettings{
				Mode:      corev1beta1.ResourceSettingsMode("invalid"),
				Resources: []corev1beta1.ResourceFilter{pubsubFilter},
			}),
			wantSkipSubstr: "unrecognized resourceSettings.mode",
			wantActive:     []testCRDSpec{storageBucketSpec, pubsubTopicSpec, bigQueryDatasetSpec},
		},
		{
			name: "T5.8 invalid CCC mode -> fail closed",
			cc: buildSingletonCC(k8s.NamespacedMode, ptr.To(true), &corev1beta1.ResourceSettings{
				Mode:      corev1beta1.ResourceSettingsModeInclude,
				Resources: []corev1beta1.ResourceFilter{storageFilter},
			}),
			cccs: []*corev1beta1.ConfigConnectorContext{
				buildCCC("ns-bad", &corev1beta1.ResourceSettings{
					Mode: corev1beta1.ResourceSettingsMode("bogus"),
				}),
			},
			wantSkipSubstr: "ns-bad",
			wantActive:     []testCRDSpec{storageBucketSpec, pubsubTopicSpec, bigQueryDatasetSpec},
		},
		{
			name: "duplicate conflict namespaces are deduplicated and sorted",
			cc: buildSingletonCC(k8s.NamespacedMode, ptr.To(true), &corev1beta1.ResourceSettings{
				Mode:      corev1beta1.ResourceSettingsModeInclude,
				Resources: []corev1beta1.ResourceFilter{storageFilter},
			}),
			cccs: func() []*corev1beta1.ConfigConnectorContext {
				ccc1 := buildCCC("ns-dup", &corev1beta1.ResourceSettings{
					Mode:      corev1beta1.ResourceSettingsModeExclude,
					Resources: []corev1beta1.ResourceFilter{pubsubFilter},
				})
				ccc2 := buildCCC("ns-dup", &corev1beta1.ResourceSettings{
					Mode:      corev1beta1.ResourceSettingsModeExclude,
					Resources: []corev1beta1.ResourceFilter{storageFilter},
				})
				ccc2.Name = "extra-ccc"
				ccc3 := buildCCC("ns-other", &corev1beta1.ResourceSettings{
					Mode:      corev1beta1.ResourceSettingsModeExclude,
					Resources: []corev1beta1.ResourceFilter{pubsubFilter},
				})
				return []*corev1beta1.ConfigConnectorContext{ccc3, ccc2, ccc1}
			}(),
			wantSkipSubstr:    "ns-dup, ns-other",
			wantSkipNotSubstr: "ns-dup, ns-dup",
			wantActive:        []testCRDSpec{storageBucketSpec, pubsubTopicSpec, bigQueryDatasetSpec},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			objs := make([]client.Object, 0, len(tc.cccs))
			for _, ccc := range tc.cccs {
				objs = append(objs, ccc)
			}
			fc := fake.NewClientBuilder().WithScheme(scheme).WithObjects(objs...).Build()

			filter, err := computeActiveCRDFilter(ctx, fc, tc.cc)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if tc.wantSkipSubstr != "" {
				if !strings.Contains(filter.skipPruningReason, tc.wantSkipSubstr) {
					t.Errorf("expected skipPruningReason containing %q, got %q", tc.wantSkipSubstr, filter.skipPruningReason)
				}
			} else if filter.skipPruningReason != "" {
				t.Errorf("unexpected skipPruningReason: %q", filter.skipPruningReason)
			}
			if tc.wantSkipNotSubstr != "" && strings.Contains(filter.skipPruningReason, tc.wantSkipNotSubstr) {
				t.Errorf("expected skipPruningReason not to contain %q, got %q", tc.wantSkipNotSubstr, filter.skipPruningReason)
			}
			for _, spec := range tc.wantActive {
				if !filter.isActive(spec.Group, spec.Kind) {
					t.Errorf("expected %s/%s to be active, got inactive", spec.Group, spec.Kind)
				}
			}
			for _, spec := range tc.wantInactive {
				if filter.isActive(spec.Group, spec.Kind) {
					t.Errorf("expected %s/%s to be inactive, got active", spec.Group, spec.Kind)
				}
			}
		})
	}
}

// TestConfigConnectorContextResourceSettingsChangedPredicate verifies T3.9.
func TestConfigConnectorContextResourceSettingsChangedPredicate(t *testing.T) {
	t.Parallel()

	pred := configConnectorContextResourceSettingsChangedPredicate()

	rsIncludeAB := &corev1beta1.ResourceSettings{
		Mode: corev1beta1.ResourceSettingsModeInclude,
		Resources: []corev1beta1.ResourceFilter{
			{Group: ptr.To(storageBucketSpec.Group), Kind: ptr.To(storageBucketSpec.Kind)},
			{Group: ptr.To(pubsubTopicSpec.Group), Kind: ptr.To(pubsubTopicSpec.Kind)},
		},
	}
	rsIncludeBADup := &corev1beta1.ResourceSettings{
		Mode: corev1beta1.ResourceSettingsModeInclude,
		Resources: []corev1beta1.ResourceFilter{
			{Group: ptr.To(pubsubTopicSpec.Group), Kind: ptr.To(pubsubTopicSpec.Kind)},
			{Group: ptr.To(storageBucketSpec.Group), Kind: ptr.To(storageBucketSpec.Kind)},
			{Group: ptr.To(pubsubTopicSpec.Group), Kind: ptr.To(pubsubTopicSpec.Kind)},
		},
	}
	rsIncludeCaseDiff := &corev1beta1.ResourceSettings{
		Mode: corev1beta1.ResourceSettingsModeInclude,
		Resources: []corev1beta1.ResourceFilter{
			{Group: ptr.To(storageBucketSpec.Group), Kind: ptr.To("storagebucket")},
			{Group: ptr.To(pubsubTopicSpec.Group), Kind: ptr.To(pubsubTopicSpec.Kind)},
		},
	}
	rsExcludeAB := &corev1beta1.ResourceSettings{
		Mode:      corev1beta1.ResourceSettingsModeExclude,
		Resources: rsIncludeAB.Resources,
	}

	// Create events
	if pred.Create(event.CreateEvent{Object: buildCCC("ns-a", nil)}) {
		t.Error("expected Create without ResourceSettings to return false")
	}
	if !pred.Create(event.CreateEvent{Object: buildCCC("ns-a", rsIncludeAB)}) {
		t.Error("expected Create with ResourceSettings to return true")
	}

	// Delete events
	if pred.Delete(event.DeleteEvent{Object: buildCCC("ns-a", nil)}) {
		t.Error("expected Delete without ResourceSettings to return false")
	}
	if !pred.Delete(event.DeleteEvent{Object: buildCCC("ns-a", rsIncludeAB)}) {
		t.Error("expected Delete with ResourceSettings to return true")
	}

	// Generic event
	if pred.Generic(event.GenericEvent{Object: buildCCC("ns-a", rsIncludeAB)}) {
		t.Error("expected Generic to return false")
	}

	// Update events: status, ResourceVersion, and MaxConcurrentReconcilesOverrides only
	oldCCC := buildCCC("ns-a", rsIncludeAB)
	newSame := oldCCC.DeepCopy()
	newSame.ResourceVersion = "999"
	newSame.Status.Healthy = true
	newSame.Spec.Experiments.MaxConcurrentReconcilesOverrides = map[string]int{"StorageBucket.storage.cnrm.cloud.google.com": 10}
	if pred.Update(event.UpdateEvent{ObjectOld: oldCCC, ObjectNew: newSame}) {
		t.Error("expected status/RV/concurrency-only update to return false")
	}

	// Update events: reordered duplicates
	newReordered := buildCCC("ns-a", rsIncludeBADup)
	if pred.Update(event.UpdateEvent{ObjectOld: oldCCC, ObjectNew: newReordered}) {
		t.Error("expected reordered/duplicate ResourceSettings update to return false")
	}

	// Update events: case-sensitive change
	newCaseDiff := buildCCC("ns-a", rsIncludeCaseDiff)
	if !pred.Update(event.UpdateEvent{ObjectOld: oldCCC, ObjectNew: newCaseDiff}) {
		t.Error("expected case difference in ResourceSettings to return true")
	}

	// Update events: mode change
	newModeChange := buildCCC("ns-a", rsExcludeAB)
	if !pred.Update(event.UpdateEvent{ObjectOld: oldCCC, ObjectNew: newModeChange}) {
		t.Error("expected mode change in ResourceSettings to return true")
	}

	// Update events: nil <-> non-nil
	if !pred.Update(event.UpdateEvent{ObjectOld: buildCCC("ns-a", nil), ObjectNew: oldCCC}) {
		t.Error("expected nil -> non-nil ResourceSettings update to return true")
	}
	if !pred.Update(event.UpdateEvent{ObjectOld: oldCCC, ObjectNew: buildCCC("ns-a", nil)}) {
		t.Error("expected non-nil -> nil ResourceSettings update to return true")
	}

	// Verify enqueueConfigConnector always enqueues singleton ConfigConnector.
	r := &Reconciler{}
	reqs := r.enqueueConfigConnector(context.Background(), oldCCC)
	if len(reqs) != 1 || reqs[0].NamespacedName != controllers.ValidConfigConnectorNamespacedName {
		t.Errorf("unexpected enqueue requests: %+v", reqs)
	}
}

// ---------------------------------------------------------------------------
// Category 1 (T1.1, T1.2) & Category 2 (T2.1, T2.2, T2.3, T2.4): Envtest Full Reconcile
// ---------------------------------------------------------------------------
//
// Note: envtest tests that call newReconciler/addWithOptions/(*declarative.Reconciler).Init
// intentionally run sequentially (not in parallel) because kubebuilder-declarative-pattern's
// (*declarative.Reconciler).InitWithName writes package-global globalObjectTracker.mgr
// without synchronization, which triggers Go's -race detector under concurrent Init calls.
// Running these envtest tests sequentially also ensures they complete before the parallel
// phase runs TestConfigConnectorE2E.

func TestCRDPruningDefaultOff(t *testing.T) {
	envCtx, mgr := startEnvTest(t)
	c := mgr.GetClient()

	cases := []struct {
		name      string
		uninstall *bool
		rs        *corev1beta1.ResourceSettings
	}{
		{
			name:      "T1.1 nil flag with exclude mode preserves manifest and installed CRDs",
			uninstall: nil,
			rs: &corev1beta1.ResourceSettings{
				Mode: corev1beta1.ResourceSettingsModeExclude,
				Resources: []corev1beta1.ResourceFilter{
					{Group: ptr.To(pubsubTopicSpec.Group), Kind: ptr.To(pubsubTopicSpec.Kind)},
				},
			},
		},
		{
			name:      "T1.2 false flag with include mode preserves manifest and installed CRDs",
			uninstall: ptr.To(false),
			rs: &corev1beta1.ResourceSettings{
				Mode: corev1beta1.ResourceSettingsModeInclude,
				Resources: []corev1beta1.ResourceFilter{
					{Group: ptr.To(storageBucketSpec.Group), Kind: ptr.To(storageBucketSpec.Kind)},
				},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(envCtx)
			defer cancel()
			resetEnvTestCluster(ctx, t, c, allTestCRDSpecs...)

			crds := []*apiextensionsv1.CustomResourceDefinition{
				makeKCCCRD(storageBucketSpec),
				makeKCCCRD(pubsubTopicSpec),
				makeKCCCRD(bigQueryDatasetSpec),
			}
			// Pre-install an empty PubSubTopic CRD before reconciling.
			createCRDAndWait(ctx, t, c, makeKCCCRD(pubsubTopicSpec))

			repoPath := createTempChannelRepo(t, crds...)
			r, err := newReconciler(mgr, &ReconcilerOptions{RepoPath: repoPath})
			if err != nil {
				t.Fatalf("newReconciler failed: %v", err)
			}
			mockRecorder := testmocks.NewMockEventRecorder(t, mgr.GetScheme())
			r.recorder = mockRecorder

			// Verify ObjectTransform preserves all CRDs in manifest.
			m := buildCRDManifest(ctx, t, crds...)
			cc := buildSingletonCC(k8s.ClusterMode, tc.uninstall, tc.rs)
			if err := r.filterCRDsForResourceSettings()(ctx, cc, m); err != nil {
				t.Fatalf("filterCRDsForResourceSettings failed: %v", err)
			}
			gotNames := manifestCRDNames(m)
			for _, crd := range crds {
				if !gotNames[crd.Name] {
					t.Errorf("expected CRD %s to remain in manifest when uninstallUnusedCRDs is off", crd.Name)
				}
			}

			// Run full Reconcile against envtest.
			if err := c.Create(ctx, cc); err != nil {
				t.Fatalf("failed creating ConfigConnector: %v", err)
			}
			if _, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: controllers.ValidConfigConnectorNamespacedName}); err != nil {
				t.Fatalf("Reconcile failed: %v", err)
			}

			for _, crd := range crds {
				assertCRDExists(ctx, t, c, crd.Name)
			}
			mockRecorder.AssertNoEventWithReason("ConfigConnector", controllers.ValidConfigConnectorNamespacedName, k8s.CRDPruned)
			mockRecorder.AssertNoEventWithReason("ConfigConnector", controllers.ValidConfigConnectorNamespacedName, k8s.CRDPruningSkipped)
		})
	}
}

func TestCRDPruningClusterModeIncludeAndExclude(t *testing.T) {
	envCtx, mgr := startEnvTest(t)
	c := mgr.GetClient()

	allSpecs := []testCRDSpec{
		storageBucketSpec,
		storageNotificationSpec,
		pubsubTopicSpec,
		pubsubSubscriptionSpec,
		bigQueryDatasetSpec,
	}

	cases := []struct {
		name          string
		rs            *corev1beta1.ResourceSettings
		preInstall    []testCRDSpec
		createCRFor   *testCRDSpec
		wantInstalled []testCRDSpec
		wantAbsent    []testCRDSpec
		wantPruned    []testCRDSpec
		wantSkipped   []testCRDSpec
	}{
		{
			name: "T2.1 explicit exclude mode with group+kind and group-only",
			rs: &corev1beta1.ResourceSettings{
				Mode: corev1beta1.ResourceSettingsModeExclude,
				Resources: []corev1beta1.ResourceFilter{
					{Group: ptr.To(storageBucketSpec.Group), Kind: ptr.To(storageBucketSpec.Kind)},
					{Group: ptr.To(pubsubTopicSpec.Group)},
				},
			},
			preInstall:    []testCRDSpec{storageBucketSpec, pubsubTopicSpec, pubsubSubscriptionSpec},
			wantInstalled: []testCRDSpec{storageNotificationSpec, bigQueryDatasetSpec},
			wantAbsent:    []testCRDSpec{storageBucketSpec, pubsubTopicSpec, pubsubSubscriptionSpec},
			wantPruned:    []testCRDSpec{storageBucketSpec, pubsubTopicSpec, pubsubSubscriptionSpec},
		},
		{
			name: "T2.2 defaulted empty mode behaves as exclude",
			rs: &corev1beta1.ResourceSettings{
				Mode: "",
				Resources: []corev1beta1.ResourceFilter{
					{Group: ptr.To(pubsubTopicSpec.Group), Kind: ptr.To(pubsubTopicSpec.Kind)},
				},
			},
			preInstall:    []testCRDSpec{pubsubTopicSpec},
			wantInstalled: []testCRDSpec{storageBucketSpec, storageNotificationSpec, pubsubSubscriptionSpec, bigQueryDatasetSpec},
			wantAbsent:    []testCRDSpec{pubsubTopicSpec},
			wantPruned:    []testCRDSpec{pubsubTopicSpec},
		},
		{
			name: "T2.3 include mode with group+kind and group-only",
			rs: &corev1beta1.ResourceSettings{
				Mode: corev1beta1.ResourceSettingsModeInclude,
				Resources: []corev1beta1.ResourceFilter{
					{Group: ptr.To(storageBucketSpec.Group), Kind: ptr.To(storageBucketSpec.Kind)},
					{Group: ptr.To(bigQueryDatasetSpec.Group)},
				},
			},
			preInstall:    []testCRDSpec{storageNotificationSpec, pubsubTopicSpec, pubsubSubscriptionSpec},
			wantInstalled: []testCRDSpec{storageBucketSpec, bigQueryDatasetSpec},
			wantAbsent:    []testCRDSpec{storageNotificationSpec, pubsubTopicSpec, pubsubSubscriptionSpec},
			wantPruned:    []testCRDSpec{storageNotificationSpec, pubsubTopicSpec, pubsubSubscriptionSpec},
		},
		{
			name: "T2.4 include mode with empty resources prunes empty KCC CRDs and preserves non-empty and core CRDs",
			rs: &corev1beta1.ResourceSettings{
				Mode:      corev1beta1.ResourceSettingsModeInclude,
				Resources: []corev1beta1.ResourceFilter{},
			},
			preInstall:    []testCRDSpec{storageBucketSpec, pubsubTopicSpec},
			createCRFor:   &storageBucketSpec,
			wantInstalled: []testCRDSpec{storageBucketSpec},
			wantAbsent:    []testCRDSpec{storageNotificationSpec, pubsubTopicSpec, pubsubSubscriptionSpec, bigQueryDatasetSpec},
			wantPruned:    []testCRDSpec{pubsubTopicSpec},
			wantSkipped:   []testCRDSpec{storageBucketSpec},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(envCtx)
			defer cancel()
			resetEnvTestCluster(ctx, t, c, allTestCRDSpecs...)

			var crds []*apiextensionsv1.CustomResourceDefinition
			for _, spec := range allSpecs {
				crds = append(crds, makeKCCCRD(spec))
			}
			for _, spec := range tc.preInstall {
				createCRDAndWait(ctx, t, c, makeKCCCRD(spec))
			}
			if tc.createCRFor != nil {
				createUnstructuredCR(ctx, t, c, *tc.createCRFor, "default", "sample-cr", nil)
			}

			repoPath := createTempChannelRepo(t, crds...)
			r, err := newReconciler(mgr, &ReconcilerOptions{RepoPath: repoPath})
			if err != nil {
				t.Fatalf("newReconciler failed: %v", err)
			}
			mockRecorder := testmocks.NewMockEventRecorder(t, mgr.GetScheme())
			r.recorder = mockRecorder

			cc := buildSingletonCC(k8s.ClusterMode, ptr.To(true), tc.rs)
			if err := c.Create(ctx, cc); err != nil {
				t.Fatalf("failed creating ConfigConnector: %v", err)
			}
			if _, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: controllers.ValidConfigConnectorNamespacedName}); err != nil {
				t.Fatalf("Reconcile failed: %v", err)
			}

			for _, spec := range tc.wantInstalled {
				assertCRDExists(ctx, t, c, spec.Name)
			}
			for _, spec := range tc.wantAbsent {
				assertCRDDeleted(ctx, t, c, spec.Name)
			}
			// Operator core CRDs must always remain installed.
			assertCRDExists(ctx, t, c, "configconnectors.core.cnrm.cloud.google.com")
			assertCRDExists(ctx, t, c, "configconnectorcontexts.core.cnrm.cloud.google.com")

			for _, spec := range tc.wantPruned {
				mockRecorder.AssertEventRecordedContaining("ConfigConnector", controllers.ValidConfigConnectorNamespacedName, corev1.EventTypeNormal, k8s.CRDPruned, spec.Name, spec.Kind)
			}
			for _, spec := range tc.wantSkipped {
				mockRecorder.AssertEventRecordedContaining("ConfigConnector", controllers.ValidConfigConnectorNamespacedName, corev1.EventTypeWarning, k8s.CRDPruningSkipped, spec.Name, spec.Kind)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// Category 3 (T3.1 - T3.8): Namespaced Mode Global + CCC Union & Cluster Mode Stale CCC
// ---------------------------------------------------------------------------

func TestCRDPruningNamespacedModeAndCCCUnion(t *testing.T) {
	envCtx, mgr := startEnvTest(t)
	c := mgr.GetClient()

	baseCRDs := func() []*apiextensionsv1.CustomResourceDefinition {
		return []*apiextensionsv1.CustomResourceDefinition{
			makeKCCCRD(storageBucketSpec),
			makeKCCCRD(pubsubTopicSpec),
			makeKCCCRD(bigQueryDatasetSpec),
		}
	}

	t.Run("T3.1 include union across CC and CCCs", func(t *testing.T) {
		ctx, cancel := context.WithCancel(envCtx)
		defer cancel()
		resetEnvTestCluster(ctx, t, c, allTestCRDSpecs...)

		testcontroller.EnsureNamespaceExists(c, "ns-a")
		testcontroller.EnsureNamespaceExists(c, "ns-b")
		createCRDAndWait(ctx, t, c, makeKCCCRD(bigQueryDatasetSpec))

		cccA := buildCCC("ns-a", &corev1beta1.ResourceSettings{
			Mode: corev1beta1.ResourceSettingsModeInclude,
			Resources: []corev1beta1.ResourceFilter{
				{Group: ptr.To(pubsubTopicSpec.Group), Kind: ptr.To(pubsubTopicSpec.Kind)},
			},
		})
		cccB := buildCCC("ns-b", nil)
		if err := c.Create(ctx, cccA); err != nil {
			t.Fatalf("failed creating cccA: %v", err)
		}
		if err := c.Create(ctx, cccB); err != nil {
			t.Fatalf("failed creating cccB: %v", err)
		}

		repoPath := createTempChannelRepo(t, baseCRDs()...)
		r, err := newReconciler(mgr, &ReconcilerOptions{RepoPath: repoPath})
		if err != nil {
			t.Fatalf("newReconciler failed: %v", err)
		}
		mockRecorder := testmocks.NewMockEventRecorder(t, mgr.GetScheme())
		r.recorder = mockRecorder

		cc := buildSingletonCC(k8s.NamespacedMode, ptr.To(true), &corev1beta1.ResourceSettings{
			Mode: corev1beta1.ResourceSettingsModeInclude,
			Resources: []corev1beta1.ResourceFilter{
				{Group: ptr.To(storageBucketSpec.Group), Kind: ptr.To(storageBucketSpec.Kind)},
			},
		})
		if err := c.Create(ctx, cc); err != nil {
			t.Fatalf("failed creating CC: %v", err)
		}
		if _, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: controllers.ValidConfigConnectorNamespacedName}); err != nil {
			t.Fatalf("Reconcile failed: %v", err)
		}

		assertCRDExists(ctx, t, c, storageBucketSpec.Name)
		assertCRDExists(ctx, t, c, pubsubTopicSpec.Name)
		assertCRDDeleted(ctx, t, c, bigQueryDatasetSpec.Name)
		mockRecorder.AssertEventRecordedContaining("ConfigConnector", controllers.ValidConfigConnectorNamespacedName, corev1.EventTypeNormal, k8s.CRDPruned, bigQueryDatasetSpec.Name)
	})

	t.Run("T3.2 exclude CC with nil CCC inherits global exclude", func(t *testing.T) {
		ctx, cancel := context.WithCancel(envCtx)
		defer cancel()
		resetEnvTestCluster(ctx, t, c, allTestCRDSpecs...)

		testcontroller.EnsureNamespaceExists(c, "ns-a")
		createCRDAndWait(ctx, t, c, makeKCCCRD(pubsubTopicSpec))
		if err := c.Create(ctx, buildCCC("ns-a", nil)); err != nil {
			t.Fatalf("failed creating CCC: %v", err)
		}

		repoPath := createTempChannelRepo(t, baseCRDs()...)
		r, err := newReconciler(mgr, &ReconcilerOptions{RepoPath: repoPath})
		if err != nil {
			t.Fatalf("newReconciler failed: %v", err)
		}
		cc := buildSingletonCC(k8s.NamespacedMode, ptr.To(true), &corev1beta1.ResourceSettings{
			Mode: corev1beta1.ResourceSettingsModeExclude,
			Resources: []corev1beta1.ResourceFilter{
				{Group: ptr.To(pubsubTopicSpec.Group), Kind: ptr.To(pubsubTopicSpec.Kind)},
			},
		})
		if err := c.Create(ctx, cc); err != nil {
			t.Fatalf("failed creating CC: %v", err)
		}
		if _, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: controllers.ValidConfigConnectorNamespacedName}); err != nil {
			t.Fatalf("Reconcile failed: %v", err)
		}

		assertCRDDeleted(ctx, t, c, pubsubTopicSpec.Name)
		assertCRDExists(ctx, t, c, storageBucketSpec.Name)
		assertCRDExists(ctx, t, c, bigQueryDatasetSpec.Name)
	})

	t.Run("T3.3 exclude CC plus local exclude CCC only prunes global CC exclusion", func(t *testing.T) {
		ctx, cancel := context.WithCancel(envCtx)
		defer cancel()
		resetEnvTestCluster(ctx, t, c, allTestCRDSpecs...)

		testcontroller.EnsureNamespaceExists(c, "ns-a")
		createCRDAndWait(ctx, t, c, makeKCCCRD(pubsubTopicSpec))
		createCRDAndWait(ctx, t, c, makeKCCCRD(storageBucketSpec))

		cccA := buildCCC("ns-a", &corev1beta1.ResourceSettings{
			Mode: corev1beta1.ResourceSettingsModeExclude,
			Resources: []corev1beta1.ResourceFilter{
				{Group: ptr.To(storageBucketSpec.Group), Kind: ptr.To(storageBucketSpec.Kind)},
			},
		})
		if err := c.Create(ctx, cccA); err != nil {
			t.Fatalf("failed creating CCC: %v", err)
		}

		repoPath := createTempChannelRepo(t, baseCRDs()...)
		r, err := newReconciler(mgr, &ReconcilerOptions{RepoPath: repoPath})
		if err != nil {
			t.Fatalf("newReconciler failed: %v", err)
		}
		cc := buildSingletonCC(k8s.NamespacedMode, ptr.To(true), &corev1beta1.ResourceSettings{
			Mode: corev1beta1.ResourceSettingsModeExclude,
			Resources: []corev1beta1.ResourceFilter{
				{Group: ptr.To(pubsubTopicSpec.Group), Kind: ptr.To(pubsubTopicSpec.Kind)},
			},
		})
		if err := c.Create(ctx, cc); err != nil {
			t.Fatalf("failed creating CC: %v", err)
		}
		if _, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: controllers.ValidConfigConnectorNamespacedName}); err != nil {
			t.Fatalf("Reconcile failed: %v", err)
		}

		assertCRDDeleted(ctx, t, c, pubsubTopicSpec.Name)
		assertCRDExists(ctx, t, c, storageBucketSpec.Name)
		assertCRDExists(ctx, t, c, bigQueryDatasetSpec.Name)
	})

	t.Run("T3.4 nil CC ResourceSettings with CCC include preserves all CRDs", func(t *testing.T) {
		ctx, cancel := context.WithCancel(envCtx)
		defer cancel()
		resetEnvTestCluster(ctx, t, c, allTestCRDSpecs...)

		testcontroller.EnsureNamespaceExists(c, "ns-a")
		createCRDAndWait(ctx, t, c, makeKCCCRD(pubsubTopicSpec))
		cccA := buildCCC("ns-a", &corev1beta1.ResourceSettings{
			Mode: corev1beta1.ResourceSettingsModeInclude,
			Resources: []corev1beta1.ResourceFilter{
				{Group: ptr.To(storageBucketSpec.Group), Kind: ptr.To(storageBucketSpec.Kind)},
			},
		})
		if err := c.Create(ctx, cccA); err != nil {
			t.Fatalf("failed creating CCC: %v", err)
		}

		repoPath := createTempChannelRepo(t, baseCRDs()...)
		r, err := newReconciler(mgr, &ReconcilerOptions{RepoPath: repoPath})
		if err != nil {
			t.Fatalf("newReconciler failed: %v", err)
		}
		cc := buildSingletonCC(k8s.NamespacedMode, ptr.To(true), nil)
		if err := c.Create(ctx, cc); err != nil {
			t.Fatalf("failed creating CC: %v", err)
		}
		if _, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: controllers.ValidConfigConnectorNamespacedName}); err != nil {
			t.Fatalf("Reconcile failed: %v", err)
		}

		assertCRDExists(ctx, t, c, storageBucketSpec.Name)
		assertCRDExists(ctx, t, c, pubsubTopicSpec.Name)
		assertCRDExists(ctx, t, c, bigQueryDatasetSpec.Name)
	})

	t.Run("T3.5 mode conflict CC exclude + CCC include fails closed", func(t *testing.T) {
		ctx, cancel := context.WithCancel(envCtx)
		defer cancel()
		resetEnvTestCluster(ctx, t, c, allTestCRDSpecs...)

		testcontroller.EnsureNamespaceExists(c, "ns-a")
		createCRDAndWait(ctx, t, c, makeKCCCRD(pubsubTopicSpec))
		cccA := buildCCC("ns-a", &corev1beta1.ResourceSettings{
			Mode: corev1beta1.ResourceSettingsModeInclude,
			Resources: []corev1beta1.ResourceFilter{
				{Group: ptr.To(pubsubTopicSpec.Group), Kind: ptr.To(pubsubTopicSpec.Kind)},
			},
		})
		if err := c.Create(ctx, cccA); err != nil {
			t.Fatalf("failed creating CCC: %v", err)
		}

		repoPath := createTempChannelRepo(t, baseCRDs()...)
		r, err := newReconciler(mgr, &ReconcilerOptions{RepoPath: repoPath})
		if err != nil {
			t.Fatalf("newReconciler failed: %v", err)
		}
		mockRecorder := testmocks.NewMockEventRecorder(t, mgr.GetScheme())
		r.recorder = mockRecorder

		cc := buildSingletonCC(k8s.NamespacedMode, ptr.To(true), &corev1beta1.ResourceSettings{
			Mode: corev1beta1.ResourceSettingsModeExclude,
			Resources: []corev1beta1.ResourceFilter{
				{Group: ptr.To(pubsubTopicSpec.Group), Kind: ptr.To(pubsubTopicSpec.Kind)},
			},
		})
		if err := c.Create(ctx, cc); err != nil {
			t.Fatalf("failed creating CC: %v", err)
		}
		if _, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: controllers.ValidConfigConnectorNamespacedName}); err != nil {
			t.Fatalf("Reconcile failed: %v", err)
		}

		assertCRDExists(ctx, t, c, storageBucketSpec.Name)
		assertCRDExists(ctx, t, c, pubsubTopicSpec.Name)
		assertCRDExists(ctx, t, c, bigQueryDatasetSpec.Name)
		mockRecorder.AssertEventRecordedContaining("ConfigConnector", controllers.ValidConfigConnectorNamespacedName, corev1.EventTypeWarning, k8s.CRDPruningSkipped, "ns-a", "conflict")
		mockRecorder.AssertNoEventWithReason("ConfigConnector", controllers.ValidConfigConnectorNamespacedName, k8s.CRDPruned)
	})

	t.Run("T3.6 mode conflict CC include + CCC exclude fails closed", func(t *testing.T) {
		ctx, cancel := context.WithCancel(envCtx)
		defer cancel()
		resetEnvTestCluster(ctx, t, c, allTestCRDSpecs...)

		testcontroller.EnsureNamespaceExists(c, "ns-a")
		createCRDAndWait(ctx, t, c, makeKCCCRD(pubsubTopicSpec))
		cccA := buildCCC("ns-a", &corev1beta1.ResourceSettings{
			Mode: corev1beta1.ResourceSettingsModeExclude,
			Resources: []corev1beta1.ResourceFilter{
				{Group: ptr.To(pubsubTopicSpec.Group), Kind: ptr.To(pubsubTopicSpec.Kind)},
			},
		})
		if err := c.Create(ctx, cccA); err != nil {
			t.Fatalf("failed creating CCC: %v", err)
		}

		repoPath := createTempChannelRepo(t, baseCRDs()...)
		r, err := newReconciler(mgr, &ReconcilerOptions{RepoPath: repoPath})
		if err != nil {
			t.Fatalf("newReconciler failed: %v", err)
		}
		mockRecorder := testmocks.NewMockEventRecorder(t, mgr.GetScheme())
		r.recorder = mockRecorder

		cc := buildSingletonCC(k8s.NamespacedMode, ptr.To(true), &corev1beta1.ResourceSettings{
			Mode: corev1beta1.ResourceSettingsModeInclude,
			Resources: []corev1beta1.ResourceFilter{
				{Group: ptr.To(storageBucketSpec.Group), Kind: ptr.To(storageBucketSpec.Kind)},
			},
		})
		if err := c.Create(ctx, cc); err != nil {
			t.Fatalf("failed creating CC: %v", err)
		}
		if _, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: controllers.ValidConfigConnectorNamespacedName}); err != nil {
			t.Fatalf("Reconcile failed: %v", err)
		}

		assertCRDExists(ctx, t, c, storageBucketSpec.Name)
		assertCRDExists(ctx, t, c, pubsubTopicSpec.Name)
		assertCRDExists(ctx, t, c, bigQueryDatasetSpec.Name)
		mockRecorder.AssertEventRecordedContaining("ConfigConnector", controllers.ValidConfigConnectorNamespacedName, corev1.EventTypeWarning, k8s.CRDPruningSkipped, "ns-a", "conflict")
		mockRecorder.AssertNoEventWithReason("ConfigConnector", controllers.ValidConfigConnectorNamespacedName, k8s.CRDPruned)
	})

	t.Run("T3.7 terminating CCC remains in active union until deletion finishes", func(t *testing.T) {
		ctx, cancel := context.WithCancel(envCtx)
		defer cancel()
		resetEnvTestCluster(ctx, t, c, allTestCRDSpecs...)

		testcontroller.EnsureNamespaceExists(c, "ns-a")
		createCRDAndWait(ctx, t, c, makeKCCCRD(pubsubTopicSpec))
		createCRDAndWait(ctx, t, c, makeKCCCRD(bigQueryDatasetSpec))

		cccA := buildCCC("ns-a", &corev1beta1.ResourceSettings{
			Mode: corev1beta1.ResourceSettingsModeInclude,
			Resources: []corev1beta1.ResourceFilter{
				{Group: ptr.To(pubsubTopicSpec.Group), Kind: ptr.To(pubsubTopicSpec.Kind)},
			},
		})
		cccA.Finalizers = []string{"test.example.com/hold"}
		if err := c.Create(ctx, cccA); err != nil {
			t.Fatalf("failed creating CCC: %v", err)
		}
		// Mark CCC as terminating while held by finalizer.
		if err := c.Delete(ctx, cccA); err != nil {
			t.Fatalf("failed deleting CCC: %v", err)
		}

		repoPath := createTempChannelRepo(t, baseCRDs()...)
		r, err := newReconciler(mgr, &ReconcilerOptions{RepoPath: repoPath})
		if err != nil {
			t.Fatalf("newReconciler failed: %v", err)
		}
		cc := buildSingletonCC(k8s.NamespacedMode, ptr.To(true), &corev1beta1.ResourceSettings{
			Mode: corev1beta1.ResourceSettingsModeInclude,
			Resources: []corev1beta1.ResourceFilter{
				{Group: ptr.To(storageBucketSpec.Group), Kind: ptr.To(storageBucketSpec.Kind)},
			},
		})
		if err := c.Create(ctx, cc); err != nil {
			t.Fatalf("failed creating CC: %v", err)
		}
		if _, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: controllers.ValidConfigConnectorNamespacedName}); err != nil {
			t.Fatalf("Reconcile failed: %v", err)
		}

		// PubSubTopic MUST still exist because terminating CCC still includes it.
		assertCRDExists(ctx, t, c, storageBucketSpec.Name)
		assertCRDExists(ctx, t, c, pubsubTopicSpec.Name)
		assertCRDDeleted(ctx, t, c, bigQueryDatasetSpec.Name)

		// Now remove the finalizer so CCC disappears, then re-reconcile -> PubSubTopic is pruned.
		var latestCCC corev1beta1.ConfigConnectorContext
		if err := c.Get(ctx, types.NamespacedName{Namespace: "ns-a", Name: cccA.Name}, &latestCCC); err != nil {
			t.Fatalf("failed getting terminating CCC: %v", err)
		}
		latestCCC.Finalizers = nil
		if err := c.Update(ctx, &latestCCC); err != nil {
			t.Fatalf("failed removing finalizer from CCC: %v", err)
		}
		if _, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: controllers.ValidConfigConnectorNamespacedName}); err != nil {
			t.Fatalf("second Reconcile failed: %v", err)
		}
		assertCRDDeleted(ctx, t, c, pubsubTopicSpec.Name)
	})

	t.Run("T3.8 cluster mode ignores stale CCCs", func(t *testing.T) {
		ctx, cancel := context.WithCancel(envCtx)
		defer cancel()
		resetEnvTestCluster(ctx, t, c, allTestCRDSpecs...)

		testcontroller.EnsureNamespaceExists(c, "ns-stale")
		createCRDAndWait(ctx, t, c, makeKCCCRD(pubsubTopicSpec))
		// Create a stale CCC with conflicting mode that would block pruning in namespaced mode.
		staleCCC := buildCCC("ns-stale", &corev1beta1.ResourceSettings{
			Mode: corev1beta1.ResourceSettingsModeInclude,
			Resources: []corev1beta1.ResourceFilter{
				{Group: ptr.To(pubsubTopicSpec.Group), Kind: ptr.To(pubsubTopicSpec.Kind)},
			},
		})
		if err := c.Create(ctx, staleCCC); err != nil {
			t.Fatalf("failed creating stale CCC: %v", err)
		}

		repoPath := createTempChannelRepo(t, baseCRDs()...)
		r, err := newReconciler(mgr, &ReconcilerOptions{RepoPath: repoPath})
		if err != nil {
			t.Fatalf("newReconciler failed: %v", err)
		}
		cc := buildSingletonCC(k8s.ClusterMode, ptr.To(true), &corev1beta1.ResourceSettings{
			Mode: corev1beta1.ResourceSettingsModeExclude,
			Resources: []corev1beta1.ResourceFilter{
				{Group: ptr.To(pubsubTopicSpec.Group), Kind: ptr.To(pubsubTopicSpec.Kind)},
			},
		})
		if err := c.Create(ctx, cc); err != nil {
			t.Fatalf("failed creating CC: %v", err)
		}
		if _, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: controllers.ValidConfigConnectorNamespacedName}); err != nil {
			t.Fatalf("Reconcile failed: %v", err)
		}

		assertCRDDeleted(ctx, t, c, pubsubTopicSpec.Name)
		assertCRDExists(ctx, t, c, storageBucketSpec.Name)
		assertCRDExists(ctx, t, c, bigQueryDatasetSpec.Name)
	})
}

// ---------------------------------------------------------------------------
// Category 4 (T4.1 - T4.4): Real Envtest + Real metadataClient Non-Empty CR Refusal
// ---------------------------------------------------------------------------

func TestCRDPruningPreflightNonEmptyCRRefusal(t *testing.T) {
	envCtx, mgr := startEnvTest(t)
	c := mgr.GetClient()

	t.Run("T4.1 active CR in default namespace prevents pruning and stays healthy", func(t *testing.T) {
		ctx, cancel := context.WithCancel(envCtx)
		defer cancel()
		resetEnvTestCluster(ctx, t, c, allTestCRDSpecs...)

		createCRDAndWait(ctx, t, c, makeKCCCRD(pubsubTopicSpec))
		createUnstructuredCR(ctx, t, c, pubsubTopicSpec, "default", "topic-default", nil)

		repoPath := createTempChannelRepo(t, makeKCCCRD(storageBucketSpec), makeKCCCRD(pubsubTopicSpec))
		r, err := newReconciler(mgr, &ReconcilerOptions{RepoPath: repoPath})
		if err != nil {
			t.Fatalf("newReconciler failed: %v", err)
		}
		mockRecorder := testmocks.NewMockEventRecorder(t, mgr.GetScheme())
		r.recorder = mockRecorder

		cc := buildSingletonCC(k8s.ClusterMode, ptr.To(true), &corev1beta1.ResourceSettings{
			Mode: corev1beta1.ResourceSettingsModeExclude,
			Resources: []corev1beta1.ResourceFilter{
				{Group: ptr.To(pubsubTopicSpec.Group), Kind: ptr.To(pubsubTopicSpec.Kind)},
			},
		})
		if err := c.Create(ctx, cc); err != nil {
			t.Fatalf("failed creating CC: %v", err)
		}
		if _, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: controllers.ValidConfigConnectorNamespacedName}); err != nil {
			t.Fatalf("expected healthy reconcile when CRD pruning is skipped, got err: %v", err)
		}

		assertCRDExists(ctx, t, c, pubsubTopicSpec.Name)
		mockRecorder.AssertEventRecordedContaining("ConfigConnector", controllers.ValidConfigConnectorNamespacedName, corev1.EventTypeWarning, k8s.CRDPruningSkipped, pubsubTopicSpec.Name, pubsubTopicSpec.Kind, "active custom resource instances")

		var latestCC corev1beta1.ConfigConnector
		if err := c.Get(ctx, controllers.ValidConfigConnectorNamespacedName, &latestCC); err != nil {
			t.Fatalf("failed getting CC: %v", err)
		}
		if !latestCC.Status.Healthy {
			t.Errorf("expected ConfigConnector status.Healthy=true, got false (errors=%v)", latestCC.Status.Errors)
		}
	})

	t.Run("T4.2 active CR in non-default namespace team-a prevents pruning", func(t *testing.T) {
		ctx, cancel := context.WithCancel(envCtx)
		defer cancel()
		resetEnvTestCluster(ctx, t, c, allTestCRDSpecs...)

		testcontroller.EnsureNamespaceExists(c, "team-a")
		createCRDAndWait(ctx, t, c, makeKCCCRD(pubsubTopicSpec))
		createUnstructuredCR(ctx, t, c, pubsubTopicSpec, "team-a", "topic-team-a", nil)

		repoPath := createTempChannelRepo(t, makeKCCCRD(storageBucketSpec), makeKCCCRD(pubsubTopicSpec))
		r, err := newReconciler(mgr, &ReconcilerOptions{RepoPath: repoPath})
		if err != nil {
			t.Fatalf("newReconciler failed: %v", err)
		}
		mockRecorder := testmocks.NewMockEventRecorder(t, mgr.GetScheme())
		r.recorder = mockRecorder

		cc := buildSingletonCC(k8s.ClusterMode, ptr.To(true), &corev1beta1.ResourceSettings{
			Mode: corev1beta1.ResourceSettingsModeExclude,
			Resources: []corev1beta1.ResourceFilter{
				{Group: ptr.To(pubsubTopicSpec.Group), Kind: ptr.To(pubsubTopicSpec.Kind)},
			},
		})
		if err := c.Create(ctx, cc); err != nil {
			t.Fatalf("failed creating CC: %v", err)
		}
		if _, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: controllers.ValidConfigConnectorNamespacedName}); err != nil {
			t.Fatalf("Reconcile failed: %v", err)
		}

		assertCRDExists(ctx, t, c, pubsubTopicSpec.Name)
		mockRecorder.AssertEventRecordedContaining("ConfigConnector", controllers.ValidConfigConnectorNamespacedName, corev1.EventTypeWarning, k8s.CRDPruningSkipped, pubsubTopicSpec.Name, pubsubTopicSpec.Kind)
	})

	t.Run("T4.3 terminating CR with finalizer in team-b prevents pruning", func(t *testing.T) {
		ctx, cancel := context.WithCancel(envCtx)
		defer cancel()
		resetEnvTestCluster(ctx, t, c, allTestCRDSpecs...)

		testcontroller.EnsureNamespaceExists(c, "team-b")
		createCRDAndWait(ctx, t, c, makeKCCCRD(pubsubTopicSpec))
		cr := createUnstructuredCR(ctx, t, c, pubsubTopicSpec, "team-b", "topic-terminating", []string{"test.example.com/finalizer"})
		if err := c.Delete(ctx, cr); err != nil {
			t.Fatalf("failed marking CR as terminating: %v", err)
		}

		repoPath := createTempChannelRepo(t, makeKCCCRD(storageBucketSpec), makeKCCCRD(pubsubTopicSpec))
		r, err := newReconciler(mgr, &ReconcilerOptions{RepoPath: repoPath})
		if err != nil {
			t.Fatalf("newReconciler failed: %v", err)
		}
		mockRecorder := testmocks.NewMockEventRecorder(t, mgr.GetScheme())
		r.recorder = mockRecorder

		cc := buildSingletonCC(k8s.ClusterMode, ptr.To(true), &corev1beta1.ResourceSettings{
			Mode: corev1beta1.ResourceSettingsModeExclude,
			Resources: []corev1beta1.ResourceFilter{
				{Group: ptr.To(pubsubTopicSpec.Group), Kind: ptr.To(pubsubTopicSpec.Kind)},
			},
		})
		if err := c.Create(ctx, cc); err != nil {
			t.Fatalf("failed creating CC: %v", err)
		}
		if _, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: controllers.ValidConfigConnectorNamespacedName}); err != nil {
			t.Fatalf("Reconcile failed: %v", err)
		}

		assertCRDExists(ctx, t, c, pubsubTopicSpec.Name)
		mockRecorder.AssertEventRecordedContaining("ConfigConnector", controllers.ValidConfigConnectorNamespacedName, corev1.EventTypeWarning, k8s.CRDPruningSkipped, pubsubTopicSpec.Name, pubsubTopicSpec.Kind)
	})

	t.Run("T4.4 mixed batch preserves non-empty CRD and prunes empty CRD while remaining healthy", func(t *testing.T) {
		ctx, cancel := context.WithCancel(envCtx)
		defer cancel()
		resetEnvTestCluster(ctx, t, c, allTestCRDSpecs...)

		testcontroller.EnsureNamespaceExists(c, "team-a")
		createCRDAndWait(ctx, t, c, makeKCCCRD(pubsubTopicSpec))
		createCRDAndWait(ctx, t, c, makeKCCCRD(bigQueryDatasetSpec))
		createUnstructuredCR(ctx, t, c, pubsubTopicSpec, "team-a", "active-topic", nil)

		repoPath := createTempChannelRepo(t, makeKCCCRD(storageBucketSpec), makeKCCCRD(pubsubTopicSpec), makeKCCCRD(bigQueryDatasetSpec))
		r, err := newReconciler(mgr, &ReconcilerOptions{RepoPath: repoPath})
		if err != nil {
			t.Fatalf("newReconciler failed: %v", err)
		}
		mockRecorder := testmocks.NewMockEventRecorder(t, mgr.GetScheme())
		r.recorder = mockRecorder

		cc := buildSingletonCC(k8s.ClusterMode, ptr.To(true), &corev1beta1.ResourceSettings{
			Mode: corev1beta1.ResourceSettingsModeInclude,
			Resources: []corev1beta1.ResourceFilter{
				{Group: ptr.To(storageBucketSpec.Group), Kind: ptr.To(storageBucketSpec.Kind)},
			},
		})
		if err := c.Create(ctx, cc); err != nil {
			t.Fatalf("failed creating CC: %v", err)
		}
		if _, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: controllers.ValidConfigConnectorNamespacedName}); err != nil {
			t.Fatalf("Reconcile failed: %v", err)
		}

		assertCRDExists(ctx, t, c, storageBucketSpec.Name)
		assertCRDExists(ctx, t, c, pubsubTopicSpec.Name)
		assertCRDDeleted(ctx, t, c, bigQueryDatasetSpec.Name)
		mockRecorder.AssertEventRecordedContaining("ConfigConnector", controllers.ValidConfigConnectorNamespacedName, corev1.EventTypeWarning, k8s.CRDPruningSkipped, pubsubTopicSpec.Name, pubsubTopicSpec.Kind)
		mockRecorder.AssertEventRecordedContaining("ConfigConnector", controllers.ValidConfigConnectorNamespacedName, corev1.EventTypeNormal, k8s.CRDPruned, bigQueryDatasetSpec.Name, bigQueryDatasetSpec.Kind)

		var latestCC corev1beta1.ConfigConnector
		if err := c.Get(ctx, controllers.ValidConfigConnectorNamespacedName, &latestCC); err != nil {
			t.Fatalf("failed getting CC: %v", err)
		}
		if !latestCC.Status.Healthy {
			t.Errorf("expected ConfigConnector status.Healthy=true, got false (errors=%v)", latestCC.Status.Errors)
		}
	})
}

// ---------------------------------------------------------------------------
// Category 5 (T5.1 - T5.8): Fail-Closed Error Matrix
// ---------------------------------------------------------------------------

type failingListClient struct {
	client.Client
	failOnCCCList bool
	failOnCRDList bool
	listErr       error
	failOnCCGet   bool
	getErr        error
	onCCCList     func(ctx context.Context) error
	onCRDDelete   func(ctx context.Context) error
}

func (f *failingListClient) Get(ctx context.Context, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
	if f.failOnCCGet {
		if _, ok := obj.(*corev1beta1.ConfigConnector); ok {
			return f.getErr
		}
	}
	return f.Client.Get(ctx, key, obj, opts...)
}

func (f *failingListClient) List(ctx context.Context, list client.ObjectList, opts ...client.ListOption) error {
	if _, ok := list.(*corev1beta1.ConfigConnectorContextList); ok {
		if f.onCCCList != nil {
			return f.onCCCList(ctx)
		}
		if f.failOnCCCList {
			return f.listErr
		}
	}
	if f.failOnCRDList {
		if _, ok := list.(*apiextensionsv1.CustomResourceDefinitionList); ok {
			return f.listErr
		}
	}
	return f.Client.List(ctx, list, opts...)
}

func (f *failingListClient) Delete(ctx context.Context, obj client.Object, opts ...client.DeleteOption) error {
	if f.onCRDDelete != nil {
		if _, ok := obj.(*apiextensionsv1.CustomResourceDefinition); ok {
			return f.onCRDDelete(ctx)
		}
	}
	return f.Client.Delete(ctx, obj, opts...)
}

func TestCRDPruningFailClosedErrors(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	scheme := newTestScheme()

	cc := buildSingletonCC(k8s.ClusterMode, ptr.To(true), &corev1beta1.ResourceSettings{
		Mode: corev1beta1.ResourceSettingsModeExclude,
		Resources: []corev1beta1.ResourceFilter{
			{Group: ptr.To(pubsubTopicSpec.Group), Kind: ptr.To(pubsubTopicSpec.Kind)},
		},
	})
	candidate := []crdPruningCandidate{{
		Name:  pubsubTopicSpec.Name,
		Group: pubsubTopicSpec.Group,
		Kind:  pubsubTopicSpec.Kind,
	}}

	errorCases := []struct {
		name          string
		listErr       error
		wantMsgSubstr string
	}{
		{
			name:          "T5.1 403 Forbidden fails closed",
			listErr:       apierrors.NewForbidden(schema.GroupResource{Group: pubsubTopicSpec.Group, Resource: pubsubTopicSpec.Plural}, "", errors.New("rbac denied")),
			wantMsgSubstr: "forbidden",
		},
		{
			name:          "T5.2 404 NotFound on CR list fails closed (not treated as zero instances)",
			listErr:       apierrors.NewNotFound(schema.GroupResource{Group: pubsubTopicSpec.Group, Resource: pubsubTopicSpec.Plural}, ""),
			wantMsgSubstr: "not found",
		},
		{
			name:          "T5.3 500 InternalError fails closed",
			listErr:       apierrors.NewInternalError(errors.New("apiserver timeout")),
			wantMsgSubstr: "apiserver timeout",
		},
	}

	for _, tc := range errorCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			liveCRD := makeKCCCRD(pubsubTopicSpec)
			liveCRD.UID = types.UID("uid-pubsub-topic")
			fc := fake.NewClientBuilder().WithScheme(scheme).WithObjects(liveCRD).Build()

			fakeMeta := metadatafake.NewSimpleMetadataClient(newMetaScheme(t))
			fakeMeta.PrependReactor("list", "*", func(action k8stesting.Action) (bool, runtime.Object, error) {
				return true, nil, tc.listErr
			})

			mockRecorder := testmocks.NewMockEventRecorder(t, scheme)
			r := &Reconciler{
				client:         fc,
				metadataClient: fakeMeta,
				recorder:       mockRecorder,
				log:            logr.Discard(),
			}

			if err := r.pruneExcludedCRDs(ctx, cc, candidate); err != nil {
				t.Fatalf("expected non-fatal pruneExcludedCRDs return, got err: %v", err)
			}
			assertCRDExists(ctx, t, fc, pubsubTopicSpec.Name)
			mockRecorder.AssertEventRecordedContaining("ConfigConnector", controllers.ValidConfigConnectorNamespacedName, corev1.EventTypeWarning, k8s.CRDPruningSkipped, pubsubTopicSpec.Name, pubsubTopicSpec.Kind, tc.wantMsgSubstr)
			mockRecorder.AssertNoEventWithReason("ConfigConnector", controllers.ValidConfigConnectorNamespacedName, k8s.CRDPruned)
		})
	}

	t.Run("T5.4 nil metadataClient fails closed without panic", func(t *testing.T) {
		t.Parallel()
		liveCRD := makeKCCCRD(pubsubTopicSpec)
		fc := fake.NewClientBuilder().WithScheme(scheme).WithObjects(liveCRD).Build()
		mockRecorder := testmocks.NewMockEventRecorder(t, scheme)
		r := &Reconciler{
			client:         fc,
			metadataClient: nil,
			recorder:       mockRecorder,
			log:            logr.Discard(),
		}

		if err := r.pruneExcludedCRDs(ctx, cc, candidate); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		assertCRDExists(ctx, t, fc, pubsubTopicSpec.Name)
		mockRecorder.AssertEventRecordedContaining("ConfigConnector", controllers.ValidConfigConnectorNamespacedName, corev1.EventTypeWarning, k8s.CRDPruningSkipped, pubsubTopicSpec.Name, "metadata client is not initialized")
	})

	t.Run("T5.5 multi-version fallback when storage version is not served detects CR in served v1beta1", func(t *testing.T) {
		t.Parallel()
		liveCRD := makeKCCCRD(pubsubTopicSpec)
		liveCRD.Spec.Versions = []apiextensionsv1.CustomResourceDefinitionVersion{
			{Name: "v1alpha1", Storage: true, Served: false},
			{Name: "v1beta1", Storage: false, Served: true},
		}
		fc := fake.NewClientBuilder().WithScheme(scheme).WithObjects(liveCRD).Build()

		existingCR := &metav1.PartialObjectMetadata{
			TypeMeta: metav1.TypeMeta{
				APIVersion: pubsubTopicSpec.Group + "/v1beta1",
				Kind:       pubsubTopicSpec.Kind,
			},
			ObjectMeta: metav1.ObjectMeta{
				Name:      "legacy-topic",
				Namespace: "team-a",
			},
		}
		gvr := schema.GroupVersionResource{
			Group:    pubsubTopicSpec.Group,
			Version:  "v1beta1",
			Resource: pubsubTopicSpec.Plural,
		}
		fakeMeta := metadatafake.NewSimpleMetadataClient(newMetaScheme(t))
		var queriedVersions []string
		fakeMeta.PrependReactor("list", "*", func(action k8stesting.Action) (bool, runtime.Object, error) {
			queriedVersions = append(queriedVersions, action.GetResource().Version)
			if action.GetResource() == gvr {
				return true, &metav1.List{
					Items: []runtime.RawExtension{{Object: existingCR}},
				}, nil
			}
			return true, &metav1.List{}, nil
		})

		mockRecorder := testmocks.NewMockEventRecorder(t, scheme)
		r := &Reconciler{
			client:         fc,
			metadataClient: fakeMeta,
			recorder:       mockRecorder,
			log:            logr.Discard(),
		}

		if err := r.pruneExcludedCRDs(ctx, cc, candidate); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(queriedVersions) != 1 || queriedVersions[0] != "v1beta1" {
			t.Errorf("expected fallback to query only served version [v1beta1], got %v", queriedVersions)
		}
		assertCRDExists(ctx, t, fc, pubsubTopicSpec.Name)
		mockRecorder.AssertEventRecordedContaining("ConfigConnector", controllers.ValidConfigConnectorNamespacedName, corev1.EventTypeWarning, k8s.CRDPruningSkipped, pubsubTopicSpec.Name, "v1beta1", "active custom resource instances")
	})

	t.Run("T5.5b non-empty Continue or RemainingItemCount fails closed", func(t *testing.T) {
		t.Parallel()
		for _, metaTC := range []struct {
			name     string
			listMeta metav1.ListMeta
		}{
			{
				name:     "RemainingItemCount > 0",
				listMeta: metav1.ListMeta{RemainingItemCount: ptr.To(int64(1))},
			},
			{
				name:     "Continue token non-empty",
				listMeta: metav1.ListMeta{Continue: "next-page-token"},
			},
		} {
			t.Run(metaTC.name, func(t *testing.T) {
				liveCRD := makeKCCCRD(pubsubTopicSpec)
				fc := fake.NewClientBuilder().WithScheme(scheme).WithObjects(liveCRD).Build()
				fakeMeta := metadatafake.NewSimpleMetadataClient(newMetaScheme(t))
				fakeMeta.PrependReactor("list", "*", func(action k8stesting.Action) (bool, runtime.Object, error) {
					return true, &metav1.List{
						ListMeta: metaTC.listMeta,
					}, nil
				})
				mockRecorder := testmocks.NewMockEventRecorder(t, scheme)
				r := &Reconciler{
					client:         fc,
					metadataClient: fakeMeta,
					recorder:       mockRecorder,
					log:            logr.Discard(),
				}

				if err := r.pruneExcludedCRDs(ctx, cc, candidate); err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				assertCRDExists(ctx, t, fc, pubsubTopicSpec.Name)
				mockRecorder.AssertEventRecordedContaining("ConfigConnector", controllers.ValidConfigConnectorNamespacedName, corev1.EventTypeWarning, k8s.CRDPruningSkipped, pubsubTopicSpec.Name, "active custom resource instances")
			})
		}
	})

	t.Run("T5.6 CRD with zero served versions fails closed", func(t *testing.T) {
		t.Parallel()
		liveCRD := makeKCCCRD(pubsubTopicSpec)
		liveCRD.Spec.Versions = []apiextensionsv1.CustomResourceDefinitionVersion{
			{Name: "v1beta1", Storage: true, Served: false},
		}
		fc := fake.NewClientBuilder().WithScheme(scheme).WithObjects(liveCRD).Build()
		fakeMeta := metadatafake.NewSimpleMetadataClient(newMetaScheme(t))
		mockRecorder := testmocks.NewMockEventRecorder(t, scheme)
		r := &Reconciler{
			client:         fc,
			metadataClient: fakeMeta,
			recorder:       mockRecorder,
			log:            logr.Discard(),
		}

		if err := r.pruneExcludedCRDs(ctx, cc, candidate); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		assertCRDExists(ctx, t, fc, pubsubTopicSpec.Name)
		mockRecorder.AssertEventRecordedContaining("ConfigConnector", controllers.ValidConfigConnectorNamespacedName, corev1.EventTypeWarning, k8s.CRDPruningSkipped, pubsubTopicSpec.Name, "no served versions")
	})

	t.Run("T5.7 ConfigConnectorContext list error fails closed in transform and ListCRDs error fails closed in pruning", func(t *testing.T) {
		t.Parallel()
		liveCRD := makeKCCCRD(pubsubTopicSpec)
		baseClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(liveCRD).Build()
		wrappedCCC := &failingListClient{
			Client:        baseClient,
			failOnCCCList: true,
			listErr:       errors.New("ccc list unavailable"),
		}
		r := &Reconciler{
			client:         wrappedCCC,
			metadataClient: metadatafake.NewSimpleMetadataClient(newMetaScheme(t)),
			recorder:       testmocks.NewMockEventRecorder(t, scheme),
			log:            logr.Discard(),
		}
		nsCC := buildSingletonCC(k8s.NamespacedMode, ptr.To(true), &corev1beta1.ResourceSettings{
			Mode: corev1beta1.ResourceSettingsModeExclude,
			Resources: []corev1beta1.ResourceFilter{
				{Group: ptr.To(pubsubTopicSpec.Group), Kind: ptr.To(pubsubTopicSpec.Kind)},
			},
		})
		m := buildCRDManifest(ctx, t, makeKCCCRD(storageBucketSpec), makeKCCCRD(pubsubTopicSpec))
		err := r.filterCRDsForResourceSettings()(ctx, nsCC, m)
		if err == nil || !strings.Contains(err.Error(), "ccc list unavailable") {
			t.Fatalf("expected CCC list error from filterCRDsForResourceSettings, got: %v", err)
		}
		// Zero CRDs omitted from manifest and zero candidates stored.
		gotNames := manifestCRDNames(m)
		if !gotNames[storageBucketSpec.Name] || !gotNames[pubsubTopicSpec.Name] {
			t.Errorf("expected zero CRDs omitted on CCC list error, got %v", gotNames)
		}
		if len(r.takeExcludedCRDs()) != 0 {
			t.Errorf("expected zero excluded candidates stored on CCC list error")
		}

		// Also verify ListCRDs failure during pruneExcludedCRDs fails closed.
		mockRecorder := testmocks.NewMockEventRecorder(t, scheme)
		rCRDListFail := &Reconciler{
			client: &failingListClient{
				Client:        baseClient,
				failOnCRDList: true,
				listErr:       errors.New("crd list unavailable"),
			},
			metadataClient: metadatafake.NewSimpleMetadataClient(newMetaScheme(t)),
			recorder:       mockRecorder,
			log:            logr.Discard(),
		}
		if err := rCRDListFail.pruneExcludedCRDs(ctx, cc, candidate); err != nil {
			t.Fatalf("expected non-fatal return on ListCRDs error, got: %v", err)
		}
		assertCRDExists(ctx, t, baseClient, pubsubTopicSpec.Name)
		mockRecorder.AssertEventRecordedContaining("ConfigConnector", controllers.ValidConfigConnectorNamespacedName, corev1.EventTypeWarning, k8s.CRDPruningSkipped, "crd list unavailable")
	})

	t.Run("T5.8 invalid ResourceSettings.Mode preserves all CRDs in transform and emits warning", func(t *testing.T) {
		t.Parallel()
		fc := fake.NewClientBuilder().WithScheme(scheme).Build()
		mockRecorder := testmocks.NewMockEventRecorder(t, scheme)
		r := &Reconciler{
			client:   fc,
			recorder: mockRecorder,
			log:      logr.Discard(),
		}
		invalidCC := buildSingletonCC(k8s.ClusterMode, ptr.To(true), &corev1beta1.ResourceSettings{
			Mode: corev1beta1.ResourceSettingsMode("invalid"),
			Resources: []corev1beta1.ResourceFilter{
				{Group: ptr.To(pubsubTopicSpec.Group), Kind: ptr.To(pubsubTopicSpec.Kind)},
			},
		})
		m := buildCRDManifest(ctx, t, makeKCCCRD(storageBucketSpec), makeKCCCRD(pubsubTopicSpec))
		if err := r.filterCRDsForResourceSettings()(ctx, invalidCC, m); err != nil {
			t.Fatalf("expected non-fatal fail-closed return on invalid mode, got: %v", err)
		}
		gotNames := manifestCRDNames(m)
		if !gotNames[storageBucketSpec.Name] || !gotNames[pubsubTopicSpec.Name] {
			t.Errorf("expected all CRDs preserved on invalid mode, got %v", gotNames)
		}
		mockRecorder.AssertEventRecordedContaining("ConfigConnector", controllers.ValidConfigConnectorNamespacedName, corev1.EventTypeWarning, k8s.CRDPruningSkipped, "invalid")
	})

	t.Run("T5.9 AfterApply guards fail closed on Get error, nil client, nil op, and typed-nil subject", func(t *testing.T) {
		t.Parallel()

		t.Run("transient Get(ConfigConnector) error fails closed", func(t *testing.T) {
			liveCRD := makeKCCCRD(pubsubTopicSpec)
			baseClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(liveCRD).Build()
			wrapped := &failingListClient{
				Client:      baseClient,
				failOnCCGet: true,
				getErr:      apierrors.NewInternalError(errors.New("cc get unavailable")),
			}
			mockRecorder := testmocks.NewMockEventRecorder(t, scheme)
			r := &Reconciler{
				client:         wrapped,
				metadataClient: metadatafake.NewSimpleMetadataClient(newMetaScheme(t)),
				recorder:       mockRecorder,
				log:            logr.Discard(),
			}
			r.setExcludedCRDs(candidate)

			if err := (&pruneUnusedCRDsHook{r: r}).AfterApply(ctx, &declarative.ApplyOperation{Subject: cc}); err != nil {
				t.Fatalf("expected non-fatal fail-closed return on Get(ConfigConnector) error, got: %v", err)
			}
			assertCRDExists(ctx, t, baseClient, pubsubTopicSpec.Name)
			mockRecorder.AssertEventRecordedContaining("ConfigConnector", controllers.ValidConfigConnectorNamespacedName, corev1.EventTypeWarning, k8s.CRDPruningSkipped, "cc get unavailable")
			mockRecorder.AssertNoEventWithReason("ConfigConnector", controllers.ValidConfigConnectorNamespacedName, k8s.CRDPruned)
		})

		t.Run("nil client fails closed without panic", func(t *testing.T) {
			mockRecorder := testmocks.NewMockEventRecorder(t, scheme)
			r := &Reconciler{
				client:         nil,
				metadataClient: metadatafake.NewSimpleMetadataClient(newMetaScheme(t)),
				recorder:       mockRecorder,
				log:            logr.Discard(),
			}
			r.setExcludedCRDs(candidate)

			if err := (&pruneUnusedCRDsHook{r: r}).AfterApply(ctx, &declarative.ApplyOperation{Subject: cc}); err != nil {
				t.Fatalf("expected non-fatal fail-closed return on nil client, got: %v", err)
			}
			mockRecorder.AssertEventRecordedContaining("ConfigConnector", controllers.ValidConfigConnectorNamespacedName, corev1.EventTypeWarning, k8s.CRDPruningSkipped, "kubernetes client is nil")
			mockRecorder.AssertNoEventWithReason("ConfigConnector", controllers.ValidConfigConnectorNamespacedName, k8s.CRDPruned)
		})

		t.Run("nil ApplyOperation returns error and drains candidates", func(t *testing.T) {
			r := &Reconciler{log: logr.Discard()}
			r.setExcludedCRDs(candidate)

			err := (&pruneUnusedCRDsHook{r: r}).AfterApply(ctx, nil)
			if err == nil || !strings.Contains(err.Error(), "apply operation is nil") {
				t.Fatalf("expected nil ApplyOperation error, got: %v", err)
			}
			if remaining := r.takeExcludedCRDs(); len(remaining) != 0 {
				t.Errorf("expected candidates drained on nil ApplyOperation, got %d", len(remaining))
			}
		})

		t.Run("typed-nil ConfigConnector subject returns error and drains candidates", func(t *testing.T) {
			r := &Reconciler{log: logr.Discard()}
			r.setExcludedCRDs(candidate)

			var typedNilCC *corev1beta1.ConfigConnector
			err := (&pruneUnusedCRDsHook{r: r}).AfterApply(ctx, &declarative.ApplyOperation{Subject: typedNilCC})
			if err == nil || !strings.Contains(err.Error(), "non-nil ConfigConnector") {
				t.Fatalf("expected typed-nil ConfigConnector error, got: %v", err)
			}
			if remaining := r.takeExcludedCRDs(); len(remaining) != 0 {
				t.Errorf("expected candidates drained on typed-nil subject, got %d", len(remaining))
			}
		})
	})

	t.Run("T5.10 caller ctx cancellation propagates cleanly while live-ctx server timeouts fail closed", func(t *testing.T) {
		t.Parallel()

		t.Run("pre-canceled ctx on AfterApply before GetConfigConnector", func(t *testing.T) {
			liveCRD := makeKCCCRD(pubsubTopicSpec)
			fc := fake.NewClientBuilder().WithScheme(scheme).WithObjects(cc.DeepCopy(), liveCRD).Build()
			mockRecorder := testmocks.NewMockEventRecorder(t, scheme)
			r := &Reconciler{
				client:         fc,
				metadataClient: metadatafake.NewSimpleMetadataClient(newMetaScheme(t)),
				recorder:       mockRecorder,
				log:            logr.Discard(),
			}
			r.setExcludedCRDs(candidate)

			canceledCtx, cancel := context.WithCancel(context.Background())
			cancel()

			err := (&pruneUnusedCRDsHook{r: r}).AfterApply(canceledCtx, &declarative.ApplyOperation{Subject: cc})
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("expected context.Canceled from AfterApply, got: %v", err)
			}
			assertCRDExists(context.Background(), t, fc, pubsubTopicSpec.Name)
			mockRecorder.AssertNoEventWithReason("ConfigConnector", controllers.ValidConfigConnectorNamespacedName, k8s.CRDPruned)
			mockRecorder.AssertNoEventWithReason("ConfigConnector", controllers.ValidConfigConnectorNamespacedName, k8s.CRDPruningSkipped)
		})

		t.Run("pre-canceled ctx on pruneExcludedCRDs before listAllKCCCRDs", func(t *testing.T) {
			liveCRD := makeKCCCRD(pubsubTopicSpec)
			fc := fake.NewClientBuilder().WithScheme(scheme).WithObjects(liveCRD).Build()
			metaCalls := 0
			fakeMeta := metadatafake.NewSimpleMetadataClient(newMetaScheme(t))
			fakeMeta.PrependReactor("list", "*", func(action k8stesting.Action) (bool, runtime.Object, error) {
				metaCalls++
				return true, &metav1.List{}, nil
			})
			mockRecorder := testmocks.NewMockEventRecorder(t, scheme)
			r := &Reconciler{
				client:         fc,
				metadataClient: fakeMeta,
				recorder:       mockRecorder,
				log:            logr.Discard(),
			}

			canceledCtx, cancel := context.WithCancel(context.Background())
			cancel()

			err := r.pruneExcludedCRDs(canceledCtx, cc, candidate)
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("expected context.Canceled from pruneExcludedCRDs, got: %v", err)
			}
			if metaCalls != 0 {
				t.Errorf("expected 0 metadata list calls on pre-canceled ctx, got %d", metaCalls)
			}
			assertCRDExists(context.Background(), t, fc, pubsubTopicSpec.Name)
			mockRecorder.AssertNoEventWithReason("ConfigConnector", controllers.ValidConfigConnectorNamespacedName, k8s.CRDPruned)
			mockRecorder.AssertNoEventWithReason("ConfigConnector", controllers.ValidConfigConnectorNamespacedName, k8s.CRDPruningSkipped)
		})

		t.Run("ctx canceled during computeActiveCRDFilter via CCC list", func(t *testing.T) {
			liveCRD := makeKCCCRD(pubsubTopicSpec)
			baseClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(liveCRD).Build()
			runCtx, cancel := context.WithCancel(context.Background())
			defer cancel()

			wrapped := &failingListClient{
				Client: baseClient,
				onCCCList: func(ctx context.Context) error {
					cancel()
					return ctx.Err()
				},
			}
			metaCalls := 0
			fakeMeta := metadatafake.NewSimpleMetadataClient(newMetaScheme(t))
			fakeMeta.PrependReactor("list", "*", func(action k8stesting.Action) (bool, runtime.Object, error) {
				metaCalls++
				return true, &metav1.List{}, nil
			})
			mockRecorder := testmocks.NewMockEventRecorder(t, scheme)
			r := &Reconciler{
				client:         wrapped,
				metadataClient: fakeMeta,
				recorder:       mockRecorder,
				log:            logr.Discard(),
			}
			nsCC := buildSingletonCC(k8s.NamespacedMode, ptr.To(true), &corev1beta1.ResourceSettings{
				Mode: corev1beta1.ResourceSettingsModeExclude,
				Resources: []corev1beta1.ResourceFilter{
					{Group: ptr.To(pubsubTopicSpec.Group), Kind: ptr.To(pubsubTopicSpec.Kind)},
				},
			})

			err := r.pruneExcludedCRDs(runCtx, nsCC, candidate)
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("expected context.Canceled during computeActiveCRDFilter, got: %v", err)
			}
			if metaCalls != 0 {
				t.Errorf("expected 0 metadata list calls when CCC list cancels ctx, got %d", metaCalls)
			}
			assertCRDExists(context.Background(), t, baseClient, pubsubTopicSpec.Name)
			mockRecorder.AssertNoEventWithReason("ConfigConnector", controllers.ValidConfigConnectorNamespacedName, k8s.CRDPruned)
			mockRecorder.AssertNoEventWithReason("ConfigConnector", controllers.ValidConfigConnectorNamespacedName, k8s.CRDPruningSkipped)
		})

		t.Run("ctx canceled during metadataClient.List", func(t *testing.T) {
			liveCRD := makeKCCCRD(pubsubTopicSpec)
			fc := fake.NewClientBuilder().WithScheme(scheme).WithObjects(liveCRD).Build()
			runCtx, cancel := context.WithCancel(context.Background())
			defer cancel()

			metaCalls := 0
			fakeMeta := metadatafake.NewSimpleMetadataClient(newMetaScheme(t))
			fakeMeta.PrependReactor("list", "*", func(action k8stesting.Action) (bool, runtime.Object, error) {
				metaCalls++
				cancel()
				return true, nil, context.Canceled
			})
			mockRecorder := testmocks.NewMockEventRecorder(t, scheme)
			r := &Reconciler{
				client:         fc,
				metadataClient: fakeMeta,
				recorder:       mockRecorder,
				log:            logr.Discard(),
			}

			err := r.pruneExcludedCRDs(runCtx, cc, candidate)
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("expected context.Canceled during metadataClient.List, got: %v", err)
			}
			if metaCalls != 1 {
				t.Errorf("expected 1 metadata list call, got %d", metaCalls)
			}
			assertCRDExists(context.Background(), t, fc, pubsubTopicSpec.Name)
			mockRecorder.AssertNoEventWithReason("ConfigConnector", controllers.ValidConfigConnectorNamespacedName, k8s.CRDPruned)
			mockRecorder.AssertNoEventWithReason("ConfigConnector", controllers.ValidConfigConnectorNamespacedName, k8s.CRDPruningSkipped)
		})

		t.Run("ctx canceled right after metadataClient.List before client.Delete on fake client", func(t *testing.T) {
			liveCRD := makeKCCCRD(pubsubTopicSpec)
			fc := fake.NewClientBuilder().WithScheme(scheme).WithObjects(liveCRD).Build()
			runCtx, cancel := context.WithCancel(context.Background())
			defer cancel()

			metaCalls := 0
			fakeMeta := metadatafake.NewSimpleMetadataClient(newMetaScheme(t))
			fakeMeta.PrependReactor("list", "*", func(action k8stesting.Action) (bool, runtime.Object, error) {
				metaCalls++
				cancel()
				return true, &metav1.List{}, nil
			})
			mockRecorder := testmocks.NewMockEventRecorder(t, scheme)
			r := &Reconciler{
				client:         fc,
				metadataClient: fakeMeta,
				recorder:       mockRecorder,
				log:            logr.Discard(),
			}

			err := r.pruneExcludedCRDs(runCtx, cc, candidate)
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("expected context.Canceled before client.Delete, got: %v", err)
			}
			if metaCalls != 1 {
				t.Errorf("expected 1 metadata list call, got %d", metaCalls)
			}
			assertCRDExists(context.Background(), t, fc, pubsubTopicSpec.Name)
			mockRecorder.AssertNoEventWithReason("ConfigConnector", controllers.ValidConfigConnectorNamespacedName, k8s.CRDPruned)
			mockRecorder.AssertNoEventWithReason("ConfigConnector", controllers.ValidConfigConnectorNamespacedName, k8s.CRDPruningSkipped)
		})

		t.Run("ctx canceled during client.Delete", func(t *testing.T) {
			liveCRD := makeKCCCRD(pubsubTopicSpec)
			baseClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(liveCRD).Build()
			runCtx, cancel := context.WithCancel(context.Background())
			defer cancel()

			wrapped := &failingListClient{
				Client: baseClient,
				onCRDDelete: func(ctx context.Context) error {
					cancel()
					return context.Canceled
				},
			}
			fakeMeta := metadatafake.NewSimpleMetadataClient(newMetaScheme(t))
			fakeMeta.PrependReactor("list", "*", func(action k8stesting.Action) (bool, runtime.Object, error) {
				return true, &metav1.List{}, nil
			})
			mockRecorder := testmocks.NewMockEventRecorder(t, scheme)
			r := &Reconciler{
				client:         wrapped,
				metadataClient: fakeMeta,
				recorder:       mockRecorder,
				log:            logr.Discard(),
			}

			err := r.pruneExcludedCRDs(runCtx, cc, candidate)
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("expected context.Canceled during client.Delete, got: %v", err)
			}
			assertCRDExists(context.Background(), t, baseClient, pubsubTopicSpec.Name)
			mockRecorder.AssertNoEventWithReason("ConfigConnector", controllers.ValidConfigConnectorNamespacedName, k8s.CRDPruned)
			mockRecorder.AssertNoEventWithReason("ConfigConnector", controllers.ValidConfigConnectorNamespacedName, k8s.CRDPruningSkipped)
		})

		t.Run("live ctx with server 504 or raw DeadlineExceeded fails closed with warning", func(t *testing.T) {
			timeoutCases := []struct {
				name       string
				listErr    error
				deleteErr  error
				wantSubstr string
			}{
				{
					name:       "metadata list 504 GatewayTimeout",
					listErr:    apierrors.NewTimeoutError("apiserver gateway timeout", 5),
					wantSubstr: "apiserver gateway timeout",
				},
				{
					name:       "metadata list raw context.DeadlineExceeded on live ctx",
					listErr:    context.DeadlineExceeded,
					wantSubstr: context.DeadlineExceeded.Error(),
				},
				{
					name:       "CRD delete raw context.DeadlineExceeded on live ctx",
					deleteErr:  context.DeadlineExceeded,
					wantSubstr: context.DeadlineExceeded.Error(),
				},
			}

			for _, tc := range timeoutCases {
				t.Run(tc.name, func(t *testing.T) {
					liveCRD := makeKCCCRD(pubsubTopicSpec)
					baseClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(liveCRD).Build()
					var c client.Client = baseClient
					if tc.deleteErr != nil {
						c = &failingListClient{
							Client: baseClient,
							onCRDDelete: func(ctx context.Context) error {
								return tc.deleteErr
							},
						}
					}
					fakeMeta := metadatafake.NewSimpleMetadataClient(newMetaScheme(t))
					fakeMeta.PrependReactor("list", "*", func(action k8stesting.Action) (bool, runtime.Object, error) {
						if tc.listErr != nil {
							return true, nil, tc.listErr
						}
						return true, &metav1.List{}, nil
					})
					mockRecorder := testmocks.NewMockEventRecorder(t, scheme)
					r := &Reconciler{
						client:         c,
						metadataClient: fakeMeta,
						recorder:       mockRecorder,
						log:            logr.Discard(),
					}

					// Caller ctx is live (ctx.Err() == nil): must fail closed with Warning, never return error.
					if err := r.pruneExcludedCRDs(ctx, cc, candidate); err != nil {
						t.Fatalf("expected nil return on live-ctx server timeout, got: %v", err)
					}
					assertCRDExists(ctx, t, baseClient, pubsubTopicSpec.Name)
					mockRecorder.AssertEventRecordedContaining("ConfigConnector", controllers.ValidConfigConnectorNamespacedName, corev1.EventTypeWarning, k8s.CRDPruningSkipped, pubsubTopicSpec.Name, tc.wantSubstr)
					mockRecorder.AssertNoEventWithReason("ConfigConnector", controllers.ValidConfigConnectorNamespacedName, k8s.CRDPruned)
				})
			}
		})
	})
}

// ---------------------------------------------------------------------------
// Category 6 (T6.1 - T6.4): Safe Pruning, Idempotency, Terminating CRD, Pagination
// ---------------------------------------------------------------------------

type paginatedCRDClient struct {
	client.Client
	pageSize  int
	listCalls int
}

func (p *paginatedCRDClient) List(ctx context.Context, list client.ObjectList, opts ...client.ListOption) error {
	crdList, ok := list.(*apiextensionsv1.CustomResourceDefinitionList)
	if !ok {
		return p.Client.List(ctx, list, opts...)
	}
	p.listCalls++
	var listOpts client.ListOptions
	for _, opt := range opts {
		opt.ApplyToList(&listOpts)
	}
	// Delegate to underlying fake client without Continue/Limit, then slice into pages.
	fullOpts := &client.ListOptions{LabelSelector: listOpts.LabelSelector}
	var full apiextensionsv1.CustomResourceDefinitionList
	if err := p.Client.List(ctx, &full, fullOpts); err != nil {
		return err
	}
	start := 0
	if listOpts.Continue != "" {
		parsed, err := strconv.Atoi(listOpts.Continue)
		if err != nil {
			return fmt.Errorf("invalid continue token %q: %w", listOpts.Continue, err)
		}
		start = parsed
	}
	pageSize := p.pageSize
	if pageSize <= 0 {
		pageSize = 100
	}
	end := start + pageSize
	if end >= len(full.Items) {
		crdList.Items = append([]apiextensionsv1.CustomResourceDefinition(nil), full.Items[start:]...)
		crdList.Continue = ""
	} else {
		crdList.Items = append([]apiextensionsv1.CustomResourceDefinition(nil), full.Items[start:end]...)
		crdList.Continue = strconv.Itoa(end)
	}
	return nil
}

func TestCRDPruningSafeDeletionIdempotencyAndPagination(t *testing.T) {
	envCtx, mgr := startEnvTest(t)
	c := mgr.GetClient()

	t.Run("T6.1 and T6.2 empty CRD pruned cleanly and repeat reconcile is idempotent", func(t *testing.T) {
		ctx, cancel := context.WithCancel(envCtx)
		defer cancel()
		resetEnvTestCluster(ctx, t, c, allTestCRDSpecs...)

		createCRDAndWait(ctx, t, c, makeKCCCRD(pubsubTopicSpec))

		repoPath := createTempChannelRepo(t, makeKCCCRD(storageBucketSpec), makeKCCCRD(pubsubTopicSpec))
		r, err := newReconciler(mgr, &ReconcilerOptions{RepoPath: repoPath})
		if err != nil {
			t.Fatalf("newReconciler failed: %v", err)
		}
		mockRecorder := testmocks.NewMockEventRecorder(t, mgr.GetScheme())
		r.recorder = mockRecorder

		cc := buildSingletonCC(k8s.ClusterMode, ptr.To(true), &corev1beta1.ResourceSettings{
			Mode: corev1beta1.ResourceSettingsModeExclude,
			Resources: []corev1beta1.ResourceFilter{
				{Group: ptr.To(pubsubTopicSpec.Group), Kind: ptr.To(pubsubTopicSpec.Kind)},
			},
		})
		if err := c.Create(ctx, cc); err != nil {
			t.Fatalf("failed creating CC: %v", err)
		}
		if _, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: controllers.ValidConfigConnectorNamespacedName}); err != nil {
			t.Fatalf("first Reconcile failed: %v", err)
		}

		assertCRDDeleted(ctx, t, c, pubsubTopicSpec.Name)
		assertCRDExists(ctx, t, c, storageBucketSpec.Name)
		mockRecorder.AssertEventRecordedContaining("ConfigConnector", controllers.ValidConfigConnectorNamespacedName, corev1.EventTypeNormal, k8s.CRDPruned, pubsubTopicSpec.Name, pubsubTopicSpec.Kind)

		// T6.2: Repeat reconcile after CRD is already absent must emit zero pruning events.
		mockRecorder.Reset()
		if _, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: controllers.ValidConfigConnectorNamespacedName}); err != nil {
			t.Fatalf("second Reconcile failed: %v", err)
		}
		mockRecorder.AssertNoEventWithReason("ConfigConnector", controllers.ValidConfigConnectorNamespacedName, k8s.CRDPruned)
		mockRecorder.AssertNoEventWithReason("ConfigConnector", controllers.ValidConfigConnectorNamespacedName, k8s.CRDPruningSkipped)
	})

	t.Run("T6.3 terminating CRD is skipped cleanly without double-delete", func(t *testing.T) {
		ctx, cancel := context.WithCancel(envCtx)
		defer cancel()
		resetEnvTestCluster(ctx, t, c, allTestCRDSpecs...)

		terminatingCRD := makeKCCCRD(pubsubTopicSpec)
		terminatingCRD.Finalizers = []string{"test.example.com/hold-crd"}
		createCRDAndWait(ctx, t, c, terminatingCRD)
		if err := c.Delete(ctx, terminatingCRD); err != nil {
			t.Fatalf("failed marking CRD terminating: %v", err)
		}

		// Clean up custom finalizer on teardown so envtest shuts down cleanly.
		defer func() {
			var latest apiextensionsv1.CustomResourceDefinition
			if err := c.Get(ctx, types.NamespacedName{Name: terminatingCRD.Name}, &latest); err == nil {
				latest.Finalizers = nil
				_ = c.Update(ctx, &latest)
			}
		}()

		metaClient, err := metadata.NewForConfig(mgr.GetConfig())
		if err != nil {
			t.Fatalf("failed creating metadata client: %v", err)
		}
		mockRecorder := testmocks.NewMockEventRecorder(t, mgr.GetScheme())
		r := &Reconciler{
			client:         c,
			metadataClient: metaClient,
			recorder:       mockRecorder,
			log:            logr.Discard(),
		}
		cc := buildSingletonCC(k8s.ClusterMode, ptr.To(true), &corev1beta1.ResourceSettings{
			Mode: corev1beta1.ResourceSettingsModeExclude,
			Resources: []corev1beta1.ResourceFilter{
				{Group: ptr.To(pubsubTopicSpec.Group), Kind: ptr.To(pubsubTopicSpec.Kind)},
			},
		})
		candidates := []crdPruningCandidate{{
			Name:  pubsubTopicSpec.Name,
			Group: pubsubTopicSpec.Group,
			Kind:  pubsubTopicSpec.Kind,
		}}

		if err := r.pruneExcludedCRDs(ctx, cc, candidates); err != nil {
			t.Fatalf("pruneExcludedCRDs returned unexpected error: %v", err)
		}
		assertCRDExists(ctx, t, c, terminatingCRD.Name)
		mockRecorder.AssertNoEventWithReason("ConfigConnector", controllers.ValidConfigConnectorNamespacedName, k8s.CRDPruned)
		mockRecorder.AssertNoEventWithReason("ConfigConnector", controllers.ValidConfigConnectorNamespacedName, k8s.CRDPruningSkipped)
	})

	t.Run("T6.4 pagination across more than 100 CRDs prunes candidates on page 2", func(t *testing.T) {
		ctx := context.Background()
		scheme := newTestScheme()

		const totalCRDs = 125
		objs := make([]client.Object, 0, totalCRDs)
		var candidates []crdPruningCandidate
		var targetNames []string
		for i := 1; i <= totalCRDs; i++ {
			plural := fmt.Sprintf("resources%03d", i)
			kind := fmt.Sprintf("Resource%03d", i)
			group := "testgroup.cnrm.cloud.google.com"
			name := fmt.Sprintf("%s.%s", plural, group)
			crd := makeKCCCRD(testCRDSpec{
				Name:     name,
				Group:    group,
				Kind:     kind,
				Plural:   plural,
				Singular: plural,
			})
			crd.UID = types.UID(fmt.Sprintf("uid-%03d", i))
			objs = append(objs, crd)
			if i == 115 || i == 125 {
				candidates = append(candidates, crdPruningCandidate{
					Name:  name,
					Group: group,
					Kind:  kind,
				})
				targetNames = append(targetNames, name)
			}
		}

		baseClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(objs...).Build()
		pagedClient := &paginatedCRDClient{Client: baseClient, pageSize: 100}
		fakeMeta := metadatafake.NewSimpleMetadataClient(newMetaScheme(t))
		mockRecorder := testmocks.NewMockEventRecorder(t, scheme)

		r := &Reconciler{
			client:         pagedClient,
			metadataClient: fakeMeta,
			recorder:       mockRecorder,
			log:            logr.Discard(),
		}
		cc := buildSingletonCC(k8s.ClusterMode, ptr.To(true), &corev1beta1.ResourceSettings{
			Mode:      corev1beta1.ResourceSettingsModeInclude,
			Resources: []corev1beta1.ResourceFilter{},
		})

		if err := r.pruneExcludedCRDs(ctx, cc, candidates); err != nil {
			t.Fatalf("pruneExcludedCRDs failed: %v", err)
		}
		if pagedClient.listCalls < 2 {
			t.Errorf("expected at least 2 paginated List calls for %d CRDs, got %d", totalCRDs, pagedClient.listCalls)
		}
		for _, target := range targetNames {
			assertCRDDeleted(ctx, t, baseClient, target)
			mockRecorder.AssertEventRecordedContaining("ConfigConnector", controllers.ValidConfigConnectorNamespacedName, corev1.EventTypeNormal, k8s.CRDPruned, target)
		}
		// Spot-check an earlier non-candidate CRD stayed intact.
		assertCRDExists(ctx, t, baseClient, "resources001.testgroup.cnrm.cloud.google.com")
	})
}

// ---------------------------------------------------------------------------
// Category 7 (T7.1): Core / Operator, Ignored, Annotated & Third-Party Protection
// ---------------------------------------------------------------------------

func TestCRDPruningCoreAndThirdPartyProtection(t *testing.T) {
	ctx, mgr := startEnvTest(t)
	c := mgr.GetClient()

	// Create third-party CRD, IgnoredCRDList CRDs, addons-ignored KCC CRD,
	// missing-managed-label KCC CRD, and a normal empty KCC CRD.
	thirdPartyCRD := makeKCCCRD(testCRDSpec{
		Name:     "widgets.example.com",
		Group:    "example.com",
		Kind:     "Widget",
		Plural:   "widgets",
		Singular: "widget",
		Labels:   map[string]string{"app": "custom"},
	})
	serviceMappingCRD := makeKCCCRD(testCRDSpec{
		Name:     "servicemappings.core.cnrm.cloud.google.com",
		Group:    "core.cnrm.cloud.google.com",
		Kind:     "ServiceMapping",
		Plural:   "servicemappings",
		Singular: "servicemapping",
	})
	gameServicesRealmCRD := makeKCCCRD(testCRDSpec{
		Name:     "gameservicesrealms.gameservices.cnrm.cloud.google.com",
		Group:    "gameservices.cnrm.cloud.google.com",
		Kind:     "GameServicesRealm",
		Plural:   "gameservicesrealms",
		Singular: "gameservicesrealm",
	})
	addonsIgnoredSpec := storageBucketSpec
	addonsIgnoredSpec.Annotations = map[string]string{addonsIgnoreAnnotation: "true"}
	addonsIgnoredCRD := makeKCCCRD(addonsIgnoredSpec)

	unlabeledSpec := pubsubTopicSpec
	unlabeledSpec.Labels = map[string]string{k8s.KCCSystemLabelSelectorRaw: "true"} // missing managed-by-kcc
	unlabeledCRD := makeKCCCRD(unlabeledSpec)

	normalEmptyCRD := makeKCCCRD(bigQueryDatasetSpec)

	for _, crd := range []*apiextensionsv1.CustomResourceDefinition{
		thirdPartyCRD,
		serviceMappingCRD,
		gameServicesRealmCRD,
		addonsIgnoredCRD,
		unlabeledCRD,
		normalEmptyCRD,
	} {
		createCRDAndWait(ctx, t, c, crd)
	}

	// Verify manifest-level filtering also protects core/operator/ignored/third-party CRDs.
	repoPath := createTempChannelRepo(t, makeKCCCRD(storageBucketSpec), makeKCCCRD(pubsubTopicSpec), makeKCCCRD(bigQueryDatasetSpec))
	r, err := newReconciler(mgr, &ReconcilerOptions{RepoPath: repoPath})
	if err != nil {
		t.Fatalf("newReconciler failed: %v", err)
	}
	mockRecorder := testmocks.NewMockEventRecorder(t, mgr.GetScheme())
	r.recorder = mockRecorder

	cc := buildSingletonCC(k8s.ClusterMode, ptr.To(true), &corev1beta1.ResourceSettings{
		Mode:      corev1beta1.ResourceSettingsModeInclude,
		Resources: []corev1beta1.ResourceFilter{},
	})

	// Manifest filter direct check with protected CRDs present in m.Items.
	m := buildCRDManifest(ctx, t,
		serviceMappingCRD,
		gameServicesRealmCRD,
		thirdPartyCRD,
		makeKCCCRD(bigQueryDatasetSpec),
	)
	if err := r.filterCRDsForResourceSettings()(ctx, cc, m); err != nil {
		t.Fatalf("filterCRDsForResourceSettings failed: %v", err)
	}
	gotNames := manifestCRDNames(m)
	for _, protected := range []string{serviceMappingCRD.Name, gameServicesRealmCRD.Name, thirdPartyCRD.Name} {
		if !gotNames[protected] {
			t.Errorf("expected protected CRD %s to remain in manifest", protected)
		}
	}
	if gotNames[bigQueryDatasetSpec.Name] {
		t.Errorf("expected non-protected excluded CRD %s to be omitted from manifest", bigQueryDatasetSpec.Name)
	}

	// Now run full Reconcile against envtest with mode: include, resources: [].
	if err := c.Create(ctx, cc); err != nil {
		t.Fatalf("failed creating CC: %v", err)
	}
	if _, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: controllers.ValidConfigConnectorNamespacedName}); err != nil {
		t.Fatalf("Reconcile failed: %v", err)
	}

	// All operator/core/ignored/third-party/addons-ignored/unlabeled CRDs MUST remain intact.
	for _, preserved := range []string{
		"configconnectors.core.cnrm.cloud.google.com",
		"configconnectorcontexts.core.cnrm.cloud.google.com",
		"controllerresources.customize.core.cnrm.cloud.google.com",
		thirdPartyCRD.Name,
		serviceMappingCRD.Name,
		gameServicesRealmCRD.Name,
		addonsIgnoredCRD.Name,
		unlabeledCRD.Name,
	} {
		assertCRDExists(ctx, t, c, preserved)
	}

	// Normal empty KCC CRD MUST be pruned.
	assertCRDDeleted(ctx, t, c, normalEmptyCRD.Name)
	mockRecorder.AssertEventRecordedContaining("ConfigConnector", controllers.ValidConfigConnectorNamespacedName, corev1.EventTypeNormal, k8s.CRDPruned, normalEmptyCRD.Name)
	mockRecorder.AssertEventRecordedContaining("ConfigConnector", controllers.ValidConfigConnectorNamespacedName, corev1.EventTypeWarning, k8s.CRDPruningSkipped, addonsIgnoredCRD.Name, addonsIgnoreAnnotation)
	mockRecorder.AssertEventRecordedContaining("ConfigConnector", controllers.ValidConfigConnectorNamespacedName, corev1.EventTypeWarning, k8s.CRDPruningSkipped, unlabeledCRD.Name, k8s.ManagedByKCCLabel)
}

// ---------------------------------------------------------------------------
// Category 8 (T8.1 - T8.4): Re-Installation, CCC Watch, Apply-Before-Prune, Finalization
// ---------------------------------------------------------------------------

type failingApplier struct {
	err     error
	onApply func()
}

func (f *failingApplier) Apply(_ context.Context, _ applier.ApplierOptions) error {
	if f.onApply != nil {
		f.onApply()
	}
	return f.err
}

type mutatingApplier struct {
	delegate applier.Applier
	onApply  func(ctx context.Context) error
}

func (m *mutatingApplier) Apply(ctx context.Context, opt applier.ApplierOptions) error {
	if err := m.delegate.Apply(ctx, opt); err != nil {
		return err
	}
	if m.onApply != nil {
		return m.onApply(ctx)
	}
	return nil
}

// newTestReconcilerWithApplier constructs a full Reconciler backed by a custom
// declarative applier (e.g., failingApplier or mutatingApplier). It omits
// declarative.WithStatus so stale pre-apply status writes inside KDP do not
// conflict with intentional mid-apply ConfigConnector mutations; outer
// Reconciler.Reconcile still reconciles status via handleReconcileSucceeded /
// handleReconcileFailed.
func newTestReconcilerWithApplier(t *testing.T, mgr manager.Manager, repoPath string, mockRecorder *testmocks.MockEventRecorder, customApplier applier.Applier) *Reconciler {
	t.Helper()
	metadataClient, err := metadata.NewForConfig(mgr.GetConfig())
	if err != nil {
		t.Fatalf("failed creating metadata client: %v", err)
	}
	dynamicClient, err := dynamic.NewForConfig(mgr.GetConfig())
	if err != nil {
		t.Fatalf("failed creating dynamic client: %v", err)
	}

	r := &Reconciler{
		reconciler:     &declarative.Reconciler{},
		client:         mgr.GetClient(),
		metadataClient: metadataClient,
		recorder:       mockRecorder,
		labelMaker:     declarative.SourceLabel(mgr.GetScheme()),
		log:            logr.Discard(),
		customizationWatcher: controllers.NewWithDynamicClient(
			dynamicClient,
			controllers.CustomizationWatcherOptions{
				TriggerGVRs: controllers.CustomizationCRsToWatch,
				Log:         logr.Discard(),
			}),
	}

	repo := cnrmmanifest.NewLocalRepository(repoPath)
	manifestLoader := cnrmmanifest.NewLoader(repo)
	if err := r.reconciler.Init(mgr, &corev1beta1.ConfigConnector{},
		declarative.WithLabels(r.labelMaker),
		declarative.WithPreserveNamespace(),
		declarative.WithManifestController(manifestLoader),
		declarative.WithOwner(declarative.SourceAsOwner),
		declarative.WithObjectTransform(r.transformForClusterMode()),
		declarative.WithObjectTransform(r.handleConfigConnectorLifecycle()),
		declarative.WithObjectTransform(r.installV1Beta1CRDsOnly()),
		declarative.WithObjectTransform(r.filterCRDsForResourceSettings()),
		declarative.WithHook(r.pruneUnusedCRDsHook()),
		declarative.WithApplier(customApplier),
	); err != nil {
		t.Fatalf("failed initializing custom declarative reconciler: %v", err)
	}
	return r
}

func TestCRDPruningLifecycleReinstallOrderingAndFinalization(t *testing.T) {
	envCtx, mgr := startEnvTest(t)
	c := mgr.GetClient()

	t.Run("T8.1 re-installation via ConfigConnector update restores pruned CRD and allows CR creation", func(t *testing.T) {
		ctx, cancel := context.WithCancel(envCtx)
		defer cancel()
		resetEnvTestCluster(ctx, t, c, allTestCRDSpecs...)

		createCRDAndWait(ctx, t, c, makeKCCCRD(pubsubTopicSpec))
		repoPath := createTempChannelRepo(t, makeKCCCRD(storageBucketSpec), makeKCCCRD(pubsubTopicSpec))

		r, err := newReconciler(mgr, &ReconcilerOptions{RepoPath: repoPath})
		if err != nil {
			t.Fatalf("newReconciler failed: %v", err)
		}

		// Step 1: Prune PubSubTopic (0 CRs).
		cc := buildSingletonCC(k8s.ClusterMode, ptr.To(true), &corev1beta1.ResourceSettings{
			Mode: corev1beta1.ResourceSettingsModeInclude,
			Resources: []corev1beta1.ResourceFilter{
				{Group: ptr.To(storageBucketSpec.Group), Kind: ptr.To(storageBucketSpec.Kind)},
			},
		})
		if err := c.Create(ctx, cc); err != nil {
			t.Fatalf("failed creating CC: %v", err)
		}
		if _, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: controllers.ValidConfigConnectorNamespacedName}); err != nil {
			t.Fatalf("first Reconcile failed: %v", err)
		}
		assertCRDExists(ctx, t, c, storageBucketSpec.Name)
		assertCRDDeleted(ctx, t, c, pubsubTopicSpec.Name)

		// Step 2: Re-add PubSubTopic to CC and reconcile.
		var latestCC corev1beta1.ConfigConnector
		if err := c.Get(ctx, controllers.ValidConfigConnectorNamespacedName, &latestCC); err != nil {
			t.Fatalf("failed getting CC: %v", err)
		}
		latestCC.Spec.Experiments.ResourceSettings.Resources = append(
			latestCC.Spec.Experiments.ResourceSettings.Resources,
			corev1beta1.ResourceFilter{Group: ptr.To(pubsubTopicSpec.Group), Kind: ptr.To(pubsubTopicSpec.Kind)},
		)
		if err := c.Update(ctx, &latestCC); err != nil {
			t.Fatalf("failed updating CC: %v", err)
		}
		if _, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: controllers.ValidConfigConnectorNamespacedName}); err != nil {
			t.Fatalf("second Reconcile failed: %v", err)
		}

		// Step 3: Verify PubSubTopic CRD is re-installed and usable for CR creation.
		waitForCRDEstablished(ctx, t, c, pubsubTopicSpec.Name)
		createUnstructuredCR(ctx, t, c, pubsubTopicSpec, "default", "reinstalled-topic", nil)
	})

	t.Run("T8.2 live ConfigConnectorContext watch re-installs pruned CRD automatically", func(t *testing.T) {
		ctx, mgr := startEnvTest(t)
		c := mgr.GetClient()

		testcontroller.EnsureNamespaceExists(c, "team-a")
		createCRDAndWait(ctx, t, c, makeKCCCRD(pubsubTopicSpec))

		repoPath := createTempChannelRepo(t, makeKCCCRD(storageBucketSpec), makeKCCCRD(pubsubTopicSpec))
		if _, err := addWithOptions(mgr, &ReconcilerOptions{RepoPath: repoPath}, controller.Options{
			MaxConcurrentReconciles: 1,
			SkipNameValidation:      ptr.To(true),
		}); err != nil {
			t.Fatalf("addWithOptions failed: %v", err)
		}

		// Step 1: Create namespaced CC including only StorageBucket -> watch loop prunes PubSubTopic.
		cc := buildSingletonCC(k8s.NamespacedMode, ptr.To(true), &corev1beta1.ResourceSettings{
			Mode: corev1beta1.ResourceSettingsModeInclude,
			Resources: []corev1beta1.ResourceFilter{
				{Group: ptr.To(storageBucketSpec.Group), Kind: ptr.To(storageBucketSpec.Kind)},
			},
		})
		if err := c.Create(ctx, cc); err != nil {
			t.Fatalf("failed creating CC: %v", err)
		}

		err := wait.PollUntilContextTimeout(ctx, 100*time.Millisecond, 30*time.Second, true, func(ctx context.Context) (bool, error) {
			var storageCRD apiextensionsv1.CustomResourceDefinition
			if err := c.Get(ctx, types.NamespacedName{Name: storageBucketSpec.Name}, &storageCRD); err != nil {
				return false, nil
			}
			var topicCRD apiextensionsv1.CustomResourceDefinition
			if err := c.Get(ctx, types.NamespacedName{Name: pubsubTopicSpec.Name}, &topicCRD); !apierrors.IsNotFound(err) {
				return false, nil
			}
			return true, nil
		})
		if err != nil {
			t.Fatalf("timed out waiting for initial reconcile to install StorageBucket and prune PubSubTopic: %v", err)
		}

		// Step 2: Create CCC in team-a including PubSubTopic WITHOUT modifying CC.
		ccc := buildCCC("team-a", &corev1beta1.ResourceSettings{
			Mode: corev1beta1.ResourceSettingsModeInclude,
			Resources: []corev1beta1.ResourceFilter{
				{Group: ptr.To(pubsubTopicSpec.Group), Kind: ptr.To(pubsubTopicSpec.Kind)},
			},
		})
		if err := c.Create(ctx, ccc); err != nil {
			t.Fatalf("failed creating CCC: %v", err)
		}

		// Step 3: ConfigConnectorContext watch must trigger ConfigConnector reconcile and re-install PubSubTopic.
		err = wait.PollUntilContextTimeout(ctx, 100*time.Millisecond, 30*time.Second, true, func(ctx context.Context) (bool, error) {
			var topicCRD apiextensionsv1.CustomResourceDefinition
			if err := c.Get(ctx, types.NamespacedName{Name: pubsubTopicSpec.Name}, &topicCRD); err != nil {
				return false, nil
			}
			for _, cond := range topicCRD.Status.Conditions {
				if cond.Type == apiextensionsv1.Established && cond.Status == apiextensionsv1.ConditionTrue {
					return true, nil
				}
			}
			return false, nil
		})
		if err != nil {
			t.Fatalf("timed out waiting for CCC watch to re-install PubSubTopic CRD: %v", err)
		}

		// Step 4: Verify creating a PubSubTopic CR in team-a succeeds.
		createUnstructuredCR(ctx, t, c, pubsubTopicSpec, "team-a", "watch-reinstalled-topic", nil)
	})

	t.Run("T8.3 apply-before-prune ordering aborts pruning and clears excluded candidates when applier.Apply fails", func(t *testing.T) {
		ctx, cancel := context.WithCancel(envCtx)
		defer cancel()
		resetEnvTestCluster(ctx, t, c, allTestCRDSpecs...)

		createCRDAndWait(ctx, t, c, makeKCCCRD(pubsubTopicSpec))
		repoPath := createTempChannelRepo(t, makeKCCCRD(storageBucketSpec), makeKCCCRD(pubsubTopicSpec))

		mockRecorder := testmocks.NewMockEventRecorder(t, mgr.GetScheme())
		var r *Reconciler
		candidatesBeforeFail := 0
		r = newTestReconcilerWithApplier(t, mgr, repoPath, mockRecorder, &failingApplier{
			err: errors.New("injected apply failure"),
			onApply: func() {
				r.excludedCRDsMu.Lock()
				candidatesBeforeFail = len(r.excludedCRDs)
				r.excludedCRDsMu.Unlock()
			},
		})

		cc := buildSingletonCC(k8s.ClusterMode, ptr.To(true), &corev1beta1.ResourceSettings{
			Mode: corev1beta1.ResourceSettingsModeExclude,
			Resources: []corev1beta1.ResourceFilter{
				{Group: ptr.To(pubsubTopicSpec.Group), Kind: ptr.To(pubsubTopicSpec.Kind)},
			},
		})
		if err := c.Create(ctx, cc); err != nil {
			t.Fatalf("failed creating CC: %v", err)
		}

		_, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: controllers.ValidConfigConnectorNamespacedName})
		if err == nil || !strings.Contains(err.Error(), "injected apply failure") {
			t.Fatalf("expected injected apply failure from Reconcile, got: %v", err)
		}

		// Excluded candidates MUST have been populated before Apply failed, and cleared
		// by defer r.setExcludedCRDs(nil) when Reconcile exited.
		if candidatesBeforeFail != 1 {
			t.Errorf("expected 1 excluded candidate populated before Apply failure, got %d", candidatesBeforeFail)
		}
		if remaining := r.takeExcludedCRDs(); len(remaining) != 0 {
			t.Errorf("expected 0 excluded candidates lingering after failed Reconcile, got %d", len(remaining))
		}

		// AfterApply hook MUST NOT have run; excluded empty CRD MUST remain preserved.
		assertCRDExistsNotTerminating(ctx, t, c, pubsubTopicSpec.Name)
		mockRecorder.AssertNoEventWithReason("ConfigConnector", controllers.ValidConfigConnectorNamespacedName, k8s.CRDPruned)
	})

	t.Run("T8.4 ConfigConnector deletion finalizes cleanly with opt-in pruning enabled", func(t *testing.T) {
		ctx, cancel := context.WithCancel(envCtx)
		defer cancel()
		resetEnvTestCluster(ctx, t, c, allTestCRDSpecs...)

		repoPath := createTempChannelRepo(t, makeKCCCRD(storageBucketSpec), makeKCCCRD(pubsubTopicSpec))
		r, err := newReconciler(mgr, &ReconcilerOptions{RepoPath: repoPath})
		if err != nil {
			t.Fatalf("newReconciler failed: %v", err)
		}
		mockRecorder := testmocks.NewMockEventRecorder(t, mgr.GetScheme())
		r.recorder = mockRecorder

		cc := buildSingletonCC(k8s.ClusterMode, ptr.To(true), &corev1beta1.ResourceSettings{
			Mode: corev1beta1.ResourceSettingsModeInclude,
			Resources: []corev1beta1.ResourceFilter{
				{Group: ptr.To(storageBucketSpec.Group), Kind: ptr.To(storageBucketSpec.Kind)},
			},
		})
		if err := c.Create(ctx, cc); err != nil {
			t.Fatalf("failed creating CC: %v", err)
		}
		if _, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: controllers.ValidConfigConnectorNamespacedName}); err != nil {
			t.Fatalf("initial Reconcile failed: %v", err)
		}
		assertCRDExists(ctx, t, c, storageBucketSpec.Name)
		assertCRDDeleted(ctx, t, c, pubsubTopicSpec.Name)

		// Delete ConfigConnector and reconcile finalization.
		var latestCC corev1beta1.ConfigConnector
		if err := c.Get(ctx, controllers.ValidConfigConnectorNamespacedName, &latestCC); err != nil {
			t.Fatalf("failed getting CC: %v", err)
		}
		if err := c.Delete(ctx, &latestCC); err != nil {
			t.Fatalf("failed deleting CC: %v", err)
		}

		// Verify filterCRDsForResourceSettings and pruneUnusedCRDsHook are strict no-ops
		// when ConfigConnector has a non-zero DeletionTimestamp.
		deletingCC := latestCC.DeepCopy()
		now := metav1.Now()
		deletingCC.DeletionTimestamp = &now
		deletingManifest := buildCRDManifest(ctx, t, makeKCCCRD(storageBucketSpec), makeKCCCRD(pubsubTopicSpec))
		if err := r.filterCRDsForResourceSettings()(ctx, deletingCC, deletingManifest); err != nil {
			t.Fatalf("filterCRDsForResourceSettings on deleting CC failed: %v", err)
		}
		if len(r.takeExcludedCRDs()) != 0 {
			t.Fatalf("expected zero excluded candidates on deleting CC")
		}
		r.setExcludedCRDs([]crdPruningCandidate{{Name: storageBucketSpec.Name, Group: storageBucketSpec.Group, Kind: storageBucketSpec.Kind}})
		if err := (&pruneUnusedCRDsHook{r: r}).AfterApply(ctx, &declarative.ApplyOperation{Subject: deletingCC}); err != nil {
			t.Fatalf("AfterApply hook on deleting CC failed: %v", err)
		}
		assertCRDExists(ctx, t, c, storageBucketSpec.Name)

		mockRecorder.Reset()
		// Note: handleConfigConnectorLifecycle deletes remaining CRDs, removes the finalizer,
		// and sets m.Items = nil; KDP DirectApplier then returns "no objects passed to apply"
		// after finalization has already completed.
		if _, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: controllers.ValidConfigConnectorNamespacedName}); err != nil && !strings.Contains(err.Error(), "no objects passed to apply") {
			t.Fatalf("finalization Reconcile failed with unexpected error: %v", err)
		}

		// Remaining active CRD must be deleted and ConfigConnector object finalized (removed).
		assertCRDDeleted(ctx, t, c, storageBucketSpec.Name)
		var checkCC corev1beta1.ConfigConnector
		if err := c.Get(ctx, controllers.ValidConfigConnectorNamespacedName, &checkCC); !apierrors.IsNotFound(err) {
			t.Errorf("expected ConfigConnector to be finalized and deleted, got err=%v finalizers=%v", err, checkCC.Finalizers)
		}
		// Follow-up reconcile after ConfigConnector disappears returns nil cleanly.
		if _, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: controllers.ValidConfigConnectorNamespacedName}); err != nil {
			t.Fatalf("post-deletion Reconcile failed: %v", err)
		}
		mockRecorder.AssertNoEventWithReason("ConfigConnector", controllers.ValidConfigConnectorNamespacedName, k8s.CRDPruned)
		mockRecorder.AssertNoEventWithReason("ConfigConnector", controllers.ValidConfigConnectorNamespacedName, k8s.CRDPruningSkipped)
	})

	t.Run("T8.5a concurrent toggle uninstallUnusedCRDs true to false during Apply skips pruning", func(t *testing.T) {
		ctx, cancel := context.WithCancel(envCtx)
		defer cancel()
		resetEnvTestCluster(ctx, t, c, allTestCRDSpecs...)

		createCRDAndWait(ctx, t, c, makeKCCCRD(pubsubTopicSpec))
		createCRDAndWait(ctx, t, c, makeKCCCRD(bigQueryDatasetSpec))
		repoPath := createTempChannelRepo(t, makeKCCCRD(storageBucketSpec), makeKCCCRD(pubsubTopicSpec), makeKCCCRD(bigQueryDatasetSpec))

		mockRecorder := testmocks.NewMockEventRecorder(t, mgr.GetScheme())
		r := newTestReconcilerWithApplier(t, mgr, repoPath, mockRecorder, &mutatingApplier{
			delegate: applier.DefaultApplier,
			onApply: func(ctx context.Context) error {
				var liveCC corev1beta1.ConfigConnector
				if err := c.Get(ctx, controllers.ValidConfigConnectorNamespacedName, &liveCC); err != nil {
					return err
				}
				liveCC.Spec.Experiments.UninstallUnusedCRDs = ptr.To(false)
				return c.Update(ctx, &liveCC)
			},
		})

		cc := buildSingletonCC(k8s.ClusterMode, ptr.To(true), &corev1beta1.ResourceSettings{
			Mode: corev1beta1.ResourceSettingsModeInclude,
			Resources: []corev1beta1.ResourceFilter{
				{Group: ptr.To(storageBucketSpec.Group), Kind: ptr.To(storageBucketSpec.Kind)},
			},
		})
		if err := c.Create(ctx, cc); err != nil {
			t.Fatalf("failed creating CC: %v", err)
		}

		if _, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: controllers.ValidConfigConnectorNamespacedName}); err != nil {
			t.Fatalf("Reconcile failed: %v", err)
		}

		assertCRDExistsNotTerminating(ctx, t, c, storageBucketSpec.Name)
		assertCRDExistsNotTerminating(ctx, t, c, pubsubTopicSpec.Name)
		assertCRDExistsNotTerminating(ctx, t, c, bigQueryDatasetSpec.Name)
		mockRecorder.AssertNoEventWithReason("ConfigConnector", controllers.ValidConfigConnectorNamespacedName, k8s.CRDPruned)
		mockRecorder.AssertNoEventWithReason("ConfigConnector", controllers.ValidConfigConnectorNamespacedName, k8s.CRDPruningSkipped)
	})

	t.Run("T8.5b concurrent ConfigConnector resourceSettings update during Apply preserves re-enabled CRD", func(t *testing.T) {
		ctx, cancel := context.WithCancel(envCtx)
		defer cancel()
		resetEnvTestCluster(ctx, t, c, allTestCRDSpecs...)

		createCRDAndWait(ctx, t, c, makeKCCCRD(pubsubTopicSpec))
		createCRDAndWait(ctx, t, c, makeKCCCRD(bigQueryDatasetSpec))
		repoPath := createTempChannelRepo(t, makeKCCCRD(storageBucketSpec), makeKCCCRD(pubsubTopicSpec), makeKCCCRD(bigQueryDatasetSpec))

		mockRecorder := testmocks.NewMockEventRecorder(t, mgr.GetScheme())
		r := newTestReconcilerWithApplier(t, mgr, repoPath, mockRecorder, &mutatingApplier{
			delegate: applier.DefaultApplier,
			onApply: func(ctx context.Context) error {
				var liveCC corev1beta1.ConfigConnector
				if err := c.Get(ctx, controllers.ValidConfigConnectorNamespacedName, &liveCC); err != nil {
					return err
				}
				liveCC.Spec.Experiments.ResourceSettings.Resources = append(
					liveCC.Spec.Experiments.ResourceSettings.Resources,
					corev1beta1.ResourceFilter{Group: ptr.To(pubsubTopicSpec.Group), Kind: ptr.To(pubsubTopicSpec.Kind)},
				)
				return c.Update(ctx, &liveCC)
			},
		})

		cc := buildSingletonCC(k8s.ClusterMode, ptr.To(true), &corev1beta1.ResourceSettings{
			Mode: corev1beta1.ResourceSettingsModeInclude,
			Resources: []corev1beta1.ResourceFilter{
				{Group: ptr.To(storageBucketSpec.Group), Kind: ptr.To(storageBucketSpec.Kind)},
			},
		})
		if err := c.Create(ctx, cc); err != nil {
			t.Fatalf("failed creating CC: %v", err)
		}

		if _, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: controllers.ValidConfigConnectorNamespacedName}); err != nil {
			t.Fatalf("Reconcile failed: %v", err)
		}

		assertCRDExistsNotTerminating(ctx, t, c, storageBucketSpec.Name)
		assertCRDExistsNotTerminating(ctx, t, c, pubsubTopicSpec.Name)
		assertCRDDeleted(ctx, t, c, bigQueryDatasetSpec.Name)
		mockRecorder.AssertEventRecordedContaining("ConfigConnector", controllers.ValidConfigConnectorNamespacedName, corev1.EventTypeNormal, k8s.CRDPruned, bigQueryDatasetSpec.Name, bigQueryDatasetSpec.Kind)
		if count := mockRecorder.EventCountWithReason("ConfigConnector", controllers.ValidConfigConnectorNamespacedName, k8s.CRDPruned); count != 1 {
			t.Errorf("expected exactly 1 CRDPruned event (for BigQueryDataset only), got %d", count)
		}
	})

	t.Run("T8.5c_terminating concurrent ConfigConnector deletion setting DeletionTimestamp during Apply skips pruning", func(t *testing.T) {
		ctx, cancel := context.WithCancel(envCtx)
		defer cancel()
		resetEnvTestCluster(ctx, t, c, allTestCRDSpecs...)

		createCRDAndWait(ctx, t, c, makeKCCCRD(pubsubTopicSpec))
		repoPath := createTempChannelRepo(t, makeKCCCRD(storageBucketSpec), makeKCCCRD(pubsubTopicSpec))

		mockRecorder := testmocks.NewMockEventRecorder(t, mgr.GetScheme())
		r := newTestReconcilerWithApplier(t, mgr, repoPath, mockRecorder, &mutatingApplier{
			delegate: applier.DefaultApplier,
			onApply: func(ctx context.Context) error {
				var liveCC corev1beta1.ConfigConnector
				if err := c.Get(ctx, controllers.ValidConfigConnectorNamespacedName, &liveCC); err != nil {
					return err
				}
				if len(liveCC.Finalizers) == 0 {
					return errors.New("expected operator finalizer on live ConfigConnector before deletion")
				}
				if err := c.Delete(ctx, &liveCC); err != nil {
					return err
				}
				var checkCC corev1beta1.ConfigConnector
				if err := c.Get(ctx, controllers.ValidConfigConnectorNamespacedName, &checkCC); err != nil {
					return err
				}
				if checkCC.DeletionTimestamp.IsZero() {
					return errors.New("expected non-zero DeletionTimestamp on terminating ConfigConnector")
				}
				return nil
			},
		})

		cc := buildSingletonCC(k8s.ClusterMode, ptr.To(true), &corev1beta1.ResourceSettings{
			Mode: corev1beta1.ResourceSettingsModeExclude,
			Resources: []corev1beta1.ResourceFilter{
				{Group: ptr.To(pubsubTopicSpec.Group), Kind: ptr.To(pubsubTopicSpec.Kind)},
			},
		})
		if err := c.Create(ctx, cc); err != nil {
			t.Fatalf("failed creating CC: %v", err)
		}

		if _, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: controllers.ValidConfigConnectorNamespacedName}); err != nil {
			t.Fatalf("Reconcile failed: %v", err)
		}

		assertCRDExistsNotTerminating(ctx, t, c, pubsubTopicSpec.Name)
		mockRecorder.AssertNoEventWithReason("ConfigConnector", controllers.ValidConfigConnectorNamespacedName, k8s.CRDPruned)
		mockRecorder.AssertNoEventWithReason("ConfigConnector", controllers.ValidConfigConnectorNamespacedName, k8s.CRDPruningSkipped)
	})

	t.Run("T8.5c_not_found concurrent ConfigConnector removal during Apply skips pruning cleanly", func(t *testing.T) {
		ctx, cancel := context.WithCancel(envCtx)
		defer cancel()
		resetEnvTestCluster(ctx, t, c, allTestCRDSpecs...)

		createCRDAndWait(ctx, t, c, makeKCCCRD(pubsubTopicSpec))
		repoPath := createTempChannelRepo(t, makeKCCCRD(storageBucketSpec), makeKCCCRD(pubsubTopicSpec))

		mockRecorder := testmocks.NewMockEventRecorder(t, mgr.GetScheme())
		r := newTestReconcilerWithApplier(t, mgr, repoPath, mockRecorder, &mutatingApplier{
			delegate: applier.DefaultApplier,
			onApply: func(ctx context.Context) error {
				var liveCC corev1beta1.ConfigConnector
				if err := c.Get(ctx, controllers.ValidConfigConnectorNamespacedName, &liveCC); err != nil {
					return err
				}
				liveCC.Finalizers = nil
				if err := c.Update(ctx, &liveCC); err != nil {
					return err
				}
				if err := c.Delete(ctx, &liveCC); err != nil {
					return err
				}
				return wait.PollUntilContextTimeout(ctx, 25*time.Millisecond, 10*time.Second, true, func(ctx context.Context) (bool, error) {
					var checkCC corev1beta1.ConfigConnector
					return apierrors.IsNotFound(c.Get(ctx, controllers.ValidConfigConnectorNamespacedName, &checkCC)), nil
				})
			},
		})

		cc := buildSingletonCC(k8s.ClusterMode, ptr.To(true), &corev1beta1.ResourceSettings{
			Mode: corev1beta1.ResourceSettingsModeExclude,
			Resources: []corev1beta1.ResourceFilter{
				{Group: ptr.To(pubsubTopicSpec.Group), Kind: ptr.To(pubsubTopicSpec.Kind)},
			},
		})
		if err := c.Create(ctx, cc); err != nil {
			t.Fatalf("failed creating CC: %v", err)
		}

		if _, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: controllers.ValidConfigConnectorNamespacedName}); err != nil {
			t.Fatalf("Reconcile failed: %v", err)
		}

		assertCRDExistsNotTerminating(ctx, t, c, pubsubTopicSpec.Name)
		mockRecorder.AssertNoEventWithReason("ConfigConnector", controllers.ValidConfigConnectorNamespacedName, k8s.CRDPruned)
		mockRecorder.AssertNoEventWithReason("ConfigConnector", controllers.ValidConfigConnectorNamespacedName, k8s.CRDPruningSkipped)
	})

	t.Run("T8.5d concurrent ConfigConnector mode switch cluster to namespaced during Apply honors active CCC union", func(t *testing.T) {
		ctx, cancel := context.WithCancel(envCtx)
		defer cancel()
		resetEnvTestCluster(ctx, t, c, allTestCRDSpecs...)

		testcontroller.EnsureNamespaceExists(c, "ns-a")
		ccc := buildCCC("ns-a", &corev1beta1.ResourceSettings{
			Mode: corev1beta1.ResourceSettingsModeInclude,
			Resources: []corev1beta1.ResourceFilter{
				{Group: ptr.To(pubsubTopicSpec.Group), Kind: ptr.To(pubsubTopicSpec.Kind)},
			},
		})
		if err := c.Create(ctx, ccc); err != nil {
			t.Fatalf("failed creating CCC: %v", err)
		}

		createCRDAndWait(ctx, t, c, makeKCCCRD(pubsubTopicSpec))
		createCRDAndWait(ctx, t, c, makeKCCCRD(bigQueryDatasetSpec))
		repoPath := createTempChannelRepo(t, makeKCCCRD(storageBucketSpec), makeKCCCRD(pubsubTopicSpec), makeKCCCRD(bigQueryDatasetSpec))

		mockRecorder := testmocks.NewMockEventRecorder(t, mgr.GetScheme())
		r := newTestReconcilerWithApplier(t, mgr, repoPath, mockRecorder, &mutatingApplier{
			delegate: applier.DefaultApplier,
			onApply: func(ctx context.Context) error {
				var liveCC corev1beta1.ConfigConnector
				if err := c.Get(ctx, controllers.ValidConfigConnectorNamespacedName, &liveCC); err != nil {
					return err
				}
				liveCC.Spec.Mode = k8s.NamespacedMode
				liveCC.Spec.GoogleServiceAccount = ""
				return c.Update(ctx, &liveCC)
			},
		})

		cc := buildSingletonCC(k8s.ClusterMode, ptr.To(true), &corev1beta1.ResourceSettings{
			Mode: corev1beta1.ResourceSettingsModeInclude,
			Resources: []corev1beta1.ResourceFilter{
				{Group: ptr.To(storageBucketSpec.Group), Kind: ptr.To(storageBucketSpec.Kind)},
			},
		})
		if err := c.Create(ctx, cc); err != nil {
			t.Fatalf("failed creating CC: %v", err)
		}

		if _, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: controllers.ValidConfigConnectorNamespacedName}); err != nil {
			t.Fatalf("Reconcile failed: %v", err)
		}

		assertCRDExistsNotTerminating(ctx, t, c, storageBucketSpec.Name)
		assertCRDExistsNotTerminating(ctx, t, c, pubsubTopicSpec.Name)
		assertCRDDeleted(ctx, t, c, bigQueryDatasetSpec.Name)
		mockRecorder.AssertEventRecordedContaining("ConfigConnector", controllers.ValidConfigConnectorNamespacedName, corev1.EventTypeNormal, k8s.CRDPruned, bigQueryDatasetSpec.Name, bigQueryDatasetSpec.Kind)
		if count := mockRecorder.EventCountWithReason("ConfigConnector", controllers.ValidConfigConnectorNamespacedName, k8s.CRDPruned); count != 1 {
			t.Errorf("expected exactly 1 CRDPruned event (for BigQueryDataset only), got %d", count)
		}
	})

	t.Run("T8.5e concurrent ConfigConnectorContext creation during Apply preserves newly included CRD", func(t *testing.T) {
		ctx, cancel := context.WithCancel(envCtx)
		defer cancel()
		resetEnvTestCluster(ctx, t, c, allTestCRDSpecs...)

		testcontroller.EnsureNamespaceExists(c, "ns-a")
		createCRDAndWait(ctx, t, c, makeKCCCRD(pubsubTopicSpec))
		createCRDAndWait(ctx, t, c, makeKCCCRD(bigQueryDatasetSpec))
		repoPath := createTempChannelRepo(t, makeKCCCRD(storageBucketSpec), makeKCCCRD(pubsubTopicSpec), makeKCCCRD(bigQueryDatasetSpec))

		mockRecorder := testmocks.NewMockEventRecorder(t, mgr.GetScheme())
		r := newTestReconcilerWithApplier(t, mgr, repoPath, mockRecorder, &mutatingApplier{
			delegate: applier.DefaultApplier,
			onApply: func(ctx context.Context) error {
				ccc := buildCCC("ns-a", &corev1beta1.ResourceSettings{
					Mode: corev1beta1.ResourceSettingsModeInclude,
					Resources: []corev1beta1.ResourceFilter{
						{Group: ptr.To(pubsubTopicSpec.Group), Kind: ptr.To(pubsubTopicSpec.Kind)},
					},
				})
				return c.Create(ctx, ccc)
			},
		})

		cc := buildSingletonCC(k8s.NamespacedMode, ptr.To(true), &corev1beta1.ResourceSettings{
			Mode: corev1beta1.ResourceSettingsModeInclude,
			Resources: []corev1beta1.ResourceFilter{
				{Group: ptr.To(storageBucketSpec.Group), Kind: ptr.To(storageBucketSpec.Kind)},
			},
		})
		if err := c.Create(ctx, cc); err != nil {
			t.Fatalf("failed creating CC: %v", err)
		}

		if _, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: controllers.ValidConfigConnectorNamespacedName}); err != nil {
			t.Fatalf("Reconcile failed: %v", err)
		}

		assertCRDExistsNotTerminating(ctx, t, c, storageBucketSpec.Name)
		assertCRDExistsNotTerminating(ctx, t, c, pubsubTopicSpec.Name)
		assertCRDDeleted(ctx, t, c, bigQueryDatasetSpec.Name)
		mockRecorder.AssertEventRecordedContaining("ConfigConnector", controllers.ValidConfigConnectorNamespacedName, corev1.EventTypeNormal, k8s.CRDPruned, bigQueryDatasetSpec.Name, bigQueryDatasetSpec.Kind)
		if count := mockRecorder.EventCountWithReason("ConfigConnector", controllers.ValidConfigConnectorNamespacedName, k8s.CRDPruned); count != 1 {
			t.Errorf("expected exactly 1 CRDPruned event (for BigQueryDataset only), got %d", count)
		}
	})
}
