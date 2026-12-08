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

// API sources for DataformConfig, recorded by generate-types:
// +kcc:source:proto=https://github.com/googleapis/googleapis/blob/cdc919ff596e263f2cc55a9780d2f74633da1ced/google/cloud/dataform/v1/dataform.proto
// +kcc:source:service-docs=https://cloud.google.com/dataform/docs
// +kcc:guess=source-link reason=verify-resource-docs-link
// +kcc:source:resource-docs=https://docs.cloud.google.com/dataform/docs/reference/rest/v1/projects.locations.config

package v1alpha1

import (
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var DataformConfigGVK = GroupVersion.WithKind("DataformConfig")

// DataformConfigSpec defines the desired state of DataformConfig
// +kcc:spec:proto=google.cloud.dataform.v1.Config
// +kcc:required-from-proto
type DataformConfigSpec struct {
	// The project that this resource belongs to.
	ProjectRef *refsv1beta1.ProjectRef `json:"projectRef"`

	// The location of this resource.
	Location *string `json:"location"`

	// The DataformConfig name. If not given, the metadata.name will be used.
	ResourceID *string `json:"resourceID,omitempty"`
	// Optional. The default KMS key that is used if no encryption key is provided
	//  when a repository is created.
	// +kcc:proto:field=google.cloud.dataform.v1.Config.default_kms_key_name
	DefaultKMSKeyName *string `json:"defaultKMSKeyName,omitempty"`
}

// DataformConfigStatus defines the config connector machine state of DataformConfig
type DataformConfigStatus struct {
	/* Conditions represent the latest available observations of the
	   object's current state. */
	Conditions []v1alpha1.Condition `json:"conditions,omitempty"`

	// ObservedGeneration is the generation of the resource that was most recently observed by the Config Connector controller. If this is equal to metadata.generation, then that means that the current reported status reflects the most recent desired state of the resource.
	ObservedGeneration *int64 `json:"observedGeneration,omitempty"`

	// A unique specifier for the DataformConfig resource in GCP.
	ExternalRef *string `json:"externalRef,omitempty"`

	// ObservedState is the state of the resource as most recently observed in GCP.
	ObservedState *DataformConfigObservedState `json:"observedState,omitempty"`
}

// DataformConfigObservedState is the state of the DataformConfig resource as most recently observed in GCP.
// +kcc:observedstate:proto=google.cloud.dataform.v1.Config
type DataformConfigObservedState struct {
	// Output only. All the metadata information that is used internally to serve
	//  the resource. For example: timestamps, flags, status fields, etc. The
	//  format of this field is a JSON string.
	// +kcc:proto:field=google.cloud.dataform.v1.Config.internal_metadata
	InternalMetadata *string `json:"internalMetadata,omitempty"`
}

// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// +kubebuilder:resource:categories=gcp,shortName=gcpdataformconfig;gcpdataformconfigs
// +kubebuilder:subresource:status
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/managed-by-kcc=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/system=true"
// +kubebuilder:printcolumn:name="Age",JSONPath=".metadata.creationTimestamp",type="date"
// +kubebuilder:printcolumn:name="Ready",JSONPath=".status.conditions[?(@.type=='Ready')].status",type="string",description="When 'True', the most recent reconcile of the resource succeeded"
// +kubebuilder:printcolumn:name="Status",JSONPath=".status.conditions[?(@.type=='Ready')].reason",type="string",description="The reason for the value in 'Ready'"
// +kubebuilder:printcolumn:name="Status Age",JSONPath=".status.conditions[?(@.type=='Ready')].lastTransitionTime",type="date",description="The last transition time for the value in 'Status'"

// DataformConfig is the Schema for the DataformConfig API
// +k8s:openapi-gen=true
type DataformConfig struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +required
	Spec   DataformConfigSpec   `json:"spec,omitempty"`
	Status DataformConfigStatus `json:"status,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// DataformConfigList contains a list of DataformConfig
type DataformConfigList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []DataformConfig `json:"items"`
}

func init() {
	SchemeBuilder.Register(&DataformConfig{}, &DataformConfigList{})
}
