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

// API sources for AppHubWorkload, recorded by generate-types:
// +kcc:source:proto=https://github.com/googleapis/googleapis/blob/1765b559c42386788ff0c6412491277b4791107a/google/cloud/apphub/v1/workload.proto
// +kcc:source:service-docs=https://cloud.google.com/app-hub/docs/
// +kcc:source:resource-docs=https://docs.cloud.google.com/app-hub/docs/reference/rest/v1/projects.locations.applications.workloads

package v1alpha1

import (
	apphubv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/apphub/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var AppHubWorkloadGVK = GroupVersion.WithKind("AppHubWorkload")

// AppHubWorkloadSpec defines the desired state of AppHubWorkload
// +kcc:spec:proto=google.cloud.apphub.v1.Workload
// +kcc:required-from-proto
type AppHubWorkloadSpec struct {
	// The AppHubApplication this AppHubWorkload is created under.
	// +required
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="parentRef is immutable"
	ParentRef *apphubv1beta1.ApplicationRef `json:"parentRef"`

	// The AppHubWorkload name. If not given, the metadata.name will be used.
	ResourceID *string `json:"resourceID,omitempty"`

	// Optional. User-defined name for the Workload.
	//  Can have a maximum length of 63 characters.
	// +kcc:proto:field=google.cloud.apphub.v1.Workload.display_name
	DisplayName *string `json:"displayName,omitempty"`

	// Optional. User-defined description of a Workload.
	//  Can have a maximum length of 2048 characters.
	// +kcc:proto:field=google.cloud.apphub.v1.Workload.description
	Description *string `json:"description,omitempty"`

	// Required. Immutable. The reference to the original discovered workload.
	// +kcc:proto:field=google.cloud.apphub.v1.Workload.discovered_workload
	// +required
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="discoveredWorkloadRef is immutable"
	DiscoveredWorkloadRef *DiscoveredWorkloadRef `json:"discoveredWorkloadRef"`

	// Optional. Consumer provided attributes.
	// +kcc:proto:field=google.cloud.apphub.v1.Workload.attributes
	Attributes *Attributes `json:"attributes,omitempty"`
}

// AppHubWorkloadStatus defines the config connector machine state of AppHubWorkload
type AppHubWorkloadStatus struct {
	/* Conditions represent the latest available observations of the
	   object's current state. */
	Conditions []v1alpha1.Condition `json:"conditions,omitempty"`

	// ObservedGeneration is the generation of the resource that was most recently observed by the Config Connector controller. If this is equal to metadata.generation, then that means that the current reported status reflects the most recent desired state of the resource.
	ObservedGeneration *int64 `json:"observedGeneration,omitempty"`

	// A unique specifier for the AppHubWorkload resource in GCP.
	ExternalRef *string `json:"externalRef,omitempty"`

	// ObservedState is the state of the resource as most recently observed in GCP.
	ObservedState *AppHubWorkloadObservedState `json:"observedState,omitempty"`
}

// AppHubWorkloadObservedState is the state of the AppHubWorkload resource as most recently observed in GCP.
// +kcc:observedstate:proto=google.cloud.apphub.v1.Workload
type AppHubWorkloadObservedState struct {
	// Output only. Reference of an underlying compute resource represented by the
	//  Workload. These are immutable.
	// +kcc:proto:field=google.cloud.apphub.v1.Workload.workload_reference
	WorkloadReference *WorkloadReferenceObservedState `json:"workloadReference,omitempty"`

	// Output only. Properties of an underlying compute resource represented by
	//  the Workload. These are immutable.
	// +kcc:proto:field=google.cloud.apphub.v1.Workload.workload_properties
	WorkloadProperties *WorkloadPropertiesObservedState `json:"workloadProperties,omitempty"`

	// Output only. Create time.
	// +kcc:proto:field=google.cloud.apphub.v1.Workload.create_time
	CreateTime *string `json:"createTime,omitempty"`

	// Output only. Update time.
	// +kcc:proto:field=google.cloud.apphub.v1.Workload.update_time
	UpdateTime *string `json:"updateTime,omitempty"`

	// Output only. A universally unique identifier (UUID) for the `Workload` in
	//  the UUID4 format.
	// +kcc:proto:field=google.cloud.apphub.v1.Workload.uid
	Uid *string `json:"uid,omitempty"`

	// Output only. Workload state.
	// +kcc:proto:field=google.cloud.apphub.v1.Workload.state
	State *string `json:"state,omitempty"`
}

// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// +kubebuilder:resource:categories=gcp,shortName=gcpapphubworkload;gcpapphubworkloads
// +kubebuilder:subresource:status
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/managed-by-kcc=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/system=true"
// +kubebuilder:printcolumn:name="Age",JSONPath=".metadata.creationTimestamp",type="date"
// +kubebuilder:printcolumn:name="Ready",JSONPath=".status.conditions[?(@.type=='Ready')].status",type="string",description="When 'True', the most recent reconcile of the resource succeeded"
// +kubebuilder:printcolumn:name="Status",JSONPath=".status.conditions[?(@.type=='Ready')].reason",type="string",description="The reason for the value in 'Ready'"
// +kubebuilder:printcolumn:name="Status Age",JSONPath=".status.conditions[?(@.type=='Ready')].lastTransitionTime",type="date",description="The last transition time for the value in 'Status'"

// AppHubWorkload is the Schema for the AppHubWorkload API
// +k8s:openapi-gen=true
type AppHubWorkload struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +required
	Spec   AppHubWorkloadSpec   `json:"spec,omitempty"`
	Status AppHubWorkloadStatus `json:"status,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// AppHubWorkloadList contains a list of AppHubWorkload
type AppHubWorkloadList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []AppHubWorkload `json:"items"`
}

func init() {
	SchemeBuilder.Register(&AppHubWorkload{}, &AppHubWorkloadList{})
}
