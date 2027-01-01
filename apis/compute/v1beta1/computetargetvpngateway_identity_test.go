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

package v1beta1

import (
	"context"
	"testing"

	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/k8s"
	"github.com/google/go-cmp/cmp"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestComputeTargetVPNGatewayIdentity_FromExternal(t *testing.T) {
	tests := []struct {
		name    string
		ref     string
		wantErr bool
		want    *ComputeTargetVPNGatewayIdentity
	}{
		{
			name: "valid reference",
			ref:  "projects/my-project/regions/us-central1/targetVpnGateways/my-target-vpn-gateway",
			want: &ComputeTargetVPNGatewayIdentity{
				Project:          "my-project",
				Region:           "us-central1",
				TargetVpnGateway: "my-target-vpn-gateway",
			},
		},
		{
			name:    "invalid reference format",
			ref:     "invalid/format",
			wantErr: true,
		},
		{
			name:    "wrong resource type",
			ref:     "projects/my-project/regions/us-central1/vpnGateways/my-target-vpn-gateway",
			wantErr: true,
		},
		{
			name: "full url",
			ref:  "https://www.googleapis.com/compute/v1/projects/my-project/regions/us-central1/targetVpnGateways/my-target-vpn-gateway",
			want: &ComputeTargetVPNGatewayIdentity{
				Project:          "my-project",
				Region:           "us-central1",
				TargetVpnGateway: "my-target-vpn-gateway",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			i := &ComputeTargetVPNGatewayIdentity{}
			err := i.FromExternal(tt.ref)
			if (err != nil) != tt.wantErr {
				t.Errorf("FromExternal() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if !tt.wantErr {
				if diff := cmp.Diff(tt.want, i); diff != "" {
					t.Errorf("FromExternal() mismatch (-want +got):\n%s", diff)
				}
				if gotStr := i.String(); gotStr != "projects/my-project/regions/us-central1/targetVpnGateways/my-target-vpn-gateway" {
					t.Errorf("String() = %q, want %q", gotStr, "projects/my-project/regions/us-central1/targetVpnGateways/my-target-vpn-gateway")
				}
			}
		})
	}
}

func TestComputeTargetVPNGatewayIdentity_ParentString(t *testing.T) {
	id := &ComputeTargetVPNGatewayIdentity{
		Project:          "my-project",
		Region:           "us-central1",
		TargetVpnGateway: "my-target-vpn-gateway",
	}
	expected := "projects/my-project/regions/us-central1"
	if actual := id.ParentString(); actual != expected {
		t.Fatalf("expected %q, got %q", expected, actual)
	}
}

func TestComputeTargetVPNGatewayRef_ValidateExternal(t *testing.T) {
	tests := []struct {
		name    string
		ref     string
		wantErr bool
	}{
		{
			name: "valid reference",
			ref:  "projects/my-project/regions/us-central1/targetVpnGateways/my-target-vpn-gateway",
		},
		{
			name: "valid full url",
			ref:  "https://compute.googleapis.com/compute/v1/projects/my-project/regions/us-central1/targetVpnGateways/my-target-vpn-gateway",
		},
		{
			name:    "invalid reference",
			ref:     "invalid/ref",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := &ComputeTargetVPNGatewayRef{External: tt.ref}
			err := r.ValidateExternal(r.External)
			if (err != nil) != tt.wantErr {
				t.Errorf("ValidateExternal() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestComputeTargetVPNGatewayRef_Normalize(t *testing.T) {
	ctx := context.Background()
	scheme := runtime.NewScheme()

	readyObj := &unstructured.Unstructured{}
	readyObj.SetGroupVersionKind(ComputeTargetVPNGatewayGVK)
	readyObj.SetName("my-ready-gateway")
	readyObj.SetNamespace("test-ns")
	if err := unstructured.SetNestedField(readyObj.Object, "https://www.googleapis.com/compute/v1/projects/my-project/regions/us-central1/targetVpnGateways/my-ready-gateway", "status", "selfLink"); err != nil {
		t.Fatalf("failed to set status.selfLink: %v", err)
	}

	unreadyObj := &unstructured.Unstructured{}
	unreadyObj.SetGroupVersionKind(ComputeTargetVPNGatewayGVK)
	unreadyObj.SetName("my-unready-gateway")
	unreadyObj.SetNamespace("test-ns")

	client := fake.NewClientBuilder().WithScheme(scheme).WithObjects(readyObj, unreadyObj).Build()

	tests := []struct {
		name         string
		ref          *ComputeTargetVPNGatewayRef
		wantExternal string
		wantErr      bool
		wantNotReady bool
	}{
		{
			name: "external reference with URL prefix",
			ref: &ComputeTargetVPNGatewayRef{
				External: "https://www.googleapis.com/compute/v1/projects/my-project/regions/us-central1/targetVpnGateways/my-ready-gateway",
			},
			wantExternal: "projects/my-project/regions/us-central1/targetVpnGateways/my-ready-gateway",
		},
		{
			name: "internal reference to ready resource",
			ref: &ComputeTargetVPNGatewayRef{
				Name:      "my-ready-gateway",
				Namespace: "test-ns",
			},
			wantExternal: "projects/my-project/regions/us-central1/targetVpnGateways/my-ready-gateway",
		},
		{
			name: "internal reference to unready resource returns ReferenceNotReadyError",
			ref: &ComputeTargetVPNGatewayRef{
				Name:      "my-unready-gateway",
				Namespace: "test-ns",
			},
			wantErr:      true,
			wantNotReady: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.ref.Normalize(ctx, client, "test-ns")
			if (err != nil) != tt.wantErr {
				t.Fatalf("Normalize() error = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.wantNotReady && !k8s.IsReferenceNotReadyError(err) {
				t.Errorf("Normalize() error = %v, want ReferenceNotReadyError", err)
			}
			if !tt.wantErr && tt.ref.External != tt.wantExternal {
				t.Errorf("Normalize() External = %q, want %q", tt.ref.External, tt.wantExternal)
			}
		})
	}
}
