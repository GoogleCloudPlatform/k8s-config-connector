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

package networkmanagement

import (
	"strings"
	"testing"

	pb "cloud.google.com/go/networkmanagement/apiv1/networkmanagementpb"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/networkmanagement/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	"k8s.io/apimachinery/pkg/util/sets"
)

func TestConnectivityTestDiff(t *testing.T) {
	tests := []struct {
		name         string
		spec         krm.NetworkManagementConnectivityTestSpec
		actual       *pb.ConnectivityTest
		wantDiffCols []string
	}{
		{
			name: "omitted protocol matches actual defaulted TCP and ignores output-only fields",
			spec: krm.NetworkManagementConnectivityTestSpec{
				Description: direct.PtrTo("test description"),
				Source: &krm.Endpoint{
					IPAddress: direct.PtrTo("10.0.0.1"),
				},
				Destination: &krm.Endpoint{
					IPAddress: direct.PtrTo("10.0.0.2"),
				},
			},
			actual: &pb.ConnectivityTest{
				Name:        "projects/test-project/locations/global/connectivityTests/test-test",
				Description: "test description",
				Source: &pb.Endpoint{
					IpAddress: "10.0.0.1",
				},
				Destination: &pb.Endpoint{
					IpAddress: "10.0.0.2",
				},
				Protocol: "TCP",
				ReachabilityDetails: &pb.ReachabilityDetails{
					Result: pb.ReachabilityDetails_UNDETERMINED,
				},
			},
			wantDiffCols: nil,
		},
		{
			name: "protocol change is detected",
			spec: krm.NetworkManagementConnectivityTestSpec{
				Description: direct.PtrTo("test description"),
				Protocol:    direct.PtrTo("UDP"),
				Source: &krm.Endpoint{
					IPAddress: direct.PtrTo("10.0.0.1"),
				},
				Destination: &krm.Endpoint{
					IPAddress: direct.PtrTo("10.0.0.2"),
				},
			},
			actual: &pb.ConnectivityTest{
				Name:        "projects/test-project/locations/global/connectivityTests/test-test",
				Description: "test description",
				Source: &pb.Endpoint{
					IpAddress: "10.0.0.1",
				},
				Destination: &pb.Endpoint{
					IpAddress: "10.0.0.2",
				},
				Protocol: "TCP",
			},
			wantDiffCols: []string{"protocol"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			mapCtx := &direct.MapContext{}
			resource := NetworkManagementConnectivityTestSpec_ToProto(mapCtx, &tc.spec)
			if mapCtx.Err() != nil {
				t.Fatalf("unexpected error converting spec to proto: %v", mapCtx.Err())
			}
			resource.Name = tc.actual.Name

			if tc.spec.Protocol == nil && tc.actual != nil {
				resource.Protocol = tc.actual.Protocol
			}

			paths, err := common.CompareProtoMessage(resource, tc.actual, common.BasicDiff)
			if err != nil {
				t.Fatalf("unexpected error comparing proto: %v", err)
			}

			topLevelFieldPaths := sets.New[string]()
			for path := range paths {
				tokens := strings.Split(path, ".")
				topLevelFieldPaths.Insert(tokens[0])
			}
			topLevelFieldPaths.Delete(
				"display_name",
				"create_time",
				"update_time",
				"reachability_details",
				"probing_details",
				"return_reachability_details",
			)

			got := sets.List(topLevelFieldPaths)
			want := tc.wantDiffCols
			if len(got) != len(want) {
				t.Fatalf("unexpected diff fields: got %v, want %v", got, want)
			}
			for i := range got {
				if got[i] != want[i] {
					t.Fatalf("unexpected diff fields at %d: got %v, want %v", i, got, want)
				}
			}
		})
	}
}
