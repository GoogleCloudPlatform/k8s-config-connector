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
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/compute/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
)

func TestCompareComputeRoute(t *testing.T) {
	ctx := context.Background()
	id := &krm.ComputeRouteIdentity{
		Project: "test-project",
		Route:   "test-route",
	}

	testCases := []struct {
		name        string
		actual      *computepb.Route
		desired     *computepb.Route
		wantDiff    bool
		diffSummary string
	}{
		{
			name: "identical routes",
			actual: &computepb.Route{
				Name:      direct.PtrTo("test-route"),
				DestRange: direct.PtrTo("0.0.0.0/0"),
				Network:   direct.PtrTo("https://www.googleapis.com/compute/v1/projects/test-project/global/networks/test-net"),
				Priority:  direct.PtrTo[uint32](100),
				NextHopIp: direct.PtrTo("10.132.1.5"),
			},
			desired: &computepb.Route{
				Name:      direct.PtrTo("test-route"),
				DestRange: direct.PtrTo("0.0.0.0/0"),
				Network:   direct.PtrTo("projects/test-project/global/networks/test-net"),
				Priority:  direct.PtrTo[uint32](100),
				NextHopIp: direct.PtrTo("10.132.1.5"),
			},
			wantDiff: false,
		},
		{
			name: "network URL full vs relative matches",
			actual: &computepb.Route{
				Name:      direct.PtrTo("test-route"),
				DestRange: direct.PtrTo("10.0.0.0/16"),
				Network:   direct.PtrTo("https://compute.googleapis.com/compute/v1/projects/test-project/global/networks/default"),
				Priority:  direct.PtrTo[uint32](1000),
				NextHopIp: direct.PtrTo("10.0.0.1"),
			},
			desired: &computepb.Route{
				Name:      direct.PtrTo("test-route"),
				DestRange: direct.PtrTo("10.0.0.0/16"),
				Network:   direct.PtrTo("projects/test-project/global/networks/default"),
				Priority:  nil, // default is 1000
				NextHopIp: direct.PtrTo("10.0.0.1"),
			},
			wantDiff: false,
		},
		{
			name: "nextHopGateway default internet gateway normalization",
			actual: &computepb.Route{
				Name:           direct.PtrTo("test-route"),
				DestRange:      direct.PtrTo("0.0.0.0/0"),
				Network:        direct.PtrTo("https://www.googleapis.com/compute/v1/projects/test-project/global/networks/default"),
				NextHopGateway: direct.PtrTo("https://www.googleapis.com/compute/v1/projects/test-project/global/gateways/default-internet-gateway"),
				Priority:       direct.PtrTo[uint32](1000),
			},
			desired: &computepb.Route{
				Name:           direct.PtrTo("test-route"),
				DestRange:      direct.PtrTo("0.0.0.0/0"),
				Network:        direct.PtrTo("projects/test-project/global/networks/default"),
				NextHopGateway: direct.PtrTo("default-internet-gateway"),
				Priority:       direct.PtrTo[uint32](1000),
			},
			wantDiff: false,
		},
		{
			name: "nextHopIlb full URL vs relative path",
			actual: &computepb.Route{
				Name:       direct.PtrTo("test-route"),
				DestRange:  direct.PtrTo("192.168.0.0/24"),
				Network:    direct.PtrTo("projects/test-project/global/networks/default"),
				NextHopIlb: direct.PtrTo("https://www.googleapis.com/compute/v1/projects/test-project/regions/us-central1/forwardingRules/test-ilb"),
				Priority:   direct.PtrTo[uint32](1000),
			},
			desired: &computepb.Route{
				Name:       direct.PtrTo("test-route"),
				DestRange:  direct.PtrTo("192.168.0.0/24"),
				Network:    direct.PtrTo("projects/test-project/global/networks/default"),
				NextHopIlb: direct.PtrTo("projects/test-project/regions/us-central1/forwardingRules/test-ilb"),
				Priority:   nil,
			},
			wantDiff: false,
		},
		{
			name: "destRange different detects diff",
			actual: &computepb.Route{
				Name:      direct.PtrTo("test-route"),
				DestRange: direct.PtrTo("10.0.0.0/16"),
				Network:   direct.PtrTo("projects/test-project/global/networks/default"),
				Priority:  direct.PtrTo[uint32](1000),
			},
			desired: &computepb.Route{
				Name:      direct.PtrTo("test-route"),
				DestRange: direct.PtrTo("10.1.0.0/16"),
				Network:   direct.PtrTo("projects/test-project/global/networks/default"),
				Priority:  direct.PtrTo[uint32](1000),
			},
			wantDiff: true,
		},
		{
			name: "priority different detects diff",
			actual: &computepb.Route{
				Name:      direct.PtrTo("test-route"),
				DestRange: direct.PtrTo("10.0.0.0/16"),
				Network:   direct.PtrTo("projects/test-project/global/networks/default"),
				Priority:  direct.PtrTo[uint32](100),
			},
			desired: &computepb.Route{
				Name:      direct.PtrTo("test-route"),
				DestRange: direct.PtrTo("10.0.0.0/16"),
				Network:   direct.PtrTo("projects/test-project/global/networks/default"),
				Priority:  direct.PtrTo[uint32](200),
			},
			wantDiff: true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			diffs, _, err := compareComputeRoute(ctx, tc.actual, tc.desired, id)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			hasDiff := diffs.HasDiff()
			if hasDiff != tc.wantDiff {
				t.Errorf("HasDiff() = %v, want %v; diffs: %+v", hasDiff, tc.wantDiff, diffs)
			}
		})
	}
}
