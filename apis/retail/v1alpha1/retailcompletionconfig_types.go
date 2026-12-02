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

// API sources for RetailCompletionConfig, recorded by generate-types:
// +kcc:source:proto=https://github.com/googleapis/googleapis/blob/1765b559c42386788ff0c6412491277b4791107a/google/cloud/retail/v2/catalog.proto
// +kcc:source:service-docs=https://cloud.google.com/recommendations
// +kcc:guess=source-link reason=verify-resource-docs-link
// +kcc:source:resource-docs=https://docs.cloud.google.com/recommendations/docs/reference/rest/v2/projects.locations.catalogs.completionConfig

package v1alpha1

import (
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var RetailCompletionConfigGVK = GroupVersion.WithKind("RetailCompletionConfig")

// RetailCompletionConfigSpec defines the desired state of RetailCompletionConfig
// +kcc:spec:proto=google.cloud.retail.v2.CompletionConfig
// +kcc:required-from-proto
type RetailCompletionConfigSpec struct {
	// The project that this resource belongs to.
	ProjectRef *refsv1beta1.ProjectRef `json:"projectRef"`

	// The location of this resource.
	Location *string `json:"location"`

	// A reference to the projects/{project}/locations/{location}/catalogs/{catalog} this resource belongs to.
	// +kcc:guess
	// CatalogRef *RetailCatalogRef `json:"catalogRef,omitempty"`

	// The RetailCompletionConfig name. If not given, the metadata.name will be used.
	ResourceID *string `json:"resourceID,omitempty"`
	// Specifies the matching order for autocomplete suggestions, e.g., a query
	//  consisting of 'sh' with 'out-of-order' specified would suggest "women's
	//  shoes", whereas a query of 'red s' with 'exact-prefix' specified would
	//  suggest "red shoes". Currently supported values:
	//
	//  * 'out-of-order'
	//  * 'exact-prefix'
	//
	//  Default value: 'exact-prefix'.
	// +kcc:proto:field=google.cloud.retail.v2.CompletionConfig.matching_order
	MatchingOrder *string `json:"matchingOrder,omitempty"`

	// The maximum number of autocomplete suggestions returned per term. Default
	//  value is 20. If left unset or set to 0, then will fallback to default
	//  value.
	//
	//  Value range is 1 to 20.
	// +kcc:proto:field=google.cloud.retail.v2.CompletionConfig.max_suggestions
	MaxSuggestions *int32 `json:"maxSuggestions,omitempty"`

	// The minimum number of characters needed to be typed in order to get
	//  suggestions. Default value is 2. If left unset or set to 0, then will
	//  fallback to default value.
	//
	//  Value range is 1 to 20.
	// +kcc:proto:field=google.cloud.retail.v2.CompletionConfig.min_prefix_length
	MinPrefixLength *int32 `json:"minPrefixLength,omitempty"`

	// If set to true, the auto learning function is enabled. Auto learning uses
	//  user data to generate suggestions using ML techniques. Default value is
	//  false. Only after enabling auto learning can users use `cloud-retail`
	//  data in
	//  [CompleteQueryRequest][google.cloud.retail.v2.CompleteQueryRequest].
	// +kcc:proto:field=google.cloud.retail.v2.CompletionConfig.auto_learning
	AutoLearning *bool `json:"autoLearning,omitempty"`
}

// RetailCompletionConfigStatus defines the config connector machine state of RetailCompletionConfig
type RetailCompletionConfigStatus struct {
	/* Conditions represent the latest available observations of the
	   object's current state. */
	Conditions []v1alpha1.Condition `json:"conditions,omitempty"`

	// ObservedGeneration is the generation of the resource that was most recently observed by the Config Connector controller. If this is equal to metadata.generation, then that means that the current reported status reflects the most recent desired state of the resource.
	ObservedGeneration *int64 `json:"observedGeneration,omitempty"`

	// A unique specifier for the RetailCompletionConfig resource in GCP.
	ExternalRef *string `json:"externalRef,omitempty"`

	// ObservedState is the state of the resource as most recently observed in GCP.
	ObservedState *RetailCompletionConfigObservedState `json:"observedState,omitempty"`
}

// RetailCompletionConfigObservedState is the state of the RetailCompletionConfig resource as most recently observed in GCP.
// +kcc:observedstate:proto=google.cloud.retail.v2.CompletionConfig
type RetailCompletionConfigObservedState struct {
	// Output only. The source data for the latest import of the autocomplete
	//  suggestion phrases.
	// +kcc:proto:field=google.cloud.retail.v2.CompletionConfig.suggestions_input_config
	SuggestionsInputConfig *CompletionDataInputConfigObservedState `json:"suggestionsInputConfig,omitempty"`

	// Output only. Name of the LRO corresponding to the latest suggestion terms
	//  list import.
	//
	//  Can use [GetOperation][google.longrunning.Operations.GetOperation] API
	//  method to retrieve the latest state of the Long Running Operation.
	// +kcc:proto:field=google.cloud.retail.v2.CompletionConfig.last_suggestions_import_operation
	LastSuggestionsImportOperation *string `json:"lastSuggestionsImportOperation,omitempty"`

	// Output only. The source data for the latest import of the autocomplete
	//  denylist phrases.
	// +kcc:proto:field=google.cloud.retail.v2.CompletionConfig.denylist_input_config
	DenylistInputConfig *CompletionDataInputConfigObservedState `json:"denylistInputConfig,omitempty"`

	// Output only. Name of the LRO corresponding to the latest denylist import.
	//
	//  Can use [GetOperation][google.longrunning.Operations.GetOperation] API to
	//  retrieve the latest state of the Long Running Operation.
	// +kcc:proto:field=google.cloud.retail.v2.CompletionConfig.last_denylist_import_operation
	LastDenylistImportOperation *string `json:"lastDenylistImportOperation,omitempty"`

	// Output only. The source data for the latest import of the autocomplete
	//  allowlist phrases.
	// +kcc:proto:field=google.cloud.retail.v2.CompletionConfig.allowlist_input_config
	AllowlistInputConfig *CompletionDataInputConfigObservedState `json:"allowlistInputConfig,omitempty"`

	// Output only. Name of the LRO corresponding to the latest allowlist import.
	//
	//  Can use [GetOperation][google.longrunning.Operations.GetOperation] API to
	//  retrieve the latest state of the Long Running Operation.
	// +kcc:proto:field=google.cloud.retail.v2.CompletionConfig.last_allowlist_import_operation
	LastAllowlistImportOperation *string `json:"lastAllowlistImportOperation,omitempty"`
}

// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// +kubebuilder:resource:categories=gcp,shortName=gcpretailcompletionconfig;gcpretailcompletionconfigs
// +kubebuilder:subresource:status
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/managed-by-kcc=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/system=true"
// +kubebuilder:printcolumn:name="Age",JSONPath=".metadata.creationTimestamp",type="date"
// +kubebuilder:printcolumn:name="Ready",JSONPath=".status.conditions[?(@.type=='Ready')].status",type="string",description="When 'True', the most recent reconcile of the resource succeeded"
// +kubebuilder:printcolumn:name="Status",JSONPath=".status.conditions[?(@.type=='Ready')].reason",type="string",description="The reason for the value in 'Ready'"
// +kubebuilder:printcolumn:name="Status Age",JSONPath=".status.conditions[?(@.type=='Ready')].lastTransitionTime",type="date",description="The last transition time for the value in 'Status'"

// RetailCompletionConfig is the Schema for the RetailCompletionConfig API
// +k8s:openapi-gen=true
type RetailCompletionConfig struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +required
	Spec   RetailCompletionConfigSpec   `json:"spec,omitempty"`
	Status RetailCompletionConfigStatus `json:"status,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// RetailCompletionConfigList contains a list of RetailCompletionConfig
type RetailCompletionConfigList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []RetailCompletionConfig `json:"items"`
}

func init() {
	SchemeBuilder.Register(&RetailCompletionConfig{}, &RetailCompletionConfigList{})
}
