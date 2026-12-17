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

// API sources for ObservabilityBucket, recorded by generate-types:
// +kcc:source:proto=https://github.com/googleapis/googleapis/blob/9f84face29bd2b2333f1927a24512b9ff2d195bc/google/cloud/observability/v1/observability.proto
// +kcc:source:service-docs=https://cloud.google.com/stackdriver/docs/
// +kcc:source:resource-docs=https://docs.cloud.google.com/stackdriver/docs/reference/observability/api/rest/v1/projects.locations.buckets

package v1alpha1

import (
	parent "github.com/GoogleCloudPlatform/k8s-config-connector/apis/common/parent"
	kmsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/kms/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var ObservabilityBucketGVK = GroupVersion.WithKind("ObservabilityBucket")

// ObservabilityBucketSpec defines the desired state of ObservabilityBucket
// +kcc:spec:proto=google.cloud.observability.v1.Bucket
// +kcc:required-from-proto
type ObservabilityBucketSpec struct {
	*parent.ProjectAndLocationRef `json:",inline"`

	// The ObservabilityBucket name. If not given, the metadata.name will be used.
	ResourceID *string `json:"resourceID,omitempty"`

	// Optional. User friendly display name.
	// +kcc:proto:field=google.cloud.observability.v1.Bucket.display_name
	DisplayName *string `json:"displayName,omitempty"`

	// Optional. Description of the bucket.
	// +kcc:proto:field=google.cloud.observability.v1.Bucket.description
	Description *string `json:"description,omitempty"`

	// Optional. Settings for configuring CMEK on a bucket.
	// +kcc:proto:field=google.cloud.observability.v1.Bucket.cmek_settings
	CmekSettings *CmekSettings `json:"cmekSettings,omitempty"`
}

// +kcc:proto=google.cloud.observability.v1.CmekSettings
type CmekSettings struct {
	// Optional. The resource name for the configured Cloud KMS key. The format
	//  is:
	//
	//      projects/[PROJECT_ID]/locations/[LOCATION]/keyRings/[KEYRING]/cryptoKeys/[KEY]
	//
	//  For example:
	//
	//      projects/my-project/locations/us-central1/keyRings/my-ring/cryptoKeys/my-key
	// +kcc:proto:field=google.cloud.observability.v1.CmekSettings.kms_key
	KMSKeyRef *kmsv1beta1.KMSCryptoKeyRef `json:"kmsKeyRef,omitempty"`
}

// ObservabilityBucketStatus defines the config connector machine state of ObservabilityBucket
type ObservabilityBucketStatus struct {
	/* Conditions represent the latest available observations of the
	   object's current state. */
	Conditions []v1alpha1.Condition `json:"conditions,omitempty"`

	// ObservedGeneration is the generation of the resource that was most recently observed by the Config Connector controller. If this is equal to metadata.generation, then that means that the current reported status reflects the most recent desired state of the resource.
	ObservedGeneration *int64 `json:"observedGeneration,omitempty"`

	// A unique specifier for the ObservabilityBucket resource in GCP.
	ExternalRef *string `json:"externalRef,omitempty"`

	// ObservedState is the state of the resource as most recently observed in GCP.
	ObservedState *ObservabilityBucketObservedState `json:"observedState,omitempty"`
}

// ObservabilityBucketObservedState is the state of the ObservabilityBucket resource as most recently observed in GCP.
// +kcc:observedstate:proto=google.cloud.observability.v1.Bucket
type ObservabilityBucketObservedState struct {
	// Output only. Create timestamp.
	// +kcc:proto:field=google.cloud.observability.v1.Bucket.create_time
	CreateTime *string `json:"createTime,omitempty"`

	// Output only. Update timestamp.
	// +kcc:proto:field=google.cloud.observability.v1.Bucket.update_time
	UpdateTime *string `json:"updateTime,omitempty"`

	// Output only. Delete timestamp.
	// +kcc:proto:field=google.cloud.observability.v1.Bucket.delete_time
	DeleteTime *string `json:"deleteTime,omitempty"`

	// Output only. Timestamp when the bucket in soft-deleted state is purged.
	// +kcc:proto:field=google.cloud.observability.v1.Bucket.purge_time
	PurgeTime *string `json:"purgeTime,omitempty"`

	// Optional. Settings for configuring CMEK on a bucket.
	// +kcc:proto:field=google.cloud.observability.v1.Bucket.cmek_settings
	CmekSettings *CmekSettingsObservedState `json:"cmekSettings,omitempty"`
}

// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// +kubebuilder:resource:categories=gcp,shortName=gcpobservabilitybucket;gcpobservabilitybuckets
// +kubebuilder:subresource:status
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/managed-by-kcc=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/system=true"
// +kubebuilder:printcolumn:name="Age",JSONPath=".metadata.creationTimestamp",type="date"
// +kubebuilder:printcolumn:name="Ready",JSONPath=".status.conditions[?(@.type=='Ready')].status",type="string",description="When 'True', the most recent reconcile of the resource succeeded"
// +kubebuilder:printcolumn:name="Status",JSONPath=".status.conditions[?(@.type=='Ready')].reason",type="string",description="The reason for the value in 'Ready'"
// +kubebuilder:printcolumn:name="Status Age",JSONPath=".status.conditions[?(@.type=='Ready')].lastTransitionTime",type="date",description="The last transition time for the value in 'Status'"

// ObservabilityBucket is the Schema for the ObservabilityBucket API
// +k8s:openapi-gen=true
type ObservabilityBucket struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +required
	Spec   ObservabilityBucketSpec   `json:"spec,omitempty"`
	Status ObservabilityBucketStatus `json:"status,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// ObservabilityBucketList contains a list of ObservabilityBucket
type ObservabilityBucketList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []ObservabilityBucket `json:"items"`
}

func init() {
	SchemeBuilder.Register(&ObservabilityBucket{}, &ObservabilityBucketList{})
}
