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

package dataproc

import (
	"context"
	"testing"

	pb "cloud.google.com/go/dataproc/v2/apiv1/dataprocpb"
	"google.golang.org/protobuf/types/known/durationpb"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/dataproc/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
)

func TestCompareDataprocAutoscalingPolicy(t *testing.T) {
	ctx := context.Background()

	tests := []struct {
		name     string
		actual   *pb.AutoscalingPolicy
		desired  *pb.AutoscalingPolicy
		wantDiff bool
	}{
		{
			name: "identical policy",
			actual: &pb.AutoscalingPolicy{
				Id:   "test-policy",
				Name: "projects/test-project/regions/us-central1/autoscalingPolicies/test-policy",
				Algorithm: &pb.AutoscalingPolicy_BasicAlgorithm{
					BasicAlgorithm: &pb.BasicAutoscalingAlgorithm{
						CooldownPeriod: &durationpb.Duration{Seconds: 120},
						Config: &pb.BasicAutoscalingAlgorithm_YarnConfig{
							YarnConfig: &pb.BasicYarnAutoscalingConfig{
								GracefulDecommissionTimeout: &durationpb.Duration{Seconds: 3600},
								ScaleUpFactor:               0.5,
								ScaleDownFactor:             0.5,
							},
						},
					},
				},
				WorkerConfig: &pb.InstanceGroupAutoscalingPolicyConfig{
					MinInstances: 2,
					MaxInstances: 10,
					Weight:       1,
				},
				SecondaryWorkerConfig: &pb.InstanceGroupAutoscalingPolicyConfig{
					MinInstances: 0,
					MaxInstances: 5,
					Weight:       1,
				},
			},
			desired: &pb.AutoscalingPolicy{
				Id:   "test-policy",
				Name: "projects/test-project/regions/us-central1/autoscalingPolicies/test-policy",
				Algorithm: &pb.AutoscalingPolicy_BasicAlgorithm{
					BasicAlgorithm: &pb.BasicAutoscalingAlgorithm{
						CooldownPeriod: &durationpb.Duration{Seconds: 120},
						Config: &pb.BasicAutoscalingAlgorithm_YarnConfig{
							YarnConfig: &pb.BasicYarnAutoscalingConfig{
								GracefulDecommissionTimeout: &durationpb.Duration{Seconds: 3600},
								ScaleUpFactor:               0.5,
								ScaleDownFactor:             0.5,
							},
						},
					},
				},
				WorkerConfig: &pb.InstanceGroupAutoscalingPolicyConfig{
					MinInstances: 2,
					MaxInstances: 10,
					Weight:       1,
				},
				SecondaryWorkerConfig: &pb.InstanceGroupAutoscalingPolicyConfig{
					MinInstances: 0,
					MaxInstances: 5,
					Weight:       1,
				},
			},
			wantDiff: false,
		},
		{
			name: "actual has non-spec server fields (labels)",
			actual: &pb.AutoscalingPolicy{
				Id:     "test-policy",
				Name:   "projects/test-project/regions/us-central1/autoscalingPolicies/test-policy",
				Labels: map[string]string{"server-label": "value"},
				WorkerConfig: &pb.InstanceGroupAutoscalingPolicyConfig{
					MinInstances: 2,
					MaxInstances: 10,
					Weight:       1,
				},
			},
			desired: &pb.AutoscalingPolicy{
				Id:   "test-policy",
				Name: "projects/test-project/regions/us-central1/autoscalingPolicies/test-policy",
				WorkerConfig: &pb.InstanceGroupAutoscalingPolicyConfig{
					MinInstances: 2,
					MaxInstances: 10,
					Weight:       1,
				},
			},
			wantDiff: false,
		},
		{
			name: "worker config changed",
			actual: &pb.AutoscalingPolicy{
				Id:   "test-policy",
				Name: "projects/test-project/regions/us-central1/autoscalingPolicies/test-policy",
				WorkerConfig: &pb.InstanceGroupAutoscalingPolicyConfig{
					MinInstances: 2,
					MaxInstances: 10,
					Weight:       1,
				},
			},
			desired: &pb.AutoscalingPolicy{
				Id:   "test-policy",
				Name: "projects/test-project/regions/us-central1/autoscalingPolicies/test-policy",
				WorkerConfig: &pb.InstanceGroupAutoscalingPolicyConfig{
					MinInstances: 4,
					MaxInstances: 20,
					Weight:       1,
				},
			},
			wantDiff: true,
		},
		{
			name: "secondary worker config changed",
			actual: &pb.AutoscalingPolicy{
				Id:   "test-policy",
				Name: "projects/test-project/regions/us-central1/autoscalingPolicies/test-policy",
				SecondaryWorkerConfig: &pb.InstanceGroupAutoscalingPolicyConfig{
					MinInstances: 0,
					MaxInstances: 5,
					Weight:       1,
				},
			},
			desired: &pb.AutoscalingPolicy{
				Id:   "test-policy",
				Name: "projects/test-project/regions/us-central1/autoscalingPolicies/test-policy",
				SecondaryWorkerConfig: &pb.InstanceGroupAutoscalingPolicyConfig{
					MinInstances: 1,
					MaxInstances: 10,
					Weight:       2,
				},
			},
			wantDiff: true,
		},
		{
			name: "algorithm changed",
			actual: &pb.AutoscalingPolicy{
				Id:   "test-policy",
				Name: "projects/test-project/regions/us-central1/autoscalingPolicies/test-policy",
				Algorithm: &pb.AutoscalingPolicy_BasicAlgorithm{
					BasicAlgorithm: &pb.BasicAutoscalingAlgorithm{
						CooldownPeriod: &durationpb.Duration{Seconds: 120},
					},
				},
			},
			desired: &pb.AutoscalingPolicy{
				Id:   "test-policy",
				Name: "projects/test-project/regions/us-central1/autoscalingPolicies/test-policy",
				Algorithm: &pb.AutoscalingPolicy_BasicAlgorithm{
					BasicAlgorithm: &pb.BasicAutoscalingAlgorithm{
						CooldownPeriod: &durationpb.Duration{Seconds: 300},
					},
				},
			},
			wantDiff: true,
		},
		{
			name: "actual has server defaults unset in desired (cooldown_period, min_instances, weight)",
			actual: &pb.AutoscalingPolicy{
				Id:   "test-policy",
				Name: "projects/test-project/regions/us-central1/autoscalingPolicies/test-policy",
				Algorithm: &pb.AutoscalingPolicy_BasicAlgorithm{
					BasicAlgorithm: &pb.BasicAutoscalingAlgorithm{
						CooldownPeriod: &durationpb.Duration{Seconds: 120},
						Config: &pb.BasicAutoscalingAlgorithm_YarnConfig{
							YarnConfig: &pb.BasicYarnAutoscalingConfig{
								GracefulDecommissionTimeout: &durationpb.Duration{Seconds: 120},
								ScaleDownFactor:             0.5,
								ScaleUpFactor:               0.4,
							},
						},
					},
				},
				WorkerConfig: &pb.InstanceGroupAutoscalingPolicyConfig{
					MinInstances: 2,
					MaxInstances: 2,
					Weight:       1,
				},
				SecondaryWorkerConfig: &pb.InstanceGroupAutoscalingPolicyConfig{
					MinInstances: 0,
					MaxInstances: 3,
					Weight:       1,
				},
			},
			desired: &pb.AutoscalingPolicy{
				Id:   "test-policy",
				Name: "projects/test-project/regions/us-central1/autoscalingPolicies/test-policy",
				Algorithm: &pb.AutoscalingPolicy_BasicAlgorithm{
					BasicAlgorithm: &pb.BasicAutoscalingAlgorithm{
						Config: &pb.BasicAutoscalingAlgorithm_YarnConfig{
							YarnConfig: &pb.BasicYarnAutoscalingConfig{
								GracefulDecommissionTimeout: &durationpb.Duration{Seconds: 120},
								ScaleDownFactor:             0.5,
								ScaleUpFactor:               0.4,
							},
						},
					},
				},
				WorkerConfig: &pb.InstanceGroupAutoscalingPolicyConfig{
					MaxInstances: 2,
				},
				SecondaryWorkerConfig: &pb.InstanceGroupAutoscalingPolicyConfig{
					MaxInstances: 3,
				},
			},
			wantDiff: false,
		},
		{
			name: "scaleDownFactor updated from non-zero to 0",
			actual: &pb.AutoscalingPolicy{
				Id:   "test-policy",
				Name: "projects/test-project/regions/us-central1/autoscalingPolicies/test-policy",
				Algorithm: &pb.AutoscalingPolicy_BasicAlgorithm{
					BasicAlgorithm: &pb.BasicAutoscalingAlgorithm{
						CooldownPeriod: &durationpb.Duration{Seconds: 120},
						Config: &pb.BasicAutoscalingAlgorithm_YarnConfig{
							YarnConfig: &pb.BasicYarnAutoscalingConfig{
								GracefulDecommissionTimeout: &durationpb.Duration{Seconds: 3600},
								ScaleUpFactor:               0.5,
								ScaleDownFactor:             0.5,
							},
						},
					},
				},
				WorkerConfig: &pb.InstanceGroupAutoscalingPolicyConfig{
					MinInstances: 2,
					MaxInstances: 10,
					Weight:       1,
				},
				SecondaryWorkerConfig: &pb.InstanceGroupAutoscalingPolicyConfig{
					MaxInstances: 3,
					Weight:       1,
				},
			},
			desired: &pb.AutoscalingPolicy{
				Id:   "test-policy",
				Name: "projects/test-project/regions/us-central1/autoscalingPolicies/test-policy",
				Algorithm: &pb.AutoscalingPolicy_BasicAlgorithm{
					BasicAlgorithm: &pb.BasicAutoscalingAlgorithm{
						Config: &pb.BasicAutoscalingAlgorithm_YarnConfig{
							YarnConfig: &pb.BasicYarnAutoscalingConfig{
								GracefulDecommissionTimeout: &durationpb.Duration{Seconds: 3600},
								ScaleUpFactor:               0.5,
								ScaleDownFactor:             0.0,
							},
						},
					},
				},
				WorkerConfig: &pb.InstanceGroupAutoscalingPolicyConfig{
					MaxInstances: 10,
				},
				SecondaryWorkerConfig: &pb.InstanceGroupAutoscalingPolicyConfig{
					MaxInstances: 3,
				},
			},
			wantDiff: true,
		},
		{
			name: "both have scaleDownFactor 0 (re-reconciliation zero writes)",
			actual: &pb.AutoscalingPolicy{
				Id:   "test-policy",
				Name: "projects/test-project/regions/us-central1/autoscalingPolicies/test-policy",
				Algorithm: &pb.AutoscalingPolicy_BasicAlgorithm{
					BasicAlgorithm: &pb.BasicAutoscalingAlgorithm{
						CooldownPeriod: &durationpb.Duration{Seconds: 120},
						Config: &pb.BasicAutoscalingAlgorithm_YarnConfig{
							YarnConfig: &pb.BasicYarnAutoscalingConfig{
								GracefulDecommissionTimeout: &durationpb.Duration{Seconds: 3600},
								ScaleUpFactor:               0.5,
								ScaleDownFactor:             0.0,
							},
						},
					},
				},
				WorkerConfig: &pb.InstanceGroupAutoscalingPolicyConfig{
					MinInstances: 2,
					MaxInstances: 10,
					Weight:       1,
				},
				SecondaryWorkerConfig: &pb.InstanceGroupAutoscalingPolicyConfig{
					MaxInstances: 3,
					Weight:       1,
				},
			},
			desired: &pb.AutoscalingPolicy{
				Id:   "test-policy",
				Name: "projects/test-project/regions/us-central1/autoscalingPolicies/test-policy",
				Algorithm: &pb.AutoscalingPolicy_BasicAlgorithm{
					BasicAlgorithm: &pb.BasicAutoscalingAlgorithm{
						Config: &pb.BasicAutoscalingAlgorithm_YarnConfig{
							YarnConfig: &pb.BasicYarnAutoscalingConfig{
								GracefulDecommissionTimeout: &durationpb.Duration{Seconds: 3600},
								ScaleUpFactor:               0.5,
								ScaleDownFactor:             0.0,
							},
						},
					},
				},
				WorkerConfig: &pb.InstanceGroupAutoscalingPolicyConfig{
					MaxInstances: 10,
				},
				SecondaryWorkerConfig: &pb.InstanceGroupAutoscalingPolicyConfig{
					MaxInstances: 3,
				},
			},
			wantDiff: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			diff, err := compareDataprocAutoscalingPolicy(ctx, tc.actual, tc.desired)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if gotDiff := diff.HasDiff(); gotDiff != tc.wantDiff {
				t.Errorf("compareDataprocAutoscalingPolicy() diff.HasDiff() = %v, want %v (diff entries: %v)", gotDiff, tc.wantDiff, diff.Fields)
			}
		})
	}
}

