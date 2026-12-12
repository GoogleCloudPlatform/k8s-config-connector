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

package bigqueryreservation

import (
	"context"
	"slices"
	"testing"

	pb "cloud.google.com/go/bigquery/reservation/apiv1/reservationpb"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/bigqueryreservation/v1beta1"
	refs "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"
	"google.golang.org/protobuf/proto"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
)

func TestComputeReservationUpdate(t *testing.T) {
	const resID = "projects/test-project/locations/us-west2/reservations/test-res"

	tests := []struct {
		name              string
		desiredSpec       *krm.BigQueryReservationReservationSpec
		actual            *pb.Reservation
		wantPaths         []string
		wantDesiredMaxPtr *int64 // when non-nil, verifies desiredPb.MaxSlots is non-nil with exact value
	}{
		{
			name: "steady state with maxSlots and scalingMode unset",
			desiredSpec: &krm.BigQueryReservationReservationSpec{
				Parent:       krm.Parent{Location: "us-west2"},
				SlotCapacity: direct.PtrTo(int64(50)),
				Edition:      direct.PtrTo("ENTERPRISE"),
			},
			actual: &pb.Reservation{
				SlotCapacity: 50,
				Edition:      pb.Edition_ENTERPRISE,
			},
			wantPaths: []string{},
		},
		{
			name: "steady state with explicit maxSlots 0 vs nil actual",
			desiredSpec: &krm.BigQueryReservationReservationSpec{
				Parent:       krm.Parent{Location: "us-west2"},
				SlotCapacity: direct.PtrTo(int64(50)),
				MaxSlots:     direct.PtrTo(int64(0)),
				Edition:      direct.PtrTo("ENTERPRISE"),
			},
			actual: &pb.Reservation{
				SlotCapacity: 50,
				Edition:      pb.Edition_ENTERPRISE,
				MaxSlots:     nil,
				ScalingMode:  pb.Reservation_SCALING_MODE_UNSPECIFIED,
			},
			wantPaths: []string{},
		},
		{
			name: "steady state with maxSlots active and server-populated autoscale currentSlots produces zero drift",
			desiredSpec: &krm.BigQueryReservationReservationSpec{
				Parent:          krm.Parent{Location: "us-west2"},
				SlotCapacity:    direct.PtrTo(int64(50)),
				IgnoreIdleSlots: direct.PtrTo(true),
				MaxSlots:        direct.PtrTo(int64(100)),
				ScalingMode:     direct.PtrTo("AUTOSCALE_ONLY"),
				Edition:         direct.PtrTo("ENTERPRISE"),
			},
			actual: &pb.Reservation{
				SlotCapacity:    50,
				IgnoreIdleSlots: true,
				MaxSlots:        proto.Int64(100),
				ScalingMode:     pb.Reservation_AUTOSCALE_ONLY,
				Edition:         pb.Edition_ENTERPRISE,
				Autoscale: &pb.Reservation_Autoscale{
					MaxSlots:     0,
					CurrentSlots: 40,
				},
			},
			wantPaths: []string{},
		},
		{
			name: "update maxSlots only",
			desiredSpec: &krm.BigQueryReservationReservationSpec{
				Parent:          krm.Parent{Location: "us-west2"},
				SlotCapacity:    direct.PtrTo(int64(50)),
				IgnoreIdleSlots: direct.PtrTo(true),
				MaxSlots:        direct.PtrTo(int64(200)),
				ScalingMode:     direct.PtrTo("AUTOSCALE_ONLY"),
				Edition:         direct.PtrTo("ENTERPRISE"),
			},
			actual: &pb.Reservation{
				SlotCapacity:    50,
				IgnoreIdleSlots: true,
				MaxSlots:        proto.Int64(100),
				ScalingMode:     pb.Reservation_AUTOSCALE_ONLY,
				Edition:         pb.Edition_ENTERPRISE,
			},
			wantPaths:         []string{"max_slots"},
			wantDesiredMaxPtr: direct.PtrTo(int64(200)),
		},
		{
			name: "update scalingMode and ignoreIdleSlots",
			desiredSpec: &krm.BigQueryReservationReservationSpec{
				Parent:          krm.Parent{Location: "us-west2"},
				SlotCapacity:    direct.PtrTo(int64(50)),
				IgnoreIdleSlots: direct.PtrTo(false),
				MaxSlots:        direct.PtrTo(int64(100)),
				ScalingMode:     direct.PtrTo("ALL_SLOTS"),
				Edition:         direct.PtrTo("ENTERPRISE"),
			},
			actual: &pb.Reservation{
				SlotCapacity:    50,
				IgnoreIdleSlots: true,
				MaxSlots:        proto.Int64(100),
				ScalingMode:     pb.Reservation_AUTOSCALE_ONLY,
				Edition:         pb.Edition_ENTERPRISE,
			},
			wantPaths: []string{"ignore_idle_slots", "scaling_mode"},
		},
		{
			name: "disable by removing maxSlots and scalingMode explicitly sets max_slots to 0",
			desiredSpec: &krm.BigQueryReservationReservationSpec{
				Parent:          krm.Parent{Location: "us-west2"},
				SlotCapacity:    direct.PtrTo(int64(50)),
				IgnoreIdleSlots: direct.PtrTo(false),
				Edition:         direct.PtrTo("ENTERPRISE"),
			},
			actual: &pb.Reservation{
				SlotCapacity:    50,
				IgnoreIdleSlots: false,
				MaxSlots:        proto.Int64(150),
				ScalingMode:     pb.Reservation_ALL_SLOTS,
				Edition:         pb.Edition_ENTERPRISE,
			},
			wantPaths:         []string{"max_slots", "scaling_mode"},
			wantDesiredMaxPtr: direct.PtrTo(int64(0)),
		},
		{
			name: "disable by setting maxSlots 0 and omitting scalingMode",
			desiredSpec: &krm.BigQueryReservationReservationSpec{
				Parent:          krm.Parent{Location: "us-west2"},
				SlotCapacity:    direct.PtrTo(int64(50)),
				IgnoreIdleSlots: direct.PtrTo(false),
				MaxSlots:        direct.PtrTo(int64(0)),
				Edition:         direct.PtrTo("ENTERPRISE"),
			},
			actual: &pb.Reservation{
				SlotCapacity:    50,
				IgnoreIdleSlots: false,
				MaxSlots:        proto.Int64(150),
				ScalingMode:     pb.Reservation_ALL_SLOTS,
				Edition:         pb.Edition_ENTERPRISE,
			},
			wantPaths:         []string{"max_slots", "scaling_mode"},
			wantDesiredMaxPtr: direct.PtrTo(int64(0)),
		},
		{
			name: "atomic migration from autoscale to maxSlots and scalingMode",
			desiredSpec: &krm.BigQueryReservationReservationSpec{
				Parent:          krm.Parent{Location: "us-west2"},
				SlotCapacity:    direct.PtrTo(int64(50)),
				IgnoreIdleSlots: direct.PtrTo(false),
				MaxSlots:        direct.PtrTo(int64(200)),
				ScalingMode:     direct.PtrTo("ALL_SLOTS"),
				Edition:         direct.PtrTo("ENTERPRISE"),
			},
			actual: &pb.Reservation{
				SlotCapacity:    50,
				IgnoreIdleSlots: false,
				Autoscale: &pb.Reservation_Autoscale{
					MaxSlots:     100,
					CurrentSlots: 25,
				},
				Edition: pb.Edition_ENTERPRISE,
			},
			wantPaths:         []string{"autoscale", "max_slots", "scaling_mode"},
			wantDesiredMaxPtr: direct.PtrTo(int64(200)),
		},
		{
			name: "failovertononfailover regression guard omits autoscale when maxSlots is not set",
			desiredSpec: &krm.BigQueryReservationReservationSpec{
				Parent:          krm.Parent{Location: "us-west2"},
				IgnoreIdleSlots: direct.PtrTo(false),
				Edition:         direct.PtrTo("ENTERPRISE_PLUS"),
			},
			actual: &pb.Reservation{
				IgnoreIdleSlots:   false,
				Edition:           pb.Edition_ENTERPRISE_PLUS,
				PrimaryLocation:   "us-west2",
				SecondaryLocation: "us-east1",
				Autoscale: &pb.Reservation_Autoscale{
					MaxSlots: 50,
				},
			},
			wantPaths: []string{"secondary_location"},
		},
		{
			name: "atomic reverse migration from maxSlots and scalingMode to autoscale",
			desiredSpec: &krm.BigQueryReservationReservationSpec{
				Parent:          krm.Parent{Location: "us-west2"},
				SlotCapacity:    direct.PtrTo(int64(50)),
				IgnoreIdleSlots: direct.PtrTo(false),
				Autoscale: &krm.AutoscaleSpec{
					MaxSlots: direct.PtrTo(int64(100)),
				},
				Edition: direct.PtrTo("ENTERPRISE"),
			},
			actual: &pb.Reservation{
				SlotCapacity:    50,
				IgnoreIdleSlots: false,
				MaxSlots:        proto.Int64(200),
				ScalingMode:     pb.Reservation_ALL_SLOTS,
				Edition:         pb.Edition_ENTERPRISE,
				Autoscale: &pb.Reservation_Autoscale{
					MaxSlots:     0,
					CurrentSlots: 30,
				},
			},
			wantPaths:         []string{"autoscale", "max_slots", "scaling_mode"},
			wantDesiredMaxPtr: direct.PtrTo(int64(0)),
		},
		{
			name: "empty autoscale spec with nil actual produces zero drift",
			desiredSpec: &krm.BigQueryReservationReservationSpec{
				Parent:       krm.Parent{Location: "us-west2"},
				SlotCapacity: direct.PtrTo(int64(50)),
				Autoscale:    &krm.AutoscaleSpec{},
				Edition:      direct.PtrTo("ENTERPRISE"),
			},
			actual: &pb.Reservation{
				SlotCapacity: 50,
				Edition:      pb.Edition_ENTERPRISE,
			},
			wantPaths: []string{},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			mapCtx := &direct.MapContext{}
			desiredPb := BigQueryReservationReservationSpec_ToProto(mapCtx, tc.desiredSpec)
			if mapCtx.Err() != nil {
				t.Fatalf("BigQueryReservationReservationSpec_ToProto failed: %v", mapCtx.Err())
			}

			report := &structuredreporting.Diff{}
			paths, err := computeReservationUpdate(resID, tc.desiredSpec, desiredPb, tc.actual, report)
			if err != nil {
				t.Fatalf("computeReservationUpdate returned unexpected error: %v", err)
			}

			if !slices.Equal(paths, tc.wantPaths) {
				t.Errorf("paths = %v, want %v", paths, tc.wantPaths)
			}

			if tc.wantDesiredMaxPtr != nil {
				if desiredPb.MaxSlots == nil {
					t.Errorf("desiredPb.MaxSlots = nil, want %d", *tc.wantDesiredMaxPtr)
				} else if *desiredPb.MaxSlots != *tc.wantDesiredMaxPtr {
					t.Errorf("*desiredPb.MaxSlots = %d, want %d", *desiredPb.MaxSlots, *tc.wantDesiredMaxPtr)
				}
			}
		})
	}
}

