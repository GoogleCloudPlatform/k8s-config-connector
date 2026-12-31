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

package v1alpha1

import (
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var ApigeeSyncAuthorizationGVK = GroupVersion.WithKind("ApigeeSyncAuthorization")

// +kcc:spec:proto=mockgcp.cloud.apigee.v1.GoogleCloudApigeeV1SyncAuthorization
type ApigeeSyncAuthorizationSpec struct {
	// Array of service accounts to grant access to control plane resources, each specified using the following format: 'serviceAccount:service-account-name'.
	//
	// The 'service-account-name' is formatted like an email address. For example: my-synchronizer-manager-serviceAccount@my_project_id.iam.gserviceaccount.com
	//
	// You might specify multiple service accounts, for example, if you have multiple environments and wish to assign a unique service account to each one.
	//
	// The service accounts must have **Apigee Synchronizer Manager** role. See also [Create service accounts](https://cloud.google.com/apigee/docs/hybrid/v1.8/sa-about#create-the-service-accounts).
	// +required
	// +kcc:proto:field=mockgcp.cloud.apigee.v1.GoogleCloudApigeeV1SyncAuthorization.identities
	Identities []string `json:"identities"`

	// Immutable. Optional. The name of the resource. Used for creation and acquisition. When unset, the value of `metadata.name` is used as the default.
	ResourceID *string `json:"resourceID,omitempty"`
}

type ApigeeSyncAuthorizationStatus struct {
	/* Conditions represent the latest available observation of the resource's current state. */
	Conditions []v1alpha1.Condition `json:"conditions,omitempty"`

	// A unique specifier for the ApigeeSyncAuthorization resource in GCP.
	// +optional
	ExternalRef *string `json:"externalRef,omitempty"`

	// Entity tag (ETag) used for optimistic concurrency control as a way to help prevent simultaneous updates from overwriting each other.
	// Used internally during updates.
	// +kcc:proto:field=mockgcp.cloud.apigee.v1.GoogleCloudApigeeV1SyncAuthorization.etag
	Etag *string `json:"etag,omitempty"`

	/* ObservedGeneration is the generation of the resource that was most recently observed by the Config Connector controller.
	   If this is equal to metadata.generation, then that means that the current reported status reflects the most recent desired state of the resource. */
	ObservedGeneration *int64 `json:"observedGeneration,omitempty"`
}

// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// +kubebuilder:resource:categories=gcp,shortName=gcpapigeesyncauthorization;gcpapigeesyncauthorizations
// +kubebuilder:subresource:status
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/managed-by-kcc=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/stability-level=alpha"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/system=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/tf2crd=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/default-controller=direct"
// +kubebuilder:printcolumn:name="Age",JSONPath=".metadata.creationTimestamp",type="date"
// +kubebuilder:printcolumn:name="Ready",JSONPath=".status.conditions[?(@.type=='Ready')].status",type="string",description="When 'True', the most recent reconcile of the resource succeeded"
// +kubebuilder:printcolumn:name="Status",JSONPath=".status.conditions[?(@.type=='Ready')].reason",type="string",description="The reason for the value in 'Ready'"
// +kubebuilder:printcolumn:name="Status Age",JSONPath=".status.conditions[?(@.type=='Ready')].lastTransitionTime",type="date",description="The last transition time for the value in 'Status'"

// ApigeeSyncAuthorization is the Schema for the ApigeeSyncAuthorization API
// +k8s:openapi-gen=true
type ApigeeSyncAuthorization struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +required
	Spec   ApigeeSyncAuthorizationSpec   `json:"spec"`
	Status ApigeeSyncAuthorizationStatus `json:"status,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// ApigeeSyncAuthorizationList contains a list of ApigeeSyncAuthorization
type ApigeeSyncAuthorizationList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []ApigeeSyncAuthorization `json:"items"`
}

func init() {
	SchemeBuilder.Register(&ApigeeSyncAuthorization{}, &ApigeeSyncAuthorizationList{})
}
