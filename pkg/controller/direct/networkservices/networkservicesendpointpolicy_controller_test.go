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
}
