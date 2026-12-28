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
	parent "github.com/GoogleCloudPlatform/k8s-config-connector/apis/common/parent"
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	storagev1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/storage/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var OracleDatabaseGoldengateConnectionGVK = GroupVersion.WithKind("OracleDatabaseGoldengateConnection")

// OracleDatabaseGoldengateConnectionSpec defines the desired state of OracleDatabaseGoldengateConnection
// +kcc:spec:proto=google.cloud.oracledatabase.v1.GoldengateConnection
// +kcc:required-from-proto
type OracleDatabaseGoldengateConnectionSpec struct {
	*parent.ProjectAndLocationRef `json:",inline"`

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
	OdbNetworkRef *OracleDatabaseODBNetworkRef `json:"odbNetworkRef,omitempty"`

	// Optional. Immutable. The name of the OdbSubnet associated with the
	//  GoldengateConnection for IP allocation. Format:
	//  projects/{project}/locations/{location}/odbNetworks/{odb_network}/odbSubnets/{odb_subnet}
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateConnection.odb_subnet
	OdbSubnetRef *OracleDatabaseODBSubnetRef `json:"odbSubnetRef,omitempty"`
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
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/experimental=true"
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

// +kcc:proto=google.cloud.oracledatabase.v1.GoldengateAmazonRedshiftConnectionProperties
type GoldengateAmazonRedshiftConnectionProperties struct {
	// Optional. Input only. The password Oracle Goldengate uses for Amazon
	//  Redshift connection in plain text.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateAmazonRedshiftConnectionProperties.password
	Password *string `json:"password,omitempty"`

	// Optional. Input only. The resource name of a secret version in Secret
	//  Manager which contains the password Oracle Goldengate uses for Amazon
	//  Redshift connection. Format:
	//  projects/{project}/secrets/{secret}/versions/{version}.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateAmazonRedshiftConnectionProperties.password_secret_version
	PasswordSecretVersionRef *refsv1beta1.SecretManagerSecretVersionRef `json:"passwordSecretVersionRef,omitempty"`

	// Optional. The technology type of AmazonRedshiftConnection.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateAmazonRedshiftConnectionProperties.technology_type
	TechnologyType *string `json:"technologyType,omitempty"`

	// Optional. Connection URL.
	//  e.g.:
	//  'jdbc:redshift://aws-redshift-instance.aaaaaaaaaaaa.us-east-2.redshift.amazonaws.com:5439/mydb'
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateAmazonRedshiftConnectionProperties.connection_url
	ConnectionURL *string `json:"connectionURL,omitempty"`

	// Optional. The username Oracle Goldengate uses to connect the associated
	//  system of the given technology.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateAmazonRedshiftConnectionProperties.username
	Username *string `json:"username,omitempty"`
}

// +kcc:proto=google.cloud.oracledatabase.v1.GoldengateAzureSynapseAnalyticsConnectionProperties
type GoldengateAzureSynapseAnalyticsConnectionProperties struct {
	// Optional. Input only. The password Oracle Goldengate uses for Azure
	//  Synapse Analytics connection in plain text.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateAzureSynapseAnalyticsConnectionProperties.password
	Password *string `json:"password,omitempty"`

	// Optional. Input only. The resource name of a secret version in Secret
	//  Manager which contains the password Oracle Goldengate uses for Azure
	//  Synapse Analytics connection. Format:
	//  projects/{project}/secrets/{secret}/versions/{version}.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateAzureSynapseAnalyticsConnectionProperties.password_secret_version
	PasswordSecretVersionRef *refsv1beta1.SecretManagerSecretVersionRef `json:"passwordSecretVersionRef,omitempty"`

	// Optional. The technology type of AzureSynapseAnalyticsConnection.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateAzureSynapseAnalyticsConnectionProperties.technology_type
	TechnologyType *string `json:"technologyType,omitempty"`

	// Optional. JDBC connection string.
	//  e.g.:
	//  'jdbc:sqlserver://<synapse-workspace>.sql.azuresynapse.net:1433;database=<db-name>;encrypt=true;trustServerCertificate=false;hostNameInCertificate=*.sql.azuresynapse.net;loginTimeout=300;'
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateAzureSynapseAnalyticsConnectionProperties.connection_string
	ConnectionString *string `json:"connectionString,omitempty"`

	// Optional. The username Oracle Goldengate uses to connect the associated
	//  system of the given technology.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateAzureSynapseAnalyticsConnectionProperties.username
	Username *string `json:"username,omitempty"`
}

// +kcc:proto=google.cloud.oracledatabase.v1.GoldengateDatabricksConnectionProperties
type GoldengateDatabricksConnectionProperties struct {
	// Optional. Input only. The password used to connect to Databricks in plain
	//  text.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateDatabricksConnectionProperties.password
	Password *string `json:"password,omitempty"`

	// Optional. Input only. The resource name of a secret version in Secret
	//  Manager which contains the password used to connect to Databricks.
	//  Format: projects/{project}/secrets/{secret}/versions/{version}.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateDatabricksConnectionProperties.password_secret_version
	PasswordSecretVersionRef *refsv1beta1.SecretManagerSecretVersionRef `json:"passwordSecretVersionRef,omitempty"`

	// Optional. The technology type of DatabricksConnection.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateDatabricksConnectionProperties.technology_type
	TechnologyType *string `json:"technologyType,omitempty"`

	// Optional. Authentication type for Databricks.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateDatabricksConnectionProperties.authentication_type
	AuthenticationType *string `json:"authenticationType,omitempty"`

	// Optional. Connection URL.
	//  e.g.:
	//  'jdbc:databricks://adb-33934.4.azuredatabricks.net:443/default;transportMode=http;ssl=1;httpPath=sql/protocolv1/o/3393########44/0##3-7-hlrb'
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateDatabricksConnectionProperties.connection_url
	ConnectionURL *string `json:"connectionURL,omitempty"`

	// Optional. OAuth client id, only applicable for authentication_type ==
	//  OAUTH_M2M
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateDatabricksConnectionProperties.client_id
	ClientID *string `json:"clientID,omitempty"`

	// Optional. OAuth client secret, only applicable for authentication_type ==
	//  OAUTH_M2M
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateDatabricksConnectionProperties.client_secret
	ClientSecret *string `json:"clientSecret,omitempty"`

	// Optional. External storage credential name to access files on object
	//  storage such as ADLS Gen2, S3 or Cloud Storage.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateDatabricksConnectionProperties.storage_credential
	StorageCredential *string `json:"storageCredential,omitempty"`
}

// +kcc:proto=google.cloud.oracledatabase.v1.GoldengateDb2ConnectionProperties
type GoldengateDb2ConnectionProperties struct {
	// Optional. Input only. The password Oracle Goldengate uses for Db2
	//  connection in plain text.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateDb2ConnectionProperties.password
	Password *string `json:"password,omitempty"`

	// Optional. Input only. The resource name of a secret version in Secret
	//  Manager which contains the password Oracle Goldengate uses for Db2
	//  connection. Format:
	//  projects/{project}/secrets/{secret}/versions/{version}.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateDb2ConnectionProperties.password_secret_version
	PasswordSecretVersionRef *refsv1beta1.SecretManagerSecretVersionRef `json:"passwordSecretVersionRef,omitempty"`

	// Optional. The technology type of Db2Connection.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateDb2ConnectionProperties.technology_type
	TechnologyType *string `json:"technologyType,omitempty"`

	// Optional. The name or address of a host.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateDb2ConnectionProperties.host
	Host *string `json:"host,omitempty"`

	// Optional. The port of an endpoint usually specified for a connection.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateDb2ConnectionProperties.port
	Port *int32 `json:"port,omitempty"`

	// Optional. The name of the database.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateDb2ConnectionProperties.database
	Database *string `json:"database,omitempty"`

	// Optional. The username Oracle Goldengate uses to connect to the DB2
	//  database.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateDb2ConnectionProperties.username
	Username *string `json:"username,omitempty"`

	// Optional. Security protocol for the DB2 database.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateDb2ConnectionProperties.security_protocol
	SecurityProtocol *string `json:"securityProtocol,omitempty"`

	// Optional. An array of name-value pair attribute entries.
	//  Used as additional parameters in connection string.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateDb2ConnectionProperties.additional_attributes
	AdditionalAttributes []NameValuePair `json:"additionalAttributes,omitempty"`

	// Optional. The keystore file created at the client containing the
	//  server certificate / CA root certificate. Not supported for IBM Db2 for i.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateDb2ConnectionProperties.ssl_client_keystoredb_file
	SSLClientKeystoredbFile *string `json:"sslClientKeystoredbFile,omitempty"`

	// Optional. The keystash file which contains the encrypted password to
	//  the key database file. Not supported for IBM Db2 for i.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateDb2ConnectionProperties.ssl_client_keystash_file
	SSLClientKeystashFile *string `json:"sslClientKeystashFile,omitempty"`

	// Optional. The file which contains the self-signed server certificate
	//  / Certificate Authority (CA) certificate.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateDb2ConnectionProperties.ssl_server_certificate_file
	SSLServerCertificateFile *string `json:"sslServerCertificateFile,omitempty"`
}

// +kcc:proto=google.cloud.oracledatabase.v1.GoldengateElasticsearchConnectionProperties
type GoldengateElasticsearchConnectionProperties struct {
	// Optional. Input only. The password Oracle Goldengate uses for Elastic
	//  Search connection in plain text.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateElasticsearchConnectionProperties.password
	Password *string `json:"password,omitempty"`

	// Optional. Input only. The resource name of a secret version in Secret
	//  Manager which contains the password Oracle Goldengate uses for Elastic
	//  Search connection. Format:
	//  projects/{project}/secrets/{secret}/versions/{version}.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateElasticsearchConnectionProperties.password_secret_version
	PasswordSecretVersionRef *refsv1beta1.SecretManagerSecretVersionRef `json:"passwordSecretVersionRef,omitempty"`

	// Optional. The technology type of ElasticsearchConnection.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateElasticsearchConnectionProperties.technology_type
	TechnologyType *string `json:"technologyType,omitempty"`

	// Optional. Comma separated list of Elasticsearch server addresses, specified
	//  as host:port entries, where :port is optional. If port is not specified, it
	//  defaults to 9200. Example:
	//  "server1.example.com:4000,server2.example.com:4000"
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateElasticsearchConnectionProperties.servers
	Servers *string `json:"servers,omitempty"`

	// Optional. Security protocol for Elasticsearch.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateElasticsearchConnectionProperties.security_protocol
	SecurityProtocol *string `json:"securityProtocol,omitempty"`

	// Optional. Authentication type for Elasticsearch.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateElasticsearchConnectionProperties.authentication_type
	AuthenticationType *string `json:"authenticationType,omitempty"`

	// Optional. The username Oracle Goldengate uses to connect the associated
	//  system of the given technology.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateElasticsearchConnectionProperties.username
	Username *string `json:"username,omitempty"`

	// Optional. Fingerprint required by TLS security protocol.
	//  Eg.: '6152b2dfbff200f973c5074a5b91d06ab3b472c07c09a1ea57bb7fd406cdce9c'
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateElasticsearchConnectionProperties.fingerprint
	Fingerprint *string `json:"fingerprint,omitempty"`
}

// +kcc:proto=google.cloud.oracledatabase.v1.GoldengateGoldengateConnectionProperties
type GoldengateGoldengateConnectionProperties struct {
	// Optional. Input only. The password used to connect to the Oracle
	//  Goldengate in plain text.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateGoldengateConnectionProperties.password
	Password *string `json:"password,omitempty"`

	// Optional. Input only. The resource name of a secret version in Secret
	//  Manager which contains the password used to connect to the Oracle
	//  Goldengate. Format:
	//  projects/{project}/secrets/{secret}/versions/{version}.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateGoldengateConnectionProperties.password_secret_version
	PasswordSecretVersionRef *refsv1beta1.SecretManagerSecretVersionRef `json:"passwordSecretVersionRef,omitempty"`

	// Optional. The technology type.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateGoldengateConnectionProperties.technology_type
	TechnologyType *string `json:"technologyType,omitempty"`

	// Optional. The name of the GoldengateDeployment associated with the
	//  GoldengateConnection.
	//  Format:
	//  projects/{project}/locations/{location}/goldengateDeployments/{goldengate_deployment}
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateGoldengateConnectionProperties.goldengate_deployment_id
	GoldengateDeploymentRef *OracleDatabaseGoldengateDeploymentRef `json:"goldengateDeploymentRef,omitempty"`

	// Optional. The host of the GoldengateConnection.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateGoldengateConnectionProperties.host
	Host *string `json:"host,omitempty"`

	// Optional. The port of the GoldengateConnection.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateGoldengateConnectionProperties.port
	Port *int32 `json:"port,omitempty"`

	// Optional. The username credential.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateGoldengateConnectionProperties.username
	Username *string `json:"username,omitempty"`
}

// +kcc:proto=google.cloud.oracledatabase.v1.GoldengateJavaMessageServiceConnectionProperties
type GoldengateJavaMessageServiceConnectionProperties struct {
	// Optional. Input only. The password Oracle Goldengate uses to connect the
	//  Java Message Service in plain text.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateJavaMessageServiceConnectionProperties.password
	Password *string `json:"password,omitempty"`

	// Optional. Input only. The resource name of a secret version in Secret
	//  Manager which contains the password Oracle Goldengate uses to connect the
	//  associated Java Message Service. Format:
	//  projects/{project}/secrets/{secret}/versions/{version}.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateJavaMessageServiceConnectionProperties.password_secret_version
	PasswordSecretVersionRef *refsv1beta1.SecretManagerSecretVersionRef `json:"passwordSecretVersionRef,omitempty"`

	// Optional. Input only. The TrustStore password in plain text.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateJavaMessageServiceConnectionProperties.trust_store_password
	TrustStorePassword *string `json:"trustStorePassword,omitempty"`

	// Optional. Input only. The resource name of a secret version in Secret
	//  Manager which contains the TrustStore password. Format:
	//  projects/{project}/secrets/{secret}/versions/{version}.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateJavaMessageServiceConnectionProperties.trust_store_password_secret_version
	TrustStorePasswordSecretVersionRef *refsv1beta1.SecretManagerSecretVersionRef `json:"trustStorePasswordSecretVersionRef,omitempty"`

	// Optional. Input only. The KeyStore password in plain text.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateJavaMessageServiceConnectionProperties.key_store_password
	KeyStorePassword *string `json:"keyStorePassword,omitempty"`

	// Optional. Input only. The resource name of a secret version in Secret
	//  Manager which contains the KeyStore password. Format:
	//  projects/{project}/secrets/{secret}/versions/{version}.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateJavaMessageServiceConnectionProperties.key_store_password_secret_version
	KeyStorePasswordSecretVersionRef *refsv1beta1.SecretManagerSecretVersionRef `json:"keyStorePasswordSecretVersionRef,omitempty"`

	// Optional. Input only. The password for the cert inside of the KeyStore in
	//  plain text.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateJavaMessageServiceConnectionProperties.ssl_key_password
	SSLKeyPassword *string `json:"sslKeyPassword,omitempty"`

	// Optional. Input only. The resource name of a secret version in Secret
	//  Manager which contains the password for the cert inside of the KeyStore.
	//  Format: projects/{project}/secrets/{secret}/versions/{version}.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateJavaMessageServiceConnectionProperties.ssl_key_password_secret_version
	SSLKeyPasswordSecretVersionRef *refsv1beta1.SecretManagerSecretVersionRef `json:"sslKeyPasswordSecretVersionRef,omitempty"`

	// Optional. The technology type of JavaMessageServiceConnection.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateJavaMessageServiceConnectionProperties.technology_type
	TechnologyType *string `json:"technologyType,omitempty"`

	// Optional. If set to true, Java Naming and Directory Interface (JNDI)
	//  properties should be provided.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateJavaMessageServiceConnectionProperties.use_jndi
	UseJndi *bool `json:"useJndi,omitempty"`

	// Optional. The Connection Factory can be looked up using this name.
	//  e.g.: 'ConnectionFactory'
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateJavaMessageServiceConnectionProperties.jndi_connection_factory
	JndiConnectionFactory *string `json:"jndiConnectionFactory,omitempty"`

	// Optional. The URL that Java Message Service will use to contact the JNDI
	//  provider. e.g.: 'tcp://myjms.host.domain:61616?jms.prefetchPolicy.all=1000'
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateJavaMessageServiceConnectionProperties.jndi_provider_url
	JndiProviderURL *string `json:"jndiProviderURL,omitempty"`

	// Optional. The implementation of javax.naming.spi.InitialContextFactory
	//  interface used to obtain initial naming context.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateJavaMessageServiceConnectionProperties.jndi_initial_context_factory
	JndiInitialContextFactory *string `json:"jndiInitialContextFactory,omitempty"`

	// Optional. Specifies the identity of the principal (user) to be
	//  authenticated.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateJavaMessageServiceConnectionProperties.jndi_security_principal
	JndiSecurityPrincipal *string `json:"jndiSecurityPrincipal,omitempty"`

	// Optional. The password associated to the principal.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateJavaMessageServiceConnectionProperties.jndi_security_credentials_secret
	JndiSecurityCredentialsSecret *string `json:"jndiSecurityCredentialsSecret,omitempty"`

	// Optional. Connection URL of the Java Message Service, specifying the
	//  protocol, host, and port. e.g.: 'mq://myjms.host.domain:7676'
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateJavaMessageServiceConnectionProperties.connection_url
	ConnectionURL *string `json:"connectionURL,omitempty"`

	// Optional. The Java class implementing javax.jms.ConnectionFactory interface
	//  supplied by the JMS provider.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateJavaMessageServiceConnectionProperties.connection_factory
	ConnectionFactory *string `json:"connectionFactory,omitempty"`

	// Optional. The username Oracle Goldengate uses to connect to the Java
	//  Message Service.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateJavaMessageServiceConnectionProperties.username
	Username *string `json:"username,omitempty"`

	// Optional. Security protocol for Java Message Service.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateJavaMessageServiceConnectionProperties.security_protocol
	SecurityProtocol *string `json:"securityProtocol,omitempty"`

	// Optional. Authentication type for Java Message Service.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateJavaMessageServiceConnectionProperties.authentication_type
	AuthenticationType *string `json:"authenticationType,omitempty"`

	// Optional. The base64 encoded content of the TrustStore file.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateJavaMessageServiceConnectionProperties.trust_store_file
	TrustStoreFile *string `json:"trustStoreFile,omitempty"`

	// Optional. The base64 encoded content of the KeyStore file.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateJavaMessageServiceConnectionProperties.key_store_file
	KeyStoreFile *string `json:"keyStoreFile,omitempty"`
}

// +kcc:proto=google.cloud.oracledatabase.v1.GoldengateKafkaConnectionProperties
type GoldengateKafkaConnectionProperties struct {
	// Optional. Input only. The password for Kafka basic/SASL auth in plain
	//  text.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateKafkaConnectionProperties.password
	Password *string `json:"password,omitempty"`

	// Optional. Input only. The resource name of a secret version in Secret
	//  Manager which contains the password for Kafka basic/SASL auth. Format:
	//  projects/{project}/secrets/{secret}/versions/{version}.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateKafkaConnectionProperties.password_secret_version
	PasswordSecretVersionRef *refsv1beta1.SecretManagerSecretVersionRef `json:"passwordSecretVersionRef,omitempty"`

	// Optional. Input only. The TrustStore password in plain text.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateKafkaConnectionProperties.trust_store_password
	TrustStorePassword *string `json:"trustStorePassword,omitempty"`

	// Optional. Input only. The resource name of a secret version in Secret
	//  Manager which contains the TrustStore password. Format:
	//  projects/{project}/secrets/{secret}/versions/{version}.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateKafkaConnectionProperties.trust_store_password_secret_version
	TrustStorePasswordSecretVersionRef *refsv1beta1.SecretManagerSecretVersionRef `json:"trustStorePasswordSecretVersionRef,omitempty"`

	// Optional. Input only. The KeyStore password in plain text.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateKafkaConnectionProperties.key_store_password
	KeyStorePassword *string `json:"keyStorePassword,omitempty"`

	// Optional. Input only. The resource name of a secret version in Secret
	//  Manager which contains the KeyStore password. Format:
	//  projects/{project}/secrets/{secret}/versions/{version}.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateKafkaConnectionProperties.key_store_password_secret_version
	KeyStorePasswordSecretVersionRef *refsv1beta1.SecretManagerSecretVersionRef `json:"keyStorePasswordSecretVersionRef,omitempty"`

	// Optional. Input only. The password for the cert inside of the KeyStore in
	//  plain text.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateKafkaConnectionProperties.ssl_key_password
	SSLKeyPassword *string `json:"sslKeyPassword,omitempty"`

	// Optional. Input only. The resource name of a secret version in Secret
	//  Manager which contains the password for the cert inside of the KeyStore.
	//  Format: projects/{project}/secrets/{secret}/versions/{version}.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateKafkaConnectionProperties.ssl_key_password_secret_version
	SSLKeyPasswordSecretVersionRef *refsv1beta1.SecretManagerSecretVersionRef `json:"sslKeyPasswordSecretVersionRef,omitempty"`

	// Optional. The technology type of KafkaConnection.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateKafkaConnectionProperties.technology_type
	TechnologyType *string `json:"technologyType,omitempty"`

	// Optional. The OCID of the stream pool being referenced.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateKafkaConnectionProperties.stream_pool_id
	StreamPoolID *string `json:"streamPoolID,omitempty"`

	// Optional. The OCID of the Kafka cluster being referenced from OCI Streaming
	//  with Apache Kafka.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateKafkaConnectionProperties.cluster_id
	ClusterID *string `json:"clusterID,omitempty"`

	// Optional. Kafka bootstrap. Equivalent of bootstrap.servers configuration
	//  property in Kafka: list of KafkaBootstrapServer objects specified by
	//  host/port. Used for establishing the initial connection to the Kafka
	//  cluster. Example: "server1.example.com:9092,server2.example.com:9092"
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateKafkaConnectionProperties.bootstrap_servers
	BootstrapServers []KafkaBootstrapServer `json:"bootstrapServers,omitempty"`

	// Optional. Security Type for Kafka.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateKafkaConnectionProperties.security_protocol
	SecurityProtocol *string `json:"securityProtocol,omitempty"`

	// Optional. The username Oracle Goldengate uses to connect the associated
	//  system of the given technology.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateKafkaConnectionProperties.username
	Username *string `json:"username,omitempty"`

	// Optional. The base64 encoded content of the TrustStore file.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateKafkaConnectionProperties.trust_store_file
	TrustStoreFile *string `json:"trustStoreFile,omitempty"`

	// Optional. The base64 encoded content of the KeyStore file.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateKafkaConnectionProperties.key_store_file
	KeyStoreFile *string `json:"keyStoreFile,omitempty"`

	// Optional. The base64 encoded content of the consumer.properties file.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateKafkaConnectionProperties.consumer_properties_file
	ConsumerPropertiesFile *string `json:"consumerPropertiesFile,omitempty"`

	// Optional. The base64 encoded content of the producer.properties file.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateKafkaConnectionProperties.producer_properties_file
	ProducerPropertiesFile *string `json:"producerPropertiesFile,omitempty"`

	// Optional. Specifies that the user intends to authenticate to the instance
	//  using a resource principal. Applicable only for OCI Streaming connections.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateKafkaConnectionProperties.use_resource_principal
	UseResourcePrincipal *bool `json:"useResourcePrincipal,omitempty"`
}

// +kcc:proto=google.cloud.oracledatabase.v1.GoldengateKafkaSchemaRegistryConnectionProperties
type GoldengateKafkaSchemaRegistryConnectionProperties struct {
	// Optional. Input only. The password to access Schema Registry in plain
	//  text.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateKafkaSchemaRegistryConnectionProperties.password
	Password *string `json:"password,omitempty"`

	// Optional. Input only. The resource name of a secret version in Secret
	//  Manager which contains the password to access Schema Registry using basic
	//  authentication. Format:
	//  projects/{project}/secrets/{secret}/versions/{version}.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateKafkaSchemaRegistryConnectionProperties.password_secret_version
	PasswordSecretVersionRef *refsv1beta1.SecretManagerSecretVersionRef `json:"passwordSecretVersionRef,omitempty"`

	// Optional. Input only. The TrustStore password in plain text.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateKafkaSchemaRegistryConnectionProperties.trust_store_password
	TrustStorePassword *string `json:"trustStorePassword,omitempty"`

	// Optional. Input only. The resource name of a secret version in Secret
	//  Manager which contains the TrustStore password. Format:
	//  projects/{project}/secrets/{secret}/versions/{version}.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateKafkaSchemaRegistryConnectionProperties.trust_store_password_secret_version
	TrustStorePasswordSecretVersionRef *refsv1beta1.SecretManagerSecretVersionRef `json:"trustStorePasswordSecretVersionRef,omitempty"`

	// Optional. Input only. The KeyStore password in plain text.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateKafkaSchemaRegistryConnectionProperties.key_store_password
	KeyStorePassword *string `json:"keyStorePassword,omitempty"`

	// Optional. Input only. The resource name of a secret version in Secret
	//  Manager which contains the KeyStore password. Format:
	//  projects/{project}/secrets/{secret}/versions/{version}.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateKafkaSchemaRegistryConnectionProperties.key_store_password_secret_version
	KeyStorePasswordSecretVersionRef *refsv1beta1.SecretManagerSecretVersionRef `json:"keyStorePasswordSecretVersionRef,omitempty"`

	// Optional. Input only. The password for the cert inside the KeyStore in
	//  plain text.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateKafkaSchemaRegistryConnectionProperties.ssl_key_password
	SSLKeyPassword *string `json:"sslKeyPassword,omitempty"`

	// Optional. Input only. The resource name of a secret version in Secret
	//  Manager which contains the password for the cert inside the KeyStore.
	//  Format: projects/{project}/secrets/{secret}/versions/{version}.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateKafkaSchemaRegistryConnectionProperties.ssl_key_password_secret_version
	SSLKeyPasswordSecretVersionRef *refsv1beta1.SecretManagerSecretVersionRef `json:"sslKeyPasswordSecretVersionRef,omitempty"`

	// Optional. The technology type of KafkaSchemaRegistryConnection.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateKafkaSchemaRegistryConnectionProperties.technology_type
	TechnologyType *string `json:"technologyType,omitempty"`

	// Optional. Kafka Schema Registry URL.
	//  e.g.: 'https://server1.us.oracle.com:8081'
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateKafkaSchemaRegistryConnectionProperties.url
	URL *string `json:"url,omitempty"`

	// Optional. Used authentication mechanism to access Schema Registry.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateKafkaSchemaRegistryConnectionProperties.authentication_type
	AuthenticationType *string `json:"authenticationType,omitempty"`

	// Optional. The username to access Schema Registry using basic
	//  authentication. This value is injected into
	//  'schema.registry.basic.auth.user.info=user:password' configuration
	//  property.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateKafkaSchemaRegistryConnectionProperties.username
	Username *string `json:"username,omitempty"`

	// Optional. The base64 encoded content of the TrustStore file.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateKafkaSchemaRegistryConnectionProperties.trust_store_file
	TrustStoreFile *string `json:"trustStoreFile,omitempty"`

	// Optional. The base64 encoded content of the KeyStore file.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateKafkaSchemaRegistryConnectionProperties.key_store_file
	KeyStoreFile *string `json:"keyStoreFile,omitempty"`
}

// +kcc:proto=google.cloud.oracledatabase.v1.GoldengateMicrosoftSqlserverConnectionProperties
type GoldengateMicrosoftSqlserverConnectionProperties struct {
	// Optional. Input only. The password Oracle Goldengate uses for Microsoft
	//  SQL Server connection in plain text.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateMicrosoftSqlserverConnectionProperties.password
	Password *string `json:"password,omitempty"`

	// Optional. Input only. The resource name of a secret version in Secret
	//  Manager which contains the password Oracle Goldengate uses for Microsoft
	//  SQL Server connection. Format:
	//  projects/{project}/secrets/{secret}/versions/{version}.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateMicrosoftSqlserverConnectionProperties.password_secret_version
	PasswordSecretVersionRef *refsv1beta1.SecretManagerSecretVersionRef `json:"passwordSecretVersionRef,omitempty"`

	// Optional. The technology type of MicrosoftSqlserverConnection.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateMicrosoftSqlserverConnectionProperties.technology_type
	TechnologyType *string `json:"technologyType,omitempty"`

	// Optional. The name of the database.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateMicrosoftSqlserverConnectionProperties.database
	Database *string `json:"database,omitempty"`

	// Optional. The name or address of a host.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateMicrosoftSqlserverConnectionProperties.host
	Host *string `json:"host,omitempty"`

	// Optional. The port of an endpoint usually specified for a connection.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateMicrosoftSqlserverConnectionProperties.port
	Port *int32 `json:"port,omitempty"`

	// Optional. The username Oracle Goldengate uses to connect to the Microsoft
	//  SQL Server.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateMicrosoftSqlserverConnectionProperties.username
	Username *string `json:"username,omitempty"`

	// Optional. An array of name-value pair attribute entries.
	//  Used as additional parameters in connection string.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateMicrosoftSqlserverConnectionProperties.additional_attributes
	AdditionalAttributes []NameValuePair `json:"additionalAttributes,omitempty"`

	// Optional. Security Type for Microsoft SQL Server.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateMicrosoftSqlserverConnectionProperties.security_protocol
	SecurityProtocol *string `json:"securityProtocol,omitempty"`

	// Optional. Database Certificate - The base64 encoded content of a .pem or
	//  .crt file containing the server public key (for 1-way SSL).
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateMicrosoftSqlserverConnectionProperties.ssl_ca_file
	SSLCAFile *string `json:"sslCAFile,omitempty"`

	// Optional. If set to true, the driver validates the certificate that is sent
	//  by the database server.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateMicrosoftSqlserverConnectionProperties.server_certificate_validation_required
	ServerCertificateValidationRequired *bool `json:"serverCertificateValidationRequired,omitempty"`
}

// +kcc:proto=google.cloud.oracledatabase.v1.GoldengateMongodbConnectionProperties
type GoldengateMongodbConnectionProperties struct {
	// Optional. Input only. The password Oracle Goldengate uses to connect the
	//  Mongodb connection in plain text.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateMongodbConnectionProperties.password
	Password *string `json:"password,omitempty"`

	// Optional. Input only. The resource name of a secret version in Secret
	//  Manager which contains the password Oracle Goldengate uses to connect the
	//  Mongodb connection. Format:
	//  projects/{project}/secrets/{secret}/versions/{version}.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateMongodbConnectionProperties.password_secret_version
	PasswordSecretVersionRef *refsv1beta1.SecretManagerSecretVersionRef `json:"passwordSecretVersionRef,omitempty"`

	// Optional. Input only. The Client Certificate key file password in plain
	//  text.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateMongodbConnectionProperties.tls_certificate_key_file_password
	TLSCertificateKeyFilePassword *string `json:"tlsCertificateKeyFilePassword,omitempty"`

	// Optional. Input only. The resource name of a secret version in Secret
	//  Manager which contains the Client Certificate key file password in Secret
	//  Manager. Format: projects/{project}/secrets/{secret}/versions/{version}.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateMongodbConnectionProperties.tls_certificate_key_file_password_secret_version
	TLSCertificateKeyFilePasswordSecretVersionRef *refsv1beta1.SecretManagerSecretVersionRef `json:"tlsCertificateKeyFilePasswordSecretVersionRef,omitempty"`

	// Optional. The technology type of MongodbConnection.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateMongodbConnectionProperties.technology_type
	TechnologyType *string `json:"technologyType,omitempty"`

	// Optional. MongoDB connection string.
	//  e.g.: 'mongodb://mongodb0.example.com:27017/recordsrecords'
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateMongodbConnectionProperties.connection_string
	ConnectionString *string `json:"connectionString,omitempty"`

	// Optional. The username Oracle Goldengate uses to connect to the database.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateMongodbConnectionProperties.username
	Username *string `json:"username,omitempty"`

	// Optional. The OCID of the Oracle Autonomous Json Database.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateMongodbConnectionProperties.database_id
	DatabaseID *string `json:"databaseID,omitempty"`

	// Optional. Security Type for MongoDB.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateMongodbConnectionProperties.security_protocol
	SecurityProtocol *string `json:"securityProtocol,omitempty"`

	// Optional. Database Certificate - The base64 encoded content of a .pem file,
	//  containing the server public key (for 1 and 2-way SSL).
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateMongodbConnectionProperties.tls_ca_file
	TLSCAFile *string `json:"tlsCAFile,omitempty"`

	// Optional. Client Certificate - The base64 encoded content of a .pem file,
	//  containing the client public key (for 2-way SSL).
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateMongodbConnectionProperties.tls_certificate_key_file
	TLSCertificateKeyFile *string `json:"tlsCertificateKeyFile,omitempty"`
}

// +kcc:proto=google.cloud.oracledatabase.v1.GoldengateMysqlConnectionProperties
type GoldengateMysqlConnectionProperties struct {
	// Optional. Input only. The password Oracle Goldengate uses to connect to
	//  MySQL in plain text.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateMysqlConnectionProperties.password
	Password *string `json:"password,omitempty"`

	// Optional. Input only. The resource name of a secret version in Secret
	//  Manager which contains the password Oracle Goldengate uses to connect to
	//  MySQL. Format: projects/{project}/secrets/{secret}/versions/{version}.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateMysqlConnectionProperties.password_secret_version
	PasswordSecretVersionRef *refsv1beta1.SecretManagerSecretVersionRef `json:"passwordSecretVersionRef,omitempty"`

	// Optional. The technology type of MysqlConnection.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateMysqlConnectionProperties.technology_type
	TechnologyType *string `json:"technologyType,omitempty"`

	// Optional. The username Oracle Goldengate uses to connect the associated
	//  system of the given technology.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateMysqlConnectionProperties.username
	Username *string `json:"username,omitempty"`

	// Optional. The name or address of a host.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateMysqlConnectionProperties.host
	Host *string `json:"host,omitempty"`

	// Optional. The port of an endpoint usually specified for a connection.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateMysqlConnectionProperties.port
	Port *int32 `json:"port,omitempty"`

	// Optional. The name of the database.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateMysqlConnectionProperties.database
	Database *string `json:"database,omitempty"`

	// Optional. Security Type for MySQL.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateMysqlConnectionProperties.security_protocol
	SecurityProtocol *string `json:"securityProtocol,omitempty"`

	// Optional. SSL modes for MySQL.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateMysqlConnectionProperties.ssl_mode
	SSLMode *string `json:"sslMode,omitempty"`

	// Optional. Database Certificate - The base64 encoded content of a .pem or
	//  .crt file containing the server public key (for 1 and 2-way SSL).
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateMysqlConnectionProperties.ssl_ca_file
	SSLCAFile *string `json:"sslCAFile,omitempty"`

	// Optional. The base64 encoded list of certificates revoked by the trusted
	//  certificate authorities (Trusted CA).
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateMysqlConnectionProperties.ssl_crl_file
	SSLCrlFile *string `json:"sslCrlFile,omitempty"`

	// Optional. Client Certificate - The base64 encoded content of a .pem or .crt
	//  file containing the client public key (for 2-way SSL).
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateMysqlConnectionProperties.ssl_cert_file
	SSLCertFile *string `json:"sslCertFile,omitempty"`

	// Optional. Client Key - The base64 encoded content of a .pem or .crt file
	//  containing the client private key (for 2-way SSL).
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateMysqlConnectionProperties.ssl_key_file
	SSLKeyFile *string `json:"sslKeyFile,omitempty"`

	// Optional. An array of name-value pair attribute entries.
	//  Used as additional parameters in connection string.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateMysqlConnectionProperties.additional_attributes
	AdditionalAttributes []NameValuePair `json:"additionalAttributes,omitempty"`

	// Optional. The OCID of the database system being referenced.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateMysqlConnectionProperties.db_system_id
	DbSystemID *string `json:"dbSystemID,omitempty"`
}

// +kcc:proto=google.cloud.oracledatabase.v1.GoldengateOracleConnectionProperties
type GoldengateOracleConnectionProperties struct {
	// Optional. Input only. The password Oracle Goldengate uses in plain text.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateOracleConnectionProperties.password
	Password *string `json:"password,omitempty"`

	// Optional. Input only. The resource name of a secret version in Secret
	//  Manager which contains the password Oracle Goldengate uses. Format:
	//  projects/{project}/secrets/{secret}/versions/{version}.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateOracleConnectionProperties.password_secret_version
	PasswordSecretVersionRef *refsv1beta1.SecretManagerSecretVersionRef `json:"passwordSecretVersionRef,omitempty"`

	// Optional. The technology type.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateOracleConnectionProperties.technology_type
	TechnologyType *string `json:"technologyType,omitempty"`

	// Optional. The username Oracle Goldengate uses to connect.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateOracleConnectionProperties.username
	Username *string `json:"username,omitempty"`

	// Optional. Authentication mode.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateOracleConnectionProperties.authentication_mode
	AuthenticationMode *string `json:"authenticationMode,omitempty"`

	// Optional. Connect descriptor or Easy Connect Naming method used to connect
	//  to a database.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateOracleConnectionProperties.connection_string
	ConnectionString *string `json:"connectionString,omitempty"`

	// Optional. The mode of the database connection session to be established by
	//  the data client.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateOracleConnectionProperties.session_mode
	SessionMode *string `json:"sessionMode,omitempty"`

	// Optional. Autonomous AI Database instance id of database in Oracle Database
	//  @ Google Cloud. If gcp_oracle_database_id is provided, connection_string
	//  must be empty. Format:
	//  projects/{project}/locations/{location}/autonomousDatabases/{autonomous_database}
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateOracleConnectionProperties.gcp_oracle_database_id
	GcpOracleDatabaseRef *OracleDatabaseAutonomousDatabaseRef `json:"gcpOracleDatabaseRef,omitempty"`

	// Optional. The wallet contents Oracle Goldengate uses to make connections to
	//  a database. This attribute is expected to be base64 encoded.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateOracleConnectionProperties.wallet_file
	WalletFile *string `json:"walletFile,omitempty"`
}

// +kcc:proto=google.cloud.oracledatabase.v1.GoldengatePostgresqlConnectionProperties
type GoldengatePostgresqlConnectionProperties struct {
	// Optional. Input only. The password Oracle Goldengate uses for PostgreSQL
	//  connection in plain text.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengatePostgresqlConnectionProperties.password
	Password *string `json:"password,omitempty"`

	// Optional. Input only. The resource name of a secret version in Secret
	//  Manager which contains the password Oracle Goldengate uses for PostgreSQL
	//  connection. Format:
	//  projects/{project}/secrets/{secret}/versions/{version}.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengatePostgresqlConnectionProperties.password_secret_version
	PasswordSecretVersionRef *refsv1beta1.SecretManagerSecretVersionRef `json:"passwordSecretVersionRef,omitempty"`

	// Optional. The technology type of PostgresqlConnection.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengatePostgresqlConnectionProperties.technology_type
	TechnologyType *string `json:"technologyType,omitempty"`

	// Optional. The name of the database.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengatePostgresqlConnectionProperties.database
	Database *string `json:"database,omitempty"`

	// Optional. The name or address of a host.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengatePostgresqlConnectionProperties.host
	Host *string `json:"host,omitempty"`

	// Optional. The port of an endpoint usually specified for a connection.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengatePostgresqlConnectionProperties.port
	Port *int32 `json:"port,omitempty"`

	// Optional. The username Oracle Goldengate uses to connect the associated
	//  system of the given technology.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengatePostgresqlConnectionProperties.username
	Username *string `json:"username,omitempty"`

	// Optional. An array of name-value pair attribute entries.
	//  Used as additional parameters in connection string.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengatePostgresqlConnectionProperties.additional_attributes
	AdditionalAttributes []NameValuePair `json:"additionalAttributes,omitempty"`

	// Optional. Security protocol for PostgreSQL.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengatePostgresqlConnectionProperties.security_protocol
	SecurityProtocol *string `json:"securityProtocol,omitempty"`

	// Optional. SSL modes for PostgreSQL.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengatePostgresqlConnectionProperties.ssl_mode
	SSLMode *string `json:"sslMode,omitempty"`

	// Optional. The base64 encoded certificate of the trusted certificate
	//  authorities (Trusted CA) for PostgreSQL.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengatePostgresqlConnectionProperties.ssl_ca_file
	SSLCAFile *string `json:"sslCAFile,omitempty"`

	// Optional. The base64 encoded list of certificates revoked by the trusted
	//  certificate authorities (Trusted CA).
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengatePostgresqlConnectionProperties.ssl_crl_file
	SSLCrlFile *string `json:"sslCrlFile,omitempty"`

	// Optional. The base64 encoded certificate of the PostgreSQL server.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengatePostgresqlConnectionProperties.ssl_cert_file
	SSLCertFile *string `json:"sslCertFile,omitempty"`

	// Optional. The base64 encoded private key of the PostgreSQL server.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengatePostgresqlConnectionProperties.ssl_key_file
	SSLKeyFile *string `json:"sslKeyFile,omitempty"`

	// Optional. The OCID of the database system being referenced.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengatePostgresqlConnectionProperties.db_system_id
	DbSystemID *string `json:"dbSystemID,omitempty"`
}

// +kcc:proto=google.cloud.oracledatabase.v1.GoldengateRedisConnectionProperties
type GoldengateRedisConnectionProperties struct {
	// Optional. Input only. The password Oracle Goldengate uses for Redis
	//  connection in plain text.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateRedisConnectionProperties.password
	Password *string `json:"password,omitempty"`

	// Optional. Input only. The resource name of a secret version in Secret
	//  Manager which contains the password Oracle Goldengate uses for Redis
	//  connection. Format:
	//  projects/{project}/secrets/{secret}/versions/{version}.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateRedisConnectionProperties.password_secret_version
	PasswordSecretVersionRef *refsv1beta1.SecretManagerSecretVersionRef `json:"passwordSecretVersionRef,omitempty"`

	// Optional. Input only. The TrustStore password in plain text.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateRedisConnectionProperties.trust_store_password
	TrustStorePassword *string `json:"trustStorePassword,omitempty"`

	// Optional. Input only. The resource name of a secret version in Secret
	//  Manager which contains the TrustStore password. Format:
	//  projects/{project}/secrets/{secret}/versions/{version}.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateRedisConnectionProperties.trust_store_password_secret_version
	TrustStorePasswordSecretVersionRef *refsv1beta1.SecretManagerSecretVersionRef `json:"trustStorePasswordSecretVersionRef,omitempty"`

	// Optional. Input only. The KeyStore password in plain text.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateRedisConnectionProperties.key_store_password
	KeyStorePassword *string `json:"keyStorePassword,omitempty"`

	// Optional. Input only. The resource name of a secret version in Secret
	//  Manager which contains the KeyStore password. Format:
	//  projects/{project}/secrets/{secret}/versions/{version}.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateRedisConnectionProperties.key_store_password_secret_version
	KeyStorePasswordSecretVersionRef *refsv1beta1.SecretManagerSecretVersionRef `json:"keyStorePasswordSecretVersionRef,omitempty"`

	// Optional. The technology type of RedisConnection.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateRedisConnectionProperties.technology_type
	TechnologyType *string `json:"technologyType,omitempty"`

	// Optional. Comma separated list of Redis server addresses, specified as
	//  host:port entries, where :port is optional. If port is not specified, it
	//  defaults to 6379. Example:
	//  "server1.example.com:6379,server2.example.com:6379"
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateRedisConnectionProperties.servers
	Servers *string `json:"servers,omitempty"`

	// Optional. Security protocol for Redis.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateRedisConnectionProperties.security_protocol
	SecurityProtocol *string `json:"securityProtocol,omitempty"`

	// Optional. Authentication type for Redis.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateRedisConnectionProperties.authentication_type
	AuthenticationType *string `json:"authenticationType,omitempty"`

	// Optional. The username Oracle Goldengate uses to connect the associated
	//  system of the given technology.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateRedisConnectionProperties.username
	Username *string `json:"username,omitempty"`

	// Optional. The OCID of the Redis cluster.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateRedisConnectionProperties.redis_cluster_id
	RedisClusterID *string `json:"redisClusterID,omitempty"`

	// Optional. The base64 encoded content of the TrustStore file.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateRedisConnectionProperties.trust_store_file
	TrustStoreFile *string `json:"trustStoreFile,omitempty"`

	// Optional. The base64 encoded content of the KeyStore file.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateRedisConnectionProperties.key_store_file
	KeyStoreFile *string `json:"keyStoreFile,omitempty"`
}

// +kcc:proto=google.cloud.oracledatabase.v1.GoldengateSnowflakeConnectionProperties
type GoldengateSnowflakeConnectionProperties struct {
	// Optional. Input only. The password Oracle Goldengate uses to connect to
	//  Snowflake platform in plain text.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateSnowflakeConnectionProperties.password
	Password *string `json:"password,omitempty"`

	// Optional. Input only. The resource name of a secret version in Secret
	//  Manager which contains the password Oracle Goldengate uses to connect to
	//  Snowflake platform. Format:
	//  projects/{project}/secrets/{secret}/versions/{version}.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateSnowflakeConnectionProperties.password_secret_version
	PasswordSecretVersionRef *refsv1beta1.SecretManagerSecretVersionRef `json:"passwordSecretVersionRef,omitempty"`

	// Optional. The technology type of SnowflakeConnection.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateSnowflakeConnectionProperties.technology_type
	TechnologyType *string `json:"technologyType,omitempty"`

	// Optional. JDBC connection URL.
	//  e.g.:
	//  'jdbc:snowflake://<account_name>.snowflakecomputing.com/?warehouse=<warehouse-name>&db=<db-name>'
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateSnowflakeConnectionProperties.connection_url
	ConnectionURL *string `json:"connectionURL,omitempty"`

	// Optional. Used authentication mechanism to access Snowflake.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateSnowflakeConnectionProperties.authentication_type
	AuthenticationType *string `json:"authenticationType,omitempty"`

	// Optional. The username Oracle Goldengate uses to connect to Snowflake.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateSnowflakeConnectionProperties.username
	Username *string `json:"username,omitempty"`

	// Optional. The content of private key file in PEM format.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateSnowflakeConnectionProperties.private_key_file
	PrivateKeyFile *string `json:"privateKeyFile,omitempty"`

	// Optional. Password if the private key file is encrypted.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateSnowflakeConnectionProperties.private_key_passphrase_secret
	PrivateKeyPassphraseSecret *string `json:"privateKeyPassphraseSecret,omitempty"`
}

// +kcc:proto=google.cloud.oracledatabase.v1.GoogleCloudStorageIcebergStorage
type GoogleCloudStorageIcebergStorage struct {
	// Required. The bucket of Google Cloud Storage.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoogleCloudStorageIcebergStorage.bucket
	// +required
	BucketRef *storagev1beta1.StorageBucketRef `json:"bucketRef,omitempty"`

	// Required. The project ID of Google Cloud Storage.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoogleCloudStorageIcebergStorage.project_id
	// +required
	ProjectRef *refsv1beta1.ProjectRef `json:"projectRef,omitempty"`

	// Optional. The base64 encoded content of the service account key file of
	//  Google Cloud Storage.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoogleCloudStorageIcebergStorage.service_account_key_file
	ServiceAccountKeyFile *string `json:"serviceAccountKeyFile,omitempty"`
}
