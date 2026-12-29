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

// API sources for OracleDatabaseDatabaseConnection, recorded by generate-types:
// +kcc:source:proto=https://github.com/googleapis/googleapis/blob/9c0bfc06db6841da058b88c7054153ac22fc2465/google/cloud/oracledatabase/v1/database_connection.proto
// +kcc:source:service-docs=https://cloud.google.com/oracle/database/docs

package v1alpha1

import (
	parent "github.com/GoogleCloudPlatform/k8s-config-connector/apis/common/parent"
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var OracleDatabaseDatabaseConnectionGVK = GroupVersion.WithKind("OracleDatabaseDatabaseConnection")

// OracleDatabaseDatabaseConnectionSpec defines the desired state of OracleDatabaseDatabaseConnection
// +kcc:spec:proto=google.cloud.oracledatabase.v1.DatabaseConnection
// +kcc:required-from-proto
type OracleDatabaseDatabaseConnectionSpec struct {
	*parent.ProjectAndLocationRef `json:",inline"`

	// The OracleDatabaseDatabaseConnection name. If not given, the metadata.name will be used.
	ResourceID *string `json:"resourceID,omitempty"`

	// Optional. Optional: The resource name of the GCP Secret Manager secret
	//  version containing base64 encoded content of the Oracle Wallet ZIP file
	//  required for mTLS/TLS connections. Format:
	//  projects/{project}/secrets/{secret_id}/versions/{version_id} The
	//  service's Per-Product Per-Project Service Account (P4SA) must have the
	//  'secretmanager.secretAccessor' permission on this secret.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.DatabaseConnection.wallet_secret_version
	WalletSecretVersionRef *refsv1beta1.SecretManagerSecretVersionRef `json:"walletSecretVersionRef,omitempty"`

	// Optional. Immutable. For Oracle Database@Google cloud resources.
	//  Format: projects/{project}/locations/{location}/odbNetworks/{odbNetwork}
	// +kcc:proto:field=google.cloud.oracledatabase.v1.DatabaseConnection.odb_network
	OdbNetworkRef *OracleDatabaseODBNetworkRef `json:"odbNetworkRef,omitempty"`

	// Optional. Immutable. User-friendly display name for the connection.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.DatabaseConnection.display_name
	DisplayName *string `json:"displayName,omitempty"`

	// Optional. Immutable. The default database username to use for connections.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.DatabaseConnection.username
	Username *string `json:"username,omitempty"`

	// Optional. The resource name of the GCP Secret Manager secret version
	//  containing the password for the specified username.
	//  Format: projects/{project}/secrets/{secret_id}/versions/{version_id}
	//  The service's Per-Product Per-Project Service Account (P4SA)
	//  must have the 'secretmanager.secretAccessor' permission on this secret.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.DatabaseConnection.password_secret_version
	PasswordSecretVersionRef *refsv1beta1.SecretManagerSecretVersionRef `json:"passwordSecretVersionRef,omitempty"`

	// Required. Immutable. Oracle Easy Connect or TNS connection string.
	//  Example: "your-db-host.example.com:1521/YOUR_SERVICE_NAME"
	// +kcc:proto:field=google.cloud.oracledatabase.v1.DatabaseConnection.connection_string
	// +required
	ConnectionString *string `json:"connectionString,omitempty"`

	// Optional. Optional: Labels as key-value pairs to organize the resource.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.DatabaseConnection.labels
	Labels map[string]string `json:"labels,omitempty"`
}

// OracleDatabaseDatabaseConnectionStatus defines the config connector machine state of OracleDatabaseDatabaseConnection
type OracleDatabaseDatabaseConnectionStatus struct {
	/* Conditions represent the latest available observations of the
	   object's current state. */
	Conditions []v1alpha1.Condition `json:"conditions,omitempty"`

	// ObservedGeneration is the generation of the resource that was most recently observed by the Config Connector controller. If this is equal to metadata.generation, then that means that the current reported status reflects the most recent desired state of the resource.
	ObservedGeneration *int64 `json:"observedGeneration,omitempty"`

	// A unique specifier for the OracleDatabaseDatabaseConnection resource in GCP.
	ExternalRef *string `json:"externalRef,omitempty"`

	// ObservedState is the state of the resource as most recently observed in GCP.
	ObservedState *OracleDatabaseDatabaseConnectionObservedState `json:"observedState,omitempty"`
}

// OracleDatabaseDatabaseConnectionObservedState is the state of the OracleDatabaseDatabaseConnection resource as most recently observed in GCP.
// +kcc:observedstate:proto=google.cloud.oracledatabase.v1.DatabaseConnection
type OracleDatabaseDatabaseConnectionObservedState struct {
	// Output only. The current state of the connection.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.DatabaseConnection.state
	State *string `json:"state,omitempty"`

	// Output only. The create time of the resource.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.DatabaseConnection.create_time
	CreateTime *string `json:"createTime,omitempty"`

	// Output only. The update time of the resource.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.DatabaseConnection.update_time
	UpdateTime *string `json:"updateTime,omitempty"`

	// Output only. Additional information about the current state of the
	//  connection.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.DatabaseConnection.lifecycle_details
	LifecycleDetails *string `json:"lifecycleDetails,omitempty"`
}

// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// +kubebuilder:resource:categories=gcp,shortName=gcporacledatabasedatabaseconnection;gcporacledatabasedatabaseconnections
// +kubebuilder:subresource:status
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/managed-by-kcc=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/system=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/experimental=true"
// +kubebuilder:printcolumn:name="Age",JSONPath=".metadata.creationTimestamp",type="date"
// +kubebuilder:printcolumn:name="Ready",JSONPath=".status.conditions[?(@.type=='Ready')].status",type="string",description="When 'True', the most recent reconcile of the resource succeeded"
// +kubebuilder:printcolumn:name="Status",JSONPath=".status.conditions[?(@.type=='Ready')].reason",type="string",description="The reason for the value in 'Ready'"
// +kubebuilder:printcolumn:name="Status Age",JSONPath=".status.conditions[?(@.type=='Ready')].lastTransitionTime",type="date",description="The last transition time for the value in 'Status'"

// OracleDatabaseDatabaseConnection is the Schema for the OracleDatabaseDatabaseConnection API
// +k8s:openapi-gen=true
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/experimental=true"
type OracleDatabaseDatabaseConnection struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +required
	Spec   OracleDatabaseDatabaseConnectionSpec   `json:"spec,omitempty"`
	Status OracleDatabaseDatabaseConnectionStatus `json:"status,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// OracleDatabaseDatabaseConnectionList contains a list of OracleDatabaseDatabaseConnection
type OracleDatabaseDatabaseConnectionList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []OracleDatabaseDatabaseConnection `json:"items"`
}

func init() {
	SchemeBuilder.Register(&OracleDatabaseDatabaseConnection{}, &OracleDatabaseDatabaseConnectionList{})
}
