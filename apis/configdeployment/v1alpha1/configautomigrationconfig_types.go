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

// API sources for ConfigAutoMigrationConfig, recorded by generate-types:
// +kcc:source:proto=https://github.com/GoogleCloudPlatform/k8s-config-connector/blob/master/mockgcp/apis/google/cloud/config/v1/config.proto
// +kcc:source:service-docs=https://cloud.google.com/infrastructure-manager/docs
// +kcc:guess=source-link reason=verify-resource-docs-link
// +kcc:source:resource-docs=https://docs.cloud.google.com/infrastructure-manager/docs/reference/rest/v1/projects.locations.autoMigrationConfig

package v1alpha1

import (
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var ConfigAutoMigrationConfigGVK = GroupVersion.WithKind("ConfigAutoMigrationConfig")

// ConfigAutoMigrationConfigSpec defines the desired state of ConfigAutoMigrationConfig
// +kcc:spec:proto=google.cloud.config.v1.AutoMigrationConfig
// +kcc:required-from-proto
type ConfigAutoMigrationConfigSpec struct {
	// The project that this resource belongs to.
	ProjectRef *refsv1beta1.ProjectRef `json:"projectRef"`

	// The location of this resource.
	Location *string `json:"location"`

	// The ConfigAutoMigrationConfig name. If not given, the metadata.name will be used.
	ResourceID *string `json:"resourceID,omitempty"`
	// Optional. Whether the auto migration is enabled for the project.
	// +kcc:proto:field=google.cloud.config.v1.AutoMigrationConfig.auto_migration_enabled
	AutoMigrationEnabled *bool `json:"autoMigrationEnabled,omitempty"`
}

// ConfigAutoMigrationConfigStatus defines the config connector machine state of ConfigAutoMigrationConfig
type ConfigAutoMigrationConfigStatus struct {
	/* Conditions represent the latest available observations of the
	   object's current state. */
	Conditions []v1alpha1.Condition `json:"conditions,omitempty"`

	// ObservedGeneration is the generation of the resource that was most recently observed by the Config Connector controller. If this is equal to metadata.generation, then that means that the current reported status reflects the most recent desired state of the resource.
	ObservedGeneration *int64 `json:"observedGeneration,omitempty"`

	// A unique specifier for the ConfigAutoMigrationConfig resource in GCP.
	ExternalRef *string `json:"externalRef,omitempty"`

	// ObservedState is the state of the resource as most recently observed in GCP.
	ObservedState *ConfigAutoMigrationConfigObservedState `json:"observedState,omitempty"`
}

// ConfigAutoMigrationConfigObservedState is the state of the ConfigAutoMigrationConfig resource as most recently observed in GCP.
// +kcc:observedstate:proto=google.cloud.config.v1.AutoMigrationConfig
type ConfigAutoMigrationConfigObservedState struct {
	// Output only. Time the AutoMigrationConfig was last updated.
	// +kcc:proto:field=google.cloud.config.v1.AutoMigrationConfig.update_time
	UpdateTime *string `json:"updateTime,omitempty"`
}

// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// +kubebuilder:resource:categories=gcp,shortName=gcpconfigautomigrationconfig;gcpconfigautomigrationconfigs
// +kubebuilder:subresource:status
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/managed-by-kcc=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/system=true"
// +kubebuilder:printcolumn:name="Age",JSONPath=".metadata.creationTimestamp",type="date"
// +kubebuilder:printcolumn:name="Ready",JSONPath=".status.conditions[?(@.type=='Ready')].status",type="string",description="When 'True', the most recent reconcile of the resource succeeded"
// +kubebuilder:printcolumn:name="Status",JSONPath=".status.conditions[?(@.type=='Ready')].reason",type="string",description="The reason for the value in 'Ready'"
// +kubebuilder:printcolumn:name="Status Age",JSONPath=".status.conditions[?(@.type=='Ready')].lastTransitionTime",type="date",description="The last transition time for the value in 'Status'"

// ConfigAutoMigrationConfig is the Schema for the ConfigAutoMigrationConfig API
// +k8s:openapi-gen=true
type ConfigAutoMigrationConfig struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +required
	Spec   ConfigAutoMigrationConfigSpec   `json:"spec,omitempty"`
	Status ConfigAutoMigrationConfigStatus `json:"status,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// ConfigAutoMigrationConfigList contains a list of ConfigAutoMigrationConfig
type ConfigAutoMigrationConfigList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []ConfigAutoMigrationConfig `json:"items"`
}

func init() {
	SchemeBuilder.Register(&ConfigAutoMigrationConfig{}, &ConfigAutoMigrationConfigList{})
}