func TestUpdatePayloadPreservesUnsetFieldsFromActual(t *testing.T) {
	mapCtx := &direct.MapContext{}

	actualProto := &pb.AutoscalingPolicy{
		Id:   "test-policy",
		Name: "projects/test-project/regions/us-central1/autoscalingPolicies/test-policy",
		Algorithm: &pb.AutoscalingPolicy_BasicAlgorithm{
			BasicAlgorithm: &pb.BasicAutoscalingAlgorithm{
				CooldownPeriod: &durationpb.Duration{Seconds: 120},
				Config: &pb.BasicAutoscalingAlgorithm_YarnConfig{
					YarnConfig: &pb.BasicYarnAutoscalingConfig{
						GracefulDecommissionTimeout: &durationpb.Duration{Seconds: 120},
						ScaleDownFactor:             0.5,
						ScaleUpFactor:               0.4,
					},
				},
			},
		},
		WorkerConfig: &pb.InstanceGroupAutoscalingPolicyConfig{
			MinInstances: 2,
			MaxInstances: 2,
			Weight:       1,
		},
		SecondaryWorkerConfig: &pb.InstanceGroupAutoscalingPolicyConfig{
			MinInstances: 0,
			MaxInstances: 3,
			Weight:       1,
		},
	}

	desired := &krm.DataprocAutoscalingPolicy{
		Spec: krm.DataprocAutoscalingPolicySpec{
			BasicAlgorithm: &krm.BasicAutoscalingAlgorithm{
				YarnConfig: &krm.BasicYarnAutoscalingConfig{
					GracefulDecommissionTimeout: direct.LazyPtr("60s"),
					ScaleDownFactor:             direct.PtrTo(0.0),
					ScaleUpFactor:               direct.LazyPtr(0.5),
				},
			},
			WorkerConfig: &krm.InstanceGroupAutoscalingPolicyConfig{
				MaxInstances: direct.LazyPtr(int64(2)),
			},
			SecondaryWorkerConfig: &krm.SecondaryInstanceGroupAutoscalingPolicyConfig{
				MaxInstances: direct.LazyPtr(int64(2)),
			},
		},
	}

	id := &krm.DataprocAutoscalingPolicyIdentity{
		Project:           "test-project",
		Region:            "us-central1",
		AutoscalingPolicy: "test-policy",
	}

	putPayload, err := buildAutoscalingPolicyUpdatePayload(mapCtx, &desired.Spec, actualProto, id)
	if err != nil {
		t.Fatalf("unexpected error from buildAutoscalingPolicyUpdatePayload: %v", err)
	}

	// Verify that updated fields reflect desired:
	if got := putPayload.GetBasicAlgorithm().GetYarnConfig().GetGracefulDecommissionTimeout().GetSeconds(); got != 60 {
		t.Errorf("expected gracefulDecommissionTimeout 60, got %d", got)
	}
	if got := putPayload.GetBasicAlgorithm().GetYarnConfig().GetScaleDownFactor(); got != 0.0 {
		t.Errorf("expected scaleDownFactor 0.0, got %v", got)
	}
	if got := putPayload.GetSecondaryWorkerConfig().GetMaxInstances(); got != 2 {
		t.Errorf("expected secondaryWorkerConfig.maxInstances 2, got %d", got)
	}

	// Verify that unset fields were preserved from actual in the PUT payload:
	if got := putPayload.GetBasicAlgorithm().GetCooldownPeriod().GetSeconds(); got != 120 {
		t.Errorf("expected cooldownPeriod to be preserved as 120s from actual, got %v", putPayload.GetBasicAlgorithm().GetCooldownPeriod())
	}
	if got := putPayload.GetWorkerConfig().GetMinInstances(); got != 2 {
		t.Errorf("expected workerConfig.minInstances to be preserved as 2 from actual, got %d", got)
	}
	if got := putPayload.GetWorkerConfig().GetWeight(); got != 1 {
		t.Errorf("expected workerConfig.weight to be preserved as 1 from actual, got %d", got)
	}
	if got := putPayload.GetSecondaryWorkerConfig().GetWeight(); got != 1 {
		t.Errorf("expected secondaryWorkerConfig.weight to be preserved as 1 from actual, got %d", got)
	}
	if got := putPayload.GetName(); got != "projects/test-project/regions/us-central1/autoscalingPolicies/test-policy" {
		t.Errorf("expected resource name to be set, got %s", got)
	}
}
