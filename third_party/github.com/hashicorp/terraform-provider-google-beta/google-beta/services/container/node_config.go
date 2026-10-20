// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0
package container

import (
	"strings"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"

	"github.com/hashicorp/terraform-provider-google-beta/google-beta/tpgresource"

	container "google.golang.org/api/container/v1beta1"
)

// Matches gke-default scope from https://cloud.google.com/sdk/gcloud/reference/container/clusters/create
var defaultOauthScopes = []string{
	"https://www.googleapis.com/auth/devstorage.read_only",
	"https://www.googleapis.com/auth/logging.write",
	"https://www.googleapis.com/auth/monitoring",
	"https://www.googleapis.com/auth/service.management.readonly",
	"https://www.googleapis.com/auth/servicecontrol",
	"https://www.googleapis.com/auth/trace.append",
}

func schemaLoggingVariant() *schema.Schema {
	return &schema.Schema{
		Type:         schema.TypeString,
		Optional:     true,
		Description:  `Type of logging agent that is used as the default value for node pools in the cluster. Valid values include DEFAULT and MAX_THROUGHPUT.`,
		Default:      "DEFAULT",
		ValidateFunc: validation.StringInSlice([]string{"DEFAULT", "MAX_THROUGHPUT"}, false),
	}
}

func schemaGcfsConfig(forceNew bool) *schema.Schema {
	return &schema.Schema{
		Type:        schema.TypeList,
		Optional:    true,
		MaxItems:    1,
		Description: `GCFS configuration for this node.`,
		ForceNew:    forceNew,
		Elem: &schema.Resource{
			Schema: map[string]*schema.Schema{
				"enabled": {
					Type:        schema.TypeBool,
					Required:    true,
					ForceNew:    forceNew,
					Description: `Whether or not GCFS is enabled`,
				},
			},
		},
	}
}

