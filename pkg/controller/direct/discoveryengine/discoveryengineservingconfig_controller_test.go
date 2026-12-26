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

package discoveryengine

import (
	"context"
	"testing"

	"cloud.google.com/go/discoveryengine/apiv1beta/discoveryenginepb"
)

func TestServingConfigCompare_ImmutableSolutionType(t *testing.T) {
	ctx := context.Background()

	adapter := &servingConfigAdapter{}

	actual := &discoveryenginepb.ServingConfig{
		Name:         "projects/test-project/locations/global/collections/default_collection/engines/test-engine/servingConfigs/default_config",
		DisplayName:  "Original Name",
		SolutionType: discoveryenginepb.SolutionType_SOLUTION_TYPE_SEARCH,
	}

	t.Run("normalizes unspecified solutionType to actual without adding to updateMask", func(t *testing.T) {
		desired := &discoveryenginepb.ServingConfig{
			Name:         "projects/test-project/locations/global/collections/default_collection/engines/test-engine/servingConfigs/default_config",
			DisplayName:  "Updated Name",
			SolutionType: discoveryenginepb.SolutionType_SOLUTION_TYPE_UNSPECIFIED,
		}

		_, updateMask, err := adapter.compare(ctx, actual, desired)
		if err != nil {
			t.Fatalf("compare() failed: %v", err)
		}

		for _, path := range updateMask.GetPaths() {
			if path == "solution_type" || path == "solutionType" {
				t.Errorf("immutable path %q should not be in updateMask", path)
			}
		}

		hasDisplayName := false
		for _, path := range updateMask.GetPaths() {
			if path == "displayName" || path == "display_name" {
				hasDisplayName = true
			}
		}
		if !hasDisplayName {
			t.Errorf("expected displayName in updateMask, got %v", updateMask.GetPaths())
		}
	})

	t.Run("rejects changed solutionType", func(t *testing.T) {
		desired := &discoveryenginepb.ServingConfig{
			Name:         "projects/test-project/locations/global/collections/default_collection/engines/test-engine/servingConfigs/default_config",
			DisplayName:  "Updated Name",
			SolutionType: discoveryenginepb.SolutionType_SOLUTION_TYPE_RECOMMENDATION,
		}

		_, _, err := adapter.compare(ctx, actual, desired)
		if err == nil {
			t.Fatalf("expected error for changed immutable solutionType, got nil")
		}
	})
}
