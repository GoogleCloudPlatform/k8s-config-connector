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

// API sources for DialogflowCXTransitionRouteGroup, recorded by generate-types:
// +kcc:source:proto=https://github.com/googleapis/googleapis/blob/e7513c828b8db536fa12fc5493d541f323aedf90/google/cloud/dialogflow/cx/v3/transition_route_group.proto
// +kcc:source:service-docs=https://cloud.google.com/dialogflow/
// +kcc:source:resource-docs=https://docs.cloud.google.com/dialogflow/cx/docs/reference/rest/v3/projects.locations.agents.flows.transitionRouteGroups

package v1alpha1

import (
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var DialogflowCXTransitionRouteGroupGVK = GroupVersion.WithKind("DialogflowCXTransitionRouteGroup")

// DialogflowCXTransitionRouteGroupSpec defines the desired state of DialogflowCXTransitionRouteGroup
// +kcc:spec:proto=google.cloud.dialogflow.cx.v3.TransitionRouteGroup
// +kcc:required-from-proto
// +kubebuilder:validation:XValidation:rule="(has(self.flowRef) ? 1 : 0) + (has(self.agentRef) ? 1 : 0) == 1",message="Exactly one of flowRef or agentRef must be specified."
type DialogflowCXTransitionRouteGroupSpec struct {
	// The DialogflowCXFlow this DialogflowCXTransitionRouteGroup belongs to, if scoped to a flow.
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="flowRef is immutable"
	FlowRef *DialogflowCXFlowRef `json:"flowRef,omitempty"`

	// The DialogflowCXAgent this DialogflowCXTransitionRouteGroup belongs to, if scoped to an agent.
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="agentRef is immutable"
	AgentRef *DialogflowCXAgentRef `json:"agentRef,omitempty"`

	// The DialogflowCXTransitionRouteGroup name. If not given, the metadata.name will be used.
	ResourceID *string `json:"resourceID,omitempty"`
	// Required. The human-readable name of the transition route group, unique
	//  within the flow. The display name can be no longer than 30 characters.
	// +kcc:proto:field=google.cloud.dialogflow.cx.v3.TransitionRouteGroup.display_name
	// +required
	DisplayName *string `json:"displayName,omitempty"`

	// Transition routes associated with the
	//  [TransitionRouteGroup][google.cloud.dialogflow.cx.v3.TransitionRouteGroup].
	// +kcc:proto:field=google.cloud.dialogflow.cx.v3.TransitionRouteGroup.transition_routes
	TransitionRoutes []TransitionRoute `json:"transitionRoutes,omitempty"`
}

// DialogflowCXTransitionRouteGroupStatus defines the config connector machine state of DialogflowCXTransitionRouteGroup
type DialogflowCXTransitionRouteGroupStatus struct {
	/* Conditions represent the latest available observations of the
	   object's current state. */
	Conditions []v1alpha1.Condition `json:"conditions,omitempty"`

	// ObservedGeneration is the generation of the resource that was most recently observed by the Config Connector controller. If this is equal to metadata.generation, then that means that the current reported status reflects the most recent desired state of the resource.
	ObservedGeneration *int64 `json:"observedGeneration,omitempty"`

	// A unique specifier for the DialogflowCXTransitionRouteGroup resource in GCP.
	ExternalRef *string `json:"externalRef,omitempty"`

	// ObservedState is the state of the resource as most recently observed in GCP.
	ObservedState *DialogflowCXTransitionRouteGroupObservedState `json:"observedState,omitempty"`
}

// DialogflowCXTransitionRouteGroupObservedState is the state of the DialogflowCXTransitionRouteGroup resource as most recently observed in GCP.
// +kcc:observedstate:proto=google.cloud.dialogflow.cx.v3.TransitionRouteGroup
type DialogflowCXTransitionRouteGroupObservedState struct {
	// Transition routes associated with the
	//  [TransitionRouteGroup][google.cloud.dialogflow.cx.v3.TransitionRouteGroup].
	// +kcc:proto:field=google.cloud.dialogflow.cx.v3.TransitionRouteGroup.transition_routes
	TransitionRoutes []TransitionRouteObservedState `json:"transitionRoutes,omitempty"`
}

// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// +kubebuilder:resource:categories=gcp,shortName=gcpdialogflowcxtransitionroutegroup;gcpdialogflowcxtransitionroutegroups
// +kubebuilder:subresource:status
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/managed-by-kcc=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/system=true"
// +kubebuilder:printcolumn:name="Age",JSONPath=".metadata.creationTimestamp",type="date"
// +kubebuilder:printcolumn:name="Ready",JSONPath=".status.conditions[?(@.type=='Ready')].status",type="string",description="When 'True', the most recent reconcile of the resource succeeded"
// +kubebuilder:printcolumn:name="Status",JSONPath=".status.conditions[?(@.type=='Ready')].reason",type="string",description="The reason for the value in 'Ready'"
// +kubebuilder:printcolumn:name="Status Age",JSONPath=".status.conditions[?(@.type=='Ready')].lastTransitionTime",type="date",description="The last transition time for the value in 'Status'"

// DialogflowCXTransitionRouteGroup is the Schema for the DialogflowCXTransitionRouteGroup API
// +k8s:openapi-gen=true
type DialogflowCXTransitionRouteGroup struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +required
	Spec   DialogflowCXTransitionRouteGroupSpec   `json:"spec,omitempty"`
	Status DialogflowCXTransitionRouteGroupStatus `json:"status,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// DialogflowCXTransitionRouteGroupList contains a list of DialogflowCXTransitionRouteGroup
type DialogflowCXTransitionRouteGroupList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []DialogflowCXTransitionRouteGroup `json:"items"`
}

func init() {
	SchemeBuilder.Register(&DialogflowCXTransitionRouteGroup{}, &DialogflowCXTransitionRouteGroupList{})
}