func schemaNodeConfig() *schema.Schema {
	return &schema.Schema{
		Type:        schema.TypeList,
		Optional:    true,
		Computed:    true,
		ForceNew:    true,
		Description: `The configuration of the nodepool`,
		MaxItems:    1,
		Elem: &schema.Resource{
			Schema: map[string]*schema.Schema{
				"disk_size_gb": {
					Type:         schema.TypeInt,
					Optional:     true,
					Computed:     true,
					ForceNew:     true,
					ValidateFunc: validation.IntAtLeast(10),
					Description:  `Size of the disk attached to each node, specified in GB. The smallest allowed disk size is 10GB.`,
				},

				"disk_type": {
					Type:        schema.TypeString,
					Optional:    true,
					Computed:    true,
					ForceNew:    true,
					Description: `Type of the disk attached to each node. Such as pd-standard, pd-balanced or pd-ssd`,
				},

				"guest_accelerator": {
					Type:     schema.TypeList,
					Optional: true,
					Computed: true,
					ForceNew: true,
					// Legacy config mode allows removing GPU's from an existing resource
					// See https://www.terraform.io/docs/configuration/attr-as-blocks.html
					ConfigMode:  schema.SchemaConfigModeAttr,
					Description: `List of the type and count of accelerator cards attached to the instance.`,
					Elem: &schema.Resource{
						Schema: map[string]*schema.Schema{
							"count": {
								Type:        schema.TypeInt,
								Required:    true,
								ForceNew:    true,
								Description: `The number of the accelerator cards exposed to an instance.`,
							},
							"type": {
								Type:             schema.TypeString,
								Required:         true,
								ForceNew:         true,
								DiffSuppressFunc: tpgresource.CompareSelfLinkOrResourceName,
								Description:      `The accelerator type resource name.`,
							},
							"gpu_driver_installation_config": {
								Type:        schema.TypeList,
								MaxItems:    1,
								Optional:    true,
								Computed:    true,
								ForceNew:    true,
								ConfigMode:  schema.SchemaConfigModeAttr,
								Description: `Configuration for auto installation of GPU driver.`,
								Elem: &schema.Resource{
									Schema: map[string]*schema.Schema{
										"gpu_driver_version": {
											Type:         schema.TypeString,
											Required:     true,
											ForceNew:     true,
											Description:  `Mode for how the GPU driver is installed.`,
											ValidateFunc: validation.StringInSlice([]string{"GPU_DRIVER_VERSION_UNSPECIFIED", "INSTALLATION_DISABLED", "DEFAULT", "LATEST"}, false),
										},
									},
								},
							},
							"gpu_partition_size": {
								Type:        schema.TypeString,
								Optional:    true,
								ForceNew:    true,
								Description: `Size of partitions to create on the GPU. Valid values are described in the NVIDIA mig user guide (https://docs.nvidia.com/datacenter/tesla/mig-user-guide/#partitioning)`,
							},
							"gpu_sharing_config": {
								Type:        schema.TypeList,
								MaxItems:    1,
								Optional:    true,
								ForceNew:    true,
								ConfigMode:  schema.SchemaConfigModeAttr,
								Description: `Configuration for GPU sharing.`,
								Elem: &schema.Resource{
									Schema: map[string]*schema.Schema{
										"gpu_sharing_strategy": {
											Type:        schema.TypeString,
											Required:    true,
											ForceNew:    true,
											Description: `The type of GPU sharing strategy to enable on the GPU node. Possible values are described in the API package (https://pkg.go.dev/google.golang.org/api/container/v1#GPUSharingConfig)`,
										},
										"max_shared_clients_per_gpu": {
											Type:        schema.TypeInt,
											Required:    true,
											ForceNew:    true,
											Description: `The maximum number of containers that can share a GPU.`,
										},
									},
								},
							},
						},
					},
				},

				"image_type": {
					Type:             schema.TypeString,
					Optional:         true,
					Computed:         true,
					DiffSuppressFunc: tpgresource.CaseDiffSuppress,
					Description:      `The image type to use for this node. Note that for a given image type, the latest version of it will be used.`,
				},

				"labels": {
					Type:     schema.TypeMap,
					Optional: true,
					// Computed=true because GKE Sandbox will automatically add labels to nodes that can/cannot run sandboxed pods.
					Computed:         true,
					Elem:             &schema.Schema{Type: schema.TypeString},
					Description:      `The map of Kubernetes labels (key/value pairs) to be applied to each node. These will added in addition to any default label(s) that Kubernetes may apply to the node.`,
					DiffSuppressFunc: containerNodePoolLabelsSuppress,
				},

				"resource_labels": {
					Type:             schema.TypeMap,
					Optional:         true,
					Elem:             &schema.Schema{Type: schema.TypeString},
					DiffSuppressFunc: containerNodePoolResourceLabelsDiffSuppress,
					Description:      `The GCE resource labels (a map of key/value pairs) to be applied to the node pool.`,
				},

				"local_ssd_count": {
					Type:         schema.TypeInt,
					Optional:     true,
					Computed:     true,
					ForceNew:     true,
					ValidateFunc: validation.IntAtLeast(0),
					Description:  `The number of local SSD disks to be attached to the node.`,
				},

				"logging_variant": schemaLoggingVariant(),

				"ephemeral_storage_config": {
					Type:        schema.TypeList,
					Optional:    true,
					MaxItems:    1,
					Description: `Parameters for the ephemeral storage filesystem. If unspecified, ephemeral storage is backed by the boot disk.`,
					ForceNew:    true,
					Elem: &schema.Resource{
						Schema: map[string]*schema.Schema{
							"local_ssd_count": {
								Type:         schema.TypeInt,
								Required:     true,
								ForceNew:     true,
								ValidateFunc: validation.IntAtLeast(0),
								Description:  `Number of local SSDs to use to back ephemeral storage. Uses NVMe interfaces. Each local SSD must be 375 or 3000 GB in size, and all local SSDs must share the same size.`,
							},
						},
					},
				},

				"ephemeral_storage_local_ssd_config": {
					Type:        schema.TypeList,
					Optional:    true,
					MaxItems:    1,
					Description: `Parameters for the ephemeral storage filesystem. If unspecified, ephemeral storage is backed by the boot disk.`,
					ForceNew:    true,
					Elem: &schema.Resource{
						Schema: map[string]*schema.Schema{
							"local_ssd_count": {
								Type:         schema.TypeInt,
								Required:     true,
								ForceNew:     true,
								ValidateFunc: validation.IntAtLeast(0),
								Description:  `Number of local SSDs to use to back ephemeral storage. Uses NVMe interfaces. Each local SSD must be 375 or 3000 GB in size, and all local SSDs must share the same size.`,
							},
							"data_cache_count": {
								Type:         schema.TypeInt,
								Optional:     true,
								ForceNew:     true,
								ValidateFunc: validation.IntAtLeast(0),
								Description:  `Number of local SSDs to be utilized for GKE Data Cache. Uses NVMe interfaces.`,
							},
						},
					},
				},

				"local_nvme_ssd_block_config": {
					Type:        schema.TypeList,
					Optional:    true,
					MaxItems:    1,
					Description: `Parameters for raw-block local NVMe SSDs.`,
					ForceNew:    true,
					Elem: &schema.Resource{
						Schema: map[string]*schema.Schema{
							"local_ssd_count": {
								Type:         schema.TypeInt,
								Required:     true,
								ForceNew:     true,
								ValidateFunc: validation.IntAtLeast(0),
								Description:  `Number of raw-block local NVMe SSD disks to be attached to the node. Each local SSD is 375 GB in size.`,
							},
						},
					},
				},

				"gcfs_config": schemaGcfsConfig(true),

				"gvnic": {
					Type:        schema.TypeList,
					Optional:    true,
					MaxItems:    1,
					Description: `Enable or disable gvnic in the node pool.`,
					ForceNew:    true,
					Elem: &schema.Resource{
						Schema: map[string]*schema.Schema{
							"enabled": {
								Type:        schema.TypeBool,
								Required:    true,
								ForceNew:    true,
								Description: `Whether or not gvnic is enabled`,
							},
						},
					},
				},

				"machine_type": {
					Type:        schema.TypeString,
					Optional:    true,
					Computed:    true,
					ForceNew:    true,
					Description: `The name of a Google Compute Engine machine type.`,
				},

				"metadata": {
					Type:        schema.TypeMap,
					Optional:    true,
					Computed:    true,
					ForceNew:    true,
					Elem:        &schema.Schema{Type: schema.TypeString},
					Description: `The metadata key/value pairs assigned to instances in the cluster.`,
				},

				"min_cpu_platform": {
					Type:        schema.TypeString,
					Optional:    true,
					Computed:    true,
					ForceNew:    true,
					Description: `Minimum CPU platform to be used by this instance. The instance may be scheduled on the specified or newer CPU platform.`,
				},

				"oauth_scopes": {
					Type:        schema.TypeSet,
					Optional:    true,
					Computed:    true,
					ForceNew:    true,
					Description: `The set of Google API scopes to be made available on all of the node VMs.`,
					Elem: &schema.Schema{
						Type: schema.TypeString,
						StateFunc: func(v interface{}) string {
							return tpgresource.CanonicalizeServiceScope(v.(string))
						},
					},
					DiffSuppressFunc: containerClusterAddedScopesSuppress,
					Set:              tpgresource.StringScopeHashcode,
				},

				"preemptible": {
					Type:        schema.TypeBool,
					Optional:    true,
					ForceNew:    true,
					Default:     false,
					Description: `Whether the nodes are created as preemptible VM instances.`,
				},
				"reservation_affinity": {
					Type:        schema.TypeList,
					Optional:    true,
					MaxItems:    1,
					Description: `The reservation affinity configuration for the node pool.`,
					ForceNew:    true,
					Elem: &schema.Resource{
						Schema: map[string]*schema.Schema{
							"consume_reservation_type": {
								Type:         schema.TypeString,
								Required:     true,
								ForceNew:     true,
								Description:  `Corresponds to the type of reservation consumption.`,
								ValidateFunc: validation.StringInSlice([]string{"UNSPECIFIED", "NO_RESERVATION", "ANY_RESERVATION", "SPECIFIC_RESERVATION"}, false),
							},
							"key": {
								Type:        schema.TypeString,
								Optional:    true,
								ForceNew:    true,
								Description: `The label key of a reservation resource.`,
							},
							"values": {
								Type:        schema.TypeSet,
								Description: "The label values of the reservation resource.",
								ForceNew:    true,
								Optional:    true,
								Elem: &schema.Schema{
									Type: schema.TypeString,
								},
							},
						},
					},
				},
				"spot": {
					Type:        schema.TypeBool,
					Optional:    true,
					ForceNew:    true,
					Default:     false,
					Description: `Whether the nodes are created as spot VM instances.`,
				},

				"service_account": {
					Type:        schema.TypeString,
					Optional:    true,
					Computed:    true,
					ForceNew:    true,
					Description: `The Google Cloud Platform Service Account to be used by the node VMs.`,
				},

				"tags": {
					Type:        schema.TypeList,
					Optional:    true,
					Elem:        &schema.Schema{Type: schema.TypeString},
					Description: `The list of instance tags applied to all nodes.`,
				},

				"shielded_instance_config": {
					Type:        schema.TypeList,
					Optional:    true,
					Computed:    true,
					ForceNew:    true,
					Description: `Shielded Instance options.`,
					MaxItems:    1,
					Elem: &schema.Resource{
						Schema: map[string]*schema.Schema{
							"enable_secure_boot": {
								Type:        schema.TypeBool,
								Optional:    true,
								ForceNew:    true,
								Default:     false,
								Description: `Defines whether the instance has Secure Boot enabled.`,
							},
							"enable_integrity_monitoring": {
								Type:        schema.TypeBool,
								Optional:    true,
								ForceNew:    true,
								Default:     true,
								Description: `Defines whether the instance has integrity monitoring enabled.`,
							},
						},
					},
				},

				"taint": {
					Type:        schema.TypeList,
					Optional:    true,
					Description: `List of Kubernetes taints to be applied to each node.`,
					Elem: &schema.Resource{
						Schema: map[string]*schema.Schema{
							"key": {
								Type:        schema.TypeString,
								Required:    true,
								Description: `Key for taint.`,
							},
							"value": {
								Type:        schema.TypeString,
								Required:    true,
								Description: `Value for taint.`,
							},
							"effect": {
								Type:         schema.TypeString,
								Required:     true,
								ValidateFunc: validation.StringInSlice([]string{"NO_SCHEDULE", "PREFER_NO_SCHEDULE", "NO_EXECUTE"}, false),
								Description:  `Effect for taint.`,
							},
						},
					},
				},

				"workload_metadata_config": {
					Computed:    true,
					Type:        schema.TypeList,
					Optional:    true,
					MaxItems:    1,
					Description: `The workload metadata configuration for this node.`,
					Elem: &schema.Resource{
						Schema: map[string]*schema.Schema{
							"node_metadata": {
								Type:         schema.TypeString,
								Optional:     true,
								Computed:     true,
								Deprecated:   "Deprecated in favor of mode.",
								ValidateFunc: validation.StringInSlice([]string{"UNSPECIFIED", "SECURE", "EXPOSE", "GKE_METADATA_SERVER"}, false),
								Description:  `NodeMetadata is the configuration for how to expose metadata to the workloads running on the node.`,
							},
							"mode": {
								Type:         schema.TypeString,
								Optional:     true,
								Computed:     true,
								ValidateFunc: validation.StringInSlice([]string{"MODE_UNSPECIFIED", "GCE_METADATA", "GKE_METADATA"}, false),
								Description:  `Mode is the configuration for how to expose metadata to workloads running on the node.`,
							},
						},
					},
				},

				"sandbox_config": {
					Type:        schema.TypeList,
					Optional:    true,
					ForceNew:    true,
					MaxItems:    1,
					Description: `Sandbox configuration for this node.`,
					Elem: &schema.Resource{
						Schema: map[string]*schema.Schema{
							"sandbox_type": {
								Type:         schema.TypeString,
								Required:     true,
								Description:  `Type of the sandbox to use for the node (e.g. 'gvisor')`,
								ValidateFunc: validation.StringInSlice([]string{"gvisor"}, false),
							},
						},
					},
				},
				"boot_disk_kms_key": {
					Type:        schema.TypeString,
					Optional:    true,
					ForceNew:    true,
					Description: `The Customer Managed Encryption Key used to encrypt the boot disk attached to each node in the node pool.`,
				},
				// Note that AtLeastOneOf can't be set because this schema is reused by
				// two different resources.
				"kubelet_config": {
					Type:        schema.TypeList,
					Optional:    true,
					Computed:    true,
					MaxItems:    1,
					Description: `Node kubelet configs.`,
					Elem: &schema.Resource{
						Schema: map[string]*schema.Schema{
							"cpu_manager_policy": {
								Type:         schema.TypeString,
								Required:     true,
								ValidateFunc: validation.StringInSlice([]string{"static", "none", ""}, false),
								Description:  `Control the CPU management policy on the node.`,
							},
							"cpu_cfs_quota": {
								Type:        schema.TypeBool,
								Optional:    true,
								Description: `Enable CPU CFS quota enforcement for containers that specify CPU limits. Note: If nodeConfig.kubeletConfig is specified, you must explicitly set cpuCfsQuota: true to maintain GKE's default behavior; otherwise, omitting this field defaults to false which disabled CPU quota enforcement.`,
							},
							"cpu_cfs_quota_period": {
								Type:        schema.TypeString,
								Optional:    true,
								Description: `Set the CPU CFS quota period value 'cpu.cfs_period_us'.`,
							},
							"pod_pids_limit": {
								Type:        schema.TypeInt,
								Optional:    true,
								Description: `Controls the maximum number of processes allowed to run in a pod.`,
							},
							"image_gc_low_threshold_percent": {
								Type:        schema.TypeInt,
								Optional:    true,
								Description: `Defines the percent of disk usage before which image garbage collection is never run. Lowest disk usage to garbage collect to.`,
							},
							"image_gc_high_threshold_percent": {
								Type:        schema.TypeInt,
								Optional:    true,
								Description: `Defines the percent of disk usage after which image garbage collection is always run.`,
							},
							"image_minimum_gc_age": {
								Type:        schema.TypeString,
								Optional:    true,
								Description: `Defines the minimum age for an unused image before it is garbage collected.`,
							},
							"image_maximum_gc_age": {
								Type:        schema.TypeString,
								Optional:    true,
								Description: `Defines the maximum age an image can be unused before it is garbage collected.`,
							},
							"insecure_kubelet_readonly_port_enabled": {
								Type:        schema.TypeBool,
								Optional:    true,
								Description: `Enable or disable Kubelet read only port.`,
							},
							"allowed_unsafe_sysctls": {
								Type:        schema.TypeList,
								Optional:    true,
								Description: `Defines a comma-separated allowlist of unsafe sysctls or sysctl patterns which can be set on the Pods.`,
								Elem:        &schema.Schema{Type: schema.TypeString},
							},
						},
					},
				},
				"containerd_config": schemaContainerdConfig(),

				"linux_node_config": {
					Type:        schema.TypeList,
					Optional:    true,
					MaxItems:    1,
					Description: `Parameters that can be configured on Linux nodes.`,
					Elem: &schema.Resource{
						Schema: map[string]*schema.Schema{
							"sysctls": {
								Type:        schema.TypeMap,
								Optional:    true,
								Elem:        &schema.Schema{Type: schema.TypeString},
								Description: `The Linux kernel parameters to be applied to the nodes and all pods running on the nodes.`,
							},
							"cgroup_mode": {
								Type:             schema.TypeString,
								Optional:         true,
								Computed:         true,
								ValidateFunc:     validation.StringInSlice([]string{"CGROUP_MODE_UNSPECIFIED", "CGROUP_MODE_V1", "CGROUP_MODE_V2"}, false),
								Description:      `cgroupMode specifies the cgroup mode to be used on the node.`,
								DiffSuppressFunc: tpgresource.EmptyOrDefaultStringSuppress("CGROUP_MODE_UNSPECIFIED"),
							},
							"swap_config": {
								Type:        schema.TypeList,
								Optional:    true,
								MaxItems:    1,
								Description: `Parameters for swap config.`,
								Elem: &schema.Resource{
									Schema: map[string]*schema.Schema{
										"enabled": {
											Type:        schema.TypeBool,
											Optional:    true,
											Description: `Enable or disable swap config on the nodes.`,
										},
										"boot_disk_profile": {
											Type:        schema.TypeList,
											Optional:    true,
											MaxItems:    1,
											Description: `Configuration for swap on the node's boot disk.`,
											Elem: &schema.Resource{
												Schema: map[string]*schema.Schema{
													"swap_size_gib": {
														Type:        schema.TypeInt,
														Optional:    true,
														Description: `Swap size in GiB.`,
													},
													"swap_size_percent": {
														Type:        schema.TypeInt,
														Optional:    true,
														Description: `Swap size as percentage of boot disk.`,
													},
												},
											},
										},
										"dedicated_local_ssd_profile": {
											Type:        schema.TypeList,
											Optional:    true,
											MaxItems:    1,
											Description: `Separate local NVMe SSD for swap.`,
											Elem: &schema.Resource{
												Schema: map[string]*schema.Schema{
													"disk_count": {
														Type:        schema.TypeInt,
														Optional:    true,
														Description: `Number of disks.`,
													},
												},
											},
										},
										"ephemeral_local_ssd_profile": {
											Type:        schema.TypeList,
											Optional:    true,
											MaxItems:    1,
											Description: `Swap on local SSD shared with pod storage.`,
											Elem: &schema.Resource{
												Schema: map[string]*schema.Schema{
													"swap_size_gib": {
														Type:        schema.TypeInt,
														Optional:    true,
														Description: `Swap size in GiB.`,
													},
													"swap_size_percent": {
														Type:        schema.TypeInt,
														Optional:    true,
														Description: `Swap size as percentage of ephemeral local SSD capacity.`,
													},
												},
											},
										},
										"encryption_config": {
											Type:        schema.TypeList,
											Optional:    true,
											MaxItems:    1,
											Description: `Swap encryption configuration.`,
											Elem: &schema.Resource{
												Schema: map[string]*schema.Schema{
													"disabled": {
														Type:        schema.TypeBool,
														Optional:    true,
														Description: `If true, swap space will not be encrypted.`,
													},
												},
											},
										},
									},
								},
							},
						},
					},
				},
				"node_group": {
					Type:        schema.TypeString,
					Optional:    true,
					ForceNew:    true,
					Description: `Setting this field will assign instances of this pool to run on the specified node group. This is useful for running workloads on sole tenant nodes.`,
				},

				"advanced_machine_features": {
					Type:        schema.TypeList,
					Optional:    true,
					MaxItems:    1,
					Description: `Specifies options for controlling advanced machine features.`,
					ForceNew:    true,
					Elem: &schema.Resource{
						Schema: map[string]*schema.Schema{
							"threads_per_core": {
								Type:        schema.TypeInt,
								Optional:    true,
								ForceNew:    true,
								Description: `The number of threads per physical core. To disable simultaneous multithreading (SMT) set this to 1. If unset, the maximum number of threads supported per core by the underlying processor is assumed.`,
							},
							"enable_nested_virtualization": {
								Type:        schema.TypeBool,
								Optional:    true,
								ForceNew:    true,
								Description: `Whether or not to enable nested virtualization (defaults to false).`,
							},
						},
					},
				},
				"sole_tenant_config": {
					Type:        schema.TypeList,
					Optional:    true,
					Description: `Node affinity options for sole tenant node pools.`,
					ForceNew:    true,
					MaxItems:    1,
					Elem: &schema.Resource{
						Schema: map[string]*schema.Schema{
							"node_affinity": {
								Type:        schema.TypeSet,
								Required:    true,
								ForceNew:    true,
								Description: `.`,
								Elem: &schema.Resource{
									Schema: map[string]*schema.Schema{
										"key": {
											Type:        schema.TypeString,
											Required:    true,
											ForceNew:    true,
											Description: `.`,
										},
										"operator": {
											Type:         schema.TypeString,
											Required:     true,
											ForceNew:     true,
											Description:  `.`,
											ValidateFunc: validation.StringInSlice([]string{"IN", "NOT_IN"}, false),
										},
										"values": {
											Type:        schema.TypeList,
											Required:    true,
											ForceNew:    true,
											Description: `.`,
											Elem:        &schema.Schema{Type: schema.TypeString},
										},
									},
								},
							},
						},
					},
				},
				"host_maintenance_policy": {
					Type:        schema.TypeList,
					Optional:    true,
					Description: `The maintenance policy for the hosts on which the GKE VMs run on.`,
					ForceNew:    true,
					MaxItems:    1,
					Elem: &schema.Resource{
						Schema: map[string]*schema.Schema{
							"maintenance_interval": {
								Type:         schema.TypeString,
								Required:     true,
								ForceNew:     true,
								Description:  `.`,
								ValidateFunc: validation.StringInSlice([]string{"MAINTENANCE_INTERVAL_UNSPECIFIED", "AS_NEEDED", "PERIODIC"}, false),
							},
						},
					},
				},
				"confidential_nodes": {
					Type:        schema.TypeList,
					Optional:    true,
					Computed:    true,
					ForceNew:    true,
					MaxItems:    1,
					Description: `Configuration for the confidential nodes feature, which makes nodes run on confidential VMs. Warning: This configuration can't be changed (or added/removed) after pool creation without deleting and recreating the entire pool.`,
					Elem: &schema.Resource{
						Schema: map[string]*schema.Schema{
							"enabled": {
								Type:        schema.TypeBool,
								Required:    true,
								ForceNew:    true,
								Description: `Whether Confidential Nodes feature is enabled for all nodes in this pool.`,
							},
							"confidential_instance_type": {
								Type:             schema.TypeString,
								Optional:         true,
								ForceNew:         true,
								DiffSuppressFunc: suppressDiffForConfidentialNodes,
								Description:      `Defines the type of technology used by the confidential node.`,
								ValidateFunc:     validation.StringInSlice([]string{"SEV", "SEV_SNP", "TDX"}, false),
							},
						},
					},
				},
				"fast_socket": {
					Type:        schema.TypeList,
					Optional:    true,
					MaxItems:    1,
					Description: `Enable or disable NCCL Fast Socket in the node pool.`,
					Elem: &schema.Resource{
						Schema: map[string]*schema.Schema{
							"enabled": {
								Type:        schema.TypeBool,
								Required:    true,
								Description: `Whether or not NCCL Fast Socket is enabled`,
							},
						},
					},
				},
				"resource_manager_tags": {
					Type:        schema.TypeMap,
					Optional:    true,
					Description: `A map of resource manager tags. Resource manager tag keys and values have the same definition as resource manager tags. Keys must be in the format tagKeys/{tag_key_id}, and values are in the format tagValues/456. The field is ignored (both PUT & PATCH) when empty.`,
				},
				"windows_node_config": {
					Type:        schema.TypeList,
					Optional:    true,
					MaxItems:    1,
					Description: `Parameters that can be configured on Windows nodes.`,
					Elem: &schema.Resource{
						Schema: map[string]*schema.Schema{
							"os_version": {
								Type:        schema.TypeString,
								Optional:    true,
								Description: `os_version specifies the Windows Server release version to be used on the node.`,
							},
						},
					},
				},
				"flex_start": {
					Type:        schema.TypeBool,
					Optional:    true,
					ForceNew:    true,
					Description: `Enables Flex Start provisioning model for the node pool`,
				},
			},
		},
	}
}

