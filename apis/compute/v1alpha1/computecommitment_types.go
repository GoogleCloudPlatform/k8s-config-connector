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

// API sources for ComputeCommitment, recorded by generate-types:
// +kcc:source:proto=https://github.com/googleapis/googleapis/blob/1765b559c42386788ff0c6412491277b4791107a/google/cloud/compute/v1/compute.proto
// +kcc:source:service-docs=https://developers.google.com/compute/docs/reference/latest/
// +kcc:source:resource-docs=https://cloud.google.com/compute/docs/reference/rest/v1/regionCommitments

package v1alpha1

import (
	computev1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/compute/v1beta1"
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var ComputeCommitmentGVK = GroupVersion.WithKind("ComputeCommitment")

// ComputeCommitmentSpec defines the desired state of ComputeCommitment
// +kcc:spec:proto=google.cloud.compute.v1.Commitment
// +kcc:required-from-proto
type ComputeCommitmentSpec struct {
	// The project that this resource belongs to.
	// +required
	ProjectRef *refsv1beta1.ProjectRef `json:"projectRef"`

	// Location represents the geographical location of the ComputeCommitment. Specify a region name. Reference: GCP definition of regions/zones (https://cloud.google.com/compute/docs/regions-zones/)
	// +required
	Location string `json:"location"`

	// The ComputeCommitment name. If not given, the metadata.name will be used.
	ResourceID *string `json:"resourceID,omitempty"`

	// Specifies whether to automatically renew the commitment at the end of its current term. The default value is false. If you set the field to true, each time your commitment reaches the end of its term, Compute Engine automatically renews it for another term. You can update this field anytime before the commitment expires. For example, if the commitment is set to expire at 12 AM UTC-8 on January 3, 2027, you can update this field until 11:59 PM UTC-8 on January 2, 2027.
	// +kcc:proto:field=google.cloud.compute.v1.Commitment.auto_renew
	AutoRenew *bool `json:"autoRenew,omitempty"`

	// The category of the commitment; specifies whether the commitment is for hardware or software resources. Category MACHINE specifies that you are committing to hardware machine resources such as VCPU or MEMORY, listed in resources. Category LICENSE specifies that you are committing to software licenses, listed in licenseResources. Note that if you specify MACHINE commitments, then you must also specify a type to indicate the machine series of the hardware resource that you are committing to.
	//  Check the Category enum for the list of possible values.
	// +kcc:proto:field=google.cloud.compute.v1.Commitment.category
	Category *string `json:"category,omitempty"`

	// [Input Only] Optional, specifies the requested commitment end time in RFC3339 text format. Use this option when the desired commitment's end date is later than the start date + term duration.
	// +kcc:proto:field=google.cloud.compute.v1.Commitment.custom_end_timestamp
	CustomEndTimestamp *string `json:"customEndTimestamp,omitempty"`

	// An optional description of the commitment. You can provide this property when you create the resource.
	// +kcc:proto:field=google.cloud.compute.v1.Commitment.description
	Description *string `json:"description,omitempty"`

	// Specifies the list of existing reservations to attach to the commitment.
	// +kcc:proto:field=google.cloud.compute.v1.Commitment.existing_reservations
	ExistingReservationRefs []computev1beta1.ComputeReservationRef `json:"existingReservationRefs,omitempty"`

	// The license specification required as part of a license commitment.
	// +kcc:proto:field=google.cloud.compute.v1.Commitment.license_resource
	LicenseResource *LicenseResourceCommitment `json:"licenseResource,omitempty"`

	// The list of source commitments that you are merging to create the new merged commitment. For more information, see Merging commitments.
	// +kcc:proto:field=google.cloud.compute.v1.Commitment.merge_source_commitments
	MergeSourceCommitmentRefs []ComputeCommitmentRef `json:"mergeSourceCommitmentRefs,omitempty"`

	// The minimum time duration that you commit to purchasing resources. The plan that you choose determines the preset term length of the commitment (which is 1 year or 3 years) and affects the discount rate that you receive for your resources. Committing to a longer time duration typically gives you a higher discount rate. The supported values for this field are TWELVE_MONTH (1 year), and THIRTY_SIX_MONTH (3 years).
	//  Check the Plan enum for the list of possible values.
	// +kcc:proto:field=google.cloud.compute.v1.Commitment.plan
	Plan *string `json:"plan,omitempty"`

	// The list of new reservations that you want to create and attach to this commitment. You must attach reservations to your commitment if your commitment specifies any GPUs or Local SSD disks. For more information, see Attach reservations to resource-based commitments. Specify this property only if you want to create new reservations to attach. To attach existing reservations, specify the existingReservations property instead.
	// +kcc:proto:field=google.cloud.compute.v1.Commitment.reservations
	Reservations []Reservation `json:"reservations,omitempty"`

	// The list of all the hardware resources, with their types and amounts, that you want to commit to. Specify as a separate entry in the list for each individual resource type.
	// +kcc:proto:field=google.cloud.compute.v1.Commitment.resources
	Resources []ResourceCommitment `json:"resources,omitempty"`

	// The source commitment from which you are transferring resources to create the new split commitment. For more information, see Split commitments.
	// +kcc:proto:field=google.cloud.compute.v1.Commitment.split_source_commitment
	SplitSourceCommitmentRef *ComputeCommitmentRef `json:"splitSourceCommitmentRef,omitempty"`

	// The type of commitment; specifies the machine series for which you want to commit to purchasing resources. The choice of machine series affects the discount rate and the eligible resource types. The type must be one of the following: ACCELERATOR_OPTIMIZED, ACCELERATOR_OPTIMIZED_A3, ACCELERATOR_OPTIMIZED_A3_MEGA, COMPUTE_OPTIMIZED, COMPUTE_OPTIMIZED_C2D, COMPUTE_OPTIMIZED_C3, COMPUTE_OPTIMIZED_C3D, COMPUTE_OPTIMIZED_H3, GENERAL_PURPOSE, GENERAL_PURPOSE_C4, GENERAL_PURPOSE_E2, GENERAL_PURPOSE_N2, GENERAL_PURPOSE_N2D, GENERAL_PURPOSE_N4, GENERAL_PURPOSE_T2D, GRAPHICS_OPTIMIZED, MEMORY_OPTIMIZED, MEMORY_OPTIMIZED_M3, MEMORY_OPTIMIZED_X4, STORAGE_OPTIMIZED_Z3. For example, type MEMORY_OPTIMIZED specifies a commitment that applies only to eligible resources of memory optimized M1 and M2 machine series. Type GENERAL_PURPOSE specifies a commitment that applies only to eligible resources of general purpose N1 machine series.
	//  Check the Type enum for the list of possible values.
	// +kcc:proto:field=google.cloud.compute.v1.Commitment.type
	Type *string `json:"type,omitempty"`
}

// +kcc:proto=google.cloud.compute.v1.Reservation
type Reservation struct {
	// Advanced control for cluster management, applicable only to DENSE deployment type reservations.
	// +kcc:proto:field=google.cloud.compute.v1.Reservation.advanced_deployment_control
	AdvancedDeploymentControl *ReservationAdvancedDeploymentControl `json:"advancedDeploymentControl,omitempty"`

	// Reservation for aggregated resources, providing shape flexibility.
	// +kcc:proto:field=google.cloud.compute.v1.Reservation.aggregate_reservation
	AggregateReservation *AllocationAggregateReservation `json:"aggregateReservation,omitempty"`

	// Duration time relative to reservation creation when Compute Engine will automatically delete this resource.
	// +kcc:proto:field=google.cloud.compute.v1.Reservation.delete_after_duration
	DeleteAfterDuration *Duration `json:"deleteAfterDuration,omitempty"`

	// Absolute time in future when the reservation will be auto-deleted by Compute Engine. Timestamp is represented in RFC3339 text format.
	// +kcc:proto:field=google.cloud.compute.v1.Reservation.delete_at_time
	DeleteAtTime *string `json:"deleteAtTime,omitempty"`

	// Specifies the deployment strategy for this reservation.
	//  Check the DeploymentType enum for the list of possible values.
	// +kcc:proto:field=google.cloud.compute.v1.Reservation.deployment_type
	DeploymentType *string `json:"deploymentType,omitempty"`

	// An optional description of this resource. Provide this property when you create the resource.
	// +kcc:proto:field=google.cloud.compute.v1.Reservation.description
	Description *string `json:"description,omitempty"`

	// Indicates whether Compute Engine allows unplanned maintenance for your VMs; for example, to fix hardware errors.
	// +kcc:proto:field=google.cloud.compute.v1.Reservation.enable_emergent_maintenance
	EnableEmergentMaintenance *bool `json:"enableEmergentMaintenance,omitempty"`

	// The name of the resource, provided by the client when initially creating the resource. The resource name must be 1-63 characters long, and comply with RFC1035.
	// +kcc:proto:field=google.cloud.compute.v1.Reservation.name
	Name *string `json:"name,omitempty"`

	// Specify the reservation sharing policy. If unspecified, the reservation will not be shared with Google Cloud managed services.
	// +kcc:proto:field=google.cloud.compute.v1.Reservation.reservation_sharing_policy
	ReservationSharingPolicy *AllocationReservationSharingPolicy `json:"reservationSharingPolicy,omitempty"`

	// Resource policies to be added to this reservation. The key is defined by user, and the value is resource policy url. This is to define placement policy with reservation.
	// +kcc:proto:field=google.cloud.compute.v1.Reservation.resource_policies
	ResourcePolicies map[string]string `json:"resourcePolicies,omitempty"`

	// The type of maintenance for the reservation.
	//  Check the SchedulingType enum for the list of possible values.
	// +kcc:proto:field=google.cloud.compute.v1.Reservation.scheduling_type
	SchedulingType *string `json:"schedulingType,omitempty"`

	// Specify share-settings to create a shared reservation. This property is optional.
	// +kcc:proto:field=google.cloud.compute.v1.Reservation.share_settings
	ShareSettings *ShareSettings `json:"shareSettings,omitempty"`

	// Reservation for instances with specific machine shapes.
	// +kcc:proto:field=google.cloud.compute.v1.Reservation.specific_reservation
	SpecificReservation *AllocationSpecificSkuReservation `json:"specificReservation,omitempty"`

	// Indicates whether the reservation can be consumed by VMs with affinity for "any" reservation. If the field is set, then only VMs that target the reservation by name can consume from this reservation.
	// +kcc:proto:field=google.cloud.compute.v1.Reservation.specific_reservation_required
	SpecificReservationRequired *bool `json:"specificReservationRequired,omitempty"`

	// Zone in which the reservation resides. A zone must be provided if the reservation is created within a commitment.
	// +kcc:proto:field=google.cloud.compute.v1.Reservation.zone
	Zone *string `json:"zone,omitempty"`
}

// +kcc:proto=google.cloud.compute.v1.AllocationSpecificSKUReservation
type AllocationSpecificSkuReservation struct {
	// Specifies the number of resources that are allocated.
	// +kcc:proto:field=google.cloud.compute.v1.AllocationSpecificSKUReservation.count
	Count *int64 `json:"count,omitempty"`

	// The instance properties for the reservation.
	// +kcc:proto:field=google.cloud.compute.v1.AllocationSpecificSKUReservation.instance_properties
	InstanceProperties *AllocationSpecificSkuAllocationReservedInstanceProperties `json:"instanceProperties,omitempty"`

	// Specifies the instance template to create the reservation. If you use this field, you must exclude the instanceProperties field. This field is optional, and it can be a full or partial URL.
	// +kcc:proto:field=google.cloud.compute.v1.AllocationSpecificSKUReservation.source_instance_template
	SourceInstanceTemplateRef *computev1beta1.ComputeInstanceTemplateRef `json:"sourceInstanceTemplateRef,omitempty"`
}

// +kcc:proto=google.cloud.compute.v1.LicenseResourceCommitment
type LicenseResourceCommitment struct {
	// The number of licenses you plan to purchase.
	// +kcc:proto:field=google.cloud.compute.v1.LicenseResourceCommitment.amount
	Amount *int64 `json:"amount,omitempty"`

	// The number of cores per license.
	// +kcc:proto:field=google.cloud.compute.v1.LicenseResourceCommitment.cores_per_license
	CoresPerLicense *string `json:"coresPerLicense,omitempty"`

	// The applicable license URI.
	// +kcc:proto:field=google.cloud.compute.v1.LicenseResourceCommitment.license
	LicenseRef *ComputeLicenseRef `json:"licenseRef,omitempty"`
}

// ComputeCommitmentStatus defines the config connector machine state of ComputeCommitment
type ComputeCommitmentStatus struct {
	/* Conditions represent the latest available observations of the
	   object's current state. */
	Conditions []v1alpha1.Condition `json:"conditions,omitempty"`

	// ObservedGeneration is the generation of the resource that was most recently observed by the Config Connector controller. If this is equal to metadata.generation, then that means that the current reported status reflects the most recent desired state of the resource.
	ObservedGeneration *int64 `json:"observedGeneration,omitempty"`

	// A unique specifier for the ComputeCommitment resource in GCP.
	ExternalRef *string `json:"externalRef,omitempty"`

	// ObservedState is the state of the resource as most recently observed in GCP.
	ObservedState *ComputeCommitmentObservedState `json:"observedState,omitempty"`
}

// ComputeCommitmentObservedState is the state of the ComputeCommitment resource as most recently observed in GCP.
// +kcc:observedstate:proto=google.cloud.compute.v1.Commitment
type ComputeCommitmentObservedState struct {
	// [Output Only] Creation timestamp in RFC3339 text format.
	// +kcc:proto:field=google.cloud.compute.v1.Commitment.creation_timestamp
	CreationTimestamp *string `json:"creationTimestamp,omitempty"`

	// [Output Only] Commitment end time in RFC3339 text format.
	// +kcc:proto:field=google.cloud.compute.v1.Commitment.end_timestamp
	EndTimestamp *string `json:"endTimestamp,omitempty"`

	// [Output Only] The unique identifier for the resource. This identifier is defined by the server.
	// +kcc:proto:field=google.cloud.compute.v1.Commitment.id
	ID *uint64 `json:"id,omitempty"`

	// [Output Only] Type of the resource. Always compute#commitment for commitments.
	// +kcc:proto:field=google.cloud.compute.v1.Commitment.kind
	Kind *string `json:"kind,omitempty"`

	// [Output Only] URL of the region where the commitment and committed resources are located.
	// +kcc:proto:field=google.cloud.compute.v1.Commitment.region
	Region *string `json:"region,omitempty"`

	// [Output Only] Status information for Commitment resource.
	// +kcc:proto:field=google.cloud.compute.v1.Commitment.resource_status
	ResourceStatus *CommitmentResourceStatus `json:"resourceStatus,omitempty"`

	// [Output Only] Server-defined URL for the resource.
	// +kcc:proto:field=google.cloud.compute.v1.Commitment.self_link
	SelfLink *string `json:"selfLink,omitempty"`

	// [Output Only] Commitment start time in RFC3339 text format.
	// +kcc:proto:field=google.cloud.compute.v1.Commitment.start_timestamp
	StartTimestamp *string `json:"startTimestamp,omitempty"`

	// [Output Only] Status of the commitment with regards to eventual expiration (each commitment has an end date defined). Status can be one of the following values: NOT_YET_ACTIVE, ACTIVE, or EXPIRED.
	//  Check the Status enum for the list of possible values.
	// +kcc:proto:field=google.cloud.compute.v1.Commitment.status
	Status *string `json:"status,omitempty"`

	// [Output Only] An optional, human-readable explanation of the status.
	// +kcc:proto:field=google.cloud.compute.v1.Commitment.status_message
	StatusMessage *string `json:"statusMessage,omitempty"`
}

// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// +kubebuilder:resource:categories=gcp,shortName=gcpcomputecommitment;gcpcomputecommitments
// +kubebuilder:subresource:status
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/managed-by-kcc=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/system=true"
// +kubebuilder:printcolumn:name="Age",JSONPath=".metadata.creationTimestamp",type="date"
// +kubebuilder:printcolumn:name="Ready",JSONPath=".status.conditions[?(@.type=='Ready')].status",type="string",description="When 'True', the most recent reconcile of the resource succeeded"
// +kubebuilder:printcolumn:name="Status",JSONPath=".status.conditions[?(@.type=='Ready')].reason",type="string",description="The reason for the value in 'Ready'"
// +kubebuilder:printcolumn:name="Status Age",JSONPath=".status.conditions[?(@.type=='Ready')].lastTransitionTime",type="date",description="The last transition time for the value in 'Status'"

// ComputeCommitment is the Schema for the ComputeCommitment API
// +k8s:openapi-gen=true
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/experimental=true"
type ComputeCommitment struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +required
	Spec   ComputeCommitmentSpec   `json:"spec,omitempty"`
	Status ComputeCommitmentStatus `json:"status,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// ComputeCommitmentList contains a list of ComputeCommitment
type ComputeCommitmentList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []ComputeCommitment `json:"items"`
}

func init() {
	SchemeBuilder.Register(&ComputeCommitment{}, &ComputeCommitmentList{})
}
