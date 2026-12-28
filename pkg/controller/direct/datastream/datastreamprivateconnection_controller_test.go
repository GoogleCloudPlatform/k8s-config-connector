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

package datastream

import (
	"reflect"
	"testing"

	pb "cloud.google.com/go/datastream/apiv1/datastreampb"
	computerefs "github.com/GoogleCloudPlatform/k8s-config-connector/apis/compute/refs"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/datastream/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/google/go-cmp/cmp"
	"google.golang.org/protobuf/proto"
)

func TestPrivateConnection_FindDiffs(t *testing.T) {
	tests := []struct {
		name          string
		desiredSpec   krm.DatastreamPrivateConnectionSpec
		actual        *pb.PrivateConnection
		roundTripMock bool
		wantPaths     []string
	}{
		{
			name: "identical values with unmarshaled actual should have no diffs",
			desiredSpec: krm.DatastreamPrivateConnectionSpec{
				DisplayName: direct.LazyPtr("test-pc"),
				Labels: map[string]string{
					"env": "test",
				},
				VPCPeeringConfig: &krm.VpcPeeringConfig{
					NetworkRef: &computerefs.ComputeNetworkRef{
						External: "projects/test-project/global/networks/test-net",
					},
					Subnet: direct.LazyPtr("10.0.0.0/29"),
				},
			},
			actual: &pb.PrivateConnection{
				DisplayName: "test-pc",
				Labels: map[string]string{
					"env": "test",
				},
				VpcPeeringConfig: &pb.VpcPeeringConfig{
					Vpc:    "projects/test-project/global/networks/test-net",
					Subnet: "10.0.0.0/29",
				},
			},
			roundTripMock: true,
			wantPaths:     []string{},
		},
		{
			name: "diff in display_name",
			desiredSpec: krm.DatastreamPrivateConnectionSpec{
				DisplayName: direct.LazyPtr("new-display-name"),
			},
			actual: &pb.PrivateConnection{
				DisplayName: "old-display-name",
			},
			wantPaths: []string{"display_name"},
		},
		{
			name: "diff in labels",
			desiredSpec: krm.DatastreamPrivateConnectionSpec{
				Labels: map[string]string{
					"env": "prod",
				},
			},
			actual: &pb.PrivateConnection{
				Labels: map[string]string{
					"env": "staging",
				},
			},
			wantPaths: []string{"labels"},
		},
		{
			name: "diff in vpc_peering_config vpc",
			desiredSpec: krm.DatastreamPrivateConnectionSpec{
				VPCPeeringConfig: &krm.VpcPeeringConfig{
					NetworkRef: &computerefs.ComputeNetworkRef{
						External: "projects/test-project/global/networks/net-new",
					},
					Subnet: direct.LazyPtr("10.0.0.0/29"),
				},
			},
			actual: &pb.PrivateConnection{
				VpcPeeringConfig: &pb.VpcPeeringConfig{
					Vpc:    "projects/test-project/global/networks/net-old",
					Subnet: "10.0.0.0/29",
				},
			},
			wantPaths: []string{"vpc_peering_config"},
		},
		{
			name: "diff in vpc_peering_config subnet",
			desiredSpec: krm.DatastreamPrivateConnectionSpec{
				VPCPeeringConfig: &krm.VpcPeeringConfig{
					NetworkRef: &computerefs.ComputeNetworkRef{
						External: "projects/test-project/global/networks/net-1",
					},
					Subnet: direct.LazyPtr("10.0.0.0/29"),
				},
			},
			actual: &pb.PrivateConnection{
				VpcPeeringConfig: &pb.VpcPeeringConfig{
					Vpc:    "projects/test-project/global/networks/net-1",
					Subnet: "10.0.1.0/29",
				},
			},
			wantPaths: []string{"vpc_peering_config"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			actual := tc.actual
			if tc.roundTripMock {
				// Marshal and unmarshal actual to populate internal protobuf fields (sizeCache/state)
				data, err := proto.Marshal(tc.actual)
				if err != nil {
					t.Fatalf("proto.Marshal failed: %v", err)
				}
				actual = &pb.PrivateConnection{}
				if err := proto.Unmarshal(data, actual); err != nil {
					t.Fatalf("proto.Unmarshal failed: %v", err)
				}
			}

			adapter := &PrivateConnectionAdapter{
				desired: &krm.DatastreamPrivateConnection{
					Spec: tc.desiredSpec,
				},
				actual: actual,
			}

			mapCtx := &direct.MapContext{}
			resource := DatastreamPrivateConnectionSpec_ToProto(mapCtx, &adapter.desired.Spec)
			if mapCtx.Err() != nil {
				t.Fatalf("Spec_ToProto failed: %v", mapCtx.Err())
			}

			if tc.roundTripMock && len(tc.wantPaths) == 0 {
				// Marshal actual to populate sizeCache on actual.VpcPeeringConfig
				if _, err := proto.Marshal(actual); err != nil {
					t.Fatalf("proto.Marshal failed: %v", err)
				}
				// Assert that reflect.DeepEqual fails due to unexported protobuf internal state (sizeCache)
				if reflect.DeepEqual(resource.VpcPeeringConfig, actual.VpcPeeringConfig) {
					t.Errorf("expected reflect.DeepEqual to fail due to sizeCache mismatch, but it matched")
				}
				// Verify proto.Equal succeeds
				if !proto.Equal(resource.VpcPeeringConfig, actual.VpcPeeringConfig) {
					t.Errorf("expected proto.Equal to succeed, but it failed")
				}
			}

			paths := adapter.findDiffs(resource, nil)
			if diff := cmp.Diff(tc.wantPaths, paths); diff != "" {
				t.Errorf("findDiffs mismatch (-want +got):\n%s", diff)
			}
		})
	}
}
