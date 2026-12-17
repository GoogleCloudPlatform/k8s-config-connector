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

// API sources for MemorystoreTokenAuthUser, recorded by generate-types:
// +kcc:source:proto=https://github.com/googleapis/googleapis/blob/eef26aec30227ec265b3150fa79bab3df4e3a38b/google/cloud/memorystore/v1/memorystore.proto
// +kcc:source:service-docs=https://cloud.google.com/memorystore/docs/valkey
// +kcc:source:resource-docs=https://docs.cloud.google.com/memorystore/docs/valkey/reference/rest/v1/projects.locations.instances.tokenAuthUsers

package v1alpha1

import (
	"github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var MemorystoreTokenAuthUserGVK = GroupVersion.WithKind("MemorystoreTokenAuthUser")

// MemorystoreTokenAuthUserSpec defines the desired state of MemorystoreTokenAuthUser
// +kcc:spec:proto=google.cloud.memorystore.v1.TokenAuthUser
// +kcc:required-from-proto
type MemorystoreTokenAuthUserSpec struct {
	// The MemorystoreInstance this MemorystoreTokenAuthUser is created under.
	// +required
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="parentRef is immutable"
	ParentRef *refs.MemorystoreInstanceRef `json:"parentRef"`

	// The MemorystoreTokenAuthUser name. If not given, the metadata.name will be used.
	ResourceID *string `json:"resourceID,omitempty"`
}

// MemorystoreTokenAuthUserStatus defines the config connector machine state of MemorystoreTokenAuthUser
type MemorystoreTokenAuthUserStatus struct {
	/* Conditions represent the latest available observations of the
	   object's current state. */
	Conditions []v1alpha1.Condition `json:"conditions,omitempty"`

	// ObservedGeneration is the generation of the resource that was most recently observed by the Config Connector controller. If this is equal to metadata.generation, then that means that the current reported status reflects the most recent desired state of the resource.
	ObservedGeneration *int64 `json:"observedGeneration,omitempty"`

	// A unique specifier for the MemorystoreTokenAuthUser resource in GCP.
	ExternalRef *string `json:"externalRef,omitempty"`

	// ObservedState is the state of the resource as most recently observed in GCP.
	ObservedState *MemorystoreTokenAuthUserObservedState `json:"observedState,omitempty"`
}

// MemorystoreTokenAuthUserObservedState is the state of the MemorystoreTokenAuthUser resource as most recently observed in GCP.
// +kcc:observedstate:proto=google.cloud.memorystore.v1.TokenAuthUser
type MemorystoreTokenAuthUserObservedState struct {
	// Output only. The state of the token based auth user.
	// +kcc:proto:field=google.cloud.memorystore.v1.TokenAuthUser.state
	State *string `json:"state,omitempty"`
}

// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// +kubebuilder:resource:categories=gcp,shortName=gcpmemorystoretokenauthuser;gcpmemorystoretokenauthusers
// +kubebuilder:subresource:status
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/managed-by-kcc=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/system=true"
// +kubebuilder:printcolumn:name="Age",JSONPath=".metadata.creationTimestamp",type="date"
// +kubebuilder:printcolumn:name="Ready",JSONPath=".status.conditions[?(@.type=='Ready')].status",type="string",description="When 'True', the most recent reconcile of the resource succeeded"
// +kubebuilder:printcolumn:name="Status",JSONPath=".status.conditions[?(@.type=='Ready')].reason",type="string",description="The reason for the value in 'Ready'"
// +kubebuilder:printcolumn:name="Status Age",JSONPath=".status.conditions[?(@.type=='Ready')].lastTransitionTime",type="date",description="The last transition time for the value in 'Status'"

// MemorystoreTokenAuthUser is the Schema for the MemorystoreTokenAuthUser API
// +k8s:openapi-gen=true
type MemorystoreTokenAuthUser struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +required
	Spec   MemorystoreTokenAuthUserSpec   `json:"spec,omitempty"`
	Status MemorystoreTokenAuthUserStatus `json:"status,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// MemorystoreTokenAuthUserList contains a list of MemorystoreTokenAuthUser
type MemorystoreTokenAuthUserList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []MemorystoreTokenAuthUser `json:"items"`
}

func init() {
	SchemeBuilder.Register(&MemorystoreTokenAuthUser{}, &MemorystoreTokenAuthUserList{})
}
