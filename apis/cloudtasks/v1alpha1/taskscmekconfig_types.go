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

// API sources for TasksCMEKConfig, recorded by generate-types:
// +kcc:source:proto=https://github.com/googleapis/googleapis/blob/1765b559c42386788ff0c6412491277b4791107a/google/cloud/tasks/v2/cmek_config.proto
// +kcc:source:service-docs=https://cloud.google.com/tasks/
// +kcc:guess=source-link reason=verify-resource-docs-link
// +kcc:source:resource-docs=https://docs.cloud.google.com/tasks/docs/reference/rest/v2/projects.locations.cmekConfig

package v1alpha1

import (
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var TasksCMEKConfigGVK = GroupVersion.WithKind("TasksCMEKConfig")

// TasksCMEKConfigSpec defines the desired state of TasksCMEKConfig
// +kcc:spec:proto=google.cloud.tasks.v2.CmekConfig
// +kcc:required-from-proto
type TasksCMEKConfigSpec struct {
	// The project that this resource belongs to.
	ProjectRef *refsv1beta1.ProjectRef `json:"projectRef"`

	// The location of this resource.
	Location *string `json:"location"`

	// The TasksCMEKConfig name. If not given, the metadata.name will be used.
	ResourceID *string `json:"resourceID,omitempty"`
	// Resource name of the Cloud KMS key, of the form
	//  `projects/PROJECT_ID/locations/LOCATION_ID/keyRings/KEY_RING_ID/cryptoKeys/KEY_ID`,
	//  that will be used to encrypt the Queues & Tasks in the region. Setting
	//  this as blank will turn off CMEK encryption.
	// +kcc:proto:field=google.cloud.tasks.v2.CmekConfig.kms_key
	KMSKey *string `json:"kmsKey,omitempty"`
}

// TasksCMEKConfigStatus defines the config connector machine state of TasksCMEKConfig
type TasksCMEKConfigStatus struct {
	/* Conditions represent the latest available observations of the
	   object's current state. */
	Conditions []v1alpha1.Condition `json:"conditions,omitempty"`

	// ObservedGeneration is the generation of the resource that was most recently observed by the Config Connector controller. If this is equal to metadata.generation, then that means that the current reported status reflects the most recent desired state of the resource.
	ObservedGeneration *int64 `json:"observedGeneration,omitempty"`

	// A unique specifier for the TasksCMEKConfig resource in GCP.
	ExternalRef *string `json:"externalRef,omitempty"`

	// ObservedState is the state of the resource as most recently observed in GCP.
	// ObservedState *TasksCMEKConfigObservedState `json:"observedState,omitempty"`
}

// TasksCMEKConfigObservedState is the state of the TasksCMEKConfig resource as most recently observed in GCP.
// +kcc:observedstate:proto=google.cloud.tasks.v2.CmekConfig
// type TasksCMEKConfigObservedState struct {
// }

// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// +kubebuilder:resource:categories=gcp,shortName=gcptaskscmekconfig;gcptaskscmekconfigs
// +kubebuilder:subresource:status
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/managed-by-kcc=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/system=true"
// +kubebuilder:printcolumn:name="Age",JSONPath=".metadata.creationTimestamp",type="date"
// +kubebuilder:printcolumn:name="Ready",JSONPath=".status.conditions[?(@.type=='Ready')].status",type="string",description="When 'True', the most recent reconcile of the resource succeeded"
// +kubebuilder:printcolumn:name="Status",JSONPath=".status.conditions[?(@.type=='Ready')].reason",type="string",description="The reason for the value in 'Ready'"
// +kubebuilder:printcolumn:name="Status Age",JSONPath=".status.conditions[?(@.type=='Ready')].lastTransitionTime",type="date",description="The last transition time for the value in 'Status'"

// TasksCMEKConfig is the Schema for the TasksCMEKConfig API
// +k8s:openapi-gen=true
type TasksCMEKConfig struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +required
	Spec   TasksCMEKConfigSpec   `json:"spec,omitempty"`
	Status TasksCMEKConfigStatus `json:"status,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// TasksCMEKConfigList contains a list of TasksCMEKConfig
type TasksCMEKConfigList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []TasksCMEKConfig `json:"items"`
}

func init() {
	SchemeBuilder.Register(&TasksCMEKConfig{}, &TasksCMEKConfigList{})
}
