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

// API sources for ManagedIdentitiesDomain, recorded by generate-types:
// +kcc:source:proto=https://github.com/googleapis/googleapis/blob/1765b559c42386788ff0c6412491277b4791107a/google/cloud/managedidentities/v1/resource.proto
// +kcc:source:service-docs=https://cloud.google.com/managed-microsoft-ad/
// +kcc:guess=source-link reason=verify-resource-docs-link
// +kcc:source:resource-docs=https://docs.cloud.google.com/managed-microsoft-ad/docs/reference/rest/v1/projects.locations.domains

package v1alpha1

import (
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var ManagedIdentitiesDomainGVK = GroupVersion.WithKind("ManagedIdentitiesDomain")

// ManagedIdentitiesDomainSpec defines the desired state of ManagedIdentitiesDomain
// +kcc:spec:proto=google.cloud.managedidentities.v1.Domain
// +kcc:required-from-proto
type ManagedIdentitiesDomainSpec struct {
	// The project that this resource belongs to.
	ProjectRef *refsv1beta1.ProjectRef `json:"projectRef"`

	// The location of this resource.
	Location *string `json:"location"`

	// The ManagedIdentitiesDomain name. If not given, the metadata.name will be used.
	ResourceID *string `json:"resourceID,omitempty"`
	// Optional. Resource labels that can contain user-provided metadata.
	// +kcc:proto:field=google.cloud.managedidentities.v1.Domain.labels
	Labels map[string]string `json:"labels,omitempty"`

	// Optional. The full names of the Google Compute Engine
	//  [networks](/compute/docs/networks-and-firewalls#networks) the domain
	//  instance is connected to. Networks can be added using UpdateDomain.
	//  The domain is only available on networks listed in `authorized_networks`.
	//  If CIDR subnets overlap between networks, domain creation will fail.
	// +kcc:proto:field=google.cloud.managedidentities.v1.Domain.authorized_networks
	AuthorizedNetworks []string `json:"authorizedNetworks,omitempty"`

	// Required. The CIDR range of internal addresses that are reserved for this
	//  domain. Reserved networks must be /24 or larger. Ranges must be
	//  unique and non-overlapping with existing subnets in
	//  [Domain].[authorized_networks].
	// +kcc:proto:field=google.cloud.managedidentities.v1.Domain.reserved_ip_range
	// +required
	ReservedIPRange *string `json:"reservedIPRange,omitempty"`

	// Required. Locations where domain needs to be provisioned.
	//  [regions][compute/docs/regions-zones/]
	//  e.g. us-west1 or us-east4
	//  Service supports up to 4 locations at once. Each location will use a /26
	//  block.
	// +kcc:proto:field=google.cloud.managedidentities.v1.Domain.locations
	// +required
	Locations []string `json:"locations,omitempty"`

	// Optional. The name of delegated administrator account used to perform
	//  Active Directory operations. If not specified, `setupadmin` will be used.
	// +kcc:proto:field=google.cloud.managedidentities.v1.Domain.admin
	Admin *string `json:"admin,omitempty"`
}

// ManagedIdentitiesDomainStatus defines the config connector machine state of ManagedIdentitiesDomain
type ManagedIdentitiesDomainStatus struct {
	/* Conditions represent the latest available observations of the
	   object's current state. */
	Conditions []v1alpha1.Condition `json:"conditions,omitempty"`

	// ObservedGeneration is the generation of the resource that was most recently observed by the Config Connector controller. If this is equal to metadata.generation, then that means that the current reported status reflects the most recent desired state of the resource.
	ObservedGeneration *int64 `json:"observedGeneration,omitempty"`

	// A unique specifier for the ManagedIdentitiesDomain resource in GCP.
	ExternalRef *string `json:"externalRef,omitempty"`

	// ObservedState is the state of the resource as most recently observed in GCP.
	ObservedState *ManagedIdentitiesDomainObservedState `json:"observedState,omitempty"`
}

// ManagedIdentitiesDomainObservedState is the state of the ManagedIdentitiesDomain resource as most recently observed in GCP.
// +kcc:observedstate:proto=google.cloud.managedidentities.v1.Domain
type ManagedIdentitiesDomainObservedState struct {
	// Output only. The fully-qualified domain name of the exposed domain used by
	//  clients to connect to the service. Similar to what would be chosen for an
	//  Active Directory set up on an internal network.
	// +kcc:proto:field=google.cloud.managedidentities.v1.Domain.fqdn
	FQDN *string `json:"fqdn,omitempty"`

	// Output only. The time the instance was created.
	// +kcc:proto:field=google.cloud.managedidentities.v1.Domain.create_time
	CreateTime *string `json:"createTime,omitempty"`

	// Output only. The last update time.
	// +kcc:proto:field=google.cloud.managedidentities.v1.Domain.update_time
	UpdateTime *string `json:"updateTime,omitempty"`

	// Output only. The current state of this domain.
	// +kcc:proto:field=google.cloud.managedidentities.v1.Domain.state
	State *string `json:"state,omitempty"`

	// Output only. Additional information about the current status of this
	//  domain, if available.
	// +kcc:proto:field=google.cloud.managedidentities.v1.Domain.status_message
	StatusMessage *string `json:"statusMessage,omitempty"`

	// Output only. The current trusts associated with the domain.
	// +kcc:proto:field=google.cloud.managedidentities.v1.Domain.trusts
	Trusts []TrustObservedState `json:"trusts,omitempty"`
}

// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// +kubebuilder:resource:categories=gcp,shortName=gcpmanagedidentitiesdomain;gcpmanagedidentitiesdomains
// +kubebuilder:subresource:status
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/managed-by-kcc=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/system=true"
// +kubebuilder:printcolumn:name="Age",JSONPath=".metadata.creationTimestamp",type="date"
// +kubebuilder:printcolumn:name="Ready",JSONPath=".status.conditions[?(@.type=='Ready')].status",type="string",description="When 'True', the most recent reconcile of the resource succeeded"
// +kubebuilder:printcolumn:name="Status",JSONPath=".status.conditions[?(@.type=='Ready')].reason",type="string",description="The reason for the value in 'Ready'"
// +kubebuilder:printcolumn:name="Status Age",JSONPath=".status.conditions[?(@.type=='Ready')].lastTransitionTime",type="date",description="The last transition time for the value in 'Status'"

// ManagedIdentitiesDomain is the Schema for the ManagedIdentitiesDomain API
// +k8s:openapi-gen=true
type ManagedIdentitiesDomain struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +required
	Spec   ManagedIdentitiesDomainSpec   `json:"spec,omitempty"`
	Status ManagedIdentitiesDomainStatus `json:"status,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// ManagedIdentitiesDomainList contains a list of ManagedIdentitiesDomain
type ManagedIdentitiesDomainList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []ManagedIdentitiesDomain `json:"items"`
}

func init() {
	SchemeBuilder.Register(&ManagedIdentitiesDomain{}, &ManagedIdentitiesDomainList{})
}
