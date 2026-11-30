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

// API sources for DLPConnection, recorded by generate-types:
// +kcc:source:proto=https://github.com/GoogleCloudPlatform/k8s-config-connector/blob/master/mockgcp/apis/google/privacy/dlp/v2/dlp.proto
// +kcc:source:service-docs=https://cloud.google.com/sensitive-data-protection/docs/
// +kcc:source:resource-docs=https://docs.cloud.google.com/sensitive-data-protection/docs/reference/rest/v2/projects.locations.connections

package v1alpha1

import (
	parent "github.com/GoogleCloudPlatform/k8s-config-connector/apis/common/parent"
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var DLPConnectionGVK = GroupVersion.WithKind("DLPConnection")

// DLPConnectionSpec defines the desired state of DLPConnection
// +kcc:spec:proto=google.privacy.dlp.v2.Connection
// +kcc:required-from-proto
type DLPConnectionSpec struct {
	*parent.ProjectAndLocationRef `json:",inline"`

	// The DLPConnection name. The server-generated name of the resource. Used for acquisition only. Leave unset to create a new resource.
	ResourceID *string `json:"resourceID,omitempty"`

	// Required. The connection's state in its lifecycle.
	// +kcc:proto:field=google.privacy.dlp.v2.Connection.state
	// +required
	State *string `json:"state,omitempty"`

	// Connect to a Cloud SQL instance.
	// +kcc:proto:field=google.privacy.dlp.v2.Connection.cloud_sql
	CloudSQL *CloudSQLProperties `json:"cloudSQL,omitempty"`
}

// +kcc:proto=google.privacy.dlp.v2.SecretManagerCredential
type SecretManagerCredential struct {
	// Required. The username.
	// +kcc:proto:field=google.privacy.dlp.v2.SecretManagerCredential.username
	// +required
	Username *string `json:"username,omitempty"`

	// Required. The Secret Manager secret version that stores the password.
	// +kcc:proto:field=google.privacy.dlp.v2.SecretManagerCredential.password_secret_version_name
	// +required
	SecretRef *refsv1beta1.SecretManagerSecretVersionRef `json:"secretRef,omitempty"`
}

// DLPConnectionStatus defines the config connector machine state of DLPConnection
type DLPConnectionStatus struct {
	/* Conditions represent the latest available observations of the
	   object's current state. */
	Conditions []v1alpha1.Condition `json:"conditions,omitempty"`

	// ObservedGeneration is the generation of the resource that was most recently observed by the Config Connector controller. If this is equal to metadata.generation, then that means that the current reported status reflects the most recent desired state of the resource.
	ObservedGeneration *int64 `json:"observedGeneration,omitempty"`

	// A unique specifier for the DLPConnection resource in GCP.
	ExternalRef *string `json:"externalRef,omitempty"`

	// ObservedState is the state of the resource as most recently observed in GCP.
	ObservedState *DLPConnectionObservedState `json:"observedState,omitempty"`
}

// DLPConnectionObservedState is the state of the DLPConnection resource as most recently observed in GCP.
// +kcc:observedstate:proto=google.privacy.dlp.v2.Connection
type DLPConnectionObservedState struct {
	// Output only. Name of the connection:
	//  `projects/{project}/locations/{location}/connections/{name}`.
	// +kcc:proto:field=google.privacy.dlp.v2.Connection.name
	Name *string `json:"name,omitempty"`

	// Output only. Set if status == ERROR, to provide additional details. Will
	//  store the last 10 errors sorted with the most recent first.
	// +kcc:proto:field=google.privacy.dlp.v2.Connection.errors
	Errors []Error `json:"errors,omitempty"`
}

// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// +kubebuilder:resource:categories=gcp,shortName=gcpdlpconnection;gcpdlpconnections
// +kubebuilder:subresource:status
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/managed-by-kcc=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/system=true"
// +kubebuilder:printcolumn:name="Age",JSONPath=".metadata.creationTimestamp",type="date"
// +kubebuilder:printcolumn:name="Ready",JSONPath=".status.conditions[?(@.type=='Ready')].status",type="string",description="When 'True', the most recent reconcile of the resource succeeded"
// +kubebuilder:printcolumn:name="Status",JSONPath=".status.conditions[?(@.type=='Ready')].reason",type="string",description="The reason for the value in 'Ready'"
// +kubebuilder:printcolumn:name="Status Age",JSONPath=".status.conditions[?(@.type=='Ready')].lastTransitionTime",type="date",description="The last transition time for the value in 'Status'"

// DLPConnection is the Schema for the DLPConnection API
// +k8s:openapi-gen=true
type DLPConnection struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +required
	Spec   DLPConnectionSpec   `json:"spec,omitempty"`
	Status DLPConnectionStatus `json:"status,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// DLPConnectionList contains a list of DLPConnection
type DLPConnectionList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []DLPConnection `json:"items"`
}

func init() {
	SchemeBuilder.Register(&DLPConnection{}, &DLPConnectionList{})
}
