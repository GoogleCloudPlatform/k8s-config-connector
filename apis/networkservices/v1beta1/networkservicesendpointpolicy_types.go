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
	k8sv1alpha1 "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var NetworkServicesEndpointPolicyGVK = GroupVersion.WithKind("NetworkServicesEndpointPolicy")

type EndpointpolicyAuthorizationPolicyRef struct {
	// Optional. This field specifies the URL of AuthorizationPolicy resource that applies authorization policies to the inbound traffic at the matched endpoints. Refer to Authorization. If this field is not specified, authorization is disabled(no authz checks) for this endpoint.
	//
	// Allowed value: The Google Cloud resource name of a `NetworkSecurityAuthorizationPolicy` resource (format: `projects/{{project}}/locations/{{location}}/authorizationPolicies/{{name}}`).
	External string `json:"external,omitempty"`

	// Name of the referent. More info: https://kubernetes.io/docs/concepts/overview/working-with-objects/names/#names
	Name string `json:"name,omitempty"`

	// Namespace of the referent. More info: https://kubernetes.io/docs/concepts/overview/working-with-objects/namespaces/
	Namespace string `json:"namespace,omitempty"`
}

type EndpointpolicyClientTlsPolicyRef struct {
	// Optional. A URL referring to a ClientTlsPolicy resource. ClientTlsPolicy can be set to specify the authentication for traffic from the proxy to the actual endpoints. More specifically, it is applied to the outgoing traffic from the proxy to the endpoint. This is typically used for sidecar model where the proxy identifies itself as endpoint to the control plane, with the connection between sidecar and endpoint requiring authentication. If this field is not set, authentication is disabled(open). Applicable only when EndpointPolicyType is SIDECAR_PROXY.
	//
	// Allowed value: The Google Cloud resource name of a `NetworkSecurityClientTLSPolicy` resource (format: `projects/{{project}}/locations/{{location}}/clientTlsPolicies/{{name}}`).
	External string `json:"external,omitempty"`

	// Name of the referent. More info: https://kubernetes.io/docs/concepts/overview/working-with-objects/names/#names
	Name string `json:"name,omitempty"`

	// Namespace of the referent. More info: https://kubernetes.io/docs/concepts/overview/working-with-objects/namespaces/
	Namespace string `json:"namespace,omitempty"`
}

type EndpointpolicyServerTlsPolicyRef struct {
	// Optional. A URL referring to ServerTlsPolicy resource. ServerTlsPolicy is used to determine the authentication policy to be applied to terminate the inbound traffic at the identified backends. If this field is not set, authentication is disabled(open) for this endpoint.
	//
	// Allowed value: The Google Cloud resource name of a `NetworkSecurityServerTLSPolicy` resource (format: `projects/{{project}}/locations/{{location}}/serverTlsPolicies/{{name}}`).
	External string `json:"external,omitempty"`

	// Name of the referent. More info: https://kubernetes.io/docs/concepts/overview/working-with-objects/names/#names
	Name string `json:"name,omitempty"`

	// Namespace of the referent. More info: https://kubernetes.io/docs/concepts/overview/working-with-objects/namespaces/
	Namespace string `json:"namespace,omitempty"`
}

type EndpointpolicyProjectRef struct {
	// The project for the resource
	//
	// Allowed value: The Google Cloud resource name of a `Project` resource (format: `projects/{{name}}`).
	External string `json:"external,omitempty"`

	// Name of the referent. More info: https://kubernetes.io/docs/concepts/overview/working-with-objects/names/#names
	Name string `json:"name,omitempty"`

	// Namespace of the referent. More info: https://kubernetes.io/docs/concepts/overview/working-with-objects/namespaces/
	Namespace string `json:"namespace,omitempty"`
}

// +kcc:proto=google.cloud.networkservices.v1.EndpointMatcher
type EndpointpolicyEndpointMatcher struct {
	// The matcher is based on node metadata presented by xDS clients.
	// +kcc:proto:field=google.cloud.networkservices.v1.EndpointMatcher.metadata_label_matcher
	MetadataLabelMatcher *EndpointpolicyMetadataLabelMatcher `json:"metadataLabelMatcher,omitempty"`
}

