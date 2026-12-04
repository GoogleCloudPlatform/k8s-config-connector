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
	"testing"
)

func TestDiscoveryEngineDataConnectorIdentity(t *testing.T) {
	tests := []struct {
		name       string
		id         DiscoveryEngineDataConnectorIdentity
		wantString string
	}{
		{
			name: "basic",
			id: DiscoveryEngineDataConnectorIdentity{
				Project:    "my-project",
				Location:   "global",
				Collection: "my-collection",
			},
			wantString: "projects/my-project/locations/global/collections/my-collection/dataConnector",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := tc.id.String()
			if s != tc.wantString {
				t.Errorf("String() = %q, want %q", s, tc.wantString)
			}
			parsed := &DiscoveryEngineDataConnectorIdentity{}
			if err := parsed.FromExternal(s); err != nil {
				t.Fatalf("FromExternal(%q) unexpected error: %v", s, err)
			}
			if *parsed != tc.id {
				t.Errorf("parsed = %+v, want %+v", *parsed, tc.id)
			}
		})
	}
}
