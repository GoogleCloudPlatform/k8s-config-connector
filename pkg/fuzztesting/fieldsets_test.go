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
	"reflect"
	"strings"
	"testing"

	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	k8sv1alpha1 "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	"github.com/google/go-cmp/cmp"
	"google.golang.org/protobuf/types/descriptorpb"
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

// testServiceStatus nests the ObservedState, as the Status of a KRM resource.
type testServiceStatus struct {
	ExternalRef   *string                   `json:"externalRef,omitempty"`
	ObservedState *testServiceObservedState `json:"observedState,omitempty"`
}

// TestKRMExposureFindsNestedObservedState: some fuzzers register the mapper of
// the whole Status instead of the ObservedState.
func TestKRMExposureFindsNestedObservedState(t *testing.T) {
	md := (&descriptorpb.ServiceDescriptorProto{}).ProtoReflect().Descriptor()
	e := newKRMExposure(md, reflect.TypeFor[testServiceSpec](), reflect.TypeFor[testServiceStatus]())
	want := []string{"status.observedState.method[].serverStreaming"}
	if diff := cmp.Diff(want, e.locate(".method[].server_streaming")); diff != "" {
		t.Errorf("locate() diff (-want +got):\n%s", diff)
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
	for value, want := range map[string]bool{"": false, "0": false, "false": false, "1": true, "true": true, "TRUE": true, "yes": false} {
		t.Setenv(strictFieldSetsEnv, value)
		if got := StrictFieldSets(); got != want {
			t.Errorf("StrictFieldSets() with %s=%q = %v, want %v", strictFieldSetsEnv, value, got, want)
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
