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

package fuzztesting

import (
	_ "embed"
	"fmt"
	"strings"
	"sync"

	"k8s.io/apimachinery/pkg/util/sets"
)

// KnownFieldSetViolationsFile is the path, relative to the repository root, of
// the list of grandfathered field-set violations.
const KnownFieldSetViolationsFile = "pkg/fuzztesting/known_fieldset_violations.txt"

//go:embed known_fieldset_violations.txt
var knownFieldSetViolationsText string

var (
	knownFieldSetViolationsOnce sync.Once
	knownFieldSetViolations     map[string]sets.Set[string]
	knownFieldSetViolationsErr  error
)

// KnownFieldSetViolations returns the grandfathered violations, by fuzzer ID,
// as sets of FieldSetViolation.Key().
func KnownFieldSetViolations() (map[string]sets.Set[string], error) {
	knownFieldSetViolationsOnce.Do(func() {
		knownFieldSetViolations, knownFieldSetViolationsErr = ParseKnownFieldSetViolations(knownFieldSetViolationsText)
	})
	return knownFieldSetViolations, knownFieldSetViolationsErr
}

// ParseKnownFieldSetViolations parses the known_fieldset_violations.txt
// format: one "<fuzzer id> <kind> <path>" per line; blank lines and lines
// starting with '#' are ignored.
func ParseKnownFieldSetViolations(text string) (map[string]sets.Set[string], error) {
	out := map[string]sets.Set[string]{}
	for i, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) != 3 {
			return nil, fmt.Errorf("%s:%d: want \"<fuzzer id> <kind> <path>\", got %q", KnownFieldSetViolationsFile, i+1, line)
		}
		switch FieldSetViolationKind(fields[1]) {
		case FieldSetCollision, FieldSetShadowed, FieldSetKRMExposed:
		default:
			return nil, fmt.Errorf("%s:%d: unknown violation kind %q", KnownFieldSetViolationsFile, i+1, fields[1])
		}
		if out[fields[0]] == nil {
			out[fields[0]] = sets.New[string]()
		}
		out[fields[0]].Insert(fields[1] + " " + fields[2])
	}
	return out, nil
}

// loadKnownFieldSetViolations is replaced by tests.
var loadKnownFieldSetViolations = KnownFieldSetViolations

// knownViolationsFor returns the grandfathered violation keys of a fuzzer. A
// malformed file grandfathers nothing (and TestFuzzerFieldSets reports it).
func knownViolationsFor(fuzzerID string) sets.Set[string] {
	known, err := loadKnownFieldSetViolations()
	if err != nil || known[fuzzerID] == nil {
		return sets.New[string]()
	}
	return known[fuzzerID]
}

// unknownViolations returns the violations that are not grandfathered.
func unknownViolations(fuzzerID string, violations []FieldSetViolation) []FieldSetViolation {
	known := knownViolationsFor(fuzzerID)
	var out []FieldSetViolation
	for _, v := range violations {
		if !known.Has(v.Key()) {
			out = append(out, v)
		}
	}
	return out
}
