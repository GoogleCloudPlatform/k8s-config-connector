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

package networksecurity

import (
	"context"
	"net/http"
	"testing"

	pb "cloud.google.com/go/networksecurity/apiv1/networksecuritypb"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/networksecurity/v1alpha1"
	refs "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestNetworkSecurityAuthzPolicy_KRMPrefixedLabels(t *testing.T) {
	ctx := context.Background()

	policy := &krm.NetworkSecurityAuthzPolicy{
		TypeMeta: metav1.TypeMeta{
			APIVersion: krm.NetworkSecurityAuthzPolicyGVK.GroupVersion().String(),
			Kind:       krm.NetworkSecurityAuthzPolicyGVK.Kind,
		},
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-policy",
			Namespace: "test-ns",
			Labels: map[string]string{
				"app.kubernetes.io/managed-by": "configmanagement.gke.io",
				"env":                          "prod",
			},
		},
		Spec: krm.NetworkSecurityAuthzPolicySpec{
			ProjectRef: &refs.ProjectRef{
				External: "projects/test-project",
			},
			Location:      direct.LazyPtr("global"),
			Action:        direct.LazyPtr("ALLOW"),
			PolicyProfile: direct.LazyPtr("REQUEST_AUTHZ"),
		},
	}

	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(policy)
	if err != nil {
		t.Fatalf("ToUnstructured failed: %v", err)
	}
	u := &unstructured.Unstructured{Object: uObj}

	scheme := runtime.NewScheme()
	reader := fake.NewClientBuilder().WithScheme(scheme).Build()

	m := &authzPolicyModel{
		config: config.ControllerConfig{
			HTTPClient: http.DefaultClient,
		},
	}

	adapter, err := m.AdapterForObject(ctx, &directbase.AdapterForObjectOperation{
		Object: u,
		Reader: reader,
	})
	if err != nil {
		t.Fatalf("AdapterForObject failed: %v", err)
	}

	authzAdapter, ok := adapter.(*authzPolicyAdapter)
	if !ok {
		t.Fatalf("unexpected adapter type %T", adapter)
	}

	labels := authzAdapter.desired.Labels
	if labels == nil {
		t.Fatalf("desired.Labels is nil")
	}

	if _, found := labels["app.kubernetes.io/managed-by"]; found {
		t.Errorf("expected KRM-prefixed label 'app.kubernetes.io/managed-by' to be removed from GCP labels, but found it")
	}
	if labels["env"] != "prod" {
		t.Errorf("expected label env=prod, got %q", labels["env"])
	}
	if labels["managed-by-cnrm"] != "true" {
		t.Errorf("expected managed-by-cnrm=true, got %q", labels["managed-by-cnrm"])
	}
}

func TestCompareAuthzPolicy_Idempotent(t *testing.T) {
	ctx := context.Background()

	// Desired policy has relative resource path in target.resources
	desired := &pb.AuthzPolicy{
		Name:          "projects/test-project/locations/global/authzPolicies/test-policy",
		Action:        pb.AuthzPolicy_ALLOW,
		PolicyProfile: pb.AuthzPolicy_REQUEST_AUTHZ,
		Target: &pb.AuthzPolicy_Target{
			Resources: []string{
				"projects/test-project/regions/us-central1/forwardingRules/fr-1",
				"projects/test-project/regions/us-central1/forwardingRules/fr-2",
			},
		},
		HttpRules: []*pb.AuthzPolicy_AuthzRule{
			{
				From: &pb.AuthzPolicy_AuthzRule_From{
					Sources: []*pb.AuthzPolicy_AuthzRule_From_RequestSource{
						{
							IpBlocks: []*pb.AuthzPolicy_AuthzRule_IpBlock{
								{Prefix: "10.0.0.0", Length: 24},
							},
						},
					},
				},
			},
		},
	}

	// Actual policy returned from GCP has full HTTPS URL in target.resources and reversed order
	actual := &pb.AuthzPolicy{
		Name:          "projects/test-project/locations/global/authzPolicies/test-policy",
		Action:        pb.AuthzPolicy_ALLOW,
		PolicyProfile: pb.AuthzPolicy_REQUEST_AUTHZ,
		Target: &pb.AuthzPolicy_Target{
			Resources: []string{
				"https://compute.googleapis.com/compute/v1/projects/test-project/regions/us-central1/forwardingRules/fr-2",
				"https://compute.googleapis.com/compute/v1/projects/test-project/regions/us-central1/forwardingRules/fr-1",
			},
		},
		HttpRules: []*pb.AuthzPolicy_AuthzRule{
			{
				From: &pb.AuthzPolicy_AuthzRule_From{
					Sources: []*pb.AuthzPolicy_AuthzRule_From_RequestSource{
						{
							IpBlocks: []*pb.AuthzPolicy_AuthzRule_IpBlock{
								{Prefix: "10.0.0.0", Length: 24},
							},
						},
					},
				},
			},
		},
	}

	diffs, updateMask, err := compareAuthzPolicy(ctx, actual, desired)
	if err != nil {
		t.Fatalf("compareAuthzPolicy returned error: %v", err)
	}
	if diffs.HasDiff() {
		t.Errorf("expected no diff, but got diff: %+v", diffs.Fields)
	}
	if len(updateMask.GetPaths()) > 0 {
		t.Errorf("expected empty updateMask, but got: %v", updateMask.GetPaths())
	}
}
