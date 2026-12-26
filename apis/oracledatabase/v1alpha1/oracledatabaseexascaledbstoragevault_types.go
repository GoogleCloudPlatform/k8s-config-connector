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

// API sources for OracleDatabaseExascaleDBStorageVault, recorded by generate-types:
// +kcc:source:proto=https://github.com/googleapis/googleapis/blob/054c87e45c4683ea5430ab609cbd4a445c4c4c71/google/cloud/oracledatabase/v1/exascale_db_storage_vault.proto
// +kcc:source:service-docs=https://cloud.google.com/oracle/database/docs
// +kcc:source:resource-docs=https://docs.cloud.google.com/oracle/database/docs/reference/rest/v1/projects.locations.exascaleDbStorageVaults

package v1alpha1

import (
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var OracleDatabaseExascaleDBStorageVaultGVK = GroupVersion.WithKind("OracleDatabaseExascaleDBStorageVault")

// OracleDatabaseExascaleDBStorageVaultSpec defines the desired state of OracleDatabaseExascaleDBStorageVault
// +kcc:spec:proto=google.cloud.oracledatabase.v1.ExascaleDbStorageVault
// +kcc:required-from-proto
type OracleDatabaseExascaleDBStorageVaultSpec struct {
	// The project that this resource belongs to.
	ProjectRef *refsv1beta1.ProjectRef `json:"projectRef"`

	// The location of this resource.
	Location *string `json:"location"`

	// The OracleDatabaseExascaleDBStorageVault name. If not given, the metadata.name will be used.
	ResourceID *string `json:"resourceID,omitempty"`
	// Required. The display name for the ExascaleDbStorageVault. The name does
	//  not have to be unique within your project. The name must be 1-255
	//  characters long and can only contain alphanumeric characters.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.ExascaleDbStorageVault.display_name
	// +required
	DisplayName *string `json:"displayName,omitempty"`

	// Optional. The GCP Oracle zone where Oracle ExascaleDbStorageVault is
	//  hosted. Example: us-east4-b-r2. If not specified, the system will pick a
	//  zone based on availability.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.ExascaleDbStorageVault.gcp_oracle_zone
	GcpOracleZone *string `json:"gcpOracleZone,omitempty"`

	// Required. The properties of the ExascaleDbStorageVault.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.ExascaleDbStorageVault.properties
	// +required
	Properties *ExascaleDbStorageVaultProperties `json:"properties,omitempty"`

	// Optional. The labels or tags associated with the ExascaleDbStorageVault.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.ExascaleDbStorageVault.labels
	Labels map[string]string `json:"labels,omitempty"`

	// Optional. The Exadata Infrastructure resource on which
	//  ExascaleDbStorageVault
	//  resource is created, in the following format:
	//  projects/{project}/locations/{region}/cloudExadataInfrastuctures/{cloud_extradata_infrastructure}
	// +kcc:proto:field=google.cloud.oracledatabase.v1.ExascaleDbStorageVault.exadata_infrastructure
	ExadataInfrastructure *string `json:"exadataInfrastructure,omitempty"`
}

// OracleDatabaseExascaleDBStorageVaultStatus defines the config connector machine state of OracleDatabaseExascaleDBStorageVault
type OracleDatabaseExascaleDBStorageVaultStatus struct {
	/* Conditions represent the latest available observations of the
	   object's current state. */
	Conditions []v1alpha1.Condition `json:"conditions,omitempty"`

	// ObservedGeneration is the generation of the resource that was most recently observed by the Config Connector controller. If this is equal to metadata.generation, then that means that the current reported status reflects the most recent desired state of the resource.
	ObservedGeneration *int64 `json:"observedGeneration,omitempty"`

	// A unique specifier for the OracleDatabaseExascaleDBStorageVault resource in GCP.
	ExternalRef *string `json:"externalRef,omitempty"`

	// ObservedState is the state of the resource as most recently observed in GCP.
	ObservedState *OracleDatabaseExascaleDBStorageVaultObservedState `json:"observedState,omitempty"`
}

// OracleDatabaseExascaleDBStorageVaultObservedState is the state of the OracleDatabaseExascaleDBStorageVault resource as most recently observed in GCP.
// +kcc:observedstate:proto=google.cloud.oracledatabase.v1.ExascaleDbStorageVault
type OracleDatabaseExascaleDBStorageVaultObservedState struct {
	// Required. The properties of the ExascaleDbStorageVault.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.ExascaleDbStorageVault.properties
	Properties *ExascaleDbStorageVaultPropertiesObservedState `json:"properties,omitempty"`

	// Output only. The date and time when the ExascaleDbStorageVault was created.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.ExascaleDbStorageVault.create_time
	CreateTime *string `json:"createTime,omitempty"`

	// Output only. The ID of the subscription entitlement associated with the
	//  ExascaleDbStorageVault.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.ExascaleDbStorageVault.entitlement_id
	EntitlementID *string `json:"entitlementID,omitempty"`
}

// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// +kubebuilder:resource:categories=gcp,shortName=gcporacledatabaseexascaledbstoragevault;gcporacledatabaseexascaledbstoragevaults
// +kubebuilder:subresource:status
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/managed-by-kcc=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/system=true"
// +kubebuilder:printcolumn:name="Age",JSONPath=".metadata.creationTimestamp",type="date"
// +kubebuilder:printcolumn:name="Ready",JSONPath=".status.conditions[?(@.type=='Ready')].status",type="string",description="When 'True', the most recent reconcile of the resource succeeded"
// +kubebuilder:printcolumn:name="Status",JSONPath=".status.conditions[?(@.type=='Ready')].reason",type="string",description="The reason for the value in 'Ready'"
// +kubebuilder:printcolumn:name="Status Age",JSONPath=".status.conditions[?(@.type=='Ready')].lastTransitionTime",type="date",description="The last transition time for the value in 'Status'"

// OracleDatabaseExascaleDBStorageVault is the Schema for the OracleDatabaseExascaleDBStorageVault API
// +k8s:openapi-gen=true
type OracleDatabaseExascaleDBStorageVault struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +required
	Spec   OracleDatabaseExascaleDBStorageVaultSpec   `json:"spec,omitempty"`
	Status OracleDatabaseExascaleDBStorageVaultStatus `json:"status,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// OracleDatabaseExascaleDBStorageVaultList contains a list of OracleDatabaseExascaleDBStorageVault
type OracleDatabaseExascaleDBStorageVaultList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []OracleDatabaseExascaleDBStorageVault `json:"items"`
}

func init() {
	SchemeBuilder.Register(&OracleDatabaseExascaleDBStorageVault{}, &OracleDatabaseExascaleDBStorageVaultList{})
}
