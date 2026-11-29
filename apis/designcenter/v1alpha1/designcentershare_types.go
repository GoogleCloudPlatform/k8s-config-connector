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

// API sources for DesignCenterShare, recorded by generate-types:
// +kcc:source:proto=https://github.com/googleapis/googleapis/blob/547f8fdb4b91dbac70d540b3757520f0608ae356/google/cloud/designcenter/v1/sharing.proto
// +kcc:guess=source-link reason=verify-service-docs-link
// +kcc:source:service-docs=
// +kcc:guess=source-link reason=verify-resource-docs-link
// +kcc:source:resource-docs=

package v1alpha1

import (
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var DesignCenterShareGVK = GroupVersion.WithKind("DesignCenterShare")

// DesignCenterShareSpec defines the desired state of DesignCenterShare
// +kcc:spec:proto=google.cloud.designcenter.v1.Share
// +kcc:required-from-proto
type DesignCenterShareSpec struct {
	// The project that this resource belongs to.
	ProjectRef *refsv1beta1.ProjectRef `json:"projectRef"`

	// The location of this resource.
	Location *string `json:"location"`

	// A reference to the projects/{project}/locations/{location}/spaces/{space}/catalogs/{catalog} this resource belongs to.
	// +kcc:guess
	// CatalogRef *DesignCenterCatalogRef `json:"catalogRef,omitempty"`

	// The DesignCenterShare name. If not given, the metadata.name will be used.
	ResourceID *string `json:"resourceID,omitempty"`
	// Required. The space resource path to which the catalog is shared.
	//  Format is `projects/$project/locations/$location/spaces/$space`
	// +kcc:proto:field=google.cloud.designcenter.v1.Share.destination_space
	// +required
	DestinationSpace *string `json:"destinationSpace,omitempty"`
}

// DesignCenterShareStatus defines the config connector machine state of DesignCenterShare
type DesignCenterShareStatus struct {
	/* Conditions represent the latest available observations of the
	   object's current state. */
	Conditions []v1alpha1.Condition `json:"conditions,omitempty"`

	// ObservedGeneration is the generation of the resource that was most recently observed by the Config Connector controller. If this is equal to metadata.generation, then that means that the current reported status reflects the most recent desired state of the resource.
	ObservedGeneration *int64 `json:"observedGeneration,omitempty"`

	// A unique specifier for the DesignCenterShare resource in GCP.
	ExternalRef *string `json:"externalRef,omitempty"`

	// ObservedState is the state of the resource as most recently observed in GCP.
	ObservedState *DesignCenterShareObservedState `json:"observedState,omitempty"`
}

// DesignCenterShareObservedState is the state of the DesignCenterShare resource as most recently observed in GCP.
// +kcc:observedstate:proto=google.cloud.designcenter.v1.Share
type DesignCenterShareObservedState struct {
	// Output only. The share creation timestamp.
	// +kcc:proto:field=google.cloud.designcenter.v1.Share.create_time
	CreateTime *string `json:"createTime,omitempty"`

	// Output only. The state of the share.
	// +kcc:proto:field=google.cloud.designcenter.v1.Share.state
	State *string `json:"state,omitempty"`
}

// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// +kubebuilder:resource:categories=gcp,shortName=gcpdesigncentershare;gcpdesigncentershares
// +kubebuilder:subresource:status
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/managed-by-kcc=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/system=true"
// +kubebuilder:printcolumn:name="Age",JSONPath=".metadata.creationTimestamp",type="date"
// +kubebuilder:printcolumn:name="Ready",JSONPath=".status.conditions[?(@.type=='Ready')].status",type="string",description="When 'True', the most recent reconcile of the resource succeeded"
// +kubebuilder:printcolumn:name="Status",JSONPath=".status.conditions[?(@.type=='Ready')].reason",type="string",description="The reason for the value in 'Ready'"
// +kubebuilder:printcolumn:name="Status Age",JSONPath=".status.conditions[?(@.type=='Ready')].lastTransitionTime",type="date",description="The last transition time for the value in 'Status'"

// DesignCenterShare is the Schema for the DesignCenterShare API
// +k8s:openapi-gen=true
type DesignCenterShare struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +required
	Spec   DesignCenterShareSpec   `json:"spec,omitempty"`
	Status DesignCenterShareStatus `json:"status,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// DesignCenterShareList contains a list of DesignCenterShare
type DesignCenterShareList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []DesignCenterShare `json:"items"`
}

func init() {
	SchemeBuilder.Register(&DesignCenterShare{}, &DesignCenterShareList{})
}
