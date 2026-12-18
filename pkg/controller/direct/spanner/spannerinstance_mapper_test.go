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

package spanner

import (
	"testing"

	pb "cloud.google.com/go/spanner/admin/instance/apiv1/instancepb"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/spanner/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/google/go-cmp/cmp"
	"google.golang.org/protobuf/testing/protocmp"
)

func TestAutoscalingConfigRoundtrip(t *testing.T) {
	tests := []struct {
		name      string
		in        *krm.AutoscalingConfig
		wantProto *pb.AutoscalingConfig
		wantKRM   *krm.AutoscalingConfig
	}{
		{
			name: "totalCPUUtilizationPercent paired with highPriorityCpuUtilizationPercent and storageUtilizationPercent",
			in: &krm.AutoscalingConfig{
				AutoscalingLimits: &krm.AutoscalingConfig_AutoscalingLimits{
					MinNodes: direct.PtrTo(int32(1)),
					MaxNodes: direct.PtrTo(int32(3)),
				},
				AutoscalingTargets: &krm.AutoscalingConfig_AutoscalingTargets{
					HighPriorityCpuUtilizationPercent: direct.PtrTo(int32(65)),
					TotalCPUUtilizationPercent:        direct.PtrTo(int32(75)),
					StorageUtilizationPercent:         direct.PtrTo(int32(80)),
				},
			},
			wantProto: &pb.AutoscalingConfig{
				AutoscalingLimits: &pb.AutoscalingConfig_AutoscalingLimits{
					MinLimit: &pb.AutoscalingConfig_AutoscalingLimits_MinNodes{MinNodes: 1},
					MaxLimit: &pb.AutoscalingConfig_AutoscalingLimits_MaxNodes{MaxNodes: 3},
				},
				AutoscalingTargets: &pb.AutoscalingConfig_AutoscalingTargets{
					HighPriorityCpuUtilizationPercent: 65,
					TotalCpuUtilizationPercent:        75,
					StorageUtilizationPercent:         80,
				},
			},
		},
		{
			name: "totalCPUUtilizationPercent alone without highPriorityCpuUtilizationPercent",
			in: &krm.AutoscalingConfig{
				AutoscalingLimits: &krm.AutoscalingConfig_AutoscalingLimits{
					MinProcessingUnits: direct.PtrTo(int32(1000)),
					MaxProcessingUnits: direct.PtrTo(int32(4000)),
				},
				AutoscalingTargets: &krm.AutoscalingConfig_AutoscalingTargets{
					TotalCPUUtilizationPercent: direct.PtrTo(int32(75)),
					StorageUtilizationPercent:  direct.PtrTo(int32(80)),
				},
			},
			wantProto: &pb.AutoscalingConfig{
				AutoscalingLimits: &pb.AutoscalingConfig_AutoscalingLimits{
					MinLimit: &pb.AutoscalingConfig_AutoscalingLimits_MinProcessingUnits{MinProcessingUnits: 1000},
					MaxLimit: &pb.AutoscalingConfig_AutoscalingLimits_MaxProcessingUnits{MaxProcessingUnits: 4000},
				},
				AutoscalingTargets: &pb.AutoscalingConfig_AutoscalingTargets{
					HighPriorityCpuUtilizationPercent: 0,
					TotalCpuUtilizationPercent:        75,
					StorageUtilizationPercent:         80,
				},
			},
		},
		{
			name: "totalCPUUtilizationPercent omitted skips total CPU scaling",
			in: &krm.AutoscalingConfig{
				AutoscalingLimits: &krm.AutoscalingConfig_AutoscalingLimits{
					MinNodes: direct.PtrTo(int32(1)),
					MaxNodes: direct.PtrTo(int32(2)),
				},
				AutoscalingTargets: &krm.AutoscalingConfig_AutoscalingTargets{
					HighPriorityCpuUtilizationPercent: direct.PtrTo(int32(65)),
					StorageUtilizationPercent:         direct.PtrTo(int32(80)),
				},
			},
			wantProto: &pb.AutoscalingConfig{
				AutoscalingLimits: &pb.AutoscalingConfig_AutoscalingLimits{
					MinLimit: &pb.AutoscalingConfig_AutoscalingLimits_MinNodes{MinNodes: 1},
					MaxLimit: &pb.AutoscalingConfig_AutoscalingLimits_MaxNodes{MaxNodes: 2},
				},
				AutoscalingTargets: &pb.AutoscalingConfig_AutoscalingTargets{
					HighPriorityCpuUtilizationPercent: 65,
					TotalCpuUtilizationPercent:        0,
					StorageUtilizationPercent:         80,
				},
			},
		},
		{
			name: "totalCPUUtilizationPercent set to zero skips total CPU scaling and maps back to nil",
			in: &krm.AutoscalingConfig{
				AutoscalingLimits: &krm.AutoscalingConfig_AutoscalingLimits{
					MinNodes: direct.PtrTo(int32(1)),
					MaxNodes: direct.PtrTo(int32(2)),
				},
				AutoscalingTargets: &krm.AutoscalingConfig_AutoscalingTargets{
					HighPriorityCpuUtilizationPercent: direct.PtrTo(int32(65)),
					TotalCPUUtilizationPercent:        direct.PtrTo(int32(0)),
					StorageUtilizationPercent:         direct.PtrTo(int32(80)),
				},
			},
			wantProto: &pb.AutoscalingConfig{
				AutoscalingLimits: &pb.AutoscalingConfig_AutoscalingLimits{
					MinLimit: &pb.AutoscalingConfig_AutoscalingLimits_MinNodes{MinNodes: 1},
					MaxLimit: &pb.AutoscalingConfig_AutoscalingLimits_MaxNodes{MaxNodes: 2},
				},
				AutoscalingTargets: &pb.AutoscalingConfig_AutoscalingTargets{
					HighPriorityCpuUtilizationPercent: 65,
					TotalCpuUtilizationPercent:        0,
					StorageUtilizationPercent:         80,
				},
			},
			wantKRM: &krm.AutoscalingConfig{
				AutoscalingLimits: &krm.AutoscalingConfig_AutoscalingLimits{
					MinNodes: direct.PtrTo(int32(1)),
					MaxNodes: direct.PtrTo(int32(2)),
				},
				AutoscalingTargets: &krm.AutoscalingConfig_AutoscalingTargets{
					HighPriorityCpuUtilizationPercent: direct.PtrTo(int32(65)),
					StorageUtilizationPercent:         direct.PtrTo(int32(80)),
				},
			},
		},
		{
			name: "asymmetricAutoscalingOptions with node limits, PU limits, target overrides, and disable toggles",
			in: &krm.AutoscalingConfig{
				AutoscalingLimits: &krm.AutoscalingConfig_AutoscalingLimits{
					MinNodes: direct.PtrTo(int32(1)),
					MaxNodes: direct.PtrTo(int32(2)),
				},
				AutoscalingTargets: &krm.AutoscalingConfig_AutoscalingTargets{
					HighPriorityCpuUtilizationPercent: direct.PtrTo(int32(65)),
					TotalCPUUtilizationPercent:        direct.PtrTo(int32(75)),
					StorageUtilizationPercent:         direct.PtrTo(int32(80)),
				},
				AsymmetricAutoscalingOptions: []krm.AutoscalingConfig_AsymmetricAutoscalingOption{
					{
						ReplicaSelection: &krm.ReplicaSelection{
							Location: direct.PtrTo("us-west1"),
						},
						Overrides: &krm.AutoscalingConfig_AsymmetricAutoscalingOption_AutoscalingConfigOverrides{
							AutoscalingLimits: &krm.AutoscalingConfig_AutoscalingLimits{
								MinNodes: direct.PtrTo(int32(1)),
								MaxNodes: direct.PtrTo(int32(3)),
							},
							AutoscalingTargetTotalCPUUtilizationPercent: direct.PtrTo(int32(70)),
							DisableHighPriorityCPUAutoscaling:           direct.PtrTo(true),
						},
					},
					{
						ReplicaSelection: &krm.ReplicaSelection{
							Location: direct.PtrTo("us-west2"),
						},
						Overrides: &krm.AutoscalingConfig_AsymmetricAutoscalingOption_AutoscalingConfigOverrides{
							AutoscalingLimits: &krm.AutoscalingConfig_AutoscalingLimits{
								MinProcessingUnits: direct.PtrTo(int32(2000)),
								MaxProcessingUnits: direct.PtrTo(int32(4000)),
							},
							AutoscalingTargetHighPriorityCPUUtilizationPercent: direct.PtrTo(int32(72)),
							DisableTotalCPUAutoscaling:                         direct.PtrTo(true),
						},
					},
				},
			},
			wantProto: &pb.AutoscalingConfig{
				AutoscalingLimits: &pb.AutoscalingConfig_AutoscalingLimits{
					MinLimit: &pb.AutoscalingConfig_AutoscalingLimits_MinNodes{MinNodes: 1},
					MaxLimit: &pb.AutoscalingConfig_AutoscalingLimits_MaxNodes{MaxNodes: 2},
				},
				AutoscalingTargets: &pb.AutoscalingConfig_AutoscalingTargets{
					HighPriorityCpuUtilizationPercent: 65,
					TotalCpuUtilizationPercent:        75,
					StorageUtilizationPercent:         80,
				},
				AsymmetricAutoscalingOptions: []*pb.AutoscalingConfig_AsymmetricAutoscalingOption{
					{
						ReplicaSelection: &pb.ReplicaSelection{Location: "us-west1"},
						Overrides: &pb.AutoscalingConfig_AsymmetricAutoscalingOption_AutoscalingConfigOverrides{
							AutoscalingLimits: &pb.AutoscalingConfig_AutoscalingLimits{
								MinLimit: &pb.AutoscalingConfig_AutoscalingLimits_MinNodes{MinNodes: 1},
								MaxLimit: &pb.AutoscalingConfig_AutoscalingLimits_MaxNodes{MaxNodes: 3},
							},
							AutoscalingTargetTotalCpuUtilizationPercent: 70,
							DisableHighPriorityCpuAutoscaling:           true,
						},
					},
					{
						ReplicaSelection: &pb.ReplicaSelection{Location: "us-west2"},
						Overrides: &pb.AutoscalingConfig_AsymmetricAutoscalingOption_AutoscalingConfigOverrides{
							AutoscalingLimits: &pb.AutoscalingConfig_AutoscalingLimits{
								MinLimit: &pb.AutoscalingConfig_AutoscalingLimits_MinProcessingUnits{MinProcessingUnits: 2000},
								MaxLimit: &pb.AutoscalingConfig_AutoscalingLimits_MaxProcessingUnits{MaxProcessingUnits: 4000},
							},
							AutoscalingTargetHighPriorityCpuUtilizationPercent: 72,
							DisableTotalCpuAutoscaling:                         true,
						},
					},
				},
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			mapCtx := &direct.MapContext{}
			gotProto := AutoscalingConfig_ToProto(mapCtx, tc.in)
			if mapCtx.Err() != nil {
				t.Fatalf("AutoscalingConfig_ToProto() unexpected error: %v", mapCtx.Err())
			}
			if diff := cmp.Diff(tc.wantProto, gotProto, protocmp.Transform()); diff != "" {
				t.Errorf("AutoscalingConfig_ToProto() mismatch (-want +got):\n%s", diff)
			}

			gotKRM := AutoscalingConfig_FromProto(mapCtx, gotProto)
			if mapCtx.Err() != nil {
				t.Fatalf("AutoscalingConfig_FromProto() unexpected error: %v", mapCtx.Err())
			}
			wantKRM := tc.wantKRM
			if wantKRM == nil {
				wantKRM = tc.in
			}
			if diff := cmp.Diff(wantKRM, gotKRM); diff != "" {
				t.Errorf("AutoscalingConfig_FromProto() mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestSpannerInstanceSpecInstanceTypeRoundtrip(t *testing.T) {
	const configPrefix = "projects/test-project/instanceConfigs/"

	tests := []struct {
		name             string
		instanceType     *string
		wantProtoType    pb.Instance_InstanceType
		wantRoundtrip    *string
		wantToProtoError bool
	}{
		{
			name:          "PROVISIONED roundtrips cleanly",
			instanceType:  direct.PtrTo("PROVISIONED"),
			wantProtoType: pb.Instance_PROVISIONED,
			wantRoundtrip: direct.PtrTo("PROVISIONED"),
		},
		{
			name:          "FREE_INSTANCE roundtrips cleanly",
			instanceType:  direct.PtrTo("FREE_INSTANCE"),
			wantProtoType: pb.Instance_FREE_INSTANCE,
			wantRoundtrip: direct.PtrTo("FREE_INSTANCE"),
		},
		{
			name:          "nil instanceType maps to INSTANCE_TYPE_UNSPECIFIED and back to nil",
			instanceType:  nil,
			wantProtoType: pb.Instance_INSTANCE_TYPE_UNSPECIFIED,
			wantRoundtrip: nil,
		},
		{
			name:             "invalid instanceType records error on MapContext",
			instanceType:     direct.PtrTo("INVALID_INSTANCE_TYPE"),
			wantToProtoError: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			in := &krm.SpannerInstanceSpec{
				Config:       "regional-us-central1",
				DisplayName:  "Test Instance",
				InstanceType: tc.instanceType,
			}

			mapCtx := &direct.MapContext{}
			gotProto := SpannerInstanceSpec_ToProto(mapCtx, in, configPrefix)
			if tc.wantToProtoError {
				if mapCtx.Err() == nil {
					t.Fatalf("SpannerInstanceSpec_ToProto() expected error for invalid instanceType %q, got nil", direct.ValueOf(tc.instanceType))
				}
				return
			}
			if mapCtx.Err() != nil {
				t.Fatalf("SpannerInstanceSpec_ToProto() unexpected error: %v", mapCtx.Err())
			}
			if gotProto.InstanceType != tc.wantProtoType {
				t.Errorf("got proto InstanceType = %v, want %v", gotProto.InstanceType, tc.wantProtoType)
			}

			gotKRM := SpannerInstanceSpec_FromProto(mapCtx, gotProto, configPrefix)
			if mapCtx.Err() != nil {
				t.Fatalf("SpannerInstanceSpec_FromProto() unexpected error: %v", mapCtx.Err())
			}
			if diff := cmp.Diff(tc.wantRoundtrip, gotKRM.InstanceType); diff != "" {
				t.Errorf("SpannerInstanceSpec_FromProto() InstanceType mismatch (-want +got):\n%s", diff)
			}
		})
	}
}
