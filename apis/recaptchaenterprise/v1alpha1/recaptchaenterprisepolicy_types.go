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

// API sources for ReCAPTCHAEnterprisePolicy, recorded by generate-types:
// +kcc:source:proto=https://github.com/googleapis/googleapis/blob/28ba5d15234eff44241492ca72b135e1171fc537/google/cloud/recaptchaenterprise/v1/recaptchaenterprise.proto
// +kcc:source:service-docs=https://cloud.google.com/recaptcha-enterprise/
// +kcc:guess=source-link reason=verify-resource-docs-link
// +kcc:source:resource-docs=https://docs.cloud.google.com/recaptcha-enterprise/docs/reference/rest/v1/projects.keys.policy

package v1alpha1

import (
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var ReCAPTCHAEnterprisePolicyGVK = GroupVersion.WithKind("ReCAPTCHAEnterprisePolicy")

// ReCAPTCHAEnterprisePolicySpec defines the desired state of ReCAPTCHAEnterprisePolicy
// +kcc:spec:proto=google.cloud.recaptchaenterprise.v1.Policy
// +kcc:required-from-proto
type ReCAPTCHAEnterprisePolicySpec struct {
	// The project that this resource belongs to.
	ProjectRef *refsv1beta1.ProjectRef `json:"projectRef"`

	// The ReCAPTCHAEnterprisePolicy name. If not given, the metadata.name will be used.
	ResourceID *string `json:"resourceID,omitempty"`
	// Required. Configuration for clients protected by this policy.
	// +kcc:proto:field=google.cloud.recaptchaenterprise.v1.Policy.client_settings
	// +required
	ClientSettings *ClientSettings `json:"clientSettings,omitempty"`

	// Optional. Rules to configure the behavior of reCAPTCHA for showing a
	//  challenge. Rule groups are evaluated in order. Evaluation stops when the
	//  first matching rule group is found.
	// +kcc:proto:field=google.cloud.recaptchaenterprise.v1.Policy.challenge_rule_groups
	ChallengeRuleGroups []ChallengeRuleGroup `json:"challengeRuleGroups,omitempty"`
}

// ReCAPTCHAEnterprisePolicyStatus defines the config connector machine state of ReCAPTCHAEnterprisePolicy
type ReCAPTCHAEnterprisePolicyStatus struct {
	/* Conditions represent the latest available observations of the
	   object's current state. */
	Conditions []v1alpha1.Condition `json:"conditions,omitempty"`

	// ObservedGeneration is the generation of the resource that was most recently observed by the Config Connector controller. If this is equal to metadata.generation, then that means that the current reported status reflects the most recent desired state of the resource.
	ObservedGeneration *int64 `json:"observedGeneration,omitempty"`

	// A unique specifier for the ReCAPTCHAEnterprisePolicy resource in GCP.
	ExternalRef *string `json:"externalRef,omitempty"`

	// ObservedState is the state of the resource as most recently observed in GCP.
	// ObservedState *ReCAPTCHAEnterprisePolicyObservedState `json:"observedState,omitempty"`
}

// ReCAPTCHAEnterprisePolicyObservedState is the state of the ReCAPTCHAEnterprisePolicy resource as most recently observed in GCP.
// +kcc:observedstate:proto=google.cloud.recaptchaenterprise.v1.Policy
// type ReCAPTCHAEnterprisePolicyObservedState struct {
// }

// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// +kubebuilder:resource:categories=gcp,shortName=gcprecaptchaenterprisepolicy;gcprecaptchaenterprisepolicies
// +kubebuilder:subresource:status
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/managed-by-kcc=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/system=true"
// +kubebuilder:printcolumn:name="Age",JSONPath=".metadata.creationTimestamp",type="date"
// +kubebuilder:printcolumn:name="Ready",JSONPath=".status.conditions[?(@.type=='Ready')].status",type="string",description="When 'True', the most recent reconcile of the resource succeeded"
// +kubebuilder:printcolumn:name="Status",JSONPath=".status.conditions[?(@.type=='Ready')].reason",type="string",description="The reason for the value in 'Ready'"
// +kubebuilder:printcolumn:name="Status Age",JSONPath=".status.conditions[?(@.type=='Ready')].lastTransitionTime",type="date",description="The last transition time for the value in 'Status'"

// ReCAPTCHAEnterprisePolicy is the Schema for the ReCAPTCHAEnterprisePolicy API
// +k8s:openapi-gen=true
type ReCAPTCHAEnterprisePolicy struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +required
	Spec   ReCAPTCHAEnterprisePolicySpec   `json:"spec,omitempty"`
	Status ReCAPTCHAEnterprisePolicyStatus `json:"status,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// ReCAPTCHAEnterprisePolicyList contains a list of ReCAPTCHAEnterprisePolicy
type ReCAPTCHAEnterprisePolicyList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []ReCAPTCHAEnterprisePolicy `json:"items"`
}

func init() {
	SchemeBuilder.Register(&ReCAPTCHAEnterprisePolicy{}, &ReCAPTCHAEnterprisePolicyList{})
}
