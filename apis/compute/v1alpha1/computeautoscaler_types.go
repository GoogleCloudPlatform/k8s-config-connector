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

package v1alpha1

import (
	refs "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs"
	v1alpha1 "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var ComputeAutoscalerGVK = GroupVersion.WithKind("ComputeAutoscaler")

type AutoscalerAutoscalingPolicy struct {
	/* The number of seconds that the autoscaler should wait before it
	starts collecting information from a new instance. This prevents
	the autoscaler from collecting information when the instance is
	initializing, during which the collected usage would not be
	reliable. The default time autoscaler waits is 60 seconds.

	Virtual machine initialization times might vary because of
	numerous factors. We recommend that you test how long an
	instance may take to initialize. To do this, create an instance
	and time the startup process. */
	// +optional
	CooldownPeriod *int64 `json:"cooldownPeriod,omitempty"`

	/* Defines the CPU utilization policy that allows the autoscaler to
	scale based on the average CPU utilization of a managed instance
	group. */
	// +optional
	CpuUtilization *AutoscalerCpuUtilization `json:"cpuUtilization,omitempty"`

	/* Configuration parameters of autoscaling based on
	a load balancer. */
	// +optional
	LoadBalancingUtilization *AutoscalerLoadBalancingUtilization `json:"loadBalancingUtilization,omitempty"`

	/* The maximum number of instances that the autoscaler can scale up
	to. This is required when creating or updating an autoscaler. The
	maximum number of replicas should not be lower than minimal number
	of replicas. */
	MaxReplicas int64 `json:"maxReplicas"`

	/* Configuration parameters of autoscaling based on
	a custom metric. */
	// +optional
	Metric []AutoscalerMetric `json:"metric,omitempty"`

	/* The minimum number of replicas that the autoscaler can scale down
	to. This cannot be less than 0. If not provided, autoscaler will
	choose a default value depending on maximum number of instances
	allowed. */
	MinReplicas int64 `json:"minReplicas"`

	/* Defines operating mode for this policy. */
	// +optional
	Mode *string `json:"mode,omitempty"`

	/* Defines scale down controls to reduce the risk of response latency
	and outages due to abrupt scale-in events. */
	// +optional
	ScaleDownControl *AutoscalerScaleDownControl `json:"scaleDownControl,omitempty"`

	/* Defines scale in controls to reduce the risk of response latency
	and outages due to abrupt scale-in events. */
	// +optional
	ScaleInControl *AutoscalerScaleInControl `json:"scaleInControl,omitempty"`

	/* Scaling schedules defined for an autoscaler. Multiple
	schedules can be set on an autoscaler and they can overlap. */
	// +optional
	ScalingSchedules []AutoscalerScalingSchedules `json:"scalingSchedules,omitempty"`
}

type AutoscalerCpuUtilization struct {
	/* Indicates whether predictive autoscaling based on CPU metric is enabled. Valid values are:

	- NONE (default). No predictive method is used. The autoscaler scales the group to meet current demand based on real-time metrics.

	- OPTIMIZE_AVAILABILITY. Predictive autoscaling improves availability by monitoring daily and weekly load patterns and scaling out ahead of anticipated demand. */
	// +optional
	PredictiveMethod *string `json:"predictiveMethod,omitempty"`

	/* The target CPU utilization that the autoscaler should maintain.
	Must be a float value in the range (0, 1]. If not specified, the
	default is 0.6.

	If the CPU level is below the target utilization, the autoscaler
	scales down the number of instances until it reaches the minimum
	number of instances you specified or until the average CPU of
	your instances reaches the target utilization.

	If the average CPU is above the target utilization, the autoscaler
	scales up until it reaches the maximum number of instances you
	specified or until the average utilization reaches the target
	utilization. */
	Target float64 `json:"target"`
}

type AutoscalerLoadBalancingUtilization struct {
	/* Fraction of backend capacity utilization (set in HTTP(s) load
	balancing configuration) that autoscaler should maintain. Must
	be a positive float value. If not defined, the default is 0.8. */
	Target float64 `json:"target"`
}

type AutoscalerMaxScaledDownReplicas struct {
	/* Specifies a fixed number of VM instances. This must be a positive
	integer. */
	// +optional
	Fixed *int64 `json:"fixed,omitempty"`

	/* Specifies a percentage of instances between 0 to 100%, inclusive.
	For example, specify 80 for 80%. */
	// +optional
	Percent *int64 `json:"percent,omitempty"`
}

type AutoscalerMaxScaledInReplicas struct {
	/* Specifies a fixed number of VM instances. This must be a positive
	integer. */
	// +optional
	Fixed *int64 `json:"fixed,omitempty"`

	/* Specifies a percentage of instances between 0 to 100%, inclusive.
	For example, specify 80 for 80%. */
	// +optional
	Percent *int64 `json:"percent,omitempty"`
}

type AutoscalerMetric struct {
	/* A filter string to be used as the filter string for
	a Stackdriver Monitoring TimeSeries.list API call.
	This filter is used to select a specific TimeSeries for
	the purpose of autoscaling and to determine whether the metric
	is exporting per-instance or per-group data.

	You can only use the AND operator for joining selectors.
	You can only use direct equality comparison operator (=) without
	any functions for each selector.
	You can specify the metric in both the filter string and in the
	metric field. However, if specified in both places, the metric must
	be identical.

	The monitored resource type determines what kind of values are
	expected for the metric. If it is a gce_instance, the autoscaler
	expects the metric to include a separate TimeSeries for each
	instance in a group. In such a case, you cannot filter on resource
	labels.

	If the resource type is any other value, the autoscaler expects
	this metric to contain values that apply to the entire autoscaled
	instance group and resource label filtering can be performed to
	point autoscaler at the correct TimeSeries to scale upon.
	This is called a per-group metric for the purpose of autoscaling.

	If not specified, the type defaults to gce_instance.

	You should provide a filter that is selective enough to pick just
	one TimeSeries for the autoscaled group or for each of the instances
	(if you are using gce_instance resource type). If multiple
	TimeSeries are returned upon the query execution, the autoscaler
	will sum their respective values to obtain its scaling value. */
	// +optional
	Filter *string `json:"filter,omitempty"`

	/* The identifier (type) of the Stackdriver Monitoring metric.
	The metric cannot have negative values.

	The metric must have a value type of INT64 or DOUBLE. */
	Name string `json:"name"`

	/* If scaling is based on a per-group metric value that represents the
	total amount of work to be done or resource usage, set this value to
	an amount assigned for a single instance of the scaled group.
	The autoscaler will keep the number of instances proportional to the
	value of this metric, the metric itself should not change value due
	to group resizing.

	For example, a good metric to use with the target is
	'pubsub.googleapis.com/subscription/num_undelivered_messages'
	or a custom metric exporting the total number of requests coming to
	your instances.

	A bad example would be a metric exporting an average or median
	latency, since this value can't include a chunk assignable to a
	single instance, it could be better used with utilization_target
	instead. */
	// +optional
	SingleInstanceAssignment *float64 `json:"singleInstanceAssignment,omitempty"`

	/* The target value of the metric that autoscaler should
	maintain. This must be a positive value. A utilization
	metric scales number of virtual machines handling requests
	to increase or decrease proportionally to the metric.

	For example, a good metric to use as a utilizationTarget is
	www.googleapis.com/compute/instance/network/received_bytes_count.
	The autoscaler will work to keep this value constant for each
	of the instances. */
	// +optional
	Target *float64 `json:"target,omitempty"`

	/* Defines how target utilization value is expressed for a
	Stackdriver Monitoring metric. Possible values: ["GAUGE", "DELTA_PER_SECOND", "DELTA_PER_MINUTE"]. */
	// +optional
	Type *string `json:"type,omitempty"`
}

type AutoscalerScaleDownControl struct {
	/* A nested object resource. */
	// +optional
	MaxScaledDownReplicas *AutoscalerMaxScaledDownReplicas `json:"maxScaledDownReplicas,omitempty"`

	/* How long back autoscaling should look when computing recommendations
	to include directives regarding slower scale down, as described above. */
	// +optional
	TimeWindowSec *int64 `json:"timeWindowSec,omitempty"`
}

type AutoscalerScaleInControl struct {
	/* A nested object resource. */
	// +optional
	MaxScaledInReplicas *AutoscalerMaxScaledInReplicas `json:"maxScaledInReplicas,omitempty"`

	/* How long back autoscaling should look when computing recommendations
	to include directives regarding slower scale down, as described above. */
	// +optional
	TimeWindowSec *int64 `json:"timeWindowSec,omitempty"`
}

type AutoscalerScalingSchedules struct {
	/* A description of a scaling schedule. */
	// +optional
	Description *string `json:"description,omitempty"`

	/* A boolean value that specifies if a scaling
	schedule can influence autoscaler recommendations. If
	set to true, then a scaling schedule has no effect. */
	// +optional
	Disabled *bool `json:"disabled,omitempty"`

	/* The duration of time intervals (in seconds)
	for which this scaling schedule will be running. The minimum
	allowed value is 300. */
	DurationSec int64 `json:"durationSec"`

	/* Minimum number of VM instances that autoscaler
	will recommend in time intervals starting according to
	schedule. */
	MinRequiredReplicas int64 `json:"minRequiredReplicas"`

	Name string `json:"name"`

	/* The start timestamps of time intervals when
	this scaling schedule should provide a scaling signal.
	This field uses the extended cron format (with an optional
	year field). */
	Schedule string `json:"schedule"`

	/* The time zone to be used when interpreting
	the schedule. The value of this field must be a time zone
	name from the tz database: http://en.wikipedia.org/wiki/Tz_database. */
	// +optional
	TimeZone *string `json:"timeZone,omitempty"`
}

type AutoscalerTargetRef struct {
	/* Allowed value: The `selfLink` field of a `ComputeInstanceGroupManager` resource. */
	// +optional
	External string `json:"external,omitempty"`

	/* Name of the referent. More info: https://kubernetes.io/docs/concepts/overview/working-with-objects/names/#names */
	// +optional
	Name string `json:"name,omitempty"`

	/* Namespace of the referent. More info: https://kubernetes.io/docs/concepts/overview/working-with-objects/namespaces/ */
	// +optional
	Namespace string `json:"namespace,omitempty"`
}

// ComputeAutoscalerSpec defines the desired state of ComputeAutoscaler
// +kcc:proto=google.cloud.compute.v1.Autoscaler
type ComputeAutoscalerSpec struct {
	/* The configuration parameters for the autoscaling algorithm. You can
	define one or more of the policies for an autoscaler: cpuUtilization,
	customMetricUtilizations, and loadBalancingUtilization.

	If none of these are specified, the default will be to autoscale based
	on cpuUtilization to 0.6 or 60%. */
	AutoscalingPolicy *AutoscalerAutoscalingPolicy `json:"autoscalingPolicy"`

	/* An optional description of this resource. */
	// +optional
	Description *string `json:"description,omitempty"`

	/* The project that this resource belongs to. */
	ProjectRef refs.ProjectRef `json:"projectRef"`

	/* Immutable. Optional. The name of the resource. Used for
	creation and acquisition. When unset, the value of `metadata.name`
	is used as the default. */
	// +optional
	ResourceID *string `json:"resourceID,omitempty"`

	TargetRef AutoscalerTargetRef `json:"targetRef"`

	/* Immutable. URL of the zone where the instance group resides. */
	Zone string `json:"zone"`
}

// ComputeAutoscalerStatus defines the config connector machine state of ComputeAutoscaler
type ComputeAutoscalerStatus struct {
	/* Conditions represent the latest available observations of the
	   object's current state. */
	Conditions []v1alpha1.Condition `json:"conditions,omitempty"`

	// A unique specifier for the ComputeAutoscaler resource in GCP.
	// +optional
	ExternalRef *string `json:"externalRef,omitempty"`

	/* Creation timestamp in RFC3339 text format. */
	// +optional
	CreationTimestamp *string `json:"creationTimestamp,omitempty"`

	/* ObservedGeneration is the generation of the resource that was most recently observed by the Config Connector controller. If this is equal to metadata.generation, then that means that the current reported status reflects the most recent desired state of the resource. */
	// +optional
	ObservedGeneration *int64 `json:"observedGeneration,omitempty"`

	// +optional
	SelfLink *string `json:"selfLink,omitempty"`
}

// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// +kubebuilder:resource:categories=gcp,shortName=gcpcomputeautoscaler;gcpcomputeautoscalers
// +kubebuilder:subresource:status
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/managed-by-kcc=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/stability-level=alpha"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/system=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/tf2crd=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/default-controller=direct"
// +kubebuilder:printcolumn:name="Age",JSONPath=".metadata.creationTimestamp",type="date"
// +kubebuilder:printcolumn:name="Ready",JSONPath=".status.conditions[?(@.type=='Ready')].status",type="string",description="When 'True', the most recent reconcile of the resource succeeded"
// +kubebuilder:printcolumn:name="Status",JSONPath=".status.conditions[?(@.type=='Ready')].reason",type="string",description="The reason for the value in 'Ready'"
// +kubebuilder:printcolumn:name="Status Age",JSONPath=".status.conditions[?(@.type=='Ready')].lastTransitionTime",type="date",description="The last transition time for the value in 'Status'"

// ComputeAutoscaler is the Schema for the ComputeAutoscaler API
// +k8s:openapi-gen=true
type ComputeAutoscaler struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +required
	Spec   ComputeAutoscalerSpec   `json:"spec,omitempty"`
	Status ComputeAutoscalerStatus `json:"status,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// ComputeAutoscalerList contains a list of ComputeAutoscaler
type ComputeAutoscalerList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []ComputeAutoscaler `json:"items"`
}

// --- Begin ComputeRegionAutoscaler Definitions ---

var ComputeRegionAutoscalerGVK = GroupVersion.WithKind("ComputeRegionAutoscaler")

// +kcc:proto=google.cloud.compute.v1.AutoscalingPolicyCpuUtilization
type RegionautoscalerCpuUtilization struct {
	// Indicates whether predictive autoscaling based on CPU metric is enabled.
	// +kcc:proto:field=google.cloud.compute.v1.AutoscalingPolicyCpuUtilization.predictive_method
	// +optional
	PredictiveMethod *string `json:"predictiveMethod,omitempty"`

	// The target CPU utilization that the autoscaler maintains.
	// +kcc:proto:field=google.cloud.compute.v1.AutoscalingPolicyCpuUtilization.utilization_target
	Target float64 `json:"target"`
}

// +kcc:proto=google.cloud.compute.v1.AutoscalingPolicyLoadBalancingUtilization
type RegionautoscalerLoadBalancingUtilization struct {
	// Fraction of backend capacity utilization (set in HTTP(s) load balancing configuration) that the autoscaler maintains.
	// +kcc:proto:field=google.cloud.compute.v1.AutoscalingPolicyLoadBalancingUtilization.utilization_target
	Target float64 `json:"target"`
}

// +kcc:proto=google.cloud.compute.v1.FixedOrPercent
type RegionautoscalerFixedOrPercent struct {
	// Specifies a fixed number of VM instances. This must be a positive integer.
	// +kcc:proto:field=google.cloud.compute.v1.FixedOrPercent.fixed
	// +optional
	Fixed *int32 `json:"fixed,omitempty"`

	// Specifies a percentage of instances between 0 to 100%, inclusive.
	// +kcc:proto:field=google.cloud.compute.v1.FixedOrPercent.percent
	// +optional
	Percent *int32 `json:"percent,omitempty"`
}

// +kcc:proto=google.cloud.compute.v1.AutoscalingPolicyScaleInControl
type RegionautoscalerScaleInControl struct {
	// Maximum allowed number (or %) of VMs that can be deducted from the peak recommendation during the window.
	// +kcc:proto:field=google.cloud.compute.v1.AutoscalingPolicyScaleInControl.max_scaled_in_replicas
	// +optional
	MaxScaledInReplicas *RegionautoscalerFixedOrPercent `json:"maxScaledInReplicas,omitempty"`

	// How far back autoscaling looks when computing recommendations to include directives regarding slower scale in.
	// +kcc:proto:field=google.cloud.compute.v1.AutoscalingPolicyScaleInControl.time_window_sec
	// +optional
	TimeWindowSec *int32 `json:"timeWindowSec,omitempty"`
}

type RegionautoscalerScaleDownControl struct {
	// +optional
	MaxScaledDownReplicas *RegionautoscalerFixedOrPercent `json:"maxScaledDownReplicas,omitempty"`

	// +optional
	TimeWindowSec *int32 `json:"timeWindowSec,omitempty"`
}

// +kcc:proto=google.cloud.compute.v1.AutoscalingPolicyScalingSchedule
type RegionautoscalerScalingSchedules struct {
	// A description of a scaling schedule.
	// +kcc:proto:field=google.cloud.compute.v1.AutoscalingPolicyScalingSchedule.description
	// +optional
	Description *string `json:"description,omitempty"`

	// A boolean value that specifies whether a scaling schedule can influence autoscaler recommendations.
	// +kcc:proto:field=google.cloud.compute.v1.AutoscalingPolicyScalingSchedule.disabled
	// +optional
	Disabled *bool `json:"disabled,omitempty"`

	// The duration of time intervals, in seconds, for which this scaling schedule is to run.
	// +kcc:proto:field=google.cloud.compute.v1.AutoscalingPolicyScalingSchedule.duration_sec
	DurationSec int32 `json:"durationSec"`

	// The minimum number of VM instances that the autoscaler will recommend in time intervals starting according to schedule.
	// +kcc:proto:field=google.cloud.compute.v1.AutoscalingPolicyScalingSchedule.min_required_replicas
	MinRequiredReplicas int32 `json:"minRequiredReplicas"`

	Name string `json:"name"`

	// The start timestamps of time intervals when this scaling schedule is to provide a scaling signal.
	// +kcc:proto:field=google.cloud.compute.v1.AutoscalingPolicyScalingSchedule.schedule
	Schedule string `json:"schedule"`

	// The time zone to use when interpreting the schedule.
	// +kcc:proto:field=google.cloud.compute.v1.AutoscalingPolicyScalingSchedule.time_zone
	// +optional
	TimeZone *string `json:"timeZone,omitempty"`
}

// +kcc:proto=google.cloud.compute.v1.AutoscalingPolicyCustomMetricUtilization
type RegionautoscalerMetric struct {
	// A filter string, compatible with a Stackdriver Monitoring filter string for TimeSeries.list API call.
	// +kcc:proto:field=google.cloud.compute.v1.AutoscalingPolicyCustomMetricUtilization.filter
	// +optional
	Filter *string `json:"filter,omitempty"`

	// The identifier (type) of the Stackdriver Monitoring metric.
	// +kcc:proto:field=google.cloud.compute.v1.AutoscalingPolicyCustomMetricUtilization.metric
	Name string `json:"name"`

	// If scaling is based on a per-group metric value that represents the total amount of work to be done or resource usage, set this value to an amount assigned for a single instance of the scaled group.
	// +kcc:proto:field=google.cloud.compute.v1.AutoscalingPolicyCustomMetricUtilization.single_instance_assignment
	// +optional
	SingleInstanceAssignment *float64 `json:"singleInstanceAssignment,omitempty"`

	// The target value of the metric that autoscaler maintains.
	// +kcc:proto:field=google.cloud.compute.v1.AutoscalingPolicyCustomMetricUtilization.utilization_target
	// +optional
	Target *float64 `json:"target,omitempty"`

	// Defines how target utilization value is expressed for a Stackdriver Monitoring metric.
	// +kcc:proto:field=google.cloud.compute.v1.AutoscalingPolicyCustomMetricUtilization.utilization_target_type
	// +optional
	Type *string `json:"type,omitempty"`
}

// +kcc:proto=google.cloud.compute.v1.AutoscalingPolicy
type RegionautoscalerAutoscalingPolicy struct {
	// The number of seconds that your application takes to initialize on a VM instance.
	// +kcc:proto:field=google.cloud.compute.v1.AutoscalingPolicy.cool_down_period_sec
	// +optional
	CooldownPeriod *int32 `json:"cooldownPeriod,omitempty"`

	// Defines the CPU utilization policy that allows the autoscaler to scale based on the average CPU utilization of a managed instance group.
	// +kcc:proto:field=google.cloud.compute.v1.AutoscalingPolicy.cpu_utilization
	// +optional
	CpuUtilization *RegionautoscalerCpuUtilization `json:"cpuUtilization,omitempty"`

	// Configuration parameters of autoscaling based on load balancer.
	// +kcc:proto:field=google.cloud.compute.v1.AutoscalingPolicy.load_balancing_utilization
	// +optional
	LoadBalancingUtilization *RegionautoscalerLoadBalancingUtilization `json:"loadBalancingUtilization,omitempty"`

	// The maximum number of instances that the autoscaler can scale out to.
	// +kcc:proto:field=google.cloud.compute.v1.AutoscalingPolicy.max_num_replicas
	MaxReplicas int32 `json:"maxReplicas"`

	// Configuration parameters of autoscaling based on a custom metric.
	// +kcc:proto:field=google.cloud.compute.v1.AutoscalingPolicy.custom_metric_utilizations
	// +optional
	Metric []RegionautoscalerMetric `json:"metric,omitempty"`

	// The minimum number of replicas that the autoscaler can scale in to.
	// +kcc:proto:field=google.cloud.compute.v1.AutoscalingPolicy.min_num_replicas
	MinReplicas int32 `json:"minReplicas"`

	// Defines the operating mode for this policy.
	// +kcc:proto:field=google.cloud.compute.v1.AutoscalingPolicy.mode
	// +optional
	Mode *string `json:"mode,omitempty"`

	// +optional
	ScaleDownControl *RegionautoscalerScaleDownControl `json:"scaleDownControl,omitempty"`

	// +kcc:proto:field=google.cloud.compute.v1.AutoscalingPolicy.scale_in_control
	// +optional
	ScaleInControl *RegionautoscalerScaleInControl `json:"scaleInControl,omitempty"`

	// +kcc:proto:field=google.cloud.compute.v1.AutoscalingPolicy.scaling_schedules
	// +optional
	ScalingSchedules []RegionautoscalerScalingSchedules `json:"scalingSchedules,omitempty"`
}

// ComputeRegionAutoscalerSpec defines the desired state of ComputeRegionAutoscaler
// +kcc:spec:proto=google.cloud.compute.v1.Autoscaler
type ComputeRegionAutoscalerSpec struct {
	// The project that this resource belongs to.
	ProjectRef refs.ProjectRef `json:"projectRef"`

	// The configuration parameters for the autoscaling algorithm.
	// +kcc:proto:field=google.cloud.compute.v1.Autoscaler.autoscaling_policy
	AutoscalingPolicy RegionautoscalerAutoscalingPolicy `json:"autoscalingPolicy"`

	// An optional description of this resource.
	// +kcc:proto:field=google.cloud.compute.v1.Autoscaler.description
	// +optional
	Description *string `json:"description,omitempty"`

	// Immutable. URL of the region where the instance group resides.
	// +kcc:proto:field=google.cloud.compute.v1.Autoscaler.region
	Region string `json:"region"`

	// The ComputeRegionAutoscaler name. If not given, the metadata.name will be used.
	ResourceID *string `json:"resourceID,omitempty"`

	// URL of the managed instance group that this autoscaler will scale.
	// +kcc:proto:field=google.cloud.compute.v1.Autoscaler.target
	Target string `json:"target"`
}

// ComputeRegionAutoscalerStatus defines the config connector machine state of ComputeRegionAutoscaler
type ComputeRegionAutoscalerStatus struct {
	/* Conditions represent the latest available observations of the
	   object's current state. */
	Conditions []v1alpha1.Condition `json:"conditions,omitempty"`

	// ObservedGeneration is the generation of the resource that was most recently observed by the Config Connector controller. If this is equal to metadata.generation, then that means that the current reported status reflects the most recent desired state of the resource.
	// +optional
	ObservedGeneration *int64 `json:"observedGeneration,omitempty"`

	// Creation timestamp in RFC3339 text format.
	// +kcc:proto:field=google.cloud.compute.v1.Autoscaler.creation_timestamp
	// +optional
	CreationTimestamp *string `json:"creationTimestamp,omitempty"`

	// Server-defined URL for the resource.
	// +kcc:proto:field=google.cloud.compute.v1.Autoscaler.self_link
	// +optional
	SelfLink *string `json:"selfLink,omitempty"`
}

// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// +kubebuilder:resource:categories=gcp,shortName=gcpcomputeregionautoscaler;gcpcomputeregionautoscalers
// +kubebuilder:subresource:status
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/managed-by-kcc=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/stability-level=alpha"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/system=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/tf2crd=true"
// +kubebuilder:printcolumn:name="Age",JSONPath=".metadata.creationTimestamp",type="date"
// +kubebuilder:printcolumn:name="Ready",JSONPath=".status.conditions[?(@.type=='Ready')].status",type="string",description="When 'True', the most recent reconcile of the resource succeeded"
// +kubebuilder:printcolumn:name="Status",JSONPath=".status.conditions[?(@.type=='Ready')].reason",type="string",description="The reason for the value in 'Ready'"
// +kubebuilder:printcolumn:name="Status Age",JSONPath=".status.conditions[?(@.type=='Ready')].lastTransitionTime",type="date",description="The last transition time for the value in 'Status'"

// ComputeRegionAutoscaler is the Schema for the ComputeRegionAutoscaler API
// +k8s:openapi-gen=true
type ComputeRegionAutoscaler struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +required
	Spec   ComputeRegionAutoscalerSpec   `json:"spec,omitempty"`
	Status ComputeRegionAutoscalerStatus `json:"status,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// ComputeRegionAutoscalerList contains a list of ComputeRegionAutoscaler
type ComputeRegionAutoscalerList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []ComputeRegionAutoscaler `json:"items"`
}

func init() {
	SchemeBuilder.Register(&ComputeAutoscaler{}, &ComputeAutoscalerList{})
	SchemeBuilder.Register(&ComputeRegionAutoscaler{}, &ComputeRegionAutoscalerList{})
}
