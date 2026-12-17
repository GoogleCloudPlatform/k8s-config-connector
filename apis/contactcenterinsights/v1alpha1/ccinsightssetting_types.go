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

// API sources for CCInsightsSetting, recorded by generate-types:
// +kcc:source:proto=https://github.com/googleapis/googleapis/blob/1765b559c42386788ff0c6412491277b4791107a/google/cloud/contactcenterinsights/v1/resources.proto
// +kcc:source:service-docs=https://cloud.google.com/contact-center/insights/docs
// +kcc:source:resource-docs=https://docs.cloud.google.com/gemini-enterprise-cx/insights/reference/rest/v1/projects.locations/getSettings

package v1alpha1

import (
	parent "github.com/GoogleCloudPlatform/k8s-config-connector/apis/common/parent"
	dialogflowv1alpha1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/dialogflow/v1alpha1"
	dlpv1alpha1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/dlp/v1alpha1"
	speechv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/speech/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var CCInsightsSettingGVK = GroupVersion.WithKind("CCInsightsSetting")

// CCInsightsSettingSpec defines the desired state of CCInsightsSetting
// +kcc:spec:proto=google.cloud.contactcenterinsights.v1.Settings
// +kcc:required-from-proto
type CCInsightsSettingSpec struct {
	*parent.ProjectAndLocationRef `json:",inline"`

	// A language code to be applied to each transcript segment unless the segment
	//  already specifies a language code. Language code defaults to "en-US" if it
	//  is neither specified on the segment nor here.
	// +kcc:proto:field=google.cloud.contactcenterinsights.v1.Settings.language_code
	LanguageCode *string `json:"languageCode,omitempty"`

	// The default TTL for newly-created conversations. If a conversation has a
	//  specified expiration, that value will be used instead. Changing this
	//  value will not change the expiration of existing conversations.
	//  Conversations with no expire time persist until they are deleted.
	// +kcc:proto:field=google.cloud.contactcenterinsights.v1.Settings.conversation_ttl
	ConversationTTL *string `json:"conversationTTL,omitempty"`

	// A map that maps a notification trigger to a Pub/Sub topic. Each time a
	//  specified trigger occurs, Insights will notify the corresponding Pub/Sub
	//  topic.
	//
	//  Keys are notification triggers. Supported keys are:
	//
	//  * "all-triggers": Notify each time any of the supported triggers occurs.
	//  * "create-analysis": Notify each time an analysis is created.
	//  * "create-conversation": Notify each time a conversation is created.
	//  * "export-insights-data": Notify each time an export is complete.
	//  * "ingest-conversations": Notify each time an IngestConversations LRO is
	//  complete.
	//  * "update-conversation": Notify each time a conversation is updated via
	//  UpdateConversation.
	//  * "upload-conversation": Notify when an UploadConversation LRO is complete.
	//
	//  Values are Pub/Sub topics. The format of each Pub/Sub topic is:
	//  projects/{project}/topics/{topic}
	// +kcc:proto:field=google.cloud.contactcenterinsights.v1.Settings.pubsub_notification_settings
	PubsubNotificationSettings map[string]string `json:"pubsubNotificationSettings,omitempty"`

	// Default analysis settings.
	// +kcc:proto:field=google.cloud.contactcenterinsights.v1.Settings.analysis_config
	AnalysisConfig *Settings_AnalysisConfig `json:"analysisConfig,omitempty"`

	// Default DLP redaction resources to be applied while ingesting
	//  conversations. This applies to conversations ingested from the
	//  `UploadConversation` and `IngestConversations` endpoints, including
	//  conversations coming from CCAI Platform.
	// +kcc:proto:field=google.cloud.contactcenterinsights.v1.Settings.redaction_config
	RedactionConfig *RedactionConfig `json:"redactionConfig,omitempty"`

	// Optional. Default Speech-to-Text resources to use while ingesting audio
	//  files. Optional, CCAI Insights will create a default if not provided. This
	//  applies to conversations ingested from the `UploadConversation` and
	//  `IngestConversations` endpoints, including conversations coming from CCAI
	//  Platform.
	// +kcc:proto:field=google.cloud.contactcenterinsights.v1.Settings.speech_config
	SpeechConfig *SpeechConfig `json:"speechConfig,omitempty"`
}

// +kcc:proto=google.cloud.contactcenterinsights.v1.Settings.AnalysisConfig
type Settings_AnalysisConfig struct {
	// Percentage of conversations created using Dialogflow runtime integration
	//  to analyze automatically, between [0, 100].
	// +kcc:proto:field=google.cloud.contactcenterinsights.v1.Settings.AnalysisConfig.runtime_integration_analysis_percentage
	RuntimeIntegrationAnalysisPercentage *float64 `json:"runtimeIntegrationAnalysisPercentage,omitempty"`

	// Percentage of conversations created using the UploadConversation endpoint
	//  to analyze automatically, between [0, 100].
	// +kcc:proto:field=google.cloud.contactcenterinsights.v1.Settings.AnalysisConfig.upload_conversation_analysis_percentage
	UploadConversationAnalysisPercentage *float64 `json:"uploadConversationAnalysisPercentage,omitempty"`

	// To select the annotators to run and the phrase matchers to use
	//  (if any). If not specified, all annotators will be run.
	// +kcc:proto:field=google.cloud.contactcenterinsights.v1.Settings.AnalysisConfig.annotator_selector
	AnnotatorSelector *CCInsightsSetting_AnnotatorSelector `json:"annotatorSelector,omitempty"`
}

// +kcc:proto=google.cloud.contactcenterinsights.v1.AnnotatorSelector
type CCInsightsSetting_AnnotatorSelector struct {
	// Whether to run the interruption annotator.
	// +kcc:proto:field=google.cloud.contactcenterinsights.v1.AnnotatorSelector.run_interruption_annotator
	RunInterruptionAnnotator *bool `json:"runInterruptionAnnotator,omitempty"`

	// Whether to run the silence annotator.
	// +kcc:proto:field=google.cloud.contactcenterinsights.v1.AnnotatorSelector.run_silence_annotator
	RunSilenceAnnotator *bool `json:"runSilenceAnnotator,omitempty"`

	// Whether to run the active phrase matcher annotator(s).
	// +kcc:proto:field=google.cloud.contactcenterinsights.v1.AnnotatorSelector.run_phrase_matcher_annotator
	RunPhraseMatcherAnnotator *bool `json:"runPhraseMatcherAnnotator,omitempty"`

	// The list of phrase matchers to run. If not provided, all active phrase
	//  matchers will be used. If inactive phrase matchers are provided, they will
	//  not be used. Phrase matchers will be run only if
	//  run_phrase_matcher_annotator is set to true.
	// +kcc:proto:field=google.cloud.contactcenterinsights.v1.AnnotatorSelector.phrase_matchers
	PhraseMatcherRefs []CCInsightsPhraseMatcherRef `json:"phraseMatcherRefs,omitempty"`

	// Whether to run the sentiment annotator.
	// +kcc:proto:field=google.cloud.contactcenterinsights.v1.AnnotatorSelector.run_sentiment_annotator
	RunSentimentAnnotator *bool `json:"runSentimentAnnotator,omitempty"`

	// Whether to run the entity annotator.
	// +kcc:proto:field=google.cloud.contactcenterinsights.v1.AnnotatorSelector.run_entity_annotator
	RunEntityAnnotator *bool `json:"runEntityAnnotator,omitempty"`

	// Whether to run the intent annotator.
	// +kcc:proto:field=google.cloud.contactcenterinsights.v1.AnnotatorSelector.run_intent_annotator
	RunIntentAnnotator *bool `json:"runIntentAnnotator,omitempty"`

	// Whether to run the issue model annotator. A model should have already been
	//  deployed for this to take effect.
	// +kcc:proto:field=google.cloud.contactcenterinsights.v1.AnnotatorSelector.run_issue_model_annotator
	RunIssueModelAnnotator *bool `json:"runIssueModelAnnotator,omitempty"`

	// The issue model to run. If not provided, the most recently deployed topic
	//  model will be used. The provided issue model will only be used for
	//  inference if the issue model is deployed and if run_issue_model_annotator
	//  is set to true. If more than one issue model is provided, only the first
	//  provided issue model will be used for inference.
	// +kcc:proto:field=google.cloud.contactcenterinsights.v1.AnnotatorSelector.issue_models
	IssueModelRefs []CCInsightsIssueModelRef `json:"issueModelRefs,omitempty"`

	// Whether to run the summarization annotator.
	// +kcc:proto:field=google.cloud.contactcenterinsights.v1.AnnotatorSelector.run_summarization_annotator
	RunSummarizationAnnotator *bool `json:"runSummarizationAnnotator,omitempty"`

	// Configuration for the summarization annotator.
	// +kcc:proto:field=google.cloud.contactcenterinsights.v1.AnnotatorSelector.summarization_config
	SummarizationConfig *CCInsightsSetting_AnnotatorSelector_SummarizationConfig `json:"summarizationConfig,omitempty"`

	// Whether to run the QA annotator.
	// +kcc:proto:field=google.cloud.contactcenterinsights.v1.AnnotatorSelector.run_qa_annotator
	RunQaAnnotator *bool `json:"runQaAnnotator,omitempty"`

	// Configuration for the QA annotator.
	// +kcc:proto:field=google.cloud.contactcenterinsights.v1.AnnotatorSelector.qa_config
	QaConfig *CCInsightsSetting_AnnotatorSelector_QaConfig `json:"qaConfig,omitempty"`
}

// +kcc:proto=google.cloud.contactcenterinsights.v1.AnnotatorSelector.SummarizationConfig
type CCInsightsSetting_AnnotatorSelector_SummarizationConfig struct {
	// Resource of the Dialogflow conversation profile.
	// +kcc:proto:field=google.cloud.contactcenterinsights.v1.AnnotatorSelector.SummarizationConfig.conversation_profile
	ConversationProfileRef *dialogflowv1alpha1.DialogflowConversationProfileRef `json:"conversationProfileRef,omitempty"`

	// Default summarization model to be used.
	// +kcc:proto:field=google.cloud.contactcenterinsights.v1.AnnotatorSelector.SummarizationConfig.summarization_model
	SummarizationModel *string `json:"summarizationModel,omitempty"`
}

// +kcc:proto=google.cloud.contactcenterinsights.v1.AnnotatorSelector.QaConfig
type CCInsightsSetting_AnnotatorSelector_QaConfig struct {
	// A manual list of scorecards to score.
	// +kcc:proto:field=google.cloud.contactcenterinsights.v1.AnnotatorSelector.QaConfig.scorecard_list
	ScorecardList *CCInsightsSetting_AnnotatorSelector_QaConfig_ScorecardList `json:"scorecardList,omitempty"`
}

// +kcc:proto=google.cloud.contactcenterinsights.v1.AnnotatorSelector.QaConfig.ScorecardList
type CCInsightsSetting_AnnotatorSelector_QaConfig_ScorecardList struct {
	// List of QaScorecardRevisions.
	// +kcc:proto:field=google.cloud.contactcenterinsights.v1.AnnotatorSelector.QaConfig.ScorecardList.qa_scorecard_revisions
	QaScorecardRevisionRefs []CCInsightsQAScorecardRevisionRef `json:"qaScorecardRevisionRefs,omitempty"`
}

// +kcc:proto=google.cloud.contactcenterinsights.v1.RedactionConfig
type RedactionConfig struct {
	// The fully-qualified DLP deidentify template resource name.
	// Format:
	// `projects/{project}/deidentifyTemplates/{template}`
	// +kcc:proto:field=google.cloud.contactcenterinsights.v1.RedactionConfig.deidentify_template
	DeidentifyTemplateRef *dlpv1alpha1.DLPDeidentifyTemplateRef `json:"deidentifyTemplateRef,omitempty"`

	// The fully-qualified DLP inspect template resource name.
	// Format:
	// `projects/{project}/locations/{location}/inspectTemplates/{template}`
	// +kcc:proto:field=google.cloud.contactcenterinsights.v1.RedactionConfig.inspect_template
	InspectTemplateRef *dlpv1alpha1.DLPInspectTemplateRef `json:"inspectTemplateRef,omitempty"`
}

// +kcc:proto=google.cloud.contactcenterinsights.v1.SpeechConfig
type SpeechConfig struct {
	// The Speech Recognizer resource.
	// Format:
	// `projects/{project_id}/locations/{location}/recognizer/{recognizer}`
	// +kcc:proto:field=google.cloud.contactcenterinsights.v1.SpeechConfig.speech_recognizer
	SpeechRecognizerRef *speechv1beta1.RecognizerRef `json:"speechRecognizerRef,omitempty"`
}

// CCInsightsSettingStatus defines the config connector machine state of CCInsightsSetting
type CCInsightsSettingStatus struct {
	/* Conditions represent the latest available observations of the
	   object's current state. */
	Conditions []v1alpha1.Condition `json:"conditions,omitempty"`

	// ObservedGeneration is the generation of the resource that was most recently observed by the Config Connector controller. If this is equal to metadata.generation, then that means that the current reported status reflects the most recent desired state of the resource.
	ObservedGeneration *int64 `json:"observedGeneration,omitempty"`

	// A unique specifier for the CCInsightsSetting resource in GCP.
	ExternalRef *string `json:"externalRef,omitempty"`

	// ObservedState is the state of the resource as most recently observed in GCP.
	ObservedState *CCInsightsSettingObservedState `json:"observedState,omitempty"`
}

// CCInsightsSettingObservedState is the state of the CCInsightsSetting resource as most recently observed in GCP.
// +kcc:observedstate:proto=google.cloud.contactcenterinsights.v1.Settings
type CCInsightsSettingObservedState struct {
	// Output only. The time at which the settings was created.
	// +kcc:proto:field=google.cloud.contactcenterinsights.v1.Settings.create_time
	CreateTime *string `json:"createTime,omitempty"`

	// Output only. The time at which the settings were last updated.
	// +kcc:proto:field=google.cloud.contactcenterinsights.v1.Settings.update_time
	UpdateTime *string `json:"updateTime,omitempty"`
}

// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// +kubebuilder:resource:categories=gcp,shortName=gcpccinsightssetting;gcpccinsightssettings
// +kubebuilder:subresource:status
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/managed-by-kcc=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/system=true"
// +kubebuilder:printcolumn:name="Age",JSONPath=".metadata.creationTimestamp",type="date"
// +kubebuilder:printcolumn:name="Ready",JSONPath=".status.conditions[?(@.type=='Ready')].status",type="string",description="When 'True', the most recent reconcile of the resource succeeded"
// +kubebuilder:printcolumn:name="Status",JSONPath=".status.conditions[?(@.type=='Ready')].reason",type="string",description="The reason for the value in 'Ready'"
// +kubebuilder:printcolumn:name="Status Age",JSONPath=".status.conditions[?(@.type=='Ready')].lastTransitionTime",type="date",description="The last transition time for the value in 'Status'"

// CCInsightsSetting is the Schema for the CCInsightsSetting API
// +k8s:openapi-gen=true
type CCInsightsSetting struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +required
	Spec   CCInsightsSettingSpec   `json:"spec,omitempty"`
	Status CCInsightsSettingStatus `json:"status,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// CCInsightsSettingList contains a list of CCInsightsSetting
type CCInsightsSettingList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []CCInsightsSetting `json:"items"`
}

func init() {
	SchemeBuilder.Register(&CCInsightsSetting{}, &CCInsightsSettingList{})
}