// +kcc:proto=google.cloud.networkservices.v1.EndpointMatcher.MetadataLabelMatcher
type EndpointpolicyMetadataLabelMatcher struct {
	// Specifies how matching should be done. Supported values are: MATCH_ANY: At least one of the Labels specified in the matcher should match the metadata presented by xDS client. MATCH_ALL: The metadata presented by the xDS client should contain all of the labels specified here. The selection is determined based on the best match. For example, suppose there are three EndpointPolicy resources P1, P2 and P3 and if P1 has a the matcher as MATCH_ANY , P2 has MATCH_ALL , and P3 has MATCH_ALL . If a client with label connects, the config from P1 will be selected. If a client with label connects, the config from P2 will be selected. If a client with label connects, the config from P3 will be selected. If there is more than one best match, (for example, if a config P4 with selector exists and if a client with label connects), an error will be thrown. Possible values: METADATA_LABEL_MATCH_CRITERIA_UNSPECIFIED, MATCH_ANY, MATCH_ALL
	// +kcc:proto:field=google.cloud.networkservices.v1.EndpointMatcher.MetadataLabelMatcher.metadata_label_match_criteria
	MetadataLabelMatchCriteria *string `json:"metadataLabelMatchCriteria,omitempty"`

	// The list of label value pairs that must match labels in the provided metadata based on filterMatchCriteria This list can have at most 64 entries. The list can be empty if the match criteria is MATCH_ANY, to specify a wildcard match (i.e this matches any client).
	// +kcc:proto:field=google.cloud.networkservices.v1.EndpointMatcher.MetadataLabelMatcher.metadata_labels
	MetadataLabels []EndpointpolicyMetadataLabels `json:"metadataLabels,omitempty"`
}

// +kcc:proto=google.cloud.networkservices.v1.EndpointMatcher.MetadataLabelMatcher.MetadataLabels
type EndpointpolicyMetadataLabels struct {
	// Required. Label name presented as key in xDS Node Metadata.
	// +kcc:proto:field=google.cloud.networkservices.v1.EndpointMatcher.MetadataLabelMatcher.MetadataLabels.label_name
	LabelName string `json:"labelName"`

	// Required. Label value presented as value corresponding to the above key, in xDS Node Metadata.
	// +kcc:proto:field=google.cloud.networkservices.v1.EndpointMatcher.MetadataLabelMatcher.MetadataLabels.label_value
	LabelValue string `json:"labelValue"`
}

// +kcc:proto=google.cloud.networkservices.v1.TrafficPortSelector
type EndpointpolicyTrafficPortSelector struct {
	// Optional. A list of ports. Can be port numbers or port range (example, specifies all ports from 80 to 90, including 80 and 90) or named ports or * to specify all ports. If the list is empty, all ports are selected.
	// +kcc:proto:field=google.cloud.networkservices.v1.TrafficPortSelector.ports
	Ports []string `json:"ports,omitempty"`
}

// +kcc:spec:proto=google.cloud.networkservices.v1.EndpointPolicy
type NetworkServicesEndpointPolicySpec struct {
	// +kcc:proto:field=google.cloud.networkservices.v1.EndpointPolicy.authorization_policy
	AuthorizationPolicyRef *EndpointpolicyAuthorizationPolicyRef `json:"authorizationPolicyRef,omitempty"`

	// +kcc:proto:field=google.cloud.networkservices.v1.EndpointPolicy.client_tls_policy
	ClientTlsPolicyRef *EndpointpolicyClientTlsPolicyRef `json:"clientTlsPolicyRef,omitempty"`

	// Optional. A free-text description of the resource. Max length 1024 characters.
	// +kcc:proto:field=google.cloud.networkservices.v1.EndpointPolicy.description
	Description *string `json:"description,omitempty"`

	// Required. A matcher that selects endpoints to which the policies should be applied.
	// +required
	// +kcc:proto:field=google.cloud.networkservices.v1.EndpointPolicy.endpoint_matcher
	EndpointMatcher *EndpointpolicyEndpointMatcher `json:"endpointMatcher"`

	// Immutable. The location for the resource
	Location string `json:"location"`

	// Immutable. The Project that this resource belongs to.
	// +required
	ProjectRef *EndpointpolicyProjectRef `json:"projectRef"`

	// Immutable. Optional. The name of the resource. Used for creation and acquisition. When unset, the value of `metadata.name` is used as the default.
	ResourceID *string `json:"resourceID,omitempty"`

	// +kcc:proto:field=google.cloud.networkservices.v1.EndpointPolicy.server_tls_policy
	ServerTlsPolicyRef *EndpointpolicyServerTlsPolicyRef `json:"serverTlsPolicyRef,omitempty"`

	// Optional. Port selector for the (matched) endpoints. If no port selector is provided, the matched config is applied to all ports.
	// +kcc:proto:field=google.cloud.networkservices.v1.EndpointPolicy.traffic_port_selector
	TrafficPortSelector *EndpointpolicyTrafficPortSelector `json:"trafficPortSelector,omitempty"`

	// Required. The type of endpoint config. This is primarily used to validate the configuration. Possible values: ENDPOINT_CONFIG_SELECTOR_TYPE_UNSPECIFIED, SIDECAR_PROXY, GRPC_SERVER
	// +kcc:proto:field=google.cloud.networkservices.v1.EndpointPolicy.type
	Type string `json:"type"`
}

