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

package v1beta1

import (
	"github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var NetworkConnectivitySpokeGVK = GroupVersion.WithKind("NetworkConnectivitySpoke")

type SpokeHubRef struct {
	/* Immutable. The URI of the hub that this spoke is attached to.

	Allowed value: The Google Cloud resource name of a `NetworkConnectivityHub` resource (format: `projects/{{project}}/locations/global/hubs/{{name}}`). */
	// +optional
	External string `json:"external,omitempty"`

	/* Name of the referent. More info: https://kubernetes.io/docs/concepts/overview/working-with-objects/names/#names */
	// +optional
	Name string `json:"name,omitempty"`

	/* Namespace of the referent. More info: https://kubernetes.io/docs/concepts/overview/working-with-objects/namespaces/ */
	// +optional
	Namespace string `json:"namespace,omitempty"`
}

type SpokeInterconnectAttachmentRef struct {
	/* Allowed value: The `selfLink` field of a `ComputeInterconnectAttachment` resource. */
	// +optional
	External string `json:"external,omitempty"`

	/* Name of the referent. More info: https://kubernetes.io/docs/concepts/overview/working-with-objects/names/#names */
	// +optional
	Name string `json:"name,omitempty"`

	/* Namespace of the referent. More info: https://kubernetes.io/docs/concepts/overview/working-with-objects/namespaces/ */
	// +optional
	Namespace string `json:"namespace,omitempty"`
}

// +kcc:proto=mockgcp.cloud.networkconnectivity.v1.LinkedInterconnectAttachments
type SpokeLinkedInterconnectAttachments struct {
	/* Immutable. A value that controls whether site-to-site data transfer is enabled for these resources. Note that data transfer is available only in supported locations. */
	// +required
	SiteToSiteDataTransfer *bool `json:"siteToSiteDataTransfer"`

	/* Immutable. */
	// +required
	Uris []SpokeInterconnectAttachmentRef `json:"uris"`
}

type SpokeVirtualMachineRef struct {
	/* The URI of the virtual machine resource

	Allowed value: The `selfLink` field of a `ComputeInstance` resource. */
	// +optional
	External string `json:"external,omitempty"`

	/* Name of the referent. More info: https://kubernetes.io/docs/concepts/overview/working-with-objects/names/#names */
	// +optional
	Name string `json:"name,omitempty"`

	/* Namespace of the referent. More info: https://kubernetes.io/docs/concepts/overview/working-with-objects/namespaces/ */
	// +optional
	Namespace string `json:"namespace,omitempty"`
}

// +kcc:proto=mockgcp.cloud.networkconnectivity.v1.RouterApplianceInstance
type SpokeInstances struct {
	/* Immutable. The IP address on the VM to use for peering. */
	// +optional
	IPAddress *string `json:"ipAddress,omitempty"`

	/* Immutable. */
	// +optional
	VirtualMachineRef *SpokeVirtualMachineRef `json:"virtualMachineRef,omitempty"`
}

// +kcc:proto=mockgcp.cloud.networkconnectivity.v1.LinkedRouterApplianceInstances
type SpokeLinkedRouterApplianceInstances struct {
	/* Immutable. The list of router appliance instances */
	// +required
	Instances []SpokeInstances `json:"instances"`

	/* Immutable. A value that controls whether site-to-site data transfer is enabled for these resources. Note that data transfer is available only in supported locations. */
	// +required
	SiteToSiteDataTransfer *bool `json:"siteToSiteDataTransfer"`
}

type SpokeURIRef struct {
	/* The URI of the VPC network resource.

	Allowed value: The `selfLink` field of a `ComputeNetwork` resource. */
	// +optional
	External string `json:"external,omitempty"`

	/* Name of the referent. More info: https://kubernetes.io/docs/concepts/overview/working-with-objects/names/#names */
	// +optional
	Name string `json:"name,omitempty"`

	/* Namespace of the referent. More info: https://kubernetes.io/docs/concepts/overview/working-with-objects/namespaces/ */
	// +optional
	Namespace string `json:"namespace,omitempty"`
}

// +kcc:proto=mockgcp.cloud.networkconnectivity.v1.LinkedVpcNetwork
type SpokeLinkedVPCNetwork struct {
	/* Immutable. IP ranges encompassing the subnets to be excluded from peering. */
	// +optional
	ExcludeExportRanges []string `json:"excludeExportRanges,omitempty"`

	/* Immutable. */
	// +required
	URIRef *SpokeURIRef `json:"uriRef"`
}

type SpokeVPNTunnelRef struct {
	/* Allowed value: The `selfLink` field of a `ComputeVPNTunnel` resource. */
	// +optional
	External string `json:"external,omitempty"`

	/* Name of the referent. More info: https://kubernetes.io/docs/concepts/overview/working-with-objects/names/#names */
	// +optional
	Name string `json:"name,omitempty"`

	/* Namespace of the referent. More info: https://kubernetes.io/docs/concepts/overview/working-with-objects/namespaces/ */
	// +optional
	Namespace string `json:"namespace,omitempty"`
}

// +kcc:proto=mockgcp.cloud.networkconnectivity.v1.LinkedVpnTunnels
type SpokeLinkedVPNTunnels struct {
	/* Immutable. A value that controls whether site-to-site data transfer is enabled for these resources. Note that data transfer is available only in supported locations. */
	// +required
	SiteToSiteDataTransfer *bool `json:"siteToSiteDataTransfer"`

	/* Immutable. */
	// +required
	Uris []SpokeVPNTunnelRef `json:"uris"`
}

// +kcc:spec:proto=mockgcp.cloud.networkconnectivity.v1.Spoke
type NetworkConnectivitySpokeSpec struct {
	/* An optional description of the spoke. */
	// +optional
	Description *string `json:"description,omitempty"`

	/* Immutable. */
	// +required
	HubRef *SpokeHubRef `json:"hubRef"`

	/* Immutable. A collection of VLAN attachment resources. These resources should be redundant attachments that all advertise the same prefixes to Google Cloud. Alternatively, in active/passive configurations, all attachments should be capable of advertising the same prefixes. */
	// +optional
	LinkedInterconnectAttachments *SpokeLinkedInterconnectAttachments `json:"linkedInterconnectAttachments,omitempty"`

	/* Immutable. The URIs of linked Router appliance resources */
	// +optional
	LinkedRouterApplianceInstances *SpokeLinkedRouterApplianceInstances `json:"linkedRouterApplianceInstances,omitempty"`

	/* Immutable. VPC network that is associated with the spoke. */
	// +optional
	LinkedVPCNetwork *SpokeLinkedVPCNetwork `json:"linkedVPCNetwork,omitempty"`

	/* Immutable. The URIs of linked VPN tunnel resources */
	// +optional
	LinkedVPNTunnels *SpokeLinkedVPNTunnels `json:"linkedVpnTunnels,omitempty"`

	/* Immutable. The location for the resource */
	// +required
	Location string `json:"location"`

	/* Immutable. The Project that this resource belongs to. */
	// +required
	ProjectRef *refs.ProjectRef `json:"projectRef"`

	/* Immutable. Optional. The name of the resource. Used for creation and acquisition. When unset, the value of `metadata.name` is used as the default. */
	// +optional
	ResourceID *string `json:"resourceID,omitempty"`
}

type NetworkConnectivitySpokeStatus struct {
	/* Conditions represent the latest available observation of the resource's current state. */
	Conditions []v1alpha1.Condition `json:"conditions,omitempty"`

	/* ObservedGeneration is the generation of the resource that was most recently observed by the Config Connector controller. If this is equal to metadata.generation, then that means that the current reported status reflects the most recent desired state of the resource. */
	// +optional
	ObservedGeneration *int `json:"observedGeneration,omitempty"`

	/* A unique specifier for the NetworkConnectivitySpoke resource in GCP. */
	// +optional
	ExternalRef *string `json:"externalRef,omitempty"`

	/* Output only. The time the spoke was created. */
	// +optional
	// +kubebuilder:validation:Format=date-time
	CreateTime *string `json:"createTime,omitempty"`

	/* Output only. The current lifecycle state of this spoke. Possible values: STATE_UNSPECIFIED, CREATING, ACTIVE, DELETING */
	// +optional
	State *string `json:"state,omitempty"`

	/* Output only. The Google-generated UUID for the spoke. This value is unique across all spoke resources. If a spoke is deleted and another with the same name is created, the new spoke is assigned a different unique_id. */
	// +optional
	UniqueID *string `json:"uniqueId,omitempty"`

	/* Output only. The time the spoke was last updated. */
	// +optional
	// +kubebuilder:validation:Format=date-time
	UpdateTime *string `json:"updateTime,omitempty"`
}

// NetworkConnectivitySpokeObservedState is the state of the NetworkConnectivitySpoke resource as most recently observed in GCP.
// +kcc:observedstate:proto=mockgcp.cloud.networkconnectivity.v1.Spoke
type NetworkConnectivitySpokeObservedState struct {
}

// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// +kubebuilder:resource:categories=gcp,shortName=gcpnetworkconnectivityspoke;gcpnetworkconnectivityspokes
// +kubebuilder:subresource:status
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/dcl2crd=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/managed-by-kcc=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/stability-level=stable"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/system=true"
// +kubebuilder:printcolumn:name="Age",JSONPath=".metadata.creationTimestamp",type="date"
// +kubebuilder:printcolumn:name="Ready",JSONPath=".status.conditions[?(@.type=='Ready')].status",type="string",description="When 'True', the most recent reconcile of the resource succeeded"
// +kubebuilder:printcolumn:name="Status",JSONPath=".status.conditions[?(@.type=='Ready')].reason",type="string",description="The reason for the value in 'Ready'"
// +kubebuilder:printcolumn:name="Status Age",JSONPath=".status.conditions[?(@.type=='Ready')].lastTransitionTime",type="date",description="The last transition time for the value in 'Status'"

// +k8s:openapi-gen=true
type NetworkConnectivitySpoke struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +required
	Spec   NetworkConnectivitySpokeSpec   `json:"spec,omitempty"`
	Status NetworkConnectivitySpokeStatus `json:"status,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// NetworkConnectivitySpokeList contains a list of NetworkConnectivitySpoke
type NetworkConnectivitySpokeList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []NetworkConnectivitySpoke `json:"items"`
}

func init() {
	SchemeBuilder.Register(&NetworkConnectivitySpoke{}, &NetworkConnectivitySpokeList{})
}
