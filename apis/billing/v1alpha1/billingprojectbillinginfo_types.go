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

// API sources for BillingProjectBillingInfo, recorded by generate-types:
// +kcc:source:proto=https://github.com/googleapis/googleapis/blob/1765b559c42386788ff0c6412491277b4791107a/google/cloud/billing/v1/cloud_billing.proto
// +kcc:source:service-docs=https://cloud.google.com/billing/docs/apis
// +kcc:guess=source-link reason=verify-resource-docs-link
// +kcc:source:resource-docs=https://docs.cloud.google.com/billing/docs/apis/reference/rest/v1/projects.billingInfo

package v1alpha1

import (
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var BillingProjectBillingInfoGVK = GroupVersion.WithKind("BillingProjectBillingInfo")

// BillingProjectBillingInfoSpec defines the desired state of BillingProjectBillingInfo
// +kcc:spec:proto=google.cloud.billing.v1.ProjectBillingInfo
// +kcc:required-from-proto
type BillingProjectBillingInfoSpec struct {
	// The project that this resource belongs to.
	ProjectRef *refsv1beta1.ProjectRef `json:"projectRef"`

	// The BillingProjectBillingInfo name. If not given, the metadata.name will be used.
	ResourceID *string `json:"resourceID,omitempty"`
	// The resource name of the billing account associated with the project, if
	//  any. For example, `billingAccounts/012345-567890-ABCDEF`.
	// +kcc:proto:field=google.cloud.billing.v1.ProjectBillingInfo.billing_account_name
	BillingAccountName *string `json:"billingAccountName,omitempty"`
}

// BillingProjectBillingInfoStatus defines the config connector machine state of BillingProjectBillingInfo
type BillingProjectBillingInfoStatus struct {
	/* Conditions represent the latest available observations of the
	   object's current state. */
	Conditions []v1alpha1.Condition `json:"conditions,omitempty"`

	// ObservedGeneration is the generation of the resource that was most recently observed by the Config Connector controller. If this is equal to metadata.generation, then that means that the current reported status reflects the most recent desired state of the resource.
	ObservedGeneration *int64 `json:"observedGeneration,omitempty"`

	// A unique specifier for the BillingProjectBillingInfo resource in GCP.
	ExternalRef *string `json:"externalRef,omitempty"`

	// ObservedState is the state of the resource as most recently observed in GCP.
	ObservedState *BillingProjectBillingInfoObservedState `json:"observedState,omitempty"`
}

// BillingProjectBillingInfoObservedState is the state of the BillingProjectBillingInfo resource as most recently observed in GCP.
// +kcc:observedstate:proto=google.cloud.billing.v1.ProjectBillingInfo
type BillingProjectBillingInfoObservedState struct {
	// Output only. The ID of the project that this `ProjectBillingInfo`
	//  represents, such as `tokyo-rain-123`. This is a convenience field so that
	//  you don't need to parse the `name` field to obtain a project ID.
	// +kcc:proto:field=google.cloud.billing.v1.ProjectBillingInfo.project_id
	ProjectID *string `json:"projectID,omitempty"`

	// Output only. True if the project is associated with an open billing
	//  account, to which usage on the project is charged. False if the project is
	//  associated with a closed billing account, or no billing account at all, and
	//  therefore cannot use paid services.
	// +kcc:proto:field=google.cloud.billing.v1.ProjectBillingInfo.billing_enabled
	BillingEnabled *bool `json:"billingEnabled,omitempty"`
}

// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// +kubebuilder:resource:categories=gcp,shortName=gcpbillingprojectbillinginfo;gcpbillingprojectbillinginfos
// +kubebuilder:subresource:status
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/managed-by-kcc=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/system=true"
// +kubebuilder:printcolumn:name="Age",JSONPath=".metadata.creationTimestamp",type="date"
// +kubebuilder:printcolumn:name="Ready",JSONPath=".status.conditions[?(@.type=='Ready')].status",type="string",description="When 'True', the most recent reconcile of the resource succeeded"
// +kubebuilder:printcolumn:name="Status",JSONPath=".status.conditions[?(@.type=='Ready')].reason",type="string",description="The reason for the value in 'Ready'"
// +kubebuilder:printcolumn:name="Status Age",JSONPath=".status.conditions[?(@.type=='Ready')].lastTransitionTime",type="date",description="The last transition time for the value in 'Status'"

// BillingProjectBillingInfo is the Schema for the BillingProjectBillingInfo API
// +k8s:openapi-gen=true
type BillingProjectBillingInfo struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +required
	Spec   BillingProjectBillingInfoSpec   `json:"spec,omitempty"`
	Status BillingProjectBillingInfoStatus `json:"status,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// BillingProjectBillingInfoList contains a list of BillingProjectBillingInfo
type BillingProjectBillingInfoList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []BillingProjectBillingInfo `json:"items"`
}

func init() {
	SchemeBuilder.Register(&BillingProjectBillingInfo{}, &BillingProjectBillingInfoList{})
}
