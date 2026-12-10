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

// API sources for NetworkConnectivityServiceClass, recorded by generate-types:
// +kcc:source:proto=https://github.com/googleapis/googleapis/blob/e7513c828b8db536fa12fc5493d541f323aedf90/google/cloud/networkconnectivity/v1/cross_network_automation.proto
// +kcc:source:service-docs=https://cloud.google.com/network-connectivity/docs/reference/networkconnectivity/rest
// +kcc:source:resource-docs=https://docs.cloud.google.com/network-connectivity/docs/reference/networkconnectivity/rest/v1/projects.locations.serviceClasses

package v1alpha1

import (
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// NetworkConnectivityServiceClassSpec defines the desired state of NetworkConnectivityServiceClass
// +kcc:spec:proto=google.cloud.networkconnectivity.v1.ServiceClass
// +kcc:required-from-proto
type NetworkConnectivityServiceClassSpec struct {
	// The project that this resource belongs to.
	ProjectRef *refsv1beta1.ProjectRef `json:"projectRef"`

	// The location of this resource.
	Location *string `json:"location"`

	// The NetworkConnectivityServiceClass name. If not given, the metadata.name will be used.
	ResourceID *string `json:"resourceID,omitempty"`
	// User-defined labels.
	// +kcc:proto:field=google.cloud.networkconnectivity.v1.ServiceClass.labels
	Labels map[string]string `json:"labels,omitempty"`

	// A description of this resource.
	// +kcc:proto:field=google.cloud.networkconnectivity.v1.ServiceClass.description
	Description *string `json:"description,omitempty"`

	// Optional. The etag is computed by the server, and may be sent on update and
	//  delete requests to ensure the client has an up-to-date value before
	//  proceeding.
	// +kcc:proto:field=google.cloud.networkconnectivity.v1.ServiceClass.etag
	Etag *string `json:"etag,omitempty"`
}

// NetworkConnectivityServiceClassStatus defines the config connector machine state of NetworkConnectivityServiceClass
type NetworkConnectivityServiceClassStatus struct {
	/* Conditions represent the latest available observations of the
	   object's current state. */
	Conditions []v1alpha1.Condition `json:"conditions,omitempty"`

	// ObservedGeneration is the generation of the resource that was most recently observed by the Config Connector controller. If this is equal to metadata.generation, then that means that the current reported status reflects the most recent desired state of the resource.
	ObservedGeneration *int64 `json:"observedGeneration,omitempty"`

	// A unique specifier for the NetworkConnectivityServiceClass resource in GCP.
	ExternalRef *string `json:"externalRef,omitempty"`

	// ObservedState is the state of the resource as most recently observed in GCP.
	ObservedState *NetworkConnectivityServiceClassObservedState `json:"observedState,omitempty"`
}

// NetworkConnectivityServiceClassObservedState is the state of the NetworkConnectivityServiceClass resource as most recently observed in GCP.
// +kcc:observedstate:proto=google.cloud.networkconnectivity.v1.ServiceClass
type NetworkConnectivityServiceClassObservedState struct {
	// Output only. The generated service class name. Use this name to refer to
	//  the Service class in Service Connection Maps and Service Connection
	//  Policies.
	// +kcc:proto:field=google.cloud.networkconnectivity.v1.ServiceClass.service_class
	ServiceClass *string `json:"serviceClass,omitempty"`

	// Output only. Time when the ServiceClass was created.
	// +kcc:proto:field=google.cloud.networkconnectivity.v1.ServiceClass.create_time
	CreateTime *string `json:"createTime,omitempty"`

	// Output only. Time when the ServiceClass was updated.
	// +kcc:proto:field=google.cloud.networkconnectivity.v1.ServiceClass.update_time
	UpdateTime *string `json:"updateTime,omitempty"`
}

// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// +kubebuilder:resource:categories=gcp,shortName=gcpnetworkconnectivityserviceclass;gcpnetworkconnectivityserviceclasses
// +kubebuilder:subresource:status
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/managed-by-kcc=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/system=true"
// +kubebuilder:printcolumn:name="Age",JSONPath=".metadata.creationTimestamp",type="date"
// +kubebuilder:printcolumn:name="Ready",JSONPath=".status.conditions[?(@.type=='Ready')].status",type="string",description="When 'True', the most recent reconcile of the resource succeeded"
// +kubebuilder:printcolumn:name="Status",JSONPath=".status.conditions[?(@.type=='Ready')].reason",type="string",description="The reason for the value in 'Ready'"
// +kubebuilder:printcolumn:name="Status Age",JSONPath=".status.conditions[?(@.type=='Ready')].lastTransitionTime",type="date",description="The last transition time for the value in 'Status'"

// NetworkConnectivityServiceClass is the Schema for the NetworkConnectivityServiceClass API
// +k8s:openapi-gen=true
type NetworkConnectivityServiceClass struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +required
	Spec   NetworkConnectivityServiceClassSpec   `json:"spec,omitempty"`
	Status NetworkConnectivityServiceClassStatus `json:"status,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// NetworkConnectivityServiceClassList contains a list of NetworkConnectivityServiceClass
type NetworkConnectivityServiceClassList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []NetworkConnectivityServiceClass `json:"items"`
}

func init() {
	SchemeBuilder.Register(&NetworkConnectivityServiceClass{}, &NetworkConnectivityServiceClassList{})
}
