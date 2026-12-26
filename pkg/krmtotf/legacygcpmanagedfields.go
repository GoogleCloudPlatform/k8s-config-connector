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

package krmtotf

import (
	"encoding/json"
	"fmt"

	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/k8s"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/text"

	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/structured-merge-diff/v4/fieldpath"
)

func ResolveLegacyGCPManagedFields(r *Resource, liveState *terraform.InstanceState, config map[string]interface{}) error {
	// TODO(kcc-eng): This is a temporary workaround for the well-known cases of
	//  autoscaling/auto-updating fields. When the full GCP-managed fields story
	//  is in place, this will be made fully generic.
	if liveState.Empty() {
		// If the resource is being created, then there is nothing from GCP to
		// manage yet. Use the values explicitly from the customer.
		return nil
	}
	switch r.GroupVersionKind().Kind {
	case "SQLInstance":
		return resolveSQLInstanceDiskSize(r, config)
	case "ContainerCluster":
		if err := resolveContainerClusterNodeVersion(r, config); err != nil {
			return err
		}
		if err := resolveContainerClusterNodeConfig(r, liveState, config); err != nil {
			return err
		}
		return nil
	case "ContainerNodePool":
		if err := resolveContainerNodePoolVersion(r, config); err != nil {
			return err
		}
		if err := resolveContainerNodePoolInitialNodeCount(r, config); err != nil {
			return err
		}
		if err := resolveContainerNodePoolNodeCount(r, config); err != nil {
			return err
		}
		if err := resolveContainerNodePoolNodeConfig(r, config); err != nil {
			return err
		}
		return nil
	case "ComputeBackendService":
		return resolveComputeBackendServiceBackend(r, config)
	case "BigtableInstance":
		return resolveBigtableInstanceNumNodes(r, config)
	default:
		return nil
	}
}

func isGCPManagedField(kind, field string) bool {
	// TODO(kcc-eng): This is a temporary workaround for the well-known cases of
	//  autoscaling/auto-updating fields. When the full GCP-managed fields story
	//  is in place, this will be made fully generic.
	switch kind {
	case "SQLInstance":
		return field == "settings.disk_size"
	case "ContainerCluster":
		return field == "node_version"
	case "ContainerNodePool":
		switch field {
		case "version", "node_count", "initial_node_count":
			return true
		default:
			return false
		}
	case "BigQueryConnectionConnection":
		return field == "cloud_resource.service_account_id"
	}
	return false
}

func resolveSQLInstanceDiskSize(r *Resource, config map[string]interface{}) error {
	// Customers can opt-in to automatic disk resizes. Customers can set this
	// manually, but GCP will also automatically update the field if the
	// capacity reaches a certain threshold. For more information, see:
	// https://cloud.google.com/sql/docs/mysql/instance-settings
	autoresizeEnabled, found, err := unstructured.NestedBool(config, "settings", "diskAutoresize")
	if err != nil {
		return fmt.Errorf("error determining if disk autoresize is set: %w", err)
	}
	if !found || !autoresizeEnabled {
		// Autoresize is disabled, so no special behavior required.
		return nil
	}
	if err := removeFromConfigIfNotApplied(r, config, "settings", "diskSize"); err != nil {
		return fmt.Errorf("error resolving disk size in config: %w", err)
	}
	return nil
}

func resolveContainerClusterNodeVersion(r *Resource, config map[string]interface{}) error {
	// If the customer sets a release channel on their cluster, then GKE assumes ownership
	// of the node version and will automatically revert any changes.
	releaseChannel, found, err := unstructured.NestedMap(config, "releaseChannel")
	if err != nil {
		return fmt.Errorf("error determining if release channel is set: %w", err)
	}
	if !found || releaseChannel == nil {
		// Release channel is not specified, so no special behavior required.
		return nil
	}
	if err := removeFromConfigIfNotApplied(r, config, "nodeVersion"); err != nil {
		return fmt.Errorf("error resolving node version in config: %w", err)
	}
	return nil
}

func resolveContainerNodePoolVersion(r *Resource, config map[string]interface{}) error {
	autoUpgrade, found, err := unstructured.NestedBool(config, "management", "autoUpgrade")
	if err != nil {
		return fmt.Errorf("error determining if autoupgrade is set: %w", err)
	}
	if !found || !autoUpgrade {
		// Autoupgrade is disabled, so no special behavior required.
		return nil
	}
	field := "version"
	if err := removeFromConfigIfNotApplied(r, config, field); err != nil {
		return fmt.Errorf("error resolving field '%v' in config: %w", field, err)
	}
	return nil
}

