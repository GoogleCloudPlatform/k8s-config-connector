// Copyright 2026 Google LLC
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

package classifier

import (
	"reflect"
	"testing"

	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/test/httplogreport/fixture"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/test/httplogreport/logparser"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

func TestClassifyByInference(t *testing.T) {
	createObj := &unstructured.Unstructured{
		Object: map[string]any{
			"apiVersion": "example.cnrm.cloud.google.com/v1alpha1",
			"kind":       "ExampleCluster",
			"metadata":   map[string]any{"name": "cluster-1"},
			"spec": map[string]any{
				"description":     "initial",
				"secondaryConfig": "enabled-on-create",
			},
		},
	}
	updateObj := &unstructured.Unstructured{
		Object: map[string]any{
			"apiVersion": "example.cnrm.cloud.google.com/v1alpha1",
			"kind":       "ExampleCluster",
			"metadata":   map[string]any{"name": "cluster-1"},
			"spec": map[string]any{
				"description":     "updated-in-update-phase",
				"secondaryConfig": "enabled-on-create",
			},
		},
	}

	newGKENodePoolFixture := func(poolName, poolResID string, clusterRef map[string]any, deps ...*fixture.KRMResource) *fixture.Data {
		spec := map[string]any{
			"clusterRef": clusterRef,
		}
		if poolResID != "" {
			spec["resourceID"] = poolResID
		}
		return &fixture.Data{
			PrimaryCreate: &fixture.KRMResource{
				Kind:       "ContainerNodePool",
				Group:      "container.cnrm.cloud.google.com",
				Name:       poolName,
				ResourceID: poolResID,
				Obj: &unstructured.Unstructured{
					Object: map[string]any{
						"apiVersion": "container.cnrm.cloud.google.com/v1beta1",
						"kind":       "ContainerNodePool",
						"metadata":   map[string]any{"name": poolName},
						"spec":       spec,
					},
				},
			},
			Dependencies: deps,
		}
	}

	newGKEClusterDep := func(name string, resourceID string, externalRef string) *fixture.KRMResource {
		return &fixture.KRMResource{
			Kind:        "ContainerCluster",
			Group:       "container.cnrm.cloud.google.com",
			Name:        name,
			ResourceID:  resourceID,
			ExternalRef: externalRef,
		}
	}

	tests := []struct {
		name       string
		fix        *fixture.Data
		rawLog     string
		wantPhases []string
		wantRoles  []string
		wantKinds  []string
	}{
		{
			name: "composite create and update phase inference",
			fix: &fixture.Data{
				PrimaryCreate: &fixture.KRMResource{
					Kind:  "ExampleCluster",
					Group: "example.cnrm.cloud.google.com",
					Name:  "cluster-1",
					Obj:   createObj,
				},
				PrimaryUpdate: &fixture.KRMResource{
					Kind:  "ExampleCluster",
					Group: "example.cnrm.cloud.google.com",
					Name:  "cluster-1",
					Obj:   updateObj,
				},
			},
			rawLog: `POST https://example.googleapis.com/v1/projects/p/locations/l/clusters?clusterId=cluster-1
Content-Type: application/json

{"description": "initial"}

200 OK

{"description": "initial"}

---

PATCH https://example.googleapis.com/v1/projects/p/locations/l/clusters/cluster-1?updateMask=secondaryConfig
Content-Type: application/json

{"secondaryConfig": "enabled-on-create"}

200 OK

{"description": "initial", "secondaryConfig": "enabled-on-create"}

---

GET https://example.googleapis.com/v1/projects/p/locations/l/clusters/cluster-1

200 OK

{"description": "initial", "secondaryConfig": "enabled-on-create"}

---

PATCH https://example.googleapis.com/v1/projects/p/locations/l/clusters/cluster-1?updateMask=description
Content-Type: application/json

{"description": "updated-in-update-phase"}

200 OK

{"description": "updated-in-update-phase", "secondaryConfig": "enabled-on-create"}

---

DELETE https://example.googleapis.com/v1/projects/p/locations/l/clusters/cluster-1

200 OK

{}
`,
			wantPhases: []string{
				logparser.PhaseCreate,
				logparser.PhaseCreate,
				logparser.PhaseCreate,
				logparser.PhaseUpdate,
				logparser.PhaseDelete,
			},
			wantRoles: []string{
				RolePrimary,
				RolePrimary,
				RolePrimary,
				RolePrimary,
				RolePrimary,
			},
			wantKinds: []string{
				"ExampleCluster",
				"ExampleCluster",
				"ExampleCluster",
				"ExampleCluster",
				"ExampleCluster",
			},
		},
		{
			name: "legacy unmarked dependency collection and placeholder inference",
			fix: &fixture.Data{
				PrimaryCreate: &fixture.KRMResource{
					Kind:  "ExampleCluster",
					Group: "example.cnrm.cloud.google.com",
					Name:  "cluster-1",
					Obj:   createObj,
				},
				Dependencies: []*fixture.KRMResource{
					{
						Kind:  "ComputeNetwork",
						Group: "compute.cnrm.cloud.google.com",
						Name:  "net-dep",
					},
				},
			},
			rawLog: `POST https://compute.googleapis.com/compute/v1/projects/p/global/networks
Content-Type: application/json

{"name": "${networkID}"}

200 OK

{}

---

POST https://example.googleapis.com/v1/projects/p/locations/l/clusters?clusterId=cluster-1
Content-Type: application/json

{"description": "initial"}

200 OK

{}

---

DELETE https://example.googleapis.com/v1/projects/p/locations/l/clusters/cluster-1

200 OK

{}
`,
			wantPhases: []string{
				logparser.PhaseCreate,
				logparser.PhaseCreate,
				logparser.PhaseDelete,
			},
			wantRoles: []string{
				RoleDependency,
				RolePrimary,
				RolePrimary,
			},
			wantKinds: []string{
				"ComputeNetwork",
				"ExampleCluster",
				"ExampleCluster",
			},
		},
		{
			name: "hierarchical parent dependency does not swallow child primary resource",
			fix: &fixture.Data{
				PrimaryCreate: &fixture.KRMResource{
					Kind:  "DataplexGlossaryTerm",
					Group: "dataplex.cnrm.cloud.google.com",
					Name:  "dpgt-1",
				},
				Dependencies: []*fixture.KRMResource{
					{
						Kind:  "DataplexGlossary",
						Group: "dataplex.cnrm.cloud.google.com",
						Name:  "dpg-1",
					},
				},
			},
			rawLog: `POST https://dataplex.googleapis.com/v1/projects/p/locations/l/glossaries?glossaryId=dpg-1
Content-Type: application/json

{"displayName": "glossary"}

200 OK

{}

---

POST https://dataplex.googleapis.com/v1/projects/p/locations/l/glossaries/dpg-1/terms?termId=dpgt-1
Content-Type: application/json

{"displayName": "term"}

200 OK

{}

---

DELETE https://dataplex.googleapis.com/v1/projects/p/locations/l/glossaries/dpg-1/terms/dpgt-1

200 OK

{}
`,
			wantPhases: []string{
				logparser.PhaseCreate,
				logparser.PhaseCreate,
				logparser.PhaseDelete,
			},
			wantRoles: []string{
				RoleDependency,
				RolePrimary,
				RolePrimary,
			},
			wantKinds: []string{
				"DataplexGlossary",
				"DataplexGlossaryTerm",
				"DataplexGlossaryTerm",
			},
		},
		{
			name: "ComputeNetworkPeering /addPeering and /removePeering stay primary while network stays dependency",
			fix: &fixture.Data{
				PrimaryCreate: &fixture.KRMResource{
					Kind:  "ComputeNetworkPeering",
					Group: "compute.cnrm.cloud.google.com",
					Name:  "peering-1",
				},
				Dependencies: []*fixture.KRMResource{
					{
						Kind:  "ComputeNetwork",
						Group: "compute.cnrm.cloud.google.com",
						Name:  "net-1",
					},
				},
			},
			rawLog: `POST https://compute.googleapis.com/compute/v1/projects/p/global/networks?alt=json
Content-Type: application/json

{"name": "net-1"}

200 OK

{}

---

POST https://compute.googleapis.com/compute/v1/projects/p/global/networks/net-1/addPeering?alt=json
Content-Type: application/json

{"networkPeering": {"name": "peering-1"}}

200 OK

{}

---

POST https://compute.googleapis.com/compute/v1/projects/p/global/networks/net-1/removePeering?alt=json
Content-Type: application/json

{"name": "peering-1"}

200 OK

{}

---

DELETE https://compute.googleapis.com/compute/v1/projects/p/global/networks/net-1?alt=json

200 OK

{}
`,
			wantPhases: []string{
				logparser.PhaseCreate,
				logparser.PhaseCreate,
				logparser.PhaseDelete,
				logparser.PhaseDelete,
			},
			wantRoles: []string{
				RoleDependency,
				RolePrimary,
				RolePrimary,
				RoleDependency,
			},
			wantKinds: []string{
				"ComputeNetwork",
				"ComputeNetworkPeering",
				"ComputeNetworkPeering",
				"ComputeNetwork",
			},
		},
		{
			name: "ServiceNetworkingConnection /removePeering stays primary",
			fix: &fixture.Data{
				PrimaryCreate: &fixture.KRMResource{
					Kind:  "ServiceNetworkingConnection",
					Group: "servicenetworking.cnrm.cloud.google.com",
					Name:  "conn-1",
				},
				Dependencies: []*fixture.KRMResource{
					{
						Kind:  "ComputeNetwork",
						Group: "compute.cnrm.cloud.google.com",
						Name:  "net-1",
					},
				},
			},
			rawLog: `POST https://compute.googleapis.com/compute/v1/projects/p/global/networks?alt=json
Content-Type: application/json

{"name": "net-1"}

200 OK

{}

---

PATCH https://servicenetworking.googleapis.com/v1/services/servicenetworking.googleapis.com/connections/-?force=true
Content-Type: application/json

{"network": "projects/p/global/networks/net-1"}

200 OK

{}

---

POST https://compute.googleapis.com/compute/v1/projects/p/global/networks/net-1/removePeering?alt=json
Content-Type: application/json

{"name": "servicenetworking-googleapis-com"}

200 OK

{}
`,
			wantPhases: []string{
				logparser.PhaseCreate,
				logparser.PhaseCreate,
				logparser.PhaseDelete,
			},
			wantRoles: []string{
				RoleDependency,
				RolePrimary,
				RolePrimary,
			},
			wantKinds: []string{
				"ComputeNetwork",
				"ServiceNetworkingConnection",
				"ServiceNetworkingConnection",
			},
		},
		{
			name: "parent :verb matches camelCase childTerm without substring collisions",
			fix: &fixture.Data{
				PrimaryCreate: &fixture.KRMResource{
					Kind:  "ComputeRouterNat",
					Group: "compute.cnrm.cloud.google.com",
					Name:  "nat-1",
				},
				Dependencies: []*fixture.KRMResource{
					{
						Kind:  "ComputeRouter",
						Group: "compute.cnrm.cloud.google.com",
						Name:  "router-1",
					},
				},
			},
			rawLog: `POST https://compute.googleapis.com/v1/projects/p/regions/us-central1/routers/router-1:terminate
Content-Type: application/json

{}

200 OK

{}

---

POST https://compute.googleapis.com/v1/projects/p/regions/us-central1/routers/router-1/routerNats
Content-Type: application/json

{"name": "nat-1"}

200 OK

{}
`,
			wantPhases: []string{
				logparser.PhaseCreate,
				logparser.PhaseCreate,
			},
			wantRoles: []string{
				RoleDependency,
				RolePrimary,
			},
			wantKinds: []string{
				"ComputeRouter",
				"ComputeRouterNat",
			},
		},
		{
			name: "parent /verb with acronym transition matches camelCase childTerm",
			fix: &fixture.Data{
				PrimaryCreate: &fixture.KRMResource{
					Kind:  "ComputeNetworkPeering",
					Group: "compute.cnrm.cloud.google.com",
					Name:  "peering-1",
				},
				Dependencies: []*fixture.KRMResource{
					{
						Kind:  "ComputeNetwork",
						Group: "compute.cnrm.cloud.google.com",
						Name:  "net-1",
					},
				},
			},
			rawLog: `POST https://compute.googleapis.com/compute/v1/projects/p/global/networks/net-1/addVPCPeering?alt=json
Content-Type: application/json

{"networkPeering": {"name": "peering-1"}}

200 OK

{}
`,
			wantPhases: []string{
				logparser.PhaseCreate,
			},
			wantRoles: []string{
				RolePrimary,
			},
			wantKinds: []string{
				"ComputeNetworkPeering",
			},
		},
		{
			name: "dependency collection mutation referencing primary token stays dependency",
			fix: &fixture.Data{
				PrimaryCreate: &fixture.KRMResource{
					Kind:  "BigQueryModel",
					Group: "bigquery.cnrm.cloud.google.com",
					Name:  "model-1",
				},
				Dependencies: []*fixture.KRMResource{
					{
						Kind:  "BigQueryJob",
						Group: "bigquery.cnrm.cloud.google.com",
						Name:  "job-1",
					},
				},
			},
			rawLog: `POST https://bigquery.googleapis.com/bigquery/v2/projects/p/jobs?alt=json
Content-Type: application/json

{"configuration": {"query": {"query": "CREATE MODEL ` + "`ds.model-1`" + `"}}, "jobReference": {"jobId": "job-1"}}

200 OK

{"jobReference": {"jobId": "job-1"}}
`,
			wantPhases: []string{
				logparser.PhaseCreate,
			},
			wantRoles: []string{
				RoleDependency,
			},
			wantKinds: []string{
				"BigQueryJob",
			},
		},
		{
			name: "parent custom method with colon action creating child resource stays primary",
			fix: &fixture.Data{
				PrimaryCreate: &fixture.KRMResource{
					Kind:  "MemorystoreTokenAuthUser",
					Group: "memorystore.cnrm.cloud.google.com",
					Name:  "user-1",
				},
				Dependencies: []*fixture.KRMResource{
					{
						Kind:  "MemorystoreInstance",
						Group: "memorystore.cnrm.cloud.google.com",
						Name:  "instance-1",
					},
				},
			},
			rawLog: `POST https://memorystore.googleapis.com/v1/projects/p/locations/l/instances/instance-1:addTokenAuthUser
Content-Type: application/json

{"tokenAuthUser": {"name": "user-1"}}

200 OK

{}
`,
			wantPhases: []string{
				logparser.PhaseCreate,
			},
			wantRoles: []string{
				RolePrimary,
			},
			wantKinds: []string{
				"MemorystoreTokenAuthUser",
			},
		},
		{
			name: "GKE Cluster PUT targeting primary NodePool is recognized as primary",
			fix:  newGKENodePoolFixture("pool-a", "", map[string]any{"name": "cluster-1"}, newGKEClusterDep("cluster-1", "", "")),
			rawLog: `PUT https://container.googleapis.com/v1/projects/P/locations/L/clusters/cluster-1
Content-Type: application/json

{"name":"projects/P/locations/L/clusters/cluster-1","update":{"desiredNodePoolId":"pool-a","desiredNodePoolAutoscaling":{"enabled":true,"maxNodeCount":5}}}

200 OK

{}
`,
			wantPhases: []string{
				logparser.PhaseCreate,
			},
			wantRoles: []string{
				RolePrimary,
			},
			wantKinds: []string{
				"ContainerNodePool",
			},
		},
		{
			name: "GKE Cluster PUT without desiredNodePoolId stays dependency",
			fix:  newGKENodePoolFixture("pool-a", "", map[string]any{"name": "cluster-1"}, newGKEClusterDep("cluster-1", "", "")),
			rawLog: `PUT https://container.googleapis.com/v1/projects/P/locations/L/clusters/cluster-1
Content-Type: application/json

{"name":"projects/P/locations/L/clusters/cluster-1","update":{"desiredMonitoringService":"monitoring.googleapis.com/kubernetes"}}

200 OK

{}
`,
			wantPhases: []string{
				logparser.PhaseCreate,
			},
			wantRoles: []string{
				RoleDependency,
			},
			wantKinds: []string{
				"ContainerCluster",
			},
		},
		{
			name: "GKE Cluster PUT targeting different NodePool stays dependency",
			fix:  newGKENodePoolFixture("pool-a", "", map[string]any{"name": "cluster-1"}, newGKEClusterDep("cluster-1", "", "")),
			rawLog: `PUT https://container.googleapis.com/v1/projects/P/locations/L/clusters/cluster-1
Content-Type: application/json

{"name":"projects/P/locations/L/clusters/cluster-1","update":{"desiredNodePoolId":"other-pool","desiredNodePoolAutoscaling":{"enabled":true,"maxNodeCount":5}}}

200 OK

{}
`,
			wantPhases: []string{
				logparser.PhaseCreate,
			},
			wantRoles: []string{
				RoleDependency,
			},
			wantKinds: []string{
				"ContainerCluster",
			},
		},
		{
			name: "GKE Cluster PUT targeting primary NodePool with custom resourceID is recognized as primary",
			fix:  newGKENodePoolFixture("pool-k8s-name", "pool-custom-id", map[string]any{"name": "cluster-1"}, newGKEClusterDep("cluster-1", "", "")),
			rawLog: `PUT https://container.googleapis.com/v1/projects/P/locations/L/clusters/cluster-1
Content-Type: application/json

{"name":"projects/P/locations/L/clusters/cluster-1","update":{"desiredNodePoolId":"pool-custom-id","desiredNodePoolAutoscaling":{"enabled":true,"maxNodeCount":5}}}

200 OK

{}
`,
			wantPhases: []string{
				logparser.PhaseCreate,
			},
			wantRoles: []string{
				RolePrimary,
			},
			wantKinds: []string{
				"ContainerNodePool",
			},
		},
		{
			name: "GKE Cluster PUT with mismatched parent cluster stays dependency",
			fix:  newGKENodePoolFixture("pool-a", "", map[string]any{"name": "cluster-1"}, newGKEClusterDep("cluster-1", "", "")),
			rawLog: `PUT https://container.googleapis.com/v1/projects/P/locations/L/clusters/cluster-2
Content-Type: application/json

{"name":"projects/P/locations/L/clusters/cluster-2","update":{"desiredNodePoolId":"pool-a","desiredNodePoolAutoscaling":{"enabled":true,"maxNodeCount":5}}}

200 OK

{}
`,
			wantPhases: []string{
				logparser.PhaseCreate,
			},
			wantRoles: []string{
				RoleDependency,
			},
			wantKinds: []string{
				"ContainerCluster",
			},
		},
		{
			name: "GKE Cluster PUT targeting second cluster dependency with same pool ID stays dependency",
			fix: newGKENodePoolFixture(
				"pool-a", "",
				map[string]any{"name": "cluster-1"},
				newGKEClusterDep("cluster-1", "", ""),
				newGKEClusterDep("cluster-2", "", ""),
			),
			rawLog: `PUT https://container.googleapis.com/v1/projects/P/locations/L/clusters/cluster-2
Content-Type: application/json

{"name":"projects/P/locations/L/clusters/cluster-2","update":{"desiredNodePoolId":"pool-a","desiredNodePoolAutoscaling":{"enabled":true,"maxNodeCount":5}}}

200 OK

{}
`,
			wantPhases: []string{
				logparser.PhaseCreate,
			},
			wantRoles: []string{
				RoleDependency,
			},
			wantKinds: []string{
				"ContainerCluster",
			},
		},
		{
			name: "GKE Cluster PUT targeting cluster with same name in different project stays dependency despite known external parent identity",
			fix: newGKENodePoolFixture(
				"pool-a", "",
				map[string]any{"external": "projects/project-1/locations/L/clusters/cluster-1"},
				newGKEClusterDep("cluster-1", "", "projects/project-1/locations/L/clusters/cluster-1"),
			),
			rawLog: `PUT https://container.googleapis.com/v1/projects/project-2/locations/L/clusters/cluster-1
Content-Type: application/json

{"name":"projects/project-2/locations/L/clusters/cluster-1","update":{"desiredNodePoolId":"pool-a","desiredNodePoolAutoscaling":{"enabled":true,"maxNodeCount":5}}}

200 OK

{}
`,
			wantPhases: []string{
				logparser.PhaseCreate,
			},
			wantRoles: []string{
				RoleDependency,
			},
			wantKinds: []string{
				"ContainerCluster",
			},
		},
		{
			name: "GKE Cluster PUT with mismatched request URL stays dependency even when request body name matches expected cluster",
			fix:  newGKENodePoolFixture("pool-a", "", map[string]any{"name": "cluster-1"}, newGKEClusterDep("cluster-1", "", "")),
			rawLog: `PUT https://container.googleapis.com/v1/projects/P/locations/L/clusters/cluster-2
Content-Type: application/json

{"name":"projects/P/locations/L/clusters/cluster-1","update":{"desiredNodePoolId":"pool-a","desiredNodePoolAutoscaling":{"enabled":true,"maxNodeCount":5}}}

200 OK

{}
`,
			wantPhases: []string{
				logparser.PhaseCreate,
			},
			wantRoles: []string{
				RoleDependency,
			},
			wantKinds: []string{
				"ContainerCluster",
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			entries, err := logparser.Parse(tc.rawLog)
			if err != nil {
				t.Fatalf("Parse failed: %v", err)
			}
			clf := New(tc.fix)

			// Act
			classified, phaseSource := clf.Classify(entries)

			// Assert
			if phaseSource != PhaseSourceInferred {
				t.Fatalf("expected PhaseSourceInferred, got %s", phaseSource)
			}
			var gotPhases, gotRoles, gotKinds []string
			for _, ce := range classified {
				gotPhases = append(gotPhases, ce.Phase)
				gotRoles = append(gotRoles, ce.Role)
				gotKinds = append(gotKinds, ce.ResourceKind)
			}
			if !reflect.DeepEqual(gotPhases, tc.wantPhases) {
				t.Errorf("inferred phases = %v, want %v", gotPhases, tc.wantPhases)
			}
			if !reflect.DeepEqual(gotRoles, tc.wantRoles) {
				t.Errorf("inferred roles = %v, want %v", gotRoles, tc.wantRoles)
			}
			if !reflect.DeepEqual(gotKinds, tc.wantKinds) {
				t.Errorf("inferred kinds = %v, want %v", gotKinds, tc.wantKinds)
			}
		})
	}
}
