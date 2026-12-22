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

package v1beta1

import (
	refs "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var DLPStoredInfoTypeGVK = GroupVersion.WithKind("DLPStoredInfoType")

type CustomInfoType_Dictionary struct {
	// Newline-delimited file of words in Cloud Storage. Only a single file is accepted.
	CloudStoragePath *CloudStoragePath `json:"cloudStoragePath,omitempty"`

	// List of words or phrases to search for.
	WordList *CustomInfoType_Dictionary_WordList `json:"wordList,omitempty"`
}

type CloudStoragePath struct {
	// A url representing a file or path (no wildcards) in Cloud Storage. Example: gs://[BUCKET_NAME]/dictionary.txt
	Path string `json:"path"`
}

type CustomInfoType_Dictionary_WordList struct {
	// Words or phrases defining the dictionary. The dictionary must contain at least one phrase and every phrase must contain at least 2 characters that are letters or digits. [required]
	// +required
	Words []string `json:"words"`
}

type LargeCustomDictionaryConfig struct {
	// Field in a BigQuery table where each cell represents a dictionary phrase.
	BigQueryField *BigQueryField `json:"bigQueryField,omitempty"`

	// Set of files containing newline-delimited lists of dictionary phrases.
	CloudStorageFileSet *CloudStorageFileSet `json:"cloudStorageFileSet,omitempty"`

	// Location to store dictionary artifacts in Google Cloud Storage. These files will only be accessible by project owners and the DLP API. If any of these artifacts are modified, the dictionary is considered invalid and can no longer be used.
	OutputPath *CloudStoragePath `json:"outputPath,omitempty"`
}

type BigQueryField struct {
	// Designated field in the BigQuery table.
	Field *FieldID `json:"field,omitempty"`

	// Source table of the field.
	Table *BigQueryTable `json:"table,omitempty"`
}

type FieldID struct {
	// Name describing the field.
	Name *string `json:"name,omitempty"`
}

type BigQueryTableDatasetRef struct {
	/* Dataset ID of the table.

	Allowed value: The Google Cloud resource name of a `BigQueryDataset` resource (format: `projects/{{project}}/datasets/{{name}}`). */
	External string `json:"external,omitempty"`

	/* Name of the referent. More info: https://kubernetes.io/docs/concepts/overview/working-with-objects/names/#names */
	Name string `json:"name,omitempty"`

	/* Namespace of the referent. More info: https://kubernetes.io/docs/concepts/overview/working-with-objects/namespaces/ */
	Namespace string `json:"namespace,omitempty"`
}

type BigQueryTableProjectRef struct {
	/* The Google Cloud Platform project ID of the project containing the table. If omitted, project ID is inferred from the API call.

	Allowed value: The Google Cloud resource name of a `Project` resource (format: `projects/{{name}}`). */
	External string `json:"external,omitempty"`

	/* Name of the referent. More info: https://kubernetes.io/docs/concepts/overview/working-with-objects/names/#names */
	Name string `json:"name,omitempty"`

	/* Namespace of the referent. More info: https://kubernetes.io/docs/concepts/overview/working-with-objects/namespaces/ */
	Namespace string `json:"namespace,omitempty"`
}

type BigQueryTableTableRef struct {
	/* Name of the table.

	Allowed value: The Google Cloud resource name of a `BigQueryTable` resource (format: `projects/{{project}}/datasets/{{dataset_id}}/tables/{{name}}`). */
	External string `json:"external,omitempty"`

	/* Name of the referent. More info: https://kubernetes.io/docs/concepts/overview/working-with-objects/names/#names */
	Name string `json:"name,omitempty"`

	/* Namespace of the referent. More info: https://kubernetes.io/docs/concepts/overview/working-with-objects/namespaces/ */
	Namespace string `json:"namespace,omitempty"`
}

type BigQueryTable struct {
	DatasetRef *BigQueryTableDatasetRef `json:"datasetRef,omitempty"`
	ProjectRef *BigQueryTableProjectRef `json:"projectRef,omitempty"`
	TableRef   *BigQueryTableTableRef   `json:"tableRef,omitempty"`
}

type CloudStorageFileSet struct {
	// The url, in the format `gs:///`. Trailing wildcard in the path is allowed.
	URL string `json:"url"`
}

type CustomInfoType_Regex struct {
	// The index of the submatch to extract as findings. When not specified, the entire match is returned. No more than 3 may be included.
	GroupIndexes []int64 `json:"groupIndexes,omitempty"`

	// Pattern defining the regular expression. Its syntax (https://github.com/google/re2/wiki/Syntax) can be found under the google/re2 repository on GitHub.
	Pattern string `json:"pattern"`
}

// +kcc:proto=google.privacy.dlp.v2.StoredInfoType
type DLPStoredInfoTypeSpec struct {
	// Description of the StoredInfoType (max 256 characters).
	Description *string `json:"description,omitempty"`

	// Store dictionary-based CustomInfoType.
	Dictionary *CustomInfoType_Dictionary `json:"dictionary,omitempty"`

	// Display name of the StoredInfoType (max 256 characters).
	DisplayName *string `json:"displayName,omitempty"`

	// StoredInfoType where findings are defined by a dictionary of phrases.
	LargeCustomDictionary *LargeCustomDictionaryConfig `json:"largeCustomDictionary,omitempty"`

	// Immutable. The location of the resource
	Location *string `json:"location,omitempty"`

	// Immutable. The Organization that this resource belongs to. Only one of [organizationRef, projectRef] may be specified.
	OrganizationRef *refs.OrganizationRef `json:"organizationRef,omitempty"`

	// Immutable. The Project that this resource belongs to. Only one of [organizationRef, projectRef] may be specified.
	ProjectRef *refs.ProjectRef `json:"projectRef,omitempty"`

	// Store regular expression-based StoredInfoType.
	Regex *CustomInfoType_Regex `json:"regex,omitempty"`

	// Immutable. Optional. The service-generated name of the resource. Used for acquisition only. Leave unset to create a new resource.
	ResourceID *string `json:"resourceID,omitempty"`
}

type DLPStoredInfoTypeStatus struct {
	/* Conditions represent the latest available observation of the resource's current state. */
	Conditions []v1alpha1.Condition `json:"conditions,omitempty"`

	// ObservedGeneration is the generation of the resource that was most recently observed by the Config Connector controller. If this is equal to metadata.generation, then that means that the current reported status reflects the most recent desired state of the resource.
	ObservedGeneration *int64 `json:"observedGeneration,omitempty"`

	// A unique specifier for the DLPStoredInfoType resource in GCP.
	ExternalRef *string `json:"externalRef,omitempty"`
}

// +kcc:observedstate:proto=google.privacy.dlp.v2.StoredInfoType
type DLPStoredInfoTypeObservedState struct {
}

// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// +kubebuilder:resource:categories=gcp,shortName=gcpdlpstoredinfotype;gcpdlpstoredinfotypes
// +kubebuilder:subresource:status
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/dcl2crd=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/managed-by-kcc=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/stability-level=stable"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/system=true"
// +kubebuilder:printcolumn:name="Age",JSONPath=".metadata.creationTimestamp",type="date"
// +kubebuilder:printcolumn:name="Ready",JSONPath=".status.conditions[?(@.type=='Ready')].status",type="string",description="When 'True', the most recent reconcile of the resource succeeded"
// +kubebuilder:printcolumn:name="Status",JSONPath=".status.conditions[?(@.type=='Ready')].reason",type="string",description="The reason for the value in 'Ready'"
// +kubebuilder:printcolumn:name="Status Age",JSONPath=".status.conditions[?(@.type=='Ready')].lastTransitionTime",type="date",description="The last transition time for the value in 'Status'"

// DLPStoredInfoType is the Schema for the DLPStoredInfoType API
// +k8s:openapi-gen=true
type DLPStoredInfoType struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   DLPStoredInfoTypeSpec   `json:"spec,omitempty"`
	Status DLPStoredInfoTypeStatus `json:"status,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// DLPStoredInfoTypeList contains a list of DLPStoredInfoType
type DLPStoredInfoTypeList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []DLPStoredInfoType `json:"items"`
}

func init() {
	SchemeBuilder.Register(&DLPStoredInfoType{}, &DLPStoredInfoTypeList{})
}
