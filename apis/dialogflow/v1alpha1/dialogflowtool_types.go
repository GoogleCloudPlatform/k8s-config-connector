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

// API sources for DialogflowTool, recorded by generate-types:
// +kcc:source:proto=https://github.com/googleapis/googleapis/blob/e7513c828b8db536fa12fc5493d541f323aedf90/google/cloud/dialogflow/v2/tool.proto
// +kcc:source:service-docs=https://cloud.google.com/dialogflow/
// +kcc:source:resource-docs=https://docs.cloud.google.com/dialogflow/docs/reference/rest/v2/projects.locations.tools

package v1alpha1

import (
	parent "github.com/GoogleCloudPlatform/k8s-config-connector/apis/common/parent"
	connectorsv1alpha1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/connectors/v1alpha1"
	secretmanagerv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/secretmanager/v1beta1"
	servicedirectoryv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/servicedirectory/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var DialogflowToolGVK = GroupVersion.WithKind("DialogflowTool")

// DialogflowToolSpec defines the desired state of DialogflowTool
// +kcc:spec:proto=google.cloud.dialogflow.v2.Tool
// +kcc:required-from-proto
type DialogflowToolSpec struct {
	*parent.ProjectAndLocationRef `json:",inline"`

	// The DialogflowTool name. If not given, the metadata.name will be used.
	ResourceID *string `json:"resourceID,omitempty"`

	// Required. A human readable short name of the tool, which should be unique
	//  within the project. It should only contain letters, numbers, and
	//  underscores, and it will be used by LLM to identify the tool.
	// +kcc:proto:field=google.cloud.dialogflow.v2.Tool.tool_key
	// +required
	ToolKey *string `json:"toolKey,omitempty"`

	// Optional. A human readable short name of the tool, to be shown on the UI.
	// +kcc:proto:field=google.cloud.dialogflow.v2.Tool.display_name
	DisplayName *string `json:"displayName,omitempty"`

	// Optional. A human readable description of the tool.
	// +kcc:proto:field=google.cloud.dialogflow.v2.Tool.description
	Description *string `json:"description,omitempty"`

	// Optional. Confirmation requirement for the actions. Each key is an action
	//  name in the action_schemas. If an action's confirmation requirement is
	//  unspecified (either the key is not present, or its value is
	//  CONFIRMATION_REQUIREMENT_UNSPECIFIED), the requirement is inferred from the
	//  action's method_type - confirmation is not required if and only if
	//  method_type is GET.
	// +kcc:proto:field=google.cloud.dialogflow.v2.Tool.action_confirmation_requirement
	ActionConfirmationRequirement map[string]string `json:"actionConfirmationRequirement,omitempty"`

	// Client side executed function specification.
	// +kcc:proto:field=google.cloud.dialogflow.v2.Tool.function_spec
	FunctionSpec *Tool_FunctionTool `json:"functionSpec,omitempty"`

	// Integration connectors tool specification.
	// +kcc:proto:field=google.cloud.dialogflow.v2.Tool.connector_spec
	ConnectorSpec *Tool_ConnectorTool `json:"connectorSpec,omitempty"`

	// OpenAPI tool.
	// +kcc:proto:field=google.cloud.dialogflow.v2.Tool.open_api_spec
	OpenAPISpec *Tool_OpenAPITool `json:"openAPISpec,omitempty"`
}

// +kcc:proto=google.cloud.dialogflow.v2.Tool.ConnectorTool
type Tool_ConnectorTool struct {
	// Required. The full resource name of the referenced Integration Connectors
	//  Connection. Format: 'projects/*/locations/*/connections/*'
	// +kcc:proto:field=google.cloud.dialogflow.v2.Tool.ConnectorTool.name
	// +required
	ConnectionRef *connectorsv1alpha1.ConnectorsConnectionRef `json:"connectionRef,omitempty"`

	// Required. Actions for the tool to use.
	// +kcc:proto:field=google.cloud.dialogflow.v2.Tool.ConnectorTool.actions
	// +required
	Actions []Tool_ConnectorTool_Action `json:"actions,omitempty"`
}

// +kcc:proto=google.cloud.dialogflow.v2.Tool.Authentication.ApiKeyConfig
type Tool_Authentication_APIKeyConfig struct {
	// Required. The parameter name or the header name of the API key.
	//  E.g., If the API request is "https://example.com/act?X-Api-Key=<API
	//  KEY>", "X-Api-Key" would be the parameter name.
	// +kcc:proto:field=google.cloud.dialogflow.v2.Tool.Authentication.ApiKeyConfig.key_name
	// +required
	KeyName *string `json:"keyName,omitempty"`

	// Optional. The API key. If the `secret_version_for_api_key` field is
	//  set, this field will be ignored.
	// +kcc:proto:field=google.cloud.dialogflow.v2.Tool.Authentication.ApiKeyConfig.api_key
	APIKey *string `json:"apiKey,omitempty"`

	// Optional. The name of the SecretManager secret version resource storing
	//  the API key. If this field is set, the `api_key` field will be ignored.
	//  Format: `projects/{project}/secrets/{secret}/versions/{version}`
	// +kcc:proto:field=google.cloud.dialogflow.v2.Tool.Authentication.ApiKeyConfig.secret_version_for_api_key
	SecretVersionForAPIKeyRef *secretmanagerv1beta1.SecretManagerSecretVersionRef `json:"secretVersionForAPIKeyRef,omitempty"`

	// Required. Key location in the request.
	// +kcc:proto:field=google.cloud.dialogflow.v2.Tool.Authentication.ApiKeyConfig.request_location
	// +required
	RequestLocation *string `json:"requestLocation,omitempty"`
}

// +kcc:proto=google.cloud.dialogflow.v2.Tool.Authentication.BearerTokenConfig
type Tool_Authentication_BearerTokenConfig struct {
	// Optional. The text token appended to the text `Bearer` to the request
	//  Authorization header.
	//  [Session parameters
	//  reference](https://cloud.google.com/dialogflow/cx/docs/concept/parameter#session-ref)
	//  can be used to pass the token dynamically, e.g.
	//  `$session.params.parameter-id`.
	// +kcc:proto:field=google.cloud.dialogflow.v2.Tool.Authentication.BearerTokenConfig.token
	Token *string `json:"token,omitempty"`

	// Optional. The name of the SecretManager secret version resource storing
	//  the Bearer token. If this field is set, the `token` field will be
	//  ignored. Format:
	//  `projects/{project}/secrets/{secret}/versions/{version}`
	// +kcc:proto:field=google.cloud.dialogflow.v2.Tool.Authentication.BearerTokenConfig.secret_version_for_token
	SecretVersionForTokenRef *secretmanagerv1beta1.SecretManagerSecretVersionRef `json:"secretVersionForTokenRef,omitempty"`
}

// +kcc:proto=google.cloud.dialogflow.v2.Tool.Authentication.OAuthConfig
type Tool_Authentication_OAuthConfig struct {
	// Required. OAuth grant types.
	// +kcc:proto:field=google.cloud.dialogflow.v2.Tool.Authentication.OAuthConfig.oauth_grant_type
	// +required
	OauthGrantType *string `json:"oauthGrantType,omitempty"`

	// Required. The client ID from the OAuth provider.
	// +kcc:proto:field=google.cloud.dialogflow.v2.Tool.Authentication.OAuthConfig.client_id
	// +required
	ClientID *string `json:"clientID,omitempty"`

	// Optional. The client secret from the OAuth provider. If the
	//  `secret_version_for_client_secret` field is set, this field will be
	//  ignored.
	// +kcc:proto:field=google.cloud.dialogflow.v2.Tool.Authentication.OAuthConfig.client_secret
	ClientSecret *string `json:"clientSecret,omitempty"`

	// Optional. The name of the SecretManager secret version resource storing
	//  the client secret. If this field is set, the `client_secret` field will
	//  be ignored. Format:
	//  `projects/{project}/secrets/{secret}/versions/{version}`
	// +kcc:proto:field=google.cloud.dialogflow.v2.Tool.Authentication.OAuthConfig.secret_version_for_client_secret
	SecretVersionForClientSecretRef *secretmanagerv1beta1.SecretManagerSecretVersionRef `json:"secretVersionForClientSecretRef,omitempty"`

	// Required. The token endpoint in the OAuth provider to exchange for an
	//  access token.
	// +kcc:proto:field=google.cloud.dialogflow.v2.Tool.Authentication.OAuthConfig.token_endpoint
	// +required
	TokenEndpoint *string `json:"tokenEndpoint,omitempty"`

	// Optional. The OAuth scopes to grant.
	// +kcc:proto:field=google.cloud.dialogflow.v2.Tool.Authentication.OAuthConfig.scopes
	Scopes []string `json:"scopes,omitempty"`
}

// +kcc:proto=google.cloud.dialogflow.v2.Tool.ServiceDirectoryConfig
type Tool_ServiceDirectoryConfig struct {
	// Required. The name of [Service
	//  Directory](https://cloud.google.com/service-directory) service.
	//  Format:
	//  `projects/<ProjectID>/locations/<LocationID>/namespaces/<NamespaceID>/services/<ServiceID>`.
	//  `LocationID` of the service directory must be the same as the location
	//  of the tool.
	// +kcc:proto:field=google.cloud.dialogflow.v2.Tool.ServiceDirectoryConfig.service
	// +required
	ServiceRef *servicedirectoryv1beta1.ServiceDirectoryServiceRef `json:"serviceRef,omitempty"`
}

// DialogflowToolStatus defines the config connector machine state of DialogflowTool
type DialogflowToolStatus struct {
	/* Conditions represent the latest available observations of the
	   object's current state. */
	Conditions []v1alpha1.Condition `json:"conditions,omitempty"`

	// ObservedGeneration is the generation of the resource that was most recently observed by the Config Connector controller. If this is equal to metadata.generation, then that means that the current reported status reflects the most recent desired state of the resource.
	ObservedGeneration *int64 `json:"observedGeneration,omitempty"`

	// A unique specifier for the DialogflowTool resource in GCP.
	ExternalRef *string `json:"externalRef,omitempty"`

	// ObservedState is the state of the resource as most recently observed in GCP.
	ObservedState *DialogflowToolObservedState `json:"observedState,omitempty"`
}

// DialogflowToolObservedState is the state of the DialogflowTool resource as most recently observed in GCP.
// +kcc:observedstate:proto=google.cloud.dialogflow.v2.Tool
type DialogflowToolObservedState struct {
	// Output only. Creation time of this tool.
	// +kcc:proto:field=google.cloud.dialogflow.v2.Tool.create_time
	CreateTime *string `json:"createTime,omitempty"`

	// Output only. Update time of this tool.
	// +kcc:proto:field=google.cloud.dialogflow.v2.Tool.update_time
	UpdateTime *string `json:"updateTime,omitempty"`

	// Output only. A read only boolean field reflecting Zone Separation
	//  status of the tool. If the field is absent, it means the status is unknown.
	// +kcc:proto:field=google.cloud.dialogflow.v2.Tool.satisfies_pzs
	SatisfiesPzs *bool `json:"satisfiesPzs,omitempty"`

	// Output only. A read only boolean field reflecting Zone Isolation status
	//  of the tool. If the field is absent, it means the status is unknown.
	// +kcc:proto:field=google.cloud.dialogflow.v2.Tool.satisfies_pzi
	SatisfiesPzi *bool `json:"satisfiesPzi,omitempty"`
}

// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// +kubebuilder:resource:categories=gcp,shortName=gcpdialogflowtool;gcpdialogflowtools
// +kubebuilder:subresource:status
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/managed-by-kcc=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/system=true"
// +kubebuilder:printcolumn:name="Age",JSONPath=".metadata.creationTimestamp",type="date"
// +kubebuilder:printcolumn:name="Ready",JSONPath=".status.conditions[?(@.type=='Ready')].status",type="string",description="When 'True', the most recent reconcile of the resource succeeded"
// +kubebuilder:printcolumn:name="Status",JSONPath=".status.conditions[?(@.type=='Ready')].reason",type="string",description="The reason for the value in 'Ready'"
// +kubebuilder:printcolumn:name="Status Age",JSONPath=".status.conditions[?(@.type=='Ready')].lastTransitionTime",type="date",description="The last transition time for the value in 'Status'"

// DialogflowTool is the Schema for the DialogflowTool API
// +k8s:openapi-gen=true
type DialogflowTool struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +required
	Spec   DialogflowToolSpec   `json:"spec,omitempty"`
	Status DialogflowToolStatus `json:"status,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// DialogflowToolList contains a list of DialogflowTool
type DialogflowToolList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []DialogflowTool `json:"items"`
}

func init() {
	SchemeBuilder.Register(&DialogflowTool{}, &DialogflowToolList{})
}
