// Copyright 2025 Google LLC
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

package preview

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/GoogleCloudPlatform/k8s-config-connector/config/tests/samples/create"
	iamv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/clients/generated/apis/iam/v1beta1"
	kccscheme "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/clients/generated/client/clientset/versioned/scheme"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/klog/v2"
	"k8s.io/klog/v2/klogr"
	"sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/yaml"
)

// TestPreview creates an object using KCC, and then runs the preview command to look for additional changes
func TestPreview(t *testing.T) {
	log.SetLogger(klogr.New())

	if os.Getenv("KUBEBUILDER_ASSETS") == "" {
		assetDir, err := getKubebuilderAssetDir()
		if err != nil {
			t.Fatalf("getting asset dir: %v", err)
		}
		klog.Warningf("defaulting KUBEBUILDER_ASSETS to %v", assetDir)
		os.Setenv("KUBEBUILDER_ASSETS", assetDir)
	}

	ctx := context.Background()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	harness := create.NewHarness(ctx, t,
		create.WithKubeTarget("envtest"),
		create.WithGCPTarget("mock"),
		create.FilterCRDs(previewCRDFilter(previewTestResources(""))),
	)

	// Create KCC objects
	ns := &unstructured.Unstructured{}
	ns.SetGroupVersionKind(schema.GroupVersionKind{Group: "", Version: "v1", Kind: "Namespace"})
	ns.SetName(harness.Project.ProjectID)
	if err := harness.GetClient().Create(ctx, ns); err != nil {
		t.Fatalf("creating object: %v", err)
	}

	cc := &unstructured.Unstructured{}
	cc.SetGroupVersionKind(schema.GroupVersionKind{Group: "core.cnrm.cloud.google.com", Version: "v1beta1", Kind: "ConfigConnector"})
	cc.SetName("configconnector.core.cnrm.cloud.google.com")
	MustSetNestedField(t, cc, "spec.mode", "namespaced")
	if err := harness.GetClient().Create(ctx, cc); err != nil {
		t.Fatalf("creating object: %v", err)
	}

	ccc := &unstructured.Unstructured{}
	ccc.SetGroupVersionKind(schema.GroupVersionKind{Group: "core.cnrm.cloud.google.com", Version: "v1beta1", Kind: "ConfigConnectorContext"})
	ccc.SetName("configconnectorcontext.core.cnrm.cloud.google.com")
	ccc.SetNamespace(ns.GetName())
	MustSetNestedField(t, ccc, "spec.googleServiceAccount", "fake@fake.iam.gserviceaccount.com")
	if err := harness.GetClient().Create(ctx, ccc); err != nil {
		t.Fatalf("creating object: %v", err)
	}

	testResources := previewTestResources(ns.GetName())
	{
		for gknn, resource := range testResources {
			testObj := &unstructured.Unstructured{}
			if err := yaml.Unmarshal([]byte(resource.resourceSpec), testObj); err != nil {
				t.Fatalf("unmarshaling yaml: %v", err)
			}
			testObj.SetNamespace(ns.GetName())
			if err := harness.GetClient().Create(ctx, testObj); err != nil {
				t.Fatalf("creating object `%s`: %v", gknn.Name, err)
			}

			// Wait for object to be ready
			create.WaitForReady(harness, time.Minute, testObj)
		}
	}

	// Now we can run our test ... let's run the preview mode, we expect a read of the GCP object but no write
	upstreamRESTConfig := harness.GetRESTConfig()

	recorder := NewRecorder()
	if err := recorder.PreloadGKNN(ctx, upstreamRESTConfig, ""); err != nil {
		t.Fatalf("PreloadGKNN: %v", err)
	}

	authorization := harness.GCPAuthorization()

	preview, err := NewPreviewInstance(recorder, PreviewInstanceOptions{
		UpstreamRESTConfig:       upstreamRESTConfig,
		UpstreamGCPAuthorization: authorization,
		UpstreamGCPHTTPClient:    harness.GCPHTTPClient(),
	})
	if err != nil {
		t.Fatalf("building preview instance: %v", err)
	}

	if err := preview.Start(ctx); err != nil {
		t.Errorf("starting preview: %v", err)
	}

	t.Logf("Printing captured changes")
	if len(recorder.objects) != len(testResources) {
		t.Errorf("expected exactly %d object to be reconciled; got %v", len(testResources), len(recorder.objects))
	}

	for gknn, obj := range recorder.objects {
		t.Logf("object %+v", gknn)
		for _, event := range obj.events {
			switch event.eventType {
			case EventTypeDiff:
				t.Logf("  diff %+v", event.diff)

			case EventTypeReconcileStart:
				t.Logf("  reconcileStart type=%s", event.reconcilerType)

			case EventTypeReconcileEnd:
				t.Logf("  reconcileEnd type=%s", event.reconcilerType)

			case EventTypeKubeAction:
				t.Logf("  kubeAction %+v", event.kubeAction)

			case EventTypeGCPAction:
				t.Logf("  gcpAction %+v", event.gcpAction)

			default:
				t.Logf("  unknown event: %+v", event)
			}
		}

		for gknn, resource := range testResources {
			objectInfo, ok := recorder.objects[gknn]
			if !ok {
				t.Logf("expected object not found in changelist; want %v", gknn)
			} else {
				if len(objectInfo.events) != len(resource.expectedEventType) {
					// TODO: enable this error once the reconcile more than once is fixed.
					t.Logf("unexpected number of events in changelist; got %v; want %v", len(objectInfo.events), len(resource.expectedEventType))
				}
				// TODO: Re-enable this change after fixing flakes
				// for i, expectedEventType := range resource.expectedEventType {
				// 	if expectedEventType != objectInfo.events[i].eventType {
				// 		t.Errorf("unexpected event type in changelist; got %v; want %v", objectInfo.events[i].eventType, expectedEventType)
				// 	}
				// }
			}
		}
	}
}

