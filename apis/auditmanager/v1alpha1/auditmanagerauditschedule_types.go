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

// API sources for AuditManagerAuditSchedule, recorded by generate-types:
// +kcc:source:proto=https://github.com/googleapis/googleapis/blob/1765b559c42386788ff0c6412491277b4791107a/google/cloud/auditmanager/v1/auditmanager.proto
// +kcc:source:service-docs=https://cloud.google.com/assured-workloads/docs/audit-manager

package v1alpha1

import (
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var AuditManagerAuditScheduleGVK = GroupVersion.WithKind("AuditManagerAuditSchedule")

// AuditManagerAuditScheduleSpec defines the desired state of AuditManagerAuditSchedule
// +kcc:spec:proto=google.cloud.auditmanager.v1.AuditSchedule
// +kcc:required-from-proto
// +kubebuilder:validation:XValidation:rule="(has(self.projectRef) ? 1 : 0) + (has(self.folderRef) ? 1 : 0) + (has(self.organizationRef) ? 1 : 0) == 1",message="Exactly one of projectRef, folderRef, or organizationRef must be specified."
type AuditManagerAuditScheduleSpec struct {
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

	// The AuditManagerAuditSchedule name. If not given, the metadata.name will be used.
	ResourceID *string `json:"resourceID,omitempty"`
	// Optional. Display name for the audit schedule.
	// +kcc:proto:field=google.cloud.auditmanager.v1.AuditSchedule.display_name
	DisplayName *string `json:"displayName,omitempty"`

	// Required. Cloud Storage bucket where Audit Manager can upload the audit
	//  report and evidence. The format is `gs://{bucket_name}`.
	// +kcc:proto:field=google.cloud.auditmanager.v1.AuditSchedule.gcs_uri
	// +required
	GCSURI *string `json:"gcsURI,omitempty"`

	// Required. Framework (set of controls) that the audit scope report is
	//  generated against. For example, `NIST_800_53`.
	// +kcc:proto:field=google.cloud.auditmanager.v1.AuditSchedule.compliance_framework
	// +required
	ComplianceFramework *string `json:"complianceFramework,omitempty"`

	// Required. Format for the audit report.
	// +kcc:proto:field=google.cloud.auditmanager.v1.AuditSchedule.report_format
	// +required
	ReportFormat *string `json:"reportFormat,omitempty"`

	// Required. Configuration that defines when and how often audit runs are
	//  automatically triggered for this schedule.
	// +kcc:proto:field=google.cloud.auditmanager.v1.AuditSchedule.schedule_config
	// +required
	ScheduleConfig *ScheduleConfig `json:"scheduleConfig,omitempty"`

	// Optional. State of the audit schedule. While most states are managed by the
	//  system, you can use
	//  [UpdateAuditSchedule][google.cloud.auditmanager.v1.AuditManager.UpdateAuditSchedule]
	//  to start, pause, or delete the schedule.
	// +kcc:proto:field=google.cloud.auditmanager.v1.AuditSchedule.state
	State *string `json:"state,omitempty"`

	// Optional. Maps dynamic parameter overrides by Cloud Control resource name
	//  at execution time. For example,
	//  `{"organizations/123/locations/global/cloudControls/control-1":
	//  {parameters: [...]}}`
	// +kcc:proto:field=google.cloud.auditmanager.v1.AuditSchedule.parameter_overrides
	ParameterOverrides map[string]ParameterOverrides `json:"parameterOverrides,omitempty"`

	// Optional. Formats in which to export each scheduled audit report, in
	//  addition to the ODF report. Each format can be listed only once.
	// +kcc:proto:field=google.cloud.auditmanager.v1.AuditSchedule.report_export_formats
	ReportExportFormats []string `json:"reportExportFormats,omitempty"`
}

// AuditManagerAuditScheduleStatus defines the config connector machine state of AuditManagerAuditSchedule
type AuditManagerAuditScheduleStatus struct {
	/* Conditions represent the latest available observations of the
	   object's current state. */
	Conditions []v1alpha1.Condition `json:"conditions,omitempty"`

	// ObservedGeneration is the generation of the resource that was most recently observed by the Config Connector controller. If this is equal to metadata.generation, then that means that the current reported status reflects the most recent desired state of the resource.
	ObservedGeneration *int64 `json:"observedGeneration,omitempty"`

	// A unique specifier for the AuditManagerAuditSchedule resource in GCP.
	ExternalRef *string `json:"externalRef,omitempty"`

	// ObservedState is the state of the resource as most recently observed in GCP.
	ObservedState *AuditManagerAuditScheduleObservedState `json:"observedState,omitempty"`
}

// AuditManagerAuditScheduleObservedState is the state of the AuditManagerAuditSchedule resource as most recently observed in GCP.
// +kcc:observedstate:proto=google.cloud.auditmanager.v1.AuditSchedule
type AuditManagerAuditScheduleObservedState struct {
	// Output only. Timestamp when the schedule was created.
	// +kcc:proto:field=google.cloud.auditmanager.v1.AuditSchedule.create_time
	CreateTime *string `json:"createTime,omitempty"`

	// Output only. Timestamp when the schedule was last updated.
	// +kcc:proto:field=google.cloud.auditmanager.v1.AuditSchedule.update_time
	UpdateTime *string `json:"updateTime,omitempty"`

	// Output only. Calculated timestamp for the next scheduled run.
	// +kcc:proto:field=google.cloud.auditmanager.v1.AuditSchedule.next_run_time
	NextRunTime *string `json:"nextRunTime,omitempty"`

	// Output only. Timestamp when the audit run was last triggered.
	// +kcc:proto:field=google.cloud.auditmanager.v1.AuditSchedule.last_trigger_time
	LastTriggerTime *string `json:"lastTriggerTime,omitempty"`

	// Output only. Describes the error if the schedule is in an error state.
	// +kcc:proto:field=google.cloud.auditmanager.v1.AuditSchedule.error_message
	ErrorMessage *string `json:"errorMessage,omitempty"`
}

// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// +kubebuilder:resource:categories=gcp,shortName=gcpauditmanagerauditschedule;gcpauditmanagerauditschedules
// +kubebuilder:subresource:status
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/managed-by-kcc=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/system=true"
// +kubebuilder:printcolumn:name="Age",JSONPath=".metadata.creationTimestamp",type="date"
// +kubebuilder:printcolumn:name="Ready",JSONPath=".status.conditions[?(@.type=='Ready')].status",type="string",description="When 'True', the most recent reconcile of the resource succeeded"
// +kubebuilder:printcolumn:name="Status",JSONPath=".status.conditions[?(@.type=='Ready')].reason",type="string",description="The reason for the value in 'Ready'"
// +kubebuilder:printcolumn:name="Status Age",JSONPath=".status.conditions[?(@.type=='Ready')].lastTransitionTime",type="date",description="The last transition time for the value in 'Status'"

// AuditManagerAuditSchedule is the Schema for the AuditManagerAuditSchedule API
// +k8s:openapi-gen=true
type AuditManagerAuditSchedule struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +required
	Spec   AuditManagerAuditScheduleSpec   `json:"spec,omitempty"`
	Status AuditManagerAuditScheduleStatus `json:"status,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// AuditManagerAuditScheduleList contains a list of AuditManagerAuditSchedule
type AuditManagerAuditScheduleList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []AuditManagerAuditSchedule `json:"items"`
}

func init() {
	SchemeBuilder.Register(&AuditManagerAuditSchedule{}, &AuditManagerAuditScheduleList{})
}

// +kcc:proto=google.cloud.auditmanager.v1.ParamValue
type ParamValue struct {
	// Optional. A string value.
	// +kcc:proto:field=google.cloud.auditmanager.v1.ParamValue.string_value
	StringValue *string `json:"stringValue,omitempty"`

	// Optional. A boolean value.
	// +kcc:proto:field=google.cloud.auditmanager.v1.ParamValue.bool_value
	BoolValue *bool `json:"boolValue,omitempty"`

	// Optional. A repeated string.
	// +kcc:proto:field=google.cloud.auditmanager.v1.ParamValue.string_list_value
	StringListValue *StringList `json:"stringListValue,omitempty"`

	// Optional. A double value.
	// +kcc:proto:field=google.cloud.auditmanager.v1.ParamValue.number_value
	NumberValue *float64 `json:"numberValue,omitempty"`

	// Optional. Sub-parameter values.
	// +kcc:proto:field=google.cloud.auditmanager.v1.ParamValue.oneof_value
	OneofValue *Parameter `json:"oneofValue,omitempty"`
}

// +kcc:proto=google.cloud.auditmanager.v1.Parameter
type Parameter struct {
	// Required. The name or key of the parameter.
	// +kcc:proto:field=google.cloud.auditmanager.v1.Parameter.name
	// +required
	Name *string `json:"name,omitempty"`

	// Required. The value of the parameter.
	// +kcc:proto:field=google.cloud.auditmanager.v1.Parameter.parameter_value
	// +kubebuilder:validation:Schemaless
	// +kubebuilder:pruning:PreserveUnknownFields
	// +kubebuilder:validation:XPreserveUnknownFields
	// +kubebuilder:validation:Type=object
	// +required
	ParameterValue *ParamValue `json:"parameterValue,omitempty"`
}
