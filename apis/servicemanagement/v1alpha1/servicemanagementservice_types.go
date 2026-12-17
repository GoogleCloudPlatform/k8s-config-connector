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

// API sources for ServiceManagementService, recorded by generate-types:
// +kcc:source:proto=https://github.com/googleapis/googleapis/blob/1765b559c42386788ff0c6412491277b4791107a/google/api/service.proto
// +kcc:source:service-docs=https://cloud.google.com/service-infrastructure/docs/service-management/reference/rest
// +kcc:source:resource-docs=https://cloud.google.com/service-infrastructure/docs/service-management/reference/rest/v1/services.configs

package v1alpha1

import (
	pubsubv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/pubsub/v1beta1"
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var ServiceManagementServiceGVK = GroupVersion.WithKind("ServiceManagementService")

// ServiceManagementServiceSpec defines the desired state of ServiceManagementService
// +kcc:spec:proto=google.api.Service
// +kcc:required-from-proto
type ServiceManagementServiceSpec struct {
	// The ServiceManagementManagedService that this ServiceManagementService belongs to.
	// +required
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="parentRef is immutable"
	ParentRef *ServiceManagementManagedServiceRef `json:"parentRef"`

	// The ServiceManagementService name. If not given, the metadata.name will be used.
	ResourceID *string `json:"resourceID,omitempty"`
	// The product title for this service, it is the name displayed in Google
	//  Cloud Console.
	// +kcc:proto:field=google.api.Service.title
	Title *string `json:"title,omitempty"`

	// The Google project that owns this service.
	// +kcc:proto:field=google.api.Service.producer_project_id
	ProducerProjectRef *refsv1beta1.ProjectRef `json:"producerProjectRef,omitempty"`

	// A list of API interfaces exported by this service. Only the `name` field
	//  of the [google.protobuf.Api][google.protobuf.Api] needs to be provided by
	//  the configuration author, as the remaining fields will be derived from the
	//  IDL during the normalization process. It is an error to specify an API
	//  interface here which cannot be resolved against the associated IDL files.
	// +kcc:proto:field=google.api.Service.apis
	APIs []API `json:"apis,omitempty"`

	// A list of all proto message types included in this API service.
	//  Types referenced directly or indirectly by the `apis` are automatically
	//  included.  Messages which are not referenced but shall be included, such as
	//  types used by the `google.protobuf.Any` type, should be listed here by
	//  name by the configuration author. Example:
	//
	//      types:
	//      - name: google.protobuf.Int32
	// +kcc:proto:field=google.api.Service.types
	Types []Type `json:"types,omitempty"`

	// A list of all enum types included in this API service.  Enums referenced
	//  directly or indirectly by the `apis` are automatically included.  Enums
	//  which are not referenced but shall be included should be listed here by
	//  name by the configuration author. Example:
	//
	//      enums:
	//      - name: google.someapi.v1.SomeEnum
	// +kcc:proto:field=google.api.Service.enums
	Enums []Enum `json:"enums,omitempty"`

	// Additional API documentation.
	// +kcc:proto:field=google.api.Service.documentation
	Documentation *Documentation `json:"documentation,omitempty"`

	// API backend configuration.
	// +kcc:proto:field=google.api.Service.backend
	Backend *Backend `json:"backend,omitempty"`

	// HTTP configuration.
	// +kcc:proto:field=google.api.Service.http
	HTTP *HTTP `json:"http,omitempty"`

	// Quota configuration.
	// +kcc:proto:field=google.api.Service.quota
	Quota *Quota `json:"quota,omitempty"`

	// Auth configuration.
	// +kcc:proto:field=google.api.Service.authentication
	Authentication *Authentication `json:"authentication,omitempty"`

	// Context configuration.
	// +kcc:proto:field=google.api.Service.context
	Context *Context `json:"context,omitempty"`

	// Configuration controlling usage of this service.
	// +kcc:proto:field=google.api.Service.usage
	Usage *Usage `json:"usage,omitempty"`

	// Configuration for network endpoints.  If this is empty, then an endpoint
	//  with the same name as the service is automatically generated to service all
	//  defined APIs.
	// +kcc:proto:field=google.api.Service.endpoints
	Endpoints []Endpoint `json:"endpoints,omitempty"`

	// Configuration for the service control plane.
	// +kcc:proto:field=google.api.Service.control
	Control *Control `json:"control,omitempty"`

	// Defines the logs used by this service.
	// +kcc:proto:field=google.api.Service.logs
	Logs []LogDescriptor `json:"logs,omitempty"`

	// Defines the metrics used by this service.
	// +kcc:proto:field=google.api.Service.metrics
	Metrics []MetricDescriptor `json:"metrics,omitempty"`

	// Defines the monitored resources used by this service. This is required
	//  by the [Service.monitoring][google.api.Service.monitoring] and
	//  [Service.logging][google.api.Service.logging] configurations.
	// +kcc:proto:field=google.api.Service.monitored_resources
	MonitoredResources []MonitoredResourceDescriptor `json:"monitoredResources,omitempty"`

	// Billing configuration.
	// +kcc:proto:field=google.api.Service.billing
	Billing *Billing `json:"billing,omitempty"`

	// Logging configuration.
	// +kcc:proto:field=google.api.Service.logging
	Logging *Logging `json:"logging,omitempty"`

	// Monitoring configuration.
	// +kcc:proto:field=google.api.Service.monitoring
	Monitoring *Monitoring `json:"monitoring,omitempty"`

	// System parameter configuration.
	// +kcc:proto:field=google.api.Service.system_parameters
	SystemParameters *SystemParameters `json:"systemParameters,omitempty"`

	// Settings for [Google Cloud Client
	//  libraries](https://cloud.google.com/apis/docs/cloud-client-libraries)
	//  generated from APIs defined as protocol buffers.
	// +kcc:proto:field=google.api.Service.publishing
	Publishing *Publishing `json:"publishing,omitempty"`

	// Obsolete. Do not use.
	//
	//  This field has no semantic meaning. The service config compiler always
	//  sets this field to `3`.
	// +kcc:proto:field=google.api.Service.config_version
	ConfigVersion *UInt32Value `json:"configVersion,omitempty"`
}

// ServiceManagementServiceStatus defines the config connector machine state of ServiceManagementService
type ServiceManagementServiceStatus struct {
	/* Conditions represent the latest available observations of the
	   object's current state. */
	Conditions []v1alpha1.Condition `json:"conditions,omitempty"`

	// ObservedGeneration is the generation of the resource that was most recently observed by the Config Connector controller. If this is equal to metadata.generation, then that means that the current reported status reflects the most recent desired state of the resource.
	ObservedGeneration *int64 `json:"observedGeneration,omitempty"`

	// A unique specifier for the ServiceManagementService resource in GCP.
	ExternalRef *string `json:"externalRef,omitempty"`

	// ObservedState is the state of the resource as most recently observed in GCP.
	ObservedState *ServiceManagementServiceObservedState `json:"observedState,omitempty"`
}

// ServiceManagementServiceObservedState is the state of the ServiceManagementService resource as most recently observed in GCP.
// +kcc:observedstate:proto=google.api.Service
type ServiceManagementServiceObservedState struct {
	// A unique ID for a specific instance of this message, typically assigned
	//  by the client for tracking purpose. Must be no longer than 63 characters
	//  and only lower case letters, digits, '.', '_' and '-' are allowed. If
	//  empty, the server may choose to generate one instead.
	// +kcc:proto:field=google.api.Service.id
	ID *string `json:"id,omitempty"`

	// Output only. The source information for this configuration if available.
	// +kcc:proto:field=google.api.Service.source_info
	SourceInfo *SourceInfo `json:"sourceInfo,omitempty"`
}

// +kcc:proto=google.api.CommonLanguageSettings
type CommonLanguageSettings struct {
	// The destination where API teams want this client library to be published.
	// +kcc:proto:field=google.api.CommonLanguageSettings.destinations
	Destinations []string `json:"destinations,omitempty"`

	// Configuration for which RPCs should be generated in the GAPIC client.
	// +kcc:proto:field=google.api.CommonLanguageSettings.selective_gapic_generation
	SelectiveGapicGeneration *SelectiveGapicGeneration `json:"selectiveGapicGeneration,omitempty"`
}

// +kcc:proto=google.api.MetricDescriptor.MetricDescriptorMetadata
type MetricDescriptor_MetricDescriptorMetadata struct {
	// The sampling period of metric data points. For metrics which are written
	//  periodically, consecutive data points are stored at this time interval,
	//  excluding data loss due to errors. Metrics with a higher granularity have
	//  a smaller sampling period.
	// +kcc:proto:field=google.api.MetricDescriptor.MetricDescriptorMetadata.sample_period
	SamplePeriod *string `json:"samplePeriod,omitempty"`

	// The delay of data points caused by ingestion. Data points older than this
	//  age are guaranteed to be ingested and available to be read, excluding
	//  data loss due to errors.
	// +kcc:proto:field=google.api.MetricDescriptor.MetricDescriptorMetadata.ingest_delay
	IngestDelay *string `json:"ingestDelay,omitempty"`

	// The scope of the timeseries data of the metric.
	// +kcc:proto:field=google.api.MetricDescriptor.MetricDescriptorMetadata.time_series_resource_hierarchy_level
	TimeSeriesResourceHierarchyLevel []string `json:"timeSeriesResourceHierarchyLevel,omitempty"`
}

// +kcc:proto=google.api.Usage
type Usage struct {
	// Requirements that must be satisfied before a consumer project can use the
	//  service. Each requirement is of the form <service.name>/<requirement-id>;
	//  for example 'serviceusage.googleapis.com/billing-enabled'.
	//
	//  For Google APIs, a Terms of Service requirement must be included here.
	//  Google Cloud APIs must include "serviceusage.googleapis.com/tos/cloud".
	//  Other Google APIs should include
	//  "serviceusage.googleapis.com/tos/universal". Additional ToS can be
	//  included based on the business needs.
	// +kcc:proto:field=google.api.Usage.requirements
	Requirements []string `json:"requirements,omitempty"`

	// A list of usage rules that apply to individual API methods.
	//
	//  **NOTE:** All service configuration rules follow "last one wins" order.
	// +kcc:proto:field=google.api.Usage.rules
	Rules []UsageRule `json:"rules,omitempty"`

	// The full resource name of a channel used for sending notifications to the
	//  service producer.
	//
	//  Google Service Management currently only supports
	//  [Google Cloud Pub/Sub](https://cloud.google.com/pubsub) as a notification
	//  channel. To use Google Cloud Pub/Sub as the channel, this must be the name
	//  of a Cloud Pub/Sub topic that uses the Cloud Pub/Sub topic name format
	//  documented in https://cloud.google.com/pubsub/docs/overview.
	// +kcc:proto:field=google.api.Usage.producer_notification_channel
	ProducerNotificationChannelRef *pubsubv1beta1.PubSubTopicRef `json:"producerNotificationChannelRef,omitempty"`
}

// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// +kubebuilder:resource:categories=gcp,shortName=gcpservicemanagementservice;gcpservicemanagementservices
// +kubebuilder:subresource:status
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/managed-by-kcc=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/system=true"
// +kubebuilder:printcolumn:name="Age",JSONPath=".metadata.creationTimestamp",type="date"
// +kubebuilder:printcolumn:name="Ready",JSONPath=".status.conditions[?(@.type=='Ready')].status",type="string",description="When 'True', the most recent reconcile of the resource succeeded"
// +kubebuilder:printcolumn:name="Status",JSONPath=".status.conditions[?(@.type=='Ready')].reason",type="string",description="The reason for the value in 'Ready'"
// +kubebuilder:printcolumn:name="Status Age",JSONPath=".status.conditions[?(@.type=='Ready')].lastTransitionTime",type="date",description="The last transition time for the value in 'Status'"

// ServiceManagementService is the Schema for the ServiceManagementService API
// +k8s:openapi-gen=true
type ServiceManagementService struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +required
	Spec   ServiceManagementServiceSpec   `json:"spec,omitempty"`
	Status ServiceManagementServiceStatus `json:"status,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// ServiceManagementServiceList contains a list of ServiceManagementService
type ServiceManagementServiceList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []ServiceManagementService `json:"items"`
}

func init() {
	SchemeBuilder.Register(&ServiceManagementService{}, &ServiceManagementServiceList{})
}
