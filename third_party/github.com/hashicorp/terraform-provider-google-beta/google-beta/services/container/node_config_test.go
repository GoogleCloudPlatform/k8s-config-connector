// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0
package container

import (
	"reflect"
	"testing"

	container "google.golang.org/api/container/v1beta1"
)

func TestContainerNodePoolResourceLabelsDiffSuppress(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		key      string
		oldVal   string
		newVal   string
		expected bool
	}{
		"suppress server-added goog-gke provisioning model label": {
			key:      "node_config.0.resource_labels.goog-gke-node-pool-provisioning-model",
			oldVal:   "on-demand",
			newVal:   "",
			expected: true,
		},
		"suppress other server-added goog-gke label": {
			key:      "node_pool.0.node_config.0.resource_labels.goog-gke-volume",
			oldVal:   "true",
			newVal:   "",
			expected: true,
		},
		"do not suppress user-specified goog-gke label change": {
			key:      "node_config.0.resource_labels.goog-gke-node-pool-provisioning-model",
			oldVal:   "on-demand",
			newVal:   "spot",
			expected: false,
		},
		"suppress map count diff": {
			key:      "node_config.0.resource_labels.%",
			oldVal:   "2",
			newVal:   "1",
			expected: true,
		},
		"do not suppress user label removal": {
			key:      "node_config.0.resource_labels.service_name",
			oldVal:   "my-service",
			newVal:   "",
			expected: false,
		},
		"do not suppress user label modification": {
			key:      "node_config.0.resource_labels.service_name",
			oldVal:   "old-service",
			newVal:   "new-service",
			expected: false,
		},
		"do not suppress user label addition": {
			key:      "node_config.0.resource_labels.env",
			oldVal:   "",
			newVal:   "prod",
			expected: false,
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			got := containerNodePoolResourceLabelsDiffSuppress(tc.key, tc.oldVal, tc.newVal, nil)
			if got != tc.expected {
				t.Errorf("containerNodePoolResourceLabelsDiffSuppress(%q, %q, %q) = %v, want %v", tc.key, tc.oldVal, tc.newVal, got, tc.expected)
			}
		})
	}
}

func TestFlattenAdvancedMachineFeaturesConfig(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		input    *container.AdvancedMachineFeatures
		expected []map[string]interface{}
	}{
		"nil config returns empty slice": {
			input:    nil,
			expected: []map[string]interface{}{},
		},
		"empty struct returns empty slice": {
			input:    &container.AdvancedMachineFeatures{},
			expected: []map[string]interface{}{},
		},
		"zero values return empty slice": {
			input: &container.AdvancedMachineFeatures{
				ThreadsPerCore:             0,
				EnableNestedVirtualization: false,
			},
			expected: []map[string]interface{}{},
		},
		"threads_per_core populated": {
			input: &container.AdvancedMachineFeatures{
				ThreadsPerCore: 2,
			},
			expected: []map[string]interface{}{
				{
					"threads_per_core":             int64(2),
					"enable_nested_virtualization": false,
				},
			},
		},
		"enable_nested_virtualization populated": {
			input: &container.AdvancedMachineFeatures{
				EnableNestedVirtualization: true,
			},
			expected: []map[string]interface{}{
				{
					"threads_per_core":             int64(0),
					"enable_nested_virtualization": true,
				},
			},
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			got := flattenAdvancedMachineFeaturesConfig(tc.input)
			if !reflect.DeepEqual(got, tc.expected) {
				t.Errorf("flattenAdvancedMachineFeaturesConfig() = %+v, want %+v", got, tc.expected)
			}
		})
	}
}

func TestFlattenNodeConfig(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		input               *container.NodeConfig
		v                   interface{}
		expectedEmpty       bool
		expectedMachineType string
		expectedDiskSizeGb  int64
	}{
		"nil config returns empty slice": {
			input:         nil,
			v:             []interface{}{},
			expectedEmpty: true,
		},
		"empty struct returns empty slice": {
			input:         &container.NodeConfig{},
			v:             []interface{}{},
			expectedEmpty: true,
		},
		"empty struct with empty advancedMachineFeatures returns empty slice": {
			input: &container.NodeConfig{
				AdvancedMachineFeatures: &container.AdvancedMachineFeatures{},
			},
			v:             []interface{}{},
			expectedEmpty: true,
		},
		"empty struct with zero advancedMachineFeatures returns empty slice": {
			input: &container.NodeConfig{
				AdvancedMachineFeatures: &container.AdvancedMachineFeatures{
					ThreadsPerCore:             0,
					EnableNestedVirtualization: false,
				},
			},
			v:             []interface{}{},
			expectedEmpty: true,
		},
		"populated node config returns non-empty slice": {
			input: &container.NodeConfig{
				MachineType: "e2-medium",
				DiskSizeGb:  100,
			},
			v:                   []interface{}{},
			expectedEmpty:       false,
			expectedMachineType: "e2-medium",
			expectedDiskSizeGb:  100,
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			got := flattenNodeConfig(tc.input, tc.v)
			if tc.expectedEmpty {
				if len(got) != 0 {
					t.Fatalf("expected empty slice, got %+v", got)
				}
				return
			}
			if len(got) != 1 {
				t.Fatalf("expected slice of length 1, got %d", len(got))
			}
			if got[0]["machine_type"] != tc.expectedMachineType {
				t.Errorf("expected machine_type %q, got %q", tc.expectedMachineType, got[0]["machine_type"])
			}
			if got[0]["disk_size_gb"] != tc.expectedDiskSizeGb {
				t.Errorf("expected disk_size_gb %v, got %v", tc.expectedDiskSizeGb, got[0]["disk_size_gb"])
			}
		})
	}
}

func TestIsNodeConfigEmpty(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		input    *container.NodeConfig
		expected bool
	}{
		"nil is empty": {
			input:    nil,
			expected: true,
		},
		"empty struct is empty": {
			input:    &container.NodeConfig{},
			expected: true,
		},
		"empty AdvancedMachineFeatures is empty": {
			input: &container.NodeConfig{
				AdvancedMachineFeatures: &container.AdvancedMachineFeatures{},
			},
			expected: true,
		},
		"populated MachineType is not empty": {
			input: &container.NodeConfig{
				MachineType: "e2-medium",
			},
			expected: false,
		},
		"populated DiskSizeGb is not empty": {
			input: &container.NodeConfig{
				DiskSizeGb: 50,
			},
			expected: false,
		},
		"populated AdvancedMachineFeatures ThreadsPerCore is not empty": {
			input: &container.NodeConfig{
				AdvancedMachineFeatures: &container.AdvancedMachineFeatures{
					ThreadsPerCore: 2,
				},
			},
			expected: false,
		},
		"populated AdvancedMachineFeatures EnableNestedVirtualization is not empty": {
			input: &container.NodeConfig{
				AdvancedMachineFeatures: &container.AdvancedMachineFeatures{
					EnableNestedVirtualization: true,
				},
			},
			expected: false,
		},
		"populated FlexStart is not empty": {
			input: &container.NodeConfig{
				FlexStart: true,
			},
			expected: false,
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			got := isNodeConfigEmpty(tc.input)
			if got != tc.expected {
				t.Errorf("isNodeConfigEmpty() = %v, want %v", got, tc.expected)
			}
		})
	}
}