func expandNodeConfigDefaults(configured interface{}) *container.NodeConfigDefaults {
	configs := configured.([]interface{})
	if len(configs) == 0 || configs[0] == nil {
		return nil
	}
	config := configs[0].(map[string]interface{})

	nodeConfigDefaults := &container.NodeConfigDefaults{}
	if variant, ok := config["logging_variant"]; ok {
		nodeConfigDefaults.LoggingConfig = &container.NodePoolLoggingConfig{
			VariantConfig: &container.LoggingVariantConfig{
				Variant: variant.(string),
			},
		}
	}
	if v, ok := config["gcfs_config"]; ok && len(v.([]interface{})) > 0 {
		gcfsConfig := v.([]interface{})[0].(map[string]interface{})
		nodeConfigDefaults.GcfsConfig = &container.GcfsConfig{
			Enabled: gcfsConfig["enabled"].(bool),
		}
	}
	return nodeConfigDefaults
}

func expandNodeConfig(v interface{}) *container.NodeConfig {
	return expandNodeConfigWithData(nil, "", v)
}

func expandNodeConfigWithData(d *schema.ResourceData, prefix string, v interface{}) *container.NodeConfig {
	nodeConfigs := v.([]interface{})
	nc := &container.NodeConfig{
		// Defaults can't be set on a list/set in the schema, so set the default on create here.
		OauthScopes: defaultOauthScopes,
	}
	if len(nodeConfigs) == 0 {
		return nc
	}

	nodeConfig := nodeConfigs[0].(map[string]interface{})

	if v, ok := nodeConfig["machine_type"]; ok {
		nc.MachineType = v.(string)
	}

	if v, ok := nodeConfig["guest_accelerator"]; ok {
		accels := v.([]interface{})
		guestAccelerators := make([]*container.AcceleratorConfig, 0, len(accels))
		for _, raw := range accels {
			data := raw.(map[string]interface{})
			if data["count"].(int) == 0 {
				continue
			}
			guestAcceleratorConfig := &container.AcceleratorConfig{
				AcceleratorCount: int64(data["count"].(int)),
				AcceleratorType:  data["type"].(string),
				GpuPartitionSize: data["gpu_partition_size"].(string),
			}

			if v, ok := data["gpu_driver_installation_config"]; ok && len(v.([]interface{})) > 0 {
				gpuDriverInstallationConfig := data["gpu_driver_installation_config"].([]interface{})[0].(map[string]interface{})
				guestAcceleratorConfig.GpuDriverInstallationConfig = &container.GPUDriverInstallationConfig{
					GpuDriverVersion: gpuDriverInstallationConfig["gpu_driver_version"].(string),
				}
			}

			if v, ok := data["gpu_sharing_config"]; ok && len(v.([]interface{})) > 0 {
				gpuSharingConfig := data["gpu_sharing_config"].([]interface{})[0].(map[string]interface{})
				guestAcceleratorConfig.GpuSharingConfig = &container.GPUSharingConfig{
					GpuSharingStrategy:     gpuSharingConfig["gpu_sharing_strategy"].(string),
					MaxSharedClientsPerGpu: int64(gpuSharingConfig["max_shared_clients_per_gpu"].(int)),
				}
			}

			guestAccelerators = append(guestAccelerators, guestAcceleratorConfig)
		}
		nc.Accelerators = guestAccelerators
	}

	if v, ok := nodeConfig["disk_size_gb"]; ok {
		nc.DiskSizeGb = int64(v.(int))
	}

	if v, ok := nodeConfig["disk_type"]; ok {
		nc.DiskType = v.(string)
	}

	if v, ok := nodeConfig["local_ssd_count"]; ok {
		nc.LocalSsdCount = int64(v.(int))
	}

	if v, ok := nodeConfig["logging_variant"]; ok {
		nc.LoggingConfig = &container.NodePoolLoggingConfig{
			VariantConfig: &container.LoggingVariantConfig{
				Variant: v.(string),
			},
		}
	}

	if v, ok := nodeConfig["ephemeral_storage_config"]; ok && len(v.([]interface{})) > 0 {
		conf := v.([]interface{})[0].(map[string]interface{})
		nc.EphemeralStorageConfig = &container.EphemeralStorageConfig{
			LocalSsdCount: int64(conf["local_ssd_count"].(int)),
		}
	}
	if v, ok := nodeConfig["local_nvme_ssd_block_config"]; ok && len(v.([]interface{})) > 0 {
		conf := v.([]interface{})[0].(map[string]interface{})
		nc.LocalNvmeSsdBlockConfig = &container.LocalNvmeSsdBlockConfig{
			LocalSsdCount: int64(conf["local_ssd_count"].(int)),
		}
	}

	if v, ok := nodeConfig["ephemeral_storage_local_ssd_config"]; ok && len(v.([]interface{})) > 0 {
		conf := v.([]interface{})[0].(map[string]interface{})
		nc.EphemeralStorageLocalSsdConfig = &container.EphemeralStorageLocalSsdConfig{
			LocalSsdCount: int64(conf["local_ssd_count"].(int)),
		}
		dataCacheCount, ok := conf["data_cache_count"]
		if ok && dataCacheCount != nil {
			nc.EphemeralStorageLocalSsdConfig.DataCacheCount = int64(dataCacheCount.(int))
		}
	}

	if v, ok := nodeConfig["gcfs_config"]; ok && len(v.([]interface{})) > 0 {
		conf := v.([]interface{})[0].(map[string]interface{})
		nc.GcfsConfig = &container.GcfsConfig{
			Enabled: conf["enabled"].(bool),
		}
	}

	if v, ok := nodeConfig["gvnic"]; ok && len(v.([]interface{})) > 0 {
		conf := v.([]interface{})[0].(map[string]interface{})
		nc.Gvnic = &container.VirtualNIC{
			Enabled: conf["enabled"].(bool),
		}
	}

	if v, ok := nodeConfig["fast_socket"]; ok && len(v.([]interface{})) > 0 {
		conf := v.([]interface{})[0].(map[string]interface{})
		nc.FastSocket = &container.FastSocket{
			Enabled: conf["enabled"].(bool),
		}
	}

	if v, ok := nodeConfig["reservation_affinity"]; ok && len(v.([]interface{})) > 0 {
		conf := v.([]interface{})[0].(map[string]interface{})
		valuesSet := conf["values"].(*schema.Set)
		values := make([]string, valuesSet.Len())
		for i, value := range valuesSet.List() {
			values[i] = value.(string)
		}

		nc.ReservationAffinity = &container.ReservationAffinity{
			ConsumeReservationType: conf["consume_reservation_type"].(string),
			Key:                    conf["key"].(string),
			Values:                 values,
		}
	}

	if scopes, ok := nodeConfig["oauth_scopes"]; ok {
		scopesSet := scopes.(*schema.Set)
		scopes := make([]string, scopesSet.Len())
		for i, scope := range scopesSet.List() {
			scopes[i] = tpgresource.CanonicalizeServiceScope(scope.(string))
		}

		nc.OauthScopes = scopes
	}

	if v, ok := nodeConfig["service_account"]; ok {
		nc.ServiceAccount = v.(string)
	}

	if v, ok := nodeConfig["metadata"]; ok {
		m := make(map[string]string)
		for k, val := range v.(map[string]interface{}) {
			m[k] = val.(string)
		}
		nc.Metadata = m
	}

	if v, ok := nodeConfig["image_type"]; ok {
		nc.ImageType = v.(string)
	}

	if v, ok := nodeConfig["labels"]; ok {
		m := make(map[string]string)
		for k, val := range v.(map[string]interface{}) {
			m[k] = val.(string)
		}
		nc.Labels = m
	}

	if v, ok := nodeConfig["resource_labels"]; ok {
		m := make(map[string]string)
		for k, val := range v.(map[string]interface{}) {
			m[k] = val.(string)
		}
		nc.ResourceLabels = m
	}

	if v, ok := nodeConfig["resource_manager_tags"]; ok && len(v.(map[string]interface{})) > 0 {
		nc.ResourceManagerTags = expandResourceManagerTags(v)
	}

	if v, ok := nodeConfig["tags"]; ok {
		tagsList := v.([]interface{})
		tags := []string{}
		for _, v := range tagsList {
			if v != nil {
				tags = append(tags, v.(string))
			}
		}
		nc.Tags = tags
	}

	if v, ok := nodeConfig["shielded_instance_config"]; ok && len(v.([]interface{})) > 0 {
		conf := v.([]interface{})[0].(map[string]interface{})
		nc.ShieldedInstanceConfig = &container.ShieldedInstanceConfig{
			EnableSecureBoot:          conf["enable_secure_boot"].(bool),
			EnableIntegrityMonitoring: conf["enable_integrity_monitoring"].(bool),
		}
	}

	// Preemptible Is Optional+Default, so it always has a value
	nc.Preemptible = nodeConfig["preemptible"].(bool)

	// Spot Is Optional+Default, so it always has a value
	nc.Spot = nodeConfig["spot"].(bool)

	if v, ok := nodeConfig["min_cpu_platform"]; ok {
		nc.MinCpuPlatform = v.(string)
	}

	if v, ok := nodeConfig["taint"]; ok && len(v.([]interface{})) > 0 {
		taints := v.([]interface{})
		nodeTaints := make([]*container.NodeTaint, 0, len(taints))
		for _, raw := range taints {
			data := raw.(map[string]interface{})
			taint := &container.NodeTaint{
				Key:    data["key"].(string),
				Value:  data["value"].(string),
				Effect: data["effect"].(string),
			}

			nodeTaints = append(nodeTaints, taint)
		}

		nc.Taints = nodeTaints
	}

	if v, ok := nodeConfig["workload_metadata_config"]; ok {
		nc.WorkloadMetadataConfig = expandWorkloadMetadataConfig(v)
	}

	if v, ok := nodeConfig["sandbox_config"]; ok && len(v.([]interface{})) > 0 {
		conf := v.([]interface{})[0].(map[string]interface{})
		nc.SandboxConfig = &container.SandboxConfig{
			SandboxType: conf["sandbox_type"].(string),
		}
	}
	if v, ok := nodeConfig["boot_disk_kms_key"]; ok {
		nc.BootDiskKmsKey = v.(string)
	}

	if v, ok := nodeConfig["kubelet_config"]; ok {
		nc.KubeletConfig = expandKubeletConfigWithData(d, prefix, v)
	}

	if v, ok := nodeConfig["containerd_config"]; ok {
		nc.ContainerdConfig = expandContainerdConfig(v)
	}

	if v, ok := nodeConfig["linux_node_config"]; ok {
		nc.LinuxNodeConfig = expandLinuxNodeConfig(v)
	}

	if v, ok := nodeConfig["node_group"]; ok {
		nc.NodeGroup = v.(string)
	}

	if v, ok := nodeConfig["advanced_machine_features"]; ok && len(v.([]interface{})) > 0 {
		advanced_machine_features := v.([]interface{})[0].(map[string]interface{})
		nc.AdvancedMachineFeatures = &container.AdvancedMachineFeatures{
			ThreadsPerCore:             int64(advanced_machine_features["threads_per_core"].(int)),
			EnableNestedVirtualization: advanced_machine_features["enable_nested_virtualization"].(bool),
		}
	}

	if v, ok := nodeConfig["sole_tenant_config"]; ok && len(v.([]interface{})) > 0 {
		nc.SoleTenantConfig = expandSoleTenantConfig(v)
	}

	if v, ok := nodeConfig["host_maintenance_policy"]; ok {
		nc.HostMaintenancePolicy = expandHostMaintenancePolicy(v)
	}

	if v, ok := nodeConfig["confidential_nodes"]; ok {
		nc.ConfidentialNodes = expandConfidentialNodes(v)
	}

	if v, ok := nodeConfig["windows_node_config"]; ok {
		nc.WindowsNodeConfig = expandWindowsNodeConfig(v)
	}

	if v, ok := nodeConfig["flex_start"]; ok {
		nc.FlexStart = v.(bool)
	}

	return nc
}

