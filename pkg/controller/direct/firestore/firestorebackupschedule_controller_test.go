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

package firestore

import (
	"context"
	"strings"
	"testing"
	"time"

	pb "cloud.google.com/go/firestore/apiv1/admin/adminpb"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/firestore/v1alpha1"
	"google.golang.org/genproto/googleapis/type/dayofweek"
	"google.golang.org/protobuf/types/known/durationpb"
)

func TestFirestoreBackupSchedule_ImmutableRecurrence(t *testing.T) {
	actual := &pb.BackupSchedule{
		Name:      "projects/test-project/databases/(default)/backupSchedules/sched-1",
		Retention: durationpb.New(7 * 24 * time.Hour),
		Recurrence: &pb.BackupSchedule_WeeklyRecurrence{
			WeeklyRecurrence: &pb.WeeklyRecurrence{
				Day: dayofweek.DayOfWeek_MONDAY,
			},
		},
	}

	t.Run("rejects changed recurrence", func(t *testing.T) {
		desired := &pb.BackupSchedule{
			Name:      "projects/test-project/databases/(default)/backupSchedules/sched-1",
			Retention: durationpb.New(7 * 24 * time.Hour),
			Recurrence: &pb.BackupSchedule_WeeklyRecurrence{
				WeeklyRecurrence: &pb.WeeklyRecurrence{
					Day: dayofweek.DayOfWeek_TUESDAY,
				},
			},
		}

		adapter := &firestoreBackupScheduleAdapter{
			id: &krm.FirestoreBackupScheduleIdentity{
				Project:        "test-project",
				Database:       "(default)",
				BackupSchedule: "sched-1",
			},
			actual:  actual,
			desired: desired,
		}

		err := adapter.Update(context.Background(), nil)
		if err == nil {
			t.Fatalf("expected error when recurrence changes, got nil")
		}
		if !strings.Contains(err.Error(), "immutable") {
			t.Errorf("expected error to mention immutable, got %v", err)
		}
	})
}
