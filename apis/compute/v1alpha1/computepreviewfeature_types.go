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

// API sources for ComputePreviewFeature, recorded by generate-types:
// +kcc:source:proto=https://github.com/googleapis/googleapis/blob/1765b559c42386788ff0c6412491277b4791107a/google/cloud/compute/v1/compute.proto
// +kcc:source:service-docs=https://developers.google.com/compute/docs/reference/latest/
// +kcc:source:resource-docs=https://cloud.google.com/compute/docs/reference/rest/v1/previewFeatures

package v1alpha1

import (
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var ComputePreviewFeatureGVK = GroupVersion.WithKind("ComputePreviewFeature")

// ComputePreviewFeatureSpec defines the desired state of ComputePreviewFeature
// +kcc:spec:proto=google.cloud.compute.v1.PreviewFeature
// +kcc:required-from-proto
type ComputePreviewFeatureSpec struct {
	// The project that this resource belongs to.
	// +required
	ProjectRef *refsv1beta1.ProjectRef `json:"projectRef"`

	// The ComputePreviewFeature name. If not given, the metadata.name will be used.
	ResourceID *string `json:"resourceID,omitempty"`

	// Specifies whether the feature is enabled or disabled.
	//  Check the ActivationStatus enum for the list of possible values.
	// +kcc:proto:field=google.cloud.compute.v1.PreviewFeature.activation_status
	ActivationStatus *string `json:"activationStatus,omitempty"`

	// Rollout operation of the feature.
	// +kcc:proto:field=google.cloud.compute.v1.PreviewFeature.rollout_operation
	RolloutOperation *PreviewFeatureRolloutOperation `json:"rolloutOperation,omitempty"`
}

// +kcc:proto=google.cloud.compute.v1.PreviewFeatureRolloutOperation
type PreviewFeatureRolloutOperation struct {
	// Input only. The input for the rollout operation.
	// +kcc:proto:field=google.cloud.compute.v1.PreviewFeatureRolloutOperation.rollout_input
	RolloutInput *PreviewFeatureRolloutOperationRolloutInput `json:"rolloutInput,omitempty"`
}

// +kcc:proto=google.cloud.compute.v1.PreviewFeatureRolloutOperationRolloutInput
type PreviewFeatureRolloutOperationRolloutInput struct {
	// Rollout plan name.
	// +kcc:proto:field=google.cloud.compute.v1.PreviewFeatureRolloutOperationRolloutInput.name
	RolloutPlanRef *ComputeRolloutPlanRef `json:"rolloutPlanRef,omitempty"`

	// Predefined rollout plan.
	//  Check the PredefinedRolloutPlan enum for the list of possible values.
	// +kcc:proto:field=google.cloud.compute.v1.PreviewFeatureRolloutOperationRolloutInput.predefined_rollout_plan
	PredefinedRolloutPlan *string `json:"predefinedRolloutPlan,omitempty"`
}

// ComputePreviewFeatureStatus defines the config connector machine state of ComputePreviewFeature
type ComputePreviewFeatureStatus struct {
	/* Conditions represent the latest available observations of the
	   object's current state. */
	Conditions []v1alpha1.Condition `json:"conditions,omitempty"`

	// ObservedGeneration is the generation of the resource that was most recently observed by the Config Connector controller. If this is equal to metadata.generation, then that means that the current reported status reflects the most recent desired state of the resource.
	ObservedGeneration *int64 `json:"observedGeneration,omitempty"`

	// A unique specifier for the ComputePreviewFeature resource in GCP.
	ExternalRef *string `json:"externalRef,omitempty"`

	// ObservedState is the state of the resource as most recently observed in GCP.
	ObservedState *ComputePreviewFeatureObservedState `json:"observedState,omitempty"`
}

// ComputePreviewFeatureObservedState is the state of the ComputePreviewFeature resource as most recently observed in GCP.
// +kcc:observedstate:proto=google.cloud.compute.v1.PreviewFeature
type ComputePreviewFeatureObservedState struct {
	// Output only. [Output Only] Creation timestamp inRFC3339
	//  text format.
	// +kcc:proto:field=google.cloud.compute.v1.PreviewFeature.creation_timestamp
	CreationTimestamp *string `json:"creationTimestamp,omitempty"`

	// Output only. [Output Only] Description of the feature.
	// +kcc:proto:field=google.cloud.compute.v1.PreviewFeature.description
	Description *string `json:"description,omitempty"`

	// Output only. [Output Only] The unique identifier for the resource. This identifier is
	//  defined by the server.
	// +kcc:proto:field=google.cloud.compute.v1.PreviewFeature.id
	ID *uint64 `json:"id,omitempty"`

	// Output only. [Output only] The type of the feature. Always "compute#previewFeature" for
	//  preview features.
	// +kcc:proto:field=google.cloud.compute.v1.PreviewFeature.kind
	Kind *string `json:"kind,omitempty"`

	// Output only. [Output Only] Server-defined URL for the resource.
	// +kcc:proto:field=google.cloud.compute.v1.PreviewFeature.self_link
	SelfLink *string `json:"selfLink,omitempty"`

	// Output only. [Output only] Status of the feature.
	// +kcc:proto:field=google.cloud.compute.v1.PreviewFeature.status
	Status *PreviewFeatureStatus `json:"status,omitempty"`
}

// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// +kubebuilder:resource:categories=gcp,shortName=gcpcomputepreviewfeature;gcpcomputepreviewfeatures
// +kubebuilder:subresource:status
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/managed-by-kcc=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/system=true"
// +kubebuilder:printcolumn:name="Age",JSONPath=".metadata.creationTimestamp",type="date"
// +kubebuilder:printcolumn:name="Ready",JSONPath=".status.conditions[?(@.type=='Ready')].status",type="string",description="When 'True', the most recent reconcile of the resource succeeded"
// +kubebuilder:printcolumn:name="Status",JSONPath=".status.conditions[?(@.type=='Ready')].reason",type="string",description="The reason for the value in 'Ready'"
// +kubebuilder:printcolumn:name="Status Age",JSONPath=".status.conditions[?(@.type=='Ready')].lastTransitionTime",type="date",description="The last transition time for the value in 'Status'"

// ComputePreviewFeature is the Schema for the ComputePreviewFeature API
// +k8s:openapi-gen=true
type ComputePreviewFeature struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +required
	Spec   ComputePreviewFeatureSpec   `json:"spec,omitempty"`
	Status ComputePreviewFeatureStatus `json:"status,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// ComputePreviewFeatureList contains a list of ComputePreviewFeature
type ComputePreviewFeatureList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []ComputePreviewFeature `json:"items"`
}

func init() {
	SchemeBuilder.Register(&ComputePreviewFeature{}, &ComputePreviewFeatureList{})
}
