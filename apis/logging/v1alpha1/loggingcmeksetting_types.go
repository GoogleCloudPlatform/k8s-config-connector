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

// API sources for LoggingCMEKSetting, recorded by generate-types:
// +kcc:source:proto=https://github.com/GoogleCloudPlatform/k8s-config-connector/blob/master/mockgcp/apis/google/logging/v2/logging_config.proto
// +kcc:source:service-docs=https://cloud.google.com/logging/docs/
// +kcc:source:resource-docs=https://cloud.google.com/logging/docs/reference/rest/v2/projects/getCmekSettings

package v1alpha1

import (
	billingv1alpha1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/billing/v1alpha1"
	kmsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/kms/v1beta1"
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var LoggingCMEKSettingGVK = GroupVersion.WithKind("LoggingCMEKSetting")

// LoggingCMEKSettingSpec defines the desired state of LoggingCMEKSetting
// +kcc:spec:proto=google.logging.v2.CmekSettings
// +kcc:required-from-proto
// +kubebuilder:validation:XValidation:rule="(has(self.projectRef) ? 1 : 0) + (has(self.folderRef) ? 1 : 0) + (has(self.organizationRef) ? 1 : 0) + (has(self.billingAccountRef) ? 1 : 0) == 1",message="Exactly one of projectRef, folderRef, organizationRef, or billingAccountRef must be specified."
type LoggingCMEKSettingSpec struct {
	// The project that this resource belongs to.
	// +optional
	ProjectRef *refsv1beta1.ProjectRef `json:"projectRef,omitempty"`

	// The folder that this resource belongs to.
	// +optional
	FolderRef *refsv1beta1.FolderRef `json:"folderRef,omitempty"`

	// The organization that this resource belongs to.
	// +optional
	OrganizationRef *refsv1beta1.OrganizationRef `json:"organizationRef,omitempty"`

	// The billing account that this resource belongs to.
	// +optional
	BillingAccountRef *billingv1alpha1.BillingAccountRef `json:"billingAccountRef,omitempty"`

	// The Cloud KMS key used by the Log Router.
	//
	// KMS key name format:
	//
	//     "projects/[PROJECT_ID]/locations/[LOCATION]/keyRings/[KEYRING]/cryptoKeys/[KEY]"
	//
	// For example:
	//
	//   `"projects/my-project/locations/us-central1/keyRings/my-ring/cryptoKeys/my-key"`
	//
	// To enable CMEK for the Log Router, set this field to a valid
	// `kmsKeyRef` for which the associated service account has the required
	// cloudkms.cryptoKeyEncrypterDecrypter roles assigned for the key.
	//
	// The Cloud KMS key used by the Log Router can be updated by changing the
	// `kmsKeyRef` to a new valid key or disabled by unsetting the field. Encryption operations that are in progress will be
	// completed with the key that was in use when they started. Decryption
	// operations will be completed using the key that was used at the time of
	// encryption unless access to that key has been revoked.
	//
	// See [Enabling CMEK for Log
	// Router](https://cloud.google.com/logging/docs/routing/managed-encryption)
	// for more information.
	// +kcc:proto:field=google.logging.v2.CmekSettings.kms_key_name
	KMSKeyRef *kmsv1beta1.KMSCryptoKeyRef `json:"kmsKeyRef,omitempty"`
}

// LoggingCMEKSettingStatus defines the config connector machine state of LoggingCMEKSetting
type LoggingCMEKSettingStatus struct {
	/* Conditions represent the latest available observations of the
	   object's current state. */
	Conditions []v1alpha1.Condition `json:"conditions,omitempty"`

	// ObservedGeneration is the generation of the resource that was most recently observed by the Config Connector controller. If this is equal to metadata.generation, then that means that the current reported status reflects the most recent desired state of the resource.
	ObservedGeneration *int64 `json:"observedGeneration,omitempty"`

	// A unique specifier for the LoggingCMEKSetting resource in GCP.
	ExternalRef *string `json:"externalRef,omitempty"`

	// ObservedState is the state of the resource as most recently observed in GCP.
	ObservedState *LoggingCMEKSettingObservedState `json:"observedState,omitempty"`
}

// LoggingCMEKSettingObservedState is the state of the LoggingCMEKSetting resource as most recently observed in GCP.
// +kcc:observedstate:proto=google.logging.v2.CmekSettings
type LoggingCMEKSettingObservedState struct {
	// The CryptoKeyVersion resource name for the configured Cloud KMS key.
	//
	// KMS key name format:
	//
	//     "projects/[PROJECT_ID]/locations/[LOCATION]/keyRings/[KEYRING]/cryptoKeys/[KEY]/cryptoKeyVersions/[VERSION]"
	//
	// For example:
	//
	//   `"projects/my-project/locations/us-central1/keyRings/my-ring/cryptoKeys/my-key/cryptoKeyVersions/1"`
	//
	// This is a read-only field used to convey the specific configured
	// CryptoKeyVersion of `kms_key` that has been configured. It will be
	// populated in cases where the CMEK settings are bound to a single key
	// version.
	//
	// If this field is populated, the `kms_key` is tied to a specific
	// CryptoKeyVersion.
	// +kcc:proto:field=google.logging.v2.CmekSettings.kms_key_version_name
	KMSKeyVersionName *string `json:"kmsKeyVersionName,omitempty"`

	// Output only. The service account that will be used by the Log Router to
	//  access your Cloud KMS key.
	//
	//  Before enabling CMEK for Log Router, you must first assign the
	//  cloudkms.cryptoKeyEncrypterDecrypter role to the service account that
	//  the Log Router will use to access your Cloud KMS key. Use
	//  [GetCmekSettings][google.logging.v2.ConfigServiceV2.GetCmekSettings] to
	//  obtain the service account ID.
	//
	//  See [Enabling CMEK for Log
	//  Router](https://cloud.google.com/logging/docs/routing/managed-encryption)
	//  for more information.
	// +kcc:proto:field=google.logging.v2.CmekSettings.service_account_id
	ServiceAccountID *string `json:"serviceAccountID,omitempty"`
}

// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// +kubebuilder:resource:categories=gcp,shortName=gcploggingcmeksetting;gcploggingcmeksettings
// +kubebuilder:subresource:status
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/managed-by-kcc=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/system=true"
// +kubebuilder:printcolumn:name="Age",JSONPath=".metadata.creationTimestamp",type="date"
// +kubebuilder:printcolumn:name="Ready",JSONPath=".status.conditions[?(@.type=='Ready')].status",type="string",description="When 'True', the most recent reconcile of the resource succeeded"
// +kubebuilder:printcolumn:name="Status",JSONPath=".status.conditions[?(@.type=='Ready')].reason",type="string",description="The reason for the value in 'Ready'"
// +kubebuilder:printcolumn:name="Status Age",JSONPath=".status.conditions[?(@.type=='Ready')].lastTransitionTime",type="date",description="The last transition time for the value in 'Status'"

// LoggingCMEKSetting is the Schema for the LoggingCMEKSetting API
// +k8s:openapi-gen=true
type LoggingCMEKSetting struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +required
	Spec   LoggingCMEKSettingSpec   `json:"spec,omitempty"`
	Status LoggingCMEKSettingStatus `json:"status,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// LoggingCMEKSettingList contains a list of LoggingCMEKSetting
type LoggingCMEKSettingList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []LoggingCMEKSetting `json:"items"`
}

func init() {
	SchemeBuilder.Register(&LoggingCMEKSetting{}, &LoggingCMEKSettingList{})
}
