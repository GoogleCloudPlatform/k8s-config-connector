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

// API sources for StorageIntelligenceConfig, recorded by generate-types:
// +kcc:source:proto=https://github.com/googleapis/googleapis/blob/1765b559c42386788ff0c6412491277b4791107a/google/storage/control/v2/storage_control.proto
// +kcc:source:service-docs=https://cloud.google.com/storage/docs/apis
// +kcc:source:resource-docs=https://cloud.google.com/storage/docs/configure-storage-intelligence

package v1alpha1

import (
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var StorageIntelligenceConfigGVK = GroupVersion.WithKind("StorageIntelligenceConfig")

// StorageIntelligenceConfigSpec defines the desired state of StorageIntelligenceConfig
// +kcc:spec:proto=google.storage.control.v2.IntelligenceConfig
// +kcc:required-from-proto
// +kubebuilder:validation:XValidation:rule="(has(self.projectRef) ? 1 : 0) + (has(self.folderRef) ? 1 : 0) + (has(self.organizationRef) ? 1 : 0) <= 1",message="At most one of projectRef, folderRef, or organizationRef may be specified."
type StorageIntelligenceConfigSpec struct {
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

	// Optional. The edition configuration of the `IntelligenceConfig` resource.
	// +kcc:proto:field=google.storage.control.v2.IntelligenceConfig.edition_config
	EditionConfig *string `json:"editionConfig,omitempty"`

	// Optional. Filter over location and bucket.
	// +kcc:proto:field=google.storage.control.v2.IntelligenceConfig.filter
	Filter *IntelligenceConfig_Filter `json:"filter,omitempty"`
}

// StorageIntelligenceConfigStatus defines the config connector machine state of StorageIntelligenceConfig
type StorageIntelligenceConfigStatus struct {
	/* Conditions represent the latest available observations of the
	   object's current state. */
	Conditions []v1alpha1.Condition `json:"conditions,omitempty"`

	// ObservedGeneration is the generation of the resource that was most recently observed by the Config Connector controller. If this is equal to metadata.generation, then that means that the current reported status reflects the most recent desired state of the resource.
	ObservedGeneration *int64 `json:"observedGeneration,omitempty"`

	// A unique specifier for the StorageIntelligenceConfig resource in GCP.
	ExternalRef *string `json:"externalRef,omitempty"`

	// ObservedState is the state of the resource as most recently observed in GCP.
	ObservedState *StorageIntelligenceConfigObservedState `json:"observedState,omitempty"`
}

// StorageIntelligenceConfigObservedState is the state of the StorageIntelligenceConfig resource as most recently observed in GCP.
// +kcc:observedstate:proto=google.storage.control.v2.IntelligenceConfig
type StorageIntelligenceConfigObservedState struct {
	// Output only. The time at which the `IntelligenceConfig` resource is last
	//  updated.
	// +kcc:proto:field=google.storage.control.v2.IntelligenceConfig.update_time
	UpdateTime *string `json:"updateTime,omitempty"`

	// Output only. The `IntelligenceConfig` resource that is applicable for the
	//  resource.
	// +kcc:proto:field=google.storage.control.v2.IntelligenceConfig.effective_intelligence_config
	EffectiveIntelligenceConfig *IntelligenceConfig_EffectiveIntelligenceConfigObservedState `json:"effectiveIntelligenceConfig,omitempty"`

	// The trial configuration of the `IntelligenceConfig` resource.
	// +kcc:proto:field=google.storage.control.v2.IntelligenceConfig.trial_config
	TrialConfig *IntelligenceConfig_TrialConfigObservedState `json:"trialConfig,omitempty"`
}

// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// +kubebuilder:resource:categories=gcp,shortName=gcpstorageintelligenceconfig;gcpstorageintelligenceconfigs
// +kubebuilder:subresource:status
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/managed-by-kcc=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/system=true"
// +kubebuilder:printcolumn:name="Age",JSONPath=".metadata.creationTimestamp",type="date"
// +kubebuilder:printcolumn:name="Ready",JSONPath=".status.conditions[?(@.type=='Ready')].status",type="string",description="When 'True', the most recent reconcile of the resource succeeded"
// +kubebuilder:printcolumn:name="Status",JSONPath=".status.conditions[?(@.type=='Ready')].reason",type="string",description="The reason for the value in 'Ready'"
// +kubebuilder:printcolumn:name="Status Age",JSONPath=".status.conditions[?(@.type=='Ready')].lastTransitionTime",type="date",description="The last transition time for the value in 'Status'"

// StorageIntelligenceConfig is the Schema for the StorageIntelligenceConfig API
// +k8s:openapi-gen=true
type StorageIntelligenceConfig struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +required
	Spec   StorageIntelligenceConfigSpec   `json:"spec,omitempty"`
	Status StorageIntelligenceConfigStatus `json:"status,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// StorageIntelligenceConfigList contains a list of StorageIntelligenceConfig
type StorageIntelligenceConfigList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []StorageIntelligenceConfig `json:"items"`
}

func init() {
	SchemeBuilder.Register(&StorageIntelligenceConfig{}, &StorageIntelligenceConfigList{})
}
