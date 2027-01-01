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
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/fuzztesting"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/test"
	"k8s.io/apimachinery/pkg/util/sets"
)

// TestFuzzerFieldSets checks the field declarations of every registered KRM
// fuzzer (see pkg/fuzztesting/fieldsets.go). It fails on violations that are
// not listed in known_fieldset_violations.txt, so new fuzzers and new
// declarations cannot hide fields, and on listed entries that no longer occur.
//
// WRITE_GOLDEN_OUTPUT=1 removes the entries that no longer occur. As with
// test.CompareRatchetFile, it never adds entries.
func TestFuzzerFieldSets(t *testing.T) {
	if _, err := fuzztesting.KnownFieldSetViolations(); err != nil {
		t.Fatalf("parsing known field-set violations: %v", err)
	}
	p := filepath.Join("..", filepath.Base(fuzztesting.KnownFieldSetViolationsFile))
	baseline, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}

	checked := 0
	ids := sets.New[string]()
	found := sets.New[string]()
	stale := sets.New[string]()
	for _, f := range fuzztesting.GetRegisteredFuzzers() {
		v, ok := f.(fuzztesting.FieldSetValidator)
		if !ok {
			t.Errorf("registered fuzzer %T does not implement fuzztesting.FieldSetValidator", f)
			continue
		}
		checked++
		ids.Insert(v.FuzzerID())
		for _, violation := range v.ValidateFieldSets() {
			found.Insert(v.FuzzerID() + " " + violation.Key())
		}
		stale.Insert(fuzztesting.StaleKnownViolations(t, v)...)
		if report := fuzztesting.FieldSetFailure(v, false); report != "" {
			t.Error(report)
		}
	}
	if checked < 100 {
		t.Fatalf("expected to check many registered fuzzers, got %d", checked)
	}

	decision := test.ComputeRatchet(string(baseline), strings.Join(sets.List(found.Difference(stale)), "\n"))
	t.Logf("checked %d registered fuzzers: %d field-set violations, %d not listed in %s", checked, found.Len(), len(decision.Added), fuzztesting.KnownFieldSetViolationsFile)
	if test.ShouldPrune(decision, os.Getenv("WRITE_GOLDEN_OUTPUT") != "") {
		if err := os.WriteFile(p, []byte(decision.Pruned), 0644); err != nil {
			t.Fatal(err)
		}
		t.Logf("removed %d entries from %s", len(decision.Removed), p)
		return
	}

	if stale.Len() > 0 {
		t.Error(fuzztesting.StaleKnownViolationsMessage(sets.List(stale)))
	}
	for _, entry := range decision.Removed {
		// A removed fuzzer leaves entries that hide nothing. Presubmits scoped
		// to one service do not run this test, so failing here would break the
		// next, unrelated change instead.
		if id, _, _ := strings.Cut(entry, " "); !ids.Has(id) {
			t.Logf("no registered fuzzer matches the entry %q", entry)
		}
	}
}
