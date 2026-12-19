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

// API sources for DataLineageConfig, recorded by generate-types:
// +kcc:source:proto=https://github.com/googleapis/googleapis/blob/1765b559c42386788ff0c6412491277b4791107a/google/cloud/datacatalog/lineage/configmanagement/v1/configmanagement.proto
// +kcc:source:service-docs=https://cloud.google.com/data-catalog
// +kcc:source:resource-docs=https://docs.cloud.google.com/data-catalog/docs/reference/data-lineage/rest/v1/projects.locations.config

package v1alpha1

import (
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var DataLineageConfigGVK = GroupVersion.WithKind("DataLineageConfig")

// DataLineageConfigSpec defines the desired state of DataLineageConfig
// +kcc:spec:proto=google.cloud.datacatalog.lineage.configmanagement.v1.Config
// +kcc:required-from-proto
// +kubebuilder:validation:XValidation:rule="(has(self.projectRef) ? 1 : 0) + (has(self.folderRef) ? 1 : 0) + (has(self.organizationRef) ? 1 : 0) == 1",message="Exactly one of projectRef, folderRef, or organizationRef must be specified."
type DataLineageConfigSpec struct {
	// The project that this resource belongs to.
	// +optional
	ProjectRef *refsv1beta1.ProjectRef `json:"projectRef,omitempty"`

	// The folder that this resource belongs to.
	// +optional
	FolderRef *refsv1beta1.FolderRef `json:"folderRef,omitempty"`

	// The organization that this resource belongs to.
	// +optional
	OrganizationRef *refsv1beta1.OrganizationRef `json:"organizationRef,omitempty"`

	// The location of this resource.
	Location *string `json:"location"`

	// Optional. Ingestion rule for Data Lineage ingestion.
	// +kcc:proto:field=google.cloud.datacatalog.lineage.configmanagement.v1.Config.ingestion
	Ingestion *Config_Ingestion `json:"ingestion,omitempty"`
}

// DataLineageConfigStatus defines the config connector machine state of DataLineageConfig
type DataLineageConfigStatus struct {
	/* Conditions represent the latest available observations of the
	   object's current state. */
	Conditions []v1alpha1.Condition `json:"conditions,omitempty"`

	// ObservedGeneration is the generation of the resource that was most recently observed by the Config Connector controller. If this is equal to metadata.generation, then that means that the current reported status reflects the most recent desired state of the resource.
	ObservedGeneration *int64 `json:"observedGeneration,omitempty"`

	// A unique specifier for the DataLineageConfig resource in GCP.
	ExternalRef *string `json:"externalRef,omitempty"`

	// ObservedState is the state of the resource as most recently observed in GCP.
	ObservedState *DataLineageConfigObservedState `json:"observedState,omitempty"`
}

// DataLineageConfigObservedState is the state of the DataLineageConfig resource as most recently observed in GCP.
// +kcc:observedstate:proto=google.cloud.datacatalog.lineage.configmanagement.v1.Config
type DataLineageConfigObservedState struct {
	// Optional. `etag` is used for optimistic concurrency control as a way
	//  to help prevent simultaneous updates of a config from overwriting each
	//  other. It is required that systems make use of the `etag` in the
	//  read-modify-write cycle to perform config updates in order to avoid race
	//  conditions: An `etag` is returned in the response to `GetConfig`, and
	//  systems are expected to put that etag in the request to `UpdateConfig` to
	//  ensure that their change will be applied to the same version of the config.
	//  If an `etag` is not provided in the call to `UpdateConfig`, then the
	//  existing config, if any, will be overwritten.
	// +kcc:proto:field=google.cloud.datacatalog.lineage.configmanagement.v1.Config.etag
	Etag *string `json:"etag,omitempty"`
}

// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// +kubebuilder:resource:categories=gcp,shortName=gcpdatalineageconfig;gcpdatalineageconfigs
// +kubebuilder:subresource:status
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/managed-by-kcc=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/system=true"
// +kubebuilder:printcolumn:name="Age",JSONPath=".metadata.creationTimestamp",type="date"
// +kubebuilder:printcolumn:name="Ready",JSONPath=".status.conditions[?(@.type=='Ready')].status",type="string",description="When 'True', the most recent reconcile of the resource succeeded"
// +kubebuilder:printcolumn:name="Status",JSONPath=".status.conditions[?(@.type=='Ready')].reason",type="string",description="The reason for the value in 'Ready'"
// +kubebuilder:printcolumn:name="Status Age",JSONPath=".status.conditions[?(@.type=='Ready')].lastTransitionTime",type="date",description="The last transition time for the value in 'Status'"

// DataLineageConfig is the Schema for the DataLineageConfig API
// +k8s:openapi-gen=true
type DataLineageConfig struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +required
	Spec   DataLineageConfigSpec   `json:"spec,omitempty"`
	Status DataLineageConfigStatus `json:"status,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// DataLineageConfigList contains a list of DataLineageConfig
type DataLineageConfigList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []DataLineageConfig `json:"items"`
}

func init() {
	SchemeBuilder.Register(&DataLineageConfig{}, &DataLineageConfigList{})
}
