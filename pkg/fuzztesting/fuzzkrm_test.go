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
	"strings"
	"testing"

	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/google/go-cmp/cmp"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/testing/protocmp"
	"google.golang.org/protobuf/types/descriptorpb"
	"k8s.io/apimachinery/pkg/util/sets"
)

const fuzzSeeds = 300

// firstDiff runs ft for seeds [0, fuzzSeeds) and returns the first round-trip
// diff, or "" if every seed round-trips.
func firstDiff[KRMType any](t *testing.T, ft *FuzzTest[*descriptorpb.ServiceDescriptorProto, KRMType]) string {
	t.Helper()
	for seed := int64(0); seed < fuzzSeeds; seed++ {
		p1 := ft.input(t, seed)
		_, p2, err := ft.roundTrip(p1)
		if err != nil {
			t.Fatalf("seed %d: %v", seed, err)
		}
		if diff := cmp.Diff(p1, p2, protocmp.Transform()); diff != "" {
			return diff
		}
	}
	return ""
}

// fuzzedServerStreaming reports whether FuzzStatus ever puts
// .method[].server_streaming into the message it round-trips.
func fuzzedServerStreaming(t *testing.T, ft *FuzzTest[*descriptorpb.ServiceDescriptorProto, testServiceObservedState]) bool {
	for seed := int64(0); seed < fuzzSeeds; seed++ {
		for _, m := range ft.input(t, seed).GetMethod() {
			if m.ServerStreaming != nil {
				return true
			}
		}
	}
	return false
}

// TestPartialSplitIsFuzzedInBothDirections: ".method" is a spec field whose
// sub-field ".method[].server_streaming" is a status field. FuzzStatus must
// fuzz that sub-field even though its ancestor is ignored by FuzzStatus.
func TestPartialSplitIsFuzzedInBothDirections(t *testing.T) {
	f := newTestServiceFuzzer(testServiceMapper{})
	if vs := f.ValidateFieldSets(); len(vs) != 0 {
		t.Fatalf("ValidateFieldSets() = %v, want none", vs)
	}
	if diff := firstDiff(t, f.specFuzzTest()); diff != "" {
		t.Errorf("spec round-trip failed:\n%s", diff)
	}
	if diff := firstDiff(t, f.statusFuzzTest()); diff != "" {
		t.Errorf("status round-trip failed:\n%s", diff)
	}
	if !fuzzedServerStreaming(t, f.statusFuzzTest()) {
		t.Errorf("FuzzStatus never fuzzed .method[].server_streaming")
	}
	// And the public entry points pass.
	for seed := int64(0); seed < 50; seed++ {
		f.FuzzSpec(t, seed)
		f.FuzzStatus(t, seed)
	}
}

