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
// +kcc:guess=source-link reason=verify-resource-docs-link
// +kcc:source:resource-docs=https://docs.cloud.google.com/contact-center/insights/docs/reference/rest/v1/projects.locations.settings

package v1alpha1

import (
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var CCInsightsSettingGVK = GroupVersion.WithKind("CCInsightsSetting")

// CCInsightsSettingSpec defines the desired state of CCInsightsSetting
// +kcc:spec:proto=google.cloud.contactcenterinsights.v1.Settings
// +kcc:required-from-proto
type CCInsightsSettingSpec struct {
	// The project that this resource belongs to.
	ProjectRef *refsv1beta1.ProjectRef `json:"projectRef"`

	// The location of this resource.
	Location *string `json:"location"`

	// The CCInsightsSetting name. If not given, the metadata.name will be used.
	ResourceID *string `json:"resourceID,omitempty"`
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
