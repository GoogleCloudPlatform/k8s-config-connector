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

// API sources for BackupDRRestoreVerificationPlanAssociation, recorded by generate-types:
// +kcc:source:proto=https://github.com/GoogleCloudPlatform/k8s-config-connector/blob/master/mockgcp/apis/google/cloud/backupdr/v1/restore_verification_plan_association.proto
// +kcc:source:service-docs=https://cloud.google.com/backup-disaster-recovery
// +kcc:guess=source-link reason=verify-resource-docs-link
// +kcc:source:resource-docs=https://docs.cloud.google.com/backup-disaster-recovery/docs/reference/rest/v1/projects.locations.restoreVerificationPlans.associations

package v1alpha1

import (
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var BackupDRRestoreVerificationPlanAssociationGVK = GroupVersion.WithKind("BackupDRRestoreVerificationPlanAssociation")

// BackupDRRestoreVerificationPlanAssociationSpec defines the desired state of BackupDRRestoreVerificationPlanAssociation
// +kcc:spec:proto=google.cloud.backupdr.v1.RestoreVerificationPlanAssociation
// +kcc:required-from-proto
type BackupDRRestoreVerificationPlanAssociationSpec struct {
	// The project that this resource belongs to.
	ProjectRef *refsv1beta1.ProjectRef `json:"projectRef"`

	// The location of this resource.
	Location *string `json:"location"`

	// A reference to the projects/{project}/locations/{location}/restoreVerificationPlans/{restore_verification_plan} this resource belongs to.
	// +kcc:guess
	// RestoreVerificationPlanRef *BackupDRRestoreVerificationPlanRef `json:"restoreVerificationPlanRef,omitempty"`

	// The BackupDRRestoreVerificationPlanAssociation name. If not given, the metadata.name will be used.
	ResourceID *string `json:"resourceID,omitempty"`
	// Optional. The description of the `RestoreVerificationPlanAssociation`
	//  resource.
	// +kcc:proto:field=google.cloud.backupdr.v1.RestoreVerificationPlanAssociation.description
	Description *string `json:"description,omitempty"`

	// Required. Immutable. The type of the Google Cloud resource (e.g.,
	//  `compute.googleapis.com/Instance`, `sqladmin.googleapis.com/Instance`).
	// +kcc:proto:field=google.cloud.backupdr.v1.RestoreVerificationPlanAssociation.resource_type
	// +required
	ResourceType *string `json:"resourceType,omitempty"`

	// Required. Immutable. The canonical name of the RestoreTemplate to
	//  trigger.
	// +kcc:proto:field=google.cloud.backupdr.v1.RestoreVerificationPlanAssociation.restore_template
	// +required
	RestoreTemplate *string `json:"restoreTemplate,omitempty"`

	// Optional. User-defined labels.
	// +kcc:proto:field=google.cloud.backupdr.v1.RestoreVerificationPlanAssociation.labels
	Labels map[string]string `json:"labels,omitempty"`
}

// BackupDRRestoreVerificationPlanAssociationStatus defines the config connector machine state of BackupDRRestoreVerificationPlanAssociation
type BackupDRRestoreVerificationPlanAssociationStatus struct {
	/* Conditions represent the latest available observations of the
	   object's current state. */
	Conditions []v1alpha1.Condition `json:"conditions,omitempty"`

	// ObservedGeneration is the generation of the resource that was most recently observed by the Config Connector controller. If this is equal to metadata.generation, then that means that the current reported status reflects the most recent desired state of the resource.
	ObservedGeneration *int64 `json:"observedGeneration,omitempty"`

	// A unique specifier for the BackupDRRestoreVerificationPlanAssociation resource in GCP.
	ExternalRef *string `json:"externalRef,omitempty"`

	// ObservedState is the state of the resource as most recently observed in GCP.
	ObservedState *BackupDRRestoreVerificationPlanAssociationObservedState `json:"observedState,omitempty"`
}

// BackupDRRestoreVerificationPlanAssociationObservedState is the state of the BackupDRRestoreVerificationPlanAssociation resource as most recently observed in GCP.
// +kcc:observedstate:proto=google.cloud.backupdr.v1.RestoreVerificationPlanAssociation
type BackupDRRestoreVerificationPlanAssociationObservedState struct {
	// Output only. The time when the association was created.
	// +kcc:proto:field=google.cloud.backupdr.v1.RestoreVerificationPlanAssociation.create_time
	CreateTime *string `json:"createTime,omitempty"`

	// Output only. The time when the association was updated.
	// +kcc:proto:field=google.cloud.backupdr.v1.RestoreVerificationPlanAssociation.update_time
	UpdateTime *string `json:"updateTime,omitempty"`

	// Output only. The `State` for the `RestoreVerificationPlanAssociation`.
	// +kcc:proto:field=google.cloud.backupdr.v1.RestoreVerificationPlanAssociation.state
	State *string `json:"state,omitempty"`

	// Output only. Results of the most recent automated restore initiation
	//  and the next scheduled execution time.
	// +kcc:proto:field=google.cloud.backupdr.v1.RestoreVerificationPlanAssociation.trigger_summary
	TriggerSummary *TriggerSummaryObservedState `json:"triggerSummary,omitempty"`
}

// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// +kubebuilder:resource:categories=gcp,shortName=gcpbackupdrrestoreverificationplanassociation;gcpbackupdrrestoreverificationplanassociations
// +kubebuilder:subresource:status
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/managed-by-kcc=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/system=true"
// +kubebuilder:printcolumn:name="Age",JSONPath=".metadata.creationTimestamp",type="date"
// +kubebuilder:printcolumn:name="Ready",JSONPath=".status.conditions[?(@.type=='Ready')].status",type="string",description="When 'True', the most recent reconcile of the resource succeeded"
// +kubebuilder:printcolumn:name="Status",JSONPath=".status.conditions[?(@.type=='Ready')].reason",type="string",description="The reason for the value in 'Ready'"
// +kubebuilder:printcolumn:name="Status Age",JSONPath=".status.conditions[?(@.type=='Ready')].lastTransitionTime",type="date",description="The last transition time for the value in 'Status'"

// BackupDRRestoreVerificationPlanAssociation is the Schema for the BackupDRRestoreVerificationPlanAssociation API
// +k8s:openapi-gen=true
type BackupDRRestoreVerificationPlanAssociation struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +required
	Spec   BackupDRRestoreVerificationPlanAssociationSpec   `json:"spec,omitempty"`
	Status BackupDRRestoreVerificationPlanAssociationStatus `json:"status,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// BackupDRRestoreVerificationPlanAssociationList contains a list of BackupDRRestoreVerificationPlanAssociation
type BackupDRRestoreVerificationPlanAssociationList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []BackupDRRestoreVerificationPlanAssociation `json:"items"`
}

func init() {
	SchemeBuilder.Register(&BackupDRRestoreVerificationPlanAssociation{}, &BackupDRRestoreVerificationPlanAssociationList{})
}
