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

// API sources for CCInsightsEncryptionSpec, recorded by generate-types:
// +kcc:source:proto=https://github.com/googleapis/googleapis/blob/1765b559c42386788ff0c6412491277b4791107a/google/cloud/contactcenterinsights/v1/resources.proto
// +kcc:source:service-docs=https://cloud.google.com/contact-center/insights/docs
// +kcc:source:resource-docs=https://docs.cloud.google.com/contact-center/insights/docs/reference/rest/v1/projects.locations.encryptionSpec

package v1alpha1

import (
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var CCInsightsEncryptionSpecGVK = GroupVersion.WithKind("CCInsightsEncryptionSpec")

// CCInsightsEncryptionSpecSpec defines the desired state of CCInsightsEncryptionSpec
// +kcc:spec:proto=google.cloud.contactcenterinsights.v1.EncryptionSpec
// +kcc:required-from-proto
type CCInsightsEncryptionSpecSpec struct {
	// The project that this resource belongs to.
	ProjectRef *refsv1beta1.ProjectRef `json:"projectRef"`

	// The location of this resource.
	Location *string `json:"location"`

	// The CCInsightsEncryptionSpec name. If not given, the metadata.name will be used.
	ResourceID *string `json:"resourceID,omitempty"`
	// Required. The name of customer-managed encryption key that is used to
	//  secure a resource and its sub-resources. If empty, the resource is secured
	//  by our default encryption key. Only the key in the same location as this
	//  resource is allowed to be used for encryption. Format:
	//  `projects/{project}/locations/{location}/keyRings/{keyRing}/cryptoKeys/{key}`
	// +kcc:proto:field=google.cloud.contactcenterinsights.v1.EncryptionSpec.kms_key
	// +required
	KMSKey *string `json:"kmsKey,omitempty"`
}

// CCInsightsEncryptionSpecStatus defines the config connector machine state of CCInsightsEncryptionSpec
type CCInsightsEncryptionSpecStatus struct {
	/* Conditions represent the latest available observations of the
	   object's current state. */
	Conditions []v1alpha1.Condition `json:"conditions,omitempty"`

	// ObservedGeneration is the generation of the resource that was most recently observed by the Config Connector controller. If this is equal to metadata.generation, then that means that the current reported status reflects the most recent desired state of the resource.
	ObservedGeneration *int64 `json:"observedGeneration,omitempty"`

	// A unique specifier for the CCInsightsEncryptionSpec resource in GCP.
	ExternalRef *string `json:"externalRef,omitempty"`

	// ObservedState is the state of the resource as most recently observed in GCP.
	// ObservedState *CCInsightsEncryptionSpecObservedState `json:"observedState,omitempty"`
}

// CCInsightsEncryptionSpecObservedState is the state of the CCInsightsEncryptionSpec resource as most recently observed in GCP.
// +kcc:observedstate:proto=google.cloud.contactcenterinsights.v1.EncryptionSpec
// type CCInsightsEncryptionSpecObservedState struct {
// }

// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// +kubebuilder:resource:categories=gcp,shortName=gcpccinsightsencryptionspec;gcpccinsightsencryptionspecs
// +kubebuilder:subresource:status
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/managed-by-kcc=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/system=true"
// +kubebuilder:printcolumn:name="Age",JSONPath=".metadata.creationTimestamp",type="date"
// +kubebuilder:printcolumn:name="Ready",JSONPath=".status.conditions[?(@.type=='Ready')].status",type="string",description="When 'True', the most recent reconcile of the resource succeeded"
// +kubebuilder:printcolumn:name="Status",JSONPath=".status.conditions[?(@.type=='Ready')].reason",type="string",description="The reason for the value in 'Ready'"
// +kubebuilder:printcolumn:name="Status Age",JSONPath=".status.conditions[?(@.type=='Ready')].lastTransitionTime",type="date",description="The last transition time for the value in 'Status'"

// CCInsightsEncryptionSpec is the Schema for the CCInsightsEncryptionSpec API
// +k8s:openapi-gen=true
type CCInsightsEncryptionSpec struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +required
	Spec   CCInsightsEncryptionSpecSpec   `json:"spec,omitempty"`
	Status CCInsightsEncryptionSpecStatus `json:"status,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// CCInsightsEncryptionSpecList contains a list of CCInsightsEncryptionSpec
type CCInsightsEncryptionSpecList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []CCInsightsEncryptionSpec `json:"items"`
}

func init() {
	SchemeBuilder.Register(&CCInsightsEncryptionSpec{}, &CCInsightsEncryptionSpecList{})
}
