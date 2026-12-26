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

package resourceoverrides_test

import (
	"context"
	"testing"

	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/resourceoverrides"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/resourceoverrides/operations"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
)

func TestComputeForwardingRule_NoLabelsOnCreate(t *testing.T) {
	ro := resourceoverrides.GetComputeForwardingRuleResourceOverrides()
	if len(ro.Overrides) != 1 {
		t.Fatalf("expected 1 override, got %d", len(ro.Overrides))
	}
	override := ro.Overrides[0]
	if override.PreTerraformApply == nil {
		t.Fatalf("expected PreTerraformApply to be non-nil")
	}

	tests := []struct {
		name          string
		liveState     *terraform.InstanceState
		target        interface{}
		initialLabels map[string]interface{}
		wantLabels    bool
	}{
		{
			name:          "create with all-apis target strips labels",
			liveState:     &terraform.InstanceState{},
			target:        "all-apis",
			initialLabels: map[string]interface{}{"env": "prod"},
			wantLabels:    false,
		},
		{
			name:          "create with vpc-sc target strips labels",
			liveState:     &terraform.InstanceState{},
			target:        "vpc-sc",
			initialLabels: map[string]interface{}{"env": "prod"},
			wantLabels:    false,
		},
		{
			name:          "create with serviceAttachment target strips labels",
			liveState:     &terraform.InstanceState{},
			target:        "projects/test-project/regions/us-central1/serviceAttachments/test-sa",
			initialLabels: map[string]interface{}{"env": "prod"},
			wantLabels:    false,
		},
		{
			name:          "create with non-PSC target preserves labels",
			liveState:     &terraform.InstanceState{},
			target:        "projects/test-project/global/targetHttpProxies/test-proxy",
			initialLabels: map[string]interface{}{"env": "prod"},
			wantLabels:    true,
		},
		{
			name:          "create with empty target preserves labels",
			liveState:     &terraform.InstanceState{},
			target:        "",
			initialLabels: map[string]interface{}{"env": "prod"},
			wantLabels:    true,
		},
		{
			name:          "create with nil target preserves labels",
			liveState:     &terraform.InstanceState{},
			target:        nil,
			initialLabels: map[string]interface{}{"env": "prod"},
			wantLabels:    true,
		},
		{
			name:          "create with non-string target preserves labels",
			liveState:     &terraform.InstanceState{},
			target:        12345,
			initialLabels: map[string]interface{}{"env": "prod"},
			wantLabels:    true,
		},
		{
			name: "update with all-apis target preserves labels",
			liveState: &terraform.InstanceState{
				ID: "projects/test-project/global/forwardingRules/test-rule",
			},
			target:        "all-apis",
			initialLabels: map[string]interface{}{"env": "prod"},
			wantLabels:    true,
		},
		{
			name: "update with vpc-sc target preserves labels",
			liveState: &terraform.InstanceState{
				ID: "projects/test-project/global/forwardingRules/test-rule",
			},
			target:        "vpc-sc",
			initialLabels: map[string]interface{}{"env": "prod"},
			wantLabels:    true,
		},
		{
			name: "update with serviceAttachment target preserves labels",
			liveState: &terraform.InstanceState{
				ID: "projects/test-project/regions/us-central1/forwardingRules/test-rule",
			},
			target:        "projects/test-project/regions/us-central1/serviceAttachments/test-sa",
			initialLabels: map[string]interface{}{"env": "prod"},
			wantLabels:    true,
		},
		{
			name: "update with non-PSC target preserves labels",
			liveState: &terraform.InstanceState{
				ID: "projects/test-project/global/forwardingRules/test-rule",
			},
			target:        "projects/test-project/global/targetHttpProxies/test-proxy",
			initialLabels: map[string]interface{}{"env": "prod"},
			wantLabels:    true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			config := make(map[string]interface{})
			if tc.target != nil {
				config["target"] = tc.target
			}
			if tc.initialLabels != nil {
				config["labels"] = tc.initialLabels
			}

			op := &operations.PreTerraformApply{
				LiveState: tc.liveState,
				TerraformConfig: &terraform.ResourceConfig{
					Config: config,
				},
			}

			if err := override.PreTerraformApply(context.Background(), op); err != nil {
				t.Fatalf("PreTerraformApply failed: %v", err)
			}

			_, hasLabels := op.TerraformConfig.Config["labels"]
			if hasLabels != tc.wantLabels {
				t.Errorf("got hasLabels = %v, want %v", hasLabels, tc.wantLabels)
			}
		})
	}
}

func TestComputeForwardingRule_NoLabelsOnCreate_NilConfig(t *testing.T) {
	ro := resourceoverrides.GetComputeForwardingRuleResourceOverrides()
	override := ro.Overrides[0]

	op := &operations.PreTerraformApply{
		LiveState:       &terraform.InstanceState{},
		TerraformConfig: nil,
	}

	if err := override.PreTerraformApply(context.Background(), op); err != nil {
		t.Fatalf("PreTerraformApply failed with nil TerraformConfig: %v", err)
	}

	op = &operations.PreTerraformApply{
		LiveState: &terraform.InstanceState{},
		TerraformConfig: &terraform.ResourceConfig{
			Config: nil,
		},
	}

	if err := override.PreTerraformApply(context.Background(), op); err != nil {
		t.Fatalf("PreTerraformApply failed with nil Config map: %v", err)
	}
}
