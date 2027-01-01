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
	got, err := parseKnownFieldSetViolations(`
# comment
a/v1.ASpec:google.a.v1.A collision .x

b/v1.BSpec:google.b.v1.B krm-exposed .y[].z
b/v1.BSpec:google.b.v1.B shadowed .w.v
`)
	if err != nil {
		t.Fatalf("parseKnownFieldSetViolations: %v", err)
	}
	want := map[string]sets.Set[string]{
		"a/v1.ASpec:google.a.v1.A": sets.New("collision .x"),
		"b/v1.BSpec:google.b.v1.B": sets.New("krm-exposed .y[].z", "shadowed .w.v"),
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("parsed diff (-want +got):\n%s", diff)
	}

	for _, bad := range []string{"id collision", "id unknown-kind .x", "id collision .x extra"} {
		if _, err := parseKnownFieldSetViolations(bad); err == nil {
			t.Errorf("parseKnownFieldSetViolations(%q): want error", bad)
		}
	}
}

// TestEmbeddedKnownFieldSetViolations keeps the checked-in list well-formed:
// parseable, sorted and without duplicates (as WRITE_GOLDEN_OUTPUT writes it).
func TestEmbeddedKnownFieldSetViolations(t *testing.T) {
	if _, err := loadKnownFieldSetViolations(); err != nil {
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

func TestFieldSetFailure(t *testing.T) {
	declareCollision := func(f *testServiceFuzzer) { f.StatusField(".method") }
	declareKRMExposed := func(f *testServiceFuzzer) {
		f.SpecFields.Delete(".method")
		f.SpecField(".method[].name")
		f.SpecField(".method[].input_type")
		f.SpecField(".method[].output_type")
		f.Unimplemented_NotYetTriaged(".method[].client_streaming")
	}
	for _, tc := range []struct {
		name    string
		mapper  testServiceMapper
		declare func(*testServiceFuzzer)
		want    []string // substrings of the report; nil means no failure
	}{
		{name: "valid declarations", declare: func(*testServiceFuzzer) {}},
		{
			name:    "spec/status collision with a mapper bug hidden behind it",
			mapper:  testServiceMapper{dropClientStreaming: true},
			declare: declareCollision,
			want: []string{
				"[collision] .method (NEW)",
				`".method" is declared in SpecFields and StatusFields`,
				"never fuzzed",
				"1 of 4 not preserved by the mapper",
				"DROPPED .method[].client_streaming (KRM spec.method[].clientStreaming)",
				`Fix: declare ".method" in exactly one set`,
				"the most specific declaration wins",
			},
		},
		{
			name:    "mapped field also declared unimplemented",
			declare: func(f *testServiceFuzzer) { f.Unimplemented_NotYetTriaged(".options") },
			want: []string{
				"[collision] .options (NEW)",
				"SpecFields and UnimplementedFields (Unimplemented_NotYetTriaged)",
				"FuzzStatus already ignores SpecFields",
			},
		},
		{
			name:    "KRM-exposed field hidden in Unimplemented_NotYetTriaged, dropped by the mapper",
			mapper:  testServiceMapper{dropClientStreaming: true},
			declare: declareKRMExposed,
			want: []string{
				"[krm-exposed] .method[].client_streaming (NEW)",
				"declared Unimplemented_NotYetTriaged, but the KRM types expose it as spec.method[].clientStreaming",
				"DROPPED .method[].client_streaming",
				`f.SpecField(".method[].client_streaming")`,
			},
		},
		{
			name:    "KRM-exposed field hidden in Unimplemented_NotYetTriaged, mapped correctly",
			declare: declareKRMExposed,
			want:    []string{"[krm-exposed] .method[].client_streaming (NEW)", "all 1 round-trip; the mapper already handles it, so only the declaration is wrong"},
		},
		{
			name:    "deliberately categorized fields are accepted",
			declare: func(f *testServiceFuzzer) { f.Ignore_JSONBookkeeping(".method[].output_type") },
			want:    []string{
				// .method[].output_type is now both a (nested) spec target and
				// unimplemented: not a collision (different paths) and not
				// krm-exposed (deliberate category).
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newTestServiceFuzzer(tc.mapper)
			tc.declare(f)
			got := FieldSetFailure(f, false)
			if len(tc.want) == 0 {
				if got != "" {
					t.Fatalf("FieldSetFailure() = %s, want none", got)
				}
				return
			}
			for _, want := range tc.want {
				if !strings.Contains(got, want) {
					t.Errorf("FieldSetFailure() missing %q:\n%s", want, got)
				}
			}
		})
	}
}

// TestKnownViolationsAreGrandfathered: a violation listed in
// known_fieldset_violations.txt does not fail FuzzSpec / FuzzStatus, unless
// FUZZ_STRICT is set; violations that are not listed always fail.
func TestKnownViolationsAreGrandfathered(t *testing.T) {
	newFuzzer := func() *testServiceFuzzer {
		f := newTestServiceFuzzer(testServiceMapper{})
		f.StatusField(".method")                                    // collision with SpecField(".method")
		f.Unimplemented_NotYetTriaged(".method[].client_streaming") // krm-exposed: spec.method[].clientStreaming
		return f
	}
	id := newFuzzer().FuzzerID()
	if want := "pkg/fuzztesting.testServiceSpec:google.protobuf.ServiceDescriptorProto"; id != want {
		t.Fatalf("FuzzerID() = %q, want %q", id, want)
	}

	withKnownFieldSetViolations(t, map[string]sets.Set[string]{id: sets.New("collision .method")})
	f := newFuzzer()
	got := FieldSetFailure(f, false)
	if !strings.Contains(got, "[krm-exposed] .method[].client_streaming (NEW)") || strings.Contains(got, "[collision]") {
		t.Errorf("lenient FieldSetFailure() must report only the new violation:\n%s", got)
	}
	got = FieldSetFailure(f, true)
	if !strings.Contains(got, "[collision] .method (grandfathered in known_fieldset_violations.txt)") || !strings.Contains(got, "[krm-exposed] .method[].client_streaming (NEW)") {
		t.Errorf("strict FieldSetFailure() must report every violation:\n%s", got)
	}

	withKnownFieldSetViolations(t, map[string]sets.Set[string]{id: sets.New("collision .method", "krm-exposed .method[].client_streaming")})
	if got := FieldSetFailure(newFuzzer(), false); got != "" {
		t.Errorf("lenient FieldSetFailure() with everything grandfathered = %s, want none", got)
	}
}

func TestStaleKnownViolations(t *testing.T) {
	f := newTestServiceFuzzer(testServiceMapper{})
	f.StatusField(".method") // collision with SpecField(".method")
	id := f.FuzzerID()
	withKnownFieldSetViolations(t, map[string]sets.Set[string]{
		id:      sets.New("collision .method", "collision .options"),
		"other": sets.New("collision .x"),
	})
	if diff := cmp.Diff([]string{id + " collision .options"}, StaleKnownViolations(f)); diff != "" {
		t.Errorf("StaleKnownViolations() diff (-want +got):\n%s", diff)
	}
	f = newTestServiceFuzzer(testServiceMapper{})
	f.StatusField(".method")
	withKnownFieldSetViolations(t, map[string]sets.Set[string]{id: sets.New("collision .method")})
	if got := StaleKnownViolations(f); got != nil {
		t.Errorf("StaleKnownViolations() = %v, want none", got)
	}
}