// Remove `nodeConfig` from the desired config when `remove-default-node-pool`
// directive is set to `true` and the liveState doesn't contain this field.
//
// When `remove-default-node-pool` directive is set to `true`, the default node
// pool will be removed, and `spec.nodeConfig` field should be managed by the API.
// However, because the service-generated value of `spec.nodeConfig` contains
// lists, which are preserved by KCC even if the live state of the GCP resource
// no longer has `nodeConfig` field, it triggers unexpected recreation of the
// resource. So in this case, we need to manually clean up `nodeConfig` field.
func resolveContainerClusterNodeConfig(r *Resource, liveState *terraform.InstanceState, config map[string]interface{}) error {
	removeDefaultNodePoolDirective := "remove-default-node-pool"
	nodeConfigFieldInTFState := "node_config"
	nodeConfigFieldInKRMConfig := text.SnakeCaseToLowerCamelCase(nodeConfigFieldInTFState)

	key := k8s.FormatAnnotation(removeDefaultNodePoolDirective)
	val, ok := k8s.GetAnnotation(key, r)
	if !ok || val != "true" {
		return nil
	}

	liveStateMap := InstanceStateToMap(r.TFResource, liveState)
	exists, err := topLevelObjectFieldExistsInStateMap(liveStateMap, nodeConfigFieldInTFState)
	if err != nil {
		return fmt.Errorf("error resolving field '%v' in 'ContainerCluster': %w", nodeConfigFieldInKRMConfig, err)
	}
	if exists && !isContainerClusterNodeConfigEmpty(liveStateMap[nodeConfigFieldInTFState]) {
		return nil
	}

	if err := removeFromConfigIfNotApplied(r, config, nodeConfigFieldInKRMConfig); err != nil {
		return fmt.Errorf("error removing field '%v' in config: %w", nodeConfigFieldInKRMConfig, err)
	}
	return nil
}

func topLevelObjectFieldExistsInStateMap(state map[string]interface{}, field string) (bool, error) {
	value, ok := state[field]
	if !ok {
		return false, nil
	}
	listVal, ok := value.([]interface{})
	if !ok {
		return false, fmt.Errorf("field '%v' is not an object field", field)
	}
	// An object field should be considered non-existent if no sub-field is specified.
	if len(listVal) == 0 {
		return false, nil
	}
	// The response returned by terraform may insert a list of size 1 for nested fields.
	return listVal[0] != nil, nil
}

// isContainerClusterNodeConfigEmpty checks if node_config in live state contains only default/zero values.
// When remove-default-node-pool is true, GKE deletes the default node pool but may leave an empty
// nodeConfig object in the API response with default/zero values (e.g. advancedMachineFeatures with
// threadsPerCore: 0 and enableNestedVirtualization: false). A real node pool configuration will
// always have non-zero attributes such as machineType, diskSizeGb, oauthScopes, etc.
func isContainerClusterNodeConfigEmpty(nodeConfigVal interface{}) bool {
	listVal, ok := nodeConfigVal.([]interface{})
	if !ok || len(listVal) == 0 || listVal[0] == nil {
		return true
	}
	return isNodeConfigValueEmpty(listVal[0])
}

func isNodeConfigValueEmpty(v interface{}) bool {
	if v == nil {
		return true
	}
	switch val := v.(type) {
	case string:
		return val == ""
	case bool:
		return !val
	case int:
		return val == 0
	case int32:
		return val == 0
	case int64:
		return val == 0
	case float32:
		return val == 0
	case float64:
		return val == 0
	case []interface{}:
		if len(val) == 0 {
			return true
		}
		for _, item := range val {
			if !isNodeConfigValueEmpty(item) {
				return false
			}
		}
		return true
	case map[string]interface{}:
		if len(val) == 0 {
			return true
		}
		for _, item := range val {
			if !isNodeConfigValueEmpty(item) {
				return false
			}
		}
		return true
	default:
		return false
	}
}

func resolveContainerNodePoolInitialNodeCount(r *Resource, config map[string]interface{}) error {
	// After create, `initialNodeCount` floats with the last value passed to the
	// `setSize` custom verb. For KCC, we will push users to use `spec.nodeCount`
	// instead, and treat initialNodeCount as GCP-managed.
	if err := removeFromConfigIfNotApplied(r, config, "initialNodeCount"); err != nil {
		return fmt.Errorf("error resolving initialNodeCount in config: %w", err)
	}
	return nil
}

