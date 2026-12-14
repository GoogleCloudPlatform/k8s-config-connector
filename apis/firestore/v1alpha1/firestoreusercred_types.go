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

// API sources for FirestoreUserCred, recorded by generate-types:
// +kcc:source:proto=https://github.com/googleapis/googleapis/blob/1765b559c42386788ff0c6412491277b4791107a/google/firestore/admin/v1/user_creds.proto
// +kcc:source:service-docs=https://cloud.google.com/firestore
// +kcc:source:resource-docs=https://docs.cloud.google.com/firestore/docs/reference/rest/v1/projects.databases.userCreds

package v1alpha1

import (
	v1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/firestore/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var FirestoreUserCredGVK = GroupVersion.WithKind("FirestoreUserCred")

// FirestoreUserCredSpec defines the desired state of FirestoreUserCred
// +kcc:spec:proto=google.firestore.admin.v1.UserCreds
// +kcc:required-from-proto
type FirestoreUserCredSpec struct {
	// The FirestoreDatabase this FirestoreUserCred is created under.
	// +required
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="parentRef is immutable"
	ParentRef *v1beta1.FirestoreDatabaseRef `json:"parentRef"`

	// The FirestoreUserCred name. If not given, the metadata.name will be used.
	ResourceID *string `json:"resourceID,omitempty"`
}

// FirestoreUserCredStatus defines the config connector machine state of FirestoreUserCred
type FirestoreUserCredStatus struct {
	/* Conditions represent the latest available observations of the
	   object's current state. */
	Conditions []v1alpha1.Condition `json:"conditions,omitempty"`

	// ObservedGeneration is the generation of the resource that was most recently observed by the Config Connector controller. If this is equal to metadata.generation, then that means that the current reported status reflects the most recent desired state of the resource.
	ObservedGeneration *int64 `json:"observedGeneration,omitempty"`

	// A unique specifier for the FirestoreUserCred resource in GCP.
	ExternalRef *string `json:"externalRef,omitempty"`

	// ObservedState is the state of the resource as most recently observed in GCP.
	ObservedState *FirestoreUserCredObservedState `json:"observedState,omitempty"`
}

// FirestoreUserCredObservedState is the state of the FirestoreUserCred resource as most recently observed in GCP.
// +kcc:observedstate:proto=google.firestore.admin.v1.UserCreds
type FirestoreUserCredObservedState struct {
	// Output only. The time the user creds were created.
	// +kcc:proto:field=google.firestore.admin.v1.UserCreds.create_time
	CreateTime *string `json:"createTime,omitempty"`

	// Output only. The time the user creds were last updated.
	// +kcc:proto:field=google.firestore.admin.v1.UserCreds.update_time
	UpdateTime *string `json:"updateTime,omitempty"`

	// Output only. Whether the user creds are enabled or disabled. Defaults to
	//  ENABLED on creation.
	// +kcc:proto:field=google.firestore.admin.v1.UserCreds.state
	State *string `json:"state,omitempty"`

	// Output only. The plaintext server-generated password for the user creds.
	//  Only populated in responses for CreateUserCreds and ResetUserPassword.
	// +kcc:proto:field=google.firestore.admin.v1.UserCreds.secure_password
	SecurePassword *string `json:"securePassword,omitempty"`

	// Resource Identity descriptor.
	// +kcc:proto:field=google.firestore.admin.v1.UserCreds.resource_identity
	ResourceIdentity *UserCreds_ResourceIdentityObservedState `json:"resourceIdentity,omitempty"`
}

// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// +kubebuilder:resource:categories=gcp,shortName=gcpfirestoreusercred;gcpfirestoreusercreds
// +kubebuilder:subresource:status
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/managed-by-kcc=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/system=true"
// +kubebuilder:printcolumn:name="Age",JSONPath=".metadata.creationTimestamp",type="date"
// +kubebuilder:printcolumn:name="Ready",JSONPath=".status.conditions[?(@.type=='Ready')].status",type="string",description="When 'True', the most recent reconcile of the resource succeeded"
// +kubebuilder:printcolumn:name="Status",JSONPath=".status.conditions[?(@.type=='Ready')].reason",type="string",description="The reason for the value in 'Ready'"
// +kubebuilder:printcolumn:name="Status Age",JSONPath=".status.conditions[?(@.type=='Ready')].lastTransitionTime",type="date",description="The last transition time for the value in 'Status'"

// FirestoreUserCred is the Schema for the FirestoreUserCred API
// +k8s:openapi-gen=true
type FirestoreUserCred struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +required
	Spec   FirestoreUserCredSpec   `json:"spec,omitempty"`
	Status FirestoreUserCredStatus `json:"status,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// FirestoreUserCredList contains a list of FirestoreUserCred
type FirestoreUserCredList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []FirestoreUserCred `json:"items"`
}

func init() {
	SchemeBuilder.Register(&FirestoreUserCred{}, &FirestoreUserCredList{})
}