// TestShadowedStatusFieldBugIsCaught is the regression test for the silent
// erasure: with the old clearing (ignored ancestors cleared together with their
// nested targets), a status mapper that drops ".method[].server_streaming"
// passed; now the round-trip catches it.
func TestShadowedStatusFieldBugIsCaught(t *testing.T) {
	f := newTestServiceFuzzer(testServiceMapper{dropServerStreaming: true})

	legacy := f.statusFuzzTest()
	legacy.TargetFields = sets.New[string]() // old behavior: TargetFields were not used for clearing
	if fuzzedServerStreaming(t, legacy) {
		t.Fatalf("old clearing fuzzed .method[].server_streaming; the test no longer reproduces the blind spot")
	}
	if diff := firstDiff(t, legacy); diff != "" {
		t.Fatalf("old clearing caught the bug, the test no longer reproduces the blind spot:\n%s", diff)
	}

	diff := firstDiff(t, f.statusFuzzTest())
	if !strings.Contains(diff, "server_streaming") {
		t.Errorf("status round-trip diff = %q, want it to report the dropped server_streaming", diff)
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

// TestGrandfatheredShadowedTargetKeepsLegacyClearing: for a legacy fuzzer
// whose nested target is not mapped yet, a "shadowed" entry keeps the old
// clearing (so existing CI stays green) and reports the debt; strict mode
// fuzzes the field and catches the bug.
func TestGrandfatheredShadowedTargetKeepsLegacyClearing(t *testing.T) {
	newFuzzer := func() *testServiceFuzzer { return newTestServiceFuzzer(testServiceMapper{dropServerStreaming: true}) }
	id := newFuzzer().FuzzerID()
	withKnownFieldSetViolations(t, map[string]sets.Set[string]{id: sets.New("shadowed .method[].server_streaming")})

	f := newFuzzer()
	want := []FieldSetViolation{{Kind: FieldSetShadowed, Path: ".method[].server_streaming", Ancestor: ".method", Sets: []string{"StatusFields", "SpecFields"}}}
	if diff := cmp.Diff(want, f.ValidateFieldSets()); diff != "" {
		t.Errorf("ValidateFieldSets() diff (-want +got):\n%s", diff)
	}
	if got := FieldSetFailure(f, false); got != "" {
		t.Errorf("lenient FieldSetFailure() = %s, want none", got)
	}
	if diff := firstDiff(t, f.statusFuzzTest()); diff != "" {
		t.Errorf("grandfathered target must keep the legacy clearing, got diff:\n%s", diff)
	}

	t.Setenv(StrictFieldSetsEnv, "true")
	if got := FieldSetFailure(f, true); !strings.Contains(got, "[shadowed] .method[].server_streaming (grandfathered") {
		t.Errorf("strict FieldSetFailure() = %s", got)
	}
	if diff := firstDiff(t, f.statusFuzzTest()); !strings.Contains(diff, "server_streaming") {
		t.Errorf("strict mode must fuzz the grandfathered target and catch the bug, diff = %q", diff)
	}
}

// TestGrandfatheredShadowedTargetIgnoresSpelling: the legacy clearing applies
// however the declaration spells the path, e.g. with a list index.
func TestGrandfatheredShadowedTargetIgnoresSpelling(t *testing.T) {
	f := newTestServiceFuzzer(testServiceMapper{dropServerStreaming: true})
	f.StatusFields = sets.New(".method[0].server_streaming")
	withKnownFieldSetViolations(t, map[string]sets.Set[string]{f.FuzzerID(): sets.New("shadowed .method[].server_streaming")})
	if diff := firstDiff(t, f.statusFuzzTest()); diff != "" {
		t.Errorf("grandfathered target must keep the legacy clearing, got diff:\n%s", diff)
	}
}

// TestShadowedEntryStaleness: an entry is needed only as long as the mapper
// loses the target, so it cannot keep itself alive.
func TestShadowedEntryStaleness(t *testing.T) {
	entry := "shadowed .method[].server_streaming"
	for _, drop := range []bool{true, false} {
		f := newTestServiceFuzzer(testServiceMapper{dropServerStreaming: drop})
		withKnownFieldSetViolations(t, map[string]sets.Set[string]{f.FuzzerID(): sets.New(entry)})
		var want []string
		if !drop {
			want = []string{f.FuzzerID() + " " + entry}
		}
		if diff := cmp.Diff(want, StaleKnownViolations(t, f)); diff != "" {
			t.Errorf("dropServerStreaming=%v: StaleKnownViolations() diff (-want +got):\n%s", drop, diff)
		}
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
	if diff := cmp.Diff([]string{id + " collision .options"}, StaleKnownViolations(t, f)); diff != "" {
		t.Errorf("StaleKnownViolations() diff (-want +got):\n%s", diff)
	}
	f = newTestServiceFuzzer(testServiceMapper{})
	f.StatusField(".method")
	withKnownFieldSetViolations(t, map[string]sets.Set[string]{id: sets.New("collision .method")})
	if got := StaleKnownViolations(t, f); got != nil {
		t.Errorf("StaleKnownViolations() = %v, want none", got)
	}
}

func TestUnimplementedReasonsAreRecorded(t *testing.T) {
	f := NewKRMTypedSpecFuzzer(&descriptorpb.ServiceDescriptorProto{}, testServiceMapper{}.specFromProto, testServiceMapper{}.specToProto)
	f.Unimplemented_Internal(".a")
	f.Unimplemented_Identity(".b")
	f.Unimplemented_LabelsAnnotations(".c")
	f.Unimplemented_Etag()
	f.Ignore_JSONBookkeeping(".d")
	f.Unimplemented_NotYetTriaged(".e")
	f.IdentityField(".f")
	f.UnimplementedFields.Insert(".g")
	d := f.declarations()
	for path, want := range map[string]string{
		".a": reasonInternal, ".b": reasonIdentity, ".c": reasonLabelsAnnotations, ".etag": reasonEtag,
		".d": reasonJSONBookkeeping, ".e": reasonNotYetTriaged, ".f": reasonIdentityField, ".g": reasonUncategorized,
	} {
		if got := d.unimplementedReasons(path); len(got) != 1 || got[0] != want {
			t.Errorf("unimplementedReasons(%q) = %v, want [%s]", path, got, want)
		}
	}
	if !f.UnimplementedFields.HasAll(".a", ".b", ".c", ".etag", ".d", ".e", ".f", ".g") {
		t.Errorf("UnimplementedFields = %v", sets.List(f.UnimplementedFields))
	}
}

// Types for the no-proto fuzzer tests.
type noProtoAPI struct {
	Name   string
	Config *noProtoConfig
	State  string
}

type noProtoConfig struct {
	Size  int64
	Owner string
}

type noProtoSpec struct{}

func TestNoProtoFieldSets(t *testing.T) {
	f := NewKRMTypedSpecFuzzer_NoProto(&noProtoAPI{},
		func(*direct.MapContext, *noProtoAPI) *noProtoSpec { return &noProtoSpec{} },
		func(*direct.MapContext, *noProtoSpec) *noProtoAPI { return &noProtoAPI{} },
	)
	f.SpecField(".Config")
	f.StatusField(".Config.Owner") // shadowed: the filler never fills it
	f.StatusField(".State")
	f.Unimplemented_NotYetTriaged(".State") // collision
	f.IdentityField(".Name")
	want := []FieldSetViolation{
		{Kind: FieldSetCollision, Path: ".State", Sets: []string{"StatusFields", "UnimplementedFields (UnimplementedFields.Insert)"}},
		{Kind: FieldSetShadowed, Path: ".Config.Owner", Ancestor: ".Config", Sets: []string{"StatusFields", "SpecFields"}},
	}
	if diff := cmp.Diff(want, f.ValidateFieldSets()); diff != "" {
		t.Errorf("ValidateFieldSets() diff (-want +got):\n%s", diff)
	}
	if id, want := f.FuzzerID(), "pkg/fuzztesting.noProtoSpec:pkg/fuzztesting.noProtoAPI"; id != want {
		t.Errorf("FuzzerID() = %q, want %q", id, want)
	}
	if got := FieldSetFailure(f, false); !strings.Contains(got, "[shadowed] .Config.Owner (NEW)") {
		t.Errorf("FieldSetFailure() = %s", got)
	}
}

// TestFuzzTestRoundTripErrors keeps the historical error messages.
func TestFuzzTestRoundTripErrors(t *testing.T) {
	fromErr := NewFuzzTest(&descriptorpb.ServiceDescriptorProto{},
		func(ctx *direct.MapContext, _ *descriptorpb.ServiceDescriptorProto) *testServiceSpec {
			ctx.Errorf("bad proto")
			return nil
		}, testServiceMapper{}.specToProto)
	if _, _, err := fromErr.roundTrip(&descriptorpb.ServiceDescriptorProto{}); err == nil || err.Error() != "error mapping from proto to krm: bad proto" {
		t.Errorf("roundTrip() error = %v", err)
	}
	toErr := NewFuzzTest(&descriptorpb.ServiceDescriptorProto{}, testServiceMapper{}.specFromProto,
		func(ctx *direct.MapContext, _ *testServiceSpec) *descriptorpb.ServiceDescriptorProto {
			ctx.Errorf("bad krm")
			return nil
		})
	if _, _, err := toErr.roundTrip(&descriptorpb.ServiceDescriptorProto{Name: proto.String("x")}); err == nil || err.Error() != "error mapping from krm to proto: bad krm" {
		t.Errorf("roundTrip() error = %v", err)
	}
}
