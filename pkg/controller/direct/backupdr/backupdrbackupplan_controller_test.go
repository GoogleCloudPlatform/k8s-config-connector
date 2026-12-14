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
	tests := []struct {
		name string
		a    []*pb.BackupRule
		b    []*pb.BackupRule
		want bool
	}{
		{
			name: "both nil",
			a:    nil,
			b:    nil,
			want: true,
		},
		{
			name: "both empty",
			a:    []*pb.BackupRule{},
			b:    []*pb.BackupRule{},
			want: true,
		},
		{
			name: "different lengths",
			a: []*pb.BackupRule{
				{RuleId: "rule-1", BackupRetentionDays: 5},
			},
			b:    []*pb.BackupRule{},
			want: false,
		},
		{
			name: "equal rules",
			a: []*pb.BackupRule{
				{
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
				},
			},
			b: []*pb.BackupRule{
				{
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
				},
			},
			want: true,
		},
		{
			name: "different rules",
			a: []*pb.BackupRule{
				{RuleId: "rule-1", BackupRetentionDays: 5},
			},
			b: []*pb.BackupRule{
				{RuleId: "rule-1", BackupRetentionDays: 10},
			},
			want: false,
		},
		{
			name: "equal rules with marshaled actual having sizeCache populated",
			a: []*pb.BackupRule{
				{RuleId: "rule-1", BackupRetentionDays: 5},
			},
			b: func() []*pb.BackupRule {
				rule := &pb.BackupRule{RuleId: "rule-1", BackupRetentionDays: 5}
				// Marshal populates internal sizeCache
				_, _ = proto.Marshal(rule)
				return []*pb.BackupRule{rule}
			}(),
			want: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := backupRulesEqual(tc.a, tc.b)
			if got != tc.want {
				t.Errorf("backupRulesEqual() = %v, want %v", got, tc.want)
			}
		})
	}
}
