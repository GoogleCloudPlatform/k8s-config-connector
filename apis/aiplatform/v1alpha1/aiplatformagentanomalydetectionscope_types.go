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

// API sources for AIPlatformAgentAnomalyDetectionScope, recorded by generate-types:
// +kcc:source:proto=https://github.com/googleapis/googleapis/blob/0e66c1130c431fd5a28e8d2e7f2dee012b1e76b6/google/cloud/aiplatform/v1/agent_anomaly_detection_service.proto
// +kcc:source:service-docs=https://cloud.google.com/vertex-ai/
// +kcc:guess=source-link reason=verify-resource-docs-link
// +kcc:source:resource-docs=https://docs.cloud.google.com/vertex-ai/docs/reference/rest/v1/projects.locations.agentAnomalyDetectionScopes

package v1alpha1

import (
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// AIPlatformAgentAnomalyDetectionScopeSpec defines the desired state of AIPlatformAgentAnomalyDetectionScope
// +kcc:spec:proto=google.cloud.aiplatform.v1.AgentAnomalyDetectionScope
// +kcc:required-from-proto
type AIPlatformAgentAnomalyDetectionScopeSpec struct {
	// The project that this resource belongs to.
	ProjectRef *refsv1beta1.ProjectRef `json:"projectRef"`

	// The location of this resource.
	Location *string `json:"location"`

	// The AIPlatformAgentAnomalyDetectionScope name. If not given, the metadata.name will be used.
	ResourceID *string `json:"resourceID,omitempty"`
	// Optional. User-provided display name of the AgentAnomalyDetectionScope.
	// +kcc:proto:field=google.cloud.aiplatform.v1.AgentAnomalyDetectionScope.display_name
	DisplayName *string `json:"displayName,omitempty"`

	// Required. Customer-owned Cloud Logging bucket resource names attached to
	//  this scope. Specify exactly one bucket, in the same project as this scope.
	//  Format: `projects/{project}/locations/{location}/buckets/{bucket}`.
	// +kcc:proto:field=google.cloud.aiplatform.v1.AgentAnomalyDetectionScope.log_buckets
	// +required
	LogBuckets []string `json:"logBuckets,omitempty"`

	// Required. Customer-owned Cloud Observability datasets attached to this
	//  scope. Each value is the resource name of a dataset in an Observability
	//  bucket, such as the `Spans` dataset in the `_Trace` bucket. Specify
	//  exactly one dataset, in the same project as this scope.
	//  Format:
	//  `projects/{project}/locations/{location}/buckets/{bucket}/datasets/{dataset}`.
	// +kcc:proto:field=google.cloud.aiplatform.v1.AgentAnomalyDetectionScope.observability_buckets
	// +required
	ObservabilityBuckets []string `json:"observabilityBuckets,omitempty"`

	// Optional. When `true`, newly discovered agents that share log and
	//  observability buckets with this scope are automatically enrolled as
	//  `ACTIVE` MonitoredAgents, up to the project's monitored agent quota. When
	//  `false`, newly discovered agents are added as `DISABLED` MonitoredAgents,
	//  and you must enable them explicitly through MonitoredAgent operations.
	// +kcc:proto:field=google.cloud.aiplatform.v1.AgentAnomalyDetectionScope.auto_enroll
	AutoEnroll *bool `json:"autoEnroll,omitempty"`

	// Optional. Immutable. Specifies the customer-managed encryption key spec for
	//  a Scope. If set, this Scope and all sub-resources will be secured by this
	//  key.
	//
	//  The key is immutable after the Scope is created and must be a multi-region
	//  (`us` or `eu`) key in the same region as the Scope.
	// +kcc:proto:field=google.cloud.aiplatform.v1.AgentAnomalyDetectionScope.encryption_spec
	EncryptionSpec *EncryptionSpec `json:"encryptionSpec,omitempty"`
}

// AIPlatformAgentAnomalyDetectionScopeStatus defines the config connector machine state of AIPlatformAgentAnomalyDetectionScope
type AIPlatformAgentAnomalyDetectionScopeStatus struct {
	/* Conditions represent the latest available observations of the
	   object's current state. */
	Conditions []v1alpha1.Condition `json:"conditions,omitempty"`

	// ObservedGeneration is the generation of the resource that was most recently observed by the Config Connector controller. If this is equal to metadata.generation, then that means that the current reported status reflects the most recent desired state of the resource.
	ObservedGeneration *int64 `json:"observedGeneration,omitempty"`

	// A unique specifier for the AIPlatformAgentAnomalyDetectionScope resource in GCP.
	ExternalRef *string `json:"externalRef,omitempty"`

	// ObservedState is the state of the resource as most recently observed in GCP.
	ObservedState *AIPlatformAgentAnomalyDetectionScopeObservedState `json:"observedState,omitempty"`
}

// AIPlatformAgentAnomalyDetectionScopeObservedState is the state of the AIPlatformAgentAnomalyDetectionScope resource as most recently observed in GCP.
// +kcc:observedstate:proto=google.cloud.aiplatform.v1.AgentAnomalyDetectionScope
type AIPlatformAgentAnomalyDetectionScopeObservedState struct {
	// Output only. The lifecycle state of the scope.
	// +kcc:proto:field=google.cloud.aiplatform.v1.AgentAnomalyDetectionScope.state
	State *string `json:"state,omitempty"`
}

// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// +kubebuilder:resource:categories=gcp,shortName=gcpaiplatformagentanomalydetectionscope;gcpaiplatformagentanomalydetectionscopes
// +kubebuilder:subresource:status
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/managed-by-kcc=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/system=true"
// +kubebuilder:printcolumn:name="Age",JSONPath=".metadata.creationTimestamp",type="date"
// +kubebuilder:printcolumn:name="Ready",JSONPath=".status.conditions[?(@.type=='Ready')].status",type="string",description="When 'True', the most recent reconcile of the resource succeeded"
// +kubebuilder:printcolumn:name="Status",JSONPath=".status.conditions[?(@.type=='Ready')].reason",type="string",description="The reason for the value in 'Ready'"
// +kubebuilder:printcolumn:name="Status Age",JSONPath=".status.conditions[?(@.type=='Ready')].lastTransitionTime",type="date",description="The last transition time for the value in 'Status'"

// AIPlatformAgentAnomalyDetectionScope is the Schema for the AIPlatformAgentAnomalyDetectionScope API
// +k8s:openapi-gen=true
type AIPlatformAgentAnomalyDetectionScope struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +required
	Spec   AIPlatformAgentAnomalyDetectionScopeSpec   `json:"spec,omitempty"`
	Status AIPlatformAgentAnomalyDetectionScopeStatus `json:"status,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// AIPlatformAgentAnomalyDetectionScopeList contains a list of AIPlatformAgentAnomalyDetectionScope
type AIPlatformAgentAnomalyDetectionScopeList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []AIPlatformAgentAnomalyDetectionScope `json:"items"`
}

func init() {
	SchemeBuilder.Register(&AIPlatformAgentAnomalyDetectionScope{}, &AIPlatformAgentAnomalyDetectionScopeList{})
}
