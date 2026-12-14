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

package mockbigquery

import (
	"testing"
)

func TestReCreateModel(t *testing.T) {
	tests := []struct {
		query       string
		wantDataset string
		wantModel   string
	}{
		{
			query:       "CREATE MODEL mydataset.mymodel OPTIONS(...) AS SELECT 1",
			wantDataset: "mydataset",
			wantModel:   "mymodel",
		},
		{
			query:       "CREATE OR REPLACE MODEL `mydataset`.`mymodel` OPTIONS(...) AS SELECT 1",
			wantDataset: "mydataset",
			wantModel:   "mymodel",
		},
		{
			query:       "CREATE OR REPLACE MODEL `mydataset.mymodel` OPTIONS(...) AS SELECT 1",
			wantDataset: "mydataset",
			wantModel:   "mymodel",
		},
		{
			query:       "CREATE MODEL `mymodel` OPTIONS(...) AS SELECT 1",
			wantDataset: "",
			wantModel:   "mymodel",
		},
		{
			query:       "create model mymodel as select 1",
			wantDataset: "",
			wantModel:   "mymodel",
		},
	}

	for _, tc := range tests {
		matches := reCreateModel.FindStringSubmatch(tc.query)
		if len(matches) != 3 {
			t.Fatalf("query %q: expected 3 match elements, got %v", tc.query, matches)
		}
		if matches[1] != tc.wantDataset {
			t.Errorf("query %q: got dataset %q, want %q", tc.query, matches[1], tc.wantDataset)
		}
		if matches[2] != tc.wantModel {
			t.Errorf("query %q: got model %q, want %q", tc.query, matches[2], tc.wantModel)
		}
	}
}
