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

package krmtotf_test

import (
	"testing"

	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/krmtotf"
	testk8s "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/test/k8s"
	testservicemappingloader "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/test/servicemappingloader"

	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/hashicorp/terraform-provider-google-beta/google-beta/services/cloudrunv2"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	k8sschema "k8s.io/apimachinery/pkg/runtime/schema"
)

func newTestRunServiceResource(t *testing.T, spec map[string]interface{}, managedFieldPaths ...string) *krmtotf.Resource {
	t.Helper()
	smLoader := testservicemappingloader.New(t)
	gvk := k8sschema.GroupVersionKind{
		Group:   "run.cnrm.cloud.google.com",
		Version: "v1beta1",
		Kind:    "RunService",
	}
	u := &unstructured.Unstructured{}
	u.SetGroupVersionKind(gvk)
	rc, err := smLoader.GetResourceConfig(u)
	if err != nil {
		t.Fatalf("failed to load RunService ResourceConfig: %v", err)
	}
	r := &krmtotf.Resource{
		ResourceConfig: *rc,
		TFResource:     cloudrunv2.ResourceCloudRunV2Service(),
		TFInfo: &terraform.InstanceInfo{
			Type: rc.Name,
		},
	}
	r.SetGroupVersionKind(gvk)
	r.SetName("test-run-service")
	r.SetNamespace("default")
	r.Spec = spec
	if len(managedFieldPaths) > 0 {
		m := make(map[string]interface{}, len(managedFieldPaths))
		for _, p := range managedFieldPaths {
			m["f:"+p] = map[string]interface{}{}
		}
		r.ManagedFields = testk8s.MapToFieldPathSet(t, m)
	}
	return r
}

func TestRunServiceIapEnabledKRMToTFAndTFToKRM(t *testing.T) {
	smLoader := testservicemappingloader.New(t)

	t.Run("KRM to TF maps spec.iapEnabled true, false, and unset", func(t *testing.T) {
		tests := []struct {
			name        string
			spec        map[string]interface{}
			wantPresent bool
			wantVal     bool
		}{
			{
				name: "iapEnabled true",
				spec: map[string]interface{}{
					"location":   "us-central1",
					"iapEnabled": true,
				},
				wantPresent: true,
				wantVal:     true,
			},
			{
				name: "iapEnabled false",
				spec: map[string]interface{}{
					"location":   "us-central1",
					"iapEnabled": false,
				},
				wantPresent: true,
				wantVal:     false,
			},
			{
				name: "iapEnabled unset",
				spec: map[string]interface{}{
					"location": "us-central1",
				},
				wantPresent: false,
			},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				r := newTestRunServiceResource(t, tc.spec)
				tfCfg, _, err := krmtotf.KRMResourceToTFResourceConfig(r, nil, smLoader)
				if err != nil {
					t.Fatalf("KRMResourceToTFResourceConfig failed: %v", err)
				}
				rawVal, ok := tfCfg.Config["iap_enabled"]
				if ok != tc.wantPresent {
					t.Fatalf("iap_enabled presence = %v (val=%v), want %v", ok, rawVal, tc.wantPresent)
				}
				if tc.wantPresent {
					gotBool, ok := rawVal.(bool)
					if !ok || gotBool != tc.wantVal {
						t.Fatalf("iap_enabled = %#v, want %v", rawVal, tc.wantVal)
					}
				}
			})
		}
	})

	t.Run("TF to KRM preserves managed true/false and prunes unmanaged false", func(t *testing.T) {
		tests := []struct {
			name          string
			prevSpec      map[string]interface{}
			managedFields []string
			stateIap      string
			wantPresent   bool
			wantVal       bool
		}{
			{
				name: "unmanaged false is pruned for backward compatibility",
				prevSpec: map[string]interface{}{
					"location": "us-central1",
				},
				managedFields: []string{"location"},
				stateIap:      "false",
				wantPresent:   false,
			},
			{
				name: "managed false is preserved",
				prevSpec: map[string]interface{}{
					"location":   "us-central1",
					"iapEnabled": false,
				},
				managedFields: []string{"location", "iapEnabled"},
				stateIap:      "false",
				wantPresent:   true,
				wantVal:       false,
			},
			{
				name: "managed true is preserved",
				prevSpec: map[string]interface{}{
					"location":   "us-central1",
					"iapEnabled": true,
				},
				managedFields: []string{"location", "iapEnabled"},
				stateIap:      "true",
				wantPresent:   true,
				wantVal:       true,
			},
			{
				name: "unmanaged true is surfaced from live state",
				prevSpec: map[string]interface{}{
					"location": "us-central1",
				},
				managedFields: []string{"location"},
				stateIap:      "true",
				wantPresent:   true,
				wantVal:       true,
			},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				r := newTestRunServiceResource(t, tc.prevSpec, tc.managedFields...)
				r.ObjectMeta = metav1.ObjectMeta{
					Name:      "test-run-service",
					Namespace: "default",
				}
				state := &terraform.InstanceState{
					ID: "projects/test-project/locations/us-central1/services/test-run-service",
					Attributes: map[string]string{
						"name":        "test-run-service",
						"location":    "us-central1",
						"project":     "test-project",
						"iap_enabled": tc.stateIap,
					},
				}
				spec, _ := krmtotf.GetSpecAndStatusFromState(r, state)
				rawVal, ok := spec["iapEnabled"]
				if ok != tc.wantPresent {
					t.Fatalf("resolved spec[iapEnabled] presence = %v (val=%v), want %v", ok, rawVal, tc.wantPresent)
				}
				if tc.wantPresent {
					gotBool, ok := rawVal.(bool)
					if !ok || gotBool != tc.wantVal {
						t.Fatalf("resolved spec[iapEnabled] = %#v, want %v", rawVal, tc.wantVal)
					}
				}
			})
		}
	})
}
