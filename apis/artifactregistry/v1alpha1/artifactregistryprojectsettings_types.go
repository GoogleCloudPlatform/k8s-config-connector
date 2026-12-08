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

// API sources for ArtifactRegistryProjectSettings, recorded by generate-types:
// +kcc:source:proto=https://github.com/googleapis/googleapis/blob/1765b559c42386788ff0c6412491277b4791107a/google/devtools/artifactregistry/v1/settings.proto
// +kcc:source:service-docs=https://cloud.google.com/artifacts/docs/
// +kcc:guess=source-link reason=verify-resource-docs-link
// +kcc:source:resource-docs=https://docs.cloud.google.com/artifacts/docs/reference/rest/v1/projects.projectSettings

package v1alpha1

import (
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var ArtifactRegistryProjectSettingsGVK = GroupVersion.WithKind("ArtifactRegistryProjectSettings")

// ArtifactRegistryProjectSettingsSpec defines the desired state of ArtifactRegistryProjectSettings
// +kcc:spec:proto=google.devtools.artifactregistry.v1.ProjectSettings
// +kcc:required-from-proto
type ArtifactRegistryProjectSettingsSpec struct {
	// The project that this resource belongs to.
	ProjectRef *refsv1beta1.ProjectRef `json:"projectRef"`

	// The ArtifactRegistryProjectSettings name. If not given, the metadata.name will be used.
	ResourceID *string `json:"resourceID,omitempty"`
	// The redirection state of the legacy repositories in this project.
	// +kcc:proto:field=google.devtools.artifactregistry.v1.ProjectSettings.legacy_redirection_state
	LegacyRedirectionState *string `json:"legacyRedirectionState,omitempty"`

	// The percentage of pull traffic to redirect from GCR to AR when using
	//  partial redirection.
	// +kcc:proto:field=google.devtools.artifactregistry.v1.ProjectSettings.pull_percent
	PullPercent *int32 `json:"pullPercent,omitempty"`
}

// ArtifactRegistryProjectSettingsStatus defines the config connector machine state of ArtifactRegistryProjectSettings
type ArtifactRegistryProjectSettingsStatus struct {
	/* Conditions represent the latest available observations of the
	   object's current state. */
	Conditions []v1alpha1.Condition `json:"conditions,omitempty"`

	// ObservedGeneration is the generation of the resource that was most recently observed by the Config Connector controller. If this is equal to metadata.generation, then that means that the current reported status reflects the most recent desired state of the resource.
	ObservedGeneration *int64 `json:"observedGeneration,omitempty"`

	// A unique specifier for the ArtifactRegistryProjectSettings resource in GCP.
	ExternalRef *string `json:"externalRef,omitempty"`

	// ObservedState is the state of the resource as most recently observed in GCP.
	// ObservedState *ArtifactRegistryProjectSettingsObservedState `json:"observedState,omitempty"`
}

// ArtifactRegistryProjectSettingsObservedState is the state of the ArtifactRegistryProjectSettings resource as most recently observed in GCP.
// +kcc:observedstate:proto=google.devtools.artifactregistry.v1.ProjectSettings
// type ArtifactRegistryProjectSettingsObservedState struct {
// }

// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// +kubebuilder:resource:categories=gcp,shortName=gcpartifactregistryprojectsettings;gcpartifactregistryprojectsettings
// +kubebuilder:subresource:status
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/managed-by-kcc=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/system=true"
// +kubebuilder:printcolumn:name="Age",JSONPath=".metadata.creationTimestamp",type="date"
// +kubebuilder:printcolumn:name="Ready",JSONPath=".status.conditions[?(@.type=='Ready')].status",type="string",description="When 'True', the most recent reconcile of the resource succeeded"
// +kubebuilder:printcolumn:name="Status",JSONPath=".status.conditions[?(@.type=='Ready')].reason",type="string",description="The reason for the value in 'Ready'"
// +kubebuilder:printcolumn:name="Status Age",JSONPath=".status.conditions[?(@.type=='Ready')].lastTransitionTime",type="date",description="The last transition time for the value in 'Status'"

// ArtifactRegistryProjectSettings is the Schema for the ArtifactRegistryProjectSettings API
// +k8s:openapi-gen=true
type ArtifactRegistryProjectSettings struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +required
	Spec   ArtifactRegistryProjectSettingsSpec   `json:"spec,omitempty"`
	Status ArtifactRegistryProjectSettingsStatus `json:"status,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// ArtifactRegistryProjectSettingsList contains a list of ArtifactRegistryProjectSettings
type ArtifactRegistryProjectSettingsList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []ArtifactRegistryProjectSettings `json:"items"`
}

func init() {
	SchemeBuilder.Register(&ArtifactRegistryProjectSettings{}, &ArtifactRegistryProjectSettingsList{})
}
