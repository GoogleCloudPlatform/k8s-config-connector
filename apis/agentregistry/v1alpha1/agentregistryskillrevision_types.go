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

// API sources for AgentRegistrySkillRevision, recorded by generate-types:
// +kcc:source:proto=https://github.com/googleapis/googleapis/blob/25fb8ea2d4bfa8fd41e24b28029e34a4adc35db0/google/cloud/agentregistry/v1/skill.proto
// +kcc:source:service-docs=https://cloud.google.com/gemini-enterprise-agent-platform/govern/agent-registry

package v1alpha1

import (
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// AgentRegistrySkillRevisionSpec defines the desired state of AgentRegistrySkillRevision
// +kcc:spec:proto=google.cloud.agentregistry.v1.SkillRevision
// +kcc:required-from-proto
type AgentRegistrySkillRevisionSpec struct {
	// The AgentRegistrySkill this AgentRegistrySkillRevision is created under.
	// +required
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="parentRef is immutable"
	ParentRef *AgentRegistrySkillRef `json:"parentRef"`

	// The AgentRegistrySkillRevision name. If not given, the metadata.name will be used.
	ResourceID *string `json:"resourceID,omitempty"`
	// Optional. Immutable. Cloud Storage object generation URI.
	// +kcc:proto:field=google.cloud.agentregistry.v1.SkillRevision.gcs_source
	GCSSource *GCSSource `json:"gcsSource,omitempty"`

	// Optional. Immutable. Direct write-only raw archive upload source.
	// +kcc:proto:field=google.cloud.agentregistry.v1.SkillRevision.archive_upload_source
	ArchiveUploadSource *ArchiveUploadSource `json:"archiveUploadSource,omitempty"`
}

// AgentRegistrySkillRevisionStatus defines the config connector machine state of AgentRegistrySkillRevision
type AgentRegistrySkillRevisionStatus struct {
	/* Conditions represent the latest available observations of the
	   object's current state. */
	Conditions []v1alpha1.Condition `json:"conditions,omitempty"`

	// ObservedGeneration is the generation of the resource that was most recently observed by the Config Connector controller. If this is equal to metadata.generation, then that means that the current reported status reflects the most recent desired state of the resource.
	ObservedGeneration *int64 `json:"observedGeneration,omitempty"`

	// A unique specifier for the AgentRegistrySkillRevision resource in GCP.
	ExternalRef *string `json:"externalRef,omitempty"`

	// ObservedState is the state of the resource as most recently observed in GCP.
	ObservedState *AgentRegistrySkillRevisionObservedState `json:"observedState,omitempty"`
}

// AgentRegistrySkillRevisionObservedState is the state of the AgentRegistrySkillRevision resource as most recently observed in GCP.
// +kcc:observedstate:proto=google.cloud.agentregistry.v1.SkillRevision
type AgentRegistrySkillRevisionObservedState struct {
	// Output only. The system-managed lifecycle state of this revision.
	// +kcc:proto:field=google.cloud.agentregistry.v1.SkillRevision.state
	State *string `json:"state,omitempty"`

	// Output only. Cryptographic SHA-256 integrity and deduplication digest of
	//  the payload zip.
	// +kcc:proto:field=google.cloud.agentregistry.v1.SkillRevision.sha256_hash
	Sha256Hash *string `json:"sha256Hash,omitempty"`

	// Output only. Extracted YAML frontmatter configuration snapshot.
	// +kcc:proto:field=google.cloud.agentregistry.v1.SkillRevision.frontmatter
	Frontmatter *FrontmatterObservedState `json:"frontmatter,omitempty"`

	// Output only. Revision creation timestamp.
	// +kcc:proto:field=google.cloud.agentregistry.v1.SkillRevision.create_time
	CreateTime *string `json:"createTime,omitempty"`

	// Output only. Size of the compiled zip payload in bytes (assists client
	//  download progress).
	// +kcc:proto:field=google.cloud.agentregistry.v1.SkillRevision.size_bytes
	SizeBytes *int64 `json:"sizeBytes,omitempty"`

	// Output only. Universally unique identifier (UUID4) for the skill revision.
	// +kcc:proto:field=google.cloud.agentregistry.v1.SkillRevision.uid
	Uid *string `json:"uid,omitempty"`

	// Output only. Scan result of the skill revision.
	// +kcc:proto:field=google.cloud.agentregistry.v1.SkillRevision.scan_result
	ScanResult *SkillRevision_ScanResultObservedState `json:"scanResult,omitempty"`
}

// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// +kubebuilder:resource:categories=gcp,shortName=gcpagentregistryskillrevision;gcpagentregistryskillrevisions
// +kubebuilder:subresource:status
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/managed-by-kcc=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/system=true"
// +kubebuilder:printcolumn:name="Age",JSONPath=".metadata.creationTimestamp",type="date"
// +kubebuilder:printcolumn:name="Ready",JSONPath=".status.conditions[?(@.type=='Ready')].status",type="string",description="When 'True', the most recent reconcile of the resource succeeded"
// +kubebuilder:printcolumn:name="Status",JSONPath=".status.conditions[?(@.type=='Ready')].reason",type="string",description="The reason for the value in 'Ready'"
// +kubebuilder:printcolumn:name="Status Age",JSONPath=".status.conditions[?(@.type=='Ready')].lastTransitionTime",type="date",description="The last transition time for the value in 'Status'"

// AgentRegistrySkillRevision is the Schema for the AgentRegistrySkillRevision API
// +k8s:openapi-gen=true
type AgentRegistrySkillRevision struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +required
	Spec   AgentRegistrySkillRevisionSpec   `json:"spec,omitempty"`
	Status AgentRegistrySkillRevisionStatus `json:"status,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// AgentRegistrySkillRevisionList contains a list of AgentRegistrySkillRevision
type AgentRegistrySkillRevisionList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []AgentRegistrySkillRevision `json:"items"`
}

func init() {
	SchemeBuilder.Register(&AgentRegistrySkillRevision{}, &AgentRegistrySkillRevisionList{})
}
