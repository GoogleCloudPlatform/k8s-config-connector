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

package tf

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/crd/crdloader"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/k8s"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/krmtotf"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/servicemapping/servicemappingloader"

	tfschema "github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	tpgprovider "github.com/hashicorp/terraform-provider-google-beta/google-beta/provider"
	tpgconfig "github.com/hashicorp/terraform-provider-google-beta/google-beta/transport"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

type recordedUpdateNodePoolRequest struct {
	Path string
	Body map[string]interface{}
}

func newFakeGKEProvider(t *testing.T, handler http.HandlerFunc) (*tfschema.Provider, func()) {
	t.Helper()
	srv := httptest.NewServer(handler)
	p := tpgprovider.Provider()
	p.SetMeta(&tpgconfig.Config{
		Context:           context.Background(),
		Client:            srv.Client(),
		ContainerBasePath: srv.URL + "/v1beta1/",
		UserAgent:         "kcc-unit-test",
		PollInterval:      time.Millisecond,
	})
	return p, srv.Close
}

func newTestContainerClusterKRM(t *testing.T, smLoader *servicemappingloader.ServiceMappingLoader, p *tfschema.Provider, annotations map[string]string, spec map[string]interface{}) (*krmtotf.Resource, *unstructured.Unstructured) {
	t.Helper()
	u := &unstructured.Unstructured{
		Object: map[string]interface{}{
			"apiVersion": "container.cnrm.cloud.google.com/v1beta1",
			"kind":       "ContainerCluster",
			"metadata": map[string]interface{}{
				"name":        "test-cluster",
				"namespace":   "test-ns",
				"annotations": toInterfaceMap(annotations),
			},
			"spec": spec,
		},
	}
	// Simulate Server-Side Apply managedFields so resolveUnmanagedFields overlays
	// unmanaged GCP live-state fields (like mirrored nodeConfig) onto desired config.
	u.SetManagedFields([]metav1.ManagedFieldsEntry{
		{
			Manager:    "test-manager",
			Operation:  metav1.ManagedFieldsOperationApply,
			APIVersion: "container.cnrm.cloud.google.com/v1beta1",
			FieldsType: "FieldsV1",
			FieldsV1: &metav1.FieldsV1{
				Raw: []byte(`{"f:spec":{"f:initialNodeCount":{},"f:location":{}}}`),
			},
		},
	})

	sm, err := smLoader.GetServiceMapping(u.GroupVersionKind().Group)
	if err != nil {
		t.Fatalf("failed to get ServiceMapping: %v", err)
	}
	r, err := krmtotf.NewResource(u, sm, p)
	if err != nil {
		t.Fatalf("failed to create krmtotf.Resource: %v", err)
	}
	return r, u
}

