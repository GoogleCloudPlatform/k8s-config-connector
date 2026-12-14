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

// API sources for SecurityCenterMuteConfig, recorded by generate-types:
// +kcc:source:proto=https://github.com/googleapis/googleapis/blob/1765b559c42386788ff0c6412491277b4791107a/google/cloud/securitycenter/v1/mute_config.proto
// +kcc:source:service-docs=https://cloud.google.com/security-command-center
// +kcc:source:resource-docs=https://docs.cloud.google.com/security-command-center/docs/reference/rest/v1/organizations.muteConfigs

package v1alpha1

import (
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var SecurityCenterMuteConfigGVK = GroupVersion.WithKind("SecurityCenterMuteConfig")

// SecurityCenterMuteConfigSpec defines the desired state of SecurityCenterMuteConfig
// +kcc:spec:proto=google.cloud.securitycenter.v1.MuteConfig
// +kcc:required-from-proto
type SecurityCenterMuteConfigSpec struct {
	// The organization that this resource belongs to.
	OrganizationRef *refsv1beta1.OrganizationRef `json:"organizationRef"`

	// The SecurityCenterMuteConfig name. If not given, the metadata.name will be used.
	ResourceID *string `json:"resourceID,omitempty"`
	// A description of the mute config.
	// +kcc:proto:field=google.cloud.securitycenter.v1.MuteConfig.description
	Description *string `json:"description,omitempty"`

	// Required. An expression that defines the filter to apply across
	//  create/update events of findings. While creating a filter string, be
	//  mindful of the scope in which the mute configuration is being created.
	//  E.g., If a filter contains project = X but is created under the project = Y
	//  scope, it might not match any findings.
	//
	//  The following field and operator combinations are supported:
	//
	//  * severity: `=`, `:`
	//  * category: `=`, `:`
	//  * resource.name: `=`, `:`
	//  * resource.project_name: `=`, `:`
	//  * resource.project_display_name: `=`, `:`
	//  * resource.folders.resource_folder: `=`, `:`
	//  * resource.parent_name: `=`, `:`
	//  * resource.parent_display_name: `=`, `:`
	//  * resource.type: `=`, `:`
	//  * finding_class: `=`, `:`
	//  * indicator.ip_addresses: `=`, `:`
	//  * indicator.domains: `=`, `:`
	// +kcc:proto:field=google.cloud.securitycenter.v1.MuteConfig.filter
	// +required
	Filter *string `json:"filter,omitempty"`

	// Optional. The type of the mute config, which determines what type of mute
	//  state the config affects. The static mute state takes precedence over the
	//  dynamic mute state. Immutable after creation. STATIC by default if not set
	//  during creation.
	// +kcc:proto:field=google.cloud.securitycenter.v1.MuteConfig.type
	Type *string `json:"type,omitempty"`

	// Optional. The expiry of the mute config. Only applicable for dynamic
	//  configs. If the expiry is set, when the config expires, it is removed from
	//  all findings.
	// +kcc:proto:field=google.cloud.securitycenter.v1.MuteConfig.expiry_time
	ExpiryTime *string `json:"expiryTime,omitempty"`
}

// SecurityCenterMuteConfigStatus defines the config connector machine state of SecurityCenterMuteConfig
type SecurityCenterMuteConfigStatus struct {
	/* Conditions represent the latest available observations of the
	   object's current state. */
	Conditions []v1alpha1.Condition `json:"conditions,omitempty"`

	// ObservedGeneration is the generation of the resource that was most recently observed by the Config Connector controller. If this is equal to metadata.generation, then that means that the current reported status reflects the most recent desired state of the resource.
	ObservedGeneration *int64 `json:"observedGeneration,omitempty"`

	// A unique specifier for the SecurityCenterMuteConfig resource in GCP.
	ExternalRef *string `json:"externalRef,omitempty"`

	// ObservedState is the state of the resource as most recently observed in GCP.
	ObservedState *SecurityCenterMuteConfigObservedState `json:"observedState,omitempty"`
}

// SecurityCenterMuteConfigObservedState is the state of the SecurityCenterMuteConfig resource as most recently observed in GCP.
// +kcc:observedstate:proto=google.cloud.securitycenter.v1.MuteConfig
type SecurityCenterMuteConfigObservedState struct {
	// Output only. The time at which the mute config was created.
	//  This field is set by the server and will be ignored if provided on config
	//  creation.
	// +kcc:proto:field=google.cloud.securitycenter.v1.MuteConfig.create_time
	CreateTime *string `json:"createTime,omitempty"`

	// Output only. The most recent time at which the mute config was updated.
	//  This field is set by the server and will be ignored if provided on config
	//  creation or update.
	// +kcc:proto:field=google.cloud.securitycenter.v1.MuteConfig.update_time
	UpdateTime *string `json:"updateTime,omitempty"`

	// Output only. Email address of the user who last edited the mute config.
	//  This field is set by the server and will be ignored if provided on config
	//  creation or update.
	// +kcc:proto:field=google.cloud.securitycenter.v1.MuteConfig.most_recent_editor
	MostRecentEditor *string `json:"mostRecentEditor,omitempty"`
}

// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// +kubebuilder:resource:categories=gcp,shortName=gcpsecuritycentermuteconfig;gcpsecuritycentermuteconfigs
// +kubebuilder:subresource:status
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/managed-by-kcc=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/system=true"
// +kubebuilder:printcolumn:name="Age",JSONPath=".metadata.creationTimestamp",type="date"
// +kubebuilder:printcolumn:name="Ready",JSONPath=".status.conditions[?(@.type=='Ready')].status",type="string",description="When 'True', the most recent reconcile of the resource succeeded"
// +kubebuilder:printcolumn:name="Status",JSONPath=".status.conditions[?(@.type=='Ready')].reason",type="string",description="The reason for the value in 'Ready'"
// +kubebuilder:printcolumn:name="Status Age",JSONPath=".status.conditions[?(@.type=='Ready')].lastTransitionTime",type="date",description="The last transition time for the value in 'Status'"

// SecurityCenterMuteConfig is the Schema for the SecurityCenterMuteConfig API
// +k8s:openapi-gen=true
type SecurityCenterMuteConfig struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +required
	Spec   SecurityCenterMuteConfigSpec   `json:"spec,omitempty"`
	Status SecurityCenterMuteConfigStatus `json:"status,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// SecurityCenterMuteConfigList contains a list of SecurityCenterMuteConfig
type SecurityCenterMuteConfigList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []SecurityCenterMuteConfig `json:"items"`
}

func init() {
	SchemeBuilder.Register(&SecurityCenterMuteConfig{}, &SecurityCenterMuteConfigList{})
}
