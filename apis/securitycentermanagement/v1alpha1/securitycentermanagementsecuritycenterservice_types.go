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

// API sources for SecurityCenterManagementSecurityCenterService, recorded by generate-types:
// +kcc:source:proto=https://github.com/googleapis/googleapis/blob/1765b559c42386788ff0c6412491277b4791107a/google/cloud/securitycentermanagement/v1/security_center_management.proto
// +kcc:source:service-docs=https://cloud.google.com/security-command-center/docs/reference/security-center-management/rest
// +kcc:guess=source-link reason=verify-resource-docs-link
// +kcc:source:resource-docs=https://docs.cloud.google.com/securitycentermanagement/docs/reference/rest/v1/projects.locations.securityCenterServices

package v1alpha1

import (
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var SecurityCenterManagementSecurityCenterServiceGVK = GroupVersion.WithKind("SecurityCenterManagementSecurityCenterService")

// SecurityCenterManagementSecurityCenterServiceSpec defines the desired state of SecurityCenterManagementSecurityCenterService
// +kcc:spec:proto=google.cloud.securitycentermanagement.v1.SecurityCenterService
// +kcc:required-from-proto
type SecurityCenterManagementSecurityCenterServiceSpec struct {
	// The project that this resource belongs to.
	ProjectRef *refsv1beta1.ProjectRef `json:"projectRef"`

	// The location of this resource.
	Location *string `json:"location"`

	// The SecurityCenterManagementSecurityCenterService name. If not given, the metadata.name will be used.
	ResourceID *string `json:"resourceID,omitempty"`
	// Optional. The intended enablement state for the service at its level of the
	//  resource hierarchy. A `DISABLED` state will override all module enablement
	//  states to `DISABLED`.
	// +kcc:proto:field=google.cloud.securitycentermanagement.v1.SecurityCenterService.intended_enablement_state
	IntendedEnablementState *string `json:"intendedEnablementState,omitempty"`

	// Optional. The module configurations, including the enablement state for the
	//  service's modules. The absence of a module in the map implies that its
	//  configuration is inherited from its parents.
	// +kcc:proto:field=google.cloud.securitycentermanagement.v1.SecurityCenterService.modules
	Modules map[string]SecurityCenterService_ModuleSettings `json:"modules,omitempty"`

	// Optional. Additional service-specific configuration. Not all services will
	//  utilize this field.
	// +kcc:proto:field=google.cloud.securitycentermanagement.v1.SecurityCenterService.service_config
	ServiceConfig apiextensionsv1.JSON `json:"serviceConfig,omitempty"`
}

// SecurityCenterManagementSecurityCenterServiceStatus defines the config connector machine state of SecurityCenterManagementSecurityCenterService
type SecurityCenterManagementSecurityCenterServiceStatus struct {
	/* Conditions represent the latest available observations of the
	   object's current state. */
	Conditions []v1alpha1.Condition `json:"conditions,omitempty"`

	// ObservedGeneration is the generation of the resource that was most recently observed by the Config Connector controller. If this is equal to metadata.generation, then that means that the current reported status reflects the most recent desired state of the resource.
	ObservedGeneration *int64 `json:"observedGeneration,omitempty"`

	// A unique specifier for the SecurityCenterManagementSecurityCenterService resource in GCP.
	ExternalRef *string `json:"externalRef,omitempty"`

	// ObservedState is the state of the resource as most recently observed in GCP.
	ObservedState *SecurityCenterManagementSecurityCenterServiceObservedState `json:"observedState,omitempty"`
}

// SecurityCenterManagementSecurityCenterServiceObservedState is the state of the SecurityCenterManagementSecurityCenterService resource as most recently observed in GCP.
// +kcc:observedstate:proto=google.cloud.securitycentermanagement.v1.SecurityCenterService
type SecurityCenterManagementSecurityCenterServiceObservedState struct {
	// Output only. The effective enablement state for the service at its level of
	//  the resource hierarchy. If the intended state is set to `INHERITED`, the
	//  effective state will be inherited from the enablement state of an ancestor.
	//  This state may differ from the intended enablement state due to billing
	//  eligibility or onboarding status.
	// +kcc:proto:field=google.cloud.securitycentermanagement.v1.SecurityCenterService.effective_enablement_state
	EffectiveEnablementState *string `json:"effectiveEnablementState,omitempty"`

	// Output only. The time the service was last updated. This could be due to an
	//  explicit user update or due to a side effect of another system change, such
	//  as billing subscription expiry.
	// +kcc:proto:field=google.cloud.securitycentermanagement.v1.SecurityCenterService.update_time
	UpdateTime *string `json:"updateTime,omitempty"`
}

// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// +kubebuilder:resource:categories=gcp,shortName=gcpsecuritycentermanagementsecuritycenterservice;gcpsecuritycentermanagementsecuritycenterservices
// +kubebuilder:subresource:status
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/managed-by-kcc=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/system=true"
// +kubebuilder:printcolumn:name="Age",JSONPath=".metadata.creationTimestamp",type="date"
// +kubebuilder:printcolumn:name="Ready",JSONPath=".status.conditions[?(@.type=='Ready')].status",type="string",description="When 'True', the most recent reconcile of the resource succeeded"
// +kubebuilder:printcolumn:name="Status",JSONPath=".status.conditions[?(@.type=='Ready')].reason",type="string",description="The reason for the value in 'Ready'"
// +kubebuilder:printcolumn:name="Status Age",JSONPath=".status.conditions[?(@.type=='Ready')].lastTransitionTime",type="date",description="The last transition time for the value in 'Status'"

// SecurityCenterManagementSecurityCenterService is the Schema for the SecurityCenterManagementSecurityCenterService API
// +k8s:openapi-gen=true
type SecurityCenterManagementSecurityCenterService struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +required
	Spec   SecurityCenterManagementSecurityCenterServiceSpec   `json:"spec,omitempty"`
	Status SecurityCenterManagementSecurityCenterServiceStatus `json:"status,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// SecurityCenterManagementSecurityCenterServiceList contains a list of SecurityCenterManagementSecurityCenterService
type SecurityCenterManagementSecurityCenterServiceList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []SecurityCenterManagementSecurityCenterService `json:"items"`
}

func init() {
	SchemeBuilder.Register(&SecurityCenterManagementSecurityCenterService{}, &SecurityCenterManagementSecurityCenterServiceList{})
}
