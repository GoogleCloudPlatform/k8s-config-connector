// Copyright 2022 Google LLC
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package v1beta1

import (
	"github.com/GoogleCloudPlatform/k8s-config-connector/operator/pkg/k8s"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/intstr"
	addonv1alpha1 "sigs.k8s.io/kubebuilder-declarative-pattern/pkg/patterns/addon/pkg/apis/v1alpha1"
)

// ConfigConnectorSpec defines the desired state of ConfigConnector
type ConfigConnectorSpec struct {
	addonv1alpha1.CommonSpec `json:"-"`
	// The Google Service Account to be used by Config Connector to authenticate with Google Cloud APIs. This field is used only when running in cluster mode with Workload Identity enabled.
	// See Google Kubernetes Engine (GKE) workload-identity (https://cloud.google.com/kubernetes-engine/docs/how-to/workload-identity) for details. This field cannot be specified together with `credentialSecretName`.
	// For namespaced mode, use `googleServiceAccount` in ConfigConnectorContext CRD to specify the Google Service Account to be used to authenticate with Google Cloud APIs per namespace.
	GoogleServiceAccount string `json:"googleServiceAccount,omitempty"`

	// The Kubernetes secret that contains the Google Service Account Key's credentials to be used by ConfigConnector to authenticate with Google Cloud APIs. This field is used only when in cluster mode.
	// It's recommended to use `googleServiceAccount` when running ConfigConnector in Google Kubernetes Engine (GKE) clusters with Workload Identity enabled.
	// This field cannot be specified together with `googleServiceAccount`.
	CredentialSecretName string `json:"credentialSecretName,omitempty"`

	// The mode that Config Connector will run in. This can be either 'cluster' or 'namespaced'. The default is 'namespaced'.
	// Cluster mode uses a single Google Service Account to create and manage resources, even if you are using Config Connector to manage multiple Projects.
	// You must specify either `credentialSecretName` or `googleServiceAccount` when in cluster mode, but not both.
	// Namespaced mode allows you to use different Google service accounts for different Projects.
	// When in namespaced mode, you must create a ConfigConnectorContext object per namespace that you want to enable Config Connector in, and each must set `googleServiceAccount` to specify the Google Service Account to be used to authenticate with Google Cloud APIs for the namespace.
	//+kubebuilder:validation:Enum=cluster;namespaced
	Mode string `json:"mode,omitempty"`

	// The actuation mode of Config Connector controls how resources are actuated onto the cloud provider.
	// This can be either 'Reconciling' or 'Paused'.
	// In 'Paused', k8s resources are still reconciled with the api server but not actuated onto the cloud provider.
	// If Config Connector is running in 'namespaced' mode, then the value in ConfigConnectorContext (CCC) takes precedence.
	// If CCC doesn't define a value but ConfigConnector (CC) does, we defer to that value. Otherwise,
	// the default is 'Reconciling' where resources get actuated.
	//+kubebuilder:validation:Enum=Reconciling;Paused
	//+kubebuilder:validation:Optional
	Actuation ActuationMode `json:"actuationMode,omitempty"`

	// StateIntoSpec is the user override of the default value for the
	// 'cnrm.cloud.google.com/state-into-spec' annotation if the annotation is
	// unset for a resource.
	// If the field is set in both the ConfigConnector object and the
	// ConfigConnectorContext object is in the namespaced mode, then the value
	// in the ConfigConnectorContext object will be used.
	// 'Absent' means that unspecified fields in the resource spec stay
	// unspecified after successful reconciliation.
	// 'Merge' means that unspecified fields in the resource spec are populated
	// after a successful reconciliation if those unspecified fields are
	// computed/defaulted by the API. It is only applicable to resources
	// supporting the 'Merge' option.
	//+kubebuilder:validation:Enum=Absent;Merge
	//+kubebuilder:validation:Optional
	StateIntoSpec *StateIntoSpecValue `json:"stateIntoSpec,omitempty"`

	// ConfigConnector specific experiments
	Experiments *CCExperiments `json:"experiments,omitempty"`
}

