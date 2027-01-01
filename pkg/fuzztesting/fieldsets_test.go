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
	"math/rand"
	"reflect"
	"strings"
	"testing"

	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	k8sv1alpha1 "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/test/fuzz"
	"github.com/google/go-cmp/cmp"
	"google.golang.org/protobuf/encoding/prototext"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/testing/protocmp"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/known/structpb"
	"k8s.io/apimachinery/pkg/util/sets"
)

func TestNormalizeFieldPath(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{".a", ".a"},
		{".a.b", ".a.b"},
		{".a[].b", ".a[].b"},
		{".a[key].b", ".a[].b"},
		{".a[123].b[x].c", ".a[].b[].c"},
		{".a[]", ".a"},
		{".a[][]", ".a"},
		{".a[].b[]", ".a[].b"},
	} {
		if got := normalizeFieldPath(tc.in); got != tc.want {
			t.Errorf("normalizeFieldPath(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestFieldPathHierarchy(t *testing.T) {
	for _, tc := range []struct {
		ancestor, descendant string
		want                 bool
	}{
		{".a", ".a.b", true},
		{".a", ".a[].b", true},
		{".a[].b", ".a[].b.c", true},
		{".a", ".a", false},
		{".a", ".ab", false},
		{".a.b", ".a[].b", false}, // ".a.b" does not traverse the list ".a"
		{".a.b", ".a", false},
	} {
		if got := isStrictAncestor(tc.ancestor, tc.descendant); got != tc.want {
			t.Errorf("isStrictAncestor(%q, %q) = %v, want %v", tc.ancestor, tc.descendant, got, tc.want)
		}
	}
	if diff := cmp.Diff([]string{".a[].b", ".a"}, strictAncestors(".a[].b[].c")); diff != "" {
		t.Errorf("strictAncestors diff (-want +got):\n%s", diff)
	}
	if got := strictAncestors(".a"); len(got) != 0 {
		t.Errorf("strictAncestors(.a) = %v, want none", got)
	}
	if diff := cmp.Diff([]string{"a", "b", "c"}, protoPathSegments(".a[].b[key].c")); diff != "" {
		t.Errorf("protoPathSegments diff (-want +got):\n%s", diff)
	}
}

// testService builds a ServiceDescriptorProto with two methods, one of which
// has server_streaming set.
func testService() *descriptorpb.ServiceDescriptorProto {
	return &descriptorpb.ServiceDescriptorProto{
		Name: proto.String("svc"),
		Method: []*descriptorpb.MethodDescriptorProto{
			{
				Name: proto.String("m1"), InputType: proto.String("in1"), ClientStreaming: proto.Bool(true), ServerStreaming: proto.Bool(true),
				Options: &descriptorpb.MethodOptions{Deprecated: proto.Bool(true)},
			},
			{Name: proto.String("m2"), OutputType: proto.String("out2")},
		},
		Options: &descriptorpb.ServiceOptions{Deprecated: proto.Bool(true), Features: &descriptorpb.FeatureSet{}},
	}
}

func TestFieldClearer(t *testing.T) {
	for _, tc := range []struct {
		name            string
		msg             proto.Message
		targets, ignore []string
		want            string
	}{
		{
			name:   "ignored paths are cleared",
			msg:    testService(),
			ignore: []string{".name", ".options", ".method[].options"},
			want:   `method:{name:"m1" input_type:"in1" client_streaming:true server_streaming:true} method:{name:"m2" output_type:"out2"}`,
		},
		{
			name:    "ignored descendant of a target is cleared, emptied target containers are kept",
			msg:     testService(),
			targets: []string{".method", ".options.deprecated"},
			ignore:  []string{".name", ".method[].server_streaming", ".method[].options", ".options.features"},
			want:    `method:{name:"m1" input_type:"in1" client_streaming:true} method:{name:"m2" output_type:"out2"} options:{deprecated:true}`,
		},
		{
			// FuzzStatus of a message split between spec and status: the status
			// sub-field survives although its ancestor is a spec (ignored) field,
			// and list elements left empty are pruned.
			name:    "target nested under an ignored ancestor is kept (most specific wins)",
			msg:     testService(),
			targets: []string{".method[].server_streaming"},
			ignore:  []string{".name", ".method", ".options"},
			want:    `method:{server_streaming:true}`,
		},
		{
			name: "ignored ancestor is cleared when its nested target is unset",
			msg: &descriptorpb.ServiceDescriptorProto{Method: []*descriptorpb.MethodDescriptorProto{
				{Name: proto.String("m1")}, {Name: proto.String("m2")},
			}},
			targets: []string{".method[].server_streaming"},
			ignore:  []string{".method"},
			want:    ``,
		},
		{
			name:    "exact collision: ignore wins",
			msg:     testService(),
			targets: []string{".options"},
			ignore:  []string{".options", ".name", ".method"},
			want:    ``,
		},
		{
			// m1's options only has "deprecated", which is ignored again: the
			// target container is kept (like any target), m2 is pruned.
			name:    "alternating declarations: ignored, target, ignored",
			msg:     testService(),
			targets: []string{".method[].options"},
			ignore:  []string{".name", ".options", ".method", ".method[].options.deprecated"},
			want:    `method:{options:{}}`,
		},
		{
			name:    "alternating declarations keep the nested target",
			msg:     testService(),
			targets: []string{".method[].options"},
			ignore:  []string{".name", ".options", ".method", ".method[].options.features"},
			want:    `method:{options:{deprecated:true}}`,
		},
		{
			name:    "list element markers are equivalent to the list field",
			msg:     testService(),
			ignore:  []string{".method[]", ".name", ".options"},
			targets: []string{},
			want:    ``,
		},
		{
			name: "map values: target nested under an ignored map",
			msg: &structpb.Struct{Fields: map[string]*structpb.Value{
				"a": structpb.NewStringValue("x"),
				"b": structpb.NewNumberValue(1),
			}},
			targets: []string{".fields[].string_value"},
			ignore:  []string{".fields"},
			want:    `fields:{key:"a" value:{string_value:"x"}}`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			msg := proto.Clone(tc.msg)
			newFieldClearer(sets.New(tc.targets...), sets.New(tc.ignore...)).Clear(msg.ProtoReflect())
			want := proto.Clone(tc.msg)
			proto.Reset(want)
			if err := prototext.Unmarshal([]byte(tc.want), want); err != nil {
				t.Fatalf("bad want: %v", err)
			}
			if diff := cmp.Diff(want, msg, protocmp.Transform()); diff != "" {
				t.Errorf("Clear() diff (-want +got):\n%s", diff)
			}
		})
	}
}

// TestFieldClearerMatchesClearFieldsWithoutNestedTargets checks that the new
// clearer behaves exactly like the old fuzz.ClearFields visitor whenever no
// target is nested under an ignored path, so existing fuzzers only fuzz more
// fields, never fewer.
func TestFieldClearerMatchesClearFieldsWithoutNestedTargets(t *testing.T) {
	ignoreSets := [][]string{
		{".name"},
		{".method"},
		{".method[].options", ".options.features"},
		{".method[].server_streaming", ".options"},
		{".options.uninterpreted_option[].name", ".method[].options.features"},
	}
	targets := []string{".method[].name", ".options.deprecated"}
	compared := 0
	for seed := int64(0); seed < 200; seed++ {
		randStream := rand.New(rand.NewSource(seed))
		orig := &descriptorpb.ServiceDescriptorProto{}
		fuzz.FillWithRandom(t, randStream, orig)
		for _, ignore := range ignoreSets {
			want := proto.Clone(orig)
			fuzz.Visit("", want.ProtoReflect(), nil, &fuzz.ClearFields{Paths: sets.New(ignore...)})

			// Without targets, the clearer is the old visitor.
			got := proto.Clone(orig)
			newFieldClearer(nil, sets.New(ignore...)).Clear(got.ProtoReflect())
			if diff := cmp.Diff(want, got, protocmp.Transform()); diff != "" {
				t.Fatalf("seed %d, ignore %v: clearer without targets differs from fuzz.ClearFields (-want +got):\n%s", seed, ignore, diff)
			}

			// Targets that are not nested under an ignored path change nothing.
			if hasTargetBelowIgnored(targets, ignore) {
				continue
			}
			compared++
			got = proto.Clone(orig)
			newFieldClearer(sets.New(targets...), sets.New(ignore...)).Clear(got.ProtoReflect())
			if diff := cmp.Diff(want, got, protocmp.Transform()); diff != "" {
				t.Fatalf("seed %d, ignore %v: clearer with unrelated targets differs from fuzz.ClearFields (-want +got):\n%s", seed, ignore, diff)
			}
		}
	}
	if compared == 0 {
		t.Fatalf("no ignore set without nested targets was compared")
	}
}

// isStrictAncestor reports whether the normalized path descendant lies
// strictly below the normalized path ancestor.
func isStrictAncestor(ancestor, descendant string) bool {
	return strings.HasPrefix(descendant, ancestor+".") || strings.HasPrefix(descendant, ancestor+"[]")
}

func hasTargetBelowIgnored(targets, ignore []string) bool {
	for _, i := range ignore {
		for _, target := range targets {
			if isStrictAncestor(normalizeFieldPath(i), target) {
				return true
			}
		}
	}
	return false
}

func TestFieldDeclarationsCollisions(t *testing.T) {
	d := newFieldDeclarations(
		sets.New(".task_groups", ".labels", ".a"),
		sets.New(".task_groups", ".b"),
		sets.New(".labels", ".a[]", ".c"),
		map[string]sets.Set[string]{".labels": sets.New(reasonLabelsAnnotations)},
	)
	got := d.collisions()
	want := []FieldSetViolation{
		{Kind: FieldSetCollision, Path: ".a", Sets: []string{"SpecFields", "UnimplementedFields (UnimplementedFields.Insert)"}},
		{Kind: FieldSetCollision, Path: ".labels", Sets: []string{"SpecFields", "UnimplementedFields (Unimplemented_LabelsAnnotations)"}},
		{Kind: FieldSetCollision, Path: ".task_groups", Sets: []string{"SpecFields", "StatusFields"}},
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("collisions() diff (-want +got):\n%s", diff)
	}
	if key := got[2].Key(); key != "collision .task_groups" {
		t.Errorf("Key() = %q", key)
	}
}

func TestFieldDeclarationsShadowed(t *testing.T) {
	d := newFieldDeclarations(
		sets.New(".config", ".x.y", ".both"),
		sets.New(".config.state", ".tags.fingerprint", ".both"),
		sets.New(".x", ".config.extra", ".both.inner_unimplemented"),
		nil,
	)
	got := d.shadowed()
	want := []FieldSetViolation{
		// spec target below an unimplemented ancestor
		{Kind: FieldSetShadowed, Path: ".x.y", Ancestor: ".x", Sets: []string{"SpecFields", "UnimplementedFields"}},
		// status target below a spec ancestor
		{Kind: FieldSetShadowed, Path: ".config.state", Ancestor: ".config", Sets: []string{"StatusFields", "SpecFields"}},
	}
	// ".tags.fingerprint" has no declared ancestor; ".config.extra" is an
	// unimplemented descendant of a target (benign); ".both" is a collision.
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("shadowed() diff (-want +got):\n%s", diff)
	}
}

