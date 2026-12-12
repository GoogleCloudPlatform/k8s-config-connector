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

package mockbigqueryreservation

import (
	"context"
	"strconv"
	"testing"

	pb "cloud.google.com/go/bigquery/reservation/apiv1/reservationpb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/fieldmaskpb"
)

type mockProjectStore struct {
	projectsByID     map[string]*projects.ProjectData
	projectsByNumber map[string]*projects.ProjectData
}

func (m *mockProjectStore) GetProject(projectName *projects.ProjectName) (*projects.ProjectData, error) {
	return m.GetProjectByIDOrNumber(projectName.OriginalValue)
}

func (m *mockProjectStore) GetProjectByID(projectID string) (*projects.ProjectData, error) {
	if p, ok := m.projectsByID[projectID]; ok {
		return p, nil
	}
	return nil, status.Errorf(codes.NotFound, "project %q not found", projectID)
}

func (m *mockProjectStore) GetProjectByNumber(projectNumberAsString string) (*projects.ProjectData, error) {
	if p, ok := m.projectsByNumber[projectNumberAsString]; ok {
		return p, nil
	}
	return nil, status.Errorf(codes.NotFound, "project %q not found", projectNumberAsString)
}

func (m *mockProjectStore) GetProjectByIDOrNumber(projectIDOrNumber string) (*projects.ProjectData, error) {
	if p, ok := m.projectsByID[projectIDOrNumber]; ok {
		return p, nil
	}
	if p, ok := m.projectsByNumber[projectIDOrNumber]; ok {
		return p, nil
	}
	if n, err := strconv.ParseInt(projectIDOrNumber, 10, 64); err == nil {
		return &projects.ProjectData{Number: n, ID: "project-" + projectIDOrNumber}, nil
	}
	return nil, status.Errorf(codes.NotFound, "project %q not found", projectIDOrNumber)
}

func setupMockReservationService() (*MockService, *ReservationV1) {
	store := &mockProjectStore{
		projectsByID: map[string]*projects.ProjectData{
			"test-project": {Number: 1234567890, ID: "test-project"},
		},
		projectsByNumber: map[string]*projects.ProjectData{
			"1234567890": {Number: 1234567890, ID: "test-project"},
		},
	}
	env := &common.MockEnvironment{
		Projects: store,
	}
	st := storage.NewInMemoryStorage()
	svc := &MockService{
		MockEnvironment: env,
		storage:         st,
	}
	return svc, &ReservationV1{MockService: svc}
}

