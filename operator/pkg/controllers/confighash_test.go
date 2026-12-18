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

package controllers

import (
	"testing"

	corev1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/operator/pkg/apis/core/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/operator/pkg/k8s"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/util/intstr"
	"k8s.io/utils/ptr"
)

func TestComputeCCConfigHash(t *testing.T) {
	t.Run("nil or unset config returns empty string", func(t *testing.T) {
		if got := ComputeCCConfigHash(nil); got != "" {
			t.Errorf("expected empty hash for nil CC, got %q", got)
		}
		cc := &corev1beta1.ConfigConnector{}
		if got := ComputeCCConfigHash(cc); got != "" {
			t.Errorf("expected empty hash for CC without experiments, got %q", got)
		}
		ccNonRestartExp := &corev1beta1.ConfigConnector{
			Spec: corev1beta1.ConfigConnectorSpec{
				Experiments: &corev1beta1.CCExperiments{
					MaxConcurrentReconcilesOverrides: map[string]int{"BigQueryDataset.bigquery.cnrm.cloud.google.com": 0},
				},
			},
		}
		if got := ComputeCCConfigHash(ccNonRestartExp); got != "" {
			t.Errorf("expected empty hash for CC with non-positive concurrency override, got %q", got)
		}
	})

	t.Run("maxConcurrentReconcilesOverrides produce deterministic hash", func(t *testing.T) {
		cc1 := &corev1beta1.ConfigConnector{
			Spec: corev1beta1.ConfigConnectorSpec{
				Experiments: &corev1beta1.CCExperiments{
					MaxConcurrentReconcilesOverrides: map[string]int{
						"BigQueryDataset.bigquery.cnrm.cloud.google.com": 50,
						"StorageBucket.storage.cnrm.cloud.google.com":    10,
					},
				},
			},
		}
		cc2 := &corev1beta1.ConfigConnector{
			Spec: corev1beta1.ConfigConnectorSpec{
				Experiments: &corev1beta1.CCExperiments{
					MaxConcurrentReconcilesOverrides: map[string]int{
						"StorageBucket.storage.cnrm.cloud.google.com":    10,
						"BigQueryDataset.bigquery.cnrm.cloud.google.com": 50,
						"IgnoredZero.storage.cnrm.cloud.google.com":      0,
					},
				},
			},
		}
		cc3 := &corev1beta1.ConfigConnector{
			Spec: corev1beta1.ConfigConnectorSpec{
				Experiments: &corev1beta1.CCExperiments{
					MaxConcurrentReconcilesOverrides: map[string]int{
						"BigQueryDataset.bigquery.cnrm.cloud.google.com": 25,
						"StorageBucket.storage.cnrm.cloud.google.com":    10,
					},
				},
			},
		}
		h1 := ComputeCCConfigHash(cc1)
		h2 := ComputeCCConfigHash(cc2)
		h3 := ComputeCCConfigHash(cc3)
		if h1 == "" {
			t.Fatal("expected non-empty hash for maxConcurrentReconcilesOverrides")
		}
		if h1 != h2 {
			t.Errorf("expected identical hashes, got %q vs %q", h1, h2)
		}
		if h1 == h3 {
			t.Errorf("expected distinct hash when concurrency value changes")
		}
	})

	t.Run("order and duplicate invariance", func(t *testing.T) {
		cc1 := &corev1beta1.ConfigConnector{
			Spec: corev1beta1.ConfigConnectorSpec{
				Experiments: &corev1beta1.CCExperiments{
					ResourceSettings: &corev1beta1.ResourceSettings{
						Mode: corev1beta1.ResourceSettingsModeInclude,
						Resources: []corev1beta1.ResourceFilter{
							{Group: ptr.To("storage.cnrm.cloud.google.com"), Kind: ptr.To("StorageBucket")},
							{Group: ptr.To("pubsub.cnrm.cloud.google.com"), Kind: ptr.To("PubSubTopic")},
						},
					},
				},
			},
		}
		cc2 := &corev1beta1.ConfigConnector{
			Spec: corev1beta1.ConfigConnectorSpec{
				Experiments: &corev1beta1.CCExperiments{
					ResourceSettings: &corev1beta1.ResourceSettings{
						Mode: corev1beta1.ResourceSettingsModeInclude,
						Resources: []corev1beta1.ResourceFilter{
							{Group: ptr.To("pubsub.cnrm.cloud.google.com"), Kind: ptr.To("PubSubTopic")},
							{Group: ptr.To("storage.cnrm.cloud.google.com"), Kind: ptr.To("StorageBucket")},
							{Group: ptr.To("pubsub.cnrm.cloud.google.com"), Kind: ptr.To("PubSubTopic")},
						},
					},
				},
			},
		}

		h1 := ComputeCCConfigHash(cc1)
		h2 := ComputeCCConfigHash(cc2)
		if h1 == "" {
			t.Fatal("expected non-empty hash")
		}
		if h1 != h2 {
			t.Errorf("expected identical hashes for reordered/duplicate resources, got %q vs %q", h1, h2)
		}
	})

	t.Run("default mode exclude matches explicit mode exclude", func(t *testing.T) {
		ccImplicit := &corev1beta1.ConfigConnector{
			Spec: corev1beta1.ConfigConnectorSpec{
				Experiments: &corev1beta1.CCExperiments{
					ResourceSettings: &corev1beta1.ResourceSettings{
						Resources: []corev1beta1.ResourceFilter{
							{Group: ptr.To("storage.cnrm.cloud.google.com")},
						},
					},
				},
			},
		}
		ccExplicit := &corev1beta1.ConfigConnector{
			Spec: corev1beta1.ConfigConnectorSpec{
				Experiments: &corev1beta1.CCExperiments{
					ResourceSettings: &corev1beta1.ResourceSettings{
						Mode: corev1beta1.ResourceSettingsModeExclude,
						Resources: []corev1beta1.ResourceFilter{
							{Group: ptr.To("storage.cnrm.cloud.google.com")},
						},
					},
				},
			},
		}
		if ComputeCCConfigHash(ccImplicit) != ComputeCCConfigHash(ccExplicit) {
			t.Errorf("expected implicit and explicit exclude mode to produce identical hash")
		}
	})

	t.Run("mode transition produces distinct hash", func(t *testing.T) {
		ccExclude := &corev1beta1.ConfigConnector{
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
		ccInclude := &corev1beta1.ConfigConnector{
			Spec: corev1beta1.ConfigConnectorSpec{
				Experiments: &corev1beta1.CCExperiments{
					ResourceSettings: &corev1beta1.ResourceSettings{
						Mode: corev1beta1.ResourceSettingsModeInclude,
						Resources: []corev1beta1.ResourceFilter{
							{Group: ptr.To("storage.cnrm.cloud.google.com"), Kind: ptr.To("StorageBucket")},
						},
					},
				},
			},
		}
		if ComputeCCConfigHash(ccExclude) == ComputeCCConfigHash(ccInclude) {
			t.Errorf("expected exclude and include modes to produce different hashes")
		}
	})

	t.Run("pinned digest for resourceSettings without multiClusterLease", func(t *testing.T) {
		cc := &corev1beta1.ConfigConnector{
			Spec: corev1beta1.ConfigConnectorSpec{
				Experiments: &corev1beta1.CCExperiments{
					ResourceSettings: &corev1beta1.ResourceSettings{
						Mode: corev1beta1.ResourceSettingsModeInclude,
						Resources: []corev1beta1.ResourceFilter{
							{Group: ptr.To("storage.cnrm.cloud.google.com"), Kind: ptr.To("StorageBucket")},
						},
					},
				},
			},
		}
		const expectedPinnedDigest = "843995b909ba9ac4f191261fc309a65f1b92d8de23fb013ac2e133e5d40a254c"
		if got := ComputeCCConfigHash(cc); got != expectedPinnedDigest {
			t.Errorf("expected pinned digest %q, got %q", expectedPinnedDigest, got)
		}
	})

	t.Run("only multiClusterLease returns non-empty digest", func(t *testing.T) {
		cc := &corev1beta1.ConfigConnector{
			Spec: corev1beta1.ConfigConnectorSpec{
				Experiments: &corev1beta1.CCExperiments{
					MultiClusterLease: &corev1beta1.MultiClusterLeaseSpec{
						LeaseName: "test-lease",
						Namespace: "test-ns",
						GKECluster: &corev1beta1.GKECluster{
							Project:  "test-project",
							Location: "us-central1",
							Name:     "test-cluster",
						},
					},
				},
			},
		}
		if got := ComputeCCConfigHash(cc); got == "" {
			t.Errorf("expected non-empty digest when only multiClusterLease is set, got %q", got)
		}
	})

	t.Run("multiClusterLease digest changes when any hashed field changes", func(t *testing.T) {
		baseLeaseCC := func() *corev1beta1.ConfigConnector {
			return &corev1beta1.ConfigConnector{
				Spec: corev1beta1.ConfigConnectorSpec{
					Experiments: &corev1beta1.CCExperiments{
						MultiClusterLease: &corev1beta1.MultiClusterLeaseSpec{
							LeaseName: "test-lease",
							Namespace: "test-ns",
							GKECluster: &corev1beta1.GKECluster{
								Project:  "test-project",
								Location: "us-central1",
								Name:     "test-cluster",
							},
							LeaderEndpointType:      corev1beta1.LeaderEndpointTypeDefault,
							ResourceReplicationMode: "Status",
						},
					},
				},
			}
		}
		baseHash := ComputeCCConfigHash(baseLeaseCC())
		if baseHash == "" {
			t.Fatal("expected non-empty base hash")
		}

		tests := []struct {
			name   string
			mutate func(cc *corev1beta1.ConfigConnector)
		}{
			{
				name: "leaseName changed",
				mutate: func(cc *corev1beta1.ConfigConnector) {
					cc.Spec.Experiments.MultiClusterLease.LeaseName = "other-lease"
				},
			},
			{
				name: "namespace changed",
				mutate: func(cc *corev1beta1.ConfigConnector) {
					cc.Spec.Experiments.MultiClusterLease.Namespace = "other-ns"
				},
			},
			{
				name: "gkeCluster project changed",
				mutate: func(cc *corev1beta1.ConfigConnector) {
					cc.Spec.Experiments.MultiClusterLease.GKECluster.Project = "other-project"
				},
			},
			{
				name: "gkeCluster location changed",
				mutate: func(cc *corev1beta1.ConfigConnector) {
					cc.Spec.Experiments.MultiClusterLease.GKECluster.Location = "us-east1"
				},
			},
			{
				name: "gkeCluster name changed",
				mutate: func(cc *corev1beta1.ConfigConnector) {
					cc.Spec.Experiments.MultiClusterLease.GKECluster.Name = "other-cluster"
				},
			},
			{
				name: "gkeCluster set to nil",
				mutate: func(cc *corev1beta1.ConfigConnector) {
					cc.Spec.Experiments.MultiClusterLease.GKECluster = nil
				},
			},
			{
				name: "leaderEndpointType changed",
				mutate: func(cc *corev1beta1.ConfigConnector) {
					cc.Spec.Experiments.MultiClusterLease.LeaderEndpointType = corev1beta1.LeaderEndpointTypePrivateIP
				},
			},
			{
				name: "resourceReplicationMode changed",
				mutate: func(cc *corev1beta1.ConfigConnector) {
					cc.Spec.Experiments.MultiClusterLease.ResourceReplicationMode = "Full"
				},
			},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				cc := baseLeaseCC()
				tc.mutate(cc)
				gotHash := ComputeCCConfigHash(cc)
				if gotHash == baseHash {
					t.Errorf("expected hash to change for %s, but got identical hash %q", tc.name, gotHash)
				}
			})
		}
	})

	t.Run("default and unset leaderEndpointType and resourceReplicationMode produce identical hash", func(t *testing.T) {
		ccExplicitDefaults := &corev1beta1.ConfigConnector{
			Spec: corev1beta1.ConfigConnectorSpec{
				Experiments: &corev1beta1.CCExperiments{
					MultiClusterLease: &corev1beta1.MultiClusterLeaseSpec{
						LeaseName: "test-lease",
						Namespace: "test-ns",
						GKECluster: &corev1beta1.GKECluster{
							Project:  "test-project",
							Location: "us-central1",
							Name:     "test-cluster",
						},
						LeaderEndpointType:      corev1beta1.LeaderEndpointTypeDefault,
						ResourceReplicationMode: "Status",
					},
				},
			},
		}
		ccUnsetDefaults := &corev1beta1.ConfigConnector{
			Spec: corev1beta1.ConfigConnectorSpec{
				Experiments: &corev1beta1.CCExperiments{
					MultiClusterLease: &corev1beta1.MultiClusterLeaseSpec{
						LeaseName: "test-lease",
						Namespace: "test-ns",
						GKECluster: &corev1beta1.GKECluster{
							Project:  "test-project",
							Location: "us-central1",
							Name:     "test-cluster",
						},
						LeaderEndpointType:      "",
						ResourceReplicationMode: "",
					},
				},
			},
		}
		ccUnsetLeaderEndpoint := ccExplicitDefaults.DeepCopy()
		ccUnsetLeaderEndpoint.Spec.Experiments.MultiClusterLease.LeaderEndpointType = ""

		ccUnsetReplicationMode := ccExplicitDefaults.DeepCopy()
		ccUnsetReplicationMode.Spec.Experiments.MultiClusterLease.ResourceReplicationMode = ""

		explicitHash := ComputeCCConfigHash(ccExplicitDefaults)
		if explicitHash == "" {
			t.Fatal("expected non-empty hash")
		}
		if got := ComputeCCConfigHash(ccUnsetDefaults); got != explicitHash {
			t.Errorf("expected unset defaults hash to equal explicit defaults hash, got %q vs %q", got, explicitHash)
		}
		if got := ComputeCCConfigHash(ccUnsetLeaderEndpoint); got != explicitHash {
			t.Errorf("expected unset leaderEndpointType hash to equal explicit defaults hash, got %q vs %q", got, explicitHash)
		}
		if got := ComputeCCConfigHash(ccUnsetReplicationMode); got != explicitHash {
			t.Errorf("expected unset resourceReplicationMode hash to equal explicit defaults hash, got %q vs %q", got, explicitHash)
		}
	})

	t.Run("rolloutStrategy does not affect config hash", func(t *testing.T) {
		ccEmptyRollout := &corev1beta1.ConfigConnector{
			Spec: corev1beta1.ConfigConnectorSpec{
				Experiments: &corev1beta1.CCExperiments{
					RolloutStrategy: &corev1beta1.RolloutStrategy{},
				},
			},
		}
		if got := ComputeCCConfigHash(ccEmptyRollout); got != "" {
			t.Errorf("expected empty hash when only empty rolloutStrategy is set, got %q", got)
		}

		ccOnlyRollout := &corev1beta1.ConfigConnector{
			Spec: corev1beta1.ConfigConnectorSpec{
				Experiments: &corev1beta1.CCExperiments{
					RolloutStrategy: &corev1beta1.RolloutStrategy{
						MaxUnavailable: ptr.To(intstr.FromInt32(2)),
					},
				},
			},
		}
		if got := ComputeCCConfigHash(ccOnlyRollout); got != "" {
			t.Errorf("expected empty hash when only rolloutStrategy is set, got %q", got)
		}

		ccBase := &corev1beta1.ConfigConnector{
			Spec: corev1beta1.ConfigConnectorSpec{
				Experiments: &corev1beta1.CCExperiments{
					ResourceSettings: &corev1beta1.ResourceSettings{
						Mode: corev1beta1.ResourceSettingsModeInclude,
						Resources: []corev1beta1.ResourceFilter{
							{Group: ptr.To("storage.cnrm.cloud.google.com"), Kind: ptr.To("StorageBucket")},
						},
					},
				},
			},
		}
		ccWithEmptyRollout := ccBase.DeepCopy()
		ccWithEmptyRollout.Spec.Experiments.RolloutStrategy = &corev1beta1.RolloutStrategy{}
		if ComputeCCConfigHash(ccBase) != ComputeCCConfigHash(ccWithEmptyRollout) {
			t.Errorf("expected empty rolloutStrategy not to affect ComputeCCConfigHash")
		}

		ccWithRollout := ccBase.DeepCopy()
		ccWithRollout.Spec.Experiments.RolloutStrategy = &corev1beta1.RolloutStrategy{
			MaxUnavailable: ptr.To(intstr.FromString("25%")),
		}
		if ComputeCCConfigHash(ccBase) != ComputeCCConfigHash(ccWithRollout) {
			t.Errorf("expected rolloutStrategy not to affect ComputeCCConfigHash")
		}
	})
}