func expandWorkloadMetadataConfig(v interface{}) *container.WorkloadMetadataConfig {
	if v == nil {
		return nil
	}
	ls := v.([]interface{})
	if len(ls) == 0 {
		return nil
	}
	wmc := &container.WorkloadMetadataConfig{}

	cfg := ls[0].(map[string]interface{})

	if v, ok := cfg["mode"]; ok {
		wmc.Mode = v.(string)
	}

	if v, ok := cfg["node_metadata"]; ok {
		wmc.NodeMetadata = v.(string)
	}

	return wmc
}

func expandKubeletConfig(v interface{}) *container.NodeKubeletConfig {
	return expandKubeletConfigWithData(nil, "", v)
}

func expandKubeletConfigWithData(d *schema.ResourceData, prefix string, v interface{}) *container.NodeKubeletConfig {
	if v == nil {
		return nil
	}
	ls := v.([]interface{})
	if len(ls) == 0 {
		return nil
	}
	cfg := ls[0].(map[string]interface{})
	kConfig := &container.NodeKubeletConfig{}
	if cpuManagerPolicy, ok := cfg["cpu_manager_policy"]; ok {
		kConfig.CpuManagerPolicy = cpuManagerPolicy.(string)
	}
	if cpuCfsQuota, ok := cfg["cpu_cfs_quota"]; ok {
		kConfig.CpuCfsQuota = cpuCfsQuota.(bool)
		kConfig.ForceSendFields = append(kConfig.ForceSendFields, "CpuCfsQuota")
	}
	if cpuCfsQuotaPeriod, ok := cfg["cpu_cfs_quota_period"]; ok {
		kConfig.CpuCfsQuotaPeriod = cpuCfsQuotaPeriod.(string)
	}
	if podPidsLimit, ok := cfg["pod_pids_limit"]; ok {
		kConfig.PodPidsLimit = int64(podPidsLimit.(int))
	}
	if imageGcLowThresholdPercent, ok := cfg["image_gc_low_threshold_percent"]; ok {
		kConfig.ImageGcLowThresholdPercent = int64(imageGcLowThresholdPercent.(int))
	}
	if imageGcHighThresholdPercent, ok := cfg["image_gc_high_threshold_percent"]; ok {
		kConfig.ImageGcHighThresholdPercent = int64(imageGcHighThresholdPercent.(int))
	}
	if imageMinimumGcAge, ok := cfg["image_minimum_gc_age"]; ok {
		kConfig.ImageMinimumGcAge = imageMinimumGcAge.(string)
	}
	if imageMaximumGcAge, ok := cfg["image_maximum_gc_age"]; ok {
		kConfig.ImageMaximumGcAge = imageMaximumGcAge.(string)
	}
	if insecureKubeletReadonlyPortEnabled, ok := cfg["insecure_kubelet_readonly_port_enabled"]; ok {
		kConfig.InsecureKubeletReadonlyPortEnabled = insecureKubeletReadonlyPortEnabled.(bool)
		shouldForceSend := false
		if d != nil {
			key := prefix + "node_config.0.kubelet_config.0.insecure_kubelet_readonly_port_enabled"
			if _, exists := d.GetOkExists(key); exists {
				shouldForceSend = true
			}
		}
		if shouldForceSend {
			kConfig.ForceSendFields = append(kConfig.ForceSendFields, "InsecureKubeletReadonlyPortEnabled")
		}
	}
	if allowedUnsafeSysctls, ok := cfg["allowed_unsafe_sysctls"]; ok {
		sysctls := allowedUnsafeSysctls.([]interface{})
		kConfig.AllowedUnsafeSysctls = make([]string, len(sysctls))
		for i, s := range sysctls {
			kConfig.AllowedUnsafeSysctls[i] = s.(string)
		}
	}
	return kConfig
}