func TestFieldDeclarationsKRMExposed(t *testing.T) {
	md := (&descriptorpb.ServiceDescriptorProto{}).ProtoReflect().Descriptor()
	e := newKRMExposure(md, reflect.TypeFor[testServiceSpec](), reflect.TypeFor[testServiceObservedState]())
	d := newFieldDeclarations(
		sets.New(".method", ".options.deprecated"),
		sets.New[string](),
		sets.New(
			".name",                      // identity: not exposed
			".method[].client_streaming", // exposed in spec
			".method[].server_streaming", // exposed in status
			".method[].options",          // not exposed
			".options.deprecated",        // collision, reported separately
			".method[].input_type",       // exposed, but deliberately categorized
			".method[].output_type",      // exposed, inserted directly (no reason)
		),
		map[string]sets.Set[string]{
			".name":                      sets.New(reasonIdentity),
			".method[].client_streaming": sets.New(reasonNotYetTriaged),
			".method[].server_streaming": sets.New(reasonInternal),
			".method[].options":          sets.New(reasonNotYetTriaged),
			".options.deprecated":        sets.New(reasonNotYetTriaged),
			".method[].input_type":       sets.New(reasonIdentityField),
		},
	)
	got := d.krmExposed(e)
	want := []FieldSetViolation{
		{Kind: FieldSetKRMExposed, Path: ".method[].client_streaming", Sets: []string{reasonNotYetTriaged}, KRMPaths: []string{"spec.method[].clientStreaming"}},
		{Kind: FieldSetKRMExposed, Path: ".method[].output_type", Sets: []string{reasonUncategorized}, KRMPaths: []string{"spec.method[].outputType"}},
		{Kind: FieldSetKRMExposed, Path: ".method[].server_streaming", Sets: []string{reasonInternal}, KRMPaths: []string{"status.observedState.method[].serverStreaming"}},
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("krmExposed() diff (-want +got):\n%s", diff)
	}
}

