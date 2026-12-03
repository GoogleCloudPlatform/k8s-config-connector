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

// API sources for LustreInstance, recorded by generate-types:
// +kcc:source:proto=https://github.com/GoogleCloudPlatform/k8s-config-connector/blob/master/mockgcp/apis/google/cloud/lustre/v1/instance.proto
// +kcc:source:service-docs=https://cloud.google.com/managed-lustre/docs
// +kcc:source:resource-docs=https://docs.cloud.google.com/managed-lustre/docs/reference/rest/v1/projects.locations.instances

package v1alpha1

import (
	parent "github.com/GoogleCloudPlatform/k8s-config-connector/apis/common/parent"
	computerefs "github.com/GoogleCloudPlatform/k8s-config-connector/apis/compute/refs"
	computev1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/compute/v1beta1"
	kmsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/kms/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var LustreInstanceGVK = GroupVersion.WithKind("LustreInstance")

// LustreInstanceSpec defines the desired state of LustreInstance
// +kcc:spec:proto=google.cloud.lustre.v1.Instance
// +kcc:required-from-proto
type LustreInstanceSpec struct {
	*parent.ProjectAndLocationRef `json:",inline"`

	// The LustreInstance name. If not given, the metadata.name will be used.
	ResourceID *string `json:"resourceID,omitempty"`

	// Required. Immutable. The filesystem name for this instance. This name is
	//  used by client-side tools, including when mounting the instance. Must be
	//  eight characters or less and can only contain letters and numbers.
	// +kcc:proto:field=google.cloud.lustre.v1.Instance.filesystem
	// +required
	Filesystem *string `json:"filesystem,omitempty"`

	// Required. The storage capacity of the instance in gibibytes (GiB). Allowed
	//  values depend on the `perUnitStorageThroughput`. See [Performance
	//  tiers](https://docs.cloud.google.com/managed-lustre/docs/performance-tiers)
	//  for specific minimums, maximums, and step sizes for each performance tier.
	// +kcc:proto:field=google.cloud.lustre.v1.Instance.capacity_gib
	// +required
	CapacityGib *int64 `json:"capacityGib,omitempty"`

	// Required. Immutable. The VPC network to which the instance is connected.
	// +kcc:proto:field=google.cloud.lustre.v1.Instance.network
	// +required
	NetworkRef *computerefs.ComputeNetworkRef `json:"networkRef,omitempty"`

	// Optional. A user-readable description of the instance.
	// +kcc:proto:field=google.cloud.lustre.v1.Instance.description
	Description *string `json:"description,omitempty"`

	// Optional. The throughput of the instance in MBps per TiB. Valid values are
	//  0, 125, 250, 500, 1000. See [Performance
	//  tiers](https://docs.cloud.google.com/managed-lustre/docs/performance-tiers)
	//  for more information.
	//
	//  If the instance is using the Dynamic tier, this field must not be set or
	//  must be set to zero.
	// +kcc:proto:field=google.cloud.lustre.v1.Instance.per_unit_storage_throughput
	PerUnitStorageThroughput *int64 `json:"perUnitStorageThroughput,omitempty"`

	// Optional. Immutable. The Cloud KMS key to use for data encryption.
	//  If not set, the instance will use Google-managed encryption keys.
	//  If set, the instance will use customer-managed encryption keys.
	//  The key must be in the same region as the instance.
	// +kcc:proto:field=google.cloud.lustre.v1.Instance.kms_key
	KMSKeyRef *kmsv1beta1.KMSCryptoKeyRef `json:"kmsKeyRef,omitempty"`

	// Optional. The placement policy for the instance.
	// +kcc:proto:field=google.cloud.lustre.v1.Instance.placement_policy
	PlacementPolicyRef *computev1beta1.ComputeResourcePolicyRef `json:"placementPolicyRef,omitempty"`

	// Optional. The access rules options for the instance.
	// +kcc:proto:field=google.cloud.lustre.v1.Instance.access_rules_options
	AccessRulesOptions *AccessRulesOptions `json:"accessRulesOptions,omitempty"`

	// Optional. The maintenance policy for the instance to determine when to
	//  allow or exclude the instance from maintenance updates.
	// +kcc:proto:field=google.cloud.lustre.v1.Instance.maintenance_policy
	MaintenancePolicy *MaintenancePolicy `json:"maintenancePolicy,omitempty"`

	// Optional. Immutable. Specifies whether the instance is on the Dynamic tier.
	//  See [Performance
	//  tiers](https://docs.cloud.google.com/managed-lustre/docs/performance-tiers)
	//  for more information.
	// +kcc:proto:field=google.cloud.lustre.v1.Instance.dynamic_tier_options
	DynamicTierOptions *DynamicTierOptions `json:"dynamicTierOptions,omitempty"`

	// Optional. The target version of the instance. Setting this field triggers a
	//  self-service update to the specified version.
	//  Format: `Lustre_YYYYMMDD.NN_pXX` or `latest`
	// +kcc:proto:field=google.cloud.lustre.v1.Instance.target_version
	TargetVersion *string `json:"targetVersion,omitempty"`
}

// LustreInstanceStatus defines the config connector machine state of LustreInstance
type LustreInstanceStatus struct {
	/* Conditions represent the latest available observations of the
	   object's current state. */
	Conditions []v1alpha1.Condition `json:"conditions,omitempty"`

	// ObservedGeneration is the generation of the resource that was most recently observed by the Config Connector controller. If this is equal to metadata.generation, then that means that the current reported status reflects the most recent desired state of the resource.
	ObservedGeneration *int64 `json:"observedGeneration,omitempty"`

	// A unique specifier for the LustreInstance resource in GCP.
	ExternalRef *string `json:"externalRef,omitempty"`

	// ObservedState is the state of the resource as most recently observed in GCP.
	ObservedState *LustreInstanceObservedState `json:"observedState,omitempty"`
}

// LustreInstanceObservedState is the state of the LustreInstance resource as most recently observed in GCP.
// +kcc:observedstate:proto=google.cloud.lustre.v1.Instance
type LustreInstanceObservedState struct {
	// Output only. The state of the instance.
	// +kcc:proto:field=google.cloud.lustre.v1.Instance.state
	State *string `json:"state,omitempty"`

	// Output only. Mount point of the instance in the format
	//  `IP_ADDRESS@tcp:/FILESYSTEM`.
	// +kcc:proto:field=google.cloud.lustre.v1.Instance.mount_point
	MountPoint *string `json:"mountPoint,omitempty"`

	// Output only. Timestamp when the instance was created.
	// +kcc:proto:field=google.cloud.lustre.v1.Instance.create_time
	CreateTime *string `json:"createTime,omitempty"`

	// Output only. Timestamp when the instance was last updated.
	// +kcc:proto:field=google.cloud.lustre.v1.Instance.update_time
	UpdateTime *string `json:"updateTime,omitempty"`

	// Output only. The reason why the instance is in a certain state (e.g.
	//  SUSPENDED).
	// +kcc:proto:field=google.cloud.lustre.v1.Instance.state_reason
	StateReason *string `json:"stateReason,omitempty"`

	// Output only. Unique ID of the resource.
	//  This is unrelated to the access rules which allow specifying the root
	//  squash uid.
	// +kcc:proto:field=google.cloud.lustre.v1.Instance.uid
	Uid *string `json:"uid,omitempty"`

	// Output only. Date and time of upcoming maintenance for the instance, if a
	//  maintenance policy is set.
	// +kcc:proto:field=google.cloud.lustre.v1.Instance.upcoming_maintenance_schedule
	UpcomingMaintenanceSchedule *MaintenanceScheduleObservedState `json:"upcomingMaintenanceSchedule,omitempty"`

	// Output only. The available version that this instance can be upgraded to.
	//  Format: `Lustre_YYYYMMDD.NN_pXX`
	// +kcc:proto:field=google.cloud.lustre.v1.Instance.available_version
	AvailableVersion *string `json:"availableVersion,omitempty"`

	// Output only. The effective version of the instance.
	//  Format: `Lustre_YYYYMMDD.NN_pXX`
	// +kcc:proto:field=google.cloud.lustre.v1.Instance.effective_version
	EffectiveVersion *string `json:"effectiveVersion,omitempty"`
}

// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// +kubebuilder:resource:categories=gcp,shortName=gcplustreinstance;gcplustreinstances
// +kubebuilder:subresource:status
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/managed-by-kcc=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/system=true"
// +kubebuilder:printcolumn:name="Age",JSONPath=".metadata.creationTimestamp",type="date"
// +kubebuilder:printcolumn:name="Ready",JSONPath=".status.conditions[?(@.type=='Ready')].status",type="string",description="When 'True', the most recent reconcile of the resource succeeded"
// +kubebuilder:printcolumn:name="Status",JSONPath=".status.conditions[?(@.type=='Ready')].reason",type="string",description="The reason for the value in 'Ready'"
// +kubebuilder:printcolumn:name="Status Age",JSONPath=".status.conditions[?(@.type=='Ready')].lastTransitionTime",type="date",description="The last transition time for the value in 'Status'"

// LustreInstance is the Schema for the LustreInstance API
// +k8s:openapi-gen=true
type LustreInstance struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +required
	Spec   LustreInstanceSpec   `json:"spec,omitempty"`
	Status LustreInstanceStatus `json:"status,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// LustreInstanceList contains a list of LustreInstance
type LustreInstanceList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []LustreInstance `json:"items"`
}

func init() {
	SchemeBuilder.Register(&LustreInstance{}, &LustreInstanceList{})
}
