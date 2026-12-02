// Copyright 2026 Google LLC
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package v1alpha1

import (
	"github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var IdentityPlatformDefaultSupportedIDPConfigGVK = GroupVersion.WithKind("IdentityPlatformDefaultSupportedIDPConfig")

type IdentityPlatformDefaultSupportedIDPConfigSpec struct {
	// OAuth client ID.
	// +required
	ClientID string `json:"clientId"`

	// OAuth client secret.
	// +required
	ClientSecret string `json:"clientSecret"`

	// If this IDP allows the user to sign in.
	// +optional
	Enabled *bool `json:"enabled,omitempty"`

	// The project that this resource belongs to.
	// +required
	ProjectRef refs.ProjectRef `json:"projectRef"`

	// Immutable. Optional. The idpId of the resource. Used for creation and acquisition. When unset, the value of `metadata.name` is used as the default.
	// +optional
	ResourceID *string `json:"resourceID,omitempty"`
}

type IdentityPlatformDefaultSupportedIDPConfigStatus struct {
	// Conditions represent the latest available observation of the resource's current state.
	// +optional
	Conditions []v1alpha1.Condition `json:"conditions,omitempty"`

	// A unique specifier for the IdentityPlatformDefaultSupportedIDPConfig resource in GCP.
	// +optional
	ExternalRef *string `json:"externalRef,omitempty"`

	// The name of the DefaultSupportedIdpConfig resource.
	// +optional
	Name *string `json:"name,omitempty"`

	// ObservedGeneration is the generation of the resource that was most recently observed by the Config Connector controller. If this is equal to metadata.generation, then that means that the current reported status reflects the most recent desired state of the resource.
	// +optional
	ObservedGeneration *int64 `json:"observedGeneration,omitempty"`
}

// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// +kubebuilder:resource:categories=gcp,shortName=gcpidentityplatformdefaultsupportedidpconfig;gcpidentityplatformdefaultsupportedidpconfigs
// +kubebuilder:subresource:status
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/managed-by-kcc=true";"cnrm.cloud.google.com/stability-level=alpha";"cnrm.cloud.google.com/system=true";"cnrm.cloud.google.com/tf2crd=true"
// +kubebuilder:printcolumn:name="Age",type="date",JSONPath=".metadata.creationTimestamp"
// +kubebuilder:printcolumn:name="Ready",type="string",JSONPath=".status.conditions[?(@.type=='Ready')].status",description="When 'True', the most recent reconcile of the resource succeeded"
// +kubebuilder:printcolumn:name="Status",type="string",JSONPath=".status.conditions[?(@.type=='Ready')].reason",description="The reason for the value in 'Ready'"
// +kubebuilder:printcolumn:name="Status Age",type="date",JSONPath=".status.conditions[?(@.type=='Ready')].lastTransitionTime",description="The last transition time for the value in 'Status'"

// IdentityPlatformDefaultSupportedIDPConfig is the Schema for the identityplatform API
// +k8s:openapi-gen=true
type IdentityPlatformDefaultSupportedIDPConfig struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   IdentityPlatformDefaultSupportedIDPConfigSpec   `json:"spec"`
	Status IdentityPlatformDefaultSupportedIDPConfigStatus `json:"status,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object

// IdentityPlatformDefaultSupportedIDPConfigList contains a list of IdentityPlatformDefaultSupportedIDPConfig
type IdentityPlatformDefaultSupportedIDPConfigList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []IdentityPlatformDefaultSupportedIDPConfig `json:"items"`
}

func init() {
	SchemeBuilder.Register(&IdentityPlatformDefaultSupportedIDPConfig{}, &IdentityPlatformDefaultSupportedIDPConfigList{})
}
