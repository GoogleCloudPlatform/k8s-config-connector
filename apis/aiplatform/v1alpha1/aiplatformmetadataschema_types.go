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

// API sources for AIPlatformMetadataSchema, recorded by generate-types:
// +kcc:source:proto=https://github.com/googleapis/googleapis/blob/e7513c828b8db536fa12fc5493d541f323aedf90/google/cloud/aiplatform/v1/metadata_schema.proto
// +kcc:source:service-docs=https://cloud.google.com/vertex-ai/
// +kcc:source:resource-docs=https://docs.cloud.google.com/vertex-ai/docs/reference/rest/v1/projects.locations.metadataStores.metadataSchemas

package v1alpha1

import (
	vertexaiv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/vertexai/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var AIPlatformMetadataSchemaGVK = GroupVersion.WithKind("AIPlatformMetadataSchema")

// AIPlatformMetadataSchemaSpec defines the desired state of AIPlatformMetadataSchema
// +kcc:spec:proto=google.cloud.aiplatform.v1.MetadataSchema
// +kcc:required-from-proto
type AIPlatformMetadataSchemaSpec struct {
	// The VertexAIMetadataStore this AIPlatformMetadataSchema is created under.
	// +required
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="parentRef is immutable"
	ParentRef *vertexaiv1beta1.MetadataStoreRef `json:"parentRef"`

	// The AIPlatformMetadataSchema name. If not given, the metadata.name will be used.
	ResourceID *string `json:"resourceID,omitempty"`
	// The version of the MetadataSchema. The version's format must match
	//  the following regular expression: `^[0-9]+[.][0-9]+[.][0-9]+$`, which would
	//  allow to order/compare different versions. Example: 1.0.0, 1.0.1, etc.
	// +kcc:proto:field=google.cloud.aiplatform.v1.MetadataSchema.schema_version
	SchemaVersion *string `json:"schemaVersion,omitempty"`

	// Required. The raw YAML string representation of the MetadataSchema. The
	//  combination of [MetadataSchema.version] and the schema name given by
	//  `title` in [MetadataSchema.schema] must be unique within a MetadataStore.
	//
	//  The schema is defined as an OpenAPI 3.0.2
	//  [MetadataSchema
	//  Object](https://github.com/OAI/OpenAPI-Specification/blob/master/versions/3.0.2.md#schemaObject)
	// +kcc:proto:field=google.cloud.aiplatform.v1.MetadataSchema.schema
	// +required
	Schema *string `json:"schema,omitempty"`

	// The type of the MetadataSchema. This is a property that identifies which
	//  metadata types will use the MetadataSchema.
	// +kcc:proto:field=google.cloud.aiplatform.v1.MetadataSchema.schema_type
	SchemaType *string `json:"schemaType,omitempty"`

	// Description of the Metadata Schema
	// +kcc:proto:field=google.cloud.aiplatform.v1.MetadataSchema.description
	Description *string `json:"description,omitempty"`
}

// AIPlatformMetadataSchemaStatus defines the config connector machine state of AIPlatformMetadataSchema
type AIPlatformMetadataSchemaStatus struct {
	/* Conditions represent the latest available observations of the
	   object's current state. */
	Conditions []v1alpha1.Condition `json:"conditions,omitempty"`

	// ObservedGeneration is the generation of the resource that was most recently observed by the Config Connector controller. If this is equal to metadata.generation, then that means that the current reported status reflects the most recent desired state of the resource.
	ObservedGeneration *int64 `json:"observedGeneration,omitempty"`

	// A unique specifier for the AIPlatformMetadataSchema resource in GCP.
	ExternalRef *string `json:"externalRef,omitempty"`

	// ObservedState is the state of the resource as most recently observed in GCP.
	ObservedState *AIPlatformMetadataSchemaObservedState `json:"observedState,omitempty"`
}

// AIPlatformMetadataSchemaObservedState is the state of the AIPlatformMetadataSchema resource as most recently observed in GCP.
// +kcc:observedstate:proto=google.cloud.aiplatform.v1.MetadataSchema
type AIPlatformMetadataSchemaObservedState struct {
	// Output only. Timestamp when this MetadataSchema was created.
	// +kcc:proto:field=google.cloud.aiplatform.v1.MetadataSchema.create_time
	CreateTime *string `json:"createTime,omitempty"`
}

// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// +kubebuilder:resource:categories=gcp,shortName=gcpaiplatformmetadataschema;gcpaiplatformmetadataschemas
// +kubebuilder:subresource:status
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/managed-by-kcc=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/system=true"
// +kubebuilder:printcolumn:name="Age",JSONPath=".metadata.creationTimestamp",type="date"
// +kubebuilder:printcolumn:name="Ready",JSONPath=".status.conditions[?(@.type=='Ready')].status",type="string",description="When 'True', the most recent reconcile of the resource succeeded"
// +kubebuilder:printcolumn:name="Status",JSONPath=".status.conditions[?(@.type=='Ready')].reason",type="string",description="The reason for the value in 'Ready'"
// +kubebuilder:printcolumn:name="Status Age",JSONPath=".status.conditions[?(@.type=='Ready')].lastTransitionTime",type="date",description="The last transition time for the value in 'Status'"

// AIPlatformMetadataSchema is the Schema for the AIPlatformMetadataSchema API
// +k8s:openapi-gen=true
type AIPlatformMetadataSchema struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +required
	Spec   AIPlatformMetadataSchemaSpec   `json:"spec,omitempty"`
	Status AIPlatformMetadataSchemaStatus `json:"status,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// AIPlatformMetadataSchemaList contains a list of AIPlatformMetadataSchema
type AIPlatformMetadataSchemaList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []AIPlatformMetadataSchema `json:"items"`
}

func init() {
	SchemeBuilder.Register(&AIPlatformMetadataSchema{}, &AIPlatformMetadataSchemaList{})
}
