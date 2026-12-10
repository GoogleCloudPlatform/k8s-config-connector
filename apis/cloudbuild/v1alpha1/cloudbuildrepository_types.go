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

// API sources for CloudBuildRepository, recorded by generate-types:
// +kcc:source:proto=https://github.com/googleapis/googleapis/blob/1765b559c42386788ff0c6412491277b4791107a/google/devtools/cloudbuild/v2/repositories.proto
// +kcc:source:service-docs=https://cloud.google.com/cloud-build/docs/
// +kcc:guess=source-link reason=verify-resource-docs-link
// +kcc:source:resource-docs=https://docs.cloud.google.com/cloud-build/docs/reference/rest/v2/projects.locations.connections.repositories

package v1alpha1

import (
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var CloudBuildRepositoryGVK = GroupVersion.WithKind("CloudBuildRepository")

// CloudBuildRepositorySpec defines the desired state of CloudBuildRepository
// +kcc:spec:proto=google.devtools.cloudbuild.v2.Repository
// +kcc:required-from-proto
type CloudBuildRepositorySpec struct {
	// The project that this resource belongs to.
	ProjectRef *refsv1beta1.ProjectRef `json:"projectRef"`

	// The location of this resource.
	Location *string `json:"location"`

	// A reference to the projects/{project}/locations/{location}/connections/{connection} this resource belongs to.
	// +kcc:guess
	// ConnectionRef *CloudBuildConnectionRef `json:"connectionRef,omitempty"`

	// The CloudBuildRepository name. If not given, the metadata.name will be used.
	ResourceID *string `json:"resourceID,omitempty"`
	// Required. Git Clone HTTPS URI.
	// +kcc:proto:field=google.devtools.cloudbuild.v2.Repository.remote_uri
	// +required
	RemoteURI *string `json:"remoteURI,omitempty"`

	// Allows clients to store small amounts of arbitrary data.
	// +kcc:proto:field=google.devtools.cloudbuild.v2.Repository.annotations
	Annotations map[string]string `json:"annotations,omitempty"`

	// This checksum is computed by the server based on the value of other
	//  fields, and may be sent on update and delete requests to ensure the
	//  client has an up-to-date value before proceeding.
	// +kcc:proto:field=google.devtools.cloudbuild.v2.Repository.etag
	Etag *string `json:"etag,omitempty"`
}

// CloudBuildRepositoryStatus defines the config connector machine state of CloudBuildRepository
type CloudBuildRepositoryStatus struct {
	/* Conditions represent the latest available observations of the
	   object's current state. */
	Conditions []v1alpha1.Condition `json:"conditions,omitempty"`

	// ObservedGeneration is the generation of the resource that was most recently observed by the Config Connector controller. If this is equal to metadata.generation, then that means that the current reported status reflects the most recent desired state of the resource.
	ObservedGeneration *int64 `json:"observedGeneration,omitempty"`

	// A unique specifier for the CloudBuildRepository resource in GCP.
	ExternalRef *string `json:"externalRef,omitempty"`

	// ObservedState is the state of the resource as most recently observed in GCP.
	ObservedState *CloudBuildRepositoryObservedState `json:"observedState,omitempty"`
}

// CloudBuildRepositoryObservedState is the state of the CloudBuildRepository resource as most recently observed in GCP.
// +kcc:observedstate:proto=google.devtools.cloudbuild.v2.Repository
type CloudBuildRepositoryObservedState struct {
	// Output only. Server assigned timestamp for when the connection was created.
	// +kcc:proto:field=google.devtools.cloudbuild.v2.Repository.create_time
	CreateTime *string `json:"createTime,omitempty"`

	// Output only. Server assigned timestamp for when the connection was updated.
	// +kcc:proto:field=google.devtools.cloudbuild.v2.Repository.update_time
	UpdateTime *string `json:"updateTime,omitempty"`

	// Output only. External ID of the webhook created for the repository.
	// +kcc:proto:field=google.devtools.cloudbuild.v2.Repository.webhook_id
	WebhookID *string `json:"webhookID,omitempty"`
}

// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// +kubebuilder:resource:categories=gcp,shortName=gcpcloudbuildrepository;gcpcloudbuildrepositories
// +kubebuilder:subresource:status
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/managed-by-kcc=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/system=true"
// +kubebuilder:printcolumn:name="Age",JSONPath=".metadata.creationTimestamp",type="date"
// +kubebuilder:printcolumn:name="Ready",JSONPath=".status.conditions[?(@.type=='Ready')].status",type="string",description="When 'True', the most recent reconcile of the resource succeeded"
// +kubebuilder:printcolumn:name="Status",JSONPath=".status.conditions[?(@.type=='Ready')].reason",type="string",description="The reason for the value in 'Ready'"
// +kubebuilder:printcolumn:name="Status Age",JSONPath=".status.conditions[?(@.type=='Ready')].lastTransitionTime",type="date",description="The last transition time for the value in 'Status'"

// CloudBuildRepository is the Schema for the CloudBuildRepository API
// +k8s:openapi-gen=true
type CloudBuildRepository struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +required
	Spec   CloudBuildRepositorySpec   `json:"spec,omitempty"`
	Status CloudBuildRepositoryStatus `json:"status,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// CloudBuildRepositoryList contains a list of CloudBuildRepository
type CloudBuildRepositoryList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []CloudBuildRepository `json:"items"`
}

func init() {
	SchemeBuilder.Register(&CloudBuildRepository{}, &CloudBuildRepositoryList{})
}
