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

// API sources for BigQueryAnalyticsHubSubscription, recorded by generate-types:
// +kcc:source:proto=https://github.com/googleapis/googleapis/blob/e7513c828b8db536fa12fc5493d541f323aedf90/google/cloud/bigquery/analyticshub/v1/analyticshub.proto
// +kcc:source:service-docs=https://cloud.google.com/bigquery/docs/analytics-hub-introduction
// +kcc:source:resource-docs=https://docs.cloud.google.com/bigquery/docs/reference/analytics-hub/rest/v1/projects.locations.subscriptions

package v1alpha1

import (
	parent "github.com/GoogleCloudPlatform/k8s-config-connector/apis/common/parent"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var BigQueryAnalyticsHubSubscriptionGVK = GroupVersion.WithKind("BigQueryAnalyticsHubSubscription")

// BigQueryAnalyticsHubSubscriptionSpec defines the desired state of BigQueryAnalyticsHubSubscription
// +kcc:spec:proto=google.cloud.bigquery.analyticshub.v1.Subscription
// +kcc:required-from-proto
// +kubebuilder:validation:XValidation:rule="(has(self.listingRef) ? 1 : 0) + (has(self.dataExchangeRef) ? 1 : 0) <= 1",message="At most one of listingRef or dataExchangeRef may be specified."
type BigQueryAnalyticsHubSubscriptionSpec struct {
	*parent.ProjectAndLocationRef `json:",inline"`

	// The BigQueryAnalyticsHubSubscription ID (which is server-generated). This field is acquire-only: if not given, a new subscription is created with a server-assigned ID; if given, Config Connector will acquire the existing subscription with this ID.
	ResourceID *string `json:"resourceID,omitempty"`

	// The source Listing to subscribe to. Exactly one of listingRef or dataExchangeRef must be specified.
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="listingRef is immutable"
	ListingRef *BigQueryAnalyticsHubListingRef `json:"listingRef,omitempty"`

	// The source Data Exchange to subscribe to. Exactly one of listingRef or dataExchangeRef must be specified.
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="dataExchangeRef is immutable"
	DataExchangeRef *BigQueryAnalyticsHubDataExchangeRef `json:"dataExchangeRef,omitempty"`

	// BigQuery destination dataset to foster subscribers' database.
	// +kcc:proto:field=google.cloud.bigquery.analyticshub.v1.Subscription.destination_dataset
	DestinationDataset *DestinationDataset `json:"destinationDataset,omitempty"`
}

// BigQueryAnalyticsHubSubscriptionStatus defines the config connector machine state of BigQueryAnalyticsHubSubscription
type BigQueryAnalyticsHubSubscriptionStatus struct {
	/* Conditions represent the latest available observations of the
	   object's current state. */
	Conditions []v1alpha1.Condition `json:"conditions,omitempty"`

	// ObservedGeneration is the generation of the resource that was most recently observed by the Config Connector controller. If this is equal to metadata.generation, then that means that the current reported status reflects the most recent desired state of the resource.
	ObservedGeneration *int64 `json:"observedGeneration,omitempty"`

	// A unique specifier for the BigQueryAnalyticsHubSubscription resource in GCP.
	ExternalRef *string `json:"externalRef,omitempty"`

	// ObservedState is the state of the resource as most recently observed in GCP.
	ObservedState *BigQueryAnalyticsHubSubscriptionObservedState `json:"observedState,omitempty"`
}

// BigQueryAnalyticsHubSubscriptionObservedState is the state of the BigQueryAnalyticsHubSubscription resource as most recently observed in GCP.
// +kcc:observedstate:proto=google.cloud.bigquery.analyticshub.v1.Subscription
type BigQueryAnalyticsHubSubscriptionObservedState struct {
	// Output only. Resource name of the source Listing.
	//  e.g. projects/123/locations/us/dataExchanges/456/listings/789
	// +kcc:proto:field=google.cloud.bigquery.analyticshub.v1.Subscription.listing
	Listing *string `json:"listing,omitempty"`

	// Output only. Resource name of the source Data Exchange.
	//  e.g. projects/123/locations/us/dataExchanges/456
	// +kcc:proto:field=google.cloud.bigquery.analyticshub.v1.Subscription.data_exchange
	DataExchange *string `json:"dataExchange,omitempty"`

	// Output only. Timestamp when the subscription was created.
	// +kcc:proto:field=google.cloud.bigquery.analyticshub.v1.Subscription.creation_time
	CreationTime *string `json:"creationTime,omitempty"`

	// Output only. Timestamp when the subscription was last modified.
	// +kcc:proto:field=google.cloud.bigquery.analyticshub.v1.Subscription.last_modify_time
	LastModifyTime *string `json:"lastModifyTime,omitempty"`

	// Output only. Organization of the project this subscription belongs to.
	// +kcc:proto:field=google.cloud.bigquery.analyticshub.v1.Subscription.organization_id
	OrganizationID *string `json:"organizationID,omitempty"`

	// Output only. Display name of the project of this subscription.
	// +kcc:proto:field=google.cloud.bigquery.analyticshub.v1.Subscription.organization_display_name
	OrganizationDisplayName *string `json:"organizationDisplayName,omitempty"`

	// Output only. Current state of the subscription.
	// +kcc:proto:field=google.cloud.bigquery.analyticshub.v1.Subscription.state
	State *string `json:"state,omitempty"`

	// Output only. Map of listing resource names to associated linked resource,
	//  e.g. projects/123/locations/us/dataExchanges/456/listings/789
	//  ->
	//  projects/123/datasets/my_dataset
	//
	//  For listing-level subscriptions, this is a map of size 1.
	//  Only contains values if state == STATE_ACTIVE.
	// +kcc:proto:field=google.cloud.bigquery.analyticshub.v1.Subscription.linked_dataset_map
	LinkedDatasetMap map[string]Subscription_LinkedResourceObservedState `json:"linkedDatasetMap,omitempty"`

	// Output only. Email of the subscriber.
	// +kcc:proto:field=google.cloud.bigquery.analyticshub.v1.Subscription.subscriber_contact
	SubscriberContact *string `json:"subscriberContact,omitempty"`

	// Output only. Linked resources created in the subscription. Only contains
	//  values if state = STATE_ACTIVE.
	// +kcc:proto:field=google.cloud.bigquery.analyticshub.v1.Subscription.linked_resources
	LinkedResources []Subscription_LinkedResourceObservedState `json:"linkedResources,omitempty"`

	// Output only. Listing shared asset type.
	// +kcc:proto:field=google.cloud.bigquery.analyticshub.v1.Subscription.resource_type
	ResourceType *string `json:"resourceType,omitempty"`

	// Output only. This is set if this is a commercial subscription i.e. if this
	//  subscription was created from subscribing to a commercial listing.
	// +kcc:proto:field=google.cloud.bigquery.analyticshub.v1.Subscription.commercial_info
	CommercialInfo *Subscription_CommercialInfoObservedState `json:"commercialInfo,omitempty"`

	// Output only. By default, false.
	//  If true, the Subscriber agreed to the email sharing mandate
	//  that is enabled for DataExchange/Listing.
	// +kcc:proto:field=google.cloud.bigquery.analyticshub.v1.Subscription.log_linked_dataset_query_user_email
	LogLinkedDatasetQueryUserEmail *bool `json:"logLinkedDatasetQueryUserEmail,omitempty"`
}

// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// +kubebuilder:resource:categories=gcp,shortName=gcpbigqueryanalyticshubsubscription;gcpbigqueryanalyticshubsubscriptions
// +kubebuilder:subresource:status
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/managed-by-kcc=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/system=true"
// +kubebuilder:printcolumn:name="Age",JSONPath=".metadata.creationTimestamp",type="date"
// +kubebuilder:printcolumn:name="Ready",JSONPath=".status.conditions[?(@.type=='Ready')].status",type="string",description="When 'True', the most recent reconcile of the resource succeeded"
// +kubebuilder:printcolumn:name="Status",JSONPath=".status.conditions[?(@.type=='Ready')].reason",type="string",description="The reason for the value in 'Ready'"
// +kubebuilder:printcolumn:name="Status Age",JSONPath=".status.conditions[?(@.type=='Ready')].lastTransitionTime",type="date",description="The last transition time for the value in 'Status'"

// BigQueryAnalyticsHubSubscription is the Schema for the BigQueryAnalyticsHubSubscription API
// +k8s:openapi-gen=true
type BigQueryAnalyticsHubSubscription struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +required
	Spec   BigQueryAnalyticsHubSubscriptionSpec   `json:"spec,omitempty"`
	Status BigQueryAnalyticsHubSubscriptionStatus `json:"status,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// BigQueryAnalyticsHubSubscriptionList contains a list of BigQueryAnalyticsHubSubscription
type BigQueryAnalyticsHubSubscriptionList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []BigQueryAnalyticsHubSubscription `json:"items"`
}

func init() {
	SchemeBuilder.Register(&BigQueryAnalyticsHubSubscription{}, &BigQueryAnalyticsHubSubscriptionList{})
}
