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
	"slices"
	"strings"
	"testing"

	pb "cloud.google.com/go/bigquery/reservation/apiv1/reservationpb"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/bigqueryreservation/v1beta1"
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/google/go-cmp/cmp"
	"google.golang.org/protobuf/testing/protocmp"
)

func TestBigQueryReservationAssignmentSpec_JobType_ToProto(t *testing.T) {
	tests := []struct {
		name               string
		in                 *krm.BigQueryReservationAssignmentSpec
		want               *pb.Assignment
		wantEnumNumber     int32
		wantErr            bool
		wantErrSubstrings  []string
		checkEnumNumberVal bool
	}{
		{
			name: "BACKGROUND_COLUMN_METADATA_INDEX",
			in: &krm.BigQueryReservationAssignmentSpec{
				JobType: direct.PtrTo("BACKGROUND_COLUMN_METADATA_INDEX"),
			},
			want: &pb.Assignment{
				JobType: pb.Assignment_BACKGROUND_COLUMN_METADATA_INDEX,
			},
			wantEnumNumber:     8,
			checkEnumNumberVal: true,
		},
		{
			name: "JOB_TYPE_UNSPECIFIED",
			in: &krm.BigQueryReservationAssignmentSpec{
				JobType: direct.PtrTo("JOB_TYPE_UNSPECIFIED"),
			},
			want: &pb.Assignment{
				JobType: pb.Assignment_JOB_TYPE_UNSPECIFIED,
			},
		},
		{
			name: "PIPELINE",
			in: &krm.BigQueryReservationAssignmentSpec{
				JobType: direct.PtrTo("PIPELINE"),
			},
			want: &pb.Assignment{
				JobType: pb.Assignment_PIPELINE,
			},
		},
		{
			name: "QUERY",
			in: &krm.BigQueryReservationAssignmentSpec{
				JobType: direct.PtrTo("QUERY"),
			},
			want: &pb.Assignment{
				JobType: pb.Assignment_QUERY,
			},
		},
		{
			name: "ML_EXTERNAL",
			in: &krm.BigQueryReservationAssignmentSpec{
				JobType: direct.PtrTo("ML_EXTERNAL"),
			},
			want: &pb.Assignment{
				JobType: pb.Assignment_ML_EXTERNAL,
			},
		},
		{
			name: "BACKGROUND",
			in: &krm.BigQueryReservationAssignmentSpec{
				JobType: direct.PtrTo("BACKGROUND"),
			},
			want: &pb.Assignment{
				JobType: pb.Assignment_BACKGROUND,
			},
		},
		{
			name: "CONTINUOUS",
			in: &krm.BigQueryReservationAssignmentSpec{
				JobType: direct.PtrTo("CONTINUOUS"),
			},
			want: &pb.Assignment{
				JobType: pb.Assignment_CONTINUOUS,
			},
		},
		{
			name: "BACKGROUND_CHANGE_DATA_CAPTURE",
			in: &krm.BigQueryReservationAssignmentSpec{
				JobType: direct.PtrTo("BACKGROUND_CHANGE_DATA_CAPTURE"),
			},
			want: &pb.Assignment{
				JobType: pb.Assignment_BACKGROUND_CHANGE_DATA_CAPTURE,
			},
		},
		{
			name: "BACKGROUND_SEARCH_INDEX_REFRESH",
			in: &krm.BigQueryReservationAssignmentSpec{
				JobType: direct.PtrTo("BACKGROUND_SEARCH_INDEX_REFRESH"),
			},
			want: &pb.Assignment{
				JobType: pb.Assignment_BACKGROUND_SEARCH_INDEX_REFRESH,
			},
		},
		{
			name: "AUTOMATIC_MATERIALIZED_VIEW_REFRESH",
			in: &krm.BigQueryReservationAssignmentSpec{
				JobType: direct.PtrTo("AUTOMATIC_MATERIALIZED_VIEW_REFRESH"),
			},
			want: &pb.Assignment{
				JobType: pb.Assignment_AUTOMATIC_MATERIALIZED_VIEW_REFRESH,
			},
		},
		{
			name: "nil_jobType",
			in:   &krm.BigQueryReservationAssignmentSpec{},
			want: &pb.Assignment{
				JobType: pb.Assignment_JOB_TYPE_UNSPECIFIED,
			},
		},
		{
			name: "empty_jobType",
			in: &krm.BigQueryReservationAssignmentSpec{
				JobType: direct.PtrTo(""),
			},
			want: &pb.Assignment{
				JobType: pb.Assignment_JOB_TYPE_UNSPECIFIED,
			},
		},
		{
			name: "nil_spec",
			in:   nil,
			want: nil,
		},
		{
			name: "invalid_jobType",
			in: &krm.BigQueryReservationAssignmentSpec{
				JobType: direct.PtrTo("INVALID_JOB_TYPE"),
			},
			want: &pb.Assignment{
				JobType: pb.Assignment_JOB_TYPE_UNSPECIFIED,
			},
			wantErr: true,
			wantErrSubstrings: []string{
				"unknown enum value",
				"BACKGROUND_COLUMN_METADATA_INDEX",
			},
		},
		{
			name: "lowercase_jobType_rejected",
			in: &krm.BigQueryReservationAssignmentSpec{
				JobType: direct.PtrTo("background_column_metadata_index"),
			},
			want: &pb.Assignment{
				JobType: pb.Assignment_JOB_TYPE_UNSPECIFIED,
			},
			wantErr: true,
			wantErrSubstrings: []string{
				"unknown enum value",
				"BACKGROUND_COLUMN_METADATA_INDEX",
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			mapCtx := &direct.MapContext{}
			got := BigQueryReservationAssignmentSpec_ToProto(mapCtx, tc.in)

			err := mapCtx.Err()
			if (err != nil) != tc.wantErr {
				t.Fatalf("mapCtx.Err() = %v, wantErr %v", err, tc.wantErr)
			}
			if tc.wantErr {
				for _, substr := range tc.wantErrSubstrings {
					if !strings.Contains(err.Error(), substr) {
						t.Errorf("mapCtx.Err() = %q, want substring %q", err.Error(), substr)
					}
				}
			}

			if diff := cmp.Diff(tc.want, got, protocmp.Transform()); diff != "" {
				t.Errorf("BigQueryReservationAssignmentSpec_ToProto() mismatch (-want +got):\n%s", diff)
			}
			if tc.checkEnumNumberVal && int32(got.GetJobType()) != tc.wantEnumNumber {
				t.Errorf("int32(got.GetJobType()) = %d, want %d", int32(got.GetJobType()), tc.wantEnumNumber)
			}
		})
	}
}

