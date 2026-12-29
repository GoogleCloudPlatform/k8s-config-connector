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

package notebooks

import (
	"context"
	"testing"

	pb "cloud.google.com/go/notebooks/apiv1/notebookspb"
)

func TestCompareExecution(t *testing.T) {
	ctx := context.Background()

	baseExecution := func() (*pb.Execution, *pb.Execution) {
		actual := &pb.Execution{
			Name:        "projects/test-project/locations/us-central1/executions/exec-1",
			Description: "execution description",
			ExecutionTemplate: &pb.ExecutionTemplate{
				ScaleTier:            pb.ExecutionTemplate_CUSTOM,
				MasterType:           "n1-standard-4",
				InputNotebookFile:    "gs://test-bucket/notebook.ipynb",
				OutputNotebookFolder: "gs://test-bucket/output",
			},
			OutputNotebookFile: "gs://test-bucket/output/notebook_at_1970_01_01_00_00_00.ipynb",
		}
		desired := &pb.Execution{
			Name:        "projects/test-project/locations/us-central1/executions/exec-1",
			Description: "execution description",
			ExecutionTemplate: &pb.ExecutionTemplate{
				ScaleTier:            pb.ExecutionTemplate_CUSTOM,
				MasterType:           "n1-standard-4",
				InputNotebookFile:    "gs://test-bucket/notebook.ipynb",
				OutputNotebookFolder: "gs://test-bucket/output",
			},
		}
		return actual, desired
	}

	t.Run("server-generated output_notebook_file produces no diff when desired is empty", func(t *testing.T) {
		actual, desired := baseExecution()
		diffs, _, err := compareExecution(ctx, actual, desired)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if diffs.HasDiff() {
			t.Errorf("expected no diffs, got: %v", diffs.Fields)
		}
	})

	t.Run("explicit output_notebook_file matching actual produces no diff", func(t *testing.T) {
		actual, desired := baseExecution()
		desired.OutputNotebookFile = actual.OutputNotebookFile
		diffs, _, err := compareExecution(ctx, actual, desired)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if diffs.HasDiff() {
			t.Errorf("expected no diffs, got: %v", diffs.Fields)
		}
	})

	t.Run("explicit output_notebook_file differing from actual produces diff", func(t *testing.T) {
		actual, desired := baseExecution()
		desired.OutputNotebookFile = "gs://test-bucket/output/custom.ipynb"
		diffs, _, err := compareExecution(ctx, actual, desired)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !diffs.HasDiff() {
			t.Errorf("expected diff, got none")
		}
	})

	t.Run("changed description produces diff", func(t *testing.T) {
		actual, desired := baseExecution()
		desired.Description = "new description"
		diffs, _, err := compareExecution(ctx, actual, desired)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !diffs.HasDiff() {
			t.Errorf("expected diff, got none")
		}
	})
}
