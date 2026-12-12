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

// API sources for DialogflowCXPlaybook, recorded by generate-types:
// +kcc:source:proto=https://github.com/googleapis/googleapis/blob/e7513c828b8db536fa12fc5493d541f323aedf90/google/cloud/dialogflow/cx/v3/playbook.proto
// +kcc:source:service-docs=https://cloud.google.com/dialogflow/
// +kcc:source:resource-docs=https://docs.cloud.google.com/dialogflow/cx/docs/reference/rest/v3/projects.locations.agents.playbooks

package v1alpha1

import (
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// +kcc:proto=google.cloud.dialogflow.cx.v3.ToolCall
type ToolCall struct {
	// Required. The [tool][google.cloud.dialogflow.cx.v3.Tool] associated with
	//  this call. Format:
	//  `projects/<ProjectID>/locations/<LocationID>/agents/<AgentID>/tools/<ToolID>`.
	// +kcc:proto:field=google.cloud.dialogflow.cx.v3.ToolCall.tool
	// +required
	Tool *string `json:"tool,omitempty"`

	// Required. The name of the tool's action associated with this call.
	// +kcc:proto:field=google.cloud.dialogflow.cx.v3.ToolCall.action
	// +required
	Action *string `json:"action,omitempty"`

	// Optional. The action's input parameters.
	// +kcc:proto:field=google.cloud.dialogflow.cx.v3.ToolCall.input_parameters
	InputParameters apiextensionsv1.JSON `json:"inputParameters,omitempty"`
}

var DialogflowCXPlaybookGVK = GroupVersion.WithKind("DialogflowCXPlaybook")

// DialogflowCXPlaybookSpec defines the desired state of DialogflowCXPlaybook
// +kcc:spec:proto=google.cloud.dialogflow.cx.v3.Playbook
// +kcc:required-from-proto
type DialogflowCXPlaybookSpec struct {
	// The DialogflowCXAgent this DialogflowCXPlaybook is created under.
	// +required
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="parentRef is immutable"
	ParentRef *DialogflowCXAgentRef `json:"parentRef"`

	// The DialogflowCXPlaybook name. The server-generated name of the resource. Used for acquisition only. Leave unset to create a new resource.
	ResourceID *string `json:"resourceID,omitempty"`
	// Required. The human-readable name of the playbook, unique within an agent.
	// +kcc:proto:field=google.cloud.dialogflow.cx.v3.Playbook.display_name
	// +required
	DisplayName *string `json:"displayName,omitempty"`

	// Required. High level description of the goal the playbook intend to
	//  accomplish. A goal should be concise since it's visible to other playbooks
	//  that may reference this playbook.
	// +kcc:proto:field=google.cloud.dialogflow.cx.v3.Playbook.goal
	// +required
	Goal *string `json:"goal,omitempty"`

	// Optional. Defined structured input parameters for this playbook.
	// +kcc:proto:field=google.cloud.dialogflow.cx.v3.Playbook.input_parameter_definitions
	InputParameterDefinitions []ParameterDefinition `json:"inputParameterDefinitions,omitempty"`

	// Optional. Defined structured output parameters for this playbook.
	// +kcc:proto:field=google.cloud.dialogflow.cx.v3.Playbook.output_parameter_definitions
	OutputParameterDefinitions []ParameterDefinition `json:"outputParameterDefinitions,omitempty"`

	// Instruction to accomplish target goal.
	// +kcc:proto:field=google.cloud.dialogflow.cx.v3.Playbook.instruction
	Instruction *Playbook_Instruction `json:"instruction,omitempty"`

	// Optional. The resource name of tools referenced by the current playbook in
	//  the instructions. If not provided explicitly, they are will
	//  be implied using the tool being referenced in goal and steps.
	// +kcc:proto:field=google.cloud.dialogflow.cx.v3.Playbook.referenced_tools
	ReferencedTools []string `json:"referencedTools,omitempty"`

	// Optional. The playbook's scoped code block, which may implement handlers
	//  and actions.
	// +kcc:proto:field=google.cloud.dialogflow.cx.v3.Playbook.code_block
	CodeBlock *CodeBlock `json:"codeBlock,omitempty"`

	// Optional. Llm model settings for the playbook.
	// +kcc:proto:field=google.cloud.dialogflow.cx.v3.Playbook.llm_model_settings
	LlmModelSettings *LlmModelSettings `json:"llmModelSettings,omitempty"`

	// Optional. A list of registered handlers to execuate based on the specified
	//  triggers.
	// +kcc:proto:field=google.cloud.dialogflow.cx.v3.Playbook.handlers
	Handlers []Handler `json:"handlers,omitempty"`

	// Optional. Type of the playbook.
	// +kcc:proto:field=google.cloud.dialogflow.cx.v3.Playbook.playbook_type
	PlaybookType *string `json:"playbookType,omitempty"`
}

// DialogflowCXPlaybookStatus defines the config connector machine state of DialogflowCXPlaybook
type DialogflowCXPlaybookStatus struct {
	/* Conditions represent the latest available observations of the
	   object's current state. */
	Conditions []v1alpha1.Condition `json:"conditions,omitempty"`

	// ObservedGeneration is the generation of the resource that was most recently observed by the Config Connector controller. If this is equal to metadata.generation, then that means that the current reported status reflects the most recent desired state of the resource.
	ObservedGeneration *int64 `json:"observedGeneration,omitempty"`

	// A unique specifier for the DialogflowCXPlaybook resource in GCP.
	ExternalRef *string `json:"externalRef,omitempty"`

	// ObservedState is the state of the resource as most recently observed in GCP.
	ObservedState *DialogflowCXPlaybookObservedState `json:"observedState,omitempty"`
}

// DialogflowCXPlaybookObservedState is the state of the DialogflowCXPlaybook resource as most recently observed in GCP.
// +kcc:observedstate:proto=google.cloud.dialogflow.cx.v3.Playbook
type DialogflowCXPlaybookObservedState struct {
	// Output only. Estimated number of tokes current playbook takes when sent to
	//  the LLM.
	// +kcc:proto:field=google.cloud.dialogflow.cx.v3.Playbook.token_count
	TokenCount *int64 `json:"tokenCount,omitempty"`

	// Output only. The timestamp of initial playbook creation.
	// +kcc:proto:field=google.cloud.dialogflow.cx.v3.Playbook.create_time
	CreateTime *string `json:"createTime,omitempty"`

	// Output only. Last time the playbook version was updated.
	// +kcc:proto:field=google.cloud.dialogflow.cx.v3.Playbook.update_time
	UpdateTime *string `json:"updateTime,omitempty"`

	// Output only. The resource name of other playbooks referenced by the current
	//  playbook in the instructions.
	// +kcc:proto:field=google.cloud.dialogflow.cx.v3.Playbook.referenced_playbooks
	ReferencedPlaybooks []string `json:"referencedPlaybooks,omitempty"`

	// Output only. The resource name of flows referenced by the current playbook
	//  in the instructions.
	// +kcc:proto:field=google.cloud.dialogflow.cx.v3.Playbook.referenced_flows
	ReferencedFlows []string `json:"referencedFlows,omitempty"`

	// Optional. Output only. Names of inline actions scoped to this playbook.
	//  These actions are in addition to those belonging to referenced tools, child
	//  playbooks, and flows, e.g. actions that are defined in the playbook's code
	//  block.
	// +kcc:proto:field=google.cloud.dialogflow.cx.v3.Playbook.inline_actions
	InlineActions []string `json:"inlineActions,omitempty"`

	// Optional. A list of registered handlers to execuate based on the specified
	//  triggers.
	// +kcc:proto:field=google.cloud.dialogflow.cx.v3.Playbook.handlers
	Handlers []HandlerObservedState `json:"handlers,omitempty"`
}

// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// +kubebuilder:resource:categories=gcp,shortName=gcpdialogflowcxplaybook;gcpdialogflowcxplaybooks
// +kubebuilder:subresource:status
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/managed-by-kcc=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/system=true"
// +kubebuilder:printcolumn:name="Age",JSONPath=".metadata.creationTimestamp",type="date"
// +kubebuilder:printcolumn:name="Ready",JSONPath=".status.conditions[?(@.type=='Ready')].status",type="string",description="When 'True', the most recent reconcile of the resource succeeded"
// +kubebuilder:printcolumn:name="Status",JSONPath=".status.conditions[?(@.type=='Ready')].reason",type="string",description="The reason for the value in 'Ready'"
// +kubebuilder:printcolumn:name="Status Age",JSONPath=".status.conditions[?(@.type=='Ready')].lastTransitionTime",type="date",description="The last transition time for the value in 'Status'"

// DialogflowCXPlaybook is the Schema for the DialogflowCXPlaybook API
// +k8s:openapi-gen=true
type DialogflowCXPlaybook struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +required
	Spec   DialogflowCXPlaybookSpec   `json:"spec,omitempty"`
	Status DialogflowCXPlaybookStatus `json:"status,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// DialogflowCXPlaybookList contains a list of DialogflowCXPlaybook
type DialogflowCXPlaybookList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []DialogflowCXPlaybook `json:"items"`
}

func init() {
	SchemeBuilder.Register(&DialogflowCXPlaybook{}, &DialogflowCXPlaybookList{})
}