func TestBigQueryReservationAssignmentSpec_JobType_FromProto(t *testing.T) {
	tests := []struct {
		name              string
		in                *pb.Assignment
		want              *krm.BigQueryReservationAssignmentSpec
		wantErr           bool
		wantErrSubstrings []string
	}{
		{
			name: "BACKGROUND_COLUMN_METADATA_INDEX",
			in: &pb.Assignment{
				JobType: pb.Assignment_BACKGROUND_COLUMN_METADATA_INDEX,
			},
			want: &krm.BigQueryReservationAssignmentSpec{
				JobType: direct.PtrTo("BACKGROUND_COLUMN_METADATA_INDEX"),
			},
		},
		{
			name: "PIPELINE",
			in: &pb.Assignment{
				JobType: pb.Assignment_PIPELINE,
			},
			want: &krm.BigQueryReservationAssignmentSpec{
				JobType: direct.PtrTo("PIPELINE"),
			},
		},
		{
			name: "QUERY",
			in: &pb.Assignment{
				JobType: pb.Assignment_QUERY,
			},
			want: &krm.BigQueryReservationAssignmentSpec{
				JobType: direct.PtrTo("QUERY"),
			},
		},
		{
			name: "ML_EXTERNAL",
			in: &pb.Assignment{
				JobType: pb.Assignment_ML_EXTERNAL,
			},
			want: &krm.BigQueryReservationAssignmentSpec{
				JobType: direct.PtrTo("ML_EXTERNAL"),
			},
		},
		{
			name: "BACKGROUND",
			in: &pb.Assignment{
				JobType: pb.Assignment_BACKGROUND,
			},
			want: &krm.BigQueryReservationAssignmentSpec{
				JobType: direct.PtrTo("BACKGROUND"),
			},
		},
		{
			name: "CONTINUOUS",
			in: &pb.Assignment{
				JobType: pb.Assignment_CONTINUOUS,
			},
			want: &krm.BigQueryReservationAssignmentSpec{
				JobType: direct.PtrTo("CONTINUOUS"),
			},
		},
		{
			name: "BACKGROUND_CHANGE_DATA_CAPTURE",
			in: &pb.Assignment{
				JobType: pb.Assignment_BACKGROUND_CHANGE_DATA_CAPTURE,
			},
			want: &krm.BigQueryReservationAssignmentSpec{
				JobType: direct.PtrTo("BACKGROUND_CHANGE_DATA_CAPTURE"),
			},
		},
		{
			name: "BACKGROUND_SEARCH_INDEX_REFRESH",
			in: &pb.Assignment{
				JobType: pb.Assignment_BACKGROUND_SEARCH_INDEX_REFRESH,
			},
			want: &krm.BigQueryReservationAssignmentSpec{
				JobType: direct.PtrTo("BACKGROUND_SEARCH_INDEX_REFRESH"),
			},
		},
		{
			name: "AUTOMATIC_MATERIALIZED_VIEW_REFRESH",
			in: &pb.Assignment{
				JobType: pb.Assignment_AUTOMATIC_MATERIALIZED_VIEW_REFRESH,
			},
			want: &krm.BigQueryReservationAssignmentSpec{
				JobType: direct.PtrTo("AUTOMATIC_MATERIALIZED_VIEW_REFRESH"),
			},
		},
		{
			name: "JOB_TYPE_UNSPECIFIED",
			in: &pb.Assignment{
				JobType: pb.Assignment_JOB_TYPE_UNSPECIFIED,
			},
			want: &krm.BigQueryReservationAssignmentSpec{
				JobType: nil,
			},
		},
		{
			name: "nil_proto",
			in:   nil,
			want: nil,
		},
		{
			name: "undefined_enum_gap_5",
			in: &pb.Assignment{
				JobType: pb.Assignment_JobType(5),
			},
			want: &krm.BigQueryReservationAssignmentSpec{
				JobType: nil,
			},
			wantErr: true,
			wantErrSubstrings: []string{
				"unknown enum value",
			},
		},
		{
			name: "undefined_enum_999",
			in: &pb.Assignment{
				JobType: pb.Assignment_JobType(999),
			},
			want: &krm.BigQueryReservationAssignmentSpec{
				JobType: nil,
			},
			wantErr: true,
			wantErrSubstrings: []string{
				"unknown enum value",
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			mapCtx := &direct.MapContext{}
			got := BigQueryReservationAssignmentSpec_FromProto(mapCtx, tc.in)

			err := mapCtx.Err()
			if (err != nil) != tc.wantErr {
				t.Fatalf("mapCtx.Err() = %v, wantErr %v", err, tc.wantErr)
			}
			if tc.wantErr {
				for _, substr := range tc.wantErrSubstrings {
					if !strings.Contains(err.Error(), substr) {
						t.Errorf("mapCtx.Err() = %q, want substring %q", err.Error(), substr)
					}
				}
			}

			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Errorf("BigQueryReservationAssignmentSpec_FromProto() mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestBigQueryReservationAssignmentSpec_JobType_RoundTrip(t *testing.T) {
	t.Run("full_spec_BACKGROUND_COLUMN_METADATA_INDEX", func(t *testing.T) {
		in := &krm.BigQueryReservationAssignmentSpec{
			Assignee: &krm.Assignee{
				ProjectRef: &refsv1beta1.ProjectRef{
					External: "test-project",
				},
			},
			JobType: direct.PtrTo("BACKGROUND_COLUMN_METADATA_INDEX"),
		}
		wantProto := &pb.Assignment{
			Assignee: "projects/test-project",
			JobType:  pb.Assignment_BACKGROUND_COLUMN_METADATA_INDEX,
		}

		toProtoCtx := &direct.MapContext{}
		gotProto := BigQueryReservationAssignmentSpec_ToProto(toProtoCtx, in)
		if err := toProtoCtx.Err(); err != nil {
			t.Fatalf("ToProto error: %v", err)
		}
		if diff := cmp.Diff(wantProto, gotProto, protocmp.Transform()); diff != "" {
			t.Fatalf("ToProto mismatch (-want +got):\n%s", diff)
		}
		if int32(gotProto.GetJobType()) != 8 {
			t.Fatalf("int32(gotProto.GetJobType()) = %d, want 8", int32(gotProto.GetJobType()))
		}

		fromProtoCtx := &direct.MapContext{}
		roundTrippedSpec := BigQueryReservationAssignmentSpec_FromProto(fromProtoCtx, gotProto)
		if err := fromProtoCtx.Err(); err != nil {
			t.Fatalf("FromProto error: %v", err)
		}
		if diff := cmp.Diff(in, roundTrippedSpec); diff != "" {
			t.Fatalf("FromProto mismatch (-want +got):\n%s", diff)
		}

		reProtoCtx := &direct.MapContext{}
		reProto := BigQueryReservationAssignmentSpec_ToProto(reProtoCtx, roundTrippedSpec)
		if err := reProtoCtx.Err(); err != nil {
			t.Fatalf("second ToProto error: %v", err)
		}
		if diff := cmp.Diff(gotProto, reProto, protocmp.Transform()); diff != "" {
			t.Fatalf("second ToProto mismatch (-want +got):\n%s", diff)
		}
	})

	enumNumbers := make([]int32, 0, len(pb.Assignment_JobType_name))
	for num := range pb.Assignment_JobType_name {
		if num == 0 {
			continue
		}
		enumNumbers = append(enumNumbers, num)
	}
	slices.Sort(enumNumbers)

	if len(enumNumbers) == 0 {
		t.Fatal("expected non-zero Assignment_JobType enum values")
	}

	for _, num := range enumNumbers {
		enumName := pb.Assignment_JobType_name[num]
		t.Run("all_enum_values/"+enumName, func(t *testing.T) {
			in := &krm.BigQueryReservationAssignmentSpec{
				Assignee: &krm.Assignee{
					ProjectRef: &refsv1beta1.ProjectRef{
						External: "test-project",
					},
				},
				JobType: direct.PtrTo(enumName),
			}
			wantProto := &pb.Assignment{
				Assignee: "projects/test-project",
				JobType:  pb.Assignment_JobType(num),
			}

			toProtoCtx := &direct.MapContext{}
			gotProto := BigQueryReservationAssignmentSpec_ToProto(toProtoCtx, in)
			if err := toProtoCtx.Err(); err != nil {
				t.Fatalf("ToProto(%q) error: %v", enumName, err)
			}
			if diff := cmp.Diff(wantProto, gotProto, protocmp.Transform()); diff != "" {
				t.Fatalf("ToProto(%q) mismatch (-want +got):\n%s", enumName, diff)
			}

			fromProtoCtx := &direct.MapContext{}
			gotSpec := BigQueryReservationAssignmentSpec_FromProto(fromProtoCtx, gotProto)
			if err := fromProtoCtx.Err(); err != nil {
				t.Fatalf("FromProto(%d) error: %v", num, err)
			}
			if diff := cmp.Diff(in, gotSpec); diff != "" {
				t.Fatalf("FromProto(%d) mismatch (-want +got):\n%s", num, diff)
			}

			reProtoCtx := &direct.MapContext{}
			reProto := BigQueryReservationAssignmentSpec_ToProto(reProtoCtx, gotSpec)
			if err := reProtoCtx.Err(); err != nil {
				t.Fatalf("second ToProto(%q) error: %v", enumName, err)
			}
			if diff := cmp.Diff(gotProto, reProto, protocmp.Transform()); diff != "" {
				t.Fatalf("second ToProto(%q) mismatch (-want +got):\n%s", enumName, diff)
			}
		})
	}
}
