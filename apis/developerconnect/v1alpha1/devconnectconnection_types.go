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

// API sources for DevConnectConnection, recorded by generate-types:
// +kcc:source:proto=https://github.com/googleapis/googleapis/blob/1765b559c42386788ff0c6412491277b4791107a/google/cloud/developerconnect/v1/developer_connect.proto
// +kcc:source:service-docs=https://cloud.google.com/developer-connect/docs/overview

package v1alpha1

import (
	parent "github.com/GoogleCloudPlatform/k8s-config-connector/apis/common/parent"
	kmsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/kms/v1beta1"
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	servicedirectoryv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/servicedirectory/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var DevConnectConnectionGVK = GroupVersion.WithKind("DevConnectConnection")

// DevConnectConnectionSpec defines the desired state of DevConnectConnection
// +kcc:spec:proto=google.cloud.developerconnect.v1.Connection
// +kcc:required-from-proto
type DevConnectConnectionSpec struct {
	*parent.ProjectAndLocationRef `json:",inline"`

	// The DevConnectConnection name. If not given, the metadata.name will be used.
	ResourceID *string `json:"resourceID,omitempty"`

	// Configuration for connections to github.com.
	// +kcc:proto:field=google.cloud.developerconnect.v1.Connection.github_config
	GithubConfig *GitHubConfig `json:"githubConfig,omitempty"`

	// Configuration for connections to an instance of GitHub Enterprise.
	// +kcc:proto:field=google.cloud.developerconnect.v1.Connection.github_enterprise_config
	GithubEnterpriseConfig *GitHubEnterpriseConfig `json:"githubEnterpriseConfig,omitempty"`

	// Configuration for connections to gitlab.com.
	// +kcc:proto:field=google.cloud.developerconnect.v1.Connection.gitlab_config
	GitlabConfig *GitLabConfig `json:"gitlabConfig,omitempty"`

	// Configuration for connections to an instance of GitLab Enterprise.
	// +kcc:proto:field=google.cloud.developerconnect.v1.Connection.gitlab_enterprise_config
	GitlabEnterpriseConfig *GitLabEnterpriseConfig `json:"gitlabEnterpriseConfig,omitempty"`

	// Configuration for connections to an instance of Bitbucket Data Center.
	// +kcc:proto:field=google.cloud.developerconnect.v1.Connection.bitbucket_data_center_config
	BitbucketDataCenterConfig *BitbucketDataCenterConfig `json:"bitbucketDataCenterConfig,omitempty"`

	// Configuration for connections to an instance of Bitbucket Clouds.
	// +kcc:proto:field=google.cloud.developerconnect.v1.Connection.bitbucket_cloud_config
	BitbucketCloudConfig *BitbucketCloudConfig `json:"bitbucketCloudConfig,omitempty"`

	// Optional. Labels as key value pairs
	// +kcc:proto:field=google.cloud.developerconnect.v1.Connection.labels
	Labels map[string]string `json:"labels,omitempty"`

	// Optional. If disabled is set to true, functionality is disabled for this
	//  connection. Repository based API methods and webhooks processing for
	//  repositories in this connection will be disabled.
	// +kcc:proto:field=google.cloud.developerconnect.v1.Connection.disabled
	Disabled *bool `json:"disabled,omitempty"`

	// Optional. Allows clients to store small amounts of arbitrary data.
	// +kcc:proto:field=google.cloud.developerconnect.v1.Connection.annotations
	Annotations map[string]string `json:"annotations,omitempty"`

	// Optional. The crypto key configuration. This field is used by the
	//  Customer-Managed Encryption Keys (CMEK) feature.
	// +kcc:proto:field=google.cloud.developerconnect.v1.Connection.crypto_key_config
	CryptoKeyConfig *CryptoKeyConfig `json:"cryptoKeyConfig,omitempty"`

	// Optional. Configuration for the git proxy feature. Enabling the git proxy
	//  allows clients to perform git operations on the repositories linked in the
	//  connection.
	// +kcc:proto:field=google.cloud.developerconnect.v1.Connection.git_proxy_config
	GitProxyConfig *GitProxyConfig `json:"gitProxyConfig,omitempty"`
}

// +kcc:proto=google.cloud.developerconnect.v1.GitHubConfig
type GitHubConfig struct {
	// Required. Immutable. The GitHub Application that was installed to the
	//  GitHub user or organization.
	// +kcc:proto:field=google.cloud.developerconnect.v1.GitHubConfig.github_app
	// +required
	GithubApp *string `json:"githubApp,omitempty"`

	// Optional. OAuth credential of the account that authorized the GitHub App.
	//  It is recommended to use a robot account instead of a human user account.
	//  The OAuth token must be tied to the GitHub App of this config.
	// +kcc:proto:field=google.cloud.developerconnect.v1.GitHubConfig.authorizer_credential
	AuthorizerCredential *OAuthCredential `json:"authorizerCredential,omitempty"`

	// Optional. GitHub App installation id.
	// +kcc:proto:field=google.cloud.developerconnect.v1.GitHubConfig.app_installation_id
	AppInstallationID *int64 `json:"appInstallationID,omitempty"`
}

// +kcc:proto=google.cloud.developerconnect.v1.GitHubEnterpriseConfig
type GitHubEnterpriseConfig struct {
	// Required. The URI of the GitHub Enterprise host this connection is for.
	// +kcc:proto:field=google.cloud.developerconnect.v1.GitHubEnterpriseConfig.host_uri
	// +required
	HostURI *string `json:"hostURI,omitempty"`

	// Optional. ID of the GitHub App created from the manifest.
	// +kcc:proto:field=google.cloud.developerconnect.v1.GitHubEnterpriseConfig.app_id
	AppID *int64 `json:"appID,omitempty"`

	// Optional. SecretManager resource containing the private key of the GitHub
	//  App, formatted as `projects/*/secrets/*/versions/*`.
	// +kcc:proto:field=google.cloud.developerconnect.v1.GitHubEnterpriseConfig.private_key_secret_version
	PrivateKeySecretVersionRef *refsv1beta1.SecretManagerSecretVersionRef `json:"privateKeySecretVersionRef,omitempty"`

	// Optional. SecretManager resource containing the webhook secret of the
	//  GitHub App, formatted as `projects/*/secrets/*/versions/*`.
	// +kcc:proto:field=google.cloud.developerconnect.v1.GitHubEnterpriseConfig.webhook_secret_secret_version
	WebhookSecretSecretVersionRef *refsv1beta1.SecretManagerSecretVersionRef `json:"webhookSecretSecretVersionRef,omitempty"`

	// Optional. ID of the installation of the GitHub App.
	// +kcc:proto:field=google.cloud.developerconnect.v1.GitHubEnterpriseConfig.app_installation_id
	AppInstallationID *int64 `json:"appInstallationID,omitempty"`

	// Optional. Configuration for using Service Directory to privately connect to
	//  a GitHub Enterprise server. This should only be set if the GitHub
	//  Enterprise server is hosted on-premises and not reachable by public
	//  internet. If this field is left empty, calls to the GitHub Enterprise
	//  server will be made over the public internet.
	// +kcc:proto:field=google.cloud.developerconnect.v1.GitHubEnterpriseConfig.service_directory_config
	ServiceDirectoryConfig *ServiceDirectoryConfig `json:"serviceDirectoryConfig,omitempty"`

	// Optional. SSL certificate to use for requests to GitHub Enterprise.
	// +kcc:proto:field=google.cloud.developerconnect.v1.GitHubEnterpriseConfig.ssl_ca_certificate
	SSLCACertificate *string `json:"sslCACertificate,omitempty"`
}

// +kcc:proto=google.cloud.developerconnect.v1.GitLabConfig
type GitLabConfig struct {
	// Required. Immutable. SecretManager resource containing the webhook secret
	//  of a GitLab project, formatted as `projects/*/secrets/*/versions/*`. This
	//  is used to validate webhooks.
	// +kcc:proto:field=google.cloud.developerconnect.v1.GitLabConfig.webhook_secret_secret_version
	// +required
	WebhookSecretSecretVersionRef *refsv1beta1.SecretManagerSecretVersionRef `json:"webhookSecretSecretVersionRef,omitempty"`

	// Required. A GitLab personal access token with the minimum `read_api` scope
	//  access and a minimum role of `reporter`. The GitLab Projects visible to
	//  this Personal Access Token will control which Projects Developer Connect
	//  has access to.
	// +kcc:proto:field=google.cloud.developerconnect.v1.GitLabConfig.read_authorizer_credential
	// +required
	ReadAuthorizerCredential *UserCredential `json:"readAuthorizerCredential,omitempty"`

	// Required. A GitLab personal access token with the minimum `api` scope
	//  access and a minimum role of `maintainer`. The GitLab Projects visible to
	//  this Personal Access Token will control which Projects Developer Connect
	//  has access to.
	// +kcc:proto:field=google.cloud.developerconnect.v1.GitLabConfig.authorizer_credential
	// +required
	AuthorizerCredential *UserCredential `json:"authorizerCredential,omitempty"`
}

// +kcc:proto=google.cloud.developerconnect.v1.GitLabEnterpriseConfig
type GitLabEnterpriseConfig struct {
	// Required. The URI of the GitLab Enterprise host this connection is for.
	// +kcc:proto:field=google.cloud.developerconnect.v1.GitLabEnterpriseConfig.host_uri
	// +required
	HostURI *string `json:"hostURI,omitempty"`

	// Required. Immutable. SecretManager resource containing the webhook secret
	//  of a GitLab project, formatted as `projects/*/secrets/*/versions/*`. This
	//  is used to validate webhooks.
	// +kcc:proto:field=google.cloud.developerconnect.v1.GitLabEnterpriseConfig.webhook_secret_secret_version
	// +required
	WebhookSecretSecretVersionRef *refsv1beta1.SecretManagerSecretVersionRef `json:"webhookSecretSecretVersionRef,omitempty"`

	// Required. A GitLab personal access token with the minimum `read_api` scope
	//  access and a minimum role of `reporter`. The GitLab Projects visible to
	//  this Personal Access Token will control which Projects Developer Connect
	//  has access to.
	// +kcc:proto:field=google.cloud.developerconnect.v1.GitLabEnterpriseConfig.read_authorizer_credential
	// +required
	ReadAuthorizerCredential *UserCredential `json:"readAuthorizerCredential,omitempty"`

	// Required. A GitLab personal access token with the minimum `api` scope
	//  access and a minimum role of `maintainer`. The GitLab Projects visible to
	//  this Personal Access Token will control which Projects Developer Connect
	//  has access to.
	// +kcc:proto:field=google.cloud.developerconnect.v1.GitLabEnterpriseConfig.authorizer_credential
	// +required
	AuthorizerCredential *UserCredential `json:"authorizerCredential,omitempty"`

	// Optional. Configuration for using Service Directory to privately connect to
	//  a GitLab Enterprise instance. This should only be set if the GitLab
	//  Enterprise server is hosted on-premises and not reachable by public
	//  internet. If this field is left empty, calls to the GitLab Enterprise
	//  server will be made over the public internet.
	// +kcc:proto:field=google.cloud.developerconnect.v1.GitLabEnterpriseConfig.service_directory_config
	ServiceDirectoryConfig *ServiceDirectoryConfig `json:"serviceDirectoryConfig,omitempty"`

	// Optional. SSL Certificate Authority certificate to use for requests to
	//  GitLab Enterprise instance.
	// +kcc:proto:field=google.cloud.developerconnect.v1.GitLabEnterpriseConfig.ssl_ca_certificate
	SSLCACertificate *string `json:"sslCACertificate,omitempty"`
}

// +kcc:proto=google.cloud.developerconnect.v1.BitbucketDataCenterConfig
type BitbucketDataCenterConfig struct {
	// Required. The URI of the Bitbucket Data Center host this connection is for.
	// +kcc:proto:field=google.cloud.developerconnect.v1.BitbucketDataCenterConfig.host_uri
	// +required
	HostURI *string `json:"hostURI,omitempty"`

	// Required. Immutable. SecretManager resource containing the webhook secret
	//  used to verify webhook events, formatted as
	//  `projects/*/secrets/*/versions/*`. This is used to validate webhooks.
	// +kcc:proto:field=google.cloud.developerconnect.v1.BitbucketDataCenterConfig.webhook_secret_secret_version
	// +required
	WebhookSecretSecretVersionRef *refsv1beta1.SecretManagerSecretVersionRef `json:"webhookSecretSecretVersionRef,omitempty"`

	// Required. An http access token with the minimum `Repository read` access.
	//  It's recommended to use a system account to generate the credentials.
	// +kcc:proto:field=google.cloud.developerconnect.v1.BitbucketDataCenterConfig.read_authorizer_credential
	// +required
	ReadAuthorizerCredential *UserCredential `json:"readAuthorizerCredential,omitempty"`

	// Required. An http access token with the minimum `Repository admin` scope
	//  access. This is needed to create webhooks. It's recommended to use a system
	//  account to generate these credentials.
	// +kcc:proto:field=google.cloud.developerconnect.v1.BitbucketDataCenterConfig.authorizer_credential
	// +required
	AuthorizerCredential *UserCredential `json:"authorizerCredential,omitempty"`

	// Optional. Configuration for using Service Directory to privately connect to
	//  a Bitbucket Data Center instance. This should only be set if the Bitbucket
	//  Data Center is hosted on-premises and not reachable by public internet. If
	//  this field is left empty, calls to the Bitbucket Data Center will be made
	//  over the public internet.
	// +kcc:proto:field=google.cloud.developerconnect.v1.BitbucketDataCenterConfig.service_directory_config
	ServiceDirectoryConfig *ServiceDirectoryConfig `json:"serviceDirectoryConfig,omitempty"`

	// Optional. SSL certificate authority to trust when making requests to
	//  Bitbucket Data Center.
	// +kcc:proto:field=google.cloud.developerconnect.v1.BitbucketDataCenterConfig.ssl_ca_certificate
	SSLCACertificate *string `json:"sslCACertificate,omitempty"`
}

// +kcc:proto=google.cloud.developerconnect.v1.BitbucketCloudConfig
type BitbucketCloudConfig struct {
	// Required. The Bitbucket Cloud Workspace ID to be connected to Google Cloud
	//  Platform.
	// +kcc:proto:field=google.cloud.developerconnect.v1.BitbucketCloudConfig.workspace
	// +required
	Workspace *string `json:"workspace,omitempty"`

	// Required. Immutable. SecretManager resource containing the webhook secret
	//  used to verify webhook events, formatted as
	//  `projects/*/secrets/*/versions/*`. This is used to validate and create
	//  webhooks.
	// +kcc:proto:field=google.cloud.developerconnect.v1.BitbucketCloudConfig.webhook_secret_secret_version
	// +required
	WebhookSecretSecretVersionRef *refsv1beta1.SecretManagerSecretVersionRef `json:"webhookSecretSecretVersionRef,omitempty"`

	// Required. An access token with the minimum `repository` access.
	//  It can either be a workspace, project or repository access token.
	//  It's recommended to use a system account to generate the credentials.
	// +kcc:proto:field=google.cloud.developerconnect.v1.BitbucketCloudConfig.read_authorizer_credential
	// +required
	ReadAuthorizerCredential *UserCredential `json:"readAuthorizerCredential,omitempty"`

	// Required. An access token with the minimum `repository`, `pullrequest` and
	//  `webhook` scope access. It can either be a workspace, project or repository
	//  access token. This is needed to create webhooks. It's recommended to use a
	//  system account to generate these credentials.
	// +kcc:proto:field=google.cloud.developerconnect.v1.BitbucketCloudConfig.authorizer_credential
	// +required
	AuthorizerCredential *UserCredential `json:"authorizerCredential,omitempty"`
}

// +kcc:proto=google.cloud.developerconnect.v1.CryptoKeyConfig
type CryptoKeyConfig struct {
	// Required. The name of the key which is used to encrypt/decrypt customer
	//  data. For key in Cloud KMS, the key should be in the format of
	//  `projects/*/locations/*/keyRings/*/cryptoKeys/*`.
	// +kcc:proto:field=google.cloud.developerconnect.v1.CryptoKeyConfig.key_reference
	// +required
	KeyReferenceRef *kmsv1beta1.KMSCryptoKeyRef `json:"keyReferenceRef,omitempty"`
}

// +kcc:proto=google.cloud.developerconnect.v1.GitProxyConfig
type GitProxyConfig struct {
	// Optional. Setting this to true allows the git proxy to be used for
	//  performing git operations on the repositories linked in the connection.
	// +kcc:proto:field=google.cloud.developerconnect.v1.GitProxyConfig.enabled
	Enabled *bool `json:"enabled,omitempty"`
}

// +kcc:proto=google.cloud.developerconnect.v1.OAuthCredential
type OAuthCredential struct {
	// Required. A SecretManager resource containing the OAuth token that
	//  authorizes the connection. Format: `projects/*/secrets/*/versions/*`.
	// +kcc:proto:field=google.cloud.developerconnect.v1.OAuthCredential.oauth_token_secret_version
	// +required
	OauthTokenSecretVersionRef *refsv1beta1.SecretManagerSecretVersionRef `json:"oauthTokenSecretVersionRef,omitempty"`
}

// +kcc:proto=google.cloud.developerconnect.v1.ServiceDirectoryConfig
type ServiceDirectoryConfig struct {
	// Required. The Service Directory service name.
	//  Format:
	//  projects/{project}/locations/{location}/namespaces/{namespace}/services/{service}.
	// +kcc:proto:field=google.cloud.developerconnect.v1.ServiceDirectoryConfig.service
	// +required
	ServiceRef *servicedirectoryv1beta1.ServiceDirectoryServiceRef `json:"serviceRef,omitempty"`
}

// +kcc:proto=google.cloud.developerconnect.v1.UserCredential
type UserCredential struct {
	// Required. A SecretManager resource containing the user token that
	//  authorizes the Developer Connect connection. Format:
	//  `projects/*/secrets/*/versions/*`.
	// +kcc:proto:field=google.cloud.developerconnect.v1.UserCredential.user_token_secret_version
	// +required
	UserTokenSecretVersionRef *refsv1beta1.SecretManagerSecretVersionRef `json:"userTokenSecretVersionRef,omitempty"`
}

// DevConnectConnectionStatus defines the config connector machine state of DevConnectConnection
type DevConnectConnectionStatus struct {
	/* Conditions represent the latest available observations of the
	   object's current state. */
	Conditions []v1alpha1.Condition `json:"conditions,omitempty"`

	// ObservedGeneration is the generation of the resource that was most recently observed by the Config Connector controller. If this is equal to metadata.generation, then that means that the current reported status reflects the most recent desired state of the resource.
	ObservedGeneration *int64 `json:"observedGeneration,omitempty"`

	// A unique specifier for the DevConnectConnection resource in GCP.
	ExternalRef *string `json:"externalRef,omitempty"`

	// ObservedState is the state of the resource as most recently observed in GCP.
	ObservedState *DevConnectConnectionObservedState `json:"observedState,omitempty"`
}

// DevConnectConnectionObservedState is the state of the DevConnectConnection resource as most recently observed in GCP.
// +kcc:observedstate:proto=google.cloud.developerconnect.v1.Connection
type DevConnectConnectionObservedState struct {
	// Configuration for connections to github.com.
	// +kcc:proto:field=google.cloud.developerconnect.v1.Connection.github_config
	GithubConfig *GitHubConfigObservedState `json:"githubConfig,omitempty"`

	// Configuration for connections to an instance of GitHub Enterprise.
	// +kcc:proto:field=google.cloud.developerconnect.v1.Connection.github_enterprise_config
	GithubEnterpriseConfig *GitHubEnterpriseConfigObservedState `json:"githubEnterpriseConfig,omitempty"`

	// Configuration for connections to gitlab.com.
	// +kcc:proto:field=google.cloud.developerconnect.v1.Connection.gitlab_config
	GitlabConfig *GitLabConfigObservedState `json:"gitlabConfig,omitempty"`

	// Configuration for connections to an instance of GitLab Enterprise.
	// +kcc:proto:field=google.cloud.developerconnect.v1.Connection.gitlab_enterprise_config
	GitlabEnterpriseConfig *GitLabEnterpriseConfigObservedState `json:"gitlabEnterpriseConfig,omitempty"`

	// Configuration for connections to an instance of Bitbucket Data Center.
	// +kcc:proto:field=google.cloud.developerconnect.v1.Connection.bitbucket_data_center_config
	BitbucketDataCenterConfig *BitbucketDataCenterConfigObservedState `json:"bitbucketDataCenterConfig,omitempty"`

	// Configuration for connections to an instance of Bitbucket Clouds.
	// +kcc:proto:field=google.cloud.developerconnect.v1.Connection.bitbucket_cloud_config
	BitbucketCloudConfig *BitbucketCloudConfigObservedState `json:"bitbucketCloudConfig,omitempty"`

	// Output only. [Output only] Create timestamp
	// +kcc:proto:field=google.cloud.developerconnect.v1.Connection.create_time
	CreateTime *string `json:"createTime,omitempty"`

	// Output only. [Output only] Update timestamp
	// +kcc:proto:field=google.cloud.developerconnect.v1.Connection.update_time
	UpdateTime *string `json:"updateTime,omitempty"`

	// Output only. [Output only] Delete timestamp
	// +kcc:proto:field=google.cloud.developerconnect.v1.Connection.delete_time
	DeleteTime *string `json:"deleteTime,omitempty"`

	// Output only. Installation state of the Connection.
	// +kcc:proto:field=google.cloud.developerconnect.v1.Connection.installation_state
	InstallationState *InstallationStateObservedState `json:"installationState,omitempty"`

	// Output only. Set to true when the connection is being set up or updated in
	//  the background.
	// +kcc:proto:field=google.cloud.developerconnect.v1.Connection.reconciling
	Reconciling *bool `json:"reconciling,omitempty"`

	// Output only. A system-assigned unique identifier for the Connection.
	// +kcc:proto:field=google.cloud.developerconnect.v1.Connection.uid
	Uid *string `json:"uid,omitempty"`

	// Optional. This checksum is computed by the server based on the value of
	//  other fields, and may be sent on update and delete requests to ensure the
	//  client has an up-to-date value before proceeding.
	// +kcc:proto:field=google.cloud.developerconnect.v1.Connection.etag
	Etag *string `json:"etag,omitempty"`
}

// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// +kubebuilder:resource:categories=gcp,shortName=gcpdevconnectconnection;gcpdevconnectconnections
// +kubebuilder:subresource:status
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/managed-by-kcc=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/system=true"
// +kubebuilder:printcolumn:name="Age",JSONPath=".metadata.creationTimestamp",type="date"
// +kubebuilder:printcolumn:name="Ready",JSONPath=".status.conditions[?(@.type=='Ready')].status",type="string",description="When 'True', the most recent reconcile of the resource succeeded"
// +kubebuilder:printcolumn:name="Status",JSONPath=".status.conditions[?(@.type=='Ready')].reason",type="string",description="The reason for the value in 'Ready'"
// +kubebuilder:printcolumn:name="Status Age",JSONPath=".status.conditions[?(@.type=='Ready')].lastTransitionTime",type="date",description="The last transition time for the value in 'Status'"

// DevConnectConnection is the Schema for the DevConnectConnection API
// +k8s:openapi-gen=true
type DevConnectConnection struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +required
	Spec   DevConnectConnectionSpec   `json:"spec,omitempty"`
	Status DevConnectConnectionStatus `json:"status,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// DevConnectConnectionList contains a list of DevConnectConnection
type DevConnectConnectionList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []DevConnectConnection `json:"items"`
}

func init() {
	SchemeBuilder.Register(&DevConnectConnection{}, &DevConnectConnectionList{})
}