func TestCreateReservationScaling(t *testing.T) {
	ctx := context.Background()
	parent := "projects/test-project/locations/us-west2"

	tests := []struct {
		name           string
		reservation    *pb.Reservation
		wantCode       codes.Code
		wantMaxSlots   *int64
		wantScalingMod pb.Reservation_ScalingMode
	}{
		{
			name: "valid AUTOSCALE_ONLY",
			reservation: &pb.Reservation{
				Edition:         pb.Edition_ENTERPRISE,
				SlotCapacity:    50,
				MaxSlots:        proto.Int64(100),
				ScalingMode:     pb.Reservation_AUTOSCALE_ONLY,
				IgnoreIdleSlots: true,
			},
			wantCode:       codes.OK,
			wantMaxSlots:   proto.Int64(100),
			wantScalingMod: pb.Reservation_AUTOSCALE_ONLY,
		},
		{
			name: "valid IDLE_SLOTS_ONLY",
			reservation: &pb.Reservation{
				Edition:         pb.Edition_ENTERPRISE,
				SlotCapacity:    50,
				MaxSlots:        proto.Int64(100),
				ScalingMode:     pb.Reservation_IDLE_SLOTS_ONLY,
				IgnoreIdleSlots: false,
			},
			wantCode:       codes.OK,
			wantMaxSlots:   proto.Int64(100),
			wantScalingMod: pb.Reservation_IDLE_SLOTS_ONLY,
		},
		{
			name: "valid ALL_SLOTS",
			reservation: &pb.Reservation{
				Edition:         pb.Edition_ENTERPRISE,
				SlotCapacity:    50,
				MaxSlots:        proto.Int64(150),
				ScalingMode:     pb.Reservation_ALL_SLOTS,
				IgnoreIdleSlots: false,
			},
			wantCode:       codes.OK,
			wantMaxSlots:   proto.Int64(150),
			wantScalingMod: pb.Reservation_ALL_SLOTS,
		},
		{
			name: "valid STANDARD edition within limits",
			reservation: &pb.Reservation{
				Edition:         pb.Edition_STANDARD,
				SlotCapacity:    0,
				MaxSlots:        proto.Int64(1600),
				ScalingMode:     pb.Reservation_AUTOSCALE_ONLY,
				IgnoreIdleSlots: true,
			},
			wantCode:       codes.OK,
			wantMaxSlots:   proto.Int64(1600),
			wantScalingMod: pb.Reservation_AUTOSCALE_ONLY,
		},
		{
			name: "max_slots 0 with UNSPECIFIED normalizes to nil",
			reservation: &pb.Reservation{
				Edition:      pb.Edition_ENTERPRISE,
				SlotCapacity: 50,
				MaxSlots:     proto.Int64(0),
				ScalingMode:  pb.Reservation_SCALING_MODE_UNSPECIFIED,
			},
			wantCode:       codes.OK,
			wantMaxSlots:   nil,
			wantScalingMod: pb.Reservation_SCALING_MODE_UNSPECIFIED,
		},
		{
			name: "reject negative max_slots",
			reservation: &pb.Reservation{
				Edition:         pb.Edition_ENTERPRISE,
				MaxSlots:        proto.Int64(-50),
				ScalingMode:     pb.Reservation_AUTOSCALE_ONLY,
				IgnoreIdleSlots: true,
			},
			wantCode: codes.InvalidArgument,
		},
		{
			name: "reject max_slots without scaling_mode",
			reservation: &pb.Reservation{
				Edition:         pb.Edition_ENTERPRISE,
				MaxSlots:        proto.Int64(100),
				IgnoreIdleSlots: true,
			},
			wantCode: codes.InvalidArgument,
		},
		{
			name: "reject scaling_mode without max_slots",
			reservation: &pb.Reservation{
				Edition:         pb.Edition_ENTERPRISE,
				ScalingMode:     pb.Reservation_ALL_SLOTS,
				IgnoreIdleSlots: false,
			},
			wantCode: codes.InvalidArgument,
		},
		{
			name: "reject scaling_mode with max_slots 0",
			reservation: &pb.Reservation{
				Edition:         pb.Edition_ENTERPRISE,
				MaxSlots:        proto.Int64(0),
				ScalingMode:     pb.Reservation_ALL_SLOTS,
				IgnoreIdleSlots: false,
			},
			wantCode: codes.InvalidArgument,
		},
		{
			name: "reject max_slots equal to slot_capacity",
			reservation: &pb.Reservation{
				Edition:         pb.Edition_ENTERPRISE,
				SlotCapacity:    50,
				MaxSlots:        proto.Int64(50),
				ScalingMode:     pb.Reservation_AUTOSCALE_ONLY,
				IgnoreIdleSlots: true,
			},
			wantCode: codes.InvalidArgument,
		},
		{
			name: "reject max_slots less than slot_capacity",
			reservation: &pb.Reservation{
				Edition:         pb.Edition_ENTERPRISE,
				SlotCapacity:    100,
				MaxSlots:        proto.Int64(50),
				ScalingMode:     pb.Reservation_AUTOSCALE_ONLY,
				IgnoreIdleSlots: true,
			},
			wantCode: codes.InvalidArgument,
		},
		{
			name: "reject AUTOSCALE_ONLY with ignore_idle_slots false",
			reservation: &pb.Reservation{
				Edition:         pb.Edition_ENTERPRISE,
				SlotCapacity:    50,
				MaxSlots:        proto.Int64(100),
				ScalingMode:     pb.Reservation_AUTOSCALE_ONLY,
				IgnoreIdleSlots: false,
			},
			wantCode: codes.InvalidArgument,
		},
		{
			name: "reject IDLE_SLOTS_ONLY with ignore_idle_slots true",
			reservation: &pb.Reservation{
				Edition:         pb.Edition_ENTERPRISE,
				SlotCapacity:    50,
				MaxSlots:        proto.Int64(100),
				ScalingMode:     pb.Reservation_IDLE_SLOTS_ONLY,
				IgnoreIdleSlots: true,
			},
			wantCode: codes.InvalidArgument,
		},
		{
			name: "reject ALL_SLOTS with ignore_idle_slots true",
			reservation: &pb.Reservation{
				Edition:         pb.Edition_ENTERPRISE,
				SlotCapacity:    50,
				MaxSlots:        proto.Int64(100),
				ScalingMode:     pb.Reservation_ALL_SLOTS,
				IgnoreIdleSlots: true,
			},
			wantCode: codes.InvalidArgument,
		},
		{
			name: "reject max_slots combined with autoscale.max_slots",
			reservation: &pb.Reservation{
				Edition:         pb.Edition_ENTERPRISE,
				SlotCapacity:    50,
				MaxSlots:        proto.Int64(100),
				ScalingMode:     pb.Reservation_AUTOSCALE_ONLY,
				IgnoreIdleSlots: true,
				Autoscale: &pb.Reservation_Autoscale{
					MaxSlots: 50,
				},
			},
			wantCode: codes.InvalidArgument,
		},
		{
			name: "reject max_slots combined with explicit empty autoscale on Create",
			reservation: &pb.Reservation{
				Edition:         pb.Edition_ENTERPRISE,
				SlotCapacity:    50,
				MaxSlots:        proto.Int64(100),
				ScalingMode:     pb.Reservation_AUTOSCALE_ONLY,
				IgnoreIdleSlots: true,
				Autoscale:       &pb.Reservation_Autoscale{},
			},
			wantCode: codes.InvalidArgument,
		},
		{
			name: "reject STANDARD edition max_slots over 1600",
			reservation: &pb.Reservation{
				Edition:         pb.Edition_STANDARD,
				SlotCapacity:    0,
				MaxSlots:        proto.Int64(1650),
				ScalingMode:     pb.Reservation_AUTOSCALE_ONLY,
				IgnoreIdleSlots: true,
			},
			wantCode: codes.InvalidArgument,
		},
		{
			name: "reject STANDARD edition non-zero slot_capacity",
			reservation: &pb.Reservation{
				Edition:         pb.Edition_STANDARD,
				SlotCapacity:    50,
				MaxSlots:        proto.Int64(100),
				ScalingMode:     pb.Reservation_AUTOSCALE_ONLY,
				IgnoreIdleSlots: true,
			},
			wantCode: codes.InvalidArgument,
		},
		{
			name: "reject STANDARD edition ALL_SLOTS scaling_mode",
			reservation: &pb.Reservation{
				Edition:         pb.Edition_STANDARD,
				SlotCapacity:    0,
				MaxSlots:        proto.Int64(100),
				ScalingMode:     pb.Reservation_ALL_SLOTS,
				IgnoreIdleSlots: false,
			},
			wantCode: codes.InvalidArgument,
		},
		{
			name: "reject STANDARD edition IDLE_SLOTS_ONLY scaling_mode",
			reservation: &pb.Reservation{
				Edition:         pb.Edition_STANDARD,
				SlotCapacity:    0,
				MaxSlots:        proto.Int64(100),
				ScalingMode:     pb.Reservation_IDLE_SLOTS_ONLY,
				IgnoreIdleSlots: false,
			},
			wantCode: codes.InvalidArgument,
		},
	}

	for i, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, server := setupMockReservationService()
			resID := "res-" + strconv.Itoa(i)
			created, err := server.CreateReservation(ctx, &pb.CreateReservationRequest{
				Parent:        parent,
				ReservationId: resID,
				Reservation:   tc.reservation,
			})
			if gotCode := status.Code(err); gotCode != tc.wantCode {
				t.Fatalf("CreateReservation code = %v (err=%v), want %v", gotCode, err, tc.wantCode)
			}
			if tc.wantCode != codes.OK {
				return
			}
			if tc.wantMaxSlots == nil {
				if created.MaxSlots != nil {
					t.Errorf("created.MaxSlots = %d, want nil", *created.MaxSlots)
				}
			} else if created.MaxSlots == nil || *created.MaxSlots != *tc.wantMaxSlots {
				t.Errorf("created.MaxSlots = %v, want %d", created.MaxSlots, *tc.wantMaxSlots)
			}
			if created.ScalingMode != tc.wantScalingMod {
				t.Errorf("created.ScalingMode = %v, want %v", created.ScalingMode, tc.wantScalingMod)
			}
		})
	}
}