// resolveContainerNodePoolNodeCount ensures that when autoscaling is enabled on a ContainerNodePool,
// the nodeCount field is unconditionally removed from the desired Terraform configuration on updates.
//
// Rationale & SSA Interaction:
// Historically, removeFromConfigIfNotApplied was called for nodeCount here. Under Client-Side Apply (CSA),
// if nodeCount was not explicitly set in the last-applied-configuration or was omitted during updates,
// removeFromConfigIfNotApplied removed nodeCount from the desired config. However, under Server-Side
// Apply (SSA), r.ManagedFields tracks field ownership. When a customer or test fixture initially sets
// nodeCount at creation (e.g. to set the initial node count before autoscaling takes effect),
// r.ManagedFields retains ownership of nodeCount across subsequent update reconciliations.
//
// If removeFromConfigIfNotApplied were used here, it would see that nodeCount is in r.ManagedFields and
// preserve nodeCount in the desired Terraform config. During update reconciliation, Terraform would then
// observe a diff between the desired nodeCount and the live active node count dynamically set by GKE
// autoscaler, and issue an unwanted mutating setSize API call (e.g., PUT .../nodePools/.../setSize),
// overriding GKE autoscaler and breaking autoscaling behavior.
//
// Why Unconditional Removal on Update:
// When autoscaling is enabled on a node pool, GKE's cluster autoscaler owns and dynamically manages the
// active node count between minNodeCount and maxNodeCount based on workload demand. Even if a user
// explicitly applied nodeCount in their KRM manifest, KCC must delegate runtime sizing to GKE autoscaler
// rather than continuously attempting to enforce an explicit node count. ResolveLegacyGCPManagedFields is
// invoked exclusively during update reconciliation (not on initial creation), so unconditionally removing
// nodeCount when autoscaling is enabled allows GKE autoscaling to function without interference.
//
// Backward Compatibility & Direct Controller Parity:
//   - On initial creation, nodeCount / initialNodeCount is respected by the provider to establish the initial
//     pool size.
//   - On updates with autoscaling disabled (config["autoscaling"] == nil), nodeCount is preserved so users
//     can manually resize the pool.
//   - On updates with autoscaling enabled, removing nodeCount ensures that existing workloads and autoscaled
//     node pools do not experience unexpected node resizing on controller reconciliation.
//   - This behavior matches the Direct controller (containernodepool_controller.go), which ignores nodeCount
//     during updates when autoscaling is enabled.
func resolveContainerNodePoolNodeCount(r *Resource, config map[string]interface{}) error {
	// The `spec.nodeCount` field should be assumed to be GCP-managed when autoscaling
	// is enabled. This is determined by the presence of the "autoscaling" field.
	if val := config["autoscaling"]; val == nil {
		// Autoscaling is not enabled; so no special behavior required.
		return nil
	}
	// Autoscaling is enabled. Treat spec.nodeCount as GCP-managed.
	unstructured.RemoveNestedField(config, "nodeCount")
	return nil
}

func resolveComputeBackendServiceBackend(r *Resource, config map[string]interface{}) error {
	// If the customer omits backend definitions in their backendservice,
	// assume backend field is owned by another process
	if err := removeFromConfigIfNotApplied(r, config, "backend"); err != nil {
		return fmt.Errorf("error resolving backend in config: %w", err)
	}
	return nil
}

func resolveBigtableInstanceNumNodes(r *Resource, config map[string]interface{}) error {
	// If numNodes is not in a cluster's last applied configuration
	// remove from config
	applied, found, err := getLastAppliedValue(r, "cluster")
	if err != nil {
		return fmt.Errorf("error determining last applied clusters: %w", err)
	}
	if !found {
		return nil
	}
	appliedClusters, ok := applied.([]interface{})
	if !ok {
		return fmt.Errorf("cannot decode last applied clusters")
	}
	for _, c := range appliedClusters {
		c, ok := c.(map[string]interface{})
		if !ok {
			return fmt.Errorf("cannot decode cluster")
		}
		clusterID, found, err := unstructured.NestedString(c, "clusterId")
		if err != nil {
			return fmt.Errorf("error determining clusterId: %w", err)
		} else if !found {
			return fmt.Errorf("cannot determine clusterId")
		}
		_, found, err = unstructured.NestedFloat64(c, "numNodes")
		if err != nil {
			return fmt.Errorf("error determining numNodes: %w", err)
		}
		if !found {
			// remove from output config
			if err = removeNumNodesFromBigtableCluster(config, clusterID); err != nil {
				return fmt.Errorf("error removing numNodes: %w", err)
			}
		}
	}
	return nil
}