func TestReservationAdapterExportAutoscaleSuppression(t *testing.T) {
	ctx := context.Background()

	makeID := func(t *testing.T) *krm.ReservationIdentity {
		t.Helper()
		obj := &krm.BigQueryReservationReservation{
			ObjectMeta: metav1.ObjectMeta{Name: "test-res"},
			Spec: krm.BigQueryReservationReservationSpec{
				Parent: krm.Parent{
					ProjectRef: &refs.ProjectRef{External: "test-project"},
					Location:   "us-west2",
				},
			},
		}
		id, err := krm.NewReservationIdentity(ctx, nil, obj)
		if err != nil {
			t.Fatalf("NewReservationIdentity failed: %v", err)
		}
		return id
	}

	t.Run("suppresses server-populated empty autoscale when maxSlots is active", func(t *testing.T) {
		adapter := &ReservationAdapter{
			id: makeID(t),
			actual: &pb.Reservation{
				Name:            "projects/test-project/locations/us-west2/reservations/test-res",
				SlotCapacity:    50,
				IgnoreIdleSlots: true,
				MaxSlots:        proto.Int64(100),
				ScalingMode:     pb.Reservation_AUTOSCALE_ONLY,
				Edition:         pb.Edition_ENTERPRISE,
				Autoscale: &pb.Reservation_Autoscale{
					MaxSlots:     0,
					CurrentSlots: 40,
				},
			},
		}

		u, err := adapter.Export(ctx)
		if err != nil {
			t.Fatalf("Export failed: %v", err)
		}

		var exported krm.BigQueryReservationReservation
		if err := runtime.DefaultUnstructuredConverter.FromUnstructured(u.Object, &exported); err != nil {
			t.Fatalf("FromUnstructured failed: %v", err)
		}

		if exported.Spec.Autoscale != nil {
			t.Errorf("expected exported spec.autoscale to be nil, got %+v", exported.Spec.Autoscale)
		}
		if exported.Spec.MaxSlots == nil || *exported.Spec.MaxSlots != 100 {
			t.Errorf("expected exported spec.maxSlots = 100, got %v", exported.Spec.MaxSlots)
		}
		if exported.Spec.ScalingMode == nil || *exported.Spec.ScalingMode != "AUTOSCALE_ONLY" {
			t.Errorf("expected exported spec.scalingMode = AUTOSCALE_ONLY, got %v", exported.Spec.ScalingMode)
		}
	})

	t.Run("preserves legacy autoscale when maxSlots is not set", func(t *testing.T) {
		adapter := &ReservationAdapter{
			id: makeID(t),
			actual: &pb.Reservation{
				Name:         "projects/test-project/locations/us-west2/reservations/test-res",
				SlotCapacity: 50,
				Edition:      pb.Edition_ENTERPRISE,
				Autoscale: &pb.Reservation_Autoscale{
					MaxSlots:     100,
					CurrentSlots: 40,
				},
			},
		}

		u, err := adapter.Export(ctx)
		if err != nil {
			t.Fatalf("Export failed: %v", err)
		}

		var exported krm.BigQueryReservationReservation
		if err := runtime.DefaultUnstructuredConverter.FromUnstructured(u.Object, &exported); err != nil {
			t.Fatalf("FromUnstructured failed: %v", err)
		}

		if exported.Spec.Autoscale == nil || exported.Spec.Autoscale.MaxSlots == nil || *exported.Spec.Autoscale.MaxSlots != 100 {
			t.Errorf("expected exported spec.autoscale.maxSlots = 100, got %+v", exported.Spec.Autoscale)
		}
		if exported.Spec.MaxSlots != nil {
			t.Errorf("expected exported spec.maxSlots to be nil, got %v", *exported.Spec.MaxSlots)
		}
	})
}

