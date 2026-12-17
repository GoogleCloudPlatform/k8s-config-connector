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

package mockvmwareengine

import (
	"testing"
)

type testVisitor struct {
	replacements     map[string]string
	paths            map[string]any
	stringTransforms map[string]func(string) string
	objectTransforms map[string]func(map[string]any)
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
	if v.stringTransforms == nil {
		v.stringTransforms = make(map[string]func(string) string)
	}
	v.stringTransforms[path] = transform
}

func (v *testVisitor) TransformLRO(transform func(map[string]any)) {}
func (v *testVisitor) SortSlice(path string)                       {}
func (v *testVisitor) SortSliceBy(path string, sortBy string)      {}

func (v *testVisitor) TransformObject(path string, transform func(map[string]any)) {
	if v.objectTransforms == nil {
		v.objectTransforms = make(map[string]func(map[string]any))
	}
	v.objectTransforms[path] = transform
}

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
			name: "vmwareengine url with random tenant project IDs and live timestamps",
			url:  "https://vmwareengine.googleapis.com/v1/projects/test-project/locations/global/vmwareEngineNetworks/test-net",
			responseValues: map[string]string{
				".vpcNetworks[].network":          "projects/b3e854f0b4bedfea6-tp/global/networks/internet-1234",
				".response.vpcNetworks[].network": "projects/s77cb39caa2822d87-tp/global/networks/intranet-5678",
				".stateDetails":                   "[2026-12-09T19:54:49.123-08:00]: Connected.",
				".response.stateDetails":          "[2026-12-09T20:00:00Z]: Connected.",
			},
			expectedReplacements: map[string]string{
				"b3e854f0b4bedfea6-tp":            "${tenantProjectId}",
				"s77cb39caa2822d87-tp":            "${tenantProjectId}",
				"[2026-12-09T19:54:49.123-08:00]": "[2025-01-02T03:04:05.678-09:00]",
				"[2026-12-09T20:00:00Z]":          "[2025-01-02T03:04:05.678-09:00]",
			},
		},
		{
			name: "non-vmwareengine url",
			url:  "https://compute.googleapis.com/compute/v1/projects/test/global/networks",
			responseValues: map[string]string{
				".vpcNetworks[].network": "projects/b3e854f0b4bedfea6-tp/global/networks/internet-1234",
				".stateDetails":          "[2026-12-09T19:54:49.123-08:00]: Connected.",
			},
			expectedReplacements: map[string]string{},
		},
		{
			name: "already normalized values",
			url:  "https://vmwareengine.googleapis.com/v1/projects/test-project/locations/global/vmwareEngineNetworks/test-net",
			responseValues: map[string]string{
				".vpcNetworks[].network": "projects/${tenantProjectId}/global/networks/internet-1234",
				".stateDetails":          "[2025-01-02T03:04:05.678-09:00]: Connected.",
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

	t.Run("scoped to vmwareengine url", func(t *testing.T) {
		visitor := &testVisitor{}
		s.ConfigureVisitor("https://vmwareengine.googleapis.com/v1/projects/test/locations/global/vmwareEngineNetworks", visitor)
		if len(visitor.paths) == 0 {
			t.Errorf("expected ConfigureVisitor to register paths for vmwareengine url")
		}

		if transform, ok := visitor.stringTransforms[".stateDetails"]; ok {
			in := "[2026-12-09T19:54:49.123-08:00]: Connected."
			want := "[2025-01-02T03:04:05.678-09:00]: Connected."
			if got := transform(in); got != want {
				t.Errorf("TransformString(.stateDetails): got %q, want %q", got, want)
			}
		} else {
			t.Errorf("expected TransformString for .stateDetails")
		}

		if transform, ok := visitor.objectTransforms[".metadata"]; ok {
			m := map[string]any{"requestedCancellation": false, "verb": "create"}
			transform(m)
			if _, found := m["requestedCancellation"]; found {
				t.Errorf("expected requestedCancellation to be removed when false")
			}
		} else {
			t.Errorf("expected TransformObject for .metadata")
		}
	})

	t.Run("ignored for other urls", func(t *testing.T) {
		visitor := &testVisitor{}
		s.ConfigureVisitor("https://compute.googleapis.com/compute/v1/projects/test", visitor)
		if len(visitor.paths) != 0 || len(visitor.stringTransforms) != 0 || len(visitor.objectTransforms) != 0 {
			t.Errorf("expected ConfigureVisitor to ignore non-vmwareengine url")
		}
	})
}
