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
	"sort"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"k8s.io/apimachinery/pkg/util/sets"
)

func TestParseKnownFieldSetViolations(t *testing.T) {
	got, err := ParseKnownFieldSetViolations(`
# comment
a/v1.ASpec:google.a.v1.A collision .x

b/v1.BSpec:google.b.v1.B krm-exposed .y[].z
b/v1.BSpec:google.b.v1.B shadowed .w.v
`)
	if err != nil {
		t.Fatalf("ParseKnownFieldSetViolations: %v", err)
	}
	want := map[string]sets.Set[string]{
		"a/v1.ASpec:google.a.v1.A": sets.New("collision .x"),
		"b/v1.BSpec:google.b.v1.B": sets.New("krm-exposed .y[].z", "shadowed .w.v"),
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("parsed diff (-want +got):\n%s", diff)
	}

	for _, bad := range []string{"id collision", "id unknown-kind .x", "id collision .x extra"} {
		if _, err := ParseKnownFieldSetViolations(bad); err == nil {
			t.Errorf("ParseKnownFieldSetViolations(%q): want error", bad)
		}
	}
}

// TestEmbeddedKnownFieldSetViolations keeps the checked-in list well-formed:
// parseable, sorted and without duplicates (as WRITE_GOLDEN_OUTPUT writes it).
func TestEmbeddedKnownFieldSetViolations(t *testing.T) {
	if _, err := KnownFieldSetViolations(); err != nil {
		t.Fatalf("known_fieldset_violations.txt: %v", err)
	}
	var lines []string
	for _, line := range strings.Split(knownFieldSetViolationsText, "\n") {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
			lines = append(lines, line)
		}
	}
	if !sort.StringsAreSorted(lines) {
		t.Errorf("known_fieldset_violations.txt is not sorted; regenerate it with WRITE_GOLDEN_OUTPUT=1")
	}
	if dups := len(lines) - sets.New(lines...).Len(); dups != 0 {
		t.Errorf("known_fieldset_violations.txt has %d duplicate lines", dups)
	}
}