type NetworkServicesEndpointPolicyStatus struct {
	// Conditions represent the latest available observations of the
	// object's current state.
	Conditions []k8sv1alpha1.Condition `json:"conditions,omitempty"`

	// ObservedGeneration is the generation of the resource that was most recently observed by the Config Connector controller. If this is equal to metadata.generation, then that means that the current reported status reflects the most recent desired state of the resource.
	ObservedGeneration *int `json:"observedGeneration,omitempty"`

	// A unique specifier for the NetworkServicesEndpointPolicy resource in GCP.
	ExternalRef *string `json:"externalRef,omitempty"`

	// Output only. The timestamp when the resource was created.
	// +kcc:proto:field=google.cloud.networkservices.v1.EndpointPolicy.create_time
	// +kubebuilder:validation:Format=date-time
	CreateTime *string `json:"createTime,omitempty"`

	// Output only. The timestamp when the resource was updated.
	// +kcc:proto:field=google.cloud.networkservices.v1.EndpointPolicy.update_time
	// +kubebuilder:validation:Format=date-time
	UpdateTime *string `json:"updateTime,omitempty"`
}

// +kcc:observedstate:proto=google.cloud.networkservices.v1.EndpointPolicy
type NetworkServicesEndpointPolicyObservedState struct {
}

// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// +kubebuilder:resource:categories=gcp,shortName=gcpnetworkservicesendpointpolicy;gcpnetworkservicesendpointpolicies
// +kubebuilder:subresource:status
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/dcl2crd=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/managed-by-kcc=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/stability-level=stable"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/system=true"
// +kubebuilder:printcolumn:name="Age",JSONPath=".metadata.creationTimestamp",type="date"
// +kubebuilder:printcolumn:name="Ready",JSONPath=".status.conditions[?(@.type=='Ready')].status",type="string",description="When 'True', the most recent reconcile of the resource succeeded"
// +kubebuilder:printcolumn:name="Status",JSONPath=".status.conditions[?(@.type=='Ready')].reason",type="string",description="The reason for the value in 'Ready'"
// +kubebuilder:printcolumn:name="Status Age",JSONPath=".status.conditions[?(@.type=='Ready')].lastTransitionTime",type="date",description="The last transition time for the value in 'Status'"

// NetworkServicesEndpointPolicy is the Schema for the NetworkServicesEndpointPolicy API
// +k8s:openapi-gen=true
type NetworkServicesEndpointPolicy struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +required
	Spec   NetworkServicesEndpointPolicySpec   `json:"spec,omitempty"`
	Status NetworkServicesEndpointPolicyStatus `json:"status,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// NetworkServicesEndpointPolicyList contains a list of NetworkServicesEndpointPolicy
type NetworkServicesEndpointPolicyList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []NetworkServicesEndpointPolicy `json:"items"`
}

func init() {
	SchemeBuilder.Register(&NetworkServicesEndpointPolicy{}, &NetworkServicesEndpointPolicyList{})
}
