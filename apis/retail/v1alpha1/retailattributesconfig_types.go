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

// API sources for RetailAttributesConfig, recorded by generate-types:
// +kcc:source:proto=https://github.com/googleapis/googleapis/blob/1765b559c42386788ff0c6412491277b4791107a/google/cloud/retail/v2/catalog.proto
// +kcc:source:service-docs=https://cloud.google.com/recommendations
// +kcc:source:resource-docs=https://docs.cloud.google.com/retail/docs/reference/rest/v2/projects.locations.catalogs.attributesConfig

package v1alpha1

import (
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var RetailAttributesConfigGVK = GroupVersion.WithKind("RetailAttributesConfig")

// RetailAttributesConfigSpec defines the desired state of RetailAttributesConfig
// +kcc:spec:proto=google.cloud.retail.v2.AttributesConfig
// +kcc:required-from-proto
type RetailAttributesConfigSpec struct {
	// The project that this resource belongs to.
	ProjectRef *refsv1beta1.ProjectRef `json:"projectRef"`

	// The location of this resource.
	Location *string `json:"location"`

	// A reference to the projects/{project}/locations/{location}/catalogs/{catalog} this resource belongs to.
	// +kcc:guess
	// CatalogRef *RetailCatalogRef `json:"catalogRef,omitempty"`

	// The RetailAttributesConfig name. If not given, the metadata.name will be used.
	ResourceID *string `json:"resourceID,omitempty"`
	// Enable attribute(s) config at catalog level.
	//  For example, indexable, dynamic_facetable, or searchable for each
	//  attribute.
	//
	//  The key is catalog attribute's name.
	//  For example: `color`, `brands`, `attributes.custom_attribute`, such as
	//  `attributes.xyz`.
	//
	//  The maximum number of catalog attributes allowed in a request is 1000.
	// +kcc:proto:field=google.cloud.retail.v2.AttributesConfig.catalog_attributes
	CatalogAttributes map[string]CatalogAttribute `json:"catalogAttributes,omitempty"`
}

// RetailAttributesConfigStatus defines the config connector machine state of RetailAttributesConfig
type RetailAttributesConfigStatus struct {
	/* Conditions represent the latest available observations of the
	   object's current state. */
	Conditions []v1alpha1.Condition `json:"conditions,omitempty"`

	// ObservedGeneration is the generation of the resource that was most recently observed by the Config Connector controller. If this is equal to metadata.generation, then that means that the current reported status reflects the most recent desired state of the resource.
	ObservedGeneration *int64 `json:"observedGeneration,omitempty"`

	// A unique specifier for the RetailAttributesConfig resource in GCP.
	ExternalRef *string `json:"externalRef,omitempty"`

	// ObservedState is the state of the resource as most recently observed in GCP.
	ObservedState *RetailAttributesConfigObservedState `json:"observedState,omitempty"`
}

// RetailAttributesConfigObservedState is the state of the RetailAttributesConfig resource as most recently observed in GCP.
// +kcc:observedstate:proto=google.cloud.retail.v2.AttributesConfig
type RetailAttributesConfigObservedState struct {
	// Output only. The
	//  [AttributeConfigLevel][google.cloud.retail.v2.AttributeConfigLevel] used
	//  for this catalog.
	// +kcc:proto:field=google.cloud.retail.v2.AttributesConfig.attribute_config_level
	AttributeConfigLevel *string `json:"attributeConfigLevel,omitempty"`
}

// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// +kubebuilder:resource:categories=gcp,shortName=gcpretailattributesconfig;gcpretailattributesconfigs
// +kubebuilder:subresource:status
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/managed-by-kcc=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/system=true"
// +kubebuilder:printcolumn:name="Age",JSONPath=".metadata.creationTimestamp",type="date"
// +kubebuilder:printcolumn:name="Ready",JSONPath=".status.conditions[?(@.type=='Ready')].status",type="string",description="When 'True', the most recent reconcile of the resource succeeded"
// +kubebuilder:printcolumn:name="Status",JSONPath=".status.conditions[?(@.type=='Ready')].reason",type="string",description="The reason for the value in 'Ready'"
// +kubebuilder:printcolumn:name="Status Age",JSONPath=".status.conditions[?(@.type=='Ready')].lastTransitionTime",type="date",description="The last transition time for the value in 'Status'"

// RetailAttributesConfig is the Schema for the RetailAttributesConfig API
// +k8s:openapi-gen=true
type RetailAttributesConfig struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +required
	Spec   RetailAttributesConfigSpec   `json:"spec,omitempty"`
	Status RetailAttributesConfigStatus `json:"status,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// RetailAttributesConfigList contains a list of RetailAttributesConfig
type RetailAttributesConfigList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []RetailAttributesConfig `json:"items"`
}

func init() {
	SchemeBuilder.Register(&RetailAttributesConfig{}, &RetailAttributesConfigList{})
}
