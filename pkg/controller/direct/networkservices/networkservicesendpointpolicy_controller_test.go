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

package networkservices

import (
	"context"
	"testing"

	pb "cloud.google.com/go/networkservices/apiv1/networkservicespb"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/networkservices/v1beta1"
)

func TestNetworkServicesEndpointPolicy_Export(t *testing.T) {
	ctx := context.Background()

	id := &krm.NetworkServicesEndpointPolicyIdentity{
		Project:        "test-project",
		Location:       "global",
		EndpointPolicy: "test-policy",
	}

	adapter := &NetworkServicesEndpointPolicyAdapter{
		id: id,
		actual: &pb.EndpointPolicy{
			Name:        "projects/test-project/locations/global/endpointPolicies/test-policy",
			Description: "Sample endpoint policy",
			Type:        pb.EndpointPolicy_SIDECAR_PROXY,
			Labels: map[string]string{
				"env": "prod",
			},
		},
	}

	u, err := adapter.Export(ctx)
	if err != nil {
		t.Fatalf("Export() returned unexpected error: %v", err)
	}

	if got, want := u.GetName(), "test-policy"; got != want {
		t.Errorf("u.GetName() = %q, want %q", got, want)
	}

	if got, want := u.GroupVersionKind(), krm.NetworkServicesEndpointPolicyGVK; got != want {
		t.Errorf("u.GroupVersionKind() = %v, want %v", got, want)
	}

	if got, want := u.GetKind(), "NetworkServicesEndpointPolicy"; got != want {
		t.Errorf("u.GetKind() = %q, want %q", got, want)
	}

	if got, want := u.GetAPIVersion(), "networkservices.cnrm.cloud.google.com/v1beta1"; got != want {
		t.Errorf("u.GetAPIVersion() = %q, want %q", got, want)
	}

	location, found, err := unstructured.NestedString(u.Object, "spec", "location")
	if err != nil || !found || location != "global" {
		t.Errorf("spec.location = %q, want %q (found: %v, err: %v)", location, "global", found, err)
	}

	projectRef, found, err := unstructured.NestedString(u.Object, "spec", "projectRef", "external")
	if err != nil || !found || projectRef != "test-project" {
		t.Errorf("spec.projectRef.external = %q, want %q (found: %v, err: %v)", projectRef, "test-project", found, err)
	}

	labels := u.GetLabels()
	if got, want := labels["env"], "prod"; got != want {
		t.Errorf("labels[env] = %q, want %q", got, want)
	}
}

func TestNetworkServicesEndpointPolicy_AdapterForURL(t *testing.T) {
	ctx := context.Background()
	m := &modelNetworkServicesEndpointPolicy{}

	// Valid URL should parse identity without error (even if client init fails or succeeds)
	validURL := "//networkservices.googleapis.com/projects/my-project/locations/global/endpointPolicies/my-policy"
	id := &krm.NetworkServicesEndpointPolicyIdentity{}
	if err := id.FromExternal(validURL); err != nil {
		t.Fatalf("FromExternal(%q) returned error: %v", validURL, err)
	}
	if got, want := id.Project, "my-project"; got != want {
		t.Errorf("id.Project = %q, want %q", got, want)
	}
	if got, want := id.Location, "global"; got != want {
		t.Errorf("id.Location = %q, want %q", got, want)
	}
	if got, want := id.EndpointPolicy, "my-policy"; got != want {
		t.Errorf("id.EndpointPolicy = %q, want %q", got, want)
	}

	// Unrecognized URL should return nil, nil from AdapterForURL
	unrecognizedURL := "//compute.googleapis.com/projects/my-project/global/networks/default"
	adapter, err := m.AdapterForURL(ctx, unrecognizedURL)
	if err != nil {
		t.Errorf("AdapterForURL() unexpected error: %v", err)
	}
	if adapter != nil {
		t.Errorf("AdapterForURL() expected nil adapter for unrecognized URL, got: %v", adapter)
	}
}
