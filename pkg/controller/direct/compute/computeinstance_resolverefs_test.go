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

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/compute/v1beta1"
	k8sv1alpha1 "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/clients/generated/apis/k8s/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/k8s"
	"github.com/google/go-cmp/cmp"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestResolveComputeInstanceRefs_ComputeAddressRefsResolveToIP(t *testing.T) {
	tests := []struct {
		name             string
		objs             []runtime.Object
		networkInterface krm.InstanceNetworkInterface
		want             krm.InstanceNetworkInterface
	}{
		{
			name: "name refs resolve to status.observedState.address, not status.externalRef",
			objs: []runtime.Object{
				newComputeAddress("internal", "10.128.0.9"),
				newComputeAddress("external", "34.1.2.3"),
			},
			networkInterface: krm.InstanceNetworkInterface{
				NetworkIpRef: &k8sv1alpha1.ResourceRef{Name: "internal"},
				AccessConfig: []krm.InstanceAccessConfig{{NatIpRef: &krm.InstanceResourceRef{Name: "external"}}},
			},
			want: krm.InstanceNetworkInterface{
				NetworkIpRef: &k8sv1alpha1.ResourceRef{Name: "internal", External: "10.128.0.9"},
				AccessConfig: []krm.InstanceAccessConfig{{NatIpRef: &krm.InstanceResourceRef{Name: "external", External: "34.1.2.3"}}},
			},
		},
		{
			name: "name refs with an explicit namespace resolve in that namespace",
			objs: []runtime.Object{
				newComputeAddressInNamespace("ns-2", "internal", "10.128.0.10"),
				newComputeAddressInNamespace("ns-2", "external", "34.1.2.4"),
			},
			networkInterface: krm.InstanceNetworkInterface{
				NetworkIpRef: &k8sv1alpha1.ResourceRef{Name: "internal", Namespace: "ns-2"},
				AccessConfig: []krm.InstanceAccessConfig{{NatIpRef: &krm.InstanceResourceRef{Name: "external", Namespace: "ns-2"}}},
			},
			want: krm.InstanceNetworkInterface{
				NetworkIpRef: &k8sv1alpha1.ResourceRef{Name: "internal", Namespace: "ns-2", External: "10.128.0.10"},
				AccessConfig: []krm.InstanceAccessConfig{{NatIpRef: &krm.InstanceResourceRef{Name: "external", Namespace: "ns-2", External: "34.1.2.4"}}},
			},
		},
		{
			name: "external IP literals are passed through unchanged",
			networkInterface: krm.InstanceNetworkInterface{
				NetworkIpRef: &k8sv1alpha1.ResourceRef{External: "10.128.0.9"},
				AccessConfig: []krm.InstanceAccessConfig{{NatIpRef: &krm.InstanceResourceRef{External: "34.1.2.3"}}},
			},
			want: krm.InstanceNetworkInterface{
				NetworkIpRef: &k8sv1alpha1.ResourceRef{External: "10.128.0.9"},
				AccessConfig: []krm.InstanceAccessConfig{{NatIpRef: &krm.InstanceResourceRef{External: "34.1.2.3"}}},
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			reader := fake.NewClientBuilder().WithRuntimeObjects(tc.objs...).Build()
			obj := newComputeInstance(tc.networkInterface)

			err := resolveComputeInstanceRefs(context.Background(), reader, obj)

			if err != nil {
				t.Fatalf("resolveComputeInstanceRefs() unexpected error: %v", err)
			}
			if diff := cmp.Diff(tc.want, obj.Spec.NetworkInterface[0]); diff != "" {
				t.Errorf("networkInterface mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestResolveComputeInstanceRefs_ComputeAddressRefErrors(t *testing.T) {
	tests := []struct {
		name             string
		objs             []runtime.Object
		networkInterface krm.InstanceNetworkInterface
		wantErr          func(error) bool
	}{
		{
			name: "natIpRef to an address without an IP yet is not ready",
			objs: []runtime.Object{newComputeAddress("pending", "")},
			networkInterface: krm.InstanceNetworkInterface{
				AccessConfig: []krm.InstanceAccessConfig{{NatIpRef: &krm.InstanceResourceRef{Name: "pending"}}},
			},
			wantErr: k8s.IsReferenceNotReadyError,
		},
		{
			name: "networkIpRef to a missing address is not found",
			networkInterface: krm.InstanceNetworkInterface{
				NetworkIpRef: &k8sv1alpha1.ResourceRef{Name: "missing"},
			},
			wantErr: k8s.IsReferenceNotFoundError,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			reader := fake.NewClientBuilder().WithRuntimeObjects(tc.objs...).Build()
			obj := newComputeInstance(tc.networkInterface)

			err := resolveComputeInstanceRefs(context.Background(), reader, obj)

			if !tc.wantErr(err) {
				t.Errorf("resolveComputeInstanceRefs() error = %v, want a matching reference error", err)
			}
		})
	}
}

func newComputeInstance(networkInterface krm.InstanceNetworkInterface) *krm.ComputeInstance {
	return &krm.ComputeInstance{
		ObjectMeta: metav1.ObjectMeta{Name: "vm", Namespace: "ns-1"},
		Spec: krm.ComputeInstanceSpec{
			NetworkInterface: []krm.InstanceNetworkInterface{networkInterface},
		},
	}
}

// newComputeAddress returns a ComputeAddress in ns-1 whose status.externalRef
// is set, as on any reconciled ComputeAddress, so tests prove natIP/networkIP
// do not resolve to it. An empty ip leaves status.observedState unset.
func newComputeAddress(name, ip string) *unstructured.Unstructured {
	return newComputeAddressInNamespace("ns-1", name, ip)
}

func newComputeAddressInNamespace(namespace, name, ip string) *unstructured.Unstructured {
	status := map[string]any{
		"externalRef": "projects/p/regions/r/addresses/" + name,
	}
	if ip != "" {
		status["observedState"] = map[string]any{"address": ip}
	}
	u := &unstructured.Unstructured{Object: map[string]any{"status": status}}
	u.SetGroupVersionKind(ComputeAddressGVK)
	u.SetNamespace(namespace)
	u.SetName(name)
	return u
}
