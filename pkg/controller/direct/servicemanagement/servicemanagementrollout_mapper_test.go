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

package servicemanagement

import (
	"reflect"
	"testing"

	pb "cloud.google.com/go/servicemanagement/apiv1/servicemanagementpb"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/servicemanagement/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
)

func strPtr(s string) *string {
	return &s
}

func TestRollout_TrafficPercentStrategy_Mappers(t *testing.T) {
	t.Run("nil handling", func(t *testing.T) {
		mapCtx := &direct.MapContext{}
		if got := Rollout_TrafficPercentStrategy_FromProto(mapCtx, nil); got != nil {
			t.Errorf("FromProto(nil) = %v, want nil", got)
		}
		if got := Rollout_TrafficPercentStrategy_ToProto(mapCtx, nil); got != nil {
			t.Errorf("ToProto(nil) = %v, want nil", got)
		}
	})

	t.Run("round-trip from proto", func(t *testing.T) {
		mapCtx := &direct.MapContext{}
		protoIn := &pb.Rollout_TrafficPercentStrategy{
			Percentages: map[string]float64{
				"config-v1": 80.0,
				"config-v2": 20.0,
			},
		}

		krmOut := Rollout_TrafficPercentStrategy_FromProto(mapCtx, protoIn)
		if mapCtx.Err() != nil {
			t.Fatalf("unexpected FromProto error: %v", mapCtx.Err())
		}
		if len(krmOut.Percentages) != 2 {
			t.Fatalf("got %d percentages, want 2", len(krmOut.Percentages))
		}
		// Should be sorted alphabetically by config ID
		if krmOut.Percentages[0].ServiceConfigRef.External != "config-v1" || *krmOut.Percentages[0].Percentage != "80" {
			t.Errorf("unexpected entry 0: %+v", krmOut.Percentages[0])
		}
		if krmOut.Percentages[1].ServiceConfigRef.External != "config-v2" || *krmOut.Percentages[1].Percentage != "20" {
			t.Errorf("unexpected entry 1: %+v", krmOut.Percentages[1])
		}

		protoOut := Rollout_TrafficPercentStrategy_ToProto(mapCtx, krmOut)
		if mapCtx.Err() != nil {
			t.Fatalf("unexpected ToProto error: %v", mapCtx.Err())
		}
		if !reflect.DeepEqual(protoIn.Percentages, protoOut.Percentages) {
			t.Errorf("round-trip mismatch: got %+v, want %+v", protoOut.Percentages, protoIn.Percentages)
		}
	})

	t.Run("canonical external format to config ID in ToProto", func(t *testing.T) {
		mapCtx := &direct.MapContext{}
		krmIn := &krm.Rollout_TrafficPercentStrategy{
			Percentages: []krm.Rollout_TrafficPercentage{
				{
					ServiceConfigRef: &krm.ServiceManagementServiceRef{
						External: "services/test-service.endpoints.proj.cloud.goog/configs/2026-12-13r0",
					},
					Percentage: strPtr("100.0"),
				},
			},
		}

		protoOut := Rollout_TrafficPercentStrategy_ToProto(mapCtx, krmIn)
		if mapCtx.Err() != nil {
			t.Fatalf("unexpected ToProto error: %v", mapCtx.Err())
		}
		want := map[string]float64{
			"2026-12-13r0": 100.0,
		}
		if !reflect.DeepEqual(protoOut.Percentages, want) {
			t.Errorf("ToProto result mismatch: got %+v, want %+v", protoOut.Percentages, want)
		}
	})

	t.Run("unresolved reference error", func(t *testing.T) {
		mapCtx := &direct.MapContext{}
		krmIn := &krm.Rollout_TrafficPercentStrategy{
			Percentages: []krm.Rollout_TrafficPercentage{
				{
					ServiceConfigRef: &krm.ServiceManagementServiceRef{
						Name: "unresolved-config",
					},
					Percentage: strPtr("100.0"),
				},
			},
		}

		_ = Rollout_TrafficPercentStrategy_ToProto(mapCtx, krmIn)
		if mapCtx.Err() == nil {
			t.Errorf("expected error for unresolved serviceConfigRef, got nil")
		}
	})

	t.Run("invalid percentage format error", func(t *testing.T) {
		mapCtx := &direct.MapContext{}
		krmIn := &krm.Rollout_TrafficPercentStrategy{
			Percentages: []krm.Rollout_TrafficPercentage{
				{
					ServiceConfigRef: &krm.ServiceManagementServiceRef{
						External: "config-1",
					},
					Percentage: strPtr("not-a-number"),
				},
			},
		}

		_ = Rollout_TrafficPercentStrategy_ToProto(mapCtx, krmIn)
		if mapCtx.Err() == nil {
			t.Errorf("expected error for invalid percentage string, got nil")
		}
	})
}
