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

// API sources for OracleDatabaseGoldengateConnectionAssignment, recorded by generate-types:
// +kcc:source:proto=https://github.com/googleapis/googleapis/blob/9c0bfc06db6841da058b88c7054153ac22fc2465/google/cloud/oracledatabase/v1/goldengate_connection_assignment.proto
// +kcc:source:service-docs=https://cloud.google.com/oracle/database/docs
// +kcc:source:resource-docs=https://docs.cloud.google.com/oracle/database/docs/reference/rest/v1/projects.locations.goldengateConnectionAssignments

package v1alpha1

import (
	parent "github.com/GoogleCloudPlatform/k8s-config-connector/apis/common/parent"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var OracleDatabaseGoldengateConnectionAssignmentGVK = GroupVersion.WithKind("OracleDatabaseGoldengateConnectionAssignment")

// OracleDatabaseGoldengateConnectionAssignmentSpec defines the desired state of OracleDatabaseGoldengateConnectionAssignment
// +kcc:spec:proto=google.cloud.oracledatabase.v1.GoldengateConnectionAssignment
// +kcc:required-from-proto
type OracleDatabaseGoldengateConnectionAssignmentSpec struct {
	*parent.ProjectAndLocationRef `json:",inline"`

	// The OracleDatabaseGoldengateConnectionAssignment name. If not given, the metadata.name will be used.
	ResourceID *string `json:"resourceID,omitempty"`

	// Required. Immutable. The properties of the GoldengateConnectionAssignment.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateConnectionAssignment.properties
	// +required
	Properties *GoldengateConnectionAssignmentProperties `json:"properties,omitempty"`

	// Optional. The labels or tags associated with the
	//  GoldengateConnectionAssignment.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateConnectionAssignment.labels
	Labels map[string]string `json:"labels,omitempty"`

	// Optional. Immutable. The display name for the
	//  GoldengateConnectionAssignment.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateConnectionAssignment.display_name
	DisplayName *string `json:"displayName,omitempty"`
}

// +kcc:proto=google.cloud.oracledatabase.v1.GoldengateConnectionAssignmentProperties
type GoldengateConnectionAssignmentProperties struct {
	// Required. The GoldengateConnection resource to be assigned.
	//  Format:
	//  projects/{project}/locations/{location}/goldengateConnections/{goldengate_connection}
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateConnectionAssignmentProperties.goldengate_connection
	// +required
	GoldengateConnectionRef *OracleDatabaseGoldengateConnectionRef `json:"goldengateConnectionRef,omitempty"`

	// Required. The GoldenGateDeployment to assign the connection to.
	//  Format:
	//  projects/{project}/locations/{location}/goldengateDeployments/{goldengate_deployment}
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateConnectionAssignmentProperties.goldengate_deployment
	// +required
	GoldengateDeploymentRef *OracleDatabaseGoldengateDeploymentRef `json:"goldengateDeploymentRef,omitempty"`
}

// OracleDatabaseGoldengateConnectionAssignmentStatus defines the config connector machine state of OracleDatabaseGoldengateConnectionAssignment
type OracleDatabaseGoldengateConnectionAssignmentStatus struct {
	/* Conditions represent the latest available observations of the
	   object's current state. */
	Conditions []v1alpha1.Condition `json:"conditions,omitempty"`

	// ObservedGeneration is the generation of the resource that was most recently observed by the Config Connector controller. If this is equal to metadata.generation, then that means that the current reported status reflects the most recent desired state of the resource.
	ObservedGeneration *int64 `json:"observedGeneration,omitempty"`

	// A unique specifier for the OracleDatabaseGoldengateConnectionAssignment resource in GCP.
	ExternalRef *string `json:"externalRef,omitempty"`

	// ObservedState is the state of the resource as most recently observed in GCP.
	ObservedState *OracleDatabaseGoldengateConnectionAssignmentObservedState `json:"observedState,omitempty"`
}

// OracleDatabaseGoldengateConnectionAssignmentObservedState is the state of the OracleDatabaseGoldengateConnectionAssignment resource as most recently observed in GCP.
// +kcc:observedstate:proto=google.cloud.oracledatabase.v1.GoldengateConnectionAssignment
type OracleDatabaseGoldengateConnectionAssignmentObservedState struct {
	// Required. Immutable. The properties of the GoldengateConnectionAssignment.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateConnectionAssignment.properties
	Properties *GoldengateConnectionAssignmentPropertiesObservedState `json:"properties,omitempty"`

	// Output only. The time when the connection assignment was created.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateConnectionAssignment.create_time
	CreateTime *string `json:"createTime,omitempty"`

	// Output only. The OCID of the entitlement linked to this resource.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateConnectionAssignment.entitlement_id
	EntitlementID *string `json:"entitlementID,omitempty"`
}

// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// +kubebuilder:resource:categories=gcp,shortName=gcporacledatabasegoldengateconnectionassignment;gcporacledatabasegoldengateconnectionassignments
// +kubebuilder:subresource:status
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/managed-by-kcc=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/system=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/experimental=true"
// +kubebuilder:printcolumn:name="Age",JSONPath=".metadata.creationTimestamp",type="date"
// +kubebuilder:printcolumn:name="Ready",JSONPath=".status.conditions[?(@.type=='Ready')].status",type="string",description="When 'True', the most recent reconcile of the resource succeeded"
// +kubebuilder:printcolumn:name="Status",JSONPath=".status.conditions[?(@.type=='Ready')].reason",type="string",description="The reason for the value in 'Ready'"
// +kubebuilder:printcolumn:name="Status Age",JSONPath=".status.conditions[?(@.type=='Ready')].lastTransitionTime",type="date",description="The last transition time for the value in 'Status'"

// OracleDatabaseGoldengateConnectionAssignment is the Schema for the OracleDatabaseGoldengateConnectionAssignment API
// +k8s:openapi-gen=true
type OracleDatabaseGoldengateConnectionAssignment struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +required
	Spec   OracleDatabaseGoldengateConnectionAssignmentSpec   `json:"spec,omitempty"`
	Status OracleDatabaseGoldengateConnectionAssignmentStatus `json:"status,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// OracleDatabaseGoldengateConnectionAssignmentList contains a list of OracleDatabaseGoldengateConnectionAssignment
type OracleDatabaseGoldengateConnectionAssignmentList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []OracleDatabaseGoldengateConnectionAssignment `json:"items"`
}

func init() {
	SchemeBuilder.Register(&OracleDatabaseGoldengateConnectionAssignment{}, &OracleDatabaseGoldengateConnectionAssignmentList{})
}
