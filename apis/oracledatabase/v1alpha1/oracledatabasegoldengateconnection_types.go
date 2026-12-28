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

// API sources for OracleDatabaseGoldengateConnection, recorded by generate-types:
// +kcc:source:proto=https://github.com/googleapis/googleapis/blob/9c0bfc06db6841da058b88c7054153ac22fc2465/google/cloud/oracledatabase/v1/goldengate_connection.proto
// +kcc:source:service-docs=https://cloud.google.com/oracle/database/docs
// +kcc:source:resource-docs=https://docs.cloud.google.com/oracle/database/docs/reference/rest/v1/projects.locations.goldengateConnections

package v1alpha1

import (
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var OracleDatabaseGoldengateConnectionGVK = GroupVersion.WithKind("OracleDatabaseGoldengateConnection")

// OracleDatabaseGoldengateConnectionSpec defines the desired state of OracleDatabaseGoldengateConnection
// +kcc:spec:proto=google.cloud.oracledatabase.v1.GoldengateConnection
// +kcc:required-from-proto
type OracleDatabaseGoldengateConnectionSpec struct {
	// The project that this resource belongs to.
	ProjectRef *refsv1beta1.ProjectRef `json:"projectRef"`

	// The location of this resource.
	Location *string `json:"location"`

	// The OracleDatabaseGoldengateConnection name. If not given, the metadata.name will be used.
	ResourceID *string `json:"resourceID,omitempty"`
	// Required. Immutable. The properties of the GoldengateConnection.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateConnection.properties
	// +required
	Properties *GoldengateConnectionProperties `json:"properties,omitempty"`

	// Optional. Immutable. The GCP Oracle zone where Oracle GoldengateConnection
	//  is hosted. Example: us-east4-b-r2. If not specified, the system will pick a
	//  zone based on availability.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateConnection.gcp_oracle_zone
	GcpOracleZone *string `json:"gcpOracleZone,omitempty"`

	// Optional. The labels or tags associated with the GoldengateConnection.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateConnection.labels
	Labels map[string]string `json:"labels,omitempty"`

	// Optional. Immutable. The name of the OdbNetwork associated with the
	//  GoldengateConnection. The format is
	//  projects/{project}/locations/{location}/odbNetworks/{odb_network}.
	//  It is optional but if specified, this should match the parent ODBNetwork
	//  of the OdbSubnet.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateConnection.odb_network
	OdbNetwork *string `json:"odbNetwork,omitempty"`

	// Optional. Immutable. The name of the OdbSubnet associated with the
	//  GoldengateConnection for IP allocation. Format:
	//  projects/{project}/locations/{location}/odbNetworks/{odb_network}/odbSubnets/{odb_subnet}
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateConnection.odb_subnet
	OdbSubnet *string `json:"odbSubnet,omitempty"`
}

// OracleDatabaseGoldengateConnectionStatus defines the config connector machine state of OracleDatabaseGoldengateConnection
type OracleDatabaseGoldengateConnectionStatus struct {
	/* Conditions represent the latest available observations of the
	   object's current state. */
	Conditions []v1alpha1.Condition `json:"conditions,omitempty"`

	// ObservedGeneration is the generation of the resource that was most recently observed by the Config Connector controller. If this is equal to metadata.generation, then that means that the current reported status reflects the most recent desired state of the resource.
	ObservedGeneration *int64 `json:"observedGeneration,omitempty"`

	// A unique specifier for the OracleDatabaseGoldengateConnection resource in GCP.
	ExternalRef *string `json:"externalRef,omitempty"`

	// ObservedState is the state of the resource as most recently observed in GCP.
	ObservedState *OracleDatabaseGoldengateConnectionObservedState `json:"observedState,omitempty"`
}

// OracleDatabaseGoldengateConnectionObservedState is the state of the OracleDatabaseGoldengateConnection resource as most recently observed in GCP.
// +kcc:observedstate:proto=google.cloud.oracledatabase.v1.GoldengateConnection
type OracleDatabaseGoldengateConnectionObservedState struct {
	// Required. Immutable. The properties of the GoldengateConnection.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateConnection.properties
	Properties *GoldengateConnectionPropertiesObservedState `json:"properties,omitempty"`

	// Output only. The ID of the subscription entitlement associated with the
	//  GoldengateConnection.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateConnection.entitlement_id
	EntitlementID *string `json:"entitlementID,omitempty"`

	// Output only. The date and time that the GoldengateConnection was created.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateConnection.create_time
	CreateTime *string `json:"createTime,omitempty"`

	// Output only. HTTPS link to OCI resources exposed to Customer via UI
	//  Interface.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateConnection.oci_url
	OciURL *string `json:"ociURL,omitempty"`
}

// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// +kubebuilder:resource:categories=gcp,shortName=gcporacledatabasegoldengateconnection;gcporacledatabasegoldengateconnections
// +kubebuilder:subresource:status
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/managed-by-kcc=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/system=true"
// +kubebuilder:printcolumn:name="Age",JSONPath=".metadata.creationTimestamp",type="date"
// +kubebuilder:printcolumn:name="Ready",JSONPath=".status.conditions[?(@.type=='Ready')].status",type="string",description="When 'True', the most recent reconcile of the resource succeeded"
// +kubebuilder:printcolumn:name="Status",JSONPath=".status.conditions[?(@.type=='Ready')].reason",type="string",description="The reason for the value in 'Ready'"
// +kubebuilder:printcolumn:name="Status Age",JSONPath=".status.conditions[?(@.type=='Ready')].lastTransitionTime",type="date",description="The last transition time for the value in 'Status'"

// OracleDatabaseGoldengateConnection is the Schema for the OracleDatabaseGoldengateConnection API
// +k8s:openapi-gen=true
type OracleDatabaseGoldengateConnection struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +required
	Spec   OracleDatabaseGoldengateConnectionSpec   `json:"spec,omitempty"`
	Status OracleDatabaseGoldengateConnectionStatus `json:"status,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// OracleDatabaseGoldengateConnectionList contains a list of OracleDatabaseGoldengateConnection
type OracleDatabaseGoldengateConnectionList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []OracleDatabaseGoldengateConnection `json:"items"`
}

func init() {
	SchemeBuilder.Register(&OracleDatabaseGoldengateConnection{}, &OracleDatabaseGoldengateConnectionList{})
}
