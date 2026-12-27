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

// API sources for AppEngineApplication, recorded by generate-types:
// +kcc:source:proto=https://github.com/googleapis/googleapis/blob/1765b559c42386788ff0c6412491277b4791107a/google/appengine/v1/application.proto
// +kcc:source:service-docs=https://cloud.google.com/appengine/docs/admin-api/
// +kcc:source:resource-docs=https://cloud.google.com/appengine/docs/admin-api/reference/rest/v1/apps

package v1alpha1

import (
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var AppEngineApplicationGVK = GroupVersion.WithKind("AppEngineApplication")

// AppEngineApplicationSpec defines the desired state of AppEngineApplication
// +kcc:spec:proto=google.appengine.v1.Application
// +kcc:required-from-proto
type AppEngineApplicationSpec struct {
	// The project that this resource belongs to.
	// +required
	ProjectRef *refsv1beta1.ProjectRef `json:"projectRef"`

	// The AppEngineApplication name. If not given, the metadata.name will be used.
	ResourceID *string `json:"resourceID,omitempty"`

	// HTTP path dispatch rules for requests to the application that do not
	//  explicitly target a service or version. Rules are order-dependent.
	//  Up to 20 dispatch rules can be supported.
	// +kcc:proto:field=google.appengine.v1.Application.dispatch_rules
	DispatchRules []URLDispatchRule `json:"dispatchRules,omitempty"`

	// Google Apps authentication domain that controls which users can access
	//  this application.
	//
	//  Defaults to open access for any Google Account.
	// +kcc:proto:field=google.appengine.v1.Application.auth_domain
	AuthDomain *string `json:"authDomain,omitempty"`

	// Location from which this application runs. Application instances
	//  run out of the data centers in the specified location, which is also where
	//  all of the application's end user content is stored.
	//
	//  Defaults to `us-central`.
	//
	//  View the list of
	//  [supported locations](https://cloud.google.com/appengine/docs/locations).
	// +kcc:proto:field=google.appengine.v1.Application.location_id
	LocationID *string `json:"locationID,omitempty"`

	// Cookie expiration policy for this application.
	// +kcc:proto:field=google.appengine.v1.Application.default_cookie_expiration
	DefaultCookieExpiration *string `json:"defaultCookieExpiration,omitempty"`

	// Serving status of this application.
	// +kcc:proto:field=google.appengine.v1.Application.serving_status
	ServingStatus *string `json:"servingStatus,omitempty"`

	// The service account associated with the application.
	//  This is the app-level default identity. If no identity provided during
	//  create version, Admin API will fallback to this one.
	// +kcc:proto:field=google.appengine.v1.Application.service_account
	ServiceAccountRef *refsv1beta1.IAMServiceAccountRef `json:"serviceAccountRef,omitempty"`

	// +kcc:proto:field=google.appengine.v1.Application.iap
	IAP *Application_IdentityAwareProxy `json:"iap,omitempty"`

	// The Google Container Registry domain used for storing managed build docker
	//  images for this application.
	// +kcc:proto:field=google.appengine.v1.Application.gcr_domain
	GcrDomain *string `json:"gcrDomain,omitempty"`

	// The type of the Cloud Firestore or Cloud Datastore database associated with
	//  this application.
	// +kcc:proto:field=google.appengine.v1.Application.database_type
	DatabaseType *string `json:"databaseType,omitempty"`

	// The feature specific settings to be used in the application.
	// +kcc:proto:field=google.appengine.v1.Application.feature_settings
	FeatureSettings *Application_FeatureSettings `json:"featureSettings,omitempty"`
}

// +kcc:proto=google.appengine.v1.Application.IdentityAwareProxy
type Application_IdentityAwareProxy struct {
	// Whether the serving infrastructure will authenticate and
	//  authorize all incoming requests.
	//
	//  If true, the `oauth2_client_id` and `oauth2_client_secret`
	//  fields must be non-empty.
	// +kcc:proto:field=google.appengine.v1.Application.IdentityAwareProxy.enabled
	Enabled *bool `json:"enabled,omitempty"`

	// OAuth2 client ID to use for the authentication flow.
	// +kcc:proto:field=google.appengine.v1.Application.IdentityAwareProxy.oauth2_client_id
	OAUTH2ClientID *string `json:"oauth2ClientID,omitempty"`

	// OAuth2 client secret to use for the authentication flow.
	//
	//  For security reasons, this value cannot be retrieved via the API.
	//  Instead, the SHA-256 hash of the value is returned in the
	//  `oauth2_client_secret_sha256` field.
	//
	//  @InputOnly
	// +kcc:proto:field=google.appengine.v1.Application.IdentityAwareProxy.oauth2_client_secret
	OAUTH2ClientSecret *string `json:"oauth2ClientSecret,omitempty"`
}

// AppEngineApplicationStatus defines the config connector machine state of AppEngineApplication
type AppEngineApplicationStatus struct {
	/* Conditions represent the latest available observations of the
	   object's current state. */
	Conditions []v1alpha1.Condition `json:"conditions,omitempty"`

	// ObservedGeneration is the generation of the resource that was most recently observed by the Config Connector controller. If this is equal to metadata.generation, then that means that the current reported status reflects the most recent desired state of the resource.
	ObservedGeneration *int64 `json:"observedGeneration,omitempty"`

	// A unique specifier for the AppEngineApplication resource in GCP.
	ExternalRef *string `json:"externalRef,omitempty"`

	// ObservedState is the state of the resource as most recently observed in GCP.
	ObservedState *AppEngineApplicationObservedState `json:"observedState,omitempty"`
}

// AppEngineApplicationObservedState is the state of the AppEngineApplication resource as most recently observed in GCP.
// +kcc:observedstate:proto=google.appengine.v1.Application
type AppEngineApplicationObservedState struct {
	// Identifier of the Application resource. This identifier is equivalent
	//  to the project ID of the Google Cloud Platform project where you want to
	//  deploy your application.
	//  Example: `myapp`.
	// +kcc:proto:field=google.appengine.v1.Application.id
	ID *string `json:"id,omitempty"`

	// Google Cloud Storage bucket that can be used for storing files
	//  associated with this application. This bucket is associated with the
	//  application and can be used by the gcloud deployment commands.
	//
	//  @OutputOnly
	// +kcc:proto:field=google.appengine.v1.Application.code_bucket
	CodeBucket *string `json:"codeBucket,omitempty"`

	// Hostname used to reach this application, as resolved by App Engine.
	//
	//  @OutputOnly
	// +kcc:proto:field=google.appengine.v1.Application.default_hostname
	DefaultHostname *string `json:"defaultHostname,omitempty"`

	// Google Cloud Storage bucket that can be used by this application to store
	//  content.
	//
	//  @OutputOnly
	// +kcc:proto:field=google.appengine.v1.Application.default_bucket
	DefaultBucket *string `json:"defaultBucket,omitempty"`

	// +kcc:proto:field=google.appengine.v1.Application.iap
	IAP *Application_IdentityAwareProxyObservedState `json:"iap,omitempty"`
}

// +kcc:proto=google.appengine.v1.Application.IdentityAwareProxy
type Application_IdentityAwareProxyObservedState struct {
	// Hex-encoded SHA-256 hash of the client secret.
	//
	//  @OutputOnly
	// +kcc:proto:field=google.appengine.v1.Application.IdentityAwareProxy.oauth2_client_secret_sha256
	OAUTH2ClientSecretSha256 *string `json:"oauth2ClientSecretSha256,omitempty"`
}

// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// +kubebuilder:resource:categories=gcp,shortName=gcpappengineapplication;gcpappengineapplications
// +kubebuilder:subresource:status
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/managed-by-kcc=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/system=true"
// +kubebuilder:printcolumn:name="Age",JSONPath=".metadata.creationTimestamp",type="date"
// +kubebuilder:printcolumn:name="Ready",JSONPath=".status.conditions[?(@.type=='Ready')].status",type="string",description="When 'True', the most recent reconcile of the resource succeeded"
// +kubebuilder:printcolumn:name="Status",JSONPath=".status.conditions[?(@.type=='Ready')].reason",type="string",description="The reason for the value in 'Ready'"
// +kubebuilder:printcolumn:name="Status Age",JSONPath=".status.conditions[?(@.type=='Ready')].lastTransitionTime",type="date",description="The last transition time for the value in 'Status'"

// AppEngineApplication is the Schema for the AppEngineApplication API
// +k8s:openapi-gen=true
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/experimental=true"
type AppEngineApplication struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +required
	Spec   AppEngineApplicationSpec   `json:"spec,omitempty"`
	Status AppEngineApplicationStatus `json:"status,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// AppEngineApplicationList contains a list of AppEngineApplication
type AppEngineApplicationList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []AppEngineApplication `json:"items"`
}

func init() {
	SchemeBuilder.Register(&AppEngineApplication{}, &AppEngineApplicationList{})
}
