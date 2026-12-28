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

// API sources for OracleDatabaseODBNetwork, recorded by generate-types:
// +kcc:source:proto=https://github.com/googleapis/googleapis/blob/9c0bfc06db6841da058b88c7054153ac22fc2465/google/cloud/oracledatabase/v1/odb_network.proto
// +kcc:source:service-docs=https://cloud.google.com/oracle/database/docs
// +kcc:source:resource-docs=https://docs.cloud.google.com/oracle/database/docs/reference/rest/v1/projects.locations.odbNetworks

package v1alpha1

import (
	parent "github.com/GoogleCloudPlatform/k8s-config-connector/apis/common/parent"
	computerefs "github.com/GoogleCloudPlatform/k8s-config-connector/apis/compute/refs"
	computev1alpha1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/compute/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var OracleDatabaseODBNetworkGVK = GroupVersion.WithKind("OracleDatabaseODBNetwork")

// OracleDatabaseODBNetworkSpec defines the desired state of OracleDatabaseODBNetwork
// +kcc:spec:proto=google.cloud.oracledatabase.v1.OdbNetwork
// +kcc:required-from-proto
type OracleDatabaseODBNetworkSpec struct {
	*parent.ProjectAndLocationRef `json:",inline"`

	// The OracleDatabaseODBNetwork name. If not given, the metadata.name will be used.
	ResourceID *string `json:"resourceID,omitempty"`

	// Required. Immutable. The name of the VPC network in the following format:
	//  projects/{project}/global/networks/{network}
	// +kcc:proto:field=google.cloud.oracledatabase.v1.OdbNetwork.network
	// +required
	NetworkRef *computerefs.ComputeNetworkRef `json:"networkRef"`

	// Optional. Labels or tags associated with the resource.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.OdbNetwork.labels
	Labels map[string]string `json:"labels,omitempty"`

	// Optional. Immutable. The GCP Oracle zone where OdbNetwork is hosted.
	//  Example: us-east4-b-r2.
	//  If not specified, the system will pick a zone based on availability.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.OdbNetwork.gcp_oracle_zone
	GcpOracleZone *string `json:"gcpOracleZone,omitempty"`

	// Optional. Configuration to enable the service (Oracledatabase@Google Cloud)
	//  to establish connectivity to the database.
	//
	//  This should be specified if you intend to associate this OdbNetwork with a
	//  DatabaseConnection resource to `ExecuteSQL` on the database, or to create a
	//  ServiceIntegration with the Database.
	//
	//  Please don't specify it otherwise to avoid complicating the network setup.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.OdbNetwork.service_connectivity_config
	ServiceConnectivityConfig *ServiceConnectivityConfig `json:"serviceConnectivityConfig,omitempty"`
}

// +kcc:proto=google.cloud.oracledatabase.v1.PscInterfaceConfig
type PSCInterfaceConfig struct {
	// Optional. The resource name of the Network Attachment that
	//  Oracledatabase@Google Cloud will use to establish private connectivity to
	//  the database via a Private Service Connect Interface (PSC-I).
	//  Format:
	//  projects/{project}/regions/{region}/networkAttachments/{network_attachment}
	// +kcc:proto:field=google.cloud.oracledatabase.v1.PscInterfaceConfig.network_attachment
	NetworkAttachmentRef *computev1alpha1.ComputeNetworkAttachmentRef `json:"networkAttachmentRef,omitempty"`
}

// OracleDatabaseODBNetworkStatus defines the config connector machine state of OracleDatabaseODBNetwork
type OracleDatabaseODBNetworkStatus struct {
	/* Conditions represent the latest available observations of the
	   object's current state. */
	Conditions []v1alpha1.Condition `json:"conditions,omitempty"`

	// ObservedGeneration is the generation of the resource that was most recently observed by the Config Connector controller. If this is equal to metadata.generation, then that means that the current reported status reflects the most recent desired state of the resource.
	ObservedGeneration *int64 `json:"observedGeneration,omitempty"`

	// A unique specifier for the OracleDatabaseODBNetwork resource in GCP.
	ExternalRef *string `json:"externalRef,omitempty"`

	// ObservedState is the state of the resource as most recently observed in GCP.
	ObservedState *OracleDatabaseODBNetworkObservedState `json:"observedState,omitempty"`
}

// OracleDatabaseODBNetworkObservedState is the state of the OracleDatabaseODBNetwork resource as most recently observed in GCP.
// +kcc:observedstate:proto=google.cloud.oracledatabase.v1.OdbNetwork
type OracleDatabaseODBNetworkObservedState struct {
	// Output only. The date and time that the OdbNetwork was created.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.OdbNetwork.create_time
	CreateTime *string `json:"createTime,omitempty"`

	// Output only. State of the ODB Network.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.OdbNetwork.state
	State *string `json:"state,omitempty"`

	// Output only. The ID of the subscription entitlement associated with the
	//  OdbNetwork.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.OdbNetwork.entitlement_id
	EntitlementID *string `json:"entitlementID,omitempty"`

	// Output only. Indicates whether the OdbNetwork is currently reconciling
	//  changes.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.OdbNetwork.reconciling
	Reconciling *bool `json:"reconciling,omitempty"`
}

// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// +kubebuilder:resource:categories=gcp,shortName=gcporacledatabaseodbnetwork;gcporacledatabaseodbnetworks
// +kubebuilder:subresource:status
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/managed-by-kcc=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/system=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/experimental=true"
// +kubebuilder:printcolumn:name="Age",JSONPath=".metadata.creationTimestamp",type="date"
// +kubebuilder:printcolumn:name="Ready",JSONPath=".status.conditions[?(@.type=='Ready')].status",type="string",description="When 'True', the most recent reconcile of the resource succeeded"
// +kubebuilder:printcolumn:name="Status",JSONPath=".status.conditions[?(@.type=='Ready')].reason",type="string",description="The reason for the value in 'Ready'"
// +kubebuilder:printcolumn:name="Status Age",JSONPath=".status.conditions[?(@.type=='Ready')].lastTransitionTime",type="date",description="The last transition time for the value in 'Status'"

// OracleDatabaseODBNetwork is the Schema for the OracleDatabaseODBNetwork API
// +k8s:openapi-gen=true
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/experimental=true"
type OracleDatabaseODBNetwork struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +required
	Spec   OracleDatabaseODBNetworkSpec   `json:"spec,omitempty"`
	Status OracleDatabaseODBNetworkStatus `json:"status,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// OracleDatabaseODBNetworkList contains a list of OracleDatabaseODBNetwork
type OracleDatabaseODBNetworkList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []OracleDatabaseODBNetwork `json:"items"`
}

func init() {
	SchemeBuilder.Register(&OracleDatabaseODBNetwork{}, &OracleDatabaseODBNetworkList{})
}
