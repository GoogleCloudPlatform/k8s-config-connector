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

// API sources for BigQueryModel, recorded by generate-types:
// +kcc:source:proto=https://github.com/googleapis/googleapis/blob/1765b559c42386788ff0c6412491277b4791107a/google/cloud/bigquery/v2/model.proto
// +kcc:source:service-docs=https://cloud.google.com/bigquery/
// +kcc:source:resource-docs=https://cloud.google.com/bigquery/docs/reference/rest/v2/models

package v1alpha1

import (
	bigqueryv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/bigquery/v1beta1"
	kmsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/kms/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var BigQueryModelGVK = GroupVersion.WithKind("BigQueryModel")

// BigQueryModelSpec defines the desired state of BigQueryModel
// +kcc:spec:proto=google.cloud.bigquery.v2.Model
// +kcc:required-from-proto
type BigQueryModelSpec struct {
	// The BigQueryDataset that this BigQueryModel belongs to.
	// +required
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="parentRef is immutable"
	ParentRef *bigqueryv1beta1.DatasetRef `json:"parentRef"`

	// The BigQueryModel name. If not given, the metadata.name will be used.
	ResourceID *string `json:"resourceID,omitempty"`

	// Optional. A user-friendly description of this model.
	// +kcc:proto:field=google.cloud.bigquery.v2.Model.description
	Description *string `json:"description,omitempty"`

	// Optional. A descriptive name for this model.
	// +kcc:proto:field=google.cloud.bigquery.v2.Model.friendly_name
	FriendlyName *string `json:"friendlyName,omitempty"`

	// The labels associated with this model. You can use these to organize
	//  and group your models. Label keys and values can be no longer
	//  than 63 characters, can only contain lowercase letters, numeric
	//  characters, underscores and dashes. International characters are allowed.
	//  Label values are optional. Label keys must start with a letter and each
	//  label in the list must have a different key.
	// +kcc:proto:field=google.cloud.bigquery.v2.Model.labels
	Labels map[string]string `json:"labels,omitempty"`

	// Optional. The time when this model expires, in milliseconds since the
	//  epoch. If not present, the model will persist indefinitely. Expired models
	//  will be deleted and their storage reclaimed.  The defaultTableExpirationMs
	//  property of the encapsulating dataset can be used to set a default
	//  expirationTime on newly created models.
	// +kcc:proto:field=google.cloud.bigquery.v2.Model.expiration_time
	ExpirationTime *int64 `json:"expirationTime,omitempty"`

	// Custom encryption configuration (e.g., Cloud KMS keys). This shows the
	//  encryption configuration of the model data while stored in BigQuery
	//  storage. This field can be used with PatchModel to update encryption key
	//  for an already encrypted model.
	// +kcc:proto:field=google.cloud.bigquery.v2.Model.encryption_configuration
	EncryptionConfiguration *EncryptionConfiguration `json:"encryptionConfiguration,omitempty"`

	// Information for all training runs in increasing order of start_time.
	// +kcc:proto:field=google.cloud.bigquery.v2.Model.training_runs
	TrainingRuns []Model_TrainingRun `json:"trainingRuns,omitempty"`
}

// +kcc:proto=google.cloud.bigquery.v2.EncryptionConfiguration
type EncryptionConfiguration struct {
	// Optional. Describes the Cloud KMS encryption key that will be used to
	//  protect destination BigQuery table. The name should be in the format
	//  `projects/{project_id}/locations/{location}/keyRings/{key_ring_id}/cryptoKeys/{key_id}`.
	// +kcc:proto:field=google.cloud.bigquery.v2.EncryptionConfiguration.kms_key_name
	KmsKeyRef *kmsv1beta1.KMSCryptoKeyRef `json:"kmsKeyRef,omitempty"`
}

// BigQueryModelStatus defines the config connector machine state of BigQueryModel
type BigQueryModelStatus struct {
	/* Conditions represent the latest available observations of the
	   object's current state. */
	Conditions []v1alpha1.Condition `json:"conditions,omitempty"`

	// ObservedGeneration is the generation of the resource that was most recently observed by the Config Connector controller. If this is equal to metadata.generation, then that means that the current reported status reflects the most recent desired state of the resource.
	ObservedGeneration *int64 `json:"observedGeneration,omitempty"`

	// A unique specifier for the BigQueryModel resource in GCP.
	ExternalRef *string `json:"externalRef,omitempty"`

	// ObservedState is the state of the resource as most recently observed in GCP.
	ObservedState *BigQueryModelObservedState `json:"observedState,omitempty"`
}

// BigQueryModelObservedState is the state of the BigQueryModel resource as most recently observed in GCP.
// +kcc:observedstate:proto=google.cloud.bigquery.v2.Model
type BigQueryModelObservedState struct {
	// Output only. A hash of this resource.
	// +kcc:proto:field=google.cloud.bigquery.v2.Model.etag
	Etag *string `json:"etag,omitempty"`

	// Output only. The time when this model was created, in millisecs since the
	//  epoch.
	// +kcc:proto:field=google.cloud.bigquery.v2.Model.creation_time
	CreationTime *int64 `json:"creationTime,omitempty"`

	// Output only. The time when this model was last modified, in millisecs since
	//  the epoch.
	// +kcc:proto:field=google.cloud.bigquery.v2.Model.last_modified_time
	LastModifiedTime *int64 `json:"lastModifiedTime,omitempty"`

	// Output only. The geographic location where the model resides. This value
	//  is inherited from the dataset.
	// +kcc:proto:field=google.cloud.bigquery.v2.Model.location
	Location *string `json:"location,omitempty"`

	// Output only. Type of the model resource.
	// +kcc:proto:field=google.cloud.bigquery.v2.Model.model_type
	ModelType *string `json:"modelType,omitempty"`

	// Information for all training runs in increasing order of start_time.
	// +kcc:proto:field=google.cloud.bigquery.v2.Model.training_runs
	TrainingRuns []Model_TrainingRunObservedState `json:"trainingRuns,omitempty"`

	// Output only. Input feature columns for the model inference. If the model is
	//  trained with TRANSFORM clause, these are the input of the TRANSFORM clause.
	// +kcc:proto:field=google.cloud.bigquery.v2.Model.feature_columns
	FeatureColumns []StandardSQLFieldObservedState `json:"featureColumns,omitempty"`

	// Output only. Label columns that were used to train this model.
	//  The output of the model will have a "predicted_" prefix to these columns.
	// +kcc:proto:field=google.cloud.bigquery.v2.Model.label_columns
	LabelColumns []StandardSQLFieldObservedState `json:"labelColumns,omitempty"`

	// Output only. This field will be populated if a TRANSFORM clause was used to
	//  train a model. TRANSFORM clause (if used) takes feature_columns as input
	//  and outputs transform_columns. transform_columns then are used to train the
	//  model.
	// +kcc:proto:field=google.cloud.bigquery.v2.Model.transform_columns
	TransformColumns []TransformColumnObservedState `json:"transformColumns,omitempty"`

	// Output only. All hyperparameter search spaces in this model.
	// +kcc:proto:field=google.cloud.bigquery.v2.Model.hparam_search_spaces
	HparamSearchSpaces *Model_HparamSearchSpaces `json:"hparamSearchSpaces,omitempty"`

	// Output only. The default trial_id to use in TVFs when the trial_id is not
	//  passed in. For single-objective [hyperparameter
	//  tuning](https://cloud.google.com/bigquery-ml/docs/reference/standard-sql/bigqueryml-syntax-hp-tuning-overview)
	//  models, this is the best trial ID. For multi-objective [hyperparameter
	//  tuning](https://cloud.google.com/bigquery-ml/docs/reference/standard-sql/bigqueryml-syntax-hp-tuning-overview)
	//  models, this is the smallest trial ID among all Pareto optimal trials.
	// +kcc:proto:field=google.cloud.bigquery.v2.Model.default_trial_id
	DefaultTrialID *int64 `json:"defaultTrialID,omitempty"`

	// Output only. Trials of a [hyperparameter
	//  tuning](https://cloud.google.com/bigquery-ml/docs/reference/standard-sql/bigqueryml-syntax-hp-tuning-overview)
	//  model sorted by trial_id.
	// +kcc:proto:field=google.cloud.bigquery.v2.Model.hparam_trials
	HparamTrials []Model_HparamTuningTrial `json:"hparamTrials,omitempty"`

	// Output only. For single-objective [hyperparameter
	//  tuning](https://cloud.google.com/bigquery-ml/docs/reference/standard-sql/bigqueryml-syntax-hp-tuning-overview)
	//  models, it only contains the best trial. For multi-objective
	//  [hyperparameter
	//  tuning](https://cloud.google.com/bigquery-ml/docs/reference/standard-sql/bigqueryml-syntax-hp-tuning-overview)
	//  models, it contains all Pareto optimal trials sorted by trial_id.
	// +kcc:proto:field=google.cloud.bigquery.v2.Model.optimal_trial_ids
	OptimalTrialIDs []int64 `json:"optimalTrialIDs,omitempty"`

	// Output only. Remote model info
	// +kcc:proto:field=google.cloud.bigquery.v2.Model.remote_model_info
	RemoteModelInfo *RemoteModelInfoObservedState `json:"remoteModelInfo,omitempty"`
}

// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// +kubebuilder:resource:categories=gcp,shortName=gcpbigquerymodel;gcpbigquerymodels
// +kubebuilder:subresource:status
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/managed-by-kcc=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/system=true"
// +kubebuilder:printcolumn:name="Age",JSONPath=".metadata.creationTimestamp",type="date"
// +kubebuilder:printcolumn:name="Ready",JSONPath=".status.conditions[?(@.type=='Ready')].status",type="string",description="When 'True', the most recent reconcile of the resource succeeded"
// +kubebuilder:printcolumn:name="Status",JSONPath=".status.conditions[?(@.type=='Ready')].reason",type="string",description="The reason for the value in 'Ready'"
// +kubebuilder:printcolumn:name="Status Age",JSONPath=".status.conditions[?(@.type=='Ready')].lastTransitionTime",type="date",description="The last transition time for the value in 'Status'"

// BigQueryModel is the Schema for the BigQueryModel API
// +k8s:openapi-gen=true
type BigQueryModel struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +required
	Spec   BigQueryModelSpec   `json:"spec,omitempty"`
	Status BigQueryModelStatus `json:"status,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// BigQueryModelList contains a list of BigQueryModel
type BigQueryModelList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []BigQueryModel `json:"items"`
}

func init() {
	SchemeBuilder.Register(&BigQueryModel{}, &BigQueryModelList{})
}

// +kcc:observedstate:proto=google.cloud.bigquery.v2.StandardSqlDataType
type StandardSQLDataTypeObservedState struct {
	// Required. The top level type of this field.
	//  Can be any GoogleSQL data type (e.g., "INT64", "DATE", "ARRAY").
	// +kcc:proto:field=google.cloud.bigquery.v2.StandardSqlDataType.type_kind
	TypeKind *string `json:"typeKind,omitempty"`

	// The type of the array's elements, if type_kind = "ARRAY".
	// +kcc:proto:field=google.cloud.bigquery.v2.StandardSqlDataType.array_element_type
	// +kubebuilder:validation:Schemaless
	// +kubebuilder:validation:XPreserveUnknownFields
	// +kubebuilder:validation:Type=object
	ArrayElementType *StandardSQLDataTypeObservedState `json:"arrayElementType,omitempty"`

	// The fields of this struct, in order, if type_kind = "STRUCT".
	// +kcc:proto:field=google.cloud.bigquery.v2.StandardSqlDataType.struct_type
	// +kubebuilder:validation:Schemaless
	// +kubebuilder:validation:XPreserveUnknownFields
	// +kubebuilder:validation:Type=object
	StructType *StandardSQLStructTypeObservedState `json:"structType,omitempty"`

	// The type of the range's elements, if type_kind = "RANGE".
	// +kcc:proto:field=google.cloud.bigquery.v2.StandardSqlDataType.range_element_type
	// +kubebuilder:validation:Schemaless
	// +kubebuilder:validation:XPreserveUnknownFields
	// +kubebuilder:validation:Type=object
	RangeElementType *StandardSQLDataTypeObservedState `json:"rangeElementType,omitempty"`
}

// +kcc:observedstate:proto=google.cloud.bigquery.v2.StandardSqlField
type StandardSQLFieldObservedState struct {
	// Optional. The name of this field. Can be absent for struct fields.
	// +kcc:proto:field=google.cloud.bigquery.v2.StandardSqlField.name
	Name *string `json:"name,omitempty"`

	// Optional. The type of this parameter. Absent if not explicitly specified
	//  (e.g., CREATE FUNCTION statement can omit the return type; in this case the
	//  output parameter does not have this "type" field).
	// +kcc:proto:field=google.cloud.bigquery.v2.StandardSqlField.type
	// +kubebuilder:validation:Schemaless
	// +kubebuilder:validation:XPreserveUnknownFields
	// +kubebuilder:validation:Type=object
	Type *StandardSQLDataTypeObservedState `json:"type,omitempty"`
}

// +kcc:observedstate:proto=google.cloud.bigquery.v2.TransformColumn
type TransformColumnObservedState struct {
	// Output only. Name of the column.
	// +kcc:proto:field=google.cloud.bigquery.v2.TransformColumn.name
	Name *string `json:"name,omitempty"`

	// Output only. Data type of the column after the transform.
	// +kcc:proto:field=google.cloud.bigquery.v2.TransformColumn.type
	// +kubebuilder:validation:Schemaless
	// +kubebuilder:validation:XPreserveUnknownFields
	// +kubebuilder:validation:Type=object
	Type *StandardSQLDataTypeObservedState `json:"type,omitempty"`

	// Output only. The SQL expression used in the column transform.
	// +kcc:proto:field=google.cloud.bigquery.v2.TransformColumn.transform_sql
	TransformSQL *string `json:"transformSQL,omitempty"`
}
