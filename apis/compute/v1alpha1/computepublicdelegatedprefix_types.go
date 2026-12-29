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

// API sources for ComputePublicDelegatedPrefix, recorded by generate-types:
// +kcc:source:proto=https://github.com/googleapis/googleapis/blob/1765b559c42386788ff0c6412491277b4791107a/google/cloud/compute/v1/compute.proto
// +kcc:source:service-docs=https://developers.google.com/compute/docs/reference/latest/
// +kcc:source:resource-docs=https://cloud.google.com/compute/docs/reference/rest/v1/publicDelegatedPrefixes

package v1alpha1

import (
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var ComputePublicDelegatedPrefixGVK = GroupVersion.WithKind("ComputePublicDelegatedPrefix")

// ComputePublicDelegatedPrefixSpec defines the desired state of ComputePublicDelegatedPrefix
// +kcc:spec:proto=google.cloud.compute.v1.PublicDelegatedPrefix
// +kcc:required-from-proto
type ComputePublicDelegatedPrefixSpec struct {
	// The project that this resource belongs to.
	// +required
	ProjectRef *refsv1beta1.ProjectRef `json:"projectRef"`

	// Location represents the geographical location of the ComputePublicDelegatedPrefix. Specify a region name or "global" for global resources. Reference: GCP definition of regions/zones (https://cloud.google.com/compute/docs/regions-zones/)
	// +required
	Location string `json:"location"`

	// The ComputePublicDelegatedPrefix name. If not given, the metadata.name will be used.
	ResourceID *string `json:"resourceID,omitempty"`

	// The allocatable prefix length supported by this public delegated prefix. This field is optional and cannot be set for prefixes in DELEGATION mode. It cannot be set for IPv4 prefixes either, and it always defaults to 32.
	// +kcc:proto:field=google.cloud.compute.v1.PublicDelegatedPrefix.allocatable_prefix_length
	AllocatablePrefixLength *int32 `json:"allocatablePrefixLength,omitempty"`

	// An optional description of this resource. Provide this property when you create the resource.
	// +kcc:proto:field=google.cloud.compute.v1.PublicDelegatedPrefix.description
	Description *string `json:"description,omitempty"`

	// Fingerprint of this resource. A hash of the contents stored in this object. This field is used in optimistic locking. This field will be ignored when inserting a new PublicDelegatedPrefix. An up-to-date fingerprint must be provided in order to update the PublicDelegatedPrefix, otherwise the request will fail with error 412 conditionNotMet. To see the latest fingerprint, make a get() request to retrieve a PublicDelegatedPrefix.
	// +kcc:proto:field=google.cloud.compute.v1.PublicDelegatedPrefix.fingerprint
	Fingerprint *string `json:"fingerprint,omitempty"`

	// The IP address range, in CIDR format, represented by this public delegated prefix.
	// +kcc:proto:field=google.cloud.compute.v1.PublicDelegatedPrefix.ip_cidr_range
	IPCIDRRange *string `json:"ipCIDRRange,omitempty"`

	// If true, the prefix will be live migrated.
	// +kcc:proto:field=google.cloud.compute.v1.PublicDelegatedPrefix.is_live_migration
	IsLiveMigration *bool `json:"isLiveMigration,omitempty"`

	// The public delegated prefix mode for IPv6 only.
	//  Check the Mode enum for the list of possible values.
	// +kcc:proto:field=google.cloud.compute.v1.PublicDelegatedPrefix.mode
	Mode *string `json:"mode,omitempty"`

	// The URL of parent prefix. Either PublicAdvertisedPrefix or PublicDelegatedPrefix.
	// This can refer to a ComputePublicAdvertisedPrefix or another ComputePublicDelegatedPrefix in the same or another project/region; kept as a URL string to support both resource types.
	// +kcc:proto:field=google.cloud.compute.v1.PublicDelegatedPrefix.parent_prefix
	ParentPrefix *string `json:"parentPrefix,omitempty"`

	// The list of sub public delegated prefixes that exist for this public delegated prefix.
	// +kcc:proto:field=google.cloud.compute.v1.PublicDelegatedPrefix.public_delegated_sub_prefixs
	PublicDelegatedSubPrefixs []PublicDelegatedPrefixPublicDelegatedSubPrefix `json:"publicDelegatedSubPrefixs,omitempty"`
}

// PublicDelegatedPrefixPublicDelegatedSubPrefix defines the desired state of a sub public delegated prefix.
// +kcc:proto=google.cloud.compute.v1.PublicDelegatedPrefixPublicDelegatedSubPrefix
type PublicDelegatedPrefixPublicDelegatedSubPrefix struct {
	// The allocatable prefix length supported by this PublicDelegatedSubPrefix.
	// +kcc:proto:field=google.cloud.compute.v1.PublicDelegatedPrefixPublicDelegatedSubPrefix.allocatable_prefix_length
	AllocatablePrefixLength *int32 `json:"allocatablePrefixLength,omitempty"`

	// Name of the project scoping this PublicDelegatedSubPrefix.
	// +kcc:proto:field=google.cloud.compute.v1.PublicDelegatedPrefixPublicDelegatedSubPrefix.delegatee_project
	DelegateeProject *string `json:"delegateeProject,omitempty"`

	// An optional description of this resource. Provide this property when you create the resource.
	// +kcc:proto:field=google.cloud.compute.v1.PublicDelegatedPrefixPublicDelegatedSubPrefix.description
	Description *string `json:"description,omitempty"`

	// The IP address range, in CIDR format, represented by this sub public delegated prefix.
	// +kcc:proto:field=google.cloud.compute.v1.PublicDelegatedPrefixPublicDelegatedSubPrefix.ip_cidr_range
	IPCIDRRange *string `json:"ipCIDRRange,omitempty"`

	// Whether the sub prefix is delegated to create Address resources in the delegatee project.
	// +kcc:proto:field=google.cloud.compute.v1.PublicDelegatedPrefixPublicDelegatedSubPrefix.is_address
	IsAddress *bool `json:"isAddress,omitempty"`

	// The PublicDelegatedSubPrefix mode for IPv6 only.
	//  Check the Mode enum for the list of possible values.
	// +kcc:proto:field=google.cloud.compute.v1.PublicDelegatedPrefixPublicDelegatedSubPrefix.mode
	Mode *string `json:"mode,omitempty"`

	// The name of the sub public delegated prefix.
	// +kcc:proto:field=google.cloud.compute.v1.PublicDelegatedPrefixPublicDelegatedSubPrefix.name
	Name *string `json:"name,omitempty"`
}

// PublicDelegatedPrefixPublicDelegatedSubPrefixObservedState is the observed state of a sub public delegated prefix.
// +kcc:proto=google.cloud.compute.v1.PublicDelegatedPrefixPublicDelegatedSubPrefix
type PublicDelegatedPrefixPublicDelegatedSubPrefixObservedState struct {
	// The allocatable prefix length supported by this PublicDelegatedSubPrefix.
	// +kcc:proto:field=google.cloud.compute.v1.PublicDelegatedPrefixPublicDelegatedSubPrefix.allocatable_prefix_length
	AllocatablePrefixLength *int32 `json:"allocatablePrefixLength,omitempty"`

	// Name of the project scoping this PublicDelegatedSubPrefix.
	// +kcc:proto:field=google.cloud.compute.v1.PublicDelegatedPrefixPublicDelegatedSubPrefix.delegatee_project
	DelegateeProject *string `json:"delegateeProject,omitempty"`

	// An optional description of this resource. Provide this property when you create the resource.
	// +kcc:proto:field=google.cloud.compute.v1.PublicDelegatedPrefixPublicDelegatedSubPrefix.description
	Description *string `json:"description,omitempty"`

	// The IP address range, in CIDR format, represented by this sub public delegated prefix.
	// +kcc:proto:field=google.cloud.compute.v1.PublicDelegatedPrefixPublicDelegatedSubPrefix.ip_cidr_range
	IPCIDRRange *string `json:"ipCIDRRange,omitempty"`

	// Whether the sub prefix is delegated to create Address resources in the delegatee project.
	// +kcc:proto:field=google.cloud.compute.v1.PublicDelegatedPrefixPublicDelegatedSubPrefix.is_address
	IsAddress *bool `json:"isAddress,omitempty"`

	// The PublicDelegatedSubPrefix mode for IPv6 only.
	//  Check the Mode enum for the list of possible values.
	// +kcc:proto:field=google.cloud.compute.v1.PublicDelegatedPrefixPublicDelegatedSubPrefix.mode
	Mode *string `json:"mode,omitempty"`

	// The name of the sub public delegated prefix.
	// +kcc:proto:field=google.cloud.compute.v1.PublicDelegatedPrefixPublicDelegatedSubPrefix.name
	Name *string `json:"name,omitempty"`

	// [Output Only] The region of the sub public delegated prefix if it is regional. If absent, the sub prefix is global.
	// +kcc:proto:field=google.cloud.compute.v1.PublicDelegatedPrefixPublicDelegatedSubPrefix.region
	Region *string `json:"region,omitempty"`

	// [Output Only] The status of the sub public delegated prefix.
	//  Check the Status enum for the list of possible values.
	// +kcc:proto:field=google.cloud.compute.v1.PublicDelegatedPrefixPublicDelegatedSubPrefix.status
	Status *string `json:"status,omitempty"`
}

// ComputePublicDelegatedPrefixStatus defines the config connector machine state of ComputePublicDelegatedPrefix
type ComputePublicDelegatedPrefixStatus struct {
	/* Conditions represent the latest available observations of the
	   object's current state. */
	Conditions []v1alpha1.Condition `json:"conditions,omitempty"`

	// ObservedGeneration is the generation of the resource that was most recently observed by the Config Connector controller. If this is equal to metadata.generation, then that means that the current reported status reflects the most recent desired state of the resource.
	ObservedGeneration *int64 `json:"observedGeneration,omitempty"`

	// A unique specifier for the ComputePublicDelegatedPrefix resource in GCP.
	ExternalRef *string `json:"externalRef,omitempty"`

	// ObservedState is the state of the resource as most recently observed in GCP.
	ObservedState *ComputePublicDelegatedPrefixObservedState `json:"observedState,omitempty"`
}

// ComputePublicDelegatedPrefixObservedState is the state of the ComputePublicDelegatedPrefix resource as most recently observed in GCP.
// +kcc:observedstate:proto=google.cloud.compute.v1.PublicDelegatedPrefix
type ComputePublicDelegatedPrefixObservedState struct {
	// [Output Only] The version of BYOIP API.
	//  Check the ByoipApiVersion enum for the list of possible values.
	// +kcc:proto:field=google.cloud.compute.v1.PublicDelegatedPrefix.byoip_api_version
	ByoipAPIVersion *string `json:"byoipAPIVersion,omitempty"`

	// [Output Only] Creation timestamp in RFC3339 text format.
	// +kcc:proto:field=google.cloud.compute.v1.PublicDelegatedPrefix.creation_timestamp
	CreationTimestamp *string `json:"creationTimestamp,omitempty"`

	// [Output Only] The unique identifier for the resource type. The server generates this identifier.
	// +kcc:proto:field=google.cloud.compute.v1.PublicDelegatedPrefix.id
	ID *uint64 `json:"id,omitempty"`

	// [Output Only] Type of the resource. Always compute#publicDelegatedPrefix for public delegated prefixes.
	// +kcc:proto:field=google.cloud.compute.v1.PublicDelegatedPrefix.kind
	Kind *string `json:"kind,omitempty"`

	// [Output Only] The list of sub public delegated prefixes that exist for this public delegated prefix.
	// +kcc:proto:field=google.cloud.compute.v1.PublicDelegatedPrefix.public_delegated_sub_prefixs
	PublicDelegatedSubPrefixs []PublicDelegatedPrefixPublicDelegatedSubPrefixObservedState `json:"publicDelegatedSubPrefixs,omitempty"`

	// [Output Only] URL of the region where the public delegated prefix resides. This field applies only to the region resource. You must specify this field as part of the HTTP request URL. It is not settable as a field in the request body.
	// +kcc:proto:field=google.cloud.compute.v1.PublicDelegatedPrefix.region
	Region *string `json:"region,omitempty"`

	// [Output Only] Server-defined URL for the resource.
	// +kcc:proto:field=google.cloud.compute.v1.PublicDelegatedPrefix.self_link
	SelfLink *string `json:"selfLink,omitempty"`

	// [Output Only] The status of the public delegated prefix, which can be one of following values: - `INITIALIZING` The public delegated prefix is being initialized and addresses cannot be created yet. - `READY_TO_ANNOUNCE` The public delegated prefix is a live migration prefix and is active. - `ANNOUNCED` The public delegated prefix is announced and ready to use. - `DELETING` The public delegated prefix is being deprovsioned.
	//  Check the Status enum for the list of possible values.
	// +kcc:proto:field=google.cloud.compute.v1.PublicDelegatedPrefix.status
	Status *string `json:"status,omitempty"`
}

// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// +kubebuilder:resource:categories=gcp,shortName=gcpcomputepublicdelegatedprefix;gcpcomputepublicdelegatedprefixes
// +kubebuilder:subresource:status
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/managed-by-kcc=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/system=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/experimental=true"
// +kubebuilder:printcolumn:name="Age",JSONPath=".metadata.creationTimestamp",type="date"
// +kubebuilder:printcolumn:name="Ready",JSONPath=".status.conditions[?(@.type=='Ready')].status",type="string",description="When 'True', the most recent reconcile of the resource succeeded"
// +kubebuilder:printcolumn:name="Status",JSONPath=".status.conditions[?(@.type=='Ready')].reason",type="string",description="The reason for the value in 'Ready'"
// +kubebuilder:printcolumn:name="Status Age",JSONPath=".status.conditions[?(@.type=='Ready')].lastTransitionTime",type="date",description="The last transition time for the value in 'Status'"

// ComputePublicDelegatedPrefix is the Schema for the ComputePublicDelegatedPrefix API
// +k8s:openapi-gen=true
type ComputePublicDelegatedPrefix struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +required
	Spec   ComputePublicDelegatedPrefixSpec   `json:"spec,omitempty"`
	Status ComputePublicDelegatedPrefixStatus `json:"status,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// ComputePublicDelegatedPrefixList contains a list of ComputePublicDelegatedPrefix
type ComputePublicDelegatedPrefixList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []ComputePublicDelegatedPrefix `json:"items"`
}

func init() {
	SchemeBuilder.Register(&ComputePublicDelegatedPrefix{}, &ComputePublicDelegatedPrefixList{})
}
