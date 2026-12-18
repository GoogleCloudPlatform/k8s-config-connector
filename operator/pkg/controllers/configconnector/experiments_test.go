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
	"strings"
	"testing"

	corev1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/operator/pkg/apis/core/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/operator/pkg/controllers"
	"github.com/GoogleCloudPlatform/k8s-config-connector/operator/pkg/k8s"
	testcontroller "github.com/GoogleCloudPlatform/k8s-config-connector/operator/pkg/test/controller"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/util/intstr"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/kubebuilder-declarative-pattern/pkg/patterns/declarative/pkg/manifest"
)

func TestApplyMultiClusterLeaderElection(t *testing.T) {
	ctx := context.Background()

	// Helper to get manifest objects
	getManifests := func(t *testing.T) *manifest.Objects {
		return testcontroller.ParseObjects(ctx, t, testcontroller.ClusterModeComponents)
	}

	tests := []struct {
		name          string
		cc            *corev1beta1.ConfigConnector
		expectEnabled bool
	}{
		{
			name: "experiments nil",
			cc: &corev1beta1.ConfigConnector{
				Spec: corev1beta1.ConfigConnectorSpec{
					Experiments: nil,
				},
			},
			expectEnabled: false,
		},
		{
			name: "multicluster lease nil",
			cc: &corev1beta1.ConfigConnector{
				Spec: corev1beta1.ConfigConnectorSpec{
					Experiments: &corev1beta1.CCExperiments{
						MultiClusterLease: nil,
					},
				},
			},
			expectEnabled: false,
		},
		{
			name: "multicluster lease set",
			cc: &corev1beta1.ConfigConnector{
				Spec: corev1beta1.ConfigConnectorSpec{
					Experiments: &corev1beta1.CCExperiments{
						MultiClusterLease: &corev1beta1.MultiClusterLeaseSpec{
							LeaseName:  "foo",
							Namespace:  "bar",
							GKECluster: &corev1beta1.GKECluster{Project: "my-project", Location: "us-central1", Name: "baz"},
						},
					},
				},
			},
			expectEnabled: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			m := getManifests(t)
			r := &Reconciler{} // minimal reconciler, methods used don't access fields

			if err := r.applyExperiments(ctx, tc.cc, m); err != nil {
				t.Fatalf("applyExperiments failed: %v", err)
			}

			foundStatefulSet := false
			for _, item := range m.Items {
				if IsControllerManagerStatefulSet(item) {
					foundStatefulSet = true

					// Check args
					foundLeaderElectionArg := false
					foundSyncerArg := false
					err := item.MutateContainers(func(container map[string]interface{}) error {
						name, _, _ := unstructured.NestedString(container, "name")
						if name != "manager" {
							return nil
						}
						args, _, _ := unstructured.NestedStringSlice(container, "args")
						for _, arg := range args {
							if arg == "--leader-election-type=multicluster" {
								foundLeaderElectionArg = true
							}
							if arg == "--syncing-mode=pull" {
								foundSyncerArg = true
							}
						}
						return nil
					})
					if err != nil {
						t.Fatalf("MutateContainers failed: %v", err)
					}

					if tc.expectEnabled {
						if !foundLeaderElectionArg {
							t.Errorf("expected --leader-election-type=multicluster arg, but not found")
						}
						if !foundSyncerArg {
							t.Errorf("expected --syncing-mode=pull arg, but not found")
						}
					}
					if !tc.expectEnabled {
						if foundLeaderElectionArg {
							t.Errorf("did not expect --leader-election-type=multicluster arg, but found")
						}
						if foundSyncerArg {
							t.Errorf("did not expect --syncing-mode=pull arg, but found")
						}
					}

					// Check annotation
					annotations := item.UnstructuredObject().GetAnnotations()
					// Check template annotations
					templateAnnotations, _, _ := unstructured.NestedStringMap(item.UnstructuredObject().Object, "spec", "template", "metadata", "annotations")

					if tc.expectEnabled {
						if val, ok := templateAnnotations["cnrm.cloud.google.com/lease-name"]; !ok || val != "foo" {
							t.Errorf("expected pod template annotation cnrm.cloud.google.com/lease-name to be 'foo', got '%s'", val)
						}
						if val, ok := templateAnnotations["cnrm.cloud.google.com/lease-namespace"]; !ok || val != "bar" {
							t.Errorf("expected pod template annotation cnrm.cloud.google.com/lease-namespace to be 'bar', got '%s'", val)
						}
						wantIdentity := "projects/my-project/locations/us-central1/clusters/baz"
						if val, ok := templateAnnotations["cnrm.cloud.google.com/lease-identity"]; !ok || val != wantIdentity {
							t.Errorf("expected pod template annotation cnrm.cloud.google.com/lease-identity to be %q, got %q", wantIdentity, val)
						}
					} else {
						if _, ok := templateAnnotations["cnrm.cloud.google.com/lease-name"]; ok {
							t.Errorf("did not expect pod template annotation cnrm.cloud.google.com/lease-name")
						}
					}

					// Log annotations for debugging
					t.Logf("StatefulSet Annotations: %v", annotations)
					t.Logf("Pod Template Annotations: %v", templateAnnotations)
				}
			}
			if !foundStatefulSet {
				t.Fatalf("StatefulSet not found in manifest")
			}
		})
	}
}

