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

// API sources for SQLAdminCustomerManagedCertificateConfig, recorded by generate-types:
// +kcc:source:proto=https://github.com/googleapis/googleapis/blob/0e66c1130c431fd5a28e8d2e7f2dee012b1e76b6/google/cloud/sql/v1/cloud_sql_resources.proto
// +kcc:source:service-docs=https://cloud.google.com/sql/docs
// +kcc:source:resource-docs=https://cloud.google.com/sql/docs/reference/rest/v1/sslCerts

package v1alpha1

import (
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var SQLAdminCustomerManagedCertificateConfigGVK = GroupVersion.WithKind("SQLAdminCustomerManagedCertificateConfig")

// SQLAdminCustomerManagedCertificateConfigSpec defines the desired state of SQLAdminCustomerManagedCertificateConfig
// +kcc:spec:proto=google.cloud.sql.v1.CustomerManagedCertificateConfig
// +kcc:required-from-proto
type SQLAdminCustomerManagedCertificateConfigSpec struct {
	// The SQLInstance this SQLAdminCustomerManagedCertificateConfig is created under.
	// +required
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="parentRef is immutable"
	ParentRef *refsv1beta1.SQLInstanceRef `json:"parentRef"`

	// The SQLAdminCustomerManagedCertificateConfig name. If not given, the metadata.name will be used.
	ResourceID *string `json:"resourceID,omitempty"`
	// Required. The intent for this customer managed certificate configuration.
	// +kcc:proto:field=google.cloud.sql.v1.CustomerManagedCertificateConfig.intent
	// +required
	Intent *string `json:"intent,omitempty"`

	// DNS name associated with the primary instance in a replication topology.
	//  This is needed to insert a DNS entry in a replica VM.
	// +kcc:proto:field=google.cloud.sql.v1.CustomerManagedCertificateConfig.primary_dns_record
	PrimaryDNSRecord *DNSEntry `json:"primaryDNSRecord,omitempty"`

	// Required. The server CA certificate, client key and client certificate. You
	//  can specify up to 3 certificates in a bundle.
	// +kcc:proto:field=google.cloud.sql.v1.CustomerManagedCertificateConfig.customer_managed_certificates
	// +required
	CustomerManagedCertificates []CustomerManagedCertificate `json:"customerManagedCertificates,omitempty"`
}

// SQLAdminCustomerManagedCertificateConfigStatus defines the config connector machine state of SQLAdminCustomerManagedCertificateConfig
type SQLAdminCustomerManagedCertificateConfigStatus struct {
	/* Conditions represent the latest available observations of the
	   object's current state. */
	Conditions []v1alpha1.Condition `json:"conditions,omitempty"`

	// ObservedGeneration is the generation of the resource that was most recently observed by the Config Connector controller. If this is equal to metadata.generation, then that means that the current reported status reflects the most recent desired state of the resource.
	ObservedGeneration *int64 `json:"observedGeneration,omitempty"`

	// A unique specifier for the SQLAdminCustomerManagedCertificateConfig resource in GCP.
	ExternalRef *string `json:"externalRef,omitempty"`

	// ObservedState is the state of the resource as most recently observed in GCP.
	ObservedState *SQLAdminCustomerManagedCertificateConfigObservedState `json:"observedState,omitempty"`
}

// SQLAdminCustomerManagedCertificateConfigObservedState is the state of the SQLAdminCustomerManagedCertificateConfig resource as most recently observed in GCP.
// +kcc:observedstate:proto=google.cloud.sql.v1.CustomerManagedCertificateConfig
type SQLAdminCustomerManagedCertificateConfigObservedState struct {
	// Output only. The name of the customer managed certificate configuration.
	//  This name will be used to identify a certificate bundle.
	// +kcc:proto:field=google.cloud.sql.v1.CustomerManagedCertificateConfig.bundle
	Bundle *string `json:"bundle,omitempty"`

	// Required. The server CA certificate, client key and client certificate. You
	//  can specify up to 3 certificates in a bundle.
	// +kcc:proto:field=google.cloud.sql.v1.CustomerManagedCertificateConfig.customer_managed_certificates
	CustomerManagedCertificates []CustomerManagedCertificateObservedState `json:"customerManagedCertificates,omitempty"`
}

// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// +kubebuilder:resource:categories=gcp,shortName=gcpsqladmincustomermanagedcertificateconfig;gcpsqladmincustomermanagedcertificateconfigs
// +kubebuilder:subresource:status
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/managed-by-kcc=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/system=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/experimental=true"
// +kubebuilder:printcolumn:name="Age",JSONPath=".metadata.creationTimestamp",type="date"
// +kubebuilder:printcolumn:name="Ready",JSONPath=".status.conditions[?(@.type=='Ready')].status",type="string",description="When 'True', the most recent reconcile of the resource succeeded"
// +kubebuilder:printcolumn:name="Status",JSONPath=".status.conditions[?(@.type=='Ready')].reason",type="string",description="The reason for the value in 'Ready'"
// +kubebuilder:printcolumn:name="Status Age",JSONPath=".status.conditions[?(@.type=='Ready')].lastTransitionTime",type="date",description="The last transition time for the value in 'Status'"

// SQLAdminCustomerManagedCertificateConfig is the Schema for the SQLAdminCustomerManagedCertificateConfig API
// +k8s:openapi-gen=true
type SQLAdminCustomerManagedCertificateConfig struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +required
	Spec   SQLAdminCustomerManagedCertificateConfigSpec   `json:"spec,omitempty"`
	Status SQLAdminCustomerManagedCertificateConfigStatus `json:"status,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// SQLAdminCustomerManagedCertificateConfigList contains a list of SQLAdminCustomerManagedCertificateConfig
type SQLAdminCustomerManagedCertificateConfigList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []SQLAdminCustomerManagedCertificateConfig `json:"items"`
}

func init() {
	SchemeBuilder.Register(&SQLAdminCustomerManagedCertificateConfig{}, &SQLAdminCustomerManagedCertificateConfigList{})
}
