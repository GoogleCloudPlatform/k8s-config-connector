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

// API sources for AccessApprovalSetting, recorded by generate-types:
// +kcc:source:proto=https://github.com/googleapis/googleapis/blob/1765b559c42386788ff0c6412491277b4791107a/google/cloud/accessapproval/v1/accessapproval.proto
// +kcc:source:service-docs=https://cloud.google.com/access-approval/docs
// +kcc:source:resource-docs=https://cloud.google.com/access-approval/docs/reference/rest/v1/AccessApprovalSettings

package v1alpha1

import (
	"github.com/GoogleCloudPlatform/k8s-config-connector/apis/kms/kmsrefs"
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var AccessApprovalSettingGVK = GroupVersion.WithKind("AccessApprovalSetting")

// AccessApprovalSettingSpec defines the desired state of AccessApprovalSetting
// +kcc:spec:proto=google.cloud.accessapproval.v1.AccessApprovalSettings
// +kcc:required-from-proto
// +kubebuilder:validation:XValidation:rule="(has(self.projectRef) ? 1 : 0) + (has(self.folderRef) ? 1 : 0) + (has(self.organizationRef) ? 1 : 0) <= 1",message="At most one of projectRef, folderRef, or organizationRef may be specified."
type AccessApprovalSettingSpec struct {
	// The project that this resource belongs to.
	// +optional
	ProjectRef *refsv1beta1.ProjectRef `json:"projectRef,omitempty"`

	// The folder that this resource belongs to.
	// +optional
	FolderRef *refsv1beta1.FolderRef `json:"folderRef,omitempty"`

	// The organization that this resource belongs to.
	// +optional
	OrganizationRef *refsv1beta1.OrganizationRef `json:"organizationRef,omitempty"`

	// The AccessApprovalSetting name. If not given, the metadata.name will be used.
	ResourceID *string `json:"resourceID,omitempty"`
	// A list of email addresses to which notifications relating to approval
	//  requests should be sent. Notifications relating to a resource will be sent
	//  to all emails in the settings of ancestor resources of that resource. A
	//  maximum of 50 email addresses are allowed.
	// +kcc:proto:field=google.cloud.accessapproval.v1.AccessApprovalSettings.notification_emails
	NotificationEmails []string `json:"notificationEmails,omitempty"`

	// A list of Google Cloud Services for which the given resource has Access
	//  Approval enrolled. Access requests for the resource given by name against
	//  any of these services contained here will be required to have explicit
	//  approval. If name refers to an organization, enrollment can be done for
	//  individual services. If name refers to a folder or project, enrollment can
	//  only be done on an all or nothing basis.
	//
	//  If a cloud_product is repeated in this list, the first entry will be
	//  honored and all following entries will be discarded. A maximum of 10
	//  enrolled services will be enforced, to be expanded as the set of supported
	//  services is expanded.
	// +kcc:proto:field=google.cloud.accessapproval.v1.AccessApprovalSettings.enrolled_services
	EnrolledServices []EnrolledService `json:"enrolledServices,omitempty"`

	// The asymmetric crypto key version to use for signing approval requests.
	//  Empty active_key_version indicates that a Google-managed key should be used
	//  for signing. This property will be ignored if set by an ancestor of this
	//  resource, and new non-empty values may not be set.
	// +kcc:proto:field=google.cloud.accessapproval.v1.AccessApprovalSettings.active_key_version
	ActiveKeyVersionRef *kmsrefs.KMSCryptoKeyVersionRef `json:"activeKeyVersionRef,omitempty"`
}

// AccessApprovalSettingStatus defines the config connector machine state of AccessApprovalSetting
type AccessApprovalSettingStatus struct {
	/* Conditions represent the latest available observations of the
	   object's current state. */
	Conditions []v1alpha1.Condition `json:"conditions,omitempty"`

	// ObservedGeneration is the generation of the resource that was most recently observed by the Config Connector controller. If this is equal to metadata.generation, then that means that the current reported status reflects the most recent desired state of the resource.
	ObservedGeneration *int64 `json:"observedGeneration,omitempty"`

	// A unique specifier for the AccessApprovalSetting resource in GCP.
	ExternalRef *string `json:"externalRef,omitempty"`

	// ObservedState is the state of the resource as most recently observed in GCP.
	ObservedState *AccessApprovalSettingObservedState `json:"observedState,omitempty"`
}

// AccessApprovalSettingObservedState is the state of the AccessApprovalSetting resource as most recently observed in GCP.
// +kcc:observedstate:proto=google.cloud.accessapproval.v1.AccessApprovalSettings
type AccessApprovalSettingObservedState struct {
	// Output only. This field is read only (not settable via
	//  UpdateAccessApprovalSettings method). If the field is true, that
	//  indicates that at least one service is enrolled for Access Approval in one
	//  or more ancestors of the Project or Folder (this field will always be
	//  unset for the organization since organizations do not have ancestors).
	// +kcc:proto:field=google.cloud.accessapproval.v1.AccessApprovalSettings.enrolled_ancestor
	EnrolledAncestor *bool `json:"enrolledAncestor,omitempty"`

	// Output only. This field is read only (not settable via UpdateAccessApprovalSettings
	//  method). If the field is true, that indicates that an ancestor of this
	//  Project or Folder has set active_key_version (this field will always be
	//  unset for the organization since organizations do not have ancestors).
	// +kcc:proto:field=google.cloud.accessapproval.v1.AccessApprovalSettings.ancestor_has_active_key_version
	AncestorHasActiveKeyVersion *bool `json:"ancestorHasActiveKeyVersion,omitempty"`

	// Output only. This field is read only (not settable via UpdateAccessApprovalSettings
	//  method). If the field is true, that indicates that there is some
	//  configuration issue with the active_key_version configured at this level in
	//  the resource hierarchy (e.g. it doesn't exist or the Access Approval
	//  service account doesn't have the correct permissions on it, etc.) This key
	//  version is not necessarily the effective key version at this level, as key
	//  versions are inherited top-down.
	// +kcc:proto:field=google.cloud.accessapproval.v1.AccessApprovalSettings.invalid_key_version
	InvalidKeyVersion *bool `json:"invalidKeyVersion,omitempty"`
}

// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// +kubebuilder:resource:categories=gcp,shortName=gcpaccessapprovalsetting;gcpaccessapprovalsettings
// +kubebuilder:subresource:status
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/managed-by-kcc=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/system=true"
// +kubebuilder:printcolumn:name="Age",JSONPath=".metadata.creationTimestamp",type="date"
// +kubebuilder:printcolumn:name="Ready",JSONPath=".status.conditions[?(@.type=='Ready')].status",type="string",description="When 'True', the most recent reconcile of the resource succeeded"
// +kubebuilder:printcolumn:name="Status",JSONPath=".status.conditions[?(@.type=='Ready')].reason",type="string",description="The reason for the value in 'Ready'"
// +kubebuilder:printcolumn:name="Status Age",JSONPath=".status.conditions[?(@.type=='Ready')].lastTransitionTime",type="date",description="The last transition time for the value in 'Status'"

// AccessApprovalSetting is the Schema for the AccessApprovalSetting API
// +k8s:openapi-gen=true
type AccessApprovalSetting struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +required
	Spec   AccessApprovalSettingSpec   `json:"spec,omitempty"`
	Status AccessApprovalSettingStatus `json:"status,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// AccessApprovalSettingList contains a list of AccessApprovalSetting
type AccessApprovalSettingList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []AccessApprovalSetting `json:"items"`
}

func init() {
	SchemeBuilder.Register(&AccessApprovalSetting{}, &AccessApprovalSettingList{})
}
