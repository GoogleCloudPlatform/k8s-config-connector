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
	"testing"

	"k8s.io/apimachinery/pkg/util/sets"
)

// KnownFieldSetViolationsFile is the path, relative to the repository root, of
// the list of grandfathered field-set violations.
const KnownFieldSetViolationsFile = "pkg/fuzztesting/known_fieldset_violations.txt"

//go:embed known_fieldset_violations.txt
var knownFieldSetViolationsText string

// parseKnownFieldSetViolations parses the known_fieldset_violations.txt
// format: one "<fuzzer id> <kind> <path>" per line; blank lines and lines
// starting with '#' are ignored.
func parseKnownFieldSetViolations(text string) (map[string]sets.Set[string], error) {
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

// loadKnownFieldSetViolations returns the grandfathered violations, by fuzzer
// ID, as sets of FieldSetViolation.Key(). Tests replace it.
var loadKnownFieldSetViolations = sync.OnceValues(func() (map[string]sets.Set[string], error) {
	return parseKnownFieldSetViolations(knownFieldSetViolationsText)
})

// knownViolationsFor returns the grandfathered violation keys of a fuzzer. A
// malformed file grandfathers nothing (and
// TestEmbeddedKnownFieldSetViolations reports it).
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

// fieldSetResults caches ValidateFieldSets per registered fuzzer.
var fieldSetResults sync.Map // FieldSetValidator -> []FieldSetViolation

func cachedFieldSetViolations(v FieldSetValidator) []FieldSetViolation {
	if cached, ok := fieldSetResults.Load(v); ok {
		return cached.([]FieldSetViolation)
	}
	violations := v.ValidateFieldSets()
	fieldSetResults.Store(v, violations)
	return violations
}

// FieldSetFailure returns the report FuzzSpec / FuzzStatus fail with, or ""
// if the fuzzer has no relevant field-set violation. Unless strict is set,
// violations grandfathered in known_fieldset_violations.txt are accepted.
func FieldSetFailure(v FieldSetValidator, strict bool) string {
	violations := cachedFieldSetViolations(v)
	if !strict {
		violations = unknownViolations(v.FuzzerID(), violations)
	}
	if len(violations) == 0 {
		return ""
	}
	return v.ExplainFieldSetViolations(violations)
}

// staleKnownViolations caches StaleKnownViolations per fuzzer.
var staleKnownViolations sync.Map // FieldSetValidator -> []string

// StaleKnownViolations returns the entries of known_fieldset_violations.txt
// for the fuzzer that no longer occur, sorted.
func StaleKnownViolations(v FieldSetValidator) []string {
	if cached, ok := staleKnownViolations.Load(v); ok {
		return cached.([]string)
	}
	id := v.FuzzerID()
	stale := knownViolationsFor(id).Clone()
	// Two API versions of a resource share an ID.
	validators := []FieldSetValidator{v}
	for _, other := range GetRegisteredFuzzers() {
		if o, ok := other.(FieldSetValidator); ok && o != v && stale.Len() > 0 && o.FuzzerID() == id {
			validators = append(validators, o)
		}
	}
	for _, v := range validators {
		for _, violation := range cachedFieldSetViolations(v) {
			stale.Delete(violation.Key())
		}
	}
	var out []string
	for _, key := range sets.List(stale) {
		out = append(out, id+" "+key)
	}
	staleKnownViolations.Store(v, out)
	return out
}

// StaleKnownViolationsMessage tells how to remove stale entries.
func StaleKnownViolationsMessage(stale []string) string {
	return fmt.Sprintf("%d entries of %s are no longer needed (fixed). Remove them, by hand or with WRITE_GOLDEN_OUTPUT=1 go test ./pkg/fuzztesting/fuzztests/ -run '^TestFuzzerFieldSets$', so that the field cannot be hidden again:\n  %s",
		len(stale), KnownFieldSetViolationsFile, strings.Join(stale, "\n  "))
}

// requireValidFieldSets fails the test if the fuzzer's field declarations
// hide proto fields from fuzzing (see FieldSetFailure), or if its entries in
// known_fieldset_violations.txt are stale. Checking staleness here, and not
// only in TestFuzzerFieldSets, makes the change that fixes a resource fail:
// presubmits scoped to one service run the fuzzers but not that test.
func requireValidFieldSets(t *testing.T, v FieldSetValidator) {
	t.Helper()
	if stale := StaleKnownViolations(v); len(stale) > 0 {
		t.Fatal(StaleKnownViolationsMessage(stale))
	}
	if report := FieldSetFailure(v, StrictFieldSets()); report != "" {
		t.Fatal(report)
	}
}
