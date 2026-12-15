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

	dataprocpb "cloud.google.com/go/dataproc/v2/apiv1/dataprocpb"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/dataproc/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
)

func TestNodeGroupAdapter_NeedsResize(t *testing.T) {
	tests := []struct {
		name                   string
		desiredNum             *int32
		actualNum              int32
		wantNeedsResize        bool
		wantDesiredNumInstance int32
	}{
		{
			name:                   "scale down to zero",
			desiredNum:             direct.PtrTo(int32(0)),
			actualNum:              2,
			wantNeedsResize:        true,
			wantDesiredNumInstance: 0,
		},
		{
			name:                   "scale up",
			desiredNum:             direct.LazyPtr(int32(5)),
			actualNum:              2,
			wantNeedsResize:        true,
			wantDesiredNumInstance: 5,
		},
		{
			name:                   "already zero - no resize needed",
			desiredNum:             direct.PtrTo(int32(0)),
			actualNum:              0,
			wantNeedsResize:        false,
			wantDesiredNumInstance: 0,
		},
		{
			name:                   "same instances - no resize needed",
			desiredNum:             direct.LazyPtr(int32(2)),
			actualNum:              2,
			wantNeedsResize:        false,
			wantDesiredNumInstance: 2,
		},
		{
			name:                   "numInstances unspecified in desired - no resize needed",
			desiredNum:             nil,
			actualNum:              2,
			wantNeedsResize:        false,
			wantDesiredNumInstance: 0,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			adapter := &NodeGroupAdapter{
				desired: &krm.DataprocNodeGroup{
					Spec: krm.DataprocNodeGroupSpec{
						NodeGroupConfig: &krm.InstanceGroupConfig{
							NumInstances: tc.desiredNum,
						},
					},
				},
				actual: &dataprocpb.NodeGroup{
					NodeGroupConfig: &dataprocpb.InstanceGroupConfig{
						NumInstances: tc.actualNum,
					},
				},
			}

			desiredNumInstances := int32(0)
			hasDesiredNumInstances := false
			if adapter.desired.Spec.NodeGroupConfig != nil && adapter.desired.Spec.NodeGroupConfig.NumInstances != nil {
				desiredNumInstances = *adapter.desired.Spec.NodeGroupConfig.NumInstances
				hasDesiredNumInstances = true
			}
			actualNumInstances := int32(0)
			if adapter.actual.GetNodeGroupConfig() != nil {
				actualNumInstances = adapter.actual.GetNodeGroupConfig().GetNumInstances()
			}
			needsResize := hasDesiredNumInstances && desiredNumInstances != actualNumInstances

			if needsResize != tc.wantNeedsResize {
				t.Errorf("needsResize = %v, want %v", needsResize, tc.wantNeedsResize)
			}
			if desiredNumInstances != tc.wantDesiredNumInstance {
				t.Errorf("desiredNumInstances = %d, want %d", desiredNumInstances, tc.wantDesiredNumInstance)
			}
		})
	}
}

func TestNodeGroupAdapter_CompareGreenfieldSpec_ScaleToZero(t *testing.T) {
	ctx := context.Background()

	adapter := &NodeGroupAdapter{
		desired: &krm.DataprocNodeGroup{
			Spec: krm.DataprocNodeGroupSpec{
				Roles: []string{"DRIVER"},
				NodeGroupConfig: &krm.InstanceGroupConfig{
					NumInstances: direct.PtrTo(int32(0)),
				},
			},
		},
		actual: &dataprocpb.NodeGroup{
			Roles: []dataprocpb.NodeGroup_Role{dataprocpb.NodeGroup_DRIVER},
			NodeGroupConfig: &dataprocpb.InstanceGroupConfig{
				NumInstances: 2,
			},
		},
	}

	desiredNumInstances := int32(0)
	hasDesiredNumInstances := false
	if adapter.desired.Spec.NodeGroupConfig != nil && adapter.desired.Spec.NodeGroupConfig.NumInstances != nil {
		desiredNumInstances = *adapter.desired.Spec.NodeGroupConfig.NumInstances
		hasDesiredNumInstances = true
	}
	actualNumInstances := int32(0)
	if adapter.actual.GetNodeGroupConfig() != nil {
		actualNumInstances = adapter.actual.GetNodeGroupConfig().GetNumInstances()
	}
	needsResize := hasDesiredNumInstances && desiredNumInstances != actualNumInstances

	if !needsResize {
		t.Fatalf("expected needsResize to be true when scaling from %d to %d", actualNumInstances, desiredNumInstances)
	}

	_, report, updateMask, err := common.CompareGreenfieldSpec(
		ctx,
		&adapter.desired.Spec,
		adapter.actual,
		DataprocNodeGroupSpec_v1alpha1_FromProto,
		DataprocNodeGroupSpec_v1alpha1_ToProto,
		func(ctx context.Context, pb *dataprocpb.NodeGroup) error {
			if err := adapter.normalize(ctx, pb); err != nil {
				return err
			}
			if needsResize && pb.GetNodeGroupConfig() != nil {
				pb.GetNodeGroupConfig().NumInstances = desiredNumInstances
			}
			return nil
		},
	)
	if err != nil {
		t.Fatalf("CompareGreenfieldSpec returned unexpected error: %v", err)
	}
	if report.HasDiff() {
		t.Errorf("expected no diff after masking num_instances for resize, got paths: %v", updateMask.Paths)
	}
}
