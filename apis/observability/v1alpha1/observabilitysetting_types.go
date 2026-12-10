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

// API sources for ObservabilitySetting, recorded by generate-types:
// +kcc:source:proto=https://github.com/googleapis/googleapis/blob/9f84face29bd2b2333f1927a24512b9ff2d195bc/google/cloud/observability/v1/observability.proto
// +kcc:source:service-docs=https://cloud.google.com/stackdriver/docs/

package v1alpha1

import (
	kmsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/kms/v1beta1"
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var ObservabilitySettingGVK = GroupVersion.WithKind("ObservabilitySetting")

// ObservabilitySettingSpec defines the desired state of ObservabilitySetting
// +kcc:spec:proto=google.cloud.observability.v1.Settings
// +kcc:required-from-proto
// +kubebuilder:validation:XValidation:rule="(has(self.projectRef) ? 1 : 0) + (has(self.folderRef) ? 1 : 0) + (has(self.organizationRef) ? 1 : 0) <= 1",message="At most one of projectRef, folderRef, or organizationRef may be specified."
type ObservabilitySettingSpec struct {
	// The project that this resource belongs to.
	// +optional
	ProjectRef *refsv1beta1.ProjectRef `json:"projectRef,omitempty"`

	// The folder that this resource belongs to.
	// +optional
	FolderRef *refsv1beta1.FolderRef `json:"folderRef,omitempty"`

	// The organization that this resource belongs to.
	// +optional
	OrganizationRef *refsv1beta1.OrganizationRef `json:"organizationRef,omitempty"`

	// The location of this resource.
	Location *string `json:"location"`

	// Optional. The location which should be used when any regional resources are
	//  provisioned by Google Cloud.
	// +kcc:proto:field=google.cloud.observability.v1.Settings.default_storage_location
	DefaultStorageLocation *string `json:"defaultStorageLocation,omitempty"`

	// Optional. The resource name for the configured Cloud KMS key.
	//
	//  KMS key name format:
	//
	//      "projects/[PROJECT_ID]/locations/[LOCATION]/keyRings/[KEYRING]/cryptoKeys/[KEY]"
	//
	//  For example:
	//
	//    `"projects/my-project/locations/us-central1/keyRings/my-ring/cryptoKeys/my-key"`
	// +kcc:proto:field=google.cloud.observability.v1.Settings.kms_key_name
	KMSKeyRef *kmsv1beta1.KMSCryptoKeyRef `json:"kmsKeyRef,omitempty"`
}

// ObservabilitySettingStatus defines the config connector machine state of ObservabilitySetting
type ObservabilitySettingStatus struct {
	/* Conditions represent the latest available observations of the
	   object's current state. */
	Conditions []v1alpha1.Condition `json:"conditions,omitempty"`

	// ObservedGeneration is the generation of the resource that was most recently observed by the Config Connector controller. If this is equal to metadata.generation, then that means that the current reported status reflects the most recent desired state of the resource.
	ObservedGeneration *int64 `json:"observedGeneration,omitempty"`

	// A unique specifier for the ObservabilitySetting resource in GCP.
	ExternalRef *string `json:"externalRef,omitempty"`

	// ObservedState is the state of the resource as most recently observed in GCP.
	ObservedState *ObservabilitySettingObservedState `json:"observedState,omitempty"`
}

// ObservabilitySettingObservedState is the state of the ObservabilitySetting resource as most recently observed in GCP.
// +kcc:observedstate:proto=google.cloud.observability.v1.Settings
type ObservabilitySettingObservedState struct {
	// Output only. The service account for the given resource container, such as
	//  project or folder. This will be used by Cloud Observability to perform
	//  actions in the container's project like access KMS keys or create Links.
	//  Always the same service account per resource container regardless of
	//  region.
	// +kcc:proto:field=google.cloud.observability.v1.Settings.service_account_id
	ServiceAccountID *string `json:"serviceAccountID,omitempty"`
}

// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// +kubebuilder:resource:categories=gcp,shortName=gcpobservabilitysetting;gcpobservabilitysettings
// +kubebuilder:subresource:status
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/managed-by-kcc=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/system=true"
// +kubebuilder:printcolumn:name="Age",JSONPath=".metadata.creationTimestamp",type="date"
// +kubebuilder:printcolumn:name="Ready",JSONPath=".status.conditions[?(@.type=='Ready')].status",type="string",description="When 'True', the most recent reconcile of the resource succeeded"
// +kubebuilder:printcolumn:name="Status",JSONPath=".status.conditions[?(@.type=='Ready')].reason",type="string",description="The reason for the value in 'Ready'"
// +kubebuilder:printcolumn:name="Status Age",JSONPath=".status.conditions[?(@.type=='Ready')].lastTransitionTime",type="date",description="The last transition time for the value in 'Status'"

// ObservabilitySetting is the Schema for the ObservabilitySetting API
// +k8s:openapi-gen=true
type ObservabilitySetting struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +required
	Spec   ObservabilitySettingSpec   `json:"spec,omitempty"`
	Status ObservabilitySettingStatus `json:"status,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// ObservabilitySettingList contains a list of ObservabilitySetting
type ObservabilitySettingList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []ObservabilitySetting `json:"items"`
}

func init() {
	SchemeBuilder.Register(&ObservabilitySetting{}, &ObservabilitySettingList{})
}