func expandLinuxNodeConfig(v interface{}) *container.LinuxNodeConfig {
	if v == nil {
		return nil
	}
	ls := v.([]interface{})
	if len(ls) == 0 {
		return nil
	}
	if ls[0] == nil {
		return &container.LinuxNodeConfig{}
	}
	cfg := ls[0].(map[string]interface{})

	linuxNodeConfig := &container.LinuxNodeConfig{}
	sysctls := expandSysctls(cfg)
	if sysctls != nil {
		linuxNodeConfig.Sysctls = sysctls
	}
	cgroupMode := expandCgroupMode(cfg)
	if len(cgroupMode) != 0 {
		linuxNodeConfig.CgroupMode = cgroupMode
	}
	swapConfig := expandSwapConfig(cfg)
	if swapConfig != nil {
		linuxNodeConfig.SwapConfig = swapConfig
	}

	return linuxNodeConfig
}

func expandSwapConfig(cfg map[string]interface{}) *container.SwapConfig {
	raw, ok := cfg["swap_config"]
	if !ok || raw == nil {
		return nil
	}
	ls := raw.([]interface{})
	if len(ls) == 0 || ls[0] == nil {
		return nil
	}
	m := ls[0].(map[string]interface{})

	enabled, _ := m["enabled"].(bool)
	swapConfig := &container.SwapConfig{
		Enabled: enabled,
	}
	swapConfig.ForceSendFields = append(swapConfig.ForceSendFields, "Enabled")

	if !enabled {
		return swapConfig
	}

	if v, ok := m["boot_disk_profile"]; ok && len(v.([]interface{})) > 0 && v.([]interface{})[0] != nil {
		p := v.([]interface{})[0].(map[string]interface{})
		swapConfig.BootDiskProfile = &container.BootDiskProfile{
			SwapSizeGib:     int64(p["swap_size_gib"].(int)),
			SwapSizePercent: int64(p["swap_size_percent"].(int)),
		}
	}

	if v, ok := m["dedicated_local_ssd_profile"]; ok && len(v.([]interface{})) > 0 && v.([]interface{})[0] != nil {
		p := v.([]interface{})[0].(map[string]interface{})
		swapConfig.DedicatedLocalSsdProfile = &container.DedicatedLocalSsdProfile{
			DiskCount: int64(p["disk_count"].(int)),
		}
	}

	if v, ok := m["ephemeral_local_ssd_profile"]; ok && len(v.([]interface{})) > 0 && v.([]interface{})[0] != nil {
		p := v.([]interface{})[0].(map[string]interface{})
		swapConfig.EphemeralLocalSsdProfile = &container.EphemeralLocalSsdProfile{
			SwapSizeGib:     int64(p["swap_size_gib"].(int)),
			SwapSizePercent: int64(p["swap_size_percent"].(int)),
		}
	}

	if v, ok := m["encryption_config"]; ok && len(v.([]interface{})) > 0 && v.([]interface{})[0] != nil {
		p := v.([]interface{})[0].(map[string]interface{})
		swapConfig.EncryptionConfig = &container.EncryptionConfig{
			Disabled: p["disabled"].(bool),
		}
		swapConfig.EncryptionConfig.ForceSendFields = append(swapConfig.EncryptionConfig.ForceSendFields, "Disabled")
	}

	return swapConfig
}

func expandSysctls(cfg map[string]interface{}) map[string]string {
	sysCfgRaw, ok := cfg["sysctls"]
	if !ok {
		return nil
	}
	sysctls := make(map[string]string)
	for k, v := range sysCfgRaw.(map[string]interface{}) {
		sysctls[k] = v.(string)
	}
	return sysctls
}

func expandCgroupMode(cfg map[string]interface{}) string {
	cgroupMode, ok := cfg["cgroup_mode"]
	if !ok {
		return ""
	}

	return cgroupMode.(string)
}

func expandSoleTenantConfig(v interface{}) *container.SoleTenantConfig {
	if v == nil {
		return nil
	}
	ls := v.([]interface{})
	if len(ls) == 0 {
		return nil
	}
	cfg := ls[0].(map[string]interface{})
	affinitiesRaw, ok := cfg["node_affinity"]
	if !ok {
		return nil
	}
	affinities := make([]*container.NodeAffinity, 0)
	for _, v := range affinitiesRaw.(*schema.Set).List() {
		na := v.(map[string]interface{})

		affinities = append(affinities, &container.NodeAffinity{
			Key:      na["key"].(string),
			Operator: na["operator"].(string),
			Values:   tpgresource.ConvertStringArr(na["values"].([]interface{})),
		})
	}
	return &container.SoleTenantConfig{
		NodeAffinities: affinities,
	}
}

func expandHostMaintenancePolicy(v interface{}) *container.HostMaintenancePolicy {
	if v == nil {
		return nil
	}
	ls := v.([]interface{})
	if len(ls) == 0 {
		return nil
	}
	cfg := ls[0].(map[string]interface{})
	mPolicy := &container.HostMaintenancePolicy{}
	if maintenanceInterval, ok := cfg["maintenance_interval"]; ok {
		mPolicy.MaintenanceInterval = maintenanceInterval.(string)
	}

	return mPolicy
}

func expandConfidentialNodes(configured interface{}) *container.ConfidentialNodes {
	l := configured.([]interface{})
	if len(l) == 0 || l[0] == nil {
		return nil
	}
	config := l[0].(map[string]interface{})
	return &container.ConfidentialNodes{
		Enabled:                  config["enabled"].(bool),
		ConfidentialInstanceType: config["confidential_instance_type"].(string),
	}
}

func flattenNodeConfigDefaults(c *container.NodeConfigDefaults) []map[string]interface{} {
	result := make([]map[string]interface{}, 0, 1)

	if c == nil {
		return result
	}

	result = append(result, map[string]interface{}{})

	result[0]["logging_variant"] = flattenLoggingVariant(c.LoggingConfig)

	result[0]["gcfs_config"] = flattenGcfsConfig(c.GcfsConfig)
	return result
}

func flattenNodeConfig(c *container.NodeConfig, v interface{}) []map[string]interface{} {
	config := make([]map[string]interface{}, 0, 1)

	if c == nil || isNodeConfigEmpty(c) {
		return config
	}

	// default to no prior taint state if there are any issues
	oldTaints := []interface{}{}
	oldNodeConfigSchemaContainer := v.([]interface{})
	if len(oldNodeConfigSchemaContainer) != 0 {
		oldNodeConfigSchema := oldNodeConfigSchemaContainer[0].(map[string]interface{})
		if vt, ok := oldNodeConfigSchema["taint"]; ok && len(vt.([]interface{})) > 0 {
			oldTaints = vt.([]interface{})
		}
	}

	config = append(config, map[string]interface{}{
		"machine_type":                       c.MachineType,
		"disk_size_gb":                       c.DiskSizeGb,
		"disk_type":                          c.DiskType,
		"guest_accelerator":                  flattenContainerGuestAccelerators(c.Accelerators),
		"local_ssd_count":                    c.LocalSsdCount,
		"logging_variant":                    flattenLoggingVariant(c.LoggingConfig),
		"ephemeral_storage_config":           flattenEphemeralStorageConfig(c.EphemeralStorageConfig),
		"local_nvme_ssd_block_config":        flattenLocalNvmeSsdBlockConfig(c.LocalNvmeSsdBlockConfig),
		"ephemeral_storage_local_ssd_config": flattenEphemeralStorageLocalSsdConfig(c.EphemeralStorageLocalSsdConfig),
		"gcfs_config":                        flattenGcfsConfig(c.GcfsConfig),
		"gvnic":                              flattenGvnic(c.Gvnic),
		"reservation_affinity":               flattenGKEReservationAffinity(c.ReservationAffinity),
		"service_account":                    c.ServiceAccount,
		"metadata":                           c.Metadata,
		"image_type":                         c.ImageType,
		"labels":                             c.Labels,
		"resource_labels":                    c.ResourceLabels,
		"tags":                               c.Tags,
		"preemptible":                        c.Preemptible,
		"spot":                               c.Spot,
		"min_cpu_platform":                   c.MinCpuPlatform,
		"shielded_instance_config":           flattenShieldedInstanceConfig(c.ShieldedInstanceConfig),
		"taint":                              flattenTaints(c.Taints, oldTaints),
		"workload_metadata_config":           flattenWorkloadMetadataConfig(c.WorkloadMetadataConfig),
		"sandbox_config":                     flattenSandboxConfig(c.SandboxConfig),
		"host_maintenance_policy":            flattenHostMaintenancePolicy(c.HostMaintenancePolicy),
		"confidential_nodes":                 flattenConfidentialNodes(c.ConfidentialNodes),
		"boot_disk_kms_key":                  c.BootDiskKmsKey,
		"kubelet_config":                     flattenKubeletConfig(c.KubeletConfig),
		"containerd_config":                  flattenContainerdConfig(c.ContainerdConfig),
		"linux_node_config":                  flattenLinuxNodeConfig(c.LinuxNodeConfig),
		"node_group":                         c.NodeGroup,
		"advanced_machine_features":          flattenAdvancedMachineFeaturesConfig(c.AdvancedMachineFeatures),
		"sole_tenant_config":                 flattenSoleTenantConfig(c.SoleTenantConfig),
		"fast_socket":                        flattenFastSocket(c.FastSocket),
		"resource_manager_tags":              flattenResourceManagerTags(c.ResourceManagerTags),
		"windows_node_config":                flattenWindowsNodeConfig(c.WindowsNodeConfig),
		"flex_start":                         c.FlexStart,
	})

	if len(c.OauthScopes) > 0 {
		config[0]["oauth_scopes"] = schema.NewSet(tpgresource.StringScopeHashcode, tpgresource.ConvertStringArrToInterface(c.OauthScopes))
	}

	return config
}

