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

	pb "cloud.google.com/go/compute/apiv1/computepb"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/compute/v1beta1"
	"k8s.io/utils/ptr"
)

func TestCompareComputeInstanceGroupManager_InstanceLifecyclePolicy(t *testing.T) {
	ctx := context.Background()
	id := &krm.ComputeInstanceGroupManagerIdentity{
		Project:              "test-project",
		Zone:                 "us-central1-a",
		InstanceGroupManager: "test-igm",
	}

	tests := []struct {
		name          string
		actualPolicy  *pb.InstanceGroupManagerInstanceLifecyclePolicy
		desiredPolicy *pb.InstanceGroupManagerInstanceLifecyclePolicy
		wantDiff      bool
	}{
		{
			name: "omitted desired policy matches server defaults without diff",
			actualPolicy: &pb.InstanceGroupManagerInstanceLifecyclePolicy{
				DefaultActionOnFailure: ptr.To("REPAIR"),
				ForceUpdateOnRepair:    ptr.To("NO"),
			},
			desiredPolicy: nil,
			wantDiff:      false,
		},
		{
			name: "omitted desired policy ignores non-default actual values to prevent infinite PATCH loop",
			actualPolicy: &pb.InstanceGroupManagerInstanceLifecyclePolicy{
				DefaultActionOnFailure: ptr.To("DO_NOTHING"),
				ForceUpdateOnRepair:    ptr.To("YES"),
			},
			desiredPolicy: nil,
			wantDiff:      false,
		},
		{
			name: "desired specifies non-default and actual has default -> diff detected",
			actualPolicy: &pb.InstanceGroupManagerInstanceLifecyclePolicy{
				DefaultActionOnFailure: ptr.To("REPAIR"),
				ForceUpdateOnRepair:    ptr.To("NO"),
			},
			desiredPolicy: &pb.InstanceGroupManagerInstanceLifecyclePolicy{
				DefaultActionOnFailure: ptr.To("DO_NOTHING"),
				ForceUpdateOnRepair:    ptr.To("YES"),
			},
			wantDiff: true,
		},
		{
			name: "desired specifies matching non-default values -> no diff",
			actualPolicy: &pb.InstanceGroupManagerInstanceLifecyclePolicy{
				DefaultActionOnFailure: ptr.To("DO_NOTHING"),
				ForceUpdateOnRepair:    ptr.To("YES"),
			},
			desiredPolicy: &pb.InstanceGroupManagerInstanceLifecyclePolicy{
				DefaultActionOnFailure: ptr.To("DO_NOTHING"),
				ForceUpdateOnRepair:    ptr.To("YES"),
			},
			wantDiff: false,
		},
		{
			name: "desired specifies only defaultActionOnFailure and actual has matching; omitted forceUpdateOnRepair is ignored",
			actualPolicy: &pb.InstanceGroupManagerInstanceLifecyclePolicy{
				DefaultActionOnFailure: ptr.To("DO_NOTHING"),
				ForceUpdateOnRepair:    ptr.To("YES"),
			},
			desiredPolicy: &pb.InstanceGroupManagerInstanceLifecyclePolicy{
				DefaultActionOnFailure: ptr.To("DO_NOTHING"),
				ForceUpdateOnRepair:    nil,
			},
			wantDiff: false,
		},
		{
			name: "desired specifies only defaultActionOnFailure and actual differs -> diff detected",
			actualPolicy: &pb.InstanceGroupManagerInstanceLifecyclePolicy{
				DefaultActionOnFailure: ptr.To("REPAIR"),
				ForceUpdateOnRepair:    ptr.To("YES"),
			},
			desiredPolicy: &pb.InstanceGroupManagerInstanceLifecyclePolicy{
				DefaultActionOnFailure: ptr.To("DO_NOTHING"),
				ForceUpdateOnRepair:    nil,
			},
			wantDiff: true,
		},
		{
			name: "desired specifies only forceUpdateOnRepair and actual has matching; omitted defaultActionOnFailure is ignored",
			actualPolicy: &pb.InstanceGroupManagerInstanceLifecyclePolicy{
				DefaultActionOnFailure: ptr.To("DO_NOTHING"),
				ForceUpdateOnRepair:    ptr.To("YES"),
			},
			desiredPolicy: &pb.InstanceGroupManagerInstanceLifecyclePolicy{
				DefaultActionOnFailure: nil,
				ForceUpdateOnRepair:    ptr.To("YES"),
			},
			wantDiff: false,
		},
		{
			name: "desired specifies only forceUpdateOnRepair and actual differs -> diff detected",
			actualPolicy: &pb.InstanceGroupManagerInstanceLifecyclePolicy{
				DefaultActionOnFailure: ptr.To("DO_NOTHING"),
				ForceUpdateOnRepair:    ptr.To("NO"),
			},
			desiredPolicy: &pb.InstanceGroupManagerInstanceLifecyclePolicy{
				DefaultActionOnFailure: nil,
				ForceUpdateOnRepair:    ptr.To("YES"),
			},
			wantDiff: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			actual := &pb.InstanceGroupManager{
				Name:                    ptr.To("test-igm"),
				InstanceTemplate:        ptr.To("projects/test-project/global/instanceTemplates/template-1"),
				TargetSize:              ptr.To(int32(1)),
				InstanceLifecyclePolicy: tc.actualPolicy,
			}
			desired := &pb.InstanceGroupManager{
				Name:                    ptr.To("test-igm"),
				InstanceTemplate:        ptr.To("projects/test-project/global/instanceTemplates/template-1"),
				TargetSize:              ptr.To(int32(1)),
				InstanceLifecyclePolicy: tc.desiredPolicy,
			}

			diff, err := compareComputeInstanceGroupManager(ctx, actual, desired, id)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if hasDiff := diff.HasDiff(); hasDiff != tc.wantDiff {
				t.Errorf("diff.HasDiff() = %v, want %v (diff: %+v)", hasDiff, tc.wantDiff, diff)
			}
		})
	}
}
