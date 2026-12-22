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

package v1beta1

import (
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var IAMWorkforcePoolGVK = GroupVersion.WithKind("IAMWorkforcePool")

type IAMWorkforcePoolOrganizationRef struct {
	/* Allowed value: The Google Cloud resource name of a Google Cloud Organization (format: `organizations/{{name}}`). */
	// +optional
	External string `json:"external,omitempty"`

	/* [WARNING] Organization not yet supported in Config Connector, use 'external' field to reference existing resources.
	   Name of the referent. More info: https://kubernetes.io/docs/concepts/overview/working-with-objects/names/#names */
	// +optional
	Name string `json:"name,omitempty"`

	/* Namespace of the referent. More info: https://kubernetes.io/docs/concepts/overview/working-with-objects/namespaces/ */
	// +optional
	Namespace string `json:"namespace,omitempty"`
}

type IAMWorkforcePoolSpec struct {
	/* A user-specified description of the pool. Cannot exceed 256 characters. */
	// +optional
	Description *string `json:"description,omitempty"`

	/* Whether the pool is disabled. You cannot use a disabled pool to exchange tokens, or use existing tokens to access resources. If the pool is re-enabled, existing tokens grant access again. */
	// +optional
	Disabled *bool `json:"disabled,omitempty"`

	/* A user-specified display name of the pool in Google Cloud Console. Cannot exceed 32 characters. */
	// +optional
	DisplayName *string `json:"displayName,omitempty"`

	/* Immutable. The location for the resource */
	// +required
	Location string `json:"location"`

	/* Immutable. The Organization that this resource belongs to. Only one of [organizationRef] may be specified. */
	// +required
	OrganizationRef *IAMWorkforcePoolOrganizationRef `json:"organizationRef"`

	/* Immutable. Optional. The name of the resource. Used for creation and acquisition. When unset, the value of `metadata.name` is used as the default. */
	// +optional
	ResourceID *string `json:"resourceID,omitempty"`

	/* How long the Google Cloud access tokens, console sign-in sessions, and gcloud sign-in sessions from this pool are valid.
	   Must be greater than 15 minutes (900s) and less than 12 hours (43200s).
	   If `session_duration` is not configured, minted credentials will have a default duration of one hour (3600s). */
	// +optional
	SessionDuration *string `json:"sessionDuration,omitempty"`
}

type IAMWorkforcePoolStatus struct {
	/* Conditions represent the latest available observation of the resource's current state. */
	Conditions []v1alpha1.Condition `json:"conditions,omitempty"`

	/* ObservedGeneration is the generation of the resource that was most recently observed by the Config Connector controller. If this is equal to metadata.generation, then that means that the current reported status reflects the most recent desired state of the resource. */
	// +optional
	// +kubebuilder:validation:Format=""
	ObservedGeneration *int64 `json:"observedGeneration,omitempty"`

	/* A unique specifier for the IAMWorkforcePool resource in GCP. */
	// +optional
	ExternalRef *string `json:"externalRef,omitempty"`

	/* Output only. The resource name of the pool. Format: `locations/{location}/workforcePools/{workforce_pool_id}` */
	// +optional
	SelfLink *string `json:"selfLink,omitempty"`

	/* Output only. The state of the pool. Possible values: STATE_UNSPECIFIED, ACTIVE, DELETED */
	// +optional
	State *string `json:"state,omitempty"`
}

// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// +kubebuilder:resource:categories=gcp,shortName=gcpiamworkforcepool;gcpiamworkforcepools
// +kubebuilder:subresource:status
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/dcl2crd=true";"cnrm.cloud.google.com/managed-by-kcc=true";"cnrm.cloud.google.com/stability-level=stable";"cnrm.cloud.google.com/system=true"
// +kubebuilder:printcolumn:name="Age",JSONPath=".metadata.creationTimestamp",type="date"
// +kubebuilder:printcolumn:name="Ready",JSONPath=".status.conditions[?(@.type=='Ready')].status",type="string",description="When 'True', the most recent reconcile of the resource succeeded"
// +kubebuilder:printcolumn:name="Status",JSONPath=".status.conditions[?(@.type=='Ready')].reason",type="string",description="The reason for the value in 'Ready'"
// +kubebuilder:printcolumn:name="Status Age",JSONPath=".status.conditions[?(@.type=='Ready')].lastTransitionTime",type="date",description="The last transition time for the value in 'Status'"

// IAMWorkforcePool is the Schema for the IAMWorkforcePool API
// +k8s:openapi-gen=true
type IAMWorkforcePool struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +required
	Spec   IAMWorkforcePoolSpec   `json:"spec"`
	Status IAMWorkforcePoolStatus `json:"status,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// IAMWorkforcePoolList contains a list of IAMWorkforcePool
type IAMWorkforcePoolList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []IAMWorkforcePool `json:"items"`
}

func init() {
	SchemeBuilder.Register(&IAMWorkforcePool{}, &IAMWorkforcePoolList{})
}
