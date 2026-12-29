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
	parent "github.com/GoogleCloudPlatform/k8s-config-connector/apis/common/parent"
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var OracleDatabaseDBSystemGVK = GroupVersion.WithKind("OracleDatabaseDBSystem")

// OracleDatabaseDBSystemSpec defines the desired state of OracleDatabaseDBSystem
// +kcc:spec:proto=google.cloud.oracledatabase.v1.DbSystem
// +kcc:required-from-proto
type OracleDatabaseDBSystemSpec struct {
	*parent.ProjectAndLocationRef `json:",inline"`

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
	OdbNetworkRef *OracleDatabaseODBNetworkRef `json:"odbNetworkRef,omitempty"`

	// Required. Immutable. The name of the OdbSubnet associated with the DbSystem
	//  for IP allocation. Format:
	//  projects/{project}/locations/{location}/odbNetworks/{odb_network}/odbSubnets/{odb_subnet}
	// +kcc:proto:field=google.cloud.oracledatabase.v1.DbSystem.odb_subnet
	// +required
	OdbSubnetRef *OracleDatabaseODBSubnetRef `json:"odbSubnetRef,omitempty"`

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
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/experimental=true"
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

// +kcc:proto=google.cloud.oracledatabase.v1.Database
type Database struct {
	// Identifier. The name of the Database resource in the following format:
	//  projects/{project}/locations/{region}/databases/{database}
	// +kcc:proto:field=google.cloud.oracledatabase.v1.Database.name
	Name *string `json:"name,omitempty"`

	// Optional. The database name. The name must begin with an alphabetic
	//  character and can contain a maximum of eight alphanumeric characters.
	//  Special characters are not permitted.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.Database.db_name
	DbName *string `json:"dbName,omitempty"`

	// Optional. The DB_UNIQUE_NAME of the Oracle Database being backed up.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.Database.db_unique_name
	DbUniqueName *string `json:"dbUniqueName,omitempty"`

	// Optional. Input only. The password for the default ADMIN user.
	//  Note: Only one of `admin_password_secret_version` or `admin_password` can
	//  be populated.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.Database.admin_password
	AdminPassword *string `json:"adminPassword,omitempty"`

	// Optional. Input only. The resource name of a secret version in Secret
	//  Manager which contains the database admin user's password. Format:
	//  projects/{project}/secrets/{secret}/versions/{version}. Note: Only one of
	//  `admin_password_secret_version` or `admin_password` can be populated.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.Database.admin_password_secret_version
	AdminPasswordSecretVersionRef *refsv1beta1.SecretManagerSecretVersionRef `json:"adminPasswordSecretVersionRef,omitempty"`

	// Optional. Input only. The TDE wallet password for the database.
	//  Note: Only one of `tde_wallet_password_secret_version` or
	//  `tde_wallet_password` can be populated.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.Database.tde_wallet_password
	TdeWalletPassword *string `json:"tdeWalletPassword,omitempty"`

	// Optional. Input only. The resource name of a secret version in Secret
	//  Manager which contains the TDE wallet password for the database. Format:
	//  projects/{project}/secrets/{secret}/versions/{version}. Note: Only one of
	//  `tde_wallet_password_secret_version` or `tde_wallet_password` can be
	//  populated.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.Database.tde_wallet_password_secret_version
	TdeWalletPasswordSecretVersionRef *refsv1beta1.SecretManagerSecretVersionRef `json:"tdeWalletPasswordSecretVersionRef,omitempty"`

	// Optional. The character set for the database. The default is AL32UTF8.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.Database.character_set
	CharacterSet *string `json:"characterSet,omitempty"`

	// Optional. The national character set for the database. The default is
	//  AL16UTF16.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.Database.ncharacter_set
	NcharacterSet *string `json:"ncharacterSet,omitempty"`

	// Optional. The properties of the Database.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.Database.properties
	Properties *DatabaseProperties `json:"properties,omitempty"`

	// Optional. The database ID of the Database.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.Database.database_id
	DatabaseID *string `json:"databaseID,omitempty"`

	// Optional. The name of the DbHome resource associated with the Database.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.Database.db_home_name
	DbHomeName *string `json:"dbHomeName,omitempty"`

	// Optional. The ID of the pluggable database associated with the Database.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.Database.pluggable_database_id
	PluggableDatabaseID *string `json:"pluggableDatabaseID,omitempty"`

	// Optional. The pluggable database associated with the Database. The name
	//  must begin with an alphabetic character and can contain a maximum of 30
	//  alphanumeric characters. Special characters are not permitted.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.Database.pluggable_database_name
	PluggableDatabaseName *string `json:"pluggableDatabaseName,omitempty"`
}

// +kcc:proto=google.cloud.oracledatabase.v1.DbHome
type DbHome struct {
	// Optional. The display name for the Database Home. The name does not have to
	//  be unique within your project.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.DbHome.display_name
	DisplayName *string `json:"displayName,omitempty"`

	// Required. A valid Oracle Database version. For a list of supported
	//  versions, use the ListDbVersions operation.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.DbHome.db_version
	// +required
	DbVersion *string `json:"dbVersion,omitempty"`

	// Required. The Database resource.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.DbHome.database
	// +required
	Database *Database `json:"database,omitempty"`

	// Optional. Whether unified auditing is enabled for the Database Home.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.DbHome.is_unified_auditing_enabled
	IsUnifiedAuditingEnabled *bool `json:"isUnifiedAuditingEnabled,omitempty"`
}

// +kcc:proto=google.cloud.oracledatabase.v1.DbSystemProperties
type DbSystemProperties struct {
	// Required. Shape of DB System.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.DbSystemProperties.shape
	// +required
	Shape *string `json:"shape,omitempty"`

	// Required. The number of CPU cores to enable for the DbSystem.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.DbSystemProperties.compute_count
	// +required
	ComputeCount *int32 `json:"computeCount,omitempty"`

	// Required. The initial data storage size in GB.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.DbSystemProperties.initial_data_storage_size_gb
	// +required
	InitialDataStorageSizeGB *int32 `json:"initialDataStorageSizeGB,omitempty"`

	// Required. The database edition of the DbSystem.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.DbSystemProperties.database_edition
	// +required
	DatabaseEdition *string `json:"databaseEdition,omitempty"`

	// Required. The license model of the DbSystem.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.DbSystemProperties.license_model
	// +required
	LicenseModel *string `json:"licenseModel,omitempty"`

	// Required. SSH public keys to be stored with cluster.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.DbSystemProperties.ssh_public_keys
	// +required
	SSHPublicKeys []string `json:"sshPublicKeys,omitempty"`

	// Optional. Immutable. Prefix for the Hostname.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.DbSystemProperties.hostname_prefix
	HostnamePrefix *string `json:"hostnamePrefix,omitempty"`

	// Optional. Private IP to access the DbSystem.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.DbSystemProperties.private_ip
	PrivateIP *string `json:"privateIP,omitempty"`

	// Optional. Data collection options for diagnostics and incident logs
	// +kcc:proto:field=google.cloud.oracledatabase.v1.DbSystemProperties.data_collection_options
	DataCollectionOptions *DataCollectionOptionsDbSystem `json:"dataCollectionOptions,omitempty"`

	// Optional. The time zone of the DbSystem.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.DbSystemProperties.time_zone
	TimeZone *TimeZone `json:"timeZone,omitempty"`

	// Required. Details of the Database Home of the DbSystem.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.DbSystemProperties.db_home
	// +required
	DbHome *DbHome `json:"dbHome,omitempty"`

	// Optional. Memory allocated to the DB System in GB.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.DbSystemProperties.memory_size_gb
	MemorySizeGB *int32 `json:"memorySizeGB,omitempty"`

	// Optional. The compute model of the DbSystem.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.DbSystemProperties.compute_model
	ComputeModel *string `json:"computeModel,omitempty"`

	// Optional. Data storage size in GB.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.DbSystemProperties.data_storage_size_gb
	DataStorageSizeGB *int32 `json:"dataStorageSizeGB,omitempty"`

	// Optional. The redo log storage size in GB.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.DbSystemProperties.reco_storage_size_gb
	RecoStorageSizeGB *int32 `json:"recoStorageSizeGB,omitempty"`

	// Optional. The domain of the DbSystem.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.DbSystemProperties.domain
	Domain *string `json:"domain,omitempty"`

	// Optional. The number of nodes for the DbSystem.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.DbSystemProperties.node_count
	NodeCount *int32 `json:"nodeCount,omitempty"`

	// Optional. The storage option used in DB system.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.DbSystemProperties.db_system_options
	DbSystemOptions *DbSystemOptions `json:"dbSystemOptions,omitempty"`
}
