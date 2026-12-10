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

// API sources for LiveStreamPool, recorded by generate-types:
// +kcc:source:proto=https://github.com/googleapis/googleapis/blob/1765b559c42386788ff0c6412491277b4791107a/google/cloud/video/livestream/v1/resources.proto
// +kcc:source:service-docs=https://cloud.google.com/livestream/docs/reference/rest
// +kcc:source:resource-docs=https://cloud.google.com/livestream/docs/reference/rest/v1/projects.locations.pools

package v1alpha1

import (
	parent "github.com/GoogleCloudPlatform/k8s-config-connector/apis/common/parent"
	computerefs "github.com/GoogleCloudPlatform/k8s-config-connector/apis/compute/refs"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var LiveStreamPoolGVK = GroupVersion.WithKind("LiveStreamPool")

// LiveStreamPoolSpec defines the desired state of LiveStreamPool
// +kcc:spec:proto=google.cloud.video.livestream.v1.Pool
// +kcc:required-from-proto
type LiveStreamPoolSpec struct {
	*parent.ProjectAndLocationRef `json:",inline"`

	// The LiveStreamPool name. If not given, the metadata.name will be used.
	ResourceID *string `json:"resourceID,omitempty"`

	// User-defined key/value metadata.
	// +kcc:proto:field=google.cloud.video.livestream.v1.Pool.labels
	Labels map[string]string `json:"labels,omitempty"`

	// Network configuration for the pool.
	// +kcc:proto:field=google.cloud.video.livestream.v1.Pool.network_config
	NetworkConfig *Pool_NetworkConfig `json:"networkConfig,omitempty"`
}

// +kcc:proto=google.cloud.video.livestream.v1.Pool.NetworkConfig
type Pool_NetworkConfig struct {
	// peered_network is the network resource URL of the network that is peered
	// to the service provider network. Must be of the format
	// projects/NETWORK_PROJECT_NUMBER/global/networks/NETWORK_NAME, where
	// NETWORK_PROJECT_NUMBER is the project number of the Cloud project that
	// holds your VPC network and NETWORK_NAME is the name of your VPC network.
	// If peered_network is omitted or empty, the pool will use endpoints that
	// are publicly available.
	// +kcc:proto:field=google.cloud.video.livestream.v1.Pool.NetworkConfig.peered_network
	PeeredNetworkRef *computerefs.ComputeNetworkRef `json:"peeredNetworkRef,omitempty"`
}

// LiveStreamPoolStatus defines the config connector machine state of LiveStreamPool
type LiveStreamPoolStatus struct {
	/* Conditions represent the latest available observations of the
	   object's current state. */
	Conditions []v1alpha1.Condition `json:"conditions,omitempty"`

	// ObservedGeneration is the generation of the resource that was most recently observed by the Config Connector controller. If this is equal to metadata.generation, then that means that the current reported status reflects the most recent desired state of the resource.
	ObservedGeneration *int64 `json:"observedGeneration,omitempty"`

	// A unique specifier for the LiveStreamPool resource in GCP.
	ExternalRef *string `json:"externalRef,omitempty"`

	// ObservedState is the state of the resource as most recently observed in GCP.
	ObservedState *LiveStreamPoolObservedState `json:"observedState,omitempty"`
}

// LiveStreamPoolObservedState is the state of the LiveStreamPool resource as most recently observed in GCP.
// +kcc:observedstate:proto=google.cloud.video.livestream.v1.Pool
type LiveStreamPoolObservedState struct {
	// Output only. The creation time.
	// +kcc:proto:field=google.cloud.video.livestream.v1.Pool.create_time
	CreateTime *string `json:"createTime,omitempty"`

	// Output only. The update time.
	// +kcc:proto:field=google.cloud.video.livestream.v1.Pool.update_time
	UpdateTime *string `json:"updateTime,omitempty"`
}

// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// +kubebuilder:resource:categories=gcp,shortName=gcplivestreampool;gcplivestreampools
// +kubebuilder:subresource:status
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/managed-by-kcc=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/system=true"
// +kubebuilder:printcolumn:name="Age",JSONPath=".metadata.creationTimestamp",type="date"
// +kubebuilder:printcolumn:name="Ready",JSONPath=".status.conditions[?(@.type=='Ready')].status",type="string",description="When 'True', the most recent reconcile of the resource succeeded"
// +kubebuilder:printcolumn:name="Status",JSONPath=".status.conditions[?(@.type=='Ready')].reason",type="string",description="The reason for the value in 'Ready'"
// +kubebuilder:printcolumn:name="Status Age",JSONPath=".status.conditions[?(@.type=='Ready')].lastTransitionTime",type="date",description="The last transition time for the value in 'Status'"

// LiveStreamPool is the Schema for the LiveStreamPool API
// +k8s:openapi-gen=true
type LiveStreamPool struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +required
	Spec   LiveStreamPoolSpec   `json:"spec,omitempty"`
	Status LiveStreamPoolStatus `json:"status,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// LiveStreamPoolList contains a list of LiveStreamPool
type LiveStreamPoolList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []LiveStreamPool `json:"items"`
}

func init() {
	SchemeBuilder.Register(&LiveStreamPool{}, &LiveStreamPoolList{})
}
