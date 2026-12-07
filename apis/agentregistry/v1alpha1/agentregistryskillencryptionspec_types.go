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

// API sources for AgentRegistrySkillEncryptionSpec, recorded by generate-types:
// +kcc:source:proto=https://github.com/googleapis/googleapis/blob/25fb8ea2d4bfa8fd41e24b28029e34a4adc35db0/google/cloud/agentregistry/v1/skill_encryption_spec.proto
// +kcc:source:service-docs=https://docs.cloud.google.com/agent-registry/overview
// +kcc:guess=source-link reason=verify-resource-docs-link
// +kcc:source:resource-docs=https://docs.cloud.google.com/agent-registry/overview/docs/reference/rest/v1/projects.locations.skillEncryptionSpec

package v1alpha1

import (
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var AgentRegistrySkillEncryptionSpecGVK = GroupVersion.WithKind("AgentRegistrySkillEncryptionSpec")

// AgentRegistrySkillEncryptionSpecSpec defines the desired state of AgentRegistrySkillEncryptionSpec
// +kcc:spec:proto=google.cloud.agentregistry.v1.SkillEncryptionSpec
// +kcc:required-from-proto
type AgentRegistrySkillEncryptionSpecSpec struct {
	// The project that this resource belongs to.
	ProjectRef *refsv1beta1.ProjectRef `json:"projectRef"`

	// The location of this resource.
	Location *string `json:"location"`

	// The AgentRegistrySkillEncryptionSpec name. If not given, the metadata.name will be used.
	ResourceID *string `json:"resourceID,omitempty"`
	// Required. The Cloud KMS CryptoKey resource name used to protect Skill
	//  payloads in this project and location.
	//  This field can be set or updated only when no Skills exist in the target
	//  project and location. Once any Skill exists in the location, updating this
	//  field is rejected with `FAILED_PRECONDITION`.
	//  Format:
	//  `projects/{project}/locations/{location}/keyRings/{keyRing}/cryptoKeys/{cryptoKey}`
	// +kcc:proto:field=google.cloud.agentregistry.v1.SkillEncryptionSpec.crypto_key_name
	// +required
	CryptoKeyName *string `json:"cryptoKeyName,omitempty"`
}

// AgentRegistrySkillEncryptionSpecStatus defines the config connector machine state of AgentRegistrySkillEncryptionSpec
type AgentRegistrySkillEncryptionSpecStatus struct {
	/* Conditions represent the latest available observations of the
	   object's current state. */
	Conditions []v1alpha1.Condition `json:"conditions,omitempty"`

	// ObservedGeneration is the generation of the resource that was most recently observed by the Config Connector controller. If this is equal to metadata.generation, then that means that the current reported status reflects the most recent desired state of the resource.
	ObservedGeneration *int64 `json:"observedGeneration,omitempty"`

	// A unique specifier for the AgentRegistrySkillEncryptionSpec resource in GCP.
	ExternalRef *string `json:"externalRef,omitempty"`

	// ObservedState is the state of the resource as most recently observed in GCP.
	ObservedState *AgentRegistrySkillEncryptionSpecObservedState `json:"observedState,omitempty"`
}

// AgentRegistrySkillEncryptionSpecObservedState is the state of the AgentRegistrySkillEncryptionSpec resource as most recently observed in GCP.
// +kcc:observedstate:proto=google.cloud.agentregistry.v1.SkillEncryptionSpec
type AgentRegistrySkillEncryptionSpecObservedState struct {
	// Output only. Creation timestamp.
	// +kcc:proto:field=google.cloud.agentregistry.v1.SkillEncryptionSpec.create_time
	CreateTime *string `json:"createTime,omitempty"`

	// Output only. Most recent update timestamp.
	// +kcc:proto:field=google.cloud.agentregistry.v1.SkillEncryptionSpec.update_time
	UpdateTime *string `json:"updateTime,omitempty"`
}

// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// +kubebuilder:resource:categories=gcp,shortName=gcpagentregistryskillencryptionspec;gcpagentregistryskillencryptionspecs
// +kubebuilder:subresource:status
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/managed-by-kcc=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/system=true"
// +kubebuilder:printcolumn:name="Age",JSONPath=".metadata.creationTimestamp",type="date"
// +kubebuilder:printcolumn:name="Ready",JSONPath=".status.conditions[?(@.type=='Ready')].status",type="string",description="When 'True', the most recent reconcile of the resource succeeded"
// +kubebuilder:printcolumn:name="Status",JSONPath=".status.conditions[?(@.type=='Ready')].reason",type="string",description="The reason for the value in 'Ready'"
// +kubebuilder:printcolumn:name="Status Age",JSONPath=".status.conditions[?(@.type=='Ready')].lastTransitionTime",type="date",description="The last transition time for the value in 'Status'"

// AgentRegistrySkillEncryptionSpec is the Schema for the AgentRegistrySkillEncryptionSpec API
// +k8s:openapi-gen=true
type AgentRegistrySkillEncryptionSpec struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +required
	Spec   AgentRegistrySkillEncryptionSpecSpec   `json:"spec,omitempty"`
	Status AgentRegistrySkillEncryptionSpecStatus `json:"status,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// AgentRegistrySkillEncryptionSpecList contains a list of AgentRegistrySkillEncryptionSpec
type AgentRegistrySkillEncryptionSpecList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []AgentRegistrySkillEncryptionSpec `json:"items"`
}

func init() {
	SchemeBuilder.Register(&AgentRegistrySkillEncryptionSpec{}, &AgentRegistrySkillEncryptionSpecList{})
}
