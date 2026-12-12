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

// API sources for SecurityCenterResourceValueConfig, recorded by generate-types:
// +kcc:source:proto=https://github.com/googleapis/googleapis/blob/1765b559c42386788ff0c6412491277b4791107a/google/cloud/securitycenter/v1/resource_value_config.proto
// +kcc:source:service-docs=https://cloud.google.com/security-command-center
// +kcc:source:resource-docs=https://docs.cloud.google.com/security-command-center/docs/reference/rest/v1/organizations.resourceValueConfigs

package v1alpha1

import (
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var SecurityCenterResourceValueConfigGVK = GroupVersion.WithKind("SecurityCenterResourceValueConfig")

// SecurityCenterResourceValueConfigSpec defines the desired state of SecurityCenterResourceValueConfig
// +kcc:spec:proto=google.cloud.securitycenter.v1.ResourceValueConfig
// +kcc:required-from-proto
type SecurityCenterResourceValueConfigSpec struct {
	// The organization that this resource belongs to.
	OrganizationRef *refsv1beta1.OrganizationRef `json:"organizationRef"`

	// The SecurityCenterResourceValueConfig ID (which is server-generated). This field is acquire-only: if not given, a new resource value config is created with a server-assigned ID; if given, Config Connector will acquire the existing resource value config with this ID.
	ResourceID *string `json:"resourceID,omitempty"`
	// Required. Resource value level this expression represents
	// +kcc:proto:field=google.cloud.securitycenter.v1.ResourceValueConfig.resource_value
	// +required
	ResourceValue *string `json:"resourceValue,omitempty"`

	// Required. Tag values combined with `AND` to check against.
	//  Values in the form "tagValues/123"
	//  Example: `[ "tagValues/123", "tagValues/456", "tagValues/789" ]`
	//  https://cloud.google.com/resource-manager/docs/tags/tags-creating-and-managing
	// +kcc:proto:field=google.cloud.securitycenter.v1.ResourceValueConfig.tag_values
	// +required
	TagValues []string `json:"tagValues,omitempty"`

	// Apply resource_value only to resources that match resource_type.
	//  resource_type will be checked with `AND` of other resources.
	//  For example, "storage.googleapis.com/Bucket" with resource_value "HIGH"
	//  will apply "HIGH" value only to "storage.googleapis.com/Bucket" resources.
	// +kcc:proto:field=google.cloud.securitycenter.v1.ResourceValueConfig.resource_type
	ResourceType *string `json:"resourceType,omitempty"`

	// Project or folder to scope this configuration to.
	//  For example, "project/456" would apply this configuration only to resources
	//  in "project/456" scope will be checked with `AND` of other
	//  resources.
	// +kcc:proto:field=google.cloud.securitycenter.v1.ResourceValueConfig.scope
	Scope *string `json:"scope,omitempty"`

	// List of resource labels to search for, evaluated with `AND`.
	//  For example, `"resource_labels_selector": {"key": "value", "env": "prod"}`
	//  will match resources with labels "key": "value" `AND` "env":
	//  "prod"
	//  https://cloud.google.com/resource-manager/docs/creating-managing-labels
	// +kcc:proto:field=google.cloud.securitycenter.v1.ResourceValueConfig.resource_labels_selector
	ResourceLabelsSelector map[string]string `json:"resourceLabelsSelector,omitempty"`

	// Description of the resource value configuration.
	// +kcc:proto:field=google.cloud.securitycenter.v1.ResourceValueConfig.description
	Description *string `json:"description,omitempty"`

	// Cloud provider this configuration applies to
	// +kcc:proto:field=google.cloud.securitycenter.v1.ResourceValueConfig.cloud_provider
	CloudProvider *string `json:"cloudProvider,omitempty"`

	// A mapping of the sensitivity on Sensitive Data Protection finding to
	//  resource values. This mapping can only be used in combination with a
	//  resource_type that is related to BigQuery, e.g.
	//  "bigquery.googleapis.com/Dataset".
	// +kcc:proto:field=google.cloud.securitycenter.v1.ResourceValueConfig.sensitive_data_protection_mapping
	SensitiveDataProtectionMapping *ResourceValueConfig_SensitiveDataProtectionMapping `json:"sensitiveDataProtectionMapping,omitempty"`
}

// SecurityCenterResourceValueConfigStatus defines the config connector machine state of SecurityCenterResourceValueConfig
type SecurityCenterResourceValueConfigStatus struct {
	/* Conditions represent the latest available observations of the
	   object's current state. */
	Conditions []v1alpha1.Condition `json:"conditions,omitempty"`

	// ObservedGeneration is the generation of the resource that was most recently observed by the Config Connector controller. If this is equal to metadata.generation, then that means that the current reported status reflects the most recent desired state of the resource.
	ObservedGeneration *int64 `json:"observedGeneration,omitempty"`

	// A unique specifier for the SecurityCenterResourceValueConfig resource in GCP.
	ExternalRef *string `json:"externalRef,omitempty"`

	// ObservedState is the state of the resource as most recently observed in GCP.
	ObservedState *SecurityCenterResourceValueConfigObservedState `json:"observedState,omitempty"`
}

// SecurityCenterResourceValueConfigObservedState is the state of the SecurityCenterResourceValueConfig resource as most recently observed in GCP.
// +kcc:observedstate:proto=google.cloud.securitycenter.v1.ResourceValueConfig
type SecurityCenterResourceValueConfigObservedState struct {
	// Output only. Timestamp this resource value configuration was created.
	// +kcc:proto:field=google.cloud.securitycenter.v1.ResourceValueConfig.create_time
	CreateTime *string `json:"createTime,omitempty"`

	// Output only. Timestamp this resource value configuration was last updated.
	// +kcc:proto:field=google.cloud.securitycenter.v1.ResourceValueConfig.update_time
	UpdateTime *string `json:"updateTime,omitempty"`
}

// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// +kubebuilder:resource:categories=gcp,shortName=gcpsecuritycenterresourcevalueconfig;gcpsecuritycenterresourcevalueconfigs
// +kubebuilder:subresource:status
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/managed-by-kcc=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/system=true"
// +kubebuilder:printcolumn:name="Age",JSONPath=".metadata.creationTimestamp",type="date"
// +kubebuilder:printcolumn:name="Ready",JSONPath=".status.conditions[?(@.type=='Ready')].status",type="string",description="When 'True', the most recent reconcile of the resource succeeded"
// +kubebuilder:printcolumn:name="Status",JSONPath=".status.conditions[?(@.type=='Ready')].reason",type="string",description="The reason for the value in 'Ready'"
// +kubebuilder:printcolumn:name="Status Age",JSONPath=".status.conditions[?(@.type=='Ready')].lastTransitionTime",type="date",description="The last transition time for the value in 'Status'"

// SecurityCenterResourceValueConfig is the Schema for the SecurityCenterResourceValueConfig API
// +k8s:openapi-gen=true
type SecurityCenterResourceValueConfig struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +required
	Spec   SecurityCenterResourceValueConfigSpec   `json:"spec,omitempty"`
	Status SecurityCenterResourceValueConfigStatus `json:"status,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// SecurityCenterResourceValueConfigList contains a list of SecurityCenterResourceValueConfig
type SecurityCenterResourceValueConfigList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []SecurityCenterResourceValueConfig `json:"items"`
}

func init() {
	SchemeBuilder.Register(&SecurityCenterResourceValueConfig{}, &SecurityCenterResourceValueConfigList{})
}
