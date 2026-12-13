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

// API sources for ManagedKafkaConsumerGroup, recorded by generate-types:
// +kcc:source:proto=https://github.com/googleapis/googleapis/blob/1765b559c42386788ff0c6412491277b4791107a/google/cloud/managedkafka/v1/resources.proto
// +kcc:source:service-docs=https://cloud.google.com/managed-service-for-apache-kafka/docs
// +kcc:source:resource-docs=https://docs.cloud.google.com/managed-service-for-apache-kafka/docs/reference/rest/v1/projects.locations.clusters.consumerGroups

package v1alpha1

import (
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var ManagedKafkaConsumerGroupGVK = GroupVersion.WithKind("ManagedKafkaConsumerGroup")

// ManagedKafkaConsumerGroupSpec defines the desired state of ManagedKafkaConsumerGroup
// +kcc:spec:proto=google.cloud.managedkafka.v1.ConsumerGroup
// +kcc:required-from-proto
type ManagedKafkaConsumerGroupSpec struct {
	// The project that this resource belongs to.
	ProjectRef *refsv1beta1.ProjectRef `json:"projectRef"`

	// The location of this resource.
	Location *string `json:"location"`

	// A reference to the projects/{project}/locations/{location}/clusters/{cluster} this resource belongs to.
	// +kcc:guess
	// ClusterRef *ClusterRef `json:"clusterRef,omitempty"`

	// The ManagedKafkaConsumerGroup name. If not given, the metadata.name will be used.
	ResourceID *string `json:"resourceID,omitempty"`
	// Optional. Metadata for this consumer group for all topics it has metadata
	//  for. The key of the map is a topic name, structured like:
	//  projects/{project}/locations/{location}/clusters/{cluster}/topics/{topic}
	// +kcc:proto:field=google.cloud.managedkafka.v1.ConsumerGroup.topics
	Topics map[string]ConsumerTopicMetadata `json:"topics,omitempty"`
}

// ManagedKafkaConsumerGroupStatus defines the config connector machine state of ManagedKafkaConsumerGroup
type ManagedKafkaConsumerGroupStatus struct {
	/* Conditions represent the latest available observations of the
	   object's current state. */
	Conditions []v1alpha1.Condition `json:"conditions,omitempty"`

	// ObservedGeneration is the generation of the resource that was most recently observed by the Config Connector controller. If this is equal to metadata.generation, then that means that the current reported status reflects the most recent desired state of the resource.
	ObservedGeneration *int64 `json:"observedGeneration,omitempty"`

	// A unique specifier for the ManagedKafkaConsumerGroup resource in GCP.
	ExternalRef *string `json:"externalRef,omitempty"`

	// ObservedState is the state of the resource as most recently observed in GCP.
	// ObservedState *ManagedKafkaConsumerGroupObservedState `json:"observedState,omitempty"`
}

// ManagedKafkaConsumerGroupObservedState is the state of the ManagedKafkaConsumerGroup resource as most recently observed in GCP.
// +kcc:observedstate:proto=google.cloud.managedkafka.v1.ConsumerGroup
// type ManagedKafkaConsumerGroupObservedState struct {
// }

// +kcc:proto=google.cloud.managedkafka.v1.ConsumerTopicMetadata
type ConsumerTopicMetadata struct {
	// Optional. Metadata for this consumer group and topic for all partitions it
	//  has metadata for. The key of the map is a partition ID.
	// +kcc:proto:field=google.cloud.managedkafka.v1.ConsumerTopicMetadata.partitions
	Partitions map[string]ConsumerPartitionMetadata `json:"partitions,omitempty"`
}

// +kcc:proto=google.cloud.managedkafka.v1.ConsumerPartitionMetadata
type ConsumerPartitionMetadata struct {
	// Required. The current offset for this partition, or 0 if no offset has been
	//  committed.
	// +kcc:proto:field=google.cloud.managedkafka.v1.ConsumerPartitionMetadata.offset
	Offset *int64 `json:"offset,omitempty"`

	// Optional. The associated metadata for this partition, or empty if it does
	//  not exist.
	// +kcc:proto:field=google.cloud.managedkafka.v1.ConsumerPartitionMetadata.metadata
	Metadata *string `json:"metadata,omitempty"`
}

// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// +kubebuilder:resource:categories=gcp,shortName=gcpmanagedkafkaconsumergroup;gcpmanagedkafkaconsumergroups
// +kubebuilder:subresource:status
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/managed-by-kcc=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/system=true"
// +kubebuilder:printcolumn:name="Age",JSONPath=".metadata.creationTimestamp",type="date"
// +kubebuilder:printcolumn:name="Ready",JSONPath=".status.conditions[?(@.type=='Ready')].status",type="string",description="When 'True', the most recent reconcile of the resource succeeded"
// +kubebuilder:printcolumn:name="Status",JSONPath=".status.conditions[?(@.type=='Ready')].reason",type="string",description="The reason for the value in 'Ready'"
// +kubebuilder:printcolumn:name="Status Age",JSONPath=".status.conditions[?(@.type=='Ready')].lastTransitionTime",type="date",description="The last transition time for the value in 'Status'"

// ManagedKafkaConsumerGroup is the Schema for the ManagedKafkaConsumerGroup API
// +k8s:openapi-gen=true
type ManagedKafkaConsumerGroup struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +required
	Spec   ManagedKafkaConsumerGroupSpec   `json:"spec,omitempty"`
	Status ManagedKafkaConsumerGroupStatus `json:"status,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// ManagedKafkaConsumerGroupList contains a list of ManagedKafkaConsumerGroup
type ManagedKafkaConsumerGroupList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []ManagedKafkaConsumerGroup `json:"items"`
}

func init() {
	SchemeBuilder.Register(&ManagedKafkaConsumerGroup{}, &ManagedKafkaConsumerGroupList{})
}
