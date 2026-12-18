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

package bigquerydataset

import (
	"testing"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/bigquery/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	bigqueryv2 "google.golang.org/api/bigquery/v2"
)

// TestBigQueryDatasetStatus_FromProto_selfLink checks the self-link built from
// FullID, which is where a project ID containing a colon previously caused the
// link to be dropped entirely.
func TestBigQueryDatasetStatus_FromProto_selfLink(t *testing.T) {
	tests := []struct {
		name     string
		fullID   string
		expected string
	}{
		{
			name:     "plainProjectID",
			fullID:   "my-project:my_dataset",
			expected: "https://bigquery.googleapis.com/bigquery/v2/projects/my-project/datasets/my_dataset",
		},
		{
			name:     "universeQualifiedProjectID",
			fullID:   "my-universe:my-project:my_dataset",
			expected: "https://bigquery.googleapis.com/bigquery/v2/projects/my-universe:my-project/datasets/my_dataset",
		},
		{
			name:     "domainScopedProjectID",
			fullID:   "example.com:my-project:my_dataset",
			expected: "https://bigquery.googleapis.com/bigquery/v2/projects/example.com:my-project/datasets/my_dataset",
		},
		{
			name:     "malformedFullID_noSelfLink",
			fullID:   "my_dataset",
			expected: "",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			mapCtx := &direct.MapContext{}
			status := BigQueryDatasetStatus_FromProto(mapCtx, &bigqueryv2.Dataset{Id: tc.fullID})
			if err := mapCtx.Err(); err != nil {
				t.Fatalf("BigQueryDatasetStatus_FromProto returned error: %v", err)
			}

			got := ""
			if status.SelfLink != nil {
				got = *status.SelfLink
			}
			if got != tc.expected {
				t.Errorf("SelfLink = %q, want %q", got, tc.expected)
			}
		})
	}
}

// TestBigQueryDatasetStatus_ToProto_fullID checks the inverse conversion.
func TestBigQueryDatasetStatus_ToProto_fullID(t *testing.T) {
	tests := []struct {
		name     string
		selfLink string
		expected string
	}{
		{
			name:     "plainProjectID",
			selfLink: "https://bigquery.googleapis.com/bigquery/v2/projects/my-project/datasets/my_dataset",
			expected: "my-project:my_dataset",
		},
		{
			name:     "universeQualifiedProjectID",
			selfLink: "https://bigquery.googleapis.com/bigquery/v2/projects/my-universe:my-project/datasets/my_dataset",
			expected: "my-universe:my-project:my_dataset",
		},
		{
			name:     "domainScopedProjectID",
			selfLink: "https://bigquery.googleapis.com/bigquery/v2/projects/example.com:my-project/datasets/my_dataset",
			expected: "example.com:my-project:my_dataset",
		},
		{
			name:     "unexpectedShape_noFullID",
			selfLink: "https://bigquery.googleapis.com/bigquery/v2/projects/my-project",
			expected: "",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			mapCtx := &direct.MapContext{}
			selfLink := tc.selfLink
			out := BigQueryDatasetStatus_ToProto(mapCtx, &krm.BigQueryDatasetStatus{SelfLink: &selfLink})
			if err := mapCtx.Err(); err != nil {
				t.Fatalf("BigQueryDatasetStatus_ToProto returned error: %v", err)
			}
			if out.Id != tc.expected {
				t.Errorf("Id = %q, want %q", out.Id, tc.expected)
			}
		})
	}
}

// TestBigQueryDatasetSpec_FromProto_resourceID checks the resourceID derived
// from Id.
func TestBigQueryDatasetSpec_FromProto_resourceID(t *testing.T) {
	tests := []struct {
		name     string
		fullID   string
		expected string
	}{
		{
			name:     "plainProjectID",
			fullID:   "my-project:my_dataset",
			expected: "my_dataset",
		},
		{
			name:     "universeQualifiedProjectID",
			fullID:   "my-universe:my-project:my_dataset",
			expected: "my_dataset",
		},
		{
			name:     "domainScopedProjectID",
			fullID:   "example.com:my-project:my_dataset",
			expected: "my_dataset",
		},
		{
			name:     "malformedFullID_noResourceID",
			fullID:   "my_dataset",
			expected: "",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			mapCtx := &direct.MapContext{}
			spec := BigQueryDatasetSpec_FromProto(mapCtx, &bigqueryv2.Dataset{Id: tc.fullID})
			if err := mapCtx.Err(); err != nil {
				t.Fatalf("BigQueryDatasetSpec_FromProto returned error: %v", err)
			}

			got := ""
			if spec.ResourceID != nil {
				got = *spec.ResourceID
			}
			if got != tc.expected {
				t.Errorf("ResourceID = %q, want %q", got, tc.expected)
			}
		})
	}
}