func TestUpdateReservationScaling(t *testing.T) {
	ctx := context.Background()
	parent := "projects/test-project/locations/us-west2"

	t.Run("update maxSlots, scalingMode, and disablement via nil and 0", func(t *testing.T) {
		_, server := setupMockReservationService()
		created, err := server.CreateReservation(ctx, &pb.CreateReservationRequest{
			Parent:        parent,
			ReservationId: "res-lifecycle",
			Reservation: &pb.Reservation{
				Edition:         pb.Edition_ENTERPRISE,
				SlotCapacity:    50,
				MaxSlots:        proto.Int64(100),
				ScalingMode:     pb.Reservation_AUTOSCALE_ONLY,
				IgnoreIdleSlots: true,
			},
		})
		if err != nil {
			t.Fatalf("CreateReservation failed: %v", err)
		}

		// Update to ALL_SLOTS + ignore_idle_slots=false + max_slots=150
		updated, err := server.UpdateReservation(ctx, &pb.UpdateReservationRequest{
			Reservation: &pb.Reservation{
				Name:            created.Name,
				MaxSlots:        proto.Int64(150),
				ScalingMode:     pb.Reservation_ALL_SLOTS,
				IgnoreIdleSlots: false,
			},
			UpdateMask: &fieldmaskpb.FieldMask{
				Paths: []string{"max_slots", "scaling_mode", "ignore_idle_slots"},
			},
		})
		if err != nil {
			t.Fatalf("UpdateReservation to ALL_SLOTS failed: %v", err)
		}
		if updated.GetMaxSlots() != 150 || updated.GetScalingMode() != pb.Reservation_ALL_SLOTS || updated.GetIgnoreIdleSlots() {
			t.Fatalf("unexpected updated reservation: %+v", updated)
		}

		// Reject partial disablement (clearing only max_slots without scaling_mode)
		_, err = server.UpdateReservation(ctx, &pb.UpdateReservationRequest{
			Reservation: &pb.Reservation{
				Name:     created.Name,
				MaxSlots: proto.Int64(0),
			},
			UpdateMask: &fieldmaskpb.FieldMask{
				Paths: []string{"max_slots"},
			},
		})
		if status.Code(err) != codes.InvalidArgument {
			t.Fatalf("expected InvalidArgument on partial disablement, got %v", err)
		}

		// Reject invalid update: max_slots == slot_capacity
		_, err = server.UpdateReservation(ctx, &pb.UpdateReservationRequest{
			Reservation: &pb.Reservation{
				Name:     created.Name,
				MaxSlots: proto.Int64(50),
			},
			UpdateMask: &fieldmaskpb.FieldMask{
				Paths: []string{"max_slots"},
			},
		})
		if status.Code(err) != codes.InvalidArgument {
			t.Fatalf("expected InvalidArgument when max_slots == slot_capacity, got %v", err)
		}

		// Reject invalid update: ignore_idle_slots mismatch
		_, err = server.UpdateReservation(ctx, &pb.UpdateReservationRequest{
			Reservation: &pb.Reservation{
				Name:            created.Name,
				IgnoreIdleSlots: true,
			},
			UpdateMask: &fieldmaskpb.FieldMask{
				Paths: []string{"ignore_idle_slots"},
			},
		})
		if status.Code(err) != codes.InvalidArgument {
			t.Fatalf("expected InvalidArgument on ignore_idle_slots mismatch, got %v", err)
		}

		// Disable using explicit max_slots=0 and SCALING_MODE_UNSPECIFIED -> normalizes to nil
		disabledZero, err := server.UpdateReservation(ctx, &pb.UpdateReservationRequest{
			Reservation: &pb.Reservation{
				Name:        created.Name,
				MaxSlots:    proto.Int64(0),
				ScalingMode: pb.Reservation_SCALING_MODE_UNSPECIFIED,
			},
			UpdateMask: &fieldmaskpb.FieldMask{
				Paths: []string{"max_slots", "scaling_mode"},
			},
		})
		if err != nil {
			t.Fatalf("disable via max_slots=0 failed: %v", err)
		}
		if disabledZero.MaxSlots != nil || disabledZero.ScalingMode != pb.Reservation_SCALING_MODE_UNSPECIFIED {
			t.Errorf("expected nil MaxSlots and UNSPECIFIED ScalingMode, got MaxSlots=%v ScalingMode=%v", disabledZero.MaxSlots, disabledZero.ScalingMode)
		}

		// Re-enable IDLE_SLOTS_ONLY, then disable via nil MaxSlots + UNSPECIFIED
		if _, err := server.UpdateReservation(ctx, &pb.UpdateReservationRequest{
			Reservation: &pb.Reservation{
				Name:        created.Name,
				MaxSlots:    proto.Int64(200),
				ScalingMode: pb.Reservation_IDLE_SLOTS_ONLY,
			},
			UpdateMask: &fieldmaskpb.FieldMask{
				Paths: []string{"max_slots", "scaling_mode"},
			},
		}); err != nil {
			t.Fatalf("re-enable IDLE_SLOTS_ONLY failed: %v", err)
		}

		disabledNil, err := server.UpdateReservation(ctx, &pb.UpdateReservationRequest{
			Reservation: &pb.Reservation{
				Name:        created.Name,
				MaxSlots:    nil,
				ScalingMode: pb.Reservation_SCALING_MODE_UNSPECIFIED,
			},
			UpdateMask: &fieldmaskpb.FieldMask{
				Paths: []string{"max_slots", "scaling_mode"},
			},
		})
		if err != nil {
			t.Fatalf("disable via nil max_slots failed: %v", err)
		}
		if disabledNil.MaxSlots != nil || disabledNil.ScalingMode != pb.Reservation_SCALING_MODE_UNSPECIFIED {
			t.Errorf("expected nil MaxSlots and UNSPECIFIED ScalingMode, got MaxSlots=%v ScalingMode=%v", disabledNil.MaxSlots, disabledNil.ScalingMode)
		}
	})

	t.Run("tolerates server-populated autoscale currentSlots on stored reservation during update", func(t *testing.T) {
		svc, server := setupMockReservationService()
		created, err := server.CreateReservation(ctx, &pb.CreateReservationRequest{
			Parent:        parent,
			ReservationId: "res-server-autoscale",
			Reservation: &pb.Reservation{
				Edition:         pb.Edition_ENTERPRISE,
				SlotCapacity:    50,
				MaxSlots:        proto.Int64(100),
				ScalingMode:     pb.Reservation_AUTOSCALE_ONLY,
				IgnoreIdleSlots: true,
			},
		})
		if err != nil {
			t.Fatalf("CreateReservation failed: %v", err)
		}

		// Simulate server-populated Autoscale{MaxSlots: 0, CurrentSlots: 25}
		stored := proto.CloneOf(created)
		stored.Autoscale = &pb.Reservation_Autoscale{
			MaxSlots:     0,
			CurrentSlots: 25,
		}
		if err := svc.storage.Update(ctx, created.Name, stored); err != nil {
			t.Fatalf("storage.Update failed: %v", err)
		}

		updated, err := server.UpdateReservation(ctx, &pb.UpdateReservationRequest{
			Reservation: &pb.Reservation{
				Name:     created.Name,
				MaxSlots: proto.Int64(150),
			},
			UpdateMask: &fieldmaskpb.FieldMask{
				Paths: []string{"max_slots"},
			},
		})
		if err != nil {
			t.Fatalf("UpdateReservation with server-populated autoscale failed: %v", err)
		}
		if updated.GetMaxSlots() != 150 {
			t.Errorf("expected MaxSlots=150, got %d", updated.GetMaxSlots())
		}
		if updated.GetAutoscale().GetCurrentSlots() != 25 || updated.GetAutoscale().GetMaxSlots() != 0 {
			t.Errorf("expected preserved Autoscale{MaxSlots:0, CurrentSlots:25}, got %+v", updated.GetAutoscale())
		}

		// Setting autoscale.max_slots > 0 while max_slots is active must still be rejected
		_, err = server.UpdateReservation(ctx, &pb.UpdateReservationRequest{
			Reservation: &pb.Reservation{
				Name: created.Name,
				Autoscale: &pb.Reservation_Autoscale{
					MaxSlots: 50,
				},
			},
			UpdateMask: &fieldmaskpb.FieldMask{
				Paths: []string{"autoscale"},
			},
		})
		if status.Code(err) != codes.InvalidArgument {
			t.Fatalf("expected InvalidArgument when adding autoscale.max_slots alongside max_slots, got %v", err)
		}
	})

	t.Run("atomic migration between autoscale and max_slots", func(t *testing.T) {
		_, server := setupMockReservationService()
		created, err := server.CreateReservation(ctx, &pb.CreateReservationRequest{
			Parent:        parent,
			ReservationId: "res-migrate",
			Reservation: &pb.Reservation{
				Edition:         pb.Edition_ENTERPRISE,
				SlotCapacity:    50,
				IgnoreIdleSlots: false,
				Autoscale: &pb.Reservation_Autoscale{
					MaxSlots: 100,
				},
			},
		})
		if err != nil {
			t.Fatalf("CreateReservation failed: %v", err)
		}

		// Without clearing autoscale in updateMask, enabling max_slots must fail
		_, err = server.UpdateReservation(ctx, &pb.UpdateReservationRequest{
			Reservation: &pb.Reservation{
				Name:        created.Name,
				MaxSlots:    proto.Int64(200),
				ScalingMode: pb.Reservation_ALL_SLOTS,
			},
			UpdateMask: &fieldmaskpb.FieldMask{
				Paths: []string{"max_slots", "scaling_mode"},
			},
		})
		if status.Code(err) != codes.InvalidArgument {
			t.Fatalf("expected InvalidArgument without clearing autoscale, got %v", err)
		}

		// Atomic migration: autoscale -> max_slots + scaling_mode
		migratedToMaxSlots, err := server.UpdateReservation(ctx, &pb.UpdateReservationRequest{
			Reservation: &pb.Reservation{
				Name:        created.Name,
				Autoscale:   nil,
				MaxSlots:    proto.Int64(200),
				ScalingMode: pb.Reservation_ALL_SLOTS,
			},
			UpdateMask: &fieldmaskpb.FieldMask{
				Paths: []string{"autoscale", "max_slots", "scaling_mode"},
			},
		})
		if err != nil {
			t.Fatalf("atomic migration autoscale -> max_slots failed: %v", err)
		}
		if migratedToMaxSlots.GetMaxSlots() != 200 || migratedToMaxSlots.GetScalingMode() != pb.Reservation_ALL_SLOTS || migratedToMaxSlots.GetAutoscale() != nil {
			t.Fatalf("unexpected state after migration to max_slots: %+v", migratedToMaxSlots)
		}

		// Atomic reverse migration: max_slots + scaling_mode -> autoscale
		migratedToAutoscale, err := server.UpdateReservation(ctx, &pb.UpdateReservationRequest{
			Reservation: &pb.Reservation{
				Name:        created.Name,
				MaxSlots:    proto.Int64(0),
				ScalingMode: pb.Reservation_SCALING_MODE_UNSPECIFIED,
				Autoscale: &pb.Reservation_Autoscale{
					MaxSlots: 100,
				},
			},
			UpdateMask: &fieldmaskpb.FieldMask{
				Paths: []string{"autoscale", "max_slots", "scaling_mode"},
			},
		})
		if err != nil {
			t.Fatalf("atomic reverse migration max_slots -> autoscale failed: %v", err)
		}
		if migratedToAutoscale.MaxSlots != nil || migratedToAutoscale.ScalingMode != pb.Reservation_SCALING_MODE_UNSPECIFIED || migratedToAutoscale.GetAutoscale().GetMaxSlots() != 100 {
			t.Fatalf("unexpected state after reverse migration to autoscale: %+v", migratedToAutoscale)
		}
	})
}
