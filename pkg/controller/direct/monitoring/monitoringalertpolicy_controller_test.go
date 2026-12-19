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

package monitoring

import (
	"context"
	"testing"

	pb "cloud.google.com/go/monitoring/apiv3/v2/monitoringpb"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

func TestCompareAlertPolicy_DuplicateDisplayName(t *testing.T) {
	ctx := context.Background()

	actual := &pb.AlertPolicy{
		Name:        "projects/test-project/alertPolicies/12345",
		DisplayName: "Alert Policy",
		Enabled:     &wrapperspb.BoolValue{Value: true},
		Conditions: []*pb.AlertPolicy_Condition{
			{
				Name:        "projects/test-project/alertPolicies/12345/conditions/cond-1",
				DisplayName: "Same Name",
			},
			{
				Name:        "projects/test-project/alertPolicies/12345/conditions/cond-2",
				DisplayName: "Same Name",
			},
		},
	}

	desired := &pb.AlertPolicy{
		DisplayName: "Alert Policy",
		Enabled:     &wrapperspb.BoolValue{Value: true},
		Conditions: []*pb.AlertPolicy_Condition{
			{
				DisplayName: "Same Name",
			},
			{
				DisplayName: "Same Name",
			},
		},
	}

	diffs, _, err := compareAlertPolicy(ctx, actual, desired)
	if err != nil {
		t.Fatalf("compareAlertPolicy failed: %v", err)
	}
	if diffs.HasDiff() {
		t.Errorf("expected no diffs for matching conditions with duplicate DisplayName, got: %+v", diffs)
	}
}

func TestCompareAlertPolicy_NilConditions(t *testing.T) {
	ctx := context.Background()

	actual := &pb.AlertPolicy{
		Name:        "projects/test-project/alertPolicies/12345",
		DisplayName: "Alert Policy",
		Enabled:     &wrapperspb.BoolValue{Value: true},
		Conditions: []*pb.AlertPolicy_Condition{
			{
				Name:        "projects/test-project/alertPolicies/12345/conditions/cond-1",
				DisplayName: "Condition 1",
			},
		},
	}

	desired := &pb.AlertPolicy{
		DisplayName: "Alert Policy",
		Enabled:     &wrapperspb.BoolValue{Value: true},
		Conditions: []*pb.AlertPolicy_Condition{
			nil,
			{
				DisplayName: "Condition 1",
			},
		},
	}

	// Should not panic on nil desired condition
	_, _, err := compareAlertPolicy(ctx, actual, desired)
	if err != nil {
		t.Fatalf("compareAlertPolicy failed: %v", err)
	}
}

func TestCompareAlertPolicy_PositionFallbackWithClaimedIndex(t *testing.T) {
	ctx := context.Background()

	actual := &pb.AlertPolicy{
		Name:        "projects/test-project/alertPolicies/12345",
		DisplayName: "Alert Policy",
		Enabled:     &wrapperspb.BoolValue{Value: true},
		Conditions: []*pb.AlertPolicy_Condition{
			{
				Name:        "projects/test-project/alertPolicies/12345/conditions/cond-0",
				DisplayName: "Condition B",
			},
			{
				Name:        "projects/test-project/alertPolicies/12345/conditions/cond-1",
				DisplayName: "Condition A",
			},
		},
	}

	desired := &pb.AlertPolicy{
		DisplayName: "Alert Policy",
		Enabled:     &wrapperspb.BoolValue{Value: true},
		Conditions: []*pb.AlertPolicy_Condition{
			{
				// Matches actual[1] by DisplayName
				DisplayName: "Condition A",
			},
			{
				// Does not match by DisplayName, falls back to remaining unclaimed actual[0]
				DisplayName: "Condition C",
			},
		},
	}

	// Should not assign cond-1 to both conditions or panic
	diffs, _, err := compareAlertPolicy(ctx, actual, desired)
	if err != nil {
		t.Fatalf("compareAlertPolicy failed: %v", err)
	}
	// Difference in DisplayName ("Condition C" vs "Condition B") will correctly show up as a diff
	if !diffs.HasDiff() {
		t.Errorf("expected diff due to DisplayName mismatch, got no diff")
	}
}

func TestCompareAlertPolicy_ExplicitNameNotReused(t *testing.T) {
	ctx := context.Background()

	actual := &pb.AlertPolicy{
		Name:        "projects/test-project/alertPolicies/12345",
		DisplayName: "Alert Policy",
		Enabled:     &wrapperspb.BoolValue{Value: true},
		Conditions: []*pb.AlertPolicy_Condition{
			{
				Name:        "projects/test-project/alertPolicies/12345/conditions/cond-1",
				DisplayName: "Same Name",
			},
			{
				Name:        "projects/test-project/alertPolicies/12345/conditions/cond-2",
				DisplayName: "Same Name",
			},
		},
	}

	desired := &pb.AlertPolicy{
		DisplayName: "Alert Policy",
		Enabled:     &wrapperspb.BoolValue{Value: true},
		Conditions: []*pb.AlertPolicy_Condition{
			{
				// Name is empty, should match cond-1 because cond-2 is claimed by condition 1
				DisplayName: "Same Name",
			},
			{
				Name:        "projects/test-project/alertPolicies/12345/conditions/cond-2",
				DisplayName: "Same Name",
			},
		},
	}

	diffs, _, err := compareAlertPolicy(ctx, actual, desired)
	if err != nil {
		t.Fatalf("compareAlertPolicy failed: %v", err)
	}
	if diffs.HasDiff() {
		t.Errorf("expected no diffs when one condition has explicit name and other matches remaining condition, got: %+v", diffs)
	}
}