// removeNumNodesFromBigtableCluster removes the numNodes field from the named
// cluster specification if it exists
func removeNumNodesFromBigtableCluster(config map[string]interface{}, cluster string) error {
	// Fetch clusters from config
	clusters, found, err := unstructured.NestedSlice(config, "cluster")
	if err != nil {
		return fmt.Errorf("error finding clusters in config: %w", err)
	}
	if !found {
		return nil
	}
	for _, c := range clusters {
		c, ok := c.(map[string]interface{})
		if !ok {
			return fmt.Errorf("cannot decode cluster")
		}
		id, found, _ := unstructured.NestedString(c, "clusterId")
		if !found {
			return fmt.Errorf("cannot determine cluster id")
		}
		if id == cluster {
			unstructured.RemoveNestedField(c, "numNodes")
		}
	}
	if err := unstructured.SetNestedSlice(config, clusters, "cluster"); err != nil {
		return fmt.Errorf("error setting cluster list: %w", err)
	}
	return nil
}

func getLastAppliedValue(r *Resource, path ...string) (val interface{}, found bool, err error) {
	// Note: Only values from kubectl's last applied configuration will be recognized. Values
	// set manually with server-side apply or edited via POST/PUT/PATCH directly will not be
	// recognized. kubectl's annotation is present on all `kubectl apply`-ed resources for
	// GKE versions 1.14-1.16.
	lastAppliedConfigRaw, ok := k8s.GetAnnotation(k8s.LastAppliedConfigurationAnnotation, r)
	if !ok {
		return nil, false, nil
	}
	lastAppliedConfig := make(map[string]interface{})
	if err := json.Unmarshal([]byte(lastAppliedConfigRaw), &lastAppliedConfig); err != nil {
		return nil, false, fmt.Errorf("error unmarshalling last applied configuration: %w", err)
	}
	specPath := append([]string{"spec"}, path...)
	return unstructured.NestedFieldCopy(lastAppliedConfig, specPath...)
}

// isPathManagedByK8s reports whether the given camelCase spec path is owned by
// a non-KCC Kubernetes field manager in managedFields (e.g. via Server-Side Apply).
func isPathManagedByK8s(managedFields *fieldpath.Set, path ...string) bool {
	if managedFields == nil || len(path) == 0 {
		return false
	}
	cur := managedFields
	for i, seg := range path {
		pe := fieldpath.PathElement{FieldName: &seg}
		if i == len(path)-1 {
			if cur.Members.Has(pe) {
				return true
			}
			_, found := cur.Children.Get(pe)
			return found
		}
		var found bool
		cur, found = cur.Children.Get(pe)
		if !found {
			return false
		}
	}
	return false
}

// removeFromConfigIfNotApplied removes the specified field from the config, unless it was
// applied explicitly by the customer.
func removeFromConfigIfNotApplied(r *Resource, config map[string]interface{}, path ...string) error {
	// Note that this does not perform any mappings. It is assumed the path and config are
	// in the KRM camelCase format.
	if isPathManagedByK8s(r.ManagedFields, path...) {
		return nil
	}
	_, found, err := getLastAppliedValue(r, path...)
	if err != nil {
		return fmt.Errorf("error finding last applied value for %s: %w", path, err)
	}
	if !found {
		// The value was not found in managedFields or the last applied configuration.
		// Delegate instead to GCP by removing the field from the config. The live state's
		// value will be substituted during the diff calculation.
		unstructured.RemoveNestedField(config, path...)
	}
	return nil
}

func resolveContainerNodePoolNodeConfig(r *Resource, config map[string]interface{}) error {
	if err := removeFromConfigIfNotApplied(r, config, "nodeConfig", "kubeletConfig"); err != nil {
		return fmt.Errorf("error resolving kubeletConfig: %w", err)
	}
	if err := removeFromConfigIfNotApplied(r, config, "nodeConfig", "linuxNodeConfig"); err != nil {
		return fmt.Errorf("error resolving linuxNodeConfig: %w", err)
	}
	if err := removeFromConfigIfNotApplied(r, config, "nodeConfig", "windowsNodeConfig"); err != nil {
		return fmt.Errorf("error resolving windowsNodeConfig: %w", err)
	}
	return nil
}