func TestReservationSpecMaxSlotsAndScalingModeMapping(t *testing.T) {
	t.Run("MaxSlots nil, 0, and positive preserve presence without pointer aliasing", func(t *testing.T) {
		for _, val := range []*int64{nil, direct.PtrTo(int64(0)), direct.PtrTo(int64(100))} {
			inSpec := &krm.BigQueryReservationReservationSpec{MaxSlots: val}
			mapCtx := &direct.MapContext{}
			pbOut := BigQueryReservationReservationSpec_v1beta1_ToProto(mapCtx, inSpec)
			if mapCtx.Err() != nil {
				t.Fatalf("ToProto failed: %v", mapCtx.Err())
			}

			if val == nil {
				if pbOut.MaxSlots != nil {
					t.Fatalf("expected pbOut.MaxSlots == nil, got %d", *pbOut.MaxSlots)
				}
			} else {
				if pbOut.MaxSlots == nil || *pbOut.MaxSlots != *val {
					t.Fatalf("expected pbOut.MaxSlots == %d, got %v", *val, pbOut.MaxSlots)
				}
				if pbOut.MaxSlots == inSpec.MaxSlots {
					t.Errorf("pbOut.MaxSlots aliases inSpec.MaxSlots pointer")
				}
			}

			krmOut := BigQueryReservationReservationSpec_v1beta1_FromProto(mapCtx, pbOut)
			if mapCtx.Err() != nil {
				t.Fatalf("FromProto failed: %v", mapCtx.Err())
			}
			if val == nil {
				if krmOut.MaxSlots != nil {
					t.Fatalf("expected krmOut.MaxSlots == nil, got %d", *krmOut.MaxSlots)
				}
			} else {
				if krmOut.MaxSlots == nil || *krmOut.MaxSlots != *val {
					t.Fatalf("expected krmOut.MaxSlots == %d, got %v", *val, krmOut.MaxSlots)
				}
				if krmOut.MaxSlots == pbOut.MaxSlots {
					t.Errorf("krmOut.MaxSlots aliases pbOut.MaxSlots pointer")
				}
			}
		}
	})

	t.Run("ScalingMode enum roundtrip", func(t *testing.T) {
		cases := []struct {
			krmVal *string
			pbVal  pb.Reservation_ScalingMode
		}{
			{krmVal: nil, pbVal: pb.Reservation_SCALING_MODE_UNSPECIFIED},
			{krmVal: direct.PtrTo("AUTOSCALE_ONLY"), pbVal: pb.Reservation_AUTOSCALE_ONLY},
			{krmVal: direct.PtrTo("IDLE_SLOTS_ONLY"), pbVal: pb.Reservation_IDLE_SLOTS_ONLY},
			{krmVal: direct.PtrTo("ALL_SLOTS"), pbVal: pb.Reservation_ALL_SLOTS},
		}

		for _, tc := range cases {
			mapCtx := &direct.MapContext{}
			pbOut := BigQueryReservationReservationSpec_v1beta1_ToProto(mapCtx, &krm.BigQueryReservationReservationSpec{
				ScalingMode: tc.krmVal,
			})
			if mapCtx.Err() != nil {
				t.Fatalf("ToProto(%v) failed: %v", tc.krmVal, mapCtx.Err())
			}
			if pbOut.ScalingMode != tc.pbVal {
				t.Errorf("ToProto(%v) = %v, want %v", tc.krmVal, pbOut.ScalingMode, tc.pbVal)
			}

			krmOut := BigQueryReservationReservationSpec_v1beta1_FromProto(mapCtx, pbOut)
			if mapCtx.Err() != nil {
				t.Fatalf("FromProto(%v) failed: %v", tc.pbVal, mapCtx.Err())
			}
			if tc.krmVal == nil {
				if krmOut.ScalingMode != nil {
					t.Errorf("FromProto(UNSPECIFIED) = %q, want nil", *krmOut.ScalingMode)
				}
			} else if krmOut.ScalingMode == nil || *krmOut.ScalingMode != *tc.krmVal {
				t.Errorf("FromProto(%v) = %v, want %q", tc.pbVal, krmOut.ScalingMode, *tc.krmVal)
			}
		}
	})

	t.Run("ObservedState exposes server-populated autoscale currentSlots alongside maxSlots", func(t *testing.T) {
		mapCtx := &direct.MapContext{}
		obs := BigQueryReservationReservationObservedState_v1beta1_FromProto(mapCtx, &pb.Reservation{
			MaxSlots:    proto.Int64(100),
			ScalingMode: pb.Reservation_AUTOSCALE_ONLY,
			Autoscale: &pb.Reservation_Autoscale{
				MaxSlots:     0,
				CurrentSlots: 40,
			},
		})
		if mapCtx.Err() != nil {
			t.Fatalf("ObservedState_FromProto failed: %v", mapCtx.Err())
		}
		if obs == nil || obs.Autoscale == nil || obs.Autoscale.CurrentSlots == nil || *obs.Autoscale.CurrentSlots != 40 {
			t.Errorf("expected observedState.autoscale.currentSlots = 40, got %+v", obs)
		}
	})
}
