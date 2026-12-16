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

package mockworkflowexecution

import (
	"testing"
)

type testVisitor struct {
	replacements map[string]string
	paths        map[string]any
	transforms   map[string]func(string) string
}

func (v *testVisitor) ReplacePath(path string, newValue any) {
	if v.paths == nil {
		v.paths = make(map[string]any)
	}
	v.paths[path] = newValue
}

func (v *testVisitor) RemovePath(path string) {}

func (v *testVisitor) ReplaceStringValue(oldValue string, newValue string) {
	if v.replacements == nil {
		v.replacements = make(map[string]string)
	}
	v.replacements[oldValue] = newValue
}

func (v *testVisitor) TransformString(path string, transform func(string) string) {
	if v.transforms == nil {
		v.transforms = make(map[string]func(string) string)
	}
	v.transforms[path] = transform
}
func (v *testVisitor) TransformLRO(transform func(map[string]any))                 {}
func (v *testVisitor) SortSlice(path string)                                       {}
func (v *testVisitor) SortSliceBy(path string, sortBy string)                      {}
func (v *testVisitor) TransformObject(path string, transform func(map[string]any)) {}

type testEvent struct {
	url            string
	responseValues map[string]string
}

func (e *testEvent) URL() string    { return e.url }
func (e *testEvent) Method() string { return "GET" }
func (e *testEvent) VisitRequestStringValues(callback func(path string, value string)) {
}
func (e *testEvent) VisitResponseStringValues(callback func(path string, value string)) {
	for k, v := range e.responseValues {
		callback(k, v)
	}
}
func (e *testEvent) ParseResponseInto(dest any) bool { return false }
func (e *testEvent) GetResponseStringValue(path string) (string, bool) {
	val, ok := e.responseValues[path]
	return val, ok
}

func TestNormalizeExecutionName(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{
			input:    "/executions/331a077a-0319-402a-969c-f9e0eb4bc28d",
			expected: "/executions/123456789",
		},
		{
			input:    "/executions/123456789",
			expected: "/executions/123456789",
		},
		{
			input:    "projects/my-project/locations/us-central1/workflows/workflow-sample/executions/331a077a-0319-402a-969c-f9e0eb4bc28d",
			expected: "projects/my-project/locations/us-central1/workflows/workflow-sample/executions/123456789",
		},
		{
			input:    "projects/my-project/locations/us-central1/workflows/workflow-sample/executions/331a077a-0319-402a-969c-f9e0eb4bc28d/callbacks",
			expected: "projects/my-project/locations/us-central1/workflows/workflow-sample/executions/123456789/callbacks",
		},
		{
			input:    "https://workflowexecutions.googleapis.com/v1/projects/my-project/locations/us-central1/workflows/workflow-sample/executions/331a077a-0319-402a-969c-f9e0eb4bc28d?alt=json",
			expected: "https://workflowexecutions.googleapis.com/v1/projects/my-project/locations/us-central1/workflows/workflow-sample/executions/123456789?alt=json",
		},
	}

	for _, tc := range tests {
		got := normalizeExecutionName(tc.input)
		if got != tc.expected {
			t.Errorf("normalizeExecutionName(%q) = %q, want %q", tc.input, got, tc.expected)
		}
	}
}

func TestConfigureVisitor(t *testing.T) {
	s := &MockService{}

	t.Run("scoped to REST workflowexecutions url", func(t *testing.T) {
		visitor := &testVisitor{}
		s.ConfigureVisitor("https://workflowexecutions.googleapis.com/v1/projects/test/locations/us-central1/workflows/wf/executions", visitor)
		if len(visitor.paths) == 0 {
			t.Errorf("expected ConfigureVisitor to register paths for workflowexecutions url")
		}
		if len(visitor.transforms) == 0 {
			t.Errorf("expected ConfigureVisitor to register transforms for workflowexecutions url")
		}
	})

	t.Run("scoped to gRPC workflowexecutions url", func(t *testing.T) {
		visitor := &testVisitor{}
		s.ConfigureVisitor("/google.cloud.workflows.executions.v1.Executions/CreateExecution", visitor)
		if len(visitor.paths) == 0 {
			t.Errorf("expected ConfigureVisitor to register paths for gRPC workflowexecutions url")
		}
		if len(visitor.transforms) == 0 {
			t.Errorf("expected ConfigureVisitor to register transforms for gRPC workflowexecutions url")
		}
	})

	t.Run("ignored for other urls", func(t *testing.T) {
		visitor := &testVisitor{}
		s.ConfigureVisitor("https://compute.googleapis.com/compute/v1/projects/test", visitor)
		if len(visitor.paths) != 0 || len(visitor.transforms) != 0 {
			t.Errorf("expected ConfigureVisitor to ignore non-workflowexecutions url, got paths=%v transforms=%v", visitor.paths, visitor.transforms)
		}
	})
}

func TestPrevisit(t *testing.T) {
	s := &MockService{}

	tests := []struct {
		name                 string
		url                  string
		responseValues       map[string]string
		expectedReplacements map[string]string
	}{
		{
			name: "REST workflow execution url with execution UUID",
			url:  "https://workflowexecutions.googleapis.com/v1/projects/test-project/locations/us-central1/workflows/test-wf/executions",
			responseValues: map[string]string{
				".name": "projects/test-project/locations/us-central1/workflows/test-wf/executions/331a077a-0319-402a-969c-f9e0eb4bc28d",
			},
			expectedReplacements: map[string]string{
				"331a077a-0319-402a-969c-f9e0eb4bc28d": "123456789",
			},
		},
		{
			name: "gRPC workflow execution url with execution UUID",
			url:  "/google.cloud.workflows.executions.v1.Executions/CreateExecution",
			responseValues: map[string]string{
				".name": "projects/test-project/locations/us-central1/workflows/test-wf/executions/331a077a-0319-402a-969c-f9e0eb4bc28d",
			},
			expectedReplacements: map[string]string{
				"331a077a-0319-402a-969c-f9e0eb4bc28d": "123456789",
			},
		},
		{
			name: "unrelated service url (e.g. Cloud Run jobs) with executions path is ignored",
			url:  "https://run.googleapis.com/v2/projects/test/locations/us-central1/jobs/test-job/executions/331a077a-0319-402a-969c-f9e0eb4bc28d",
			responseValues: map[string]string{
				".name": "projects/test/locations/us-central1/jobs/test-job/executions/331a077a-0319-402a-969c-f9e0eb4bc28d",
			},
			expectedReplacements: map[string]string{},
		},
		{
			name: "workflow execution url without execution UUID",
			url:  "https://workflowexecutions.googleapis.com/v1/projects/test-project/locations/us-central1/workflows/test-wf/executions",
			responseValues: map[string]string{
				".state": "ACTIVE",
			},
			expectedReplacements: map[string]string{},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			visitor := &testVisitor{}
			event := &testEvent{
				url:            tc.url,
				responseValues: tc.responseValues,
			}
			s.Previsit(event, visitor)

			for k, v := range tc.expectedReplacements {
				if got, ok := visitor.replacements[k]; !ok || got != v {
					t.Errorf("expected replacement %q -> %q, got %q", k, v, got)
				}
			}
			for k, v := range visitor.replacements {
				if _, ok := tc.expectedReplacements[k]; !ok {
					t.Errorf("unexpected replacement %q -> %q", k, v)
				}
			}
		})
	}
}