func isNodeConfigEmpty(c *container.NodeConfig) bool {
	if c == nil {
		return true
	}
	if c.MachineType != "" ||
		c.DiskSizeGb != 0 ||
		c.DiskType != "" ||
		c.ImageType != "" ||
		c.ServiceAccount != "" ||
		c.FlexStart ||
		len(c.OauthScopes) > 0 ||
		len(c.Accelerators) > 0 ||
		len(c.Labels) > 0 ||
		len(c.Tags) > 0 ||
		len(c.Metadata) > 0 {
		return false
	}
	if len(flattenAdvancedMachineFeaturesConfig(c.AdvancedMachineFeatures)) > 0 ||
		len(flattenLinuxNodeConfig(c.LinuxNodeConfig)) > 0 ||
		len(flattenWindowsNodeConfig(c.WindowsNodeConfig)) > 0 ||
		len(flattenKubeletConfig(c.KubeletConfig)) > 0 ||
		len(flattenContainerdConfig(c.ContainerdConfig)) > 0 ||
		len(flattenShieldedInstanceConfig(c.ShieldedInstanceConfig)) > 0 {
		return false
	}
	return true
}

func flattenAdvancedMachineFeaturesConfig(c *container.AdvancedMachineFeatures) []map[string]interface{} {
	result := []map[string]interface{}{}
	if c != nil && (c.ThreadsPerCore != 0 || c.EnableNestedVirtualization) {
		result = append(result, map[string]interface{}{
			"threads_per_core":             c.ThreadsPerCore,
			"enable_nested_virtualization": c.EnableNestedVirtualization,
		})
	}
	return result
}

func flattenContainerGuestAccelerators(c []*container.AcceleratorConfig) []map[string]interface{} {
	result := []map[string]interface{}{}
	for _, accel := range c {
		accelerator := map[string]interface{}{
			"count":              accel.AcceleratorCount,
			"type":               accel.AcceleratorType,
			"gpu_partition_size": accel.GpuPartitionSize,
		}
		if accel.GpuDriverInstallationConfig != nil {
			accelerator["gpu_driver_installation_config"] = []map[string]interface{}{
				{
					"gpu_driver_version": accel.GpuDriverInstallationConfig.GpuDriverVersion,
				},
			}
		}
		if accel.GpuSharingConfig != nil {
			accelerator["gpu_sharing_config"] = []map[string]interface{}{
				{
					"gpu_sharing_strategy":       accel.GpuSharingConfig.GpuSharingStrategy,
					"max_shared_clients_per_gpu": accel.GpuSharingConfig.MaxSharedClientsPerGpu,
				},
			}
		}
		result = append(result, accelerator)
	}
	return result
}

func flattenShieldedInstanceConfig(c *container.ShieldedInstanceConfig) []map[string]interface{} {
	result := []map[string]interface{}{}
	if c != nil {
		result = append(result, map[string]interface{}{
			"enable_secure_boot":          c.EnableSecureBoot,
			"enable_integrity_monitoring": c.EnableIntegrityMonitoring,
		})
	}
	return result
}

func flattenEphemeralStorageConfig(c *container.EphemeralStorageConfig) []map[string]interface{} {
	result := []map[string]interface{}{}
	if c != nil {
		result = append(result, map[string]interface{}{
			"local_ssd_count": c.LocalSsdCount,
		})
	}
	return result
}

func flattenLocalNvmeSsdBlockConfig(c *container.LocalNvmeSsdBlockConfig) []map[string]interface{} {
	result := []map[string]interface{}{}
	if c != nil {
		result = append(result, map[string]interface{}{
			"local_ssd_count": c.LocalSsdCount,
		})
	}
	return result
}

func flattenEphemeralStorageLocalSsdConfig(c *container.EphemeralStorageLocalSsdConfig) []map[string]interface{} {
	result := []map[string]interface{}{}
	if c != nil {
		result = append(result, map[string]interface{}{
			"local_ssd_count":  c.LocalSsdCount,
			"data_cache_count": c.DataCacheCount,
		})
	}
	return result
}

func flattenLoggingVariant(c *container.NodePoolLoggingConfig) string {
	variant := "DEFAULT"
	if c != nil && c.VariantConfig != nil && c.VariantConfig.Variant != "" {
		variant = c.VariantConfig.Variant
	}
	return variant
}

func flattenGcfsConfig(c *container.GcfsConfig) []map[string]interface{} {
	result := []map[string]interface{}{}
	if c != nil {
		result = append(result, map[string]interface{}{
			"enabled": c.Enabled,
		})
	}
	return result
}

func flattenGvnic(c *container.VirtualNIC) []map[string]interface{} {
	result := []map[string]interface{}{}
	if c != nil {
		result = append(result, map[string]interface{}{
			"enabled": c.Enabled,
		})
	}
	return result
}

func flattenGKEReservationAffinity(c *container.ReservationAffinity) []map[string]interface{} {
	result := []map[string]interface{}{}
	if c != nil {
		result = append(result, map[string]interface{}{
			"consume_reservation_type": c.ConsumeReservationType,
			"key":                      c.Key,
			"values":                   c.Values,
		})
	}
	return result
}

// flattenTaints records the set of taints already present in state.
func flattenTaints(c []*container.NodeTaint, oldTaints []interface{}) []map[string]interface{} {
	taintKeys := map[string]struct{}{}
	for _, raw := range oldTaints {
		data := raw.(map[string]interface{})
		taintKey := data["key"].(string)
		taintKeys[taintKey] = struct{}{}
	}

	result := []map[string]interface{}{}
	for _, taint := range c {
		if _, ok := taintKeys[taint.Key]; ok {
			result = append(result, map[string]interface{}{
				"key":    taint.Key,
				"value":  taint.Value,
				"effect": taint.Effect,
			})
		}
	}

	return result
}

func flattenWorkloadMetadataConfig(c *container.WorkloadMetadataConfig) []map[string]interface{} {
	result := []map[string]interface{}{}
	if c != nil {
		result = append(result, map[string]interface{}{
			"mode":          c.Mode,
			"node_metadata": c.NodeMetadata,
		})
	}
	return result
}
func flattenSandboxConfig(c *container.SandboxConfig) []map[string]interface{} {
	result := []map[string]interface{}{}
	if c != nil {
		result = append(result, map[string]interface{}{
			"sandbox_type": c.SandboxType,
		})
	}
	return result
}

func containerNodePoolResourceLabelsDiffSuppress(k, old, new string, d *schema.ResourceData) bool {
	// Suppress diffs for server-specified labels prefixed with "goog-gke"
	if strings.Contains(k, "resource_labels.goog-gke") && new == "" {
		return true
	}

	// Let diff be determined by resource_labels (above)
	if strings.Contains(k, "resource_labels.%") {
		return true
	}

	// For other keys, don't suppress diff.
	return false
}

func containerNodePoolLabelsSuppress(k, old, new string, d *schema.ResourceData) bool {
	// Node configs are embedded into multiple resources (container cluster and
	// container node pool) so we determine the node config key dynamically.
	idx := strings.Index(k, ".labels.")
	if idx < 0 {
		return false
	}

	root := k[:idx]

	// Right now, GKE only applies its own out-of-band labels when you enable
	// Sandbox. We only need to perform diff suppression in this case;
	// otherwise, the default Terraform behavior is fine.
	o, n := d.GetChange(root + ".sandbox_config.0.sandbox_type")
	if o == nil || n == nil {
		return false
	}

	// Pull the entire changeset as a list rather than trying to deal with each
	// element individually.
	o, n = d.GetChange(root + ".labels")
	if o == nil || n == nil {
		return false
	}

	labels := n.(map[string]interface{})

	// Remove all current labels, skipping GKE-managed ones if not present in
	// the new configuration.
	for key, value := range o.(map[string]interface{}) {
		if nv, ok := labels[key]; ok && nv == value {
			delete(labels, key)
		} else if !strings.HasPrefix(key, "sandbox.gke.io/") {
			// User-provided label removed in new configuration.
			return false
		}
	}

	// If, at this point, the map still has elements, the new configuration
	// added an additional taint.
	if len(labels) > 0 {
		return false
	}

	return true
}

func flattenKubeletConfig(c *container.NodeKubeletConfig) []map[string]interface{} {
	result := []map[string]interface{}{}
	if c != nil {
		result = append(result, map[string]interface{}{
			"cpu_cfs_quota":                   c.CpuCfsQuota,
			"cpu_cfs_quota_period":            c.CpuCfsQuotaPeriod,
			"cpu_manager_policy":              c.CpuManagerPolicy,
			"pod_pids_limit":                  c.PodPidsLimit,
			"image_gc_low_threshold_percent":  c.ImageGcLowThresholdPercent,
			"image_gc_high_threshold_percent": c.ImageGcHighThresholdPercent,
			"image_minimum_gc_age":                   c.ImageMinimumGcAge,
			"image_maximum_gc_age":                   c.ImageMaximumGcAge,
			"insecure_kubelet_readonly_port_enabled": c.InsecureKubeletReadonlyPortEnabled,
			"allowed_unsafe_sysctls":                 c.AllowedUnsafeSysctls,
		})
	}
	return result
}

func flattenLinuxNodeConfig(c *container.LinuxNodeConfig) []map[string]interface{} {
	result := []map[string]interface{}{}
	if c != nil {
		result = append(result, map[string]interface{}{
			"sysctls":     c.Sysctls,
			"cgroup_mode": c.CgroupMode,
			"swap_config": flattenSwapConfig(c.SwapConfig),
		})
	}
	return result
}

