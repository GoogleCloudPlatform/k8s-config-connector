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

// API sources for DomainsRegistration, recorded by generate-types:
// +kcc:source:proto=https://github.com/googleapis/googleapis/blob/1765b559c42386788ff0c6412491277b4791107a/google/cloud/domains/v1/domains.proto
// +kcc:source:service-docs=https://cloud.google.com/domains/
// +kcc:source:resource-docs=https://docs.cloud.google.com/domains/docs/reference/rest/v1/projects.locations.registrations

package v1alpha1

import (
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var DomainsRegistrationGVK = GroupVersion.WithKind("DomainsRegistration")

// DomainsRegistrationSpec defines the desired state of DomainsRegistration
// +kcc:spec:proto=google.cloud.domains.v1.Registration
// +kcc:required-from-proto
type DomainsRegistrationSpec struct {
	// The project that this resource belongs to.
	ProjectRef *refsv1beta1.ProjectRef `json:"projectRef"`

	// The location of this resource.
	Location *string `json:"location"`

	// The DomainsRegistration name. If not given, the metadata.name will be used.
	ResourceID *string `json:"resourceID,omitempty"`
	// Required. Immutable. The domain name. Unicode domain names must be expressed in Punycode format.
	// +kcc:proto:field=google.cloud.domains.v1.Registration.domain_name
	// +required
	DomainName *string `json:"domainName,omitempty"`

	// Set of labels associated with the `Registration`.
	// +kcc:proto:field=google.cloud.domains.v1.Registration.labels
	Labels map[string]string `json:"labels,omitempty"`

	// Settings for management of the `Registration`, including renewal, billing,
	//  and transfer. You cannot update these with the `UpdateRegistration`
	//  method. To update these settings, use the `ConfigureManagementSettings`
	//  method.
	// +kcc:proto:field=google.cloud.domains.v1.Registration.management_settings
	ManagementSettings *ManagementSettings `json:"managementSettings,omitempty"`

	// Settings controlling the DNS configuration of the `Registration`. You
	//  cannot update these with the `UpdateRegistration` method. To update these
	//  settings, use the `ConfigureDnsSettings` method.
	// +kcc:proto:field=google.cloud.domains.v1.Registration.dns_settings
	DNSSettings *DNSSettings `json:"dnsSettings,omitempty"`

	// Required. Settings for contact information linked to the `Registration`. You cannot
	//  update these with the `UpdateRegistration` method. To update these
	//  settings, use the `ConfigureContactSettings` method.
	// +kcc:proto:field=google.cloud.domains.v1.Registration.contact_settings
	// +required
	ContactSettings *ContactSettings `json:"contactSettings,omitempty"`
}

// DomainsRegistrationStatus defines the config connector machine state of DomainsRegistration
type DomainsRegistrationStatus struct {
	/* Conditions represent the latest available observations of the
	   object's current state. */
	Conditions []v1alpha1.Condition `json:"conditions,omitempty"`

	// ObservedGeneration is the generation of the resource that was most recently observed by the Config Connector controller. If this is equal to metadata.generation, then that means that the current reported status reflects the most recent desired state of the resource.
	ObservedGeneration *int64 `json:"observedGeneration,omitempty"`

	// A unique specifier for the DomainsRegistration resource in GCP.
	ExternalRef *string `json:"externalRef,omitempty"`

	// ObservedState is the state of the resource as most recently observed in GCP.
	ObservedState *DomainsRegistrationObservedState `json:"observedState,omitempty"`
}

// DomainsRegistrationObservedState is the state of the DomainsRegistration resource as most recently observed in GCP.
// +kcc:observedstate:proto=google.cloud.domains.v1.Registration
type DomainsRegistrationObservedState struct {
	// Output only. The creation timestamp of the `Registration` resource.
	// +kcc:proto:field=google.cloud.domains.v1.Registration.create_time
	CreateTime *string `json:"createTime,omitempty"`

	// Output only. The expiration timestamp of the `Registration`.
	// +kcc:proto:field=google.cloud.domains.v1.Registration.expire_time
	ExpireTime *string `json:"expireTime,omitempty"`

	// Output only. The state of the `Registration`
	// +kcc:proto:field=google.cloud.domains.v1.Registration.state
	State *string `json:"state,omitempty"`

	// Output only. The set of issues with the `Registration` that require attention.
	// +kcc:proto:field=google.cloud.domains.v1.Registration.issues
	Issues []string `json:"issues,omitempty"`

	// Settings for management of the `Registration`, including renewal, billing,
	//  and transfer. You cannot update these with the `UpdateRegistration`
	//  method. To update these settings, use the `ConfigureManagementSettings`
	//  method.
	// +kcc:proto:field=google.cloud.domains.v1.Registration.management_settings
	ManagementSettings *ManagementSettingsObservedState `json:"managementSettings,omitempty"`

	// Settings controlling the DNS configuration of the `Registration`. You
	//  cannot update these with the `UpdateRegistration` method. To update these
	//  settings, use the `ConfigureDnsSettings` method.
	// +kcc:proto:field=google.cloud.domains.v1.Registration.dns_settings
	DNSSettings *DNSSettingsObservedState `json:"dnsSettings,omitempty"`

	// Output only. Pending contact settings for the `Registration`. Updates to the
	//  `contact_settings` field that change its `registrant_contact` or `privacy`
	//  fields require email confirmation by the `registrant_contact`
	//  before taking effect. This field is set only if there are pending updates
	//  to the `contact_settings` that have not been confirmed. To confirm the
	//  changes, the `registrant_contact` must follow the instructions in the
	//  email they receive.
	// +kcc:proto:field=google.cloud.domains.v1.Registration.pending_contact_settings
	PendingContactSettings *ContactSettingsObservedState `json:"pendingContactSettings,omitempty"`

	// Output only. Set of options for the `contact_settings.privacy` field that this
	//  `Registration` supports.
	// +kcc:proto:field=google.cloud.domains.v1.Registration.supported_privacy
	SupportedPrivacy []string `json:"supportedPrivacy,omitempty"`
}

// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// +kubebuilder:resource:categories=gcp,shortName=gcpdomainsregistration;gcpdomainsregistrations
// +kubebuilder:subresource:status
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/managed-by-kcc=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/system=true"
// +kubebuilder:printcolumn:name="Age",JSONPath=".metadata.creationTimestamp",type="date"
// +kubebuilder:printcolumn:name="Ready",JSONPath=".status.conditions[?(@.type=='Ready')].status",type="string",description="When 'True', the most recent reconcile of the resource succeeded"
// +kubebuilder:printcolumn:name="Status",JSONPath=".status.conditions[?(@.type=='Ready')].reason",type="string",description="The reason for the value in 'Ready'"
// +kubebuilder:printcolumn:name="Status Age",JSONPath=".status.conditions[?(@.type=='Ready')].lastTransitionTime",type="date",description="The last transition time for the value in 'Status'"

// DomainsRegistration is the Schema for the DomainsRegistration API
// +k8s:openapi-gen=true
type DomainsRegistration struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +required
	Spec   DomainsRegistrationSpec   `json:"spec,omitempty"`
	Status DomainsRegistrationStatus `json:"status,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// DomainsRegistrationList contains a list of DomainsRegistration
type DomainsRegistrationList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []DomainsRegistration `json:"items"`
}

func init() {
	SchemeBuilder.Register(&DomainsRegistration{}, &DomainsRegistrationList{})
}
