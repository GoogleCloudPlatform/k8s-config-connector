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

package krmtotf_test

import (
	"encoding/json"
	"testing"

	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/k8s"
	. "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/krmtotf"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/test"
	testk8s "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/test/k8s"

	tfschema "github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/structured-merge-diff/v4/fieldpath"
)

var emptyObject = make(map[string]interface{})

func TestResolveGCPManagedFields(t *testing.T) {
	tests := []struct {
		name              string
		kind              string
		annotations       map[string]string
		tfResource        *tfschema.Resource
		liveState         *terraform.InstanceState
		lastAppliedConfig map[string]interface{}
		managedFields     *fieldpath.Set
		resourceExists    bool
		inputConfig       map[string]interface{}
		expectedConfig    map[string]interface{}
	}{
		{
			name: "ContainerCluster treats node version as GCP-managed when release channel set",
			kind: "ContainerCluster",
			lastAppliedConfig: map[string]interface{}{
				"spec": map[string]interface{}{
					"otherField": "otherValue",
					"releaseChannel": map[string]interface{}{
						"channel": "REGULAR",
					},
				},
			},
			resourceExists: true,
			inputConfig: map[string]interface{}{
				"otherField": "otherValue",
				"releaseChannel": map[string]interface{}{
					"channel": "REGULAR",
				},
				"nodeVersion": "1.14",
			},
			expectedConfig: map[string]interface{}{
				"otherField": "otherValue",
				"releaseChannel": map[string]interface{}{
					"channel": "REGULAR",
				},
			},
		},
		{
			name: "SQLInstance treats disk size as GCP-managed when disk autoresize set",
			kind: "SQLInstance",
			lastAppliedConfig: map[string]interface{}{
				"spec": map[string]interface{}{
					"otherField": "otherValue",
					"settings": map[string]interface{}{
						"diskAutoresize": true,
					},
				},
			},
			resourceExists: true,
			inputConfig: map[string]interface{}{
				"otherField": "otherValue",
				"settings": map[string]interface{}{
					"diskAutoresize": true,
					"diskSize":       50,
				},
			},
			expectedConfig: map[string]interface{}{
				"otherField": "otherValue",
				"settings": map[string]interface{}{
					"diskAutoresize": true,
				},
			},
		},
		{
			name: "ComputeBackendService treats backends as unmanaged when backends not set",
			kind: "ComputeBackendService",
			lastAppliedConfig: map[string]interface{}{
				"spec": map[string]interface{}{
					"otherField": "otherValue",
				},
			},
			resourceExists: true,
			inputConfig: map[string]interface{}{
				"otherField": "otherValue",
				"backend":    []interface{}{},
			},
			expectedConfig: map[string]interface{}{
				"otherField": "otherValue",
			},
		},
		{
			name: "ComputeBackendService manages user-supplied backends",
			kind: "ComputeBackendService",
			lastAppliedConfig: map[string]interface{}{
				"spec": map[string]interface{}{
					"otherField": "otherValue",
					"backend": []interface{}{
						"backend1",
					},
				},
			},
			resourceExists: true,
			inputConfig: map[string]interface{}{
				"otherField": "otherValue",
				"backend": []interface{}{
					"backend1",
				},
			},
			expectedConfig: map[string]interface{}{
				"otherField": "otherValue",
				"backend": []interface{}{
					"backend1",
				},
			},
		},
		{
			name: "user-applied value is explicit override of GCP",
			kind: "ContainerCluster",
			lastAppliedConfig: map[string]interface{}{
				"spec": map[string]interface{}{
					"otherField": "otherValue",
					"releaseChannel": map[string]interface{}{
						"channel": "REGULAR",
					},
					"nodeVersion": "1.14",
				},
			},
			resourceExists: true,
			inputConfig: map[string]interface{}{
				"otherField": "otherValue",
				"releaseChannel": map[string]interface{}{
					"channel": "REGULAR",
				},
				"nodeVersion": "1.14",
			},
			expectedConfig: map[string]interface{}{
				"otherField": "otherValue",
				"releaseChannel": map[string]interface{}{
					"channel": "REGULAR",
				},
				"nodeVersion": "1.14",
			},
		},
		{
			name:           "use explicit config when creating resource",
			kind:           "ContainerCluster",
			resourceExists: false,
			inputConfig: map[string]interface{}{
				"otherField": "otherValue",
				"releaseChannel": map[string]interface{}{
					"channel": "REGULAR",
				},
				"nodeVersion": "1.14",
			},
			expectedConfig: map[string]interface{}{
				"otherField": "otherValue",
				"releaseChannel": map[string]interface{}{
					"channel": "REGULAR",
				},
				"nodeVersion": "1.14",
			},
		},
		{
			name: "ContainerNodePool treats version field as GCP-managed when autoUpgrade set",
			kind: "ContainerNodePool",
			lastAppliedConfig: map[string]interface{}{
				"spec": map[string]interface{}{
					"otherField": "otherValue",
					"management": map[string]interface{}{
						"autoUpgrade": true,
					},
				},
			},
			resourceExists: true,
			inputConfig: map[string]interface{}{
				"otherField": "otherValue",
				"management": map[string]interface{}{
					"autoUpgrade": true,
				},
				"version": "1.18.0-gke.0",
			},
			expectedConfig: map[string]interface{}{
				"otherField": "otherValue",
				"management": map[string]interface{}{
					"autoUpgrade": true,
				},
			},
		},
		{
			name: "ContainerNodePool uses spec value when autoUpgrade turned off",
			kind: "ContainerNodePool",
			lastAppliedConfig: map[string]interface{}{
				"spec": map[string]interface{}{
					"otherField": "otherValue",
					"management": map[string]interface{}{
						"autoUpgrade": false,
					},
				},
			},
			resourceExists: true,
			inputConfig: map[string]interface{}{
				"otherField": "otherValue",
				"management": map[string]interface{}{
					"autoUpgrade": false,
				},
				"version": "1.18.0-gke.0",
			},
			expectedConfig: map[string]interface{}{
				"otherField": "otherValue",
				"management": map[string]interface{}{
					"autoUpgrade": false,
				},
				"version": "1.18.0-gke.0",
			},
		},

		{
			name: "ContainerNodePool removes nodeConfig.kubeletConfig when not explicitly applied",
			kind: "ContainerNodePool",
			lastAppliedConfig: map[string]interface{}{
				"spec": map[string]interface{}{
					"nodeConfig": map[string]interface{}{
						"machineType": "e2-medium",
					},
				},
			},
			resourceExists: true,
			inputConfig: map[string]interface{}{
				"nodeConfig": map[string]interface{}{
					"machineType": "e2-medium",
					"kubeletConfig": map[string]interface{}{
						"cpuManagerPolicy": "none",
					},
				},
			},
			expectedConfig: map[string]interface{}{
				"nodeConfig": map[string]interface{}{
					"machineType": "e2-medium",
				},
			},
		},
		{
			name: "ContainerNodePool preserves nodeConfig.kubeletConfig when explicitly applied",
			kind: "ContainerNodePool",
			lastAppliedConfig: map[string]interface{}{
				"spec": map[string]interface{}{
					"nodeConfig": map[string]interface{}{
						"machineType": "e2-medium",
						"kubeletConfig": map[string]interface{}{
							"cpuManagerPolicy": "none",
						},
					},
				},
			},
			resourceExists: true,
			inputConfig: map[string]interface{}{
				"nodeConfig": map[string]interface{}{
					"machineType": "e2-medium",
					"kubeletConfig": map[string]interface{}{
						"cpuManagerPolicy": "none",
					},
				},
			},
			expectedConfig: map[string]interface{}{
				"nodeConfig": map[string]interface{}{
					"machineType": "e2-medium",
					"kubeletConfig": map[string]interface{}{
						"cpuManagerPolicy": "none",
					},
				},
			},
		},
		{
			name: "ContainerNodePool preserves nodeConfig.kubeletConfig with list when explicitly applied via SSA",
			kind: "ContainerNodePool",
			managedFields: testk8s.MapToFieldPathSet(t, map[string]interface{}{
				"f:nodeConfig": map[string]interface{}{
					"f:machineType": emptyObject,
					"f:kubeletConfig": map[string]interface{}{
						"f:cpuManagerPolicy":     emptyObject,
						"f:allowedUnsafeSysctls": emptyObject,
					},
				},
			}),
			resourceExists: true,
			inputConfig: map[string]interface{}{
				"nodeConfig": map[string]interface{}{
					"machineType": "e2-medium",
					"kubeletConfig": map[string]interface{}{
						"cpuManagerPolicy": "none",
						"allowedUnsafeSysctls": []interface{}{
							"kernel.msg*",
							"kernel.sem",
							"net.core.somaxconn",
						},
					},
				},
			},
			expectedConfig: map[string]interface{}{
				"nodeConfig": map[string]interface{}{
					"machineType": "e2-medium",
					"kubeletConfig": map[string]interface{}{
						"cpuManagerPolicy": "none",
						"allowedUnsafeSysctls": []interface{}{
							"kernel.msg*",
							"kernel.sem",
							"net.core.somaxconn",
						},
					},
				},
			},
		},
		{
			name: "ContainerNodePool removes nodeConfig.kubeletConfig when not applied in SSA",
			kind: "ContainerNodePool",
			managedFields: testk8s.MapToFieldPathSet(t, map[string]interface{}{
				"f:nodeConfig": map[string]interface{}{
					"f:machineType": emptyObject,
				},
			}),
			resourceExists: true,
			inputConfig: map[string]interface{}{
				"nodeConfig": map[string]interface{}{
					"machineType": "e2-medium",
					"kubeletConfig": map[string]interface{}{
						"cpuManagerPolicy": "none",
					},
				},
			},
			expectedConfig: map[string]interface{}{
				"nodeConfig": map[string]interface{}{
					"machineType": "e2-medium",
				},
			},
		},
		{
			name: "ContainerNodePool treats nodeCount as GCP-managed if autoscaling set even under SSA",
			kind: "ContainerNodePool",
			managedFields: testk8s.MapToFieldPathSet(t, map[string]interface{}{
				"f:autoscaling": map[string]interface{}{
					"f:minNodeCount": emptyObject,
					"f:maxNodeCount": emptyObject,
				},
				"f:nodeCount": emptyObject,
			}),
			resourceExists: true,
			inputConfig: map[string]interface{}{
				"autoscaling": map[string]interface{}{
					"minNodeCount": 1,
					"maxNodeCount": 3,
				},
				"nodeCount": 2,
			},
			expectedConfig: map[string]interface{}{
				"autoscaling": map[string]interface{}{
					"minNodeCount": 1,
					"maxNodeCount": 3,
				},
			},
		},

		{
			name: "ContainerNodePool uses user-supplied version when explicitly applied",
			kind: "ContainerNodePool",
			lastAppliedConfig: map[string]interface{}{
				"spec": map[string]interface{}{
					"otherField": "otherValue",
					"management": map[string]interface{}{
						"autoUpgrade": true,
					},
					"version": "1.18.0-gke.0",
				},
			},
			resourceExists: true,
			inputConfig: map[string]interface{}{
				"otherField": "otherValue",
				"management": map[string]interface{}{
					"autoUpgrade": true,
				},
				"version": "1.18.0-gke.0",
			},
			expectedConfig: map[string]interface{}{
				"otherField": "otherValue",
				"management": map[string]interface{}{
					"autoUpgrade": true,
				},
				"version": "1.18.0-gke.0",
			},
		},
		{
			name: "ContainerNodePool treats initialNodeCount as GCP-managed",
			kind: "ContainerNodePool",
			lastAppliedConfig: map[string]interface{}{
				"spec": map[string]interface{}{
					"otherField": "otherValue",
				},
			},
			resourceExists: true,
			inputConfig: map[string]interface{}{
				"otherField":       "otherValue",
				"initialNodeCount": 1,
			},
			expectedConfig: map[string]interface{}{
				"otherField": "otherValue",
			},
		},
		{
			name: "ContainerNodePool treats nodeCount as GCP-managed if autoscaling set",
			kind: "ContainerNodePool",
			lastAppliedConfig: map[string]interface{}{
				"spec": map[string]interface{}{
					"otherField": "otherValue",
					"autoscaling": map[string]interface{}{
						"minNodeCount": 1,
						"maxNodeCount": 3,
					},
				},
			},
			resourceExists: true,
			inputConfig: map[string]interface{}{
				"otherField": "otherValue",
				"autoscaling": map[string]interface{}{
					"minNodeCount": 1,
					"maxNodeCount": 3,
				},
				"nodeCount": 1,
			},
			expectedConfig: map[string]interface{}{
				"otherField": "otherValue",
				"autoscaling": map[string]interface{}{
					"minNodeCount": 1,
					"maxNodeCount": 3,
				},
			},
		},
		{
			name: "ContainerNodePool uses explicit nodeCount when autoscaling disabled",
			kind: "ContainerNodePool",
			lastAppliedConfig: map[string]interface{}{
				"spec": map[string]interface{}{
					"otherField": "otherValue",
				},
			},
			resourceExists: true,
			inputConfig: map[string]interface{}{
				"otherField": "otherValue",
				"nodeCount":  1,
			},
			expectedConfig: map[string]interface{}{
				"otherField": "otherValue",
				"nodeCount":  1,
			},
		},
		{
			name: "ContainerNodePool uses explicit nodeCount when autoscaling set explicitly to nil",
			kind: "ContainerNodePool",
			lastAppliedConfig: map[string]interface{}{
				"spec": map[string]interface{}{
					"otherField":  "otherValue",
					"autoscaling": nil,
				},
			},
			resourceExists: true,
			inputConfig: map[string]interface{}{
				"otherField":  "otherValue",
				"autoscaling": nil,
				"nodeCount":   1,
			},
			expectedConfig: map[string]interface{}{
				"otherField":  "otherValue",
				"autoscaling": nil,
				"nodeCount":   1,
			},
		},
		{
			name: "BigtableInstance removes numNodes when not set",
			kind: "BigtableInstance",
			lastAppliedConfig: map[string]interface{}{
				"spec": map[string]interface{}{
					"otherField": "otherValue",
					"cluster": []interface{}{
						map[string]interface{}{
							"clusterId": "test1",
							"zone":      "us-central1-a",
						},
						map[string]interface{}{
							"clusterId": "test2",
							"zone":      "us-west1-a",
						},
					},
				},
			},
			resourceExists: true,
			inputConfig: map[string]interface{}{
				"otherField": "otherValue",
				"cluster": []interface{}{
					map[string]interface{}{
						"clusterId": "test1",
						"zone":      "us-central1-a",
						"numNodes":  float64(1),
					},
					map[string]interface{}{
						"clusterId": "test2",
						"zone":      "us-west1-a",
						"numNodes":  float64(1),
					},
				},
			},
			expectedConfig: map[string]interface{}{
				"otherField": "otherValue",
				"cluster": []interface{}{
					map[string]interface{}{
						"clusterId": "test1",
						"zone":      "us-central1-a",
					},
					map[string]interface{}{
						"clusterId": "test2",
						"zone":      "us-west1-a",
					},
				},
			},
		},
		{
			name: "BigtableInstance respects numNodes when specified",
			kind: "BigtableInstance",
			lastAppliedConfig: map[string]interface{}{
				"spec": map[string]interface{}{
					"otherField": "otherValue",
					"cluster": []interface{}{
						map[string]interface{}{
							"clusterId": "test1",
							"zone":      "us-central1-a",
							"numNodes":  float64(2),
						},
						map[string]interface{}{
							"clusterId": "test2",
							"zone":      "us-west1-a",
							"numNodes":  float64(3),
						},
					},
				},
			},
			resourceExists: true,
			inputConfig: map[string]interface{}{
				"otherField": "otherValue",
				"cluster": []interface{}{
					map[string]interface{}{
						"clusterId": "test1",
						"zone":      "us-central1-a",
						"numNodes":  float64(2),
					},
					map[string]interface{}{
						"clusterId": "test2",
						"zone":      "us-west1-a",
						"numNodes":  float64(3),
					},
				},
			},
			expectedConfig: map[string]interface{}{
				"otherField": "otherValue",
				"cluster": []interface{}{
					map[string]interface{}{
						"clusterId": "test1",
						"zone":      "us-central1-a",
						"numNodes":  float64(2),
					},
					map[string]interface{}{
						"clusterId": "test2",
						"zone":      "us-west1-a",
						"numNodes":  float64(3),
					},
				},
			},
		},
		{
			name: "BigtableInstance handles mixed set and unset numNodes",
			kind: "BigtableInstance",
			lastAppliedConfig: map[string]interface{}{
				"spec": map[string]interface{}{
					"otherField": "otherValue",
					"cluster": []interface{}{
						map[string]interface{}{
							"clusterId": "test1",
							"zone":      "us-central1-a",
							"numNodes":  float64(2),
						},
						map[string]interface{}{
							"clusterId": "test2",
							"zone":      "us-west1-a",
						},
					},
				},
			},
			resourceExists: true,
			inputConfig: map[string]interface{}{
				"otherField": "otherValue",
				"cluster": []interface{}{
					map[string]interface{}{
						"clusterId": "test1",
						"zone":      "us-central1-a",
						"numNodes":  float64(2),
					},
					map[string]interface{}{
						"clusterId": "test2",
						"zone":      "us-west1-a",
						"numNodes":  float64(3),
					},
				},
			},
			expectedConfig: map[string]interface{}{
				"otherField": "otherValue",
				"cluster": []interface{}{
					map[string]interface{}{
						"clusterId": "test1",
						"zone":      "us-central1-a",
						"numNodes":  float64(2),
					},
					map[string]interface{}{
						"clusterId": "test2",
						"zone":      "us-west1-a",
					},
				},
			},
		},
		{
			name: "BigtableInstance removes an existing numNodes, if the value is removed",
			kind: "BigtableInstance",
			lastAppliedConfig: map[string]interface{}{
				"spec": map[string]interface{}{
					"otherField": "otherValue",
					"cluster": []interface{}{
						map[string]interface{}{
							"clusterId": "test1",
							"zone":      "us-central1-a",
							"numNodes":  float64(2),
						},
					},
				},
			},
			resourceExists: true,
			inputConfig: map[string]interface{}{
				"otherField": "otherValue",
				"cluster": []interface{}{
					map[string]interface{}{
						"clusterId": "test1",
						"zone":      "us-central1-a",
					},
				},
			},
			expectedConfig: map[string]interface{}{
				"otherField": "otherValue",
				"cluster": []interface{}{
					map[string]interface{}{
						"clusterId": "test1",
						"zone":      "us-central1-a",
					},
				},
			},
		},
		{
			name: "ContainerCluster removes nodeConfig when remove-default-node-pool is true and liveState contains empty node_config map",
			kind: "ContainerCluster",
			annotations: map[string]string{
				"cnrm.cloud.google.com/remove-default-node-pool": "true",
			},
			tfResource: &tfschema.Resource{
				Schema: map[string]*tfschema.Schema{
					"node_config": {
						Type:     tfschema.TypeList,
						MaxItems: 1,
						Optional: true,
						Elem: &tfschema.Resource{
							Schema: map[string]*tfschema.Schema{
								"machine_type": {
									Type:     tfschema.TypeString,
									Optional: true,
								},
								"disk_size_gb": {
									Type:     tfschema.TypeInt,
									Optional: true,
								},
								"advanced_machine_features": {
									Type:     tfschema.TypeList,
									MaxItems: 1,
									Optional: true,
									Elem: &tfschema.Resource{
										Schema: map[string]*tfschema.Schema{
											"threads_per_core": {
												Type:     tfschema.TypeInt,
												Optional: true,
											},
											"enable_nested_virtualization": {
												Type:     tfschema.TypeBool,
												Optional: true,
											},
										},
									},
								},
							},
						},
					},
				},
			},
			liveState: &terraform.InstanceState{
				ID: "foo",
				Attributes: map[string]string{
					"node_config.#":                                                          "1",
					"node_config.0.machine_type":                                             "",
					"node_config.0.disk_size_gb":                                             "0",
					"node_config.0.advanced_machine_features.#":                              "1",
					"node_config.0.advanced_machine_features.0.threads_per_core":             "0",
					"node_config.0.advanced_machine_features.0.enable_nested_virtualization": "false",
				},
			},
			resourceExists: true,
			lastAppliedConfig: map[string]interface{}{
				"spec": map[string]interface{}{
					"location": "us-central1-a",
				},
			},
			inputConfig: map[string]interface{}{
				"location": "us-central1-a",
				"nodeConfig": map[string]interface{}{
					"machineType": "e2-medium",
				},
			},
			expectedConfig: map[string]interface{}{
				"location": "us-central1-a",
			},
		},
		{
			name: "ContainerCluster preserves nodeConfig when remove-default-node-pool is true and liveState contains populated node_config",
			kind: "ContainerCluster",
			annotations: map[string]string{
				"cnrm.cloud.google.com/remove-default-node-pool": "true",
			},
			tfResource: &tfschema.Resource{
				Schema: map[string]*tfschema.Schema{
					"node_config": {
						Type:     tfschema.TypeList,
						MaxItems: 1,
						Optional: true,
						Elem: &tfschema.Resource{
							Schema: map[string]*tfschema.Schema{
								"machine_type": {
									Type:     tfschema.TypeString,
									Optional: true,
								},
								"disk_size_gb": {
									Type:     tfschema.TypeInt,
									Optional: true,
								},
							},
						},
					},
				},
			},
			liveState: &terraform.InstanceState{
				ID: "foo",
				Attributes: map[string]string{
					"node_config.#":              "1",
					"node_config.0.machine_type": "e2-medium",
					"node_config.0.disk_size_gb": "100",
				},
			},
			resourceExists: true,
			lastAppliedConfig: map[string]interface{}{
				"spec": map[string]interface{}{
					"location": "us-central1-a",
				},
			},
			inputConfig: map[string]interface{}{
				"location": "us-central1-a",
				"nodeConfig": map[string]interface{}{
					"machineType": "e2-medium",
				},
			},
			expectedConfig: map[string]interface{}{
				"location": "us-central1-a",
				"nodeConfig": map[string]interface{}{
					"machineType": "e2-medium",
				},
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := resourceSkeleton()
			if tc.tfResource != nil {
				r.TFResource = tc.tfResource
			}
			r.SetGroupVersionKind(schema.GroupVersionKind{Kind: tc.kind})
			if tc.managedFields != nil {
				r.ManagedFields = tc.managedFields
			}
			annotations := make(map[string]string)
			if tc.lastAppliedConfig != nil {
				lastAppliedConfigJSON, err := json.Marshal(tc.lastAppliedConfig)
				if err != nil {
					t.Fatalf("error marshaling last applied config: %v", err)
				}
				annotations[k8s.LastAppliedConfigurationAnnotation] = string(lastAppliedConfigJSON)
			}
			for k, v := range tc.annotations {
				annotations[k] = v
			}
			r.SetAnnotations(annotations)
			var liveState *terraform.InstanceState
			if tc.liveState != nil {
				liveState = tc.liveState
			} else if tc.resourceExists {
				// The content of the instance state does not matter here,
				// as the diff function later handles the merge. We just
				// need to supply *something* to mark this resource
				// as already existing.
				liveState = &terraform.InstanceState{
					ID: "foo",
				}
			}
			config := tc.inputConfig
			if err := ResolveLegacyGCPManagedFields(r, liveState, config); err != nil {
				t.Fatalf("error resolving GCP-managed fields: %v", err)
			}
			if !test.Equals(t, tc.expectedConfig, config) {
				t.Fatalf("expected config: %+v, actual: %+v", tc.expectedConfig, config)
			}
		})
	}
}