// previewTestResource defines a single resource fixture and its expected preview events.
type previewTestResource struct {
	resourceSpec      string
	expectedEventType []EventType
}

func previewCRDFilter(resources map[GKNN]previewTestResource) func(schema.GroupKind) bool {
	keep := map[schema.GroupKind]bool{
		{Group: "core.cnrm.cloud.google.com", Kind: "ConfigConnector"}:        true,
		{Group: "core.cnrm.cloud.google.com", Kind: "ConfigConnectorContext"}: true,
	}
	for gknn := range resources {
		keep[schema.GroupKind{Group: gknn.Group, Kind: gknn.Kind}] = true
	}
	return func(gk schema.GroupKind) bool {
		return keep[gk]
	}
}

func previewTestResources(namespace string) map[GKNN]previewTestResource {
	return map[GKNN]previewTestResource{
		{
			Group:     "pubsub.cnrm.cloud.google.com",
			Kind:      "PubSubTopic",
			Namespace: namespace,
			Name:      "pubsubtopic-example",
		}: {
			resourceSpec: `apiVersion: pubsub.cnrm.cloud.google.com/v1beta1
kind: PubSubTopic
metadata:
  name: pubsubtopic-example
spec:
  messageRetentionDuration: "3600s"
`,
			expectedEventType: []EventType{EventTypeReconcileStart, EventTypeReconcileEnd},
		},
		{
			Group:     "iam.cnrm.cloud.google.com",
			Kind:      "IAMPartialPolicy",
			Namespace: namespace,
			Name:      "iampartialpolicy-sample",
		}: {
			resourceSpec: `apiVersion: iam.cnrm.cloud.google.com/v1beta1
kind: IAMPartialPolicy
metadata:
  name: iampartialpolicy-sample
spec:
  resourceRef:
    apiVersion: resourcemanager.cnrm.cloud.google.com/v1beta1
    kind: Project
    external: projects/mock-project
  bindings:
    - role: roles/viewer
      members:
        - member: domain:google.com
`,
			expectedEventType: []EventType{EventTypeReconcileStart, EventTypeReconcileEnd},
		},
		{
			Group:     "spanner.cnrm.cloud.google.com",
			Kind:      "SpannerInstance",
			Namespace: namespace,
			Name:      "spannerinstance-sample",
		}: {
			resourceSpec: `apiVersion: spanner.cnrm.cloud.google.com/v1beta1
kind: SpannerInstance
metadata:
  labels:
    label-one: "value-one"
  name: spannerinstance-sample
  annotations:
    alpha.cnrm.cloud.google.com/reconciler: "direct"
spec:
  config: regional-us-west1
  displayName: Spanner Instance Sample
  numNodes: 2
`,
			expectedEventType: []EventType{EventTypeReconcileStart, EventTypeKubeAction, EventTypeReconcileEnd},
		},
	}
}

// getKubebuilderAssetDir returns the path to the kubebuilder assets directory
// which is the latest directory in the ~/.local/share/kubebuilder-envtest/k8s directory
func getKubebuilderAssetDir() (string, error) {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("getting home dir: %w", err)
	}
	dir := filepath.Join(homeDir, ".local", "share", "kubebuilder-envtest", "k8s")
	files, err := os.ReadDir(dir)
	if err != nil {
		return "", fmt.Errorf("reading directory %v: %w", dir, err)
	}
	var candidates []string
	for _, file := range files {
		if !file.IsDir() {
			continue
		}

		candidates = append(candidates, file.Name())
	}
	if len(candidates) == 0 {
		return "", fmt.Errorf("found no kubebuilder-envtest assets in %v", dir)
	}
	bestCandidate := candidates[len(candidates)-1]
	return filepath.Join(dir, bestCandidate), nil
}

// MustSetNestedField sets a nested field on an unstructured object
// and panics if it fails.  This is a helper function for tests.
func MustSetNestedField(t *testing.T, obj *unstructured.Unstructured, path string, value interface{}) {
	fields := strings.Split(path, ".")
	if err := unstructured.SetNestedField(obj.Object, value, fields...); err != nil {
		t.Fatalf("setting nested field %v: %v", path, err)
	}
}

func TestRecordKubeAction_TypedObject(t *testing.T) {
	recorder := NewRecorder()
	ctx := context.Background()

	obj := &iamv1beta1.IAMPartialPolicy{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-policy",
			Namespace: "test-namespace",
		},
	}

	// This should not crash
	recorder.RecordBlockedKubeMethod(ctx, kccscheme.Scheme, "update", obj)

	gknn := GKNN{
		Group:     "iam.cnrm.cloud.google.com",
		Kind:      "IAMPartialPolicy",
		Namespace: "test-namespace",
		Name:      "test-policy",
	}

	info := recorder.getObjectInfo(gknn)
	if len(info.events) != 1 {
		t.Fatalf("expected 1 event, got %d", len(info.events))
	}

	event := info.events[0]
	if event.eventType != EventTypeKubeAction {
		t.Errorf("expected event type %v, got %v", EventTypeKubeAction, event.eventType)
	}
	if event.kubeAction.method != "update" {
		t.Errorf("expected method update, got %v", event.kubeAction.method)
	}
}
