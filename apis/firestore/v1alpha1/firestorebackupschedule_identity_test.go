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

package v1alpha1

import (
	"context"
	"testing"

	firestorev1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/firestore/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func TestFirestoreBackupScheduleIdentity_FromExternal(t *testing.T) {
	tests := []struct {
		name    string
		ref     string
		wantErr bool
		want    *FirestoreBackupScheduleIdentity
	}{
		{
			name: "valid reference",
			ref:  "projects/my-project/databases/my-database/backupSchedules/my-schedule",
			want: &FirestoreBackupScheduleIdentity{
				Project:        "my-project",
				Database:       "my-database",
				BackupSchedule: "my-schedule",
			},
		},
		{
			name:    "invalid reference format",
			ref:     "invalid/format",
			wantErr: true,
		},
		{
			name: "full url",
			ref:  "https://firestore.googleapis.com/projects/my-project/databases/my-database/backupSchedules/my-schedule",
			want: &FirestoreBackupScheduleIdentity{
				Project:        "my-project",
				Database:       "my-database",
				BackupSchedule: "my-schedule",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			i := &FirestoreBackupScheduleIdentity{}
			err := i.FromExternal(tt.ref)
			if (err != nil) != tt.wantErr {
				t.Errorf("FromExternal() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if !tt.wantErr {
				if i.Project != tt.want.Project {
					t.Errorf("Project = %v, want %v", i.Project, tt.want.Project)
				}
				if i.Database != tt.want.Database {
					t.Errorf("Database = %v, want %v", i.Database, tt.want.Database)
				}
				if i.BackupSchedule != tt.want.BackupSchedule {
					t.Errorf("BackupSchedule = %v, want %v", i.BackupSchedule, tt.want.BackupSchedule)
				}
			}
		})
	}
}

func TestFirestoreBackupSchedule_GetIdentity(t *testing.T) {
	tests := []struct {
		name    string
		obj     *FirestoreBackupSchedule
		want    *FirestoreBackupScheduleIdentity
		wantErr bool
	}{
		{
			name: "resourceID not specified, externalRef in status",
			obj: &FirestoreBackupSchedule{
				ObjectMeta: metav1.ObjectMeta{
					Name: "my-schedule-krm",
				},
				Spec: FirestoreBackupScheduleSpec{
					DatabaseRef: firestorev1beta1.FirestoreDatabaseRef{
						External: "projects/my-project/databases/my-database",
					},
				},
				Status: FirestoreBackupScheduleStatus{
					ExternalRef: direct.PtrTo("projects/my-project/databases/my-database/backupSchedules/server-gen-id"),
				},
			},
			want: &FirestoreBackupScheduleIdentity{
				Project:        "my-project",
				Database:       "my-database",
				BackupSchedule: "server-gen-id",
			},
		},
		{
			name: "resourceID specified in spec, no externalRef",
			obj: &FirestoreBackupSchedule{
				ObjectMeta: metav1.ObjectMeta{
					Name: "my-schedule-krm",
				},
				Spec: FirestoreBackupScheduleSpec{
					ResourceID: direct.PtrTo("existing-schedule-id"),
					DatabaseRef: firestorev1beta1.FirestoreDatabaseRef{
						External: "projects/my-project/databases/my-database",
					},
				},
			},
			want: &FirestoreBackupScheduleIdentity{
				Project:        "my-project",
				Database:       "my-database",
				BackupSchedule: "existing-schedule-id",
			},
		},
		{
			name: "resourceID specified in spec matches status externalRef",
			obj: &FirestoreBackupSchedule{
				ObjectMeta: metav1.ObjectMeta{
					Name: "my-schedule-krm",
				},
				Spec: FirestoreBackupScheduleSpec{
					ResourceID: direct.PtrTo("matching-id"),
					DatabaseRef: firestorev1beta1.FirestoreDatabaseRef{
						External: "projects/my-project/databases/my-database",
					},
				},
				Status: FirestoreBackupScheduleStatus{
					ExternalRef: direct.PtrTo("projects/my-project/databases/my-database/backupSchedules/matching-id"),
				},
			},
			want: &FirestoreBackupScheduleIdentity{
				Project:        "my-project",
				Database:       "my-database",
				BackupSchedule: "matching-id",
			},
		},
		{
			name: "resourceID specified in spec conflicts with status externalRef",
			obj: &FirestoreBackupSchedule{
				ObjectMeta: metav1.ObjectMeta{
					Name: "my-schedule-krm",
				},
				Spec: FirestoreBackupScheduleSpec{
					ResourceID: direct.PtrTo("conflicting-id"),
					DatabaseRef: firestorev1beta1.FirestoreDatabaseRef{
						External: "projects/my-project/databases/my-database",
					},
				},
				Status: FirestoreBackupScheduleStatus{
					ExternalRef: direct.PtrTo("projects/my-project/databases/my-database/backupSchedules/other-id"),
				},
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tt.obj.GetIdentity(context.Background(), nil)
			if (err != nil) != tt.wantErr {
				t.Fatalf("GetIdentity() error = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr {
				gotIdentity := got.(*FirestoreBackupScheduleIdentity)
				if gotIdentity.Project != tt.want.Project {
					t.Errorf("Project = %v, want %v", gotIdentity.Project, tt.want.Project)
				}
				if gotIdentity.Database != tt.want.Database {
					t.Errorf("Database = %v, want %v", gotIdentity.Database, tt.want.Database)
				}
				if gotIdentity.BackupSchedule != tt.want.BackupSchedule {
					t.Errorf("BackupSchedule = %v, want %v", gotIdentity.BackupSchedule, tt.want.BackupSchedule)
				}
			}
		})
	}
}