// A ConfigConnector stored before gkeCluster existed still carries clusterCandidateIdentity and
// no gkeCluster. The operator reports it instead of deploying a manager with a bad identity.
func TestApplyExperimentsRejectsLegacyMultiClusterLease(t *testing.T) {
	ctx := context.Background()
	r := &Reconciler{}
	cc := &corev1beta1.ConfigConnector{
		Spec: corev1beta1.ConfigConnectorSpec{
			Experiments: &corev1beta1.CCExperiments{
				MultiClusterLease: &corev1beta1.MultiClusterLeaseSpec{
					LeaseName:                "foo",
					Namespace:                "bar",
					ClusterCandidateIdentity: "baz",
				},
			},
		},
	}
	err := r.applyExperiments(ctx, cc, testcontroller.ParseObjects(ctx, t, testcontroller.ClusterModeComponents))
	if want := "clusterCandidateIdentity is no longer supported"; err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("applyExperiments() error = %v, want an error containing %q", err, want)
	}
}

func TestApplyResourceSettingsConfigHash(t *testing.T) {
	ctx := context.Background()
	r := &Reconciler{}
	m := testcontroller.ParseObjects(ctx, t, testcontroller.ClusterModeComponents)

	ccWithSettings := &corev1beta1.ConfigConnector{
		Spec: corev1beta1.ConfigConnectorSpec{
			Experiments: &corev1beta1.CCExperiments{
				ResourceSettings: &corev1beta1.ResourceSettings{
					Mode: corev1beta1.ResourceSettingsModeExclude,
					Resources: []corev1beta1.ResourceFilter{
						{Group: ptr.To("storage.cnrm.cloud.google.com"), Kind: ptr.To("StorageBucket")},
					},
				},
			},
		},
	}

	if err := r.applyExperiments(ctx, ccWithSettings, m); err != nil {
		t.Fatalf("applyExperiments failed: %v", err)
	}

	expectedHash := controllers.ComputeCCConfigHash(ccWithSettings)
	for _, item := range m.Items {
		if IsControllerManagerStatefulSet(item) {
			templateAnnotations, _, _ := unstructured.NestedStringMap(item.UnstructuredObject().Object, "spec", "template", "metadata", "annotations")
			if got := templateAnnotations[k8s.CCConfigHashAnnotation]; got != expectedHash {
				t.Errorf("expected pod template annotation %s=%q, got %q", k8s.CCConfigHashAnnotation, expectedHash, got)
			}
		}
	}

	// Removing ResourceSettings should remove the cc-config-hash annotation
	ccWithoutSettings := &corev1beta1.ConfigConnector{}
	if err := r.applyExperiments(ctx, ccWithoutSettings, m); err != nil {
		t.Fatalf("applyExperiments failed: %v", err)
	}
	for _, item := range m.Items {
		if IsControllerManagerStatefulSet(item) {
			templateAnnotations, _, _ := unstructured.NestedStringMap(item.UnstructuredObject().Object, "spec", "template", "metadata", "annotations")
			if _, exists := templateAnnotations[k8s.CCConfigHashAnnotation]; exists {
				t.Errorf("expected pod template annotation %s to be removed", k8s.CCConfigHashAnnotation)
			}
		}
	}
}

