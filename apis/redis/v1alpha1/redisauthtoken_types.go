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

// API sources for RedisAuthToken, recorded by generate-types:
// +kcc:source:proto=https://github.com/googleapis/googleapis/blob/e7513c828b8db536fa12fc5493d541f323aedf90/google/cloud/redis/cluster/v1/cloud_redis_cluster.proto
// +kcc:source:service-docs=https://cloud.google.com/memorystore/docs/redis/
// +kcc:guess=source-link reason=verify-resource-docs-link
// +kcc:source:resource-docs=https://docs.cloud.google.com/memorystore/docs/redis/reference/rest/v1/projects.locations.clusters.tokenAuthUsers.authTokens

package v1alpha1

import (
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var RedisAuthTokenGVK = GroupVersion.WithKind("RedisAuthToken")

// RedisAuthTokenSpec defines the desired state of RedisAuthToken
// +kcc:spec:proto=google.cloud.redis.cluster.v1.AuthToken
// +kcc:required-from-proto
type RedisAuthTokenSpec struct {
	// The project that this resource belongs to.
	ProjectRef *refsv1beta1.ProjectRef `json:"projectRef"`

	// The location of this resource.
	Location *string `json:"location"`

	// A reference to the projects/{project}/locations/{location}/clusters/{cluster}/tokenAuthUsers/{token_auth_user} this resource belongs to.
	// +kcc:guess
	// TokenAuthUserRef *RedisTokenAuthUserRef `json:"tokenAuthUserRef,omitempty"`

	// The RedisAuthToken name. If not given, the metadata.name will be used.
	ResourceID *string `json:"resourceID,omitempty"`
}

// RedisAuthTokenStatus defines the config connector machine state of RedisAuthToken
type RedisAuthTokenStatus struct {
	/* Conditions represent the latest available observations of the
	   object's current state. */
	Conditions []v1alpha1.Condition `json:"conditions,omitempty"`

	// ObservedGeneration is the generation of the resource that was most recently observed by the Config Connector controller. If this is equal to metadata.generation, then that means that the current reported status reflects the most recent desired state of the resource.
	ObservedGeneration *int64 `json:"observedGeneration,omitempty"`

	// A unique specifier for the RedisAuthToken resource in GCP.
	ExternalRef *string `json:"externalRef,omitempty"`

	// ObservedState is the state of the resource as most recently observed in GCP.
	ObservedState *RedisAuthTokenObservedState `json:"observedState,omitempty"`
}

// RedisAuthTokenObservedState is the state of the RedisAuthToken resource as most recently observed in GCP.
// +kcc:observedstate:proto=google.cloud.redis.cluster.v1.AuthToken
type RedisAuthTokenObservedState struct {
	// Output only. The service generated authentication token used to connect to
	//  the Redis cluster.
	// +kcc:proto:field=google.cloud.redis.cluster.v1.AuthToken.token
	Token *string `json:"token,omitempty"`

	// Output only. Create time of the auth token.
	// +kcc:proto:field=google.cloud.redis.cluster.v1.AuthToken.create_time
	CreateTime *string `json:"createTime,omitempty"`

	// Output only. State of the auth token.
	// +kcc:proto:field=google.cloud.redis.cluster.v1.AuthToken.state
	State *string `json:"state,omitempty"`
}

// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// +kubebuilder:resource:categories=gcp,shortName=gcpredisauthtoken;gcpredisauthtokens
// +kubebuilder:subresource:status
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/managed-by-kcc=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/system=true"
// +kubebuilder:printcolumn:name="Age",JSONPath=".metadata.creationTimestamp",type="date"
// +kubebuilder:printcolumn:name="Ready",JSONPath=".status.conditions[?(@.type=='Ready')].status",type="string",description="When 'True', the most recent reconcile of the resource succeeded"
// +kubebuilder:printcolumn:name="Status",JSONPath=".status.conditions[?(@.type=='Ready')].reason",type="string",description="The reason for the value in 'Ready'"
// +kubebuilder:printcolumn:name="Status Age",JSONPath=".status.conditions[?(@.type=='Ready')].lastTransitionTime",type="date",description="The last transition time for the value in 'Status'"

// RedisAuthToken is the Schema for the RedisAuthToken API
// +k8s:openapi-gen=true
type RedisAuthToken struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +required
	Spec   RedisAuthTokenSpec   `json:"spec,omitempty"`
	Status RedisAuthTokenStatus `json:"status,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// RedisAuthTokenList contains a list of RedisAuthToken
type RedisAuthTokenList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []RedisAuthToken `json:"items"`
}

func init() {
	SchemeBuilder.Register(&RedisAuthToken{}, &RedisAuthTokenList{})
}