func flattenSwapConfig(c *container.SwapConfig) []map[string]interface{} {
	if c == nil {
		return nil
	}
	m := map[string]interface{}{
		"enabled": c.Enabled,
	}

	if c.BootDiskProfile != nil {
		m["boot_disk_profile"] = []map[string]interface{}{
			{
				"swap_size_gib":     c.BootDiskProfile.SwapSizeGib,
				"swap_size_percent": c.BootDiskProfile.SwapSizePercent,
			},
		}
	}

	if c.DedicatedLocalSsdProfile != nil {
		m["dedicated_local_ssd_profile"] = []map[string]interface{}{
			{
				"disk_count": c.DedicatedLocalSsdProfile.DiskCount,
			},
		}
	}

	if c.EphemeralLocalSsdProfile != nil {
		m["ephemeral_local_ssd_profile"] = []map[string]interface{}{
			{
				"swap_size_gib":     c.EphemeralLocalSsdProfile.SwapSizeGib,
				"swap_size_percent": c.EphemeralLocalSsdProfile.SwapSizePercent,
			},
		}
	}

	if c.EncryptionConfig != nil {
		m["encryption_config"] = []map[string]interface{}{
			{
				"disabled": c.EncryptionConfig.Disabled,
			},
		}
	}

	return []map[string]interface{}{m}
}

func flattenConfidentialNodes(c *container.ConfidentialNodes) []map[string]interface{} {
	result := []map[string]interface{}{}
	if c != nil {
		result = append(result, map[string]interface{}{
			"enabled":                    c.Enabled,
			"confidential_instance_type": c.ConfidentialInstanceType,
		})
	}
	return result
}

func flattenSoleTenantConfig(c *container.SoleTenantConfig) []map[string]interface{} {
	result := []map[string]interface{}{}
	if c == nil {
		return result
	}
	affinities := []map[string]interface{}{}
	for _, affinity := range c.NodeAffinities {
		affinities = append(affinities, map[string]interface{}{
			"key":      affinity.Key,
			"operator": affinity.Operator,
			"values":   affinity.Values,
		})
	}
	return append(result, map[string]interface{}{
		"node_affinity": affinities,
	})
}

func flattenFastSocket(c *container.FastSocket) []map[string]interface{} {
	result := []map[string]interface{}{}
	if c != nil {
		result = append(result, map[string]interface{}{
			"enabled": c.Enabled,
		})
	}
	return result
}

func flattenHostMaintenancePolicy(c *container.HostMaintenancePolicy) []map[string]interface{} {
	result := []map[string]interface{}{}
	if c != nil {
		result = append(result, map[string]interface{}{
			"maintenance_interval": c.MaintenanceInterval,
		})
	}

	return result
}

func expandWindowsNodeConfig(v interface{}) *container.WindowsNodeConfig {
	if v == nil {
		return nil
	}
	ls := v.([]interface{})
	if len(ls) == 0 {
		return nil
	}
	wnc := &container.WindowsNodeConfig{}
	cfg := ls[0].(map[string]interface{})
	if val, ok := cfg["os_version"]; ok {
		wnc.OsVersion = val.(string)
	}
	return wnc
}

func flattenWindowsNodeConfig(c *container.WindowsNodeConfig) []map[string]interface{} {
	result := []map[string]interface{}{}
	if c != nil && c.OsVersion != "" {
		result = append(result, map[string]interface{}{
			"os_version": c.OsVersion,
		})
	}
	return result
}

func expandResourceManagerTags(v interface{}) *container.ResourceManagerTags {
	if v == nil {
		return nil
	}

	rmts := make(map[string]string)

	if v != nil {
		rmts = tpgresource.ConvertStringMap(v.(map[string]interface{}))
	}

	return &container.ResourceManagerTags{
		Tags:            rmts,
		ForceSendFields: []string{"Tags"},
	}
}

func flattenResourceManagerTags(c *container.ResourceManagerTags) map[string]interface{} {
	if c == nil {
		return nil
	}

	rmt := make(map[string]interface{})

	for k, v := range c.Tags {
		rmt[k] = v
	}

	return rmt
}

func schemaContainerdConfig() *schema.Schema {
	return &schema.Schema{
		Type:        schema.TypeList,
		Optional:    true,
		Computed:    true,
		Description: "Parameters for containerd configuration.",
		MaxItems:    1,
		Elem: &schema.Resource{Schema: map[string]*schema.Schema{
			"private_registry_access_config": {
				Type:        schema.TypeList,
				Optional:    true,
				Description: "Parameters for private container registries configuration.",
				MaxItems:    1,
				Elem: &schema.Resource{Schema: map[string]*schema.Schema{
					"enabled": {
						Type:        schema.TypeBool,
						Required:    true,
						Description: "Whether or not private registries are configured.",
					},
					"certificate_authority_domain_config": {
						Type:        schema.TypeList,
						Optional:    true,
						Description: "Parameters for configuring CA certificate and domains.",
						Elem: &schema.Resource{Schema: map[string]*schema.Schema{
							"fqdns": {
								Type:        schema.TypeList,
								Required:    true,
								Description: "List of fully-qualified-domain-names. IPv4s and port specification are supported.",
								Elem:        &schema.Schema{Type: schema.TypeString},
							},
							"gcp_secret_manager_certificate_config": {
								Type:        schema.TypeList,
								Required:    true,
								Description: "Parameters for configuring a certificate hosted in GCP SecretManager.",
								MaxItems:    1,
								Elem: &schema.Resource{Schema: map[string]*schema.Schema{
									"secret_uri": {
										Type:        schema.TypeString,
										Required:    true,
										Description: "URI for the secret that hosts a certificate. Must be in the format 'projects/PROJECT_NUM/secrets/SECRET_NAME/versions/VERSION_OR_LATEST'.",
									},
								}},
							},
						}},
					},
				}},
			},
			"writable_cgroups": {
				Type:        schema.TypeList,
				Description: `Parameters for writable cgroups configuration.`,
				Optional:    true,
				MaxItems:    1,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						"enabled": {
							Type:        schema.TypeBool,
							Required:    true,
							Description: `Whether writable cgroups are enabled.`,
						},
					},
				},
			},
			"registry_hosts": {
				Type:        schema.TypeList,
				Optional:    true,
				Description: "Configures containerd registry host configuration. Each registry_hosts entry represents a hosts.toml file.",
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						"server": {
							Type:        schema.TypeString,
							Required:    true,
							Description: "Defines the host name of the registry server.",
						},
						"hosts": {
							Type:        schema.TypeList,
							Optional:    true,
							Description: "Configures a list of host-specific configurations for the server.",
							Elem: &schema.Resource{Schema: map[string]*schema.Schema{
								"host": {
									Type:        schema.TypeString,
									Required:    true,
									Description: "Configures the registry host/mirror.",
								},
								"capabilities": {
									Type:        schema.TypeList,
									Optional:    true,
									Description: "Represent the capabilities of the registry host, specifying what operations a host is capable of performing.",
									Elem:        &schema.Schema{Type: schema.TypeString},
								},
								"override_path": {
									Type:        schema.TypeBool,
									Optional:    true,
									Description: "Indicate the host's API root endpoint is defined in the URL path rather than by the API specification.",
								},
								"dial_timeout": {
									Type:        schema.TypeString,
									Optional:    true,
									Description: "Specifies the maximum duration allowed for a connection attempt to complete.",
								},
								"header": {
									Type:        schema.TypeList,
									Optional:    true,
									Description: "Configures the registry host headers.",
									Elem: &schema.Resource{Schema: map[string]*schema.Schema{
										"key": {
											Type:        schema.TypeString,
											Required:    true,
											Description: "Configures the header key.",
										},
										"value": {
											Type:        schema.TypeList,
											Required:    true,
											Description: "Configures the header value.",
											Elem:        &schema.Schema{Type: schema.TypeString},
										},
									}},
								},
								"ca": {
									Type:        schema.TypeList,
									Optional:    true,
									Description: "Configures the registry host certificate.",
									Elem: &schema.Resource{Schema: map[string]*schema.Schema{
										"gcp_secret_manager_secret_uri": {
											Type:        schema.TypeString,
											Optional:    true,
											Description: "URI for the Secret Manager secret that hosts the certificate.",
										},
									}},
								},
								"client": {
									Type:        schema.TypeList,
									Optional:    true,
									Description: "Configures the registry host client certificate and key.",
									Elem: &schema.Resource{Schema: map[string]*schema.Schema{
										"cert": {
											Type:        schema.TypeList,
											Required:    true,
											MaxItems:    1,
											Description: "Configures the client certificate.",
											Elem: &schema.Resource{Schema: map[string]*schema.Schema{
												"gcp_secret_manager_secret_uri": {
													Type:        schema.TypeString,
													Optional:    true,
													Description: "URI for the Secret Manager secret that hosts the client certificate.",
												},
											}},
										},
										"key": {
											Type:        schema.TypeList,
											Optional:    true,
											MaxItems:    1,
											Description: "Configures the client private key.",
											Elem: &schema.Resource{Schema: map[string]*schema.Schema{
												"gcp_secret_manager_secret_uri": {
													Type:        schema.TypeString,
													Optional:    true,
													Description: "URI for the Secret Manager secret that hosts the client private key.",
												},
											}},
										},
									}},
								},
							}},
						},
					},
				},
			},
		}},
	}
}

func expandContainerdConfig(v interface{}) *container.ContainerdConfig {
	if v == nil {
		return nil
	}
	ls := v.([]interface{})
	if len(ls) == 0 {
		return nil
	}
	if ls[0] == nil {
		return &container.ContainerdConfig{}
	}
	cfg := ls[0].(map[string]interface{})

	cc := &container.ContainerdConfig{}
	cc.PrivateRegistryAccessConfig = expandPrivateRegistryAccessConfig(cfg["private_registry_access_config"])
	cc.WritableCgroups = expandWritableCgroups(cfg["writable_cgroups"])
	cc.RegistryHosts = expandRegistryHosts(cfg["registry_hosts"])
	return cc
}

func expandPrivateRegistryAccessConfig(v interface{}) *container.PrivateRegistryAccessConfig {
	if v == nil {
		return nil
	}
	ls := v.([]interface{})
	if len(ls) == 0 {
		return nil
	}
	if ls[0] == nil {
		return &container.PrivateRegistryAccessConfig{}
	}
	cfg := ls[0].(map[string]interface{})

	pracc := &container.PrivateRegistryAccessConfig{}
	if enabled, ok := cfg["enabled"]; ok {
		pracc.Enabled = enabled.(bool)
	}
	if caCfgRaw, ok := cfg["certificate_authority_domain_config"]; ok {
		ls := caCfgRaw.([]interface{})
		pracc.CertificateAuthorityDomainConfig = make([]*container.CertificateAuthorityDomainConfig, len(ls))
		for i, caCfg := range ls {
			pracc.CertificateAuthorityDomainConfig[i] = expandCADomainConfig(caCfg)
		}
	}

	return pracc
}

