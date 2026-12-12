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

// API sources for DialogflowCXGenerativeSetting, recorded by generate-types:
// +kcc:source:proto=https://github.com/googleapis/googleapis/blob/1765b559c42386788ff0c6412491277b4791107a/google/cloud/dialogflow/cx/v3/generative_settings.proto
// +kcc:source:service-docs=https://cloud.google.com/dialogflow/
// +kcc:source:resource-docs=https://cloud.google.com/dialogflow/cx/docs/reference/rest/v3/projects.locations.agents/getGenerativeSettings

package v1alpha1

import (
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var DialogflowCXGenerativeSettingGVK = GroupVersion.WithKind("DialogflowCXGenerativeSetting")

// DialogflowCXGenerativeSettingSpec defines the desired state of DialogflowCXGenerativeSetting
// +kcc:spec:proto=google.cloud.dialogflow.cx.v3.GenerativeSettings
// +kcc:required-from-proto
type DialogflowCXGenerativeSettingSpec struct {
	// The DialogflowCXAgent that this resource belongs to.
	// +required
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="parentRef is immutable"
	ParentRef *DialogflowCXAgentRef `json:"parentRef"`

	// Settings for Generative Fallback.
	// +kcc:proto:field=google.cloud.dialogflow.cx.v3.GenerativeSettings.fallback_settings
	FallbackSettings *GenerativeSettings_FallbackSettings `json:"fallbackSettings,omitempty"`

	// Settings for Generative Safety.
	// +kcc:proto:field=google.cloud.dialogflow.cx.v3.GenerativeSettings.generative_safety_settings
	GenerativeSafetySettings *SafetySettings `json:"generativeSafetySettings,omitempty"`

	// Settings for knowledge connector.
	// +kcc:proto:field=google.cloud.dialogflow.cx.v3.GenerativeSettings.knowledge_connector_settings
	KnowledgeConnectorSettings *GenerativeSettings_KnowledgeConnectorSettings `json:"knowledgeConnectorSettings,omitempty"`

	// Language for this settings.
	// +kcc:proto:field=google.cloud.dialogflow.cx.v3.GenerativeSettings.language_code
	LanguageCode *string `json:"languageCode,omitempty"`
}

// +kcc:proto=google.cloud.dialogflow.cx.v3.SafetySettings
type SafetySettings struct {
	// Banned phrases for generated text.
	// +kcc:proto:field=google.cloud.dialogflow.cx.v3.SafetySettings.banned_phrases
	BannedPhrases []SafetySettings_Phrase `json:"bannedPhrases,omitempty"`
}

// +kcc:proto=google.cloud.dialogflow.cx.v3.SafetySettings.Phrase
type SafetySettings_Phrase struct {
	// Required. Text input which can be used for prompt or banned phrases.
	// +kcc:proto:field=google.cloud.dialogflow.cx.v3.SafetySettings.Phrase.text
	// +required
	Text *string `json:"text,omitempty"`

	// Required. Language code of the phrase.
	// +kcc:proto:field=google.cloud.dialogflow.cx.v3.SafetySettings.Phrase.language_code
	// +required
	LanguageCode *string `json:"languageCode,omitempty"`
}

// DialogflowCXGenerativeSettingStatus defines the config connector machine state of DialogflowCXGenerativeSetting
type DialogflowCXGenerativeSettingStatus struct {
	/* Conditions represent the latest available observations of the
	   object's current state. */
	Conditions []v1alpha1.Condition `json:"conditions,omitempty"`

	// ObservedGeneration is the generation of the resource that was most recently observed by the Config Connector controller. If this is equal to metadata.generation, then that means that the current reported status reflects the most recent desired state of the resource.
	ObservedGeneration *int64 `json:"observedGeneration,omitempty"`

	// A unique specifier for the DialogflowCXGenerativeSetting resource in GCP.
	ExternalRef *string `json:"externalRef,omitempty"`

	// ObservedState is the state of the resource as most recently observed in GCP.
	// ObservedState *DialogflowCXGenerativeSettingObservedState `json:"observedState,omitempty"`
}

// DialogflowCXGenerativeSettingObservedState is the state of the DialogflowCXGenerativeSetting resource as most recently observed in GCP.
// +kcc:observedstate:proto=google.cloud.dialogflow.cx.v3.GenerativeSettings
// type DialogflowCXGenerativeSettingObservedState struct {
// }

// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// +kubebuilder:resource:categories=gcp,shortName=gcpdialogflowcxgenerativesetting;gcpdialogflowcxgenerativesettings
// +kubebuilder:subresource:status
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/managed-by-kcc=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/system=true"
// +kubebuilder:printcolumn:name="Age",JSONPath=".metadata.creationTimestamp",type="date"
// +kubebuilder:printcolumn:name="Ready",JSONPath=".status.conditions[?(@.type=='Ready')].status",type="string",description="When 'True', the most recent reconcile of the resource succeeded"
// +kubebuilder:printcolumn:name="Status",JSONPath=".status.conditions[?(@.type=='Ready')].reason",type="string",description="The reason for the value in 'Ready'"
// +kubebuilder:printcolumn:name="Status Age",JSONPath=".status.conditions[?(@.type=='Ready')].lastTransitionTime",type="date",description="The last transition time for the value in 'Status'"

// DialogflowCXGenerativeSetting is the Schema for the DialogflowCXGenerativeSetting API
// +k8s:openapi-gen=true
type DialogflowCXGenerativeSetting struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +required
	Spec   DialogflowCXGenerativeSettingSpec   `json:"spec,omitempty"`
	Status DialogflowCXGenerativeSettingStatus `json:"status,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// DialogflowCXGenerativeSettingList contains a list of DialogflowCXGenerativeSetting
type DialogflowCXGenerativeSettingList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []DialogflowCXGenerativeSetting `json:"items"`
}

func init() {
	SchemeBuilder.Register(&DialogflowCXGenerativeSetting{}, &DialogflowCXGenerativeSettingList{})
}
