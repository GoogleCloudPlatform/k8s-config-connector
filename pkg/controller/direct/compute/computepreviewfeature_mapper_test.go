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
	"testing"

	pb "cloud.google.com/go/compute/apiv1/computepb"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/compute/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
)

func TestPreviewFeatureRolloutOperationRolloutInputMappers(t *testing.T) {
	mapCtx := &direct.MapContext{}

	// Test nil inputs
	if got := PreviewFeatureRolloutOperationRolloutInput_v1alpha1_ToProto(mapCtx, nil); got != nil {
		t.Errorf("expected nil for nil input in ToProto, got %+v", got)
	}
	if got := PreviewFeatureRolloutOperationRolloutInput_v1alpha1_FromProto(mapCtx, nil); got != nil {
		t.Errorf("expected nil for nil input in FromProto, got %+v", got)
	}

	// Test empty RolloutPlanRef.External does not set out.Name
	inputWithEmptyRef := &krm.PreviewFeatureRolloutOperationRolloutInput{
		RolloutPlanRef: &krm.ComputeRolloutPlanRef{
			External: "",
		},
	}
	protoEmpty := PreviewFeatureRolloutOperationRolloutInput_v1alpha1_ToProto(mapCtx, inputWithEmptyRef)
	if protoEmpty.Name != nil {
		t.Errorf("expected nil Name for empty RolloutPlanRef.External, got %q", *protoEmpty.Name)
	}

	// Test populated RolloutPlanRef.External sets out.Name
	planExternal := "projects/test-project/global/rolloutPlans/plan-1"
	inputWithRef := &krm.PreviewFeatureRolloutOperationRolloutInput{
		RolloutPlanRef: &krm.ComputeRolloutPlanRef{
			External: planExternal,
		},
	}
	protoPopulated := PreviewFeatureRolloutOperationRolloutInput_v1alpha1_ToProto(mapCtx, inputWithRef)
	if protoPopulated.Name == nil || *protoPopulated.Name != planExternal {
		t.Errorf("expected Name %q, got %+v", planExternal, protoPopulated.Name)
	}

	// Test FromProto roundtrip
	pbInput := &pb.PreviewFeatureRolloutOperationRolloutInput{
		Name: &planExternal,
	}
	krmOutput := PreviewFeatureRolloutOperationRolloutInput_v1alpha1_FromProto(mapCtx, pbInput)
	if krmOutput.RolloutPlanRef == nil || krmOutput.RolloutPlanRef.External != planExternal {
		t.Errorf("expected RolloutPlanRef.External %q, got %+v", planExternal, krmOutput.RolloutPlanRef)
	}

	// Test FromProto with empty Name
	emptyName := ""
	pbEmptyInput := &pb.PreviewFeatureRolloutOperationRolloutInput{
		Name: &emptyName,
	}
	krmEmptyOutput := PreviewFeatureRolloutOperationRolloutInput_v1alpha1_FromProto(mapCtx, pbEmptyInput)
	if krmEmptyOutput.RolloutPlanRef != nil {
		t.Errorf("expected nil RolloutPlanRef for empty Name, got %+v", krmEmptyOutput.RolloutPlanRef)
	}
}