func TestExplainViolationsMarksKnown(t *testing.T) {
	vs := []FieldSetViolation{
		{Kind: FieldSetCollision, Path: ".a", Sets: []string{"SpecFields", "StatusFields"}},
		{Kind: FieldSetKRMExposed, Path: ".b", Sets: []string{reasonNotYetTriaged}, KRMPaths: []string{"spec.b"}},
	}
	got := explainViolations("my/fuzzer", vs, sets.New("collision .a"), func(v FieldSetViolation) []string { return []string{"probe for " + v.Path} })
	for _, want := range []string{
		"fuzzer my/fuzzer hides proto fields from fuzzing (2 field-set violation(s))",
		"[collision] .a (grandfathered in known_fieldset_violations.txt)",
		"[krm-exposed] .b (NEW)",
		"probe for .b",
		"Fix: declare \".a\" in exactly one set",
		"FUZZ_STRICT=true",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("explanation missing %q:\n%s", want, got)
		}
	}
}

func TestStrictFieldSets(t *testing.T) {
	for value, want := range map[string]bool{"": false, "0": false, "false": false, "1": true, "true": true, "TRUE": true, "yes": true} {
		t.Setenv(StrictFieldSetsEnv, value)
		if got := StrictFieldSets(); got != want {
			t.Errorf("StrictFieldSets() with %s=%q = %v, want %v", StrictFieldSetsEnv, value, got, want)
		}
	}
}

// TestKRMTypeID: the ID of a resource must survive its promotion.
func TestKRMTypeID(t *testing.T) {
	for _, tc := range []struct {
		typ  reflect.Type
		want string
	}{
		{reflect.TypeFor[refsv1beta1.ProjectRef](), "refs.ProjectRef"},
		{reflect.TypeFor[k8sv1alpha1.Condition](), "pkg/apis/k8s.Condition"},
		{reflect.TypeFor[testServiceSpec](), "pkg/fuzztesting.testServiceSpec"},
	} {
		if got := krmTypeID(tc.typ); got != tc.want {
			t.Errorf("krmTypeID(%v) = %q, want %q", tc.typ, got, tc.want)
		}
	}
}
