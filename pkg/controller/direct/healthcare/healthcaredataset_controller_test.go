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

package healthcare

import (
	"context"
	"slices"
	"testing"

	api "google.golang.org/api/healthcare/v1"
)

func TestCompareDataset(t *testing.T) {
	ctx := context.Background()

	tests := []struct {
		name            string
		actual          *api.Dataset
		desired         *api.Dataset
		wantHasDiff     bool
		wantUpdatePaths []string
	}{
		{
			name: "omitted timeZone matches server-defaulted UTC",
			actual: &api.Dataset{
				TimeZone: "UTC",
			},
			desired: &api.Dataset{
				TimeZone: "",
			},
			wantHasDiff:     false,
			wantUpdatePaths: nil,
		},
		{
			name: "explicit UTC matches server-defaulted UTC",
			actual: &api.Dataset{
				TimeZone: "UTC",
			},
			desired: &api.Dataset{
				TimeZone: "UTC",
			},
			wantHasDiff:     false,
			wantUpdatePaths: nil,
		},
		{
			name: "different timeZone triggers diff",
			actual: &api.Dataset{
				TimeZone: "UTC",
			},
			desired: &api.Dataset{
				TimeZone: "America/New_York",
			},
			wantHasDiff:     true,
			wantUpdatePaths: []string{"timeZone"},
		},
		{
			name: "matching custom timeZone has no diff",
			actual: &api.Dataset{
				TimeZone: "America/New_York",
			},
			desired: &api.Dataset{
				TimeZone: "America/New_York",
			},
			wantHasDiff:     false,
			wantUpdatePaths: nil,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			diff, updatePaths, err := compareDataset(ctx, tc.actual, tc.desired)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if diff.HasDiff() != tc.wantHasDiff {
				t.Errorf("HasDiff() = %v, want %v", diff.HasDiff(), tc.wantHasDiff)
			}
			if !slices.Equal(updatePaths, tc.wantUpdatePaths) {
				t.Errorf("updatePaths = %v, want %v", updatePaths, tc.wantUpdatePaths)
			}
		})
	}
}
