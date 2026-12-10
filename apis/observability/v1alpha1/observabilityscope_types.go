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

// API sources for ObservabilityScope, recorded by generate-types:
// +kcc:source:proto=https://github.com/googleapis/googleapis/blob/9f84face29bd2b2333f1927a24512b9ff2d195bc/google/cloud/observability/v1/observability.proto
// +kcc:source:service-docs=https://cloud.google.com/stackdriver/docs/
// +kcc:source:resource-docs=https://docs.cloud.google.com/stackdriver/docs/reference/observability/api/rest/v1/projects.locations.scopes

package v1alpha1

import (
	parent "github.com/GoogleCloudPlatform/k8s-config-connector/apis/common/parent"
	loggingv1alpha1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/logging/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var ObservabilityScopeGVK = GroupVersion.WithKind("ObservabilityScope")

// ObservabilityScopeSpec defines the desired state of ObservabilityScope
// +kcc:spec:proto=google.cloud.observability.v1.Scope
// +kcc:required-from-proto
type ObservabilityScopeSpec struct {
	*parent.ProjectAndLocationRef `json:",inline"`

	// The ObservabilityScope name. If not given, the metadata.name will be used.
	ResourceID *string `json:"resourceID,omitempty"`

	// Required. The LogScope this ObservabilityScope links to.
	// +kcc:proto:field=google.cloud.observability.v1.Scope.log_scope
	// +required
	LogScopeRef *loggingv1alpha1.LoggingLogScopeRef `json:"logScopeRef,omitempty"`

	// Required. The TraceScope this ObservabilityScope links to.
	// +kcc:proto:field=google.cloud.observability.v1.Scope.trace_scope
	// +required
	TraceScopeRef *ObservabilityTraceScopeRef `json:"traceScopeRef,omitempty"`
}

// ObservabilityScopeStatus defines the config connector machine state of ObservabilityScope
type ObservabilityScopeStatus struct {
	/* Conditions represent the latest available observations of the
	   object's current state. */
	Conditions []v1alpha1.Condition `json:"conditions,omitempty"`

	// ObservedGeneration is the generation of the resource that was most recently observed by the Config Connector controller. If this is equal to metadata.generation, then that means that the current reported status reflects the most recent desired state of the resource.
	ObservedGeneration *int64 `json:"observedGeneration,omitempty"`

	// A unique specifier for the ObservabilityScope resource in GCP.
	ExternalRef *string `json:"externalRef,omitempty"`

	// ObservedState is the state of the resource as most recently observed in GCP.
	ObservedState *ObservabilityScopeObservedState `json:"observedState,omitempty"`
}

// ObservabilityScopeObservedState is the state of the ObservabilityScope resource as most recently observed in GCP.
// +kcc:observedstate:proto=google.cloud.observability.v1.Scope
type ObservabilityScopeObservedState struct {
	// Output only. Update timestamp.
	//  Note: The Update timestamp for the default scope is initially unset.
	// +kcc:proto:field=google.cloud.observability.v1.Scope.update_time
	UpdateTime *string `json:"updateTime,omitempty"`
}

// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// +kubebuilder:resource:categories=gcp,shortName=gcpobservabilityscope;gcpobservabilityscopes
// +kubebuilder:subresource:status
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/managed-by-kcc=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/system=true"
// +kubebuilder:printcolumn:name="Age",JSONPath=".metadata.creationTimestamp",type="date"
// +kubebuilder:printcolumn:name="Ready",JSONPath=".status.conditions[?(@.type=='Ready')].status",type="string",description="When 'True', the most recent reconcile of the resource succeeded"
// +kubebuilder:printcolumn:name="Status",JSONPath=".status.conditions[?(@.type=='Ready')].reason",type="string",description="The reason for the value in 'Ready'"
// +kubebuilder:printcolumn:name="Status Age",JSONPath=".status.conditions[?(@.type=='Ready')].lastTransitionTime",type="date",description="The last transition time for the value in 'Status'"

// ObservabilityScope is the Schema for the ObservabilityScope API
// +k8s:openapi-gen=true
type ObservabilityScope struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +required
	Spec   ObservabilityScopeSpec   `json:"spec,omitempty"`
	Status ObservabilityScopeStatus `json:"status,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// ObservabilityScopeList contains a list of ObservabilityScope
type ObservabilityScopeList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []ObservabilityScope `json:"items"`
}

func init() {
	SchemeBuilder.Register(&ObservabilityScope{}, &ObservabilityScopeList{})
}