type CCExperiments struct {
	// MultiClusterLease defines configuration specific to multi-cluster leader election.
	// +optional
	MultiClusterLease *MultiClusterLeaseSpec `json:"multiClusterLease,omitempty"`

	// ResourceSettings allows specifying which resources to enable or disable.
	// +optional
	ResourceSettings *ResourceSettings `json:"resourceSettings,omitempty"`

	// MaxConcurrentReconcilesOverrides allows specifying the maximum number of concurrent reconciles
	// for a given resource kind. Keyed by Kind.group (e.g. BigQueryDataset.bigquery.cnrm.cloud.google.com: 50).
	// +optional
	MaxConcurrentReconcilesOverrides map[string]int `json:"maxConcurrentReconcilesOverrides,omitempty"`

	// RolloutStrategy controls how global configuration changes (such as resourceSettings)
	// that require controller-manager pod restarts are rolled out across per-namespace
	// cnrm-controller-manager StatefulSets in namespaced mode.
	// When omitted, global configuration changes roll out gradually using the default
	// maxUnavailable of "10%" (minimum 1).
	// +optional
	RolloutStrategy *RolloutStrategy `json:"rolloutStrategy,omitempty"`
}

// RolloutStrategy configures gradual rolling restarts of per-namespace
// cnrm-controller-manager StatefulSets when global ConfigConnector experiment
// settings change in namespaced mode.
type RolloutStrategy struct {
	// MaxUnavailable is the maximum number of per-namespace cnrm-controller-manager
	// StatefulSets that may be simultaneously unavailable (rolling out or not yet ready)
	// during a global configuration change.
	// Value can be an absolute positive integer (e.g., 5) or a percentage of existing active
	// per-namespace controller-manager StatefulSets (e.g., "10%").
	// Absolute number is calculated from percentage by rounding down, with a minimum of 1.
	// Set to "100%" to update all namespaces immediately without throttling.
	// Defaults to "10%" (minimum 1).
	// +optional
	// +kubebuilder:validation:XValidation:rule="type(self) == int ? (self >= 1 && self <= 2147483647) : (type(self) == string && self.matches('^([1-9][0-9]?|100)%$'))",message="maxUnavailable must be a positive 32-bit integer (>= 1) or a percentage between 1% and 100%"
	MaxUnavailable *intstr.IntOrString `json:"maxUnavailable,omitempty"`
}

type ResourceSettingsMode string

const (
	ResourceSettingsModeInclude ResourceSettingsMode = "include"
	ResourceSettingsModeExclude ResourceSettingsMode = "exclude"
)

type ResourceSettings struct {
	// Mode controls whether the resources are included or excluded.
	// Defaults to "exclude" (Exclusion mode).
	// +optional
	Mode ResourceSettingsMode `json:"mode,omitempty"`

	// Resources is the list of resources to include or exclude.
	// +optional
	Resources []ResourceFilter `json:"resources,omitempty"`
}

type ResourceFilter struct {
	// Group is the API group of the resource.
	// +required
	Group *string `json:"group"`

	// Kind is the Kind of the resource.
	// +optional
	Kind *string `json:"kind,omitempty"`
}