func TestTopLevelObjectFieldExistsInStateMap(t *testing.T) {
	tests := []struct {
		name        string
		state       map[string]interface{}
		field       string
		expected    bool
		expectError bool
	}{
		{
			name:     "field not in state",
			state:    map[string]interface{}{},
			field:    "foo",
			expected: false,
		},
		{
			name: "field not a slice",
			state: map[string]interface{}{
				"foo": "bar",
			},
			field:       "foo",
			expectError: true,
		},
		{
			name: "empty slice",
			state: map[string]interface{}{
				"foo": []interface{}{},
			},
			field:    "foo",
			expected: false,
		},
		{
			name: "slice with nil element",
			state: map[string]interface{}{
				"foo": []interface{}{nil},
			},
			field:    "foo",
			expected: false,
		},
		{
			name: "slice with false value preserves existence",
			state: map[string]interface{}{
				"foo": []interface{}{
					map[string]interface{}{
						"enabled": false,
					},
				},
			},
			field:    "foo",
			expected: true,
		},
		{
			name: "slice with zero int value preserves existence",
			state: map[string]interface{}{
				"foo": []interface{}{
					map[string]interface{}{
						"count": 0,
					},
				},
			},
			field:    "foo",
			expected: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := TopLevelObjectFieldExistsInStateMap(tc.state, tc.field)
			if tc.expectError {
				if err == nil {
					t.Fatalf("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tc.expected {
				t.Fatalf("expected %v, got %v", tc.expected, got)
			}
		})
	}
}

func TestIsContainerClusterNodeConfigEmpty(t *testing.T) {
	tests := []struct {
		name     string
		input    interface{}
		expected bool
	}{
		{
			name:     "nil input",
			input:    nil,
			expected: true,
		},
		{
			name:     "empty slice",
			input:    []interface{}{},
			expected: true,
		},
		{
			name: "slice with nil element",
			input: []interface{}{
				nil,
			},
			expected: true,
		},
		{
			name: "slice with empty map",
			input: []interface{}{
				map[string]interface{}{},
			},
			expected: true,
		},
		{
			name: "slice with empty/zero node_config and advanced_machine_features",
			input: []interface{}{
				map[string]interface{}{
					"machine_type": "",
					"disk_size_gb": 0,
					"advanced_machine_features": []interface{}{
						map[string]interface{}{
							"threads_per_core":             0,
							"enable_nested_virtualization": false,
						},
					},
				},
			},
			expected: true,
		},
		{
			name: "slice with populated machine_type",
			input: []interface{}{
				map[string]interface{}{
					"machine_type": "e2-medium",
				},
			},
			expected: false,
		},
		{
			name: "slice with non-zero disk_size_gb",
			input: []interface{}{
				map[string]interface{}{
					"disk_size_gb": 100,
				},
			},
			expected: false,
		},
		{
			name: "slice with populated advanced_machine_features",
			input: []interface{}{
				map[string]interface{}{
					"advanced_machine_features": []interface{}{
						map[string]interface{}{
							"enable_nested_virtualization": true,
						},
					},
				},
			},
			expected: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := IsContainerClusterNodeConfigEmpty(tc.input)
			if got != tc.expected {
				t.Fatalf("expected %v, got %v", tc.expected, got)
			}
		})
	}
}