func TestApplyMultiClusterLeaseLeaderEndpointTypeConfigHash(t *testing.T) {
	ctx := context.Background()
	r := &Reconciler{}

	ccDefault := &corev1beta1.ConfigConnector{
		Spec: corev1beta1.ConfigConnectorSpec{
			Experiments: &corev1beta1.CCExperiments{
				MultiClusterLease: &corev1beta1.MultiClusterLeaseSpec{
					LeaseName: "test-lease",
					Namespace: "cnrm-system",
					GKECluster: &corev1beta1.GKECluster{
						Project:  "test-project",
						Location: "us-central1",
						Name:     "test-cluster",
					},
					LeaderEndpointType: corev1beta1.LeaderEndpointTypeDefault,
				},
			},
		},
	}

	mDefault := testcontroller.ParseObjects(ctx, t, testcontroller.ClusterModeComponents)
	if err := r.applyExperiments(ctx, ccDefault, mDefault); err != nil {
		t.Fatalf("applyExperiments failed: %v", err)
	}

	var hashDefault string
	foundSts := false
	for _, item := range mDefault.Items {
		if IsControllerManagerStatefulSet(item) {
			foundSts = true
			templateAnnotations, _, _ := unstructured.NestedStringMap(item.UnstructuredObject().Object, "spec", "template", "metadata", "annotations")
			hashDefault = templateAnnotations[k8s.CCConfigHashAnnotation]
		}
	}
	if !foundSts {
		t.Fatal("expected controller-manager StatefulSet in manifests")
	}
	if hashDefault == "" {
		t.Fatal("expected non-empty cc-config-hash annotation")
	}

	ccPrivateIP := ccDefault.DeepCopy()
	ccPrivateIP.Spec.Experiments.MultiClusterLease.LeaderEndpointType = corev1beta1.LeaderEndpointTypePrivateIP

	mPrivateIP := testcontroller.ParseObjects(ctx, t, testcontroller.ClusterModeComponents)
	if err := r.applyExperiments(ctx, ccPrivateIP, mPrivateIP); err != nil {
		t.Fatalf("applyExperiments failed: %v", err)
	}

	var hashPrivateIP string
	for _, item := range mPrivateIP.Items {
		if IsControllerManagerStatefulSet(item) {
			templateAnnotations, _, _ := unstructured.NestedStringMap(item.UnstructuredObject().Object, "spec", "template", "metadata", "annotations")
			hashPrivateIP = templateAnnotations[k8s.CCConfigHashAnnotation]
		}
	}
	if hashPrivateIP == "" {
		t.Fatal("expected non-empty cc-config-hash annotation after change")
	}
	if hashDefault == hashPrivateIP {
		t.Errorf("expected cc-config-hash to change when leaderEndpointType changes, but both are %q", hashDefault)
	}

	// Removing MultiClusterLease should remove cc-config-hash annotation when no other CC experiments are set
	ccWithoutLease := &corev1beta1.ConfigConnector{}
	mWithoutLease := testcontroller.ParseObjects(ctx, t, testcontroller.ClusterModeComponents)
	if err := r.applyExperiments(ctx, ccWithoutLease, mWithoutLease); err != nil {
		t.Fatalf("applyExperiments failed: %v", err)
	}
	for _, item := range mWithoutLease.Items {
		if IsControllerManagerStatefulSet(item) {
			templateAnnotations, _, _ := unstructured.NestedStringMap(item.UnstructuredObject().Object, "spec", "template", "metadata", "annotations")
			if _, exists := templateAnnotations[k8s.CCConfigHashAnnotation]; exists {
				t.Errorf("expected pod template annotation %s to be removed when MultiClusterLease is nil", k8s.CCConfigHashAnnotation)
			}
		}
	}
}

