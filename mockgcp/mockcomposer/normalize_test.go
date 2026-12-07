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

package mockcomposer

import (
	"testing"
)

type testVisitor struct {
	replacements map[string]string
	paths        map[string]any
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

func (v *testVisitor) TransformString(path string, transform func(string) string)  {}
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

func TestPrevisit(t *testing.T) {
	s := &MockService{}

	tests := []struct {
		name                 string
		url                  string
		responseValues       map[string]string
		expectedReplacements map[string]string
	}{
		{
			name: "composer url with volatile fields",
			url:  "https://composer.googleapis.com/v1/projects/test-project/locations/us-central1/environments/test-env",
			responseValues: map[string]string{
				".config.airflowUri":      "https://7eca3d3d2b50473ab91fbf106a0deb91-dot-us-central1.composer.googleusercontent.com",
				".config.airflowByoidUri": "https://7eca3d3d2b50473ab91fbf106a0deb91-dot-us-central1.composer.byoid.googleusercontent.com",
				".config.dagGcsPrefix":    "gs://us-central1-composerenviron-cd7334a9-bucket/dags",
				".storageConfig.bucket":   "us-central1-composerenviron-cd7334a9-bucket",
				".uuid":                   "7eca3d3d-2b50-473a-b91f-bf106a0deb91",
				".response.uuid":          "7eca3d3d-2b50-473a-b91f-bf106a0deb91",
				".metadata.resourceUuid":  "7eca3d3d-2b50-473a-b91f-bf106a0deb91",
			},
			expectedReplacements: map[string]string{
				"7eca3d3d2b50473ab91fbf106a0deb91":            "1234abcd1234abcd1234abcd1234abcd",
				"us-central1-composerenviron-cd7334a9-bucket": "us-central1-composerenviron-1234abcd-bucket",
				"7eca3d3d-2b50-473a-b91f-bf106a0deb91":        "1234abcd-1234-abcd-1234-abcd1234abcd",
			},
		},
		{
			name: "operation response nested paths",
			url:  "https://composer.googleapis.com/v1/projects/test-project/locations/us-central1/operations/op-123",
			responseValues: map[string]string{
				".response.config.airflowUri":      "https://abcdef0123456789abcdef0123456789-dot-us-east1.composer.googleusercontent.com",
				".response.config.airflowByoidUri": "https://abcdef0123456789abcdef0123456789-dot-us-east1.composer.byoid.googleusercontent.com",
				".response.config.dagGcsPrefix":    "gs://us-east1-composerenviron-9876fedc-bucket/dags",
				".metadata.resourceUuid":           "abcdef01-2345-6789-abcd-ef0123456789",
			},
			expectedReplacements: map[string]string{
				"abcdef0123456789abcdef0123456789":         "1234abcd1234abcd1234abcd1234abcd",
				"us-east1-composerenviron-9876fedc-bucket": "us-east1-composerenviron-1234abcd-bucket",
				"abcdef01-2345-6789-abcd-ef0123456789":     "1234abcd-1234-abcd-1234-abcd1234abcd",
			},
		},
		{
			name: "non-composer url",
			url:  "https://compute.googleapis.com/compute/v1/projects/test/zones/us-central1-a/instances",
			responseValues: map[string]string{
				".uuid": "7eca3d3d-2b50-473a-b91f-bf106a0deb91",
			},
			expectedReplacements: map[string]string{},
		},
		{
			name: "already placeholder values",
			url:  "https://composer.googleapis.com/v1/projects/test-project/locations/us-central1/environments/test-env",
			responseValues: map[string]string{
				".config.airflowUri":      "https://1234abcd1234abcd1234abcd1234abcd-dot-us-central1.composer.googleusercontent.com",
				".config.airflowByoidUri": "https://1234abcd1234abcd1234abcd1234abcd-dot-us-central1.composer.byoid.googleusercontent.com",
				".config.dagGcsPrefix":    "gs://us-central1-composerenviron-1234abcd-bucket/dags",
				".uuid":                   "1234abcd-1234-abcd-1234-abcd1234abcd",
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

func TestConfigureVisitor(t *testing.T) {
	s := &MockService{}

	t.Run("scoped to composer url", func(t *testing.T) {
		visitor := &testVisitor{}
		s.ConfigureVisitor("https://composer.googleapis.com/v1/projects/test/locations/us-central1/environments", visitor)
		if len(visitor.paths) == 0 {
			t.Errorf("expected ConfigureVisitor to register paths for composer url")
		}
	})

	t.Run("ignored for other urls", func(t *testing.T) {
		visitor := &testVisitor{}
		s.ConfigureVisitor("https://compute.googleapis.com/compute/v1/projects/test", visitor)
		if len(visitor.paths) != 0 {
			t.Errorf("expected ConfigureVisitor to ignore non-composer url, got %v", visitor.paths)
		}
	})
}
