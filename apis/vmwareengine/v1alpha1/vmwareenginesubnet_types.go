// Copyright 2026 Google LLC
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//    http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

// API sources for VMwareEngineSubnet, recorded by generate-types:
// +kcc:source:proto=https://github.com/googleapis/googleapis/blob/1765b559c42386788ff0c6412491277b4791107a/google/cloud/vmwareengine/v1/vmwareengine_resources.proto
// +kcc:source:service-docs=https://cloud.google.com/solutions/vmware-as-a-service
// +kcc:guess=source-link reason=verify-resource-docs-link
// +kcc:source:resource-docs=https://docs.cloud.google.com/solutions/vmware-as-a-service/docs/reference/rest/v1/projects.locations.privateClouds.subnets

package v1alpha1

import (
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var VMwareEngineSubnetGVK = GroupVersion.WithKind("VMwareEngineSubnet")

// VMwareEngineSubnetSpec defines the desired state of VMwareEngineSubnet
// +kcc:spec:proto=google.cloud.vmwareengine.v1.Subnet
// +kcc:required-from-proto
type VMwareEngineSubnetSpec struct {
	// The project that this resource belongs to.
	ProjectRef *refsv1beta1.ProjectRef `json:"projectRef"`

	// The location of this resource.
	Location *string `json:"location"`

	// A reference to the projects/{project}/locations/{location}/privateClouds/{private_cloud} this resource belongs to.
	// +kcc:guess
	// PrivateCloudRef *PrivateCloudRef `json:"privateCloudRef,omitempty"`

	// The VMwareEngineSubnet name. If not given, the metadata.name will be used.
	ResourceID *string `json:"resourceID,omitempty"`
	// The IP address range of the subnet in CIDR format '10.0.0.0/24'.
	// +kcc:proto:field=google.cloud.vmwareengine.v1.Subnet.ip_cidr_range
	IPCIDRRange *string `json:"ipCIDRRange,omitempty"`

	// The IP address of the gateway of this subnet.
	//  Must fall within the IP prefix defined above.
	// +kcc:proto:field=google.cloud.vmwareengine.v1.Subnet.gateway_ip
	GatewayIP *string `json:"gatewayIP,omitempty"`
}

// VMwareEngineSubnetStatus defines the config connector machine state of VMwareEngineSubnet
type VMwareEngineSubnetStatus struct {
	/* Conditions represent the latest available observations of the
	   object's current state. */
	Conditions []v1alpha1.Condition `json:"conditions,omitempty"`

	// ObservedGeneration is the generation of the resource that was most recently observed by the Config Connector controller. If this is equal to metadata.generation, then that means that the current reported status reflects the most recent desired state of the resource.
	ObservedGeneration *int64 `json:"observedGeneration,omitempty"`

	// A unique specifier for the VMwareEngineSubnet resource in GCP.
	ExternalRef *string `json:"externalRef,omitempty"`

	// ObservedState is the state of the resource as most recently observed in GCP.
	ObservedState *VMwareEngineSubnetObservedState `json:"observedState,omitempty"`
}

// VMwareEngineSubnetObservedState is the state of the VMwareEngineSubnet resource as most recently observed in GCP.
// +kcc:observedstate:proto=google.cloud.vmwareengine.v1.Subnet
type VMwareEngineSubnetObservedState struct {
	// Output only. The type of the subnet. For example "management" or
	//  "userDefined".
	// +kcc:proto:field=google.cloud.vmwareengine.v1.Subnet.type
	Type *string `json:"type,omitempty"`

	// Output only. The state of the resource.
	// +kcc:proto:field=google.cloud.vmwareengine.v1.Subnet.state
	State *string `json:"state,omitempty"`

	// Output only. VLAN ID of the VLAN on which the subnet is configured
	// +kcc:proto:field=google.cloud.vmwareengine.v1.Subnet.vlan_id
	VlanID *int32 `json:"vlanID,omitempty"`
}

// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// +kubebuilder:resource:categories=gcp,shortName=gcpvmwareenginesubnet;gcpvmwareenginesubnets
// +kubebuilder:subresource:status
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/managed-by-kcc=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/system=true"
// +kubebuilder:printcolumn:name="Age",JSONPath=".metadata.creationTimestamp",type="date"
// +kubebuilder:printcolumn:name="Ready",JSONPath=".status.conditions[?(@.type=='Ready')].status",type="string",description="When 'True', the most recent reconcile of the resource succeeded"
// +kubebuilder:printcolumn:name="Status",JSONPath=".status.conditions[?(@.type=='Ready')].reason",type="string",description="The reason for the value in 'Ready'"
// +kubebuilder:printcolumn:name="Status Age",JSONPath=".status.conditions[?(@.type=='Ready')].lastTransitionTime",type="date",description="The last transition time for the value in 'Status'"

// VMwareEngineSubnet is the Schema for the VMwareEngineSubnet API
// +k8s:openapi-gen=true
type VMwareEngineSubnet struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +required
	Spec   VMwareEngineSubnetSpec   `json:"spec,omitempty"`
	Status VMwareEngineSubnetStatus `json:"status,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// VMwareEngineSubnetList contains a list of VMwareEngineSubnet
type VMwareEngineSubnetList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []VMwareEngineSubnet `json:"items"`
}

func init() {
	SchemeBuilder.Register(&VMwareEngineSubnet{}, &VMwareEngineSubnetList{})
}