func TestApplyExperiments_RolloutStrategyValidation(t *testing.T) {
	ctx := context.Background()
	r := &Reconciler{}

	validClusterCC := &corev1beta1.ConfigConnector{
		Spec: corev1beta1.ConfigConnectorSpec{
			Mode: k8s.ClusterMode,
			Experiments: &corev1beta1.CCExperiments{
				RolloutStrategy: &corev1beta1.RolloutStrategy{
					MaxUnavailable: ptr.To(intstr.FromString("25%")),
				},
			},
		},
	}
	mValid := testcontroller.ParseObjects(ctx, t, testcontroller.ClusterModeComponents)
	if err := r.applyExperiments(ctx, validClusterCC, mValid); err != nil {
		t.Fatalf("expected valid rolloutStrategy in cluster mode to succeed, got error: %v", err)
	}
	for _, item := range mValid.Items {
		if IsControllerManagerStatefulSet(item) {
			templateAnnotations, _, _ := unstructured.NestedStringMap(item.UnstructuredObject().Object, "spec", "template", "metadata", "annotations")
			if _, exists := templateAnnotations[k8s.CCConfigHashAnnotation]; exists {
				t.Errorf("expected rolloutStrategy alone not to set %s annotation", k8s.CCConfigHashAnnotation)
			}
		}
	}

	invalidClusterCC := &corev1beta1.ConfigConnector{
		Spec: corev1beta1.ConfigConnectorSpec{
			Mode: k8s.ClusterMode,
			Experiments: &corev1beta1.CCExperiments{
				RolloutStrategy: &corev1beta1.RolloutStrategy{
					MaxUnavailable: ptr.To(intstr.FromInt32(0)),
				},
			},
		},
	}
	mInvalid := testcontroller.ParseObjects(ctx, t, testcontroller.ClusterModeComponents)
	if err := r.applyExperiments(ctx, invalidClusterCC, mInvalid); err == nil {
		t.Fatalf("expected invalid rolloutStrategy (maxUnavailable=0) in cluster mode to fail, got nil")
	}

	invalidNamespacedCC := &corev1beta1.ConfigConnector{
		Spec: corev1beta1.ConfigConnectorSpec{
			Mode: k8s.NamespacedMode,
			Experiments: &corev1beta1.CCExperiments{
				RolloutStrategy: &corev1beta1.RolloutStrategy{
					MaxUnavailable: ptr.To(intstr.FromString("101%")),
				},
			},
		},
	}
	mInvalidNamespaced := testcontroller.ParseObjects(ctx, t, testcontroller.ClusterModeComponents)
	if err := r.applyExperiments(ctx, invalidNamespacedCC, mInvalidNamespaced); err == nil {
		t.Fatalf("expected invalid rolloutStrategy (maxUnavailable=101%%) in namespaced mode to fail, got nil")
	}

	// During deletion, skip RolloutStrategy validation so uninstall is never blocked.
	now := metav1.Now()
	deletingInvalidCC := invalidNamespacedCC.DeepCopy()
	deletingInvalidCC.DeletionTimestamp = &now
	mDeleting := testcontroller.ParseObjects(ctx, t, testcontroller.ClusterModeComponents)
	if err := r.applyExperiments(ctx, deletingInvalidCC, mDeleting); err != nil {
		t.Fatalf("expected deleting ConfigConnector to skip rolloutStrategy validation, got error: %v", err)
	}
}
