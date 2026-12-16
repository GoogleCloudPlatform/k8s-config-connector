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

// API sources for DialogflowCXEnvironment, recorded by generate-types:
// +kcc:source:proto=https://github.com/googleapis/googleapis/blob/e7513c828b8db536fa12fc5493d541f323aedf90/google/cloud/dialogflow/cx/v3/environment.proto
// +kcc:source:service-docs=https://cloud.google.com/dialogflow/
// +kcc:source:resource-docs=https://docs.cloud.google.com/dialogflow/cx/docs/reference/rest/v3/projects.locations.agents.environments

package v1alpha1

import (
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var DialogflowCXEnvironmentGVK = GroupVersion.WithKind("DialogflowCXEnvironment")

// DialogflowCXEnvironmentSpec defines the desired state of DialogflowCXEnvironment
// +kcc:spec:proto=google.cloud.dialogflow.cx.v3.Environment
// +kcc:required-from-proto
type DialogflowCXEnvironmentSpec struct {
	// The DialogflowCXAgent that this resource belongs to.
	// +required
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="parentRef is immutable"
	ParentRef *DialogflowCXAgentRef `json:"parentRef"`

	// The DialogflowCXEnvironment name. The server-generated name of the resource. Used for acquisition only. Leave unset to create a new resource.
	ResourceID *string `json:"resourceID,omitempty"`
	// Required. The human-readable name of the environment (unique in an agent).
	//  Limit of 64 characters.
	// +kcc:proto:field=google.cloud.dialogflow.cx.v3.Environment.display_name
	// +required
	DisplayName *string `json:"displayName,omitempty"`

	// The human-readable description of the environment. The maximum length is
	//  500 characters. If exceeded, the request is rejected.
	// +kcc:proto:field=google.cloud.dialogflow.cx.v3.Environment.description
	Description *string `json:"description,omitempty"`

	// A list of configurations for flow versions. You should include version
	//  configs for all flows that are reachable from [`Start
	//  Flow`][Agent.start_flow] in the agent. Otherwise, an error will be
	//  returned.
	// +kcc:proto:field=google.cloud.dialogflow.cx.v3.Environment.version_configs
	VersionConfigs []Environment_VersionConfig `json:"versionConfigs,omitempty"`

	// The test cases config for continuous tests of this environment.
	// +kcc:proto:field=google.cloud.dialogflow.cx.v3.Environment.test_cases_config
	TestCasesConfig *Environment_TestCasesConfig `json:"testCasesConfig,omitempty"`

	// The webhook configuration for this environment.
	// +kcc:proto:field=google.cloud.dialogflow.cx.v3.Environment.webhook_config
	WebhookConfig *Environment_WebhookConfig `json:"webhookConfig,omitempty"`
}

// DialogflowCXEnvironmentStatus defines the config connector machine state of DialogflowCXEnvironment
type DialogflowCXEnvironmentStatus struct {
	/* Conditions represent the latest available observations of the
	   object's current state. */
	Conditions []v1alpha1.Condition `json:"conditions,omitempty"`

	// ObservedGeneration is the generation of the resource that was most recently observed by the Config Connector controller. If this is equal to metadata.generation, then that means that the current reported status reflects the most recent desired state of the resource.
	ObservedGeneration *int64 `json:"observedGeneration,omitempty"`

	// A unique specifier for the DialogflowCXEnvironment resource in GCP.
	ExternalRef *string `json:"externalRef,omitempty"`

	// ObservedState is the state of the resource as most recently observed in GCP.
	ObservedState *DialogflowCXEnvironmentObservedState `json:"observedState,omitempty"`
}

// DialogflowCXEnvironmentObservedState is the state of the DialogflowCXEnvironment resource as most recently observed in GCP.
// +kcc:observedstate:proto=google.cloud.dialogflow.cx.v3.Environment
type DialogflowCXEnvironmentObservedState struct {
	// Output only. Update time of this environment.
	// +kcc:proto:field=google.cloud.dialogflow.cx.v3.Environment.update_time
	UpdateTime *string `json:"updateTime,omitempty"`
}

// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// +kubebuilder:resource:categories=gcp,shortName=gcpdialogflowcxenvironment;gcpdialogflowcxenvironments
// +kubebuilder:subresource:status
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/managed-by-kcc=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/system=true"
// +kubebuilder:printcolumn:name="Age",JSONPath=".metadata.creationTimestamp",type="date"
// +kubebuilder:printcolumn:name="Ready",JSONPath=".status.conditions[?(@.type=='Ready')].status",type="string",description="When 'True', the most recent reconcile of the resource succeeded"
// +kubebuilder:printcolumn:name="Status",JSONPath=".status.conditions[?(@.type=='Ready')].reason",type="string",description="The reason for the value in 'Ready'"
// +kubebuilder:printcolumn:name="Status Age",JSONPath=".status.conditions[?(@.type=='Ready')].lastTransitionTime",type="date",description="The last transition time for the value in 'Status'"

// DialogflowCXEnvironment is the Schema for the DialogflowCXEnvironment API
// +k8s:openapi-gen=true
type DialogflowCXEnvironment struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +required
	Spec   DialogflowCXEnvironmentSpec   `json:"spec,omitempty"`
	Status DialogflowCXEnvironmentStatus `json:"status,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// DialogflowCXEnvironmentList contains a list of DialogflowCXEnvironment
type DialogflowCXEnvironmentList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []DialogflowCXEnvironment `json:"items"`
}

func init() {
	SchemeBuilder.Register(&DialogflowCXEnvironment{}, &DialogflowCXEnvironmentList{})
}
