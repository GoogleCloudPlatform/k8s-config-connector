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

// API sources for SecretManagerBackup, recorded by generate-types:
// +kcc:source:proto=https://github.com/googleapis/googleapis/blob/1765b559c42386788ff0c6412491277b4791107a/google/cloud/secretmanager/v1/operations_service.proto
// +kcc:source:service-docs=https://cloud.google.com/secret-manager/
// +kcc:guess=source-link reason=verify-resource-docs-link
// +kcc:source:resource-docs=https://docs.cloud.google.com/secret-manager/docs/reference/rest/v1/projects.locations.backups

package v1alpha1

import (
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var SecretManagerBackupGVK = GroupVersion.WithKind("SecretManagerBackup")

// SecretManagerBackupSpec defines the desired state of SecretManagerBackup
// +kcc:spec:proto=google.cloud.secretmanager.v1.Backup
// +kcc:required-from-proto
type SecretManagerBackupSpec struct {
	// The project that this resource belongs to.
	ProjectRef *refsv1beta1.ProjectRef `json:"projectRef"`

	// The location of this resource.
	Location *string `json:"location"`

	// The SecretManagerBackup name. If not given, the metadata.name will be used.
	ResourceID *string `json:"resourceID,omitempty"`
	// Required. Immutable. Resource name of the
	//  [Secret][google.cloud.secretmanager.v1.Secret] that this backup is for. The
	//  source [Secret][google.cloud.secretmanager.v1.Secret] can be in a different
	//  region than the [Backup][google.cloud.secretmanager.v1.Backup]. This field
	//  is immutable after creation. Formats:
	//  - `projects/{project}/locations/{location}/secrets/{secret}` (for regional
	//  secrets)
	//  - `projects/{project}/secrets/{secret}` (for global secrets)
	// +kcc:proto:field=google.cloud.secretmanager.v1.Backup.source_secret
	// +required
	SourceSecret *string `json:"sourceSecret,omitempty"`

	// Optional. Labels with user-defined metadata.
	// +kcc:proto:field=google.cloud.secretmanager.v1.Backup.labels
	Labels map[string]string `json:"labels,omitempty"`

	// Optional. Used for optimistic concurrency control as a way to help prevent
	//  simultaneous updates of a backup from overwriting each other.
	// +kcc:proto:field=google.cloud.secretmanager.v1.Backup.etag
	Etag *string `json:"etag,omitempty"`
}

// SecretManagerBackupStatus defines the config connector machine state of SecretManagerBackup
type SecretManagerBackupStatus struct {
	/* Conditions represent the latest available observations of the
	   object's current state. */
	Conditions []v1alpha1.Condition `json:"conditions,omitempty"`

	// ObservedGeneration is the generation of the resource that was most recently observed by the Config Connector controller. If this is equal to metadata.generation, then that means that the current reported status reflects the most recent desired state of the resource.
	ObservedGeneration *int64 `json:"observedGeneration,omitempty"`

	// A unique specifier for the SecretManagerBackup resource in GCP.
	ExternalRef *string `json:"externalRef,omitempty"`

	// ObservedState is the state of the resource as most recently observed in GCP.
	ObservedState *SecretManagerBackupObservedState `json:"observedState,omitempty"`
}

// SecretManagerBackupObservedState is the state of the SecretManagerBackup resource as most recently observed in GCP.
// +kcc:observedstate:proto=google.cloud.secretmanager.v1.Backup
type SecretManagerBackupObservedState struct {
	// Output only. Time at which the backup resource was created.
	// +kcc:proto:field=google.cloud.secretmanager.v1.Backup.create_time
	CreateTime *string `json:"createTime,omitempty"`

	// Output only. Time at which the backup resource was last updated.
	// +kcc:proto:field=google.cloud.secretmanager.v1.Backup.update_time
	UpdateTime *string `json:"updateTime,omitempty"`

	// Output only. Creation time of the source
	//  [Secret][google.cloud.secretmanager.v1.Secret] at the moment the backup was
	//  initiated.
	// +kcc:proto:field=google.cloud.secretmanager.v1.Backup.source_secret_create_time
	SourceSecretCreateTime *string `json:"sourceSecretCreateTime,omitempty"`

	// Output only. Number of non-destroyed secret versions contained in this
	//  backup.
	// +kcc:proto:field=google.cloud.secretmanager.v1.Backup.version_count
	VersionCount *int32 `json:"versionCount,omitempty"`

	// Output only. Current state of the Backup.
	// +kcc:proto:field=google.cloud.secretmanager.v1.Backup.state
	State *string `json:"state,omitempty"`
}

// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// +kubebuilder:resource:categories=gcp,shortName=gcpsecretmanagerbackup;gcpsecretmanagerbackups
// +kubebuilder:subresource:status
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/managed-by-kcc=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/system=true"
// +kubebuilder:printcolumn:name="Age",JSONPath=".metadata.creationTimestamp",type="date"
// +kubebuilder:printcolumn:name="Ready",JSONPath=".status.conditions[?(@.type=='Ready')].status",type="string",description="When 'True', the most recent reconcile of the resource succeeded"
// +kubebuilder:printcolumn:name="Status",JSONPath=".status.conditions[?(@.type=='Ready')].reason",type="string",description="The reason for the value in 'Ready'"
// +kubebuilder:printcolumn:name="Status Age",JSONPath=".status.conditions[?(@.type=='Ready')].lastTransitionTime",type="date",description="The last transition time for the value in 'Status'"

// SecretManagerBackup is the Schema for the SecretManagerBackup API
// +k8s:openapi-gen=true
type SecretManagerBackup struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +required
	Spec   SecretManagerBackupSpec   `json:"spec,omitempty"`
	Status SecretManagerBackupStatus `json:"status,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// SecretManagerBackupList contains a list of SecretManagerBackup
type SecretManagerBackupList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []SecretManagerBackup `json:"items"`
}

func init() {
	SchemeBuilder.Register(&SecretManagerBackup{}, &SecretManagerBackupList{})
}
