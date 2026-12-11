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

// API sources for ComputeGlobalFrontendSetting, recorded by generate-types:
// +kcc:source:proto=https://github.com/googleapis/googleapis/blob/1765b559c42386788ff0c6412491277b4791107a/google/cloud/compute/v1/compute.proto
// +kcc:source:service-docs=https://developers.google.com/compute/docs/reference/latest/
// +kcc:guess=source-link reason=verify-resource-docs-link
// +kcc:source:resource-docs=https://docs.cloud.google.com/compute/docs/reference/rest

package v1alpha1

import (
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var ComputeGlobalFrontendSettingGVK = GroupVersion.WithKind("ComputeGlobalFrontendSetting")

// ComputeGlobalFrontendSettingSpec defines the desired state of ComputeGlobalFrontendSetting
// +kcc:spec:proto=google.cloud.compute.v1.GlobalFrontendSettings
// +kcc:required-from-proto
type ComputeGlobalFrontendSettingSpec struct {
	// The project that this resource belongs to.
	ProjectRef *refsv1beta1.ProjectRef `json:"projectRef"`

	// The location of this resource.
	Location *string `json:"location"`

	// The ComputeGlobalFrontendSetting name. If not given, the metadata.name will be used.
	ResourceID *string `json:"resourceID,omitempty"`
	// Customer-settable bundle type.
	//  Check the BundleType enum for the list of possible values.
	// +kcc:proto:field=google.cloud.compute.v1.GlobalFrontendSettings.bundle_type
	BundleType *string `json:"bundleType,omitempty"`

	// Output only. [Output Only] An optional description of this resource.
	// +kcc:proto:field=google.cloud.compute.v1.GlobalFrontendSettings.description
	Description *string `json:"description,omitempty"`
}

// ComputeGlobalFrontendSettingStatus defines the config connector machine state of ComputeGlobalFrontendSetting
type ComputeGlobalFrontendSettingStatus struct {
	/* Conditions represent the latest available observations of the
	   object's current state. */
	Conditions []v1alpha1.Condition `json:"conditions,omitempty"`

	// ObservedGeneration is the generation of the resource that was most recently observed by the Config Connector controller. If this is equal to metadata.generation, then that means that the current reported status reflects the most recent desired state of the resource.
	ObservedGeneration *int64 `json:"observedGeneration,omitempty"`

	// A unique specifier for the ComputeGlobalFrontendSetting resource in GCP.
	ExternalRef *string `json:"externalRef,omitempty"`

	// ObservedState is the state of the resource as most recently observed in GCP.
	ObservedState *ComputeGlobalFrontendSettingObservedState `json:"observedState,omitempty"`
}

// ComputeGlobalFrontendSettingObservedState is the state of the ComputeGlobalFrontendSetting resource as most recently observed in GCP.
// +kcc:observedstate:proto=google.cloud.compute.v1.GlobalFrontendSettings
type ComputeGlobalFrontendSettingObservedState struct {
	// Output only. [Output Only] Creation timestamp in RFC3339 text format.
	// +kcc:guess=placement reason=no-field-behavior-on-message
	// +kcc:proto:field=google.cloud.compute.v1.GlobalFrontendSettings.creation_timestamp
	CreationTimestamp *string `json:"creationTimestamp,omitempty"`

	// Output only. For optimistic locking.
	// +kcc:guess=placement reason=no-field-behavior-on-message
	// +kcc:proto:field=google.cloud.compute.v1.GlobalFrontendSettings.etag
	Etag *string `json:"etag,omitempty"`

	// Output only. [Output Only] The unique identifier for the resource. This identifier is defined by the server.
	// +kcc:guess=placement reason=no-field-behavior-on-message
	// +kcc:proto:field=google.cloud.compute.v1.GlobalFrontendSettings.id
	ID *uint64 `json:"id,omitempty"`

	// Output only. [Output Only] Type of the resource. Always compute#globalFrontendSettings for global frontend settings.
	// +kcc:guess=placement reason=no-field-behavior-on-message
	// +kcc:proto:field=google.cloud.compute.v1.GlobalFrontendSettings.kind
	Kind *string `json:"kind,omitempty"`

	// Output only. [Output Only] Server-defined URL for the resource.
	// +kcc:guess=placement reason=no-field-behavior-on-message
	// +kcc:proto:field=google.cloud.compute.v1.GlobalFrontendSettings.self_link
	SelfLink *string `json:"selfLink,omitempty"`
}

// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// +kubebuilder:resource:categories=gcp,shortName=gcpcomputeglobalfrontendsetting;gcpcomputeglobalfrontendsettings
// +kubebuilder:subresource:status
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/managed-by-kcc=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/system=true"
// +kubebuilder:printcolumn:name="Age",JSONPath=".metadata.creationTimestamp",type="date"
// +kubebuilder:printcolumn:name="Ready",JSONPath=".status.conditions[?(@.type=='Ready')].status",type="string",description="When 'True', the most recent reconcile of the resource succeeded"
// +kubebuilder:printcolumn:name="Status",JSONPath=".status.conditions[?(@.type=='Ready')].reason",type="string",description="The reason for the value in 'Ready'"
// +kubebuilder:printcolumn:name="Status Age",JSONPath=".status.conditions[?(@.type=='Ready')].lastTransitionTime",type="date",description="The last transition time for the value in 'Status'"

// ComputeGlobalFrontendSetting is the Schema for the ComputeGlobalFrontendSetting API
// +k8s:openapi-gen=true
type ComputeGlobalFrontendSetting struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +required
	Spec   ComputeGlobalFrontendSettingSpec   `json:"spec,omitempty"`
	Status ComputeGlobalFrontendSettingStatus `json:"status,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// ComputeGlobalFrontendSettingList contains a list of ComputeGlobalFrontendSetting
type ComputeGlobalFrontendSettingList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []ComputeGlobalFrontendSetting `json:"items"`
}

func init() {
	SchemeBuilder.Register(&ComputeGlobalFrontendSetting{}, &ComputeGlobalFrontendSettingList{})
}
