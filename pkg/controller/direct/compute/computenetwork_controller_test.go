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

package compute

import (
	"context"
	"testing"

	computepb "cloud.google.com/go/compute/apiv1/computepb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
)

func TestCompareNetwork_BgpBestPathSelectionMode(t *testing.T) {
	ctx := context.Background()

	tests := []struct {
		name        string
		actual      *computepb.Network
		desired     *computepb.Network
		wantDiff    bool
		diffFieldID string
	}{
		{
			name: "omitted routingMode and bgpBestPathSelectionMode preserves live STANDARD without diff",
			actual: &computepb.Network{
				Name: direct.PtrTo("test-net"),
				RoutingConfig: &computepb.NetworkRoutingConfig{
					RoutingMode:              direct.PtrTo("REGIONAL"),
					BgpBestPathSelectionMode: direct.PtrTo("STANDARD"),
				},
			},
			desired: &computepb.Network{
				Name: direct.PtrTo("test-net"),
				// RoutingConfig is nil (both fields omitted in spec)
			},
			wantDiff: false,
		},
		{
			name: "specified routingMode but omitted bgpBestPathSelectionMode preserves live STANDARD without diff",
			actual: &computepb.Network{
				Name: direct.PtrTo("test-net"),
				RoutingConfig: &computepb.NetworkRoutingConfig{
					RoutingMode:              direct.PtrTo("REGIONAL"),
					BgpBestPathSelectionMode: direct.PtrTo("STANDARD"),
				},
			},
			desired: &computepb.Network{
				Name: direct.PtrTo("test-net"),
				RoutingConfig: &computepb.NetworkRoutingConfig{
					RoutingMode: direct.PtrTo("REGIONAL"),
				},
			},
			wantDiff: false,
		},
		{
			name: "explicitly specified STANDARD when live is LEGACY detects diff",
			actual: &computepb.Network{
				Name: direct.PtrTo("test-net"),
				RoutingConfig: &computepb.NetworkRoutingConfig{
					RoutingMode:              direct.PtrTo("REGIONAL"),
					BgpBestPathSelectionMode: direct.PtrTo("LEGACY"),
				},
			},
			desired: &computepb.Network{
				Name: direct.PtrTo("test-net"),
				RoutingConfig: &computepb.NetworkRoutingConfig{
					RoutingMode:              direct.PtrTo("REGIONAL"),
					BgpBestPathSelectionMode: direct.PtrTo("STANDARD"),
				},
			},
			wantDiff:    true,
			diffFieldID: "routing_config",
		},
		{
			name: "explicitly specified LEGACY when live is STANDARD detects diff",
			actual: &computepb.Network{
				Name: direct.PtrTo("test-net"),
				RoutingConfig: &computepb.NetworkRoutingConfig{
					RoutingMode:              direct.PtrTo("REGIONAL"),
					BgpBestPathSelectionMode: direct.PtrTo("STANDARD"),
				},
			},
			desired: &computepb.Network{
				Name: direct.PtrTo("test-net"),
				RoutingConfig: &computepb.NetworkRoutingConfig{
					RoutingMode:              direct.PtrTo("REGIONAL"),
					BgpBestPathSelectionMode: direct.PtrTo("LEGACY"),
				},
			},
			wantDiff:    true,
			diffFieldID: "routing_config",
		},
		{
			name: "both omitted when live is default LEGACY has no diff",
			actual: &computepb.Network{
				Name: direct.PtrTo("test-net"),
				RoutingConfig: &computepb.NetworkRoutingConfig{
					RoutingMode:              direct.PtrTo("REGIONAL"),
					BgpBestPathSelectionMode: direct.PtrTo("LEGACY"),
				},
			},
			desired: &computepb.Network{
				Name: direct.PtrTo("test-net"),
			},
			wantDiff: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			diff, err := compareNetwork(ctx, tc.actual, tc.desired)
			if err != nil {
				t.Fatalf("compareNetwork failed: %v", err)
			}
			hasDiff := diff.HasDiff()
			if hasDiff != tc.wantDiff {
				t.Fatalf("compareNetwork diff presence got %v, want %v; diffs: %+v", hasDiff, tc.wantDiff, diff.Fields)
			}
			if tc.wantDiff && tc.diffFieldID != "" {
				found := false
				for _, f := range diff.Fields {
					if f.ID == tc.diffFieldID {
						found = true
						break
					}
				}
				if !found {
					t.Errorf("expected diff on field %s, but got fields: %+v", tc.diffFieldID, diff.Fields)
				}
			}
		})
	}
}
