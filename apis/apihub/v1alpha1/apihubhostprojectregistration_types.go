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

// API sources for APIHubHostProjectRegistration, recorded by generate-types:
// +kcc:source:proto=https://github.com/googleapis/googleapis/blob/cdc919ff596e263f2cc55a9780d2f74633da1ced/google/cloud/apihub/v1/host_project_registration_service.proto
// +kcc:source:service-docs=https://cloud.google.com/apigee/docs/api-hub/what-is-api-hub
// +kcc:source:resource-docs=https://docs.cloud.google.com/apigee/docs/reference/apis/apihub/rest/v1/projects.locations.hostProjectRegistrations

package v1alpha1

import (
	parent "github.com/GoogleCloudPlatform/k8s-config-connector/apis/common/parent"
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var APIHubHostProjectRegistrationGVK = GroupVersion.WithKind("APIHubHostProjectRegistration")

// APIHubHostProjectRegistrationSpec defines the desired state of APIHubHostProjectRegistration
// +kcc:spec:proto=google.cloud.apihub.v1.HostProjectRegistration
// +kcc:required-from-proto
type APIHubHostProjectRegistrationSpec struct {
	*parent.ProjectAndLocationRef `json:",inline"`

	// The APIHubHostProjectRegistration name. If not given, the metadata.name will be used.
	ResourceID *string `json:"resourceID,omitempty"`

	// Required. Immutable. Google cloud project name in the format:
	//  "projects/abc" or "projects/123". As input, project name with either
	//  project id or number are accepted. As output, this field will contain
	//  project number.
	// +kcc:proto:field=google.cloud.apihub.v1.HostProjectRegistration.gcp_project
	// +required
	GcpProjectRef *refsv1beta1.ProjectRef `json:"gcpProjectRef"`
}

// APIHubHostProjectRegistrationStatus defines the config connector machine state of APIHubHostProjectRegistration
type APIHubHostProjectRegistrationStatus struct {
	/* Conditions represent the latest available observations of the
	   object's current state. */
	Conditions []v1alpha1.Condition `json:"conditions,omitempty"`

	// ObservedGeneration is the generation of the resource that was most recently observed by the Config Connector controller. If this is equal to metadata.generation, then that means that the current reported status reflects the most recent desired state of the resource.
	ObservedGeneration *int64 `json:"observedGeneration,omitempty"`

	// A unique specifier for the APIHubHostProjectRegistration resource in GCP.
	ExternalRef *string `json:"externalRef,omitempty"`

	// ObservedState is the state of the resource as most recently observed in GCP.
	ObservedState *APIHubHostProjectRegistrationObservedState `json:"observedState,omitempty"`
}

// APIHubHostProjectRegistrationObservedState is the state of the APIHubHostProjectRegistration resource as most recently observed in GCP.
// +kcc:observedstate:proto=google.cloud.apihub.v1.HostProjectRegistration
type APIHubHostProjectRegistrationObservedState struct {
	// Output only. The time at which the host project registration was created.
	// +kcc:proto:field=google.cloud.apihub.v1.HostProjectRegistration.create_time
	CreateTime *string `json:"createTime,omitempty"`
}

// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// +kubebuilder:resource:categories=gcp,shortName=gcpapihubhostprojectregistration;gcpapihubhostprojectregistrations
// +kubebuilder:subresource:status
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/managed-by-kcc=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/system=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/experimental=true"
// +kubebuilder:printcolumn:name="Age",JSONPath=".metadata.creationTimestamp",type="date"
// +kubebuilder:printcolumn:name="Ready",JSONPath=".status.conditions[?(@.type=='Ready')].status",type="string",description="When 'True', the most recent reconcile of the resource succeeded"
// +kubebuilder:printcolumn:name="Status",JSONPath=".status.conditions[?(@.type=='Ready')].reason",type="string",description="The reason for the value in 'Ready'"
// +kubebuilder:printcolumn:name="Status Age",JSONPath=".status.conditions[?(@.type=='Ready')].lastTransitionTime",type="date",description="The last transition time for the value in 'Status'"

// APIHubHostProjectRegistration is the Schema for the APIHubHostProjectRegistration API
// +k8s:openapi-gen=true
type APIHubHostProjectRegistration struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +required
	Spec   APIHubHostProjectRegistrationSpec   `json:"spec,omitempty"`
	Status APIHubHostProjectRegistrationStatus `json:"status,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// APIHubHostProjectRegistrationList contains a list of APIHubHostProjectRegistration
type APIHubHostProjectRegistrationList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []APIHubHostProjectRegistration `json:"items"`
}

func init() {
	SchemeBuilder.Register(&APIHubHostProjectRegistration{}, &APIHubHostProjectRegistrationList{})
}
