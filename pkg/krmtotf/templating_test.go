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

package krmtotf

import "testing"

func TestFirestoreIndexResourceIDTemplate(t *testing.T) {
	const template = "projects/{{project}}/databases/{{database}}/collectionGroups/{{collection}}/indexes/{{value}}"
	for _, tc := range []struct {
		name     string
		database string
		want     string
	}{
		{
			name: "omitted database",
			want: "projects/my-project/databases/(default)/collectionGroups/Customer/indexes/existing-index-id",
		},
		{
			name:     "explicit database",
			database: "my-database",
			want:     "projects/my-project/databases/my-database/collectionGroups/Customer/indexes/existing-index-id",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := &Resource{}
			r.Kind = "FirestoreIndex"
			r.Spec = map[string]interface{}{"project": "my-project", "collection": "Customer"}
			if tc.database != "" {
				r.Spec["database"] = tc.database
			}

			got, err := ResolveValueTemplate(template, "existing-index-id", r, nil, nil)
			if err != nil {
				t.Fatalf("ResolveValueTemplate: %v", err)
			}
			if got != tc.want {
				t.Errorf("ResolveValueTemplate = %q, want %q", got, tc.want)
			}
		})
	}
}
