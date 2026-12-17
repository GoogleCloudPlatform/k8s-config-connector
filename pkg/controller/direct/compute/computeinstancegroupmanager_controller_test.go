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
	"github.com/google/go-cmp/cmp"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/compute/v1beta1"
	apirefs "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
)

// TestComputeInstanceGroupManagerDesiredTargetPools mirrors the normalize-then-map
// sequence in AdapterForObject (which cannot be unit-tested directly because it
// builds GCP clients) to prove that spec.targetPools references reach the
// Insert/Patch body.
func TestComputeInstanceGroupManagerDesiredTargetPools(t *testing.T) {
	tests := []struct {
		name        string
		targetPools []krm.ComputeTargetPoolRef
		want        []string
	}{
		{
			name:        "name reference resolves to the target pool selfLink",
			targetPools: []krm.ComputeTargetPoolRef{{Name: "pool-1"}},
			want:        []string{"projects/p1/regions/us-central1/targetPools/pool-1"},
		},
		{
			name:        "external reference is trimmed to a relative URI",
			targetPools: []krm.ComputeTargetPoolRef{{External: "https://www.googleapis.com/compute/v1/projects/p1/regions/us-central1/targetPools/pool-2"}},
			want:        []string{"projects/p1/regions/us-central1/targetPools/pool-2"},
		},
		{
			name: "mixed name and external references keep their order",
			targetPools: []krm.ComputeTargetPoolRef{
				{Name: "pool-1"},
				{External: "projects/p1/regions/us-central1/targetPools/pool-2"},
			},
			want: []string{
				"projects/p1/regions/us-central1/targetPools/pool-1",
				"projects/p1/regions/us-central1/targetPools/pool-2",
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			targetPool := &unstructured.Unstructured{Object: map[string]any{}}
			targetPool.SetGroupVersionKind(krm.ComputeTargetPoolGVK)
			targetPool.SetNamespace("ns1")
			targetPool.SetName("pool-1")
			targetPool.Object["status"] = map[string]any{
				"selfLink": "https://www.googleapis.com/compute/v1/projects/p1/regions/us-central1/targetPools/pool-1",
			}
			reader := fake.NewClientBuilder().WithObjects(targetPool).Build()
			obj := &krm.ComputeInstanceGroupManager{}
			obj.SetNamespace("ns1")
			obj.Spec.ProjectRef = apirefs.ProjectRef{External: "projects/p1"}
			obj.Spec.TargetPools = tc.targetPools
			mapCtx := &direct.MapContext{}

			err := common.NormalizeReferences(context.TODO(), reader, obj, nil)
			desired := ComputeInstanceGroupManagerSpec_v1beta1_ToProto(mapCtx, &obj.Spec)

			if err != nil {
				t.Fatalf("NormalizeReferences() unexpected error: %v", err)
			}
			if mapCtx.Err() != nil {
				t.Fatalf("ComputeInstanceGroupManagerSpec_v1beta1_ToProto() unexpected error: %v", mapCtx.Err())
			}
			if diff := cmp.Diff(tc.want, desired.GetTargetPools()); diff != "" {
				t.Errorf("desired TargetPools mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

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
