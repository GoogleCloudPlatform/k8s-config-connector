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

// API sources for RunInstance, recorded by generate-types:
// +kcc:source:proto=https://github.com/googleapis/googleapis/blob/0e66c1130c431fd5a28e8d2e7f2dee012b1e76b6/google/cloud/run/v2/instance.proto
// +kcc:source:service-docs=https://cloud.google.com/run/
// +kcc:source:resource-docs=https://docs.cloud.google.com/run/docs/reference/rest/v2/projects.locations.instances

package v1alpha1

import (
	parent "github.com/GoogleCloudPlatform/k8s-config-connector/apis/common/parent"
	kmsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/kms/v1beta1"
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var RunInstanceGVK = GroupVersion.WithKind("RunInstance")

// RunInstanceSpec defines the desired state of RunInstance
// +kcc:spec:proto=google.cloud.run.v2.Instance
// +kcc:required-from-proto
type RunInstanceSpec struct {
	*parent.ProjectAndLocationRef `json:",inline"`

	// The RunInstance name. If not given, the metadata.name will be used.
	ResourceID *string `json:"resourceID,omitempty"`

	// User-provided description of the Instance. This field currently has a
	//  512-character limit.
	// +kcc:proto:field=google.cloud.run.v2.Instance.description
	Description *string `json:"description,omitempty"`

	// +kcc:proto:field=google.cloud.run.v2.Instance.labels
	Labels map[string]string `json:"labels,omitempty"`

	// +kcc:proto:field=google.cloud.run.v2.Instance.annotations
	Annotations map[string]string `json:"annotations,omitempty"`

	// Arbitrary identifier for the API client.
	// +kcc:proto:field=google.cloud.run.v2.Instance.client
	Client *string `json:"client,omitempty"`

	// Arbitrary version identifier for the API client.
	// +kcc:proto:field=google.cloud.run.v2.Instance.client_version
	ClientVersion *string `json:"clientVersion,omitempty"`

	// The launch stage as defined by [Google Cloud Platform
	//   Launch Stages](https://cloud.google.com/terms/launch-stages).
	//   Cloud Run supports `ALPHA`, `BETA`, and `GA`. If no value is specified,
	//   `GA` is assumed. Set the launch stage to a preview stage on input to allow
	//   use of preview features in that stage. On read (or output), describes
	//   whether the resource uses preview features.
	//
	//   For example, if `ALPHA` is provided as input, but only `BETA` and
	//   `GA`-level features are used, this field will be `BETA` on output.
	// +kcc:proto:field=google.cloud.run.v2.Instance.launch_stage
	LaunchStage *string `json:"launchStage,omitempty"`

	// Settings for the Binary Authorization feature.
	// +kcc:proto:field=google.cloud.run.v2.Instance.binary_authorization
	BinaryAuthorization *BinaryAuthorization `json:"binaryAuthorization,omitempty"`

	// Optional. VPC Access configuration to use for this Revision. For more
	//  information, visit
	//  https://cloud.google.com/run/docs/configuring/connecting-vpc.
	// +kcc:proto:field=google.cloud.run.v2.Instance.vpc_access
	VPCAccess *VPCAccess `json:"vpcAccess,omitempty"`

	// Optional. Email address of the IAM service account associated with the
	//  Instance.
	// +kcc:proto:field=google.cloud.run.v2.Instance.service_account
	ServiceAccountRef *refsv1beta1.IAMServiceAccountRef `json:"serviceAccountRef,omitempty"`

	// Required. Holds the single container that defines the unit of execution for
	//  this Instance.
	// +kcc:proto:field=google.cloud.run.v2.Instance.containers
	// +required
	Containers []Container `json:"containers,omitempty"`

	// Optional. Configuration for sandboxes.
	// +kcc:proto:field=google.cloud.run.v2.Instance.sandboxes
	Sandboxes *SandboxConfigurationWithRequired `json:"sandboxes,omitempty"`

	// A list of Volumes to make available to containers.
	// +kcc:proto:field=google.cloud.run.v2.Instance.volumes
	Volumes []Volume `json:"volumes,omitempty"`

	// A reference to a customer managed encryption key (CMEK) to use to encrypt
	//  this container image. For more information, go to
	//  https://cloud.google.com/run/docs/securing/using-cmek
	// +kcc:proto:field=google.cloud.run.v2.Instance.encryption_key
	EncryptionKeyRef *kmsv1beta1.KMSCryptoKeyRef `json:"encryptionKeyRef,omitempty"`

	// The action to take if the encryption key is revoked.
	// +kcc:proto:field=google.cloud.run.v2.Instance.encryption_key_revocation_action
	EncryptionKeyRevocationAction *string `json:"encryptionKeyRevocationAction,omitempty"`

	// If `encryption_key_revocation_action` is `SHUTDOWN`, the duration before
	//  shutting down all instances. The minimum increment is 1 hour.
	// +kcc:proto:field=google.cloud.run.v2.Instance.encryption_key_shutdown_duration
	EncryptionKeyShutdownDuration *string `json:"encryptionKeyShutdownDuration,omitempty"`

	// Optional. The node selector for the instance.
	// +kcc:proto:field=google.cloud.run.v2.Instance.node_selector
	NodeSelector *NodeSelectorWithRequired `json:"nodeSelector,omitempty"`

	// Optional. True if GPU zonal redundancy is disabled on this instance.
	// +kcc:proto:field=google.cloud.run.v2.Instance.gpu_zonal_redundancy_disabled
	GpuZonalRedundancyDisabled *bool `json:"gpuZonalRedundancyDisabled,omitempty"`

	// Optional. Provides the ingress settings for this Instance. On output,
	//  returns the currently observed ingress settings, or
	//  `INGRESS_TRAFFIC_UNSPECIFIED` if no revision is active.
	// +kcc:proto:field=google.cloud.run.v2.Instance.ingress
	Ingress *string `json:"ingress,omitempty"`

	// Optional. Disables IAM permission check for `run.routes.invoke` for callers
	//  of this Instance. For more information, visit
	//  https://cloud.google.com/run/docs/securing/managing-access#invoker_check.
	// +kcc:proto:field=google.cloud.run.v2.Instance.invoker_iam_disabled
	InvokerIAMDisabled *bool `json:"invokerIAMDisabled,omitempty"`

	// Optional. Disables public resolution of the default URI of this Instance.
	// +kcc:proto:field=google.cloud.run.v2.Instance.default_uri_disabled
	DefaultURIDisabled *bool `json:"defaultURIDisabled,omitempty"`

	// Optional. IAP settings on the Instance.
	// +kcc:proto:field=google.cloud.run.v2.Instance.iap_enabled
	IAPEnabled *bool `json:"iapEnabled,omitempty"`

	// Optional. Enables SSH access to the Instance.
	// +kcc:proto:field=google.cloud.run.v2.Instance.ssh_enabled
	SSHEnabled *bool `json:"sshEnabled,omitempty"`

	// Optional. Restart policy for the Instance.
	// +kcc:proto:field=google.cloud.run.v2.Instance.restart_policy
	RestartPolicy *string `json:"restartPolicy,omitempty"`
}

// RunInstanceStatus defines the config connector machine state of RunInstance
type RunInstanceStatus struct {
	/* Conditions represent the latest available observations of the
	   object's current state. */
	Conditions []v1alpha1.Condition `json:"conditions,omitempty"`

	// ObservedGeneration is the generation of the resource that was most recently observed by the Config Connector controller. If this is equal to metadata.generation, then that means that the current reported status reflects the most recent desired state of the resource.
	ObservedGeneration *int64 `json:"observedGeneration,omitempty"`

	// A unique specifier for the RunInstance resource in GCP.
	ExternalRef *string `json:"externalRef,omitempty"`

	// ObservedState is the state of the resource as most recently observed in GCP.
	ObservedState *RunInstanceObservedState `json:"observedState,omitempty"`
}

// RunInstanceObservedState is the state of the RunInstance resource as most recently observed in GCP.
// +kcc:observedstate:proto=google.cloud.run.v2.Instance
type RunInstanceObservedState struct {
	// Output only. Server assigned unique identifier for the trigger. The value
	//  is a UUID4 string and guaranteed to remain unchanged until the resource is
	//  deleted.
	// +kcc:proto:field=google.cloud.run.v2.Instance.uid
	Uid *string `json:"uid,omitempty"`

	// Output only. A number that monotonically increases every time the user
	//  modifies the desired state.
	//  Please note that unlike v1, this is an `int64` value. As with most Google
	//  APIs, its JSON representation will be a `string` instead of an `integer`.
	// +kcc:proto:field=google.cloud.run.v2.Instance.generation
	Generation *int64 `json:"generation,omitempty"`

	// Output only. The creation time.
	// +kcc:proto:field=google.cloud.run.v2.Instance.create_time
	CreateTime *string `json:"createTime,omitempty"`

	// Output only. The last-modified time.
	// +kcc:proto:field=google.cloud.run.v2.Instance.update_time
	UpdateTime *string `json:"updateTime,omitempty"`

	// Output only. The deletion time.
	// +kcc:proto:field=google.cloud.run.v2.Instance.delete_time
	DeleteTime *string `json:"deleteTime,omitempty"`

	// Output only. For a deleted resource, the time after which it will be
	//  permanently deleted.
	// +kcc:proto:field=google.cloud.run.v2.Instance.expire_time
	ExpireTime *string `json:"expireTime,omitempty"`

	// Output only. Email address of the authenticated creator.
	// +kcc:proto:field=google.cloud.run.v2.Instance.creator
	Creator *string `json:"creator,omitempty"`

	// Output only. Email address of the last authenticated modifier.
	// +kcc:proto:field=google.cloud.run.v2.Instance.last_modifier
	LastModifier *string `json:"lastModifier,omitempty"`

	// Required. Holds the single container that defines the unit of execution for
	//  this Instance.
	// +kcc:proto:field=google.cloud.run.v2.Instance.containers
	Containers []ContainerObservedState `json:"containers,omitempty"`

	// Output only. The generation of this Instance currently serving traffic. See
	//  comments in `reconciling` for additional information on reconciliation
	//  process in Cloud Run. Please note that unlike v1, this is an `int64` value.
	//  As with most Google APIs, its JSON representation will be a `string`
	//  instead of an `integer`.
	// +kcc:proto:field=google.cloud.run.v2.Instance.observed_generation
	ObservedGeneration *int64 `json:"observedGeneration,omitempty"`

	// Output only. The Google Console URI to obtain logs for the Instance.
	// +kcc:proto:field=google.cloud.run.v2.Instance.log_uri
	LogURI *string `json:"logURI,omitempty"`

	// Output only. The Condition of this Instance, containing its readiness
	//  status, and detailed error information in case it did not reach a serving
	//  state. See comments in `reconciling` for additional information on
	//  reconciliation process in Cloud Run.
	// +kcc:proto:field=google.cloud.run.v2.Instance.terminal_condition
	TerminalCondition *ConditionObservedState `json:"terminalCondition,omitempty"`

	// Output only. The Conditions of all other associated sub-resources. They
	//  contain additional diagnostics information in case the Instance does not
	//  reach its Serving state. See comments in `reconciling` for additional
	//  information on reconciliation process in Cloud Run.
	// +kcc:proto:field=google.cloud.run.v2.Instance.conditions
	Conditions []ConditionObservedState `json:"conditions,omitempty"`

	// Output only. Status information for each of the specified containers. The
	//  status includes the resolved digest for specified images.
	// +kcc:proto:field=google.cloud.run.v2.Instance.container_statuses
	ContainerStatuses []ContainerStatus `json:"containerStatuses,omitempty"`

	// Output only. Reserved for future use.
	// +kcc:proto:field=google.cloud.run.v2.Instance.satisfies_pzs
	SatisfiesPzs *bool `json:"satisfiesPzs,omitempty"`

	// Output only. All URLs serving traffic for this Instance.
	// +kcc:proto:field=google.cloud.run.v2.Instance.urls
	URLs []string `json:"urls,omitempty"`

	// Output only. Returns `true` if the Instance is currently being acted upon
	//  by the system to bring it into the desired state.
	//
	//  When a new Instance is created, or an existing one is updated, Cloud Run
	//  will asynchronously perform all necessary steps to bring the Instance to
	//  the desired serving state. This process is called reconciliation. While
	//  reconciliation is in process, `observed_generation` will have a transient
	//  value that might mismatch the intended state.
	//   Once reconciliation is over (and this field is `false`), there are two
	//  possible outcomes: reconciliation succeeded and the serving state matches
	//  the Instance, or there was an error, and reconciliation failed. This state
	//  can be found in `terminal_condition.state`.
	// +kcc:proto:field=google.cloud.run.v2.Instance.reconciling
	Reconciling *bool `json:"reconciling,omitempty"`

	// A system-generated fingerprint for this version of the
	//  resource. May be used to detect modification conflict during updates.
	// +kcc:proto:field=google.cloud.run.v2.Instance.etag
	Etag *string `json:"etag,omitempty"`
}

// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// +kubebuilder:resource:categories=gcp,shortName=gcpruninstance;gcpruninstances
// +kubebuilder:subresource:status
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/managed-by-kcc=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/system=true"
// +kubebuilder:printcolumn:name="Age",JSONPath=".metadata.creationTimestamp",type="date"
// +kubebuilder:printcolumn:name="Ready",JSONPath=".status.conditions[?(@.type=='Ready')].status",type="string",description="When 'True', the most recent reconcile of the resource succeeded"
// +kubebuilder:printcolumn:name="Status",JSONPath=".status.conditions[?(@.type=='Ready')].reason",type="string",description="The reason for the value in 'Ready'"
// +kubebuilder:printcolumn:name="Status Age",JSONPath=".status.conditions[?(@.type=='Ready')].lastTransitionTime",type="date",description="The last transition time for the value in 'Status'"

// RunInstance is the Schema for the RunInstance API
// +k8s:openapi-gen=true
type RunInstance struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +required
	Spec   RunInstanceSpec   `json:"spec,omitempty"`
	Status RunInstanceStatus `json:"status,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// RunInstanceList contains a list of RunInstance
type RunInstanceList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []RunInstance `json:"items"`
}

func init() {
	SchemeBuilder.Register(&RunInstance{}, &RunInstanceList{})
}
