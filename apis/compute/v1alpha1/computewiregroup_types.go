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

// API sources for ComputeWireGroup, recorded by generate-types:
// +kcc:source:proto=https://github.com/googleapis/googleapis/blob/1765b559c42386788ff0c6412491277b4791107a/google/cloud/compute/v1/compute.proto
// +kcc:source:service-docs=https://developers.google.com/compute/docs/reference/latest/
// +kcc:source:resource-docs=https://cloud.google.com/compute/docs/reference/rest/v1/wireGroups

package v1alpha1

import (
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var ComputeWireGroupGVK = GroupVersion.WithKind("ComputeWireGroup")

// ComputeWireGroupSpec defines the desired state of ComputeWireGroup
// +kcc:spec:proto=google.cloud.compute.v1.WireGroup
// +kcc:required-from-proto
type ComputeWireGroupSpec struct {
	// The ComputeCrossSiteNetwork that this resource belongs to.
	// +required
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="parentRef is immutable"
	ParentRef *ComputeCrossSiteNetworkRef `json:"parentRef"`

	// The ComputeWireGroup name. If not given, the metadata.name will be used.
	ResourceID *string `json:"resourceID,omitempty"`

	// Indicates whether the wires in the wire group are enabled. When false, the
	//  wires in the wire group are disabled. When true and when
	//  there is simultaneously no wire-specific override of `adminEnabled` to
	//  false, a given wire is enabled. Defaults to true.
	// +kcc:proto:field=google.cloud.compute.v1.WireGroup.admin_enabled
	AdminEnabled *bool `json:"adminEnabled,omitempty"`

	// An optional description of the wire group.
	// +kcc:proto:field=google.cloud.compute.v1.WireGroup.description
	Description *string `json:"description,omitempty"`

	// A map that contains the logical endpoints of the wire group. Specify
	//  key-value pairs for the map as follows:
	//
	//     - Key: an RFC1035 user-specified label.
	//     - Value: an Endpoint object.
	// +kcc:proto:field=google.cloud.compute.v1.WireGroup.endpoints
	Endpoints map[string]WireGroupEndpoint `json:"endpoints,omitempty"`

	// Properties for all wires in the wire group.
	// +kcc:proto:field=google.cloud.compute.v1.WireGroup.wire_properties
	WireProperties *WireProperties `json:"wireProperties,omitempty"`
}

// +kcc:proto=google.cloud.compute.v1.WireGroupEndpointInterconnect
type WireGroupEndpointInterconnect struct {
	// Required. An Interconnect connection. You can specify the connection as
	//  a partial or full URL. If the connection is in a different project from
	//  the cross-site network, use a format that specifies the project. See
	//  the following examples of partial and full URLs:
	//
	//
	//
	//        global/interconnects/NAME
	//
	//
	//         projects/PROJECT_ID/global/interconnects/NAME
	//
	//      -
	//        https://compute.googleapis.com/compute/projects/PROJECT_ID/global/interconnects/NAME
	// +kcc:proto:field=google.cloud.compute.v1.WireGroupEndpointInterconnect.interconnect
	InterconnectRef *ComputeInterconnectRef `json:"interconnectRef,omitempty"`

	// Required. To configure the wire group for VLAN mode, enter a VLAN tag,
	//  which is a number from `2` to `4093`. You can autoallocate a tag by
	//  entering `0`. To configure the wire group for port mode, enter `-1`.
	//  Review the following guidelines:
	//
	//     - A VLAN tag must be unique for an Interconnect connection across all
	//     attachments and wire groups.
	//     - Both endpoints of a wire must use the same VLAN tag value.
	//     - Single wire and redundant type wire groups must have only one
	//     VLAN tag.
	//     - Port mode pseudowires must have a single VLAN tag with a value of
	//     `-1` for both endpoints.
	//     - Box and cross type wire groups must have two VLAN tags. The first
	//     is for the same-zone pseudowire, and the second is for the cross-zone
	//     pseudowire.
	// +kcc:proto:field=google.cloud.compute.v1.WireGroupEndpointInterconnect.vlan_tags
	VlanTags []int32 `json:"vlanTags,omitempty"`
}

// ComputeWireGroupStatus defines the config connector machine state of ComputeWireGroup
type ComputeWireGroupStatus struct {
	/* Conditions represent the latest available observations of the
	   object's current state. */
	Conditions []v1alpha1.Condition `json:"conditions,omitempty"`

	// ObservedGeneration is the generation of the resource that was most recently observed by the Config Connector controller. If this is equal to metadata.generation, then that means that the current reported status reflects the most recent desired state of the resource.
	ObservedGeneration *int64 `json:"observedGeneration,omitempty"`

	// A unique specifier for the ComputeWireGroup resource in GCP.
	ExternalRef *string `json:"externalRef,omitempty"`

	// ObservedState is the state of the resource as most recently observed in GCP.
	ObservedState *ComputeWireGroupObservedState `json:"observedState,omitempty"`
}

// ComputeWireGroupObservedState is the state of the ComputeWireGroup resource as most recently observed in GCP.
// +kcc:observedstate:proto=google.cloud.compute.v1.WireGroup
type ComputeWireGroupObservedState struct {
	// Output only. [Output Only] Creation timestamp inRFC3339
	//  text format.
	// +kcc:proto:field=google.cloud.compute.v1.WireGroup.creation_timestamp
	CreationTimestamp *string `json:"creationTimestamp,omitempty"`

	// Output only. [Output Only] The unique identifier for the resource type. The server
	//  generates this identifier.
	// +kcc:proto:field=google.cloud.compute.v1.WireGroup.id
	ID *uint64 `json:"id,omitempty"`

	// Output only. [Output Only] Type of the resource. Alwayscompute#wireGroups for wire groups.
	// +kcc:proto:field=google.cloud.compute.v1.WireGroup.kind
	Kind *string `json:"kind,omitempty"`

	// Output only. [Output Only] Indicates whether there are wire changes yet to be processed.
	// +kcc:proto:field=google.cloud.compute.v1.WireGroup.reconciling
	Reconciling *bool `json:"reconciling,omitempty"`

	// Output only. [Output Only] Server-defined URL for the resource.
	// +kcc:proto:field=google.cloud.compute.v1.WireGroup.self_link
	SelfLink *string `json:"selfLink,omitempty"`

	// Output only. Topology details for the wire group configuration.
	// +kcc:proto:field=google.cloud.compute.v1.WireGroup.topology
	Topology *WireGroupTopology `json:"topology,omitempty"`

	// Output only. The single/redundant wire(s) managed by the wire group.
	// +kcc:proto:field=google.cloud.compute.v1.WireGroup.wires
	Wires []Wire `json:"wires,omitempty"`
}

// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// +kubebuilder:resource:categories=gcp,shortName=gcpcomputewiregroup;gcpcomputewiregroups
// +kubebuilder:subresource:status
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/managed-by-kcc=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/system=true"
// +kubebuilder:printcolumn:name="Age",JSONPath=".metadata.creationTimestamp",type="date"
// +kubebuilder:printcolumn:name="Ready",JSONPath=".status.conditions[?(@.type=='Ready')].status",type="string",description="When 'True', the most recent reconcile of the resource succeeded"
// +kubebuilder:printcolumn:name="Status",JSONPath=".status.conditions[?(@.type=='Ready')].reason",type="string",description="The reason for the value in 'Ready'"
// +kubebuilder:printcolumn:name="Status Age",JSONPath=".status.conditions[?(@.type=='Ready')].lastTransitionTime",type="date",description="The last transition time for the value in 'Status'"

// ComputeWireGroup is the Schema for the ComputeWireGroup API
// +k8s:openapi-gen=true
type ComputeWireGroup struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +required
	Spec   ComputeWireGroupSpec   `json:"spec,omitempty"`
	Status ComputeWireGroupStatus `json:"status,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// ComputeWireGroupList contains a list of ComputeWireGroup
type ComputeWireGroupList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []ComputeWireGroup `json:"items"`
}

func init() {
	SchemeBuilder.Register(&ComputeWireGroup{}, &ComputeWireGroupList{})
}