// MultiClusterLeaseSpec defines the configuration for a multi-cluster lease.
// +kubebuilder:validation:XValidation:rule="!has(self.clusterCandidateIdentity)",message="clusterCandidateIdentity is no longer supported; set gkeCluster to the GKE cluster that this Config Connector runs in"
type MultiClusterLeaseSpec struct {
	// The name of the MultiClusterLease object that KCC will create.
	LeaseName string `json:"leaseName"`
	// The namespace where the MultiClusterLease object will be created.
	Namespace string `json:"namespace"`

	// Deprecated: Use gkeCluster instead. Setting this field is rejected, and it will be
	// removed in a future release.
	// +optional
	ClusterCandidateIdentity string `json:"clusterCandidateIdentity,omitempty"`

	// GKECluster is the GKE cluster that this Config Connector runs in. Its resource name,
	// projects/<project>/locations/<location>/clusters/<name>, is this cluster's identity in
	// the election, so it must be unique across the clusters in the election. Standby clusters
	// use the leader's identity to sync resources from the leader's cluster.
	// +required
	GKECluster *GKECluster `json:"gkeCluster"`

	// LeaderEndpointType selects the control plane endpoint that this cluster uses to reach
	// the leader's cluster when syncing resources: Default, DNS or PrivateIP.
	// +optional
	// +kubebuilder:validation:Enum=Default;DNS;PrivateIP
	// +kubebuilder:default=Default
	LeaderEndpointType string `json:"leaderEndpointType,omitempty"`

	// ResourceReplicationMode specifies how the resources will be synced to the passive clusters.
	// Can be either 'Status', 'Full', or 'Disabled'.
	// 'Status' (default) means only the status field (and occasionally essential fields like spec.resourceID) are synced.
	// 'Full' means both the spec and status are synced.
	// 'Disabled' means resource replication is completely turned off for this lease.
	// +optional
	// +kubebuilder:validation:Enum=Status;Full;Disabled
	// +kubebuilder:default=Status
	ResourceReplicationMode string `json:"resourceReplicationMode,omitempty"`
}

// GKECluster identifies a GKE cluster.
type GKECluster struct {
	// Project is the ID of the Google Cloud project that hosts the cluster.
	// +required
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:Pattern=`^[^/]+$`
	Project string `json:"project"`
	// Location is the region or zone of the cluster, for example "us-central1".
	// +required
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:Pattern=`^[^/]+$`
	Location string `json:"location"`
	// Name is the name of the cluster.
	// +required
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:Pattern=`^[^/]+$`
	Name string `json:"name"`
}

// Values of MultiClusterLeaseSpec.LeaderEndpointType.
const (
	LeaderEndpointTypeDefault   = "Default"
	LeaderEndpointTypeDNS       = "DNS"
	LeaderEndpointTypePrivateIP = "PrivateIP"
)

// ConfigConnectorStatus defines the observed state of ConfigConnector
type ConfigConnectorStatus struct {
	addonv1alpha1.CommonStatus `json:",inline"`
}

// +kubebuilder:object:root=true
// +kubebuilder:resource:path=configconnectors,scope=Cluster
// +kubebuilder:storageversion
// +kubebuilder:subresource:status
// +kubebuilder:printcolumn:name="Age",type="date",JSONPath=".metadata.creationTimestamp"
// +kubebuilder:printcolumn:name="Healthy",type=string,JSONPath=".status.healthy", description="When 'true' the most recent reconcile of the ConfigConnector object succeeded"

// ConfigConnector is the Schema for the configconnectors API
type ConfigConnector struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   ConfigConnectorSpec   `json:"spec,omitempty"`
	Status ConfigConnectorStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// ConfigConnectorList contains a list of ConfigConnector
type ConfigConnectorList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []ConfigConnector `json:"items"`
}

func init() {
	SchemeBuilder.Register(&ConfigConnector{}, &ConfigConnectorList{})
}

func (c *ConfigConnector) ComponentName() string {
	return "configconnector"
}

func (c *ConfigConnector) CommonSpec() addonv1alpha1.CommonSpec {
	return c.Spec.CommonSpec
}

func (c *ConfigConnector) GetCommonStatus() addonv1alpha1.CommonStatus {
	return c.Status.CommonStatus
}

func (c *ConfigConnector) SetCommonStatus(s addonv1alpha1.CommonStatus) {
	c.Status.CommonStatus = s
}

func (c *ConfigConnector) GetMode() string {
	if c.Spec.Mode == "" {
		return k8s.NamespacedMode
	}
	return c.Spec.Mode
}
