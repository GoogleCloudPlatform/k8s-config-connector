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

// API sources for BackupDRDataSource, recorded by generate-types:
// +kcc:source:proto=https://github.com/googleapis/googleapis/blob/1765b559c42386788ff0c6412491277b4791107a/google/cloud/backupdr/v1/backupvault.proto
// +kcc:source:service-docs=https://cloud.google.com/backup-disaster-recovery
// +kcc:source:resource-docs=https://docs.cloud.google.com/backup-disaster-recovery/docs/reference/rest/v1/projects.locations.backupVaults.dataSources

package v1alpha1

import (
	backupdrv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/backupdr/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// BackupDRDataSourceSpec defines the desired state of BackupDRDataSource
// +kcc:spec:proto=google.cloud.backupdr.v1.DataSource
// +kcc:required-from-proto
type BackupDRDataSourceSpec struct {
	// The BackupDRBackupVault this BackupDRDataSource is created under.
	// +required
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="parentRef is immutable"
	ParentRef *backupdrv1beta1.BackupVaultRef `json:"parentRef"`

	// The BackupDRDataSource name. If not given, the metadata.name will be used.
	ResourceID *string `json:"resourceID,omitempty"`

	// Optional. Resource labels to represent user provided metadata.
	//  No labels currently defined:
	// +kcc:proto:field=google.cloud.backupdr.v1.DataSource.labels
	Labels map[string]string `json:"labels,omitempty"`

	// Number of backups in the data source.
	// +kcc:proto:field=google.cloud.backupdr.v1.DataSource.backup_count
	BackupCount *int64 `json:"backupCount,omitempty"`

	// The number of bytes (metadata and data) stored in this datasource.
	// +kcc:proto:field=google.cloud.backupdr.v1.DataSource.total_stored_bytes
	TotalStoredBytes *int64 `json:"totalStoredBytes,omitempty"`

	// The backed up resource is a Google Cloud resource.
	//  The word 'DataSource' was included in the names to indicate that this is
	//  the representation of the Google Cloud resource used within the
	//  DataSource object.
	// +kcc:proto:field=google.cloud.backupdr.v1.DataSource.data_source_gcp_resource
	DataSourceGcpResource *DataSourceGcpResource `json:"dataSourceGcpResource,omitempty"`

	// The backed up resource is a backup appliance application.
	// +kcc:proto:field=google.cloud.backupdr.v1.DataSource.data_source_backup_appliance_application
	DataSourceBackupApplianceApplication *DataSourceBackupApplianceApplication `json:"dataSourceBackupApplianceApplication,omitempty"`
}

// BackupDRDataSourceStatus defines the config connector machine state of BackupDRDataSource
type BackupDRDataSourceStatus struct {
	/* Conditions represent the latest available observations of the
	   object's current state. */
	Conditions []v1alpha1.Condition `json:"conditions,omitempty"`

	// ObservedGeneration is the generation of the resource that was most recently observed by the Config Connector controller. If this is equal to metadata.generation, then that means that the current reported status reflects the most recent desired state of the resource.
	ObservedGeneration *int64 `json:"observedGeneration,omitempty"`

	// A unique specifier for the BackupDRDataSource resource in GCP.
	ExternalRef *string `json:"externalRef,omitempty"`

	// ObservedState is the state of the resource as most recently observed in GCP.
	ObservedState *BackupDRDataSourceObservedState `json:"observedState,omitempty"`
}

// BackupDRDataSourceObservedState is the state of the BackupDRDataSource resource as most recently observed in GCP.
// +kcc:observedstate:proto=google.cloud.backupdr.v1.DataSource
type BackupDRDataSourceObservedState struct {
	// Server specified ETag for the DataSource resource to prevent
	//  simultaneous updates from overwriting each other.
	// +kcc:proto:field=google.cloud.backupdr.v1.DataSource.etag
	Etag *string `json:"etag,omitempty"`

	// Output only. The DataSource resource instance state.
	// +kcc:proto:field=google.cloud.backupdr.v1.DataSource.state
	State *string `json:"state,omitempty"`

	// Output only. The time when the instance was created.
	// +kcc:proto:field=google.cloud.backupdr.v1.DataSource.create_time
	CreateTime *string `json:"createTime,omitempty"`

	// Output only. The time when the instance was updated.
	// +kcc:proto:field=google.cloud.backupdr.v1.DataSource.update_time
	UpdateTime *string `json:"updateTime,omitempty"`

	// Output only. The backup configuration state.
	// +kcc:proto:field=google.cloud.backupdr.v1.DataSource.config_state
	ConfigState *string `json:"configState,omitempty"`

	// Output only. Details of how the resource is configured for backup.
	// +kcc:proto:field=google.cloud.backupdr.v1.DataSource.backup_config_info
	BackupConfigInfo *BackupConfigInfoObservedState `json:"backupConfigInfo,omitempty"`

	// The backed up resource is a Google Cloud resource.
	//  The word 'DataSource' was included in the names to indicate that this is
	//  the representation of the Google Cloud resource used within the
	//  DataSource object.
	// +kcc:proto:field=google.cloud.backupdr.v1.DataSource.data_source_gcp_resource
	DataSourceGcpResource *DataSourceGcpResourceObservedState `json:"dataSourceGcpResource,omitempty"`

	// Output only. This field is set to true if the backup is blocked by vault
	//  access restriction.
	// +kcc:proto:field=google.cloud.backupdr.v1.DataSource.backup_blocked_by_vault_access_restriction
	BackupBlockedByVaultAccessRestriction *bool `json:"backupBlockedByVaultAccessRestriction,omitempty"`
}

// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// +kubebuilder:resource:categories=gcp,shortName=gcpbackupdrdatasource;gcpbackupdrdatasources
// +kubebuilder:subresource:status
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/managed-by-kcc=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/system=true"
// +kubebuilder:printcolumn:name="Age",JSONPath=".metadata.creationTimestamp",type="date"
// +kubebuilder:printcolumn:name="Ready",JSONPath=".status.conditions[?(@.type=='Ready')].status",type="string",description="When 'True', the most recent reconcile of the resource succeeded"
// +kubebuilder:printcolumn:name="Status",JSONPath=".status.conditions[?(@.type=='Ready')].reason",type="string",description="The reason for the value in 'Ready'"
// +kubebuilder:printcolumn:name="Status Age",JSONPath=".status.conditions[?(@.type=='Ready')].lastTransitionTime",type="date",description="The last transition time for the value in 'Status'"

// BackupDRDataSource is the Schema for the BackupDRDataSource API
// +k8s:openapi-gen=true
type BackupDRDataSource struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +required
	Spec   BackupDRDataSourceSpec   `json:"spec,omitempty"`
	Status BackupDRDataSourceStatus `json:"status,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// BackupDRDataSourceList contains a list of BackupDRDataSource
type BackupDRDataSourceList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []BackupDRDataSource `json:"items"`
}

func init() {
	SchemeBuilder.Register(&BackupDRDataSource{}, &BackupDRDataSourceList{})
}
