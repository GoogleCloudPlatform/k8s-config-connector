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

package backupdr

import (
	"testing"

	pb "cloud.google.com/go/backupdr/apiv1/backupdrpb"
	"google.golang.org/protobuf/proto"
)

func TestBackupRulesEqual(t *testing.T) {
	rule1 := &pb.BackupRule{
		RuleId:              "rule-1",
		BackupRetentionDays: 5,
		BackupScheduleOneof: &pb.BackupRule_StandardSchedule{
			StandardSchedule: &pb.StandardSchedule{
				RecurrenceType:  pb.StandardSchedule_HOURLY,
				HourlyFrequency: 6,
				TimeZone:        "UTC",
				BackupWindow: &pb.BackupWindow{
					StartHourOfDay: 1,
					EndHourOfDay:   23,
				},
			},
		},
	}

	rule1Clone := proto.Clone(rule1).(*pb.BackupRule)
	rule2 := proto.Clone(rule1).(*pb.BackupRule)
	rule2.BackupRetentionDays = 10

	tests := []struct {
		name    string
		desired []*pb.BackupRule
		actual  []*pb.BackupRule
		want    bool
	}{
		{
			name:    "both empty",
			desired: []*pb.BackupRule{},
			actual:  []*pb.BackupRule{},
			want:    true,
		},
		{
			name:    "both nil",
			desired: nil,
			actual:  nil,
			want:    true,
		},
		{
			name:    "identical rules",
			desired: []*pb.BackupRule{rule1},
			actual:  []*pb.BackupRule{rule1Clone},
			want:    true,
		},
		{
			name:    "different count",
			desired: []*pb.BackupRule{rule1},
			actual:  []*pb.BackupRule{rule1, rule2},
			want:    false,
		},
		{
			name:    "different field",
			desired: []*pb.BackupRule{rule1},
			actual:  []*pb.BackupRule{rule2},
			want:    false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := backupRulesEqual(tc.desired, tc.actual)
			if got != tc.want {
				t.Errorf("backupRulesEqual() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestLabelsEqual(t *testing.T) {
	tests := []struct {
		name string
		a    map[string]string
		b    map[string]string
		want bool
	}{
		{
			name: "both nil",
			a:    nil,
			b:    nil,
			want: true,
		},
		{
			name: "nil and empty map",
			a:    nil,
			b:    map[string]string{},
			want: true,
		},
		{
			name: "identical maps",
			a:    map[string]string{"foo": "bar"},
			b:    map[string]string{"foo": "bar"},
			want: true,
		},
		{
			name: "different maps",
			a:    map[string]string{"foo": "bar"},
			b:    map[string]string{"foo": "baz"},
			want: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := labelsEqual(tc.a, tc.b)
			if got != tc.want {
				t.Errorf("labelsEqual() = %v, want %v", got, tc.want)
			}
		})
	}
}