func expandCADomainConfig(v interface{}) *container.CertificateAuthorityDomainConfig {
	if v == nil {
		return nil
	}
	cfg := v.(map[string]interface{})

	caConfig := &container.CertificateAuthorityDomainConfig{}
	if v, ok := cfg["fqdns"]; ok {
		fqdns := v.([]interface{})
		caConfig.Fqdns = make([]string, len(fqdns))
		for i, dn := range fqdns {
			caConfig.Fqdns[i] = dn.(string)
		}
	}

	caConfig.GcpSecretManagerCertificateConfig = expandGCPSecretManagerCertificateConfig(cfg["gcp_secret_manager_certificate_config"])

	return caConfig
}

func expandGCPSecretManagerCertificateConfig(v interface{}) *container.GCPSecretManagerCertificateConfig {
	if v == nil {
		return nil
	}
	ls := v.([]interface{})
	if len(ls) == 0 {
		return nil
	}
	if ls[0] == nil {
		return &container.GCPSecretManagerCertificateConfig{}
	}
	cfg := ls[0].(map[string]interface{})

	gcpSMConfig := &container.GCPSecretManagerCertificateConfig{}
	if v, ok := cfg["secret_uri"]; ok {
		gcpSMConfig.SecretUri = v.(string)
	}
	return gcpSMConfig
}

func expandWritableCgroups(v interface{}) *container.WritableCgroups {
	if v == nil {
		return nil
	}
	ls := v.([]interface{})
	if len(ls) == 0 {
		return nil
	}
	if ls[0] == nil {
		return &container.WritableCgroups{}
	}
	cfg := ls[0].(map[string]interface{})

	wcg := &container.WritableCgroups{}
	if enabled, ok := cfg["enabled"]; ok {
		wcg.Enabled = enabled.(bool)
	}
	return wcg
}

func expandRegistryHosts(v interface{}) []*container.RegistryHostConfig {
	if v == nil {
		return nil
	}
	ls := v.([]interface{})
	if len(ls) == 0 {
		return nil
	}
	registryHosts := make([]*container.RegistryHostConfig, 0, len(ls))
	for _, raw := range ls {
		data := raw.(map[string]interface{})
		rh := &container.RegistryHostConfig{
			Server: data["server"].(string),
		}
		if v, ok := data["hosts"]; ok {
			hosts := v.([]interface{})
			rh.Hosts = make([]*container.HostConfig, 0, len(hosts))
			for _, rawHost := range hosts {
				hostData := rawHost.(map[string]interface{})
				h := &container.HostConfig{
					Host: hostData["host"].(string),
				}
				if v, ok := hostData["override_path"]; ok {
					h.OverridePath = v.(bool)
				}
				if v, ok := hostData["dial_timeout"]; ok {
					h.DialTimeout = v.(string)
				}
				if v, ok := hostData["capabilities"]; ok {
					cap := v.([]interface{})
					h.Capabilities = make([]string, len(cap))
					for i, c := range cap {
						h.Capabilities[i] = c.(string)
					}
				}
				if v, ok := hostData["header"]; ok {
					headers := v.([]interface{})
					h.Header = make([]*container.RegistryHeader, len(headers))
					for i, headerRaw := range headers {
						h.Header[i] = expandRegistryHeader(headerRaw)
					}
				}
				if v, ok := hostData["ca"]; ok {
					ca := v.([]interface{})
					h.Ca = make([]*container.CertificateConfig, len(ca))
					for i, caRaw := range ca {
						h.Ca[i] = expandRegistryCertificateConfig(caRaw)
					}
				}
				if v, ok := hostData["client"]; ok {
					client := v.([]interface{})
					h.Client = make([]*container.CertificateConfigPair, len(client))
					for i, clientRaw := range client {
						h.Client[i] = expandRegistryCertificateConfigPair(clientRaw)
					}
				}
				rh.Hosts = append(rh.Hosts, h)
			}
		}
		registryHosts = append(registryHosts, rh)
	}
	return registryHosts
}

func expandRegistryHeader(v interface{}) *container.RegistryHeader {
	header := &container.RegistryHeader{}
	if v == nil {
		return header
	}
	ls := v.(map[string]interface{})
	if val, ok := ls["key"]; ok {
		header.Key = val.(string)
	}
	if val, ok := ls["value"]; ok {
		headerVal := val.([]interface{})
		header.Value = make([]string, len(headerVal))
		for i, hv := range headerVal {
			header.Value[i] = hv.(string)
		}
	}
	return header
}

func expandRegistryCertificateConfig(v interface{}) *container.CertificateConfig {
	cfg := &container.CertificateConfig{}
	if v == nil {
		return cfg
	}
	ls := v.(map[string]interface{})
	if val, ok := ls["gcp_secret_manager_secret_uri"]; ok {
		cfg.GcpSecretManagerSecretUri = val.(string)
	}
	return cfg
}

func expandRegistryCertificateConfigPair(v interface{}) *container.CertificateConfigPair {
	cfg := &container.CertificateConfigPair{}
	if v == nil {
		return cfg
	}
	ls := v.(map[string]interface{})
	if val, ok := ls["cert"]; ok {
		certRaw := val.([]interface{})
		if len(certRaw) > 0 {
			cfg.Cert = expandRegistryCertificateConfig(certRaw[0])
		}
	}
	if val, ok := ls["key"]; ok {
		keyRaw := val.([]interface{})
		if len(keyRaw) > 0 {
			cfg.Key = expandRegistryCertificateConfig(keyRaw[0])
		}
	}
	return cfg
}

func flattenContainerdConfig(c *container.ContainerdConfig) []map[string]interface{} {
	if c == nil {
		return nil
	}
	result := []map[string]interface{}{}
	r := map[string]interface{}{}
	if c.PrivateRegistryAccessConfig != nil {
		r["private_registry_access_config"] = flattenPrivateRegistryAccessConfig(c.PrivateRegistryAccessConfig)
	}
	if c.WritableCgroups != nil {
		r["writable_cgroups"] = flattenWritableCgroups(c.WritableCgroups)
	}
	if c.RegistryHosts != nil {
		r["registry_hosts"] = flattenRegistryHosts(c.RegistryHosts)
	}
	if len(r) == 0 {
		return nil
	}
	return append(result, r)
}

func flattenRegistryHosts(registryHosts []*container.RegistryHostConfig) []map[string]interface{} {
	if len(registryHosts) == 0 {
		return nil
	}
	items := []map[string]interface{}{}

	for _, host := range registryHosts {
		item := make(map[string]interface{})
		item["server"] = host.Server
		item["hosts"] = flattenHostInRegistryHosts(host.Hosts)
		items = append(items, item)
	}
	return items
}

func flattenHostInRegistryHosts(hosts []*container.HostConfig) []map[string]interface{} {
	if len(hosts) == 0 {
		return nil
	}
	items := make([]map[string]interface{}, 0, len(hosts))
	for _, h := range hosts {
		item := make(map[string]interface{})
		item["host"] = h.Host
		item["capabilities"] = h.Capabilities
		item["override_path"] = h.OverridePath
		item["dial_timeout"] = h.DialTimeout

		if h.Header != nil {
			tmp := make([]interface{}, len(h.Header))
			for i, val := range h.Header {
				tmp[i] = map[string]interface{}{
					"key":   val.Key,
					"value": val.Value,
				}
			}
			item["header"] = tmp
		}

		if h.Ca != nil {
			tmp := make([]interface{}, len(h.Ca))
			for i, val := range h.Ca {
				if val != nil && val.GcpSecretManagerSecretUri != "" {
					tmp[i] = map[string]interface{}{
						"gcp_secret_manager_secret_uri": val.GcpSecretManagerSecretUri,
					}
				}
			}
			item["ca"] = tmp
		}

		if h.Client != nil {
			tmp := make([]interface{}, len(h.Client))
			for i, val := range h.Client {
				currentClient := map[string]interface{}{}
				if val != nil && val.Cert != nil && val.Cert.GcpSecretManagerSecretUri != "" {
					currentClient["cert"] = []interface{}{
						map[string]interface{}{
							"gcp_secret_manager_secret_uri": val.Cert.GcpSecretManagerSecretUri,
						},
					}
				}
				if val != nil && val.Key != nil && val.Key.GcpSecretManagerSecretUri != "" {
					currentClient["key"] = []interface{}{
						map[string]interface{}{
							"gcp_secret_manager_secret_uri": val.Key.GcpSecretManagerSecretUri,
						},
					}
				}
				tmp[i] = currentClient
			}
			item["client"] = tmp
		}
		items = append(items, item)
	}
	return items
}

func flattenPrivateRegistryAccessConfig(c *container.PrivateRegistryAccessConfig) []map[string]interface{} {
	if c == nil {
		return nil
	}
	r := map[string]interface{}{
		"enabled": c.Enabled,
	}
	if c.CertificateAuthorityDomainConfig != nil {
		caConfigs := make([]interface{}, len(c.CertificateAuthorityDomainConfig))
		for i, caCfg := range c.CertificateAuthorityDomainConfig {
			caConfigs[i] = flattenCADomainConfig(caCfg)
		}
		r["certificate_authority_domain_config"] = caConfigs
	}
	return []map[string]interface{}{r}
}

func flattenCADomainConfig(c *container.CertificateAuthorityDomainConfig) map[string]interface{} {
	if c == nil {
		return nil
	}
	r := map[string]interface{}{
		"fqdns": c.Fqdns,
	}
	if c.GcpSecretManagerCertificateConfig != nil {
		r["gcp_secret_manager_certificate_config"] = flattenGCPSecretManagerCertificateConfig(c.GcpSecretManagerCertificateConfig)
	}
	return r
}

func flattenGCPSecretManagerCertificateConfig(c *container.GCPSecretManagerCertificateConfig) []map[string]interface{} {
	if c == nil {
		return nil
	}
	r := map[string]interface{}{
		"secret_uri": c.SecretUri,
	}
	return []map[string]interface{}{r}
}

func flattenWritableCgroups(c *container.WritableCgroups) []map[string]interface{} {
	if c == nil {
		return nil
	}
	r := map[string]interface{}{
		"enabled": c.Enabled,
	}
	return []map[string]interface{}{r}
}
