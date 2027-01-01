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

// TestFuzzTestRoundTripErrors: mapper errors name the failing direction.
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
