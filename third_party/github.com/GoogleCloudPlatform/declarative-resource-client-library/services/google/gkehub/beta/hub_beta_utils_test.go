// Copyright 2026 Google LLC. All Rights Reserved.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package beta

import (
	"strings"
	"testing"
)

func TestFeatureGetURLIncludesReturnPartialSuccess(t *testing.T) {
	project := "my-fleet-project"
	location := "global"
	name := "configmanagement"
	feature := &Feature{
		Project:  &project,
		Location: &location,
		Name:     &name,
	}

	got, err := feature.getURL("")
	if err != nil {
		t.Fatalf("getURL() error = %v", err)
	}

	const wantPath = "https://gkehub.googleapis.com/v1beta/projects/my-fleet-project/locations/global/features/configmanagement"
	if !strings.HasPrefix(got, wantPath) {
		t.Fatalf("getURL() = %q, want prefix %q", got, wantPath)
	}
	if !strings.Contains(got, "returnPartialSuccess=true") {
		t.Fatalf("getURL() = %q, want returnPartialSuccess=true", got)
	}
}
