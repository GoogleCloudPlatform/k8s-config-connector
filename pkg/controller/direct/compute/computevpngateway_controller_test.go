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

package compute

import (
	"context"
	"testing"

	computepb "cloud.google.com/go/compute/apiv1/computepb"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/compute/v1beta1"
	"google.golang.org/protobuf/proto"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

func TestComputeVPNGatewayAdapter_Export(t *testing.T) {
	ctx := context.Background()

	id := &krm.ComputeVPNGatewayIdentity{
		Project:    "my-project",
		Region:     "us-central1",
		VpnGateway: "my-vpn-gateway",
	}

	actual := &computepb.VpnGateway{
		Name:        proto.String("my-vpn-gateway"),
		Description: proto.String("test gateway description"),
		Region:      proto.String("https://www.googleapis.com/compute/v1/projects/my-project/regions/us-central1"),
	}

	adapter := &ComputeVPNGatewayAdapter{
		id:     id,
		actual: actual,
	}

	u, err := adapter.Export(ctx)
	if err != nil {
		t.Fatalf("Export() returned unexpected error: %v", err)
	}

	if got := u.GetName(); got != "my-vpn-gateway" {
		t.Errorf("u.GetName() = %q, want %q", got, "my-vpn-gateway")
	}

	if got := u.GetKind(); got != "ComputeVPNGateway" {
		t.Errorf("u.GetKind() = %q, want ComputeVPNGateway", got)
	}

	if got := u.GetAPIVersion(); got != krm.ComputeVPNGatewayGVK.GroupVersion().String() {
		t.Errorf("u.GetAPIVersion() = %q, want %q", got, krm.ComputeVPNGatewayGVK.GroupVersion().String())
	}

	region, found, err := unstructured.NestedString(u.Object, "spec", "region")
	if err != nil || !found {
		t.Fatalf("spec.region not found: %v", err)
	}
	if region != "us-central1" {
		t.Errorf("spec.region = %q, want %q", region, "us-central1")
	}

	resourceID, found, err := unstructured.NestedString(u.Object, "spec", "resourceID")
	if err != nil || !found {
		t.Fatalf("spec.resourceID not found: %v", err)
	}
	if resourceID != "my-vpn-gateway" {
		t.Errorf("spec.resourceID = %q, want %q", resourceID, "my-vpn-gateway")
	}
}
