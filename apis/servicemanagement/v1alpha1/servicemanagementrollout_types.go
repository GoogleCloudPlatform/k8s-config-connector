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

// API sources for ServiceManagementRollout, recorded by generate-types:
// +kcc:source:proto=https://github.com/googleapis/googleapis/blob/1765b559c42386788ff0c6412491277b4791107a/google/api/servicemanagement/v1/resources.proto
// +kcc:source:service-docs=https://cloud.google.com/service-infrastructure/docs/service-management/reference/rest
// +kcc:source:resource-docs=https://cloud.google.com/service-infrastructure/docs/service-management/reference/rest/v1/services.rollouts

package v1alpha1

import (
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var ServiceManagementRolloutGVK = GroupVersion.WithKind("ServiceManagementRollout")

// ServiceManagementRolloutSpec defines the desired state of ServiceManagementRollout
// +kcc:spec:proto=google.api.servicemanagement.v1.Rollout
// +kcc:required-from-proto
type ServiceManagementRolloutSpec struct {
	// The ServiceManagementManagedService that this Rollout belongs to.
	// +required
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="parentRef is immutable"
	ParentRef *ServiceManagementManagedServiceRef `json:"parentRef"`

	// The ServiceManagementRollout name. If not given, the metadata.name will be used.
	ResourceID *string `json:"resourceID,omitempty"`

	// Google Service Control selects service configurations based on
	//  traffic percentage.
	// +kcc:proto:field=google.api.servicemanagement.v1.Rollout.traffic_percent_strategy
	TrafficPercentStrategy *Rollout_TrafficPercentStrategy `json:"trafficPercentStrategy,omitempty"`
}

// Rollout_TrafficPercentStrategy specifies how percentage of traffic is directed to different service configurations.
// +kcc:proto=google.api.servicemanagement.v1.Rollout.TrafficPercentStrategy
type Rollout_TrafficPercentStrategy struct {
	// Maps service configuration to their corresponding traffic percentage.
	// Key is the service configuration ID or reference, Value is the traffic percentage.
	// The sum of all percentages must equal 100.0.
	// +kcc:proto:field=google.api.servicemanagement.v1.Rollout.TrafficPercentStrategy.percentages
	// +required
	Percentages []Rollout_TrafficPercentage `json:"percentages"`
}

type Rollout_TrafficPercentage struct {
	// The ServiceManagementService configuration to route traffic to.
	// +required
	ServiceConfigRef *ServiceManagementServiceRef `json:"serviceConfigRef"`

	// Traffic percentage for this configuration, formatted as a string (e.g. "100.0" or "50.0").
	// Must be greater than 0.0 and the sum of all percentages must equal 100.0.
	// +required
	Percentage *string `json:"percentage"`
}

// ServiceManagementRolloutStatus defines the config connector machine state of ServiceManagementRollout
type ServiceManagementRolloutStatus struct {
	/* Conditions represent the latest available observations of the
	   object's current state. */
	Conditions []v1alpha1.Condition `json:"conditions,omitempty"`

	// ObservedGeneration is the generation of the resource that was most recently observed by the Config Connector controller. If this is equal to metadata.generation, then that means that the current reported status reflects the most recent desired state of the resource.
	ObservedGeneration *int64 `json:"observedGeneration,omitempty"`

	// A unique specifier for the ServiceManagementRollout resource in GCP.
	ExternalRef *string `json:"externalRef,omitempty"`

	// ObservedState is the state of the resource as most recently observed in GCP.
	ObservedState *ServiceManagementRolloutObservedState `json:"observedState,omitempty"`
}

// ServiceManagementRolloutObservedState is the state of the ServiceManagementRollout resource as most recently observed in GCP.
// +kcc:observedstate:proto=google.api.servicemanagement.v1.Rollout
type ServiceManagementRolloutObservedState struct {
	// Creation time of the rollout. Readonly.
	// +kcc:proto:field=google.api.servicemanagement.v1.Rollout.create_time
	CreateTime *string `json:"createTime,omitempty"`

	// The user who created the Rollout. Readonly.
	// +kcc:proto:field=google.api.servicemanagement.v1.Rollout.created_by
	CreatedBy *string `json:"createdBy,omitempty"`

	// The status of this rollout. Readonly. In case of a failed rollout,
	//  the system will automatically rollback to the current Rollout
	//  version. Readonly.
	// +kcc:proto:field=google.api.servicemanagement.v1.Rollout.status
	Status *string `json:"status,omitempty"`

	// The strategy associated with a rollout to delete a `ManagedService`.
	//  Readonly.
	// +kcc:proto:field=google.api.servicemanagement.v1.Rollout.delete_service_strategy
	DeleteServiceStrategy *Rollout_DeleteServiceStrategy `json:"deleteServiceStrategy,omitempty"`
}

// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// +kubebuilder:resource:categories=gcp,shortName=gcpservicemanagementrollout;gcpservicemanagementrollouts
// +kubebuilder:subresource:status
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/managed-by-kcc=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/system=true"
// +kubebuilder:printcolumn:name="Age",JSONPath=".metadata.creationTimestamp",type="date"
// +kubebuilder:printcolumn:name="Ready",JSONPath=".status.conditions[?(@.type=='Ready')].status",type="string",description="When 'True', the most recent reconcile of the resource succeeded"
// +kubebuilder:printcolumn:name="Status",JSONPath=".status.conditions[?(@.type=='Ready')].reason",type="string",description="The reason for the value in 'Ready'"
// +kubebuilder:printcolumn:name="Status Age",JSONPath=".status.conditions[?(@.type=='Ready')].lastTransitionTime",type="date",description="The last transition time for the value in 'Status'"

// ServiceManagementRollout is the Schema for the ServiceManagementRollout API
// +k8s:openapi-gen=true
type ServiceManagementRollout struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +required
	Spec   ServiceManagementRolloutSpec   `json:"spec,omitempty"`
	Status ServiceManagementRolloutStatus `json:"status,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// ServiceManagementRolloutList contains a list of ServiceManagementRollout
type ServiceManagementRolloutList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []ServiceManagementRollout `json:"items"`
}

func init() {
	SchemeBuilder.Register(&ServiceManagementRollout{}, &ServiceManagementRolloutList{})
}
