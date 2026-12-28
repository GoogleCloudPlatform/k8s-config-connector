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

// API sources for OracleDatabaseODBSubnet, recorded by generate-types:
// +kcc:source:proto=https://github.com/googleapis/googleapis/blob/9c0bfc06db6841da058b88c7054153ac22fc2465/google/cloud/oracledatabase/v1/odb_subnet.proto
// +kcc:source:service-docs=https://cloud.google.com/oracle/database/docs
// +kcc:source:resource-docs=https://docs.cloud.google.com/oracle/database/docs/reference/rest/v1/projects.locations.odbNetworks.odbSubnets

package v1alpha1

import (
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var OracleDatabaseODBSubnetGVK = GroupVersion.WithKind("OracleDatabaseODBSubnet")

// OracleDatabaseODBSubnetSpec defines the desired state of OracleDatabaseODBSubnet
// +kcc:spec:proto=google.cloud.oracledatabase.v1.OdbSubnet
// +kcc:required-from-proto
type OracleDatabaseODBSubnetSpec struct {
	// The project that this resource belongs to.
	ProjectRef *refsv1beta1.ProjectRef `json:"projectRef"`

	// The location of this resource.
	Location *string `json:"location"`

	// A reference to the projects/{project}/locations/{location}/odbNetworks/{odb_network} this resource belongs to.
	// +kcc:guess
	// OdbNetworkRef *OracleDatabaseODBNetworkRef `json:"odbNetworkRef,omitempty"`

	// The OracleDatabaseODBSubnet name. If not given, the metadata.name will be used.
	ResourceID *string `json:"resourceID,omitempty"`
	// Required. Immutable. The CIDR range of the subnet.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.OdbSubnet.cidr_range
	// +required
	CIDRRange *string `json:"cidrRange,omitempty"`

	// Required. Immutable. Purpose of the subnet.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.OdbSubnet.purpose
	// +required
	Purpose *string `json:"purpose,omitempty"`

	// Optional. Labels or tags associated with the resource.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.OdbSubnet.labels
	Labels map[string]string `json:"labels,omitempty"`
}

// OracleDatabaseODBSubnetStatus defines the config connector machine state of OracleDatabaseODBSubnet
type OracleDatabaseODBSubnetStatus struct {
	/* Conditions represent the latest available observations of the
	   object's current state. */
	Conditions []v1alpha1.Condition `json:"conditions,omitempty"`

	// ObservedGeneration is the generation of the resource that was most recently observed by the Config Connector controller. If this is equal to metadata.generation, then that means that the current reported status reflects the most recent desired state of the resource.
	ObservedGeneration *int64 `json:"observedGeneration,omitempty"`

	// A unique specifier for the OracleDatabaseODBSubnet resource in GCP.
	ExternalRef *string `json:"externalRef,omitempty"`

	// ObservedState is the state of the resource as most recently observed in GCP.
	ObservedState *OracleDatabaseODBSubnetObservedState `json:"observedState,omitempty"`
}

// OracleDatabaseODBSubnetObservedState is the state of the OracleDatabaseODBSubnet resource as most recently observed in GCP.
// +kcc:observedstate:proto=google.cloud.oracledatabase.v1.OdbSubnet
type OracleDatabaseODBSubnetObservedState struct {
	// Output only. The date and time that the OdbNetwork was created.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.OdbSubnet.create_time
	CreateTime *string `json:"createTime,omitempty"`

	// Output only. State of the ODB Subnet.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.OdbSubnet.state
	State *string `json:"state,omitempty"`
}

// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// +kubebuilder:resource:categories=gcp,shortName=gcporacledatabaseodbsubnet;gcporacledatabaseodbsubnets
// +kubebuilder:subresource:status
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/managed-by-kcc=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/system=true"
// +kubebuilder:printcolumn:name="Age",JSONPath=".metadata.creationTimestamp",type="date"
// +kubebuilder:printcolumn:name="Ready",JSONPath=".status.conditions[?(@.type=='Ready')].status",type="string",description="When 'True', the most recent reconcile of the resource succeeded"
// +kubebuilder:printcolumn:name="Status",JSONPath=".status.conditions[?(@.type=='Ready')].reason",type="string",description="The reason for the value in 'Ready'"
// +kubebuilder:printcolumn:name="Status Age",JSONPath=".status.conditions[?(@.type=='Ready')].lastTransitionTime",type="date",description="The last transition time for the value in 'Status'"

// OracleDatabaseODBSubnet is the Schema for the OracleDatabaseODBSubnet API
// +k8s:openapi-gen=true
type OracleDatabaseODBSubnet struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +required
	Spec   OracleDatabaseODBSubnetSpec   `json:"spec,omitempty"`
	Status OracleDatabaseODBSubnetStatus `json:"status,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// OracleDatabaseODBSubnetList contains a list of OracleDatabaseODBSubnet
type OracleDatabaseODBSubnetList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []OracleDatabaseODBSubnet `json:"items"`
}

func init() {
	SchemeBuilder.Register(&OracleDatabaseODBSubnet{}, &OracleDatabaseODBSubnetList{})
}
