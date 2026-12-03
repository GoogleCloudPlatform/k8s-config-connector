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

// API sources for DLPJob, recorded by generate-types:
// +kcc:source:proto=https://github.com/GoogleCloudPlatform/k8s-config-connector/blob/master/mockgcp/apis/google/privacy/dlp/v2/dlp.proto
// +kcc:source:service-docs=https://cloud.google.com/sensitive-data-protection/docs/
// +kcc:source:resource-docs=https://docs.cloud.google.com/sensitive-data-protection/docs/reference/rest/v2/projects.dlpJobs

package v1alpha1

import (
	parent "github.com/GoogleCloudPlatform/k8s-config-connector/apis/common/parent"
	pubsubv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/pubsub/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var DLPJobGVK = GroupVersion.WithKind("DLPJob")

// DLPJobSpec defines the desired state of DLPJob
// +kcc:spec:proto=google.privacy.dlp.v2.DlpJob
// +kcc:required-from-proto
type DLPJobSpec struct {
	*parent.ProjectAndLocationRef `json:",inline"`

	// The DLPJob name. The server-generated name of the resource. Used for acquisition only. Leave unset to create a new resource.
	ResourceID *string `json:"resourceID,omitempty"`
	// The type of job.
	// +kcc:proto:field=google.privacy.dlp.v2.DlpJob.type
	Type *string `json:"type,omitempty"`

	// Results from analyzing risk of a data source.
	// +kcc:proto:field=google.privacy.dlp.v2.DlpJob.risk_details
	RiskDetails *AnalyzeDataSourceRiskDetails `json:"riskDetails,omitempty"`

	// Results from inspecting a data source.
	// +kcc:proto:field=google.privacy.dlp.v2.DlpJob.inspect_details
	InspectDetails *InspectDataSourceDetails `json:"inspectDetails,omitempty"`

	// Time when the job was last modified by the system.
	// +kcc:proto:field=google.privacy.dlp.v2.DlpJob.last_modified
	LastModified *string `json:"lastModified,omitempty"`

	// If created by a job trigger, the resource name of the trigger that
	//  instantiated the job.
	// +kcc:proto:field=google.privacy.dlp.v2.DlpJob.job_trigger_name
	JobTriggerName *string `json:"jobTriggerName,omitempty"`

	// A stream of errors encountered running the job.
	// +kcc:proto:field=google.privacy.dlp.v2.DlpJob.errors
	Errors []Error `json:"errors,omitempty"`

	// Events that should occur after the job has completed.
	// +kcc:proto:field=google.privacy.dlp.v2.DlpJob.action_details
	ActionDetails []ActionDetails `json:"actionDetails,omitempty"`
}

// DLPJobStatus defines the config connector machine state of DLPJob
type DLPJobStatus struct {
	/* Conditions represent the latest available observations of the
	   object's current state. */
	Conditions []v1alpha1.Condition `json:"conditions,omitempty"`

	// ObservedGeneration is the generation of the resource that was most recently observed by the Config Connector controller. If this is equal to metadata.generation, then that means that the current reported status reflects the most recent desired state of the resource.
	ObservedGeneration *int64 `json:"observedGeneration,omitempty"`

	// A unique specifier for the DLPJob resource in GCP.
	ExternalRef *string `json:"externalRef,omitempty"`

	// ObservedState is the state of the resource as most recently observed in GCP.
	ObservedState *DLPJobObservedState `json:"observedState,omitempty"`
}

// DLPJobObservedState is the state of the DLPJob resource as most recently observed in GCP.
// +kcc:observedstate:proto=google.privacy.dlp.v2.DlpJob
type DLPJobObservedState struct {
	// State of a job.
	// +kcc:proto:field=google.privacy.dlp.v2.DlpJob.state
	State *string `json:"state,omitempty"`

	// Results from inspecting a data source.
	// +kcc:proto:field=google.privacy.dlp.v2.DlpJob.inspect_details
	InspectDetails *InspectDataSourceDetailsObservedState `json:"inspectDetails,omitempty"`

	// Time when the job was created.
	// +kcc:proto:field=google.privacy.dlp.v2.DlpJob.create_time
	CreateTime *string `json:"createTime,omitempty"`

	// Time when the job started.
	// +kcc:proto:field=google.privacy.dlp.v2.DlpJob.start_time
	StartTime *string `json:"startTime,omitempty"`

	// Time when the job finished.
	// +kcc:proto:field=google.privacy.dlp.v2.DlpJob.end_time
	EndTime *string `json:"endTime,omitempty"`

	// Events that should occur after the job has completed.
	// +kcc:proto:field=google.privacy.dlp.v2.DlpJob.action_details
	ActionDetails []ActionDetailsObservedState `json:"actionDetails,omitempty"`
}

// +kcc:proto=google.privacy.dlp.v2.Action.PublishToPubSub
type Action_PublishToPubSub struct {
	// Cloud Pub/Sub topic to send notifications to. The topic must have given
	//  publishing access rights to the DLP API service account executing
	//  the long running DlpJob sending the notifications.
	//  Format is projects/{project}/topics/{topic}.
	// +kcc:proto:field=google.privacy.dlp.v2.Action.PublishToPubSub.topic
	TopicRef *pubsubv1beta1.PubSubTopicRef `json:"topicRef,omitempty"`
}

// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// +kubebuilder:resource:categories=gcp,shortName=gcpdlpjob;gcpdlpjobs
// +kubebuilder:subresource:status
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/managed-by-kcc=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/system=true"
// +kubebuilder:printcolumn:name="Age",JSONPath=".metadata.creationTimestamp",type="date"
// +kubebuilder:printcolumn:name="Ready",JSONPath=".status.conditions[?(@.type=='Ready')].status",type="string",description="When 'True', the most recent reconcile of the resource succeeded"
// +kubebuilder:printcolumn:name="Status",JSONPath=".status.conditions[?(@.type=='Ready')].reason",type="string",description="The reason for the value in 'Ready'"
// +kubebuilder:printcolumn:name="Status Age",JSONPath=".status.conditions[?(@.type=='Ready')].lastTransitionTime",type="date",description="The last transition time for the value in 'Status'"

// DLPJob is the Schema for the DLPJob API
// +k8s:openapi-gen=true
type DLPJob struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +required
	Spec   DLPJobSpec   `json:"spec,omitempty"`
	Status DLPJobStatus `json:"status,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// DLPJobList contains a list of DLPJob
type DLPJobList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []DLPJob `json:"items"`
}

func init() {
	SchemeBuilder.Register(&DLPJob{}, &DLPJobList{})
}
