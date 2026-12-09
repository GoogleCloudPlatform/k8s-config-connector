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

// API sources for AIPlatformRAGFile, recorded by generate-types:
// +kcc:source:proto=https://github.com/googleapis/googleapis/blob/e7513c828b8db536fa12fc5493d541f323aedf90/google/cloud/aiplatform/v1/vertex_rag_data.proto
// +kcc:source:service-docs=https://cloud.google.com/vertex-ai/
// +kcc:source:resource-docs=https://docs.cloud.google.com/vertex-ai/docs/reference/rest/v1/projects.locations.ragCorpora.ragFiles

package v1alpha1

import (
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var AIPlatformRAGFileGVK = GroupVersion.WithKind("AIPlatformRAGFile")

// AIPlatformRAGFileSpec defines the desired state of AIPlatformRAGFile
// +kcc:spec:proto=google.cloud.aiplatform.v1.RagFile
// +kcc:required-from-proto
type AIPlatformRAGFileSpec struct {
	// The project that this resource belongs to.
	ProjectRef *refsv1beta1.ProjectRef `json:"projectRef"`

	// The location of this resource.
	Location *string `json:"location"`

	// A reference to the projects/{project}/locations/{location}/ragCorpora/{rag_corpus} this resource belongs to.
	// +kcc:guess
	// RagCorporaRef *AIPlatformRAGCorpusRef `json:"ragCorporaRef,omitempty"`

	// The AIPlatformRAGFile name. If not given, the metadata.name will be used.
	ResourceID *string `json:"resourceID,omitempty"`
	// The RagFile is imported from a Slack channel.
	// +kcc:proto:field=google.cloud.aiplatform.v1.RagFile.slack_source
	SlackSource *SlackSource `json:"slackSource,omitempty"`

	// The RagFile is imported from a Jira query.
	// +kcc:proto:field=google.cloud.aiplatform.v1.RagFile.jira_source
	JiraSource *JiraSource `json:"jiraSource,omitempty"`

	// The RagFile is imported from a SharePoint source.
	// +kcc:proto:field=google.cloud.aiplatform.v1.RagFile.share_point_sources
	SharePointSources *SharePointSources `json:"sharePointSources,omitempty"`

	// Required. The display name of the RagFile.
	//  The name can be up to 128 characters long and can consist of any UTF-8
	//  characters.
	// +kcc:proto:field=google.cloud.aiplatform.v1.RagFile.display_name
	// +required
	DisplayName *string `json:"displayName,omitempty"`

	// Optional. The description of the RagFile.
	// +kcc:proto:field=google.cloud.aiplatform.v1.RagFile.description
	Description *string `json:"description,omitempty"`
}

// AIPlatformRAGFileStatus defines the config connector machine state of AIPlatformRAGFile
type AIPlatformRAGFileStatus struct {
	/* Conditions represent the latest available observations of the
	   object's current state. */
	Conditions []v1alpha1.Condition `json:"conditions,omitempty"`

	// ObservedGeneration is the generation of the resource that was most recently observed by the Config Connector controller. If this is equal to metadata.generation, then that means that the current reported status reflects the most recent desired state of the resource.
	ObservedGeneration *int64 `json:"observedGeneration,omitempty"`

	// A unique specifier for the AIPlatformRAGFile resource in GCP.
	ExternalRef *string `json:"externalRef,omitempty"`

	// ObservedState is the state of the resource as most recently observed in GCP.
	ObservedState *AIPlatformRAGFileObservedState `json:"observedState,omitempty"`
}

// AIPlatformRAGFileObservedState is the state of the AIPlatformRAGFile resource as most recently observed in GCP.
// +kcc:observedstate:proto=google.cloud.aiplatform.v1.RagFile
type AIPlatformRAGFileObservedState struct {
	// Output only. Google Cloud Storage location of the RagFile.
	//  It does not support wildcards in the Cloud Storage uri for now.
	// +kcc:proto:field=google.cloud.aiplatform.v1.RagFile.gcs_source
	GCSSource *GCSSourceObservedState `json:"gcsSource,omitempty"`

	// Output only. Google Drive location. Supports importing individual files
	//  as well as Google Drive folders.
	// +kcc:proto:field=google.cloud.aiplatform.v1.RagFile.google_drive_source
	GoogleDriveSource *GoogleDriveSourceObservedState `json:"googleDriveSource,omitempty"`

	// Output only. The RagFile is encapsulated and uploaded in the
	//  UploadRagFile request.
	// +kcc:proto:field=google.cloud.aiplatform.v1.RagFile.direct_upload_source
	DirectUploadSource *DirectUploadSource `json:"directUploadSource,omitempty"`

	// The RagFile is imported from a SharePoint source.
	// +kcc:proto:field=google.cloud.aiplatform.v1.RagFile.share_point_sources
	SharePointSources *SharePointSourcesObservedState `json:"sharePointSources,omitempty"`

	// Output only. Timestamp when this RagFile was created.
	// +kcc:proto:field=google.cloud.aiplatform.v1.RagFile.create_time
	CreateTime *string `json:"createTime,omitempty"`

	// Output only. Timestamp when this RagFile was last updated.
	// +kcc:proto:field=google.cloud.aiplatform.v1.RagFile.update_time
	UpdateTime *string `json:"updateTime,omitempty"`

	// Output only. State of the RagFile.
	// +kcc:proto:field=google.cloud.aiplatform.v1.RagFile.file_status
	FileStatus *FileStatusObservedState `json:"fileStatus,omitempty"`
}

// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// +kubebuilder:resource:categories=gcp,shortName=gcpaiplatformragfile;gcpaiplatformragfiles
// +kubebuilder:subresource:status
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/managed-by-kcc=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/system=true"
// +kubebuilder:printcolumn:name="Age",JSONPath=".metadata.creationTimestamp",type="date"
// +kubebuilder:printcolumn:name="Ready",JSONPath=".status.conditions[?(@.type=='Ready')].status",type="string",description="When 'True', the most recent reconcile of the resource succeeded"
// +kubebuilder:printcolumn:name="Status",JSONPath=".status.conditions[?(@.type=='Ready')].reason",type="string",description="The reason for the value in 'Ready'"
// +kubebuilder:printcolumn:name="Status Age",JSONPath=".status.conditions[?(@.type=='Ready')].lastTransitionTime",type="date",description="The last transition time for the value in 'Status'"

// AIPlatformRAGFile is the Schema for the AIPlatformRAGFile API
// +k8s:openapi-gen=true
type AIPlatformRAGFile struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +required
	Spec   AIPlatformRAGFileSpec   `json:"spec,omitempty"`
	Status AIPlatformRAGFileStatus `json:"status,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// AIPlatformRAGFileList contains a list of AIPlatformRAGFile
type AIPlatformRAGFileList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []AIPlatformRAGFile `json:"items"`
}

func init() {
	SchemeBuilder.Register(&AIPlatformRAGFile{}, &AIPlatformRAGFileList{})
}