func TestComputeCCCConfigHash(t *testing.T) {
	t.Run("reordered resources produce identical hash", func(t *testing.T) {
		ccc1 := &corev1beta1.ConfigConnectorContext{
			Spec: corev1beta1.ConfigConnectorContextSpec{
				Experiments: &corev1beta1.Experiments{
					ResourceSettings: &corev1beta1.ResourceSettings{
						Mode: corev1beta1.ResourceSettingsModeExclude,
						Resources: []corev1beta1.ResourceFilter{
							{Group: ptr.To("storage.cnrm.cloud.google.com"), Kind: ptr.To("StorageBucket")},
							{Group: ptr.To("bigquery.cnrm.cloud.google.com"), Kind: ptr.To("BigQueryDataset")},
						},
					},
				},
			},
		}
		ccc2 := &corev1beta1.ConfigConnectorContext{
			Spec: corev1beta1.ConfigConnectorContextSpec{
				Experiments: &corev1beta1.Experiments{
					ResourceSettings: &corev1beta1.ResourceSettings{
						Mode: corev1beta1.ResourceSettingsModeExclude,
						Resources: []corev1beta1.ResourceFilter{
							{Group: ptr.To("bigquery.cnrm.cloud.google.com"), Kind: ptr.To("BigQueryDataset")},
							{Group: ptr.To("storage.cnrm.cloud.google.com"), Kind: ptr.To("StorageBucket")},
						},
					},
				},
			},
		}
		if ComputeCCCConfigHash(ccc1) != ComputeCCCConfigHash(ccc2) {
			t.Errorf("expected identical CCC hashes for reordered resources")
		}
	})

	t.Run("maxConcurrentReconcilesOverrides produce deterministic hash", func(t *testing.T) {
		ccc1 := &corev1beta1.ConfigConnectorContext{
			Spec: corev1beta1.ConfigConnectorContextSpec{
				Experiments: &corev1beta1.Experiments{
					MaxConcurrentReconcilesOverrides: map[string]int{
						"BigQueryDataset.bigquery.cnrm.cloud.google.com": 50,
					},
				},
			},
		}
		ccc2 := &corev1beta1.ConfigConnectorContext{
			Spec: corev1beta1.ConfigConnectorContextSpec{
				Experiments: &corev1beta1.Experiments{
					MaxConcurrentReconcilesOverrides: map[string]int{
						"BigQueryDataset.bigquery.cnrm.cloud.google.com": 100,
					},
				},
			},
		}
		h1 := ComputeCCCConfigHash(ccc1)
		h2 := ComputeCCCConfigHash(ccc2)
		if h1 == "" {
			t.Fatal("expected non-empty hash")
		}
		if h1 == h2 {
			t.Errorf("expected distinct hash when maxConcurrentReconcilesOverrides changes")
		}
	})
}