func toInterfaceMap(in map[string]string) map[string]interface{} {
	out := make(map[string]interface{}, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func fakeClusterResponseJSON(nodePoolName, linuxNodeConfigJSON string) string {
	linuxField := ""
	if linuxNodeConfigJSON != "" {
		linuxField = fmt.Sprintf(`"linuxNodeConfig": %s,`, linuxNodeConfigJSON)
	}
	return fmt.Sprintf(`{
		"name": "test-cluster",
		"location": "us-west1",
		"status": "RUNNING",
		"currentMasterVersion": "1.35.8-gke.1796000",
		"initialNodeCount": 1,
		"legacyAbac": {},
		"networkConfig": {
			"network": "projects/test-proj/global/networks/default"
		},
		"masterAuth": {},
		"addonsConfig": {},
		"ipAllocationPolicy": {},
		"shieldedNodes": {
			"enabled": true
		},
		"controlPlaneEndpointsConfig": {
			"ipEndpointsConfig": {
				"authorizedNetworksConfig": {
					"enabled": true,
					"cidrBlocks": [
						{
							"cidrBlock": "10.0.0.0/8"
						}
					]
				}
			}
		},
		"resourceLabels": {
			"managed-by-cnrm": "true"
		},
		"nodeConfig": {
			"machineType": "e2-medium",
			"diskSizeGb": 300,
			"diskType": "pd-balanced",
			"imageType": "UBUNTU_CONTAINERD",
			%s
			"windowsNodeConfig": {}
		},
		"nodePools": [
			{
				"name": %q,
				"initialNodeCount": 1,
				"status": "RUNNING",
				"management": {},
				"config": {
					"machineType": "e2-medium",
					"diskSizeGb": 300,
					"diskType": "pd-balanced",
					"imageType": "UBUNTU_CONTAINERD",
					%s
					"windowsNodeConfig": {}
				}
			}
		]
	}`, linuxField, nodePoolName, linuxField)
}

func TestContainerClusterLinuxNodeConfigFlatteningAndDiff(t *testing.T) {
	ctx := context.Background()
	smLoader, err := servicemappingloader.New()
	if err != nil {
		t.Fatalf("failed to load service mappings: %v", err)
	}
	crd, err := crdloader.GetCRDForKind("ContainerCluster")
	if err != nil {
		t.Fatalf("failed to load ContainerCluster CRD: %v", err)
	}
	jsonSchema := k8s.GetOpenAPIV3SchemaFromCRD(crd)

	cases := []struct {
		name              string
		linuxNodeConfig   string
		wantCount         string
		wantEmptyDiff     bool
		wantAttrOverrides map[string]string
	}{
		{
			name:            "empty linuxNodeConfig object flattens to 0 and produces no diff",
			linuxNodeConfig: `{}`,
			wantCount:       "0",
			wantEmptyDiff:   true,
		},
		{
			name:            "unspecified cgroupMode with empty sysctls flattens to 0 and produces no diff",
			linuxNodeConfig: `{"cgroupMode": "CGROUP_MODE_UNSPECIFIED", "sysctls": {}}`,
			wantCount:       "0",
			wantEmptyDiff:   true,
		},
		{
			name:            "sysctls preserved when set",
			linuxNodeConfig: `{"sysctls": {"net.core.somaxconn": "4096"}}`,
			wantCount:       "1",
			wantAttrOverrides: map[string]string{
				"node_config.0.linux_node_config.0.sysctls.net.core.somaxconn": "4096",
			},
		},
		{
			name:            "cgroupMode preserved when set",
			linuxNodeConfig: `{"cgroupMode": "CGROUP_MODE_V2"}`,
			wantCount:       "1",
			wantAttrOverrides: map[string]string{
				"node_config.0.linux_node_config.0.cgroup_mode": "CGROUP_MODE_V2",
			},
		},
		{
			name:            "swapConfig explicitly disabled is preserved",
			linuxNodeConfig: `{"swapConfig": {"enabled": false}}`,
			wantCount:       "1",
			wantAttrOverrides: map[string]string{
				"node_config.0.linux_node_config.0.swap_config.#":         "1",
				"node_config.0.linux_node_config.0.swap_config.0.enabled": "false",
			},
		},
		{
			name:            "swapConfig enabled with bootDiskProfile is preserved",
			linuxNodeConfig: `{"cgroupMode": "CGROUP_MODE_V2", "swapConfig": {"enabled": true, "bootDiskProfile": {"swapSizeGib": "10"}}}`,
			wantCount:       "1",
			wantAttrOverrides: map[string]string{
				"node_config.0.linux_node_config.0.cgroup_mode":                                     "CGROUP_MODE_V2",
				"node_config.0.linux_node_config.0.swap_config.0.enabled":                           "true",
				"node_config.0.linux_node_config.0.swap_config.0.boot_disk_profile.0.swap_size_gib": "10",
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			respBody := fakeClusterResponseJSON("custom-pool", tc.linuxNodeConfig)
			p, cleanup := newFakeGKEProvider(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/projects/test-proj/locations/us-west1/clusters/test-cluster") {
					w.Header().Set("Content-Type", "application/json")
					_, _ = w.Write([]byte(respBody))
					return
				}
				t.Errorf("unexpected GKE HTTP request: %s %s", r.Method, r.URL.Path)
				http.Error(w, "unexpected request", http.StatusInternalServerError)
			})
			defer cleanup()

			r, _ := newTestContainerClusterKRM(t, smLoader, p,
				map[string]string{
					"cnrm.cloud.google.com/project-id":               "test-proj",
					"cnrm.cloud.google.com/remove-default-node-pool": "true",
					"cnrm.cloud.google.com/state-into-spec":          "absent",
				},
				map[string]interface{}{
					"location":         "us-west1",
					"initialNodeCount": int64(1),
				},
			)

			liveState, err := krmtotf.FetchLiveStateForCreateAndUpdate(ctx, r, p, nil, smLoader)
			if err != nil {
				t.Fatalf("FetchLiveStateForCreateAndUpdate failed: %v", err)
			}
			gotCount := liveState.Attributes["node_config.0.linux_node_config.#"]
			if gotCount == "" {
				gotCount = "0"
			}
			if gotCount != tc.wantCount {
				t.Fatalf("node_config.0.linux_node_config.# = %q, want %q", gotCount, tc.wantCount)
			}
			for attr, want := range tc.wantAttrOverrides {
				if got := liveState.Attributes[attr]; got != want {
					t.Errorf("liveState.Attributes[%q] = %q, want %q", attr, got, want)
				}
			}

			if tc.wantEmptyDiff {
				tfConfig, _, err := krmtotf.KRMResourceToTFResourceConfigFull(r, nil, smLoader, liveState, jsonSchema, false)
				if err != nil {
					t.Fatalf("KRMResourceToTFResourceConfigFull failed: %v", err)
				}
				diff, err := r.TFResource.Diff(ctx, liveState, tfConfig, p.Meta())
				if err != nil {
					t.Fatalf("Diff failed: %v", err)
				}
				if !diff.Empty() {
					for k, v := range diff.Attributes {
						t.Logf("diff[%q] = {Old:%q, New:%q, NewComputed:%v, RequiresNew:%v}", k, v.Old, v.New, v.NewComputed, v.RequiresNew)
					}
					t.Fatalf("expected empty diff, got non-empty diff (liveState.ID=%q, diff.RequiresNew=%v)", liveState.ID, diff.RequiresNew())
				}
			}
		})
	}
}

