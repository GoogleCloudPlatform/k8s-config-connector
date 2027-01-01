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

// +kcc:spec:proto=google.cloud.networksecurity.v1beta1.ServerTlsPolicy
type NetworkSecurityServerTLSPolicySpec struct {
	// The project that this resource belongs to.
	ProjectRef *refs.ProjectRef `json:"projectRef,omitempty"`

	// The location of this resource.
	// +required
	Location string `json:"location"`

	// The NetworkSecurityServerTLSPolicy name. If not given, the metadata.name will be used.
	ResourceID *string `json:"resourceID,omitempty"`

	/* Optional. Free-text description of the resource. */
	// +kcc:proto:field=google.cloud.networksecurity.v1beta1.ServerTlsPolicy.description
	Description *string `json:"description,omitempty"`

	/* Optional. Determines if server allows plaintext connections. If set to true, server allows plain text connections. By default, it is set to false. This setting is not exclusive of other encryption modes. For example, if allow_open and mtls_policy are set, server allows both plain text and mTLS connections. See documentation of other encryption modes to confirm compatibility. */
	// +kcc:proto:field=google.cloud.networksecurity.v1beta1.ServerTlsPolicy.allow_open
	AllowOpen *bool `json:"allowOpen,omitempty"`

	/* Optional. Defines a mechanism to provision server identity (public and private keys). Cannot be combined with allow_open as a permissive mode that allows both plain text and TLS is not supported. */
	// +kcc:proto:field=google.cloud.networksecurity.v1beta1.ServerTlsPolicy.server_certificate
	ServerCertificate *CertificateProvider `json:"serverCertificate,omitempty"`

	/* Optional. Defines a mechanism to provision peer validation certificates for peer to peer authentication (Mutual TLS - mTLS). If not specified, client certificate will not be requested. The connection is treated as TLS and not mTLS. If allow_open and mtls_policy are set, server allows both plain text and mTLS connections. */
	// +kcc:proto:field=google.cloud.networksecurity.v1beta1.ServerTlsPolicy.mtls_policy
	MtlsPolicy *ServerTLSPolicy_MtlsPolicy `json:"mtlsPolicy,omitempty"`
}

// +kcc:proto=google.cloud.networksecurity.v1beta1.ServerTlsPolicy.MTLSPolicy
type ServerTLSPolicy_MtlsPolicy struct {
	/* Required. Defines the mechanism to obtain the Certificate Authority certificate to validate the client certificate. */
	// +required
	// +kcc:proto:field=google.cloud.networksecurity.v1beta1.ServerTlsPolicy.MTLSPolicy.client_validation_ca
	ClientValidationCA []ValidationCA `json:"clientValidationCa"`
}

type NetworkSecurityServerTLSPolicyStatus struct {
	/* Conditions represent the latest available observations of the
	   object's current state. */
	Conditions []v1alpha1.Condition `json:"conditions,omitempty"`

	// ObservedGeneration is the generation of the resource that was most recently observed by the Config Connector controller. If this is equal to metadata.generation, then that means that the current reported status reflects the most recent desired state of the resource.
	ObservedGeneration *int `json:"observedGeneration,omitempty"`

	// A unique specifier for the NetworkSecurityServerTLSPolicy resource in GCP.
	ExternalRef *string `json:"externalRef,omitempty"`

	// Output only. The timestamp when the resource was created.
	// +kubebuilder:validation:Format=date-time
	// +kcc:proto:field=google.cloud.networksecurity.v1beta1.ServerTlsPolicy.create_time
	CreateTime *string `json:"createTime,omitempty"`

	// Output only. The timestamp when the resource was updated.
	// +kubebuilder:validation:Format=date-time
	// +kcc:proto:field=google.cloud.networksecurity.v1beta1.ServerTlsPolicy.update_time
	UpdateTime *string `json:"updateTime,omitempty"`
}

// +kcc:observedstate:proto=google.cloud.networksecurity.v1beta1.ServerTlsPolicy
type NetworkSecurityServerTLSPolicyObservedState struct {
}

// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// +kubebuilder:resource:categories=gcp,shortName=gcpnetworksecurityservertlspolicy;gcpnetworksecurityservertlspolicies
// +kubebuilder:subresource:status
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/managed-by-kcc=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/system=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/stability-level=stable"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/dcl2crd=true"
// +kubebuilder:printcolumn:name="Age",JSONPath=".metadata.creationTimestamp",type="date"
// +kubebuilder:printcolumn:name="Ready",JSONPath=".status.conditions[?(@.type=='Ready')].status",type="string",description="When 'True', the most recent reconcile of the resource succeeded"
// +kubebuilder:printcolumn:name="Status",JSONPath=".status.conditions[?(@.type=='Ready')].reason",type="string",description="The reason for the value in 'Ready'"
// +kubebuilder:printcolumn:name="Status Age",JSONPath=".status.conditions[?(@.type=='Ready')].lastTransitionTime",type="date",description="The last transition time for the value in 'Status'"

// NetworkSecurityServerTLSPolicy is the Schema for the NetworkSecurityServerTLSPolicy API
// +k8s:openapi-gen=true
type NetworkSecurityServerTLSPolicy struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +required
	Spec   NetworkSecurityServerTLSPolicySpec   `json:"spec,omitempty"`
	Status NetworkSecurityServerTLSPolicyStatus `json:"status,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// NetworkSecurityServerTLSPolicyList contains a list of NetworkSecurityServerTLSPolicy
type NetworkSecurityServerTLSPolicyList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []NetworkSecurityServerTLSPolicy `json:"items"`
}

func init() {
	SchemeBuilder.Register(&NetworkSecurityServerTLSPolicy{}, &NetworkSecurityServerTLSPolicyList{})
}
