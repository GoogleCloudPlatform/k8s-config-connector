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

// API sources for OracleDatabaseDBSystem, recorded by generate-types:
// +kcc:source:proto=https://github.com/googleapis/googleapis/blob/9c0bfc06db6841da058b88c7054153ac22fc2465/google/cloud/oracledatabase/v1/db_system.proto
// +kcc:source:service-docs=https://cloud.google.com/oracle/database/docs
// +kcc:source:resource-docs=https://docs.cloud.google.com/oracle/database/docs/reference/rest/v1/projects.locations.dbSystems

package v1alpha1

import (
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var OracleDatabaseDBSystemGVK = GroupVersion.WithKind("OracleDatabaseDBSystem")

// OracleDatabaseDBSystemSpec defines the desired state of OracleDatabaseDBSystem
// +kcc:spec:proto=google.cloud.oracledatabase.v1.DbSystem
// +kcc:required-from-proto
type OracleDatabaseDBSystemSpec struct {
	// The project that this resource belongs to.
	ProjectRef *refsv1beta1.ProjectRef `json:"projectRef"`

	// The location of this resource.
	Location *string `json:"location"`

	// The OracleDatabaseDBSystem name. If not given, the metadata.name will be used.
	ResourceID *string `json:"resourceID,omitempty"`
	// Optional. Immutable. The properties of the DbSystem.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.DbSystem.properties
	Properties *DbSystemProperties `json:"properties,omitempty"`

	// Optional. Immutable. The GCP Oracle zone where Oracle DbSystem is hosted.
	//  Example: us-east4-b-r2.
	//  If not specified, the system will pick a zone based on availability.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.DbSystem.gcp_oracle_zone
	GcpOracleZone *string `json:"gcpOracleZone,omitempty"`

	// Optional. The labels or tags associated with the DbSystem.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.DbSystem.labels
	Labels map[string]string `json:"labels,omitempty"`

	// Optional. Immutable. The name of the OdbNetwork associated with the
	//  DbSystem. Format:
	//  projects/{project}/locations/{location}/odbNetworks/{odb_network} It is
	//  optional but if specified, this should match the parent ODBNetwork of the
	//  OdbSubnet.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.DbSystem.odb_network
	OdbNetwork *string `json:"odbNetwork,omitempty"`

	// Required. Immutable. The name of the OdbSubnet associated with the DbSystem
	//  for IP allocation. Format:
	//  projects/{project}/locations/{location}/odbNetworks/{odb_network}/odbSubnets/{odb_subnet}
	// +kcc:proto:field=google.cloud.oracledatabase.v1.DbSystem.odb_subnet
	// +required
	OdbSubnet *string `json:"odbSubnet,omitempty"`

	// Required. Immutable. The display name for the System db. The name does not
	//  have to be unique within your project.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.DbSystem.display_name
	// +required
	DisplayName *string `json:"displayName,omitempty"`
}

// OracleDatabaseDBSystemStatus defines the config connector machine state of OracleDatabaseDBSystem
type OracleDatabaseDBSystemStatus struct {
	/* Conditions represent the latest available observations of the
	   object's current state. */
	Conditions []v1alpha1.Condition `json:"conditions,omitempty"`

	// ObservedGeneration is the generation of the resource that was most recently observed by the Config Connector controller. If this is equal to metadata.generation, then that means that the current reported status reflects the most recent desired state of the resource.
	ObservedGeneration *int64 `json:"observedGeneration,omitempty"`

	// A unique specifier for the OracleDatabaseDBSystem resource in GCP.
	ExternalRef *string `json:"externalRef,omitempty"`

	// ObservedState is the state of the resource as most recently observed in GCP.
	ObservedState *OracleDatabaseDBSystemObservedState `json:"observedState,omitempty"`
}

// OracleDatabaseDBSystemObservedState is the state of the OracleDatabaseDBSystem resource as most recently observed in GCP.
// +kcc:observedstate:proto=google.cloud.oracledatabase.v1.DbSystem
type OracleDatabaseDBSystemObservedState struct {
	// Optional. Immutable. The properties of the DbSystem.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.DbSystem.properties
	Properties *DbSystemPropertiesObservedState `json:"properties,omitempty"`

	// Output only. The ID of the subscription entitlement associated with the
	//  DbSystem
	// +kcc:proto:field=google.cloud.oracledatabase.v1.DbSystem.entitlement_id
	EntitlementID *string `json:"entitlementID,omitempty"`

	// Output only. The date and time that the DbSystem was created.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.DbSystem.create_time
	CreateTime *string `json:"createTime,omitempty"`

	// Output only. HTTPS link to OCI resources exposed to Customer via UI
	//  Interface.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.DbSystem.oci_url
	OciURL *string `json:"ociURL,omitempty"`
}

// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// +kubebuilder:resource:categories=gcp,shortName=gcporacledatabasedbsystem;gcporacledatabasedbsystems
// +kubebuilder:subresource:status
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/managed-by-kcc=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/system=true"
// +kubebuilder:printcolumn:name="Age",JSONPath=".metadata.creationTimestamp",type="date"
// +kubebuilder:printcolumn:name="Ready",JSONPath=".status.conditions[?(@.type=='Ready')].status",type="string",description="When 'True', the most recent reconcile of the resource succeeded"
// +kubebuilder:printcolumn:name="Status",JSONPath=".status.conditions[?(@.type=='Ready')].reason",type="string",description="The reason for the value in 'Ready'"
// +kubebuilder:printcolumn:name="Status Age",JSONPath=".status.conditions[?(@.type=='Ready')].lastTransitionTime",type="date",description="The last transition time for the value in 'Status'"

// OracleDatabaseDBSystem is the Schema for the OracleDatabaseDBSystem API
// +k8s:openapi-gen=true
type OracleDatabaseDBSystem struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +required
	Spec   OracleDatabaseDBSystemSpec   `json:"spec,omitempty"`
	Status OracleDatabaseDBSystemStatus `json:"status,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// OracleDatabaseDBSystemList contains a list of OracleDatabaseDBSystem
type OracleDatabaseDBSystemList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []OracleDatabaseDBSystem `json:"items"`
}

func init() {
	SchemeBuilder.Register(&OracleDatabaseDBSystem{}, &OracleDatabaseDBSystemList{})
}
