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

// API sources for RetailGenerativeQuestionsFeatureConfig, recorded by generate-types:
// +kcc:source:proto=https://github.com/googleapis/googleapis/blob/1765b559c42386788ff0c6412491277b4791107a/google/cloud/retail/v2/generative_question.proto
// +kcc:source:service-docs=https://cloud.google.com/recommendations
// +kcc:guess=source-link reason=verify-resource-docs-link
// +kcc:source:resource-docs=https://docs.cloud.google.com/recommendations/docs/reference/rest

package v1alpha1

import (
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var RetailGenerativeQuestionsFeatureConfigGVK = GroupVersion.WithKind("RetailGenerativeQuestionsFeatureConfig")

// RetailGenerativeQuestionsFeatureConfigSpec defines the desired state of RetailGenerativeQuestionsFeatureConfig
// +kcc:spec:proto=google.cloud.retail.v2.GenerativeQuestionsFeatureConfig
// +kcc:required-from-proto
type RetailGenerativeQuestionsFeatureConfigSpec struct {
	// The project that this resource belongs to.
	ProjectRef *refsv1beta1.ProjectRef `json:"projectRef"`

	// The location of this resource.
	Location *string `json:"location"`

	// The RetailGenerativeQuestionsFeatureConfig name. If not given, the metadata.name will be used.
	ResourceID *string `json:"resourceID,omitempty"`
	// Required. Resource name of the affected catalog.
	//  Format: projects/{project}/locations/{location}/catalogs/{catalog}
	// +kcc:guess=possible-reference target=RetailCatalog
	// +kcc:proto:field=google.cloud.retail.v2.GenerativeQuestionsFeatureConfig.catalog
	// +required
	Catalog *string `json:"catalog,omitempty"`

	// Optional. Determines whether questions will be used at serving time.
	//  Note: This feature cannot be enabled until initial data requirements are
	//  satisfied.
	// +kcc:proto:field=google.cloud.retail.v2.GenerativeQuestionsFeatureConfig.feature_enabled
	FeatureEnabled *bool `json:"featureEnabled,omitempty"`

	// Optional. Minimum number of products in the response to trigger follow-up
	//  questions. Value must be 0 or positive.
	// +kcc:proto:field=google.cloud.retail.v2.GenerativeQuestionsFeatureConfig.minimum_products
	MinimumProducts *int32 `json:"minimumProducts,omitempty"`
}

// RetailGenerativeQuestionsFeatureConfigStatus defines the config connector machine state of RetailGenerativeQuestionsFeatureConfig
type RetailGenerativeQuestionsFeatureConfigStatus struct {
	/* Conditions represent the latest available observations of the
	   object's current state. */
	Conditions []v1alpha1.Condition `json:"conditions,omitempty"`

	// ObservedGeneration is the generation of the resource that was most recently observed by the Config Connector controller. If this is equal to metadata.generation, then that means that the current reported status reflects the most recent desired state of the resource.
	ObservedGeneration *int64 `json:"observedGeneration,omitempty"`

	// A unique specifier for the RetailGenerativeQuestionsFeatureConfig resource in GCP.
	ExternalRef *string `json:"externalRef,omitempty"`

	// ObservedState is the state of the resource as most recently observed in GCP.
	// ObservedState *RetailGenerativeQuestionsFeatureConfigObservedState `json:"observedState,omitempty"`
}

// RetailGenerativeQuestionsFeatureConfigObservedState is the state of the RetailGenerativeQuestionsFeatureConfig resource as most recently observed in GCP.
// +kcc:observedstate:proto=google.cloud.retail.v2.GenerativeQuestionsFeatureConfig
// type RetailGenerativeQuestionsFeatureConfigObservedState struct {
// }

// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// +kubebuilder:resource:categories=gcp,shortName=gcpretailgenerativequestionsfeatureconfig;gcpretailgenerativequestionsfeatureconfigs
// +kubebuilder:subresource:status
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/managed-by-kcc=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/system=true"
// +kubebuilder:printcolumn:name="Age",JSONPath=".metadata.creationTimestamp",type="date"
// +kubebuilder:printcolumn:name="Ready",JSONPath=".status.conditions[?(@.type=='Ready')].status",type="string",description="When 'True', the most recent reconcile of the resource succeeded"
// +kubebuilder:printcolumn:name="Status",JSONPath=".status.conditions[?(@.type=='Ready')].reason",type="string",description="The reason for the value in 'Ready'"
// +kubebuilder:printcolumn:name="Status Age",JSONPath=".status.conditions[?(@.type=='Ready')].lastTransitionTime",type="date",description="The last transition time for the value in 'Status'"

// RetailGenerativeQuestionsFeatureConfig is the Schema for the RetailGenerativeQuestionsFeatureConfig API
// +k8s:openapi-gen=true
type RetailGenerativeQuestionsFeatureConfig struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +required
	Spec   RetailGenerativeQuestionsFeatureConfigSpec   `json:"spec,omitempty"`
	Status RetailGenerativeQuestionsFeatureConfigStatus `json:"status,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// RetailGenerativeQuestionsFeatureConfigList contains a list of RetailGenerativeQuestionsFeatureConfig
type RetailGenerativeQuestionsFeatureConfigList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []RetailGenerativeQuestionsFeatureConfig `json:"items"`
}

func init() {
	SchemeBuilder.Register(&RetailGenerativeQuestionsFeatureConfig{}, &RetailGenerativeQuestionsFeatureConfigList{})
}