func TestSetPodTemplateAnnotation(t *testing.T) {
	u := &unstructured.Unstructured{
		Object: map[string]interface{}{
			"apiVersion": "apps/v1",
			"kind":       "StatefulSet",
		},
	}

	if err := SetPodTemplateAnnotation(u, k8s.CCConfigHashAnnotation, "hash-cc-1"); err != nil {
		t.Fatalf("unexpected error setting CC hash: %v", err)
	}
	if err := SetPodTemplateAnnotation(u, k8s.CCCConfigHashAnnotation, "hash-ccc-1"); err != nil {
		t.Fatalf("unexpected error setting CCC hash: %v", err)
	}

	annotations, _, _ := unstructured.NestedStringMap(u.Object, "spec", "template", "metadata", "annotations")
	if annotations[k8s.CCConfigHashAnnotation] != "hash-cc-1" {
		t.Errorf("expected %s=hash-cc-1, got %q", k8s.CCConfigHashAnnotation, annotations[k8s.CCConfigHashAnnotation])
	}
	if annotations[k8s.CCCConfigHashAnnotation] != "hash-ccc-1" {
		t.Errorf("expected %s=hash-ccc-1, got %q", k8s.CCCConfigHashAnnotation, annotations[k8s.CCCConfigHashAnnotation])
	}

	// Remove CC hash while preserving CCC hash
	if err := SetPodTemplateAnnotation(u, k8s.CCConfigHashAnnotation, ""); err != nil {
		t.Fatalf("unexpected error removing CC hash: %v", err)
	}
	annotations, _, _ = unstructured.NestedStringMap(u.Object, "spec", "template", "metadata", "annotations")
	if _, exists := annotations[k8s.CCConfigHashAnnotation]; exists {
		t.Errorf("expected %s to be removed", k8s.CCConfigHashAnnotation)
	}
	if annotations[k8s.CCCConfigHashAnnotation] != "hash-ccc-1" {
		t.Errorf("expected %s=hash-ccc-1 to remain intact, got %q", k8s.CCCConfigHashAnnotation, annotations[k8s.CCCConfigHashAnnotation])
	}
}