func TestContainerClusterUpdateLinuxNodeConfigDefaultPoolHandling(t *testing.T) {
	ctx := context.Background()
	smLoader, err := servicemappingloader.New()
	if err != nil {
		t.Fatalf("failed to load service mappings: %v", err)
	}

	skipCases := []struct {
		name                  string
		removeDefaultNodePool string
		nodePools             []string
	}{
		{
			name:                  "skips nil linux_node_config update when remove_default_node_pool is true",
			removeDefaultNodePool: "true",
			nodePools:             []string{"custom-pool"},
		},
		{
			name:                  "skips nil linux_node_config update when default-pool is absent from node_pool list",
			removeDefaultNodePool: "false",
			nodePools:             []string{"custom-pool", "worker-pool"},
		},
		{
			name:                  "skips nil linux_node_config update when cluster has no node pools",
			removeDefaultNodePool: "false",
			nodePools:             nil,
		},
	}

	for _, tc := range skipCases {
		t.Run(tc.name, func(t *testing.T) {
			var mu sync.Mutex
			var updateReqs []recordedUpdateNodePoolRequest

			p, cleanup := newFakeGKEProvider(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodPut && strings.Contains(r.URL.Path, "/nodePools/") {
					bodyBytes, _ := io.ReadAll(r.Body)
					var decoded map[string]interface{}
					_ = json.Unmarshal(bodyBytes, &decoded)
					mu.Lock()
					updateReqs = append(updateReqs, recordedUpdateNodePoolRequest{Path: r.URL.Path, Body: decoded})
					mu.Unlock()
					http.Error(w, "should not be called", http.StatusBadRequest)
					return
				}
				if r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/projects/test-proj/locations/us-west1/clusters/test-cluster") {
					w.Header().Set("Content-Type", "application/json")
					_, _ = w.Write([]byte(fakeClusterResponseJSON("custom-pool", `{}`)))
					return
				}
				t.Errorf("unexpected GKE HTTP request: %s %s", r.Method, r.URL.Path)
				http.Error(w, "unexpected request", http.StatusInternalServerError)
			})
			defer cleanup()

			annotations := map[string]string{
				"cnrm.cloud.google.com/project-id": "test-proj",
			}
			if tc.removeDefaultNodePool == "true" {
				annotations["cnrm.cloud.google.com/remove-default-node-pool"] = "true"
			}
			r, _ := newTestContainerClusterKRM(t, smLoader, p, annotations, map[string]interface{}{
				"location":         "us-west1",
				"initialNodeCount": int64(1),
			})

			attrs := map[string]string{
				"id":                                "projects/test-proj/locations/us-west1/clusters/test-cluster",
				"project":                           "test-proj",
				"location":                          "us-west1",
				"name":                              "test-cluster",
				"remove_default_node_pool":          tc.removeDefaultNodePool,
				"node_pool.#":                       fmt.Sprintf("%d", len(tc.nodePools)),
				"node_config.#":                     "1",
				"node_config.0.machine_type":        "e2-medium",
				"node_config.0.linux_node_config.#": "1",
				"node_config.0.linux_node_config.0.sysctls.%": "0",
			}
			for i, np := range tc.nodePools {
				attrs[fmt.Sprintf("node_pool.%d.name", i)] = np
			}

			liveState := &terraform.InstanceState{
				ID:         "projects/test-proj/locations/us-west1/clusters/test-cluster",
				Attributes: attrs,
			}
			diff := &terraform.InstanceDiff{
				Attributes: map[string]*terraform.ResourceAttrDiff{
					"node_config.0.linux_node_config.#": {
						Old: "1",
						New: "0",
					},
				},
			}

			_, diags := r.TFResource.Apply(ctx, liveState, diff, p.Meta())
			if err := krmtotf.NewErrorFromDiagnostics(diags); err != nil {
				t.Fatalf("Apply failed unexpectedly: %v", err)
			}
			mu.Lock()
			defer mu.Unlock()
			if len(updateReqs) != 0 {
				t.Fatalf("expected 0 UpdateNodePool calls when default-pool is absent, got %d: %+v", len(updateReqs), updateReqs)
			}
		})
	}

	t.Run("returns explicit error when non-empty linux_node_config is updated without default-pool", func(t *testing.T) {
		var mu sync.Mutex
		var updateReqs []recordedUpdateNodePoolRequest

		p, cleanup := newFakeGKEProvider(t, func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodPut && strings.Contains(r.URL.Path, "/nodePools/") {
				bodyBytes, _ := io.ReadAll(r.Body)
				var decoded map[string]interface{}
				_ = json.Unmarshal(bodyBytes, &decoded)
				mu.Lock()
				updateReqs = append(updateReqs, recordedUpdateNodePoolRequest{Path: r.URL.Path, Body: decoded})
				mu.Unlock()
				http.Error(w, "should not be called", http.StatusBadRequest)
				return
			}
			if r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/projects/test-proj/locations/us-west1/clusters/test-cluster") {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(fakeClusterResponseJSON("custom-pool", `{}`)))
				return
			}
			t.Errorf("unexpected GKE HTTP request: %s %s", r.Method, r.URL.Path)
			http.Error(w, "unexpected request", http.StatusInternalServerError)
		})
		defer cleanup()

		r, _ := newTestContainerClusterKRM(t, smLoader, p,
			map[string]string{
				"cnrm.cloud.google.com/project-id":               "test-proj",
				"cnrm.cloud.google.com/remove-default-node-pool": "true",
			},
			map[string]interface{}{
				"location":         "us-west1",
				"initialNodeCount": int64(1),
			},
		)

		liveState := &terraform.InstanceState{
			ID: "projects/test-proj/locations/us-west1/clusters/test-cluster",
			Attributes: map[string]string{
				"id":                                "projects/test-proj/locations/us-west1/clusters/test-cluster",
				"project":                           "test-proj",
				"location":                          "us-west1",
				"name":                              "test-cluster",
				"remove_default_node_pool":          "true",
				"node_pool.#":                       "1",
				"node_pool.0.name":                  "custom-pool",
				"node_config.#":                     "1",
				"node_config.0.machine_type":        "e2-medium",
				"node_config.0.linux_node_config.#": "0",
			},
		}
		diff := &terraform.InstanceDiff{
			Attributes: map[string]*terraform.ResourceAttrDiff{
				"node_config.0.linux_node_config.#": {
					Old: "0",
					New: "1",
				},
				"node_config.0.linux_node_config.0.sysctls.%": {
					Old: "0",
					New: "1",
				},
				"node_config.0.linux_node_config.0.sysctls.net.core.somaxconn": {
					Old: "",
					New: "4096",
				},
			},
		}

		_, diags := r.TFResource.Apply(ctx, liveState, diff, p.Meta())
		err := krmtotf.NewErrorFromDiagnostics(diags)
		if err == nil {
			t.Fatalf("expected Apply to return an error when explicitly updating linux_node_config without default-pool, got nil")
		}
		if !strings.Contains(err.Error(), "default-pool") {
			t.Fatalf("expected error to mention default-pool, got: %v", err)
		}
		mu.Lock()
		defer mu.Unlock()
		if len(updateReqs) != 0 {
			t.Fatalf("expected 0 UpdateNodePool calls, got %d", len(updateReqs))
		}
	})

	t.Run("updates default-pool when default-pool exists and remove_default_node_pool is false", func(t *testing.T) {
		var mu sync.Mutex
		var updateReqs []recordedUpdateNodePoolRequest

		p, cleanup := newFakeGKEProvider(t, func(w http.ResponseWriter, r *http.Request) {
			switch {
			case r.Method == http.MethodPut && strings.HasSuffix(r.URL.Path, "/projects/test-proj/locations/us-west1/clusters/test-cluster/nodePools/default-pool"):
				bodyBytes, _ := io.ReadAll(r.Body)
				var decoded map[string]interface{}
				_ = json.Unmarshal(bodyBytes, &decoded)
				mu.Lock()
				updateReqs = append(updateReqs, recordedUpdateNodePoolRequest{Path: r.URL.Path, Body: decoded})
				mu.Unlock()
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{
					"name": "operation-123",
					"status": "DONE",
					"operationType": "UPGRADE_NODES"
				}`))
				return
			case r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/operations/operation-123"):
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{
					"name": "operation-123",
					"status": "DONE",
					"operationType": "UPGRADE_NODES"
				}`))
				return
			case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/projects/test-proj/locations/us-west1/clusters/test-cluster"):
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(fakeClusterResponseJSON("default-pool", `{"sysctls": {"net.core.somaxconn": "4096"}}`)))
				return
			default:
				t.Errorf("unexpected GKE HTTP request: %s %s", r.Method, r.URL.Path)
				http.Error(w, "unexpected request", http.StatusInternalServerError)
			}
		})
		defer cleanup()

		r, _ := newTestContainerClusterKRM(t, smLoader, p,
			map[string]string{
				"cnrm.cloud.google.com/project-id": "test-proj",
			},
			map[string]interface{}{
				"location":         "us-west1",
				"initialNodeCount": int64(1),
			},
		)

		liveState := &terraform.InstanceState{
			ID: "projects/test-proj/locations/us-west1/clusters/test-cluster",
			Attributes: map[string]string{
				"id":                                "projects/test-proj/locations/us-west1/clusters/test-cluster",
				"project":                           "test-proj",
				"location":                          "us-west1",
				"name":                              "test-cluster",
				"remove_default_node_pool":          "false",
				"node_pool.#":                       "2",
				"node_pool.0.name":                  "worker-pool",
				"node_pool.1.name":                  "default-pool",
				"node_config.#":                     "1",
				"node_config.0.machine_type":        "e2-medium",
				"node_config.0.linux_node_config.#": "0",
			},
		}
		diff := &terraform.InstanceDiff{
			Attributes: map[string]*terraform.ResourceAttrDiff{
				"node_config.0.linux_node_config.#": {
					Old: "0",
					New: "1",
				},
				"node_config.0.linux_node_config.0.sysctls.%": {
					Old: "0",
					New: "1",
				},
				"node_config.0.linux_node_config.0.sysctls.net.core.somaxconn": {
					Old: "",
					New: "4096",
				},
			},
		}

		newState, diags := r.TFResource.Apply(ctx, liveState, diff, p.Meta())
		if err := krmtotf.NewErrorFromDiagnostics(diags); err != nil {
			t.Fatalf("Apply failed: %v", err)
		}
		if got := newState.Attributes["node_config.0.linux_node_config.0.sysctls.net.core.somaxconn"]; got != "4096" {
			t.Fatalf("expected refreshed state to preserve sysctls, got %q", got)
		}

		mu.Lock()
		defer mu.Unlock()
		if len(updateReqs) != 1 {
			t.Fatalf("expected 1 UpdateNodePool call to default-pool, got %d", len(updateReqs))
		}
		lnc, ok := updateReqs[0].Body["linuxNodeConfig"].(map[string]interface{})
		if !ok {
			t.Fatalf("expected linuxNodeConfig object in UpdateNodePool body, got: %+v", updateReqs[0].Body)
		}
		sysctls, ok := lnc["sysctls"].(map[string]interface{})
		if !ok || sysctls["net.core.somaxconn"] != "4096" {
			t.Fatalf("expected sysctls net.core.somaxconn=4096 in UpdateNodePool body, got: %+v", updateReqs[0].Body)
		}
	})
}
