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
	"fmt"
	"os"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"google.golang.org/protobuf/reflect/protoreflect"
	"k8s.io/apimachinery/pkg/util/sets"
)

// A KRM fuzzer declares every proto field path in one of three sets:
//
//   - SpecFields: round-trips through SpecFromProto / SpecToProto.
//   - StatusFields: round-trips through StatusFromProto / StatusToProto.
//   - UnimplementedFields: not round-tripped by either mapper.
//
// FuzzSpec clears StatusFields + UnimplementedFields and FuzzStatus clears
// SpecFields + UnimplementedFields. The most specific declaration wins:
// f.SpecField(".config") plus f.StatusField(".config.state") means that
// ".config.state" is a status field and the rest of ".config" is spec.
//
// This file reports declarations that hide fields from both directions.

// FieldSetViolationKind classifies a FieldSetViolation.
type FieldSetViolationKind string

const (
	// FieldSetCollision means a path is declared in more than one of
	// SpecFields, StatusFields and UnimplementedFields. Both directions clear
	// it, so it is never fuzzed.
	FieldSetCollision FieldSetViolationKind = "collision"
	// FieldSetShadowed means a target path is nested under a path declared in
	// another set and is skipped together with it. Only KRMTypedFuzzer_NoProto
	// has this limitation: its reflection-based filler skips whole fields.
	FieldSetShadowed FieldSetViolationKind = "shadowed"
	// FieldSetKRMExposed means a path declared as unimplemented (and not
	// categorized as identity, labels/annotations, etag or JSON bookkeeping)
	// is exposed by the KRM Spec or Status Go types: users can set or read it,
	// but no fuzz test checks that the mapper preserves it.
	FieldSetKRMExposed FieldSetViolationKind = "krm-exposed"
)

// FieldSetViolation describes one way in which a fuzzer's field declarations
// hide a proto field from fuzzing.
type FieldSetViolation struct {
	Kind FieldSetViolationKind
	// Path is the (normalized) proto field path the violation is about.
	Path string
	// Sets lists the declarations involved, e.g. ["SpecFields", "StatusFields"]
	// or ["Unimplemented_NotYetTriaged"].
	Sets []string
	// Ancestor is the shadowing declaration, for FieldSetShadowed.
	Ancestor string
	// KRMPaths lists where the KRM types expose Path, for FieldSetKRMExposed,
	// e.g. ["spec.clusterConfig.clusterAutoscalingConfig.autoscalingTargets.storageUtilizationGiBPerNode"].
	KRMPaths []string
}

// Key identifies the violation in known_fieldset_violations.txt.
func (v FieldSetViolation) Key() string {
	return string(v.Kind) + " " + v.Path
}

// Summary is a one-line, human readable description of the violation.
func (v FieldSetViolation) Summary() string {
	switch v.Kind {
	case FieldSetCollision:
		return fmt.Sprintf("%q is declared in %s. FuzzSpec clears StatusFields+UnimplementedFields and FuzzStatus clears SpecFields+UnimplementedFields, so %q (and everything under it) is cleared in both directions and never fuzzed", v.Path, strings.Join(v.Sets, " and "), v.Path)
	case FieldSetShadowed:
		return fmt.Sprintf("%q is declared in %s but nested under %q, declared in %s, so it is skipped together with its ancestor and never fuzzed", v.Path, v.Sets[0], v.Ancestor, v.Sets[1])
	case FieldSetKRMExposed:
		return fmt.Sprintf("%q is declared %s, but the KRM types expose it as %s: users can set/read it through the CRD while the fuzzer never checks that the mapper preserves it", v.Path, strings.Join(v.Sets, "/"), strings.Join(v.KRMPaths, " and "))
	}
	return v.Key()
}

// Fix is an actionable remediation for the violation.
func (v FieldSetViolation) Fix() string {
	switch v.Kind {
	case FieldSetCollision:
		for _, s := range v.Sets {
			if strings.HasPrefix(s, setUnimplementedFields) {
				return fmt.Sprintf("declare %q in exactly one set. FuzzStatus already ignores SpecFields (and FuzzSpec ignores StatusFields), so a mapped field must not also be declared unimplemented: UnimplementedFields is shared by both directions, so that declaration removes it from the direction that maps it too.", v.Path)
			}
		}
		return fmt.Sprintf("declare %q in exactly one set. For a message whose sub-fields are split between spec and status, declare the parent in one set and only the differing sub-fields in the other, e.g. f.SpecField(%q) plus f.StatusField(%q): the most specific declaration wins.", v.Path, v.Path, v.Path+".<output_only_field>")
	case FieldSetShadowed:
		return fmt.Sprintf("declare the other sub-fields of %q individually instead of the whole ancestor, so that %q is fuzzed.", v.Ancestor, v.Path)
	case FieldSetKRMExposed:
		return fmt.Sprintf("map the field in the mapper (FromProto and ToProto) and declare it with f.SpecField(%q) or f.StatusField(%q). If it really must not round-trip, use the specific category that explains why (e.g. f.Unimplemented_Identity) instead of an untriaged bucket.", v.Path, v.Path)
	}
	return ""
}

// FieldSetValidator is implemented by registered fuzzers that can validate
// their field declarations (see FieldSetViolation).
type FieldSetValidator interface {
	// FuzzerID identifies the fuzzer in known_fieldset_violations.txt.
	FuzzerID() string
	// ValidateFieldSets returns all field-set violations, sorted. It is
	// deterministic, and also returns the violations that are listed in
	// known_fieldset_violations.txt.
	ValidateFieldSets() []FieldSetViolation
	// ExplainFieldSetViolations renders violations as an actionable report,
	// including direct round-trip probes of the hidden fields where possible.
	ExplainFieldSetViolations(violations []FieldSetViolation) string
}

// strictFieldSetsEnv is the environment variable that makes FuzzSpec /
// FuzzStatus fail on every field-set violation, including the legacy ones
// grandfathered in known_fieldset_violations.txt.
const strictFieldSetsEnv = "FUZZ_STRICT"

// StrictFieldSets reports whether FUZZ_STRICT is set to a true value.
func StrictFieldSets() bool {
	strict, _ := strconv.ParseBool(os.Getenv(strictFieldSetsEnv))
	return strict
}

// --- Field paths ---

var bracketContents = regexp.MustCompile(`\[[^\]]*\]`)

// normalizeFieldPath canonicalizes a fuzzer field path, so that equivalent
// spellings compare equal: map keys / list indexes are dropped
// (".a[key].b" -> ".a[].b") and a trailing element marker is removed
// (".a[]" -> ".a"), because clearing every element of a field is the same as
// clearing the field.
func normalizeFieldPath(p string) string {
	return strings.TrimRight(bracketContents.ReplaceAllString(p, "[]"), "[]")
}

// normalizeFieldPaths returns the normalized form of every path in s.
func normalizeFieldPaths(s sets.Set[string]) sets.Set[string] {
	out := sets.New[string]()
	for p := range s {
		out.Insert(normalizeFieldPath(p))
	}
	return out
}

// parentFieldPath returns the normalized parent of a normalized path, or ""
// for a top-level field.
func parentFieldPath(p string) string {
	dot := strings.LastIndexByte(p, '.')
	if dot <= 0 {
		return ""
	}
	return strings.TrimRight(p[:dot], "[]")
}

// strictAncestors returns the strict ancestors of a normalized path, nearest
// first.
func strictAncestors(p string) []string {
	var out []string
	for a := parentFieldPath(p); a != ""; a = parentFieldPath(a) {
		out = append(out, a)
	}
	return out
}

// protoPathSegments splits a field path into proto field names, dropping list
// / map markers: ".a[].b" -> ["a", "b"].
func protoPathSegments(p string) []string {
	p = normalizeFieldPath(p)
	var out []string
	for _, seg := range strings.Split(strings.TrimPrefix(p, "."), ".") {
		if seg = strings.TrimSuffix(seg, "[]"); seg != "" {
			out = append(out, seg)
		}
	}
	return out
}

// --- Declarations and validation ---

const (
	setSpecFields          = "SpecFields"
	setStatusFields        = "StatusFields"
	setUnimplementedFields = "UnimplementedFields"
)

// Reasons recorded by the KRMTypedFuzzer helper methods for unimplemented
// fields. Paths inserted directly into UnimplementedFields have no reason.
const (
	reasonNotYetTriaged     = "Unimplemented_NotYetTriaged"
	reasonInternal          = "Unimplemented_Internal"
	reasonIdentity          = "Unimplemented_Identity"
	reasonLabelsAnnotations = "Unimplemented_LabelsAnnotations"
	reasonEtag              = "Unimplemented_Etag"
	reasonJSONBookkeeping   = "Ignore_JSONBookkeeping"
	reasonIdentityField     = "IdentityField"
	reasonUncategorized     = "UnimplementedFields.Insert"
)

// deliberateUnimplementedReasons are the categories that explain why a field
// legitimately is not round-tripped by the mapper even if the KRM types have a
// similarly named field (it lives in metadata, in the resource URL, ...).
var deliberateUnimplementedReasons = sets.New(
	reasonIdentity, reasonLabelsAnnotations, reasonEtag, reasonJSONBookkeeping, reasonIdentityField,
)

// fieldDeclarations is the normalized view of a fuzzer's field sets.
type fieldDeclarations struct {
	spec, status, unimplemented sets.Set[string]
	// reasons maps a normalized unimplemented path to the helper methods that
	// declared it.
	reasons map[string]sets.Set[string]
}

func newFieldDeclarations(spec, status, unimplemented sets.Set[string], reasons map[string]sets.Set[string]) fieldDeclarations {
	d := fieldDeclarations{
		spec:          normalizeFieldPaths(spec),
		status:        normalizeFieldPaths(status),
		unimplemented: normalizeFieldPaths(unimplemented),
		reasons:       map[string]sets.Set[string]{},
	}
	for p, rs := range reasons {
		d.reasons[normalizeFieldPath(p)] = d.reasons[normalizeFieldPath(p)].Union(rs)
	}
	return d
}

// setsContaining returns the names of the sets that declare the normalized
// path p.
func (d fieldDeclarations) setsContaining(p string) []string {
	var out []string
	if d.spec.Has(p) {
		out = append(out, setSpecFields)
	}
	if d.status.Has(p) {
		out = append(out, setStatusFields)
	}
	if d.unimplemented.Has(p) {
		out = append(out, setUnimplementedFields)
	}
	return out
}

// unimplementedReasons returns the reasons recorded for an unimplemented
// path, sorted, defaulting to reasonUncategorized.
func (d fieldDeclarations) unimplementedReasons(p string) []string {
	if rs := d.reasons[p]; rs.Len() > 0 {
		return sets.List(rs)
	}
	return []string{reasonUncategorized}
}

// collisions returns a FieldSetCollision for every path declared in more than
// one set.
func (d fieldDeclarations) collisions() []FieldSetViolation {
	var out []FieldSetViolation
	for _, p := range sets.List(d.spec.Union(d.status).Union(d.unimplemented)) {
		in := d.setsContaining(p)
		if len(in) <= 1 {
			continue
		}
		for i, s := range in {
			if s == setUnimplementedFields {
				in[i] = fmt.Sprintf("%s (%s)", s, strings.Join(d.unimplementedReasons(p), ", "))
			}
		}
		out = append(out, FieldSetViolation{Kind: FieldSetCollision, Path: p, Sets: in})
	}
	return out
}

// shadowed returns a FieldSetShadowed for every target path whose nearest
// declared ancestor is declared in a set that the target's fuzz direction
// ignores.
func (d fieldDeclarations) shadowed() []FieldSetViolation {
	var out []FieldSetViolation
	check := func(targetSet string, targets sets.Set[string]) {
		for _, p := range sets.List(targets) {
			if len(d.setsContaining(p)) > 1 {
				continue // reported as a collision
			}
			for _, a := range strictAncestors(p) {
				in := d.setsContaining(a)
				if len(in) == 0 {
					continue
				}
				if !(len(in) == 1 && in[0] == targetSet) {
					out = append(out, FieldSetViolation{Kind: FieldSetShadowed, Path: p, Ancestor: a, Sets: []string{targetSet, strings.Join(in, "+")}})
				}
				break
			}
		}
	}
	check(setSpecFields, d.spec)
	check(setStatusFields, d.status)
	return out
}

// krmRoot is a KRM Go type that proto fields are mapped onto, and its path in
// the KRM object, e.g. "status.observedState".
type krmRoot struct {
	typ    reflect.Type
	prefix string
}

// krmExposure locates proto field paths on the KRM Spec/Status Go types.
type krmExposure struct {
	proto        protoreflect.MessageDescriptor
	spec, status []krmRoot
}

func newKRMExposure(md protoreflect.MessageDescriptor, specType, statusType reflect.Type) krmExposure {
	e := krmExposure{proto: md, spec: []krmRoot{{specType, "spec"}}}
	switch {
	case statusType == reflect.TypeFor[NoStatus]():
	case strings.HasSuffix(statusType.Name(), "ObservedState"):
		e.status = []krmRoot{{statusType, "status.observedState"}}
	default:
		// The mapper handles the whole Status, which may nest the ObservedState.
		e.status = []krmRoot{{statusType, "status"}}
		if f, ok := statusType.FieldByName("ObservedState"); ok {
			e.status = append(e.status, krmRoot{krmElemType(f.Type), "status.observedState"})
		}
	}
	return e
}

// locate returns the KRM paths that expose the proto field path p.
func (e krmExposure) locate(p string) []string {
	var out []string
	for _, root := range slices.Concat(e.spec, e.status) {
		if krmPath, _, ok := resolveKRMField(root.typ, e.proto, p); ok {
			out = append(out, root.prefix+"."+krmPath)
		}
	}
	return out
}

// krmExposed returns a FieldSetKRMExposed for every unimplemented path that
// is not deliberately categorized but is exposed by the KRM types.
func (d fieldDeclarations) krmExposed(e krmExposure) []FieldSetViolation {
	var out []FieldSetViolation
	for _, p := range sets.List(d.unimplemented) {
		if len(d.setsContaining(p)) > 1 {
			continue // reported as a collision
		}
		reasons := d.unimplementedReasons(p)
		if sets.New(reasons...).HasAny(sets.List(deliberateUnimplementedReasons)...) {
			continue
		}
		if krmPaths := e.locate(p); len(krmPaths) > 0 {
			out = append(out, FieldSetViolation{Kind: FieldSetKRMExposed, Path: p, Sets: reasons, KRMPaths: krmPaths})
		}
	}
	return out
}

func sortViolations(vs []FieldSetViolation) []FieldSetViolation {
	sort.SliceStable(vs, func(i, j int) bool {
		if vs[i].Kind != vs[j].Kind {
			return vs[i].Kind < vs[j].Kind
		}
		return vs[i].Path < vs[j].Path
	})
	return vs
}

// --- Fuzzer identity ---

const kccModulePath = "github.com/GoogleCloudPlatform/k8s-config-connector/"

var apiVersionSegment = regexp.MustCompile(`/v[0-9]+((alpha|beta)[0-9]+)?\.`)

// krmTypeID renders a KRM Go type without its API version, e.g.
// "batch.BatchJobSpec", so that promoting a resource (v1alpha1 -> v1beta1)
// does not orphan its entries in known_fieldset_violations.txt.
func krmTypeID(t reflect.Type) string {
	return apiVersionSegment.ReplaceAllString(goTypeID(t), ".")
}

// goTypeID renders a Go type relative to the KCC apis/ tree, e.g.
// "batch/v1alpha1.BatchJobSpec".
func goTypeID(t reflect.Type) string {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	pkg := t.PkgPath()
	if rel, ok := strings.CutPrefix(pkg, kccModulePath+"apis/"); ok {
		pkg = rel
	} else {
		pkg = strings.TrimPrefix(pkg, kccModulePath)
	}
	if pkg == "" {
		return t.Name()
	}
	return pkg + "." + t.Name()
}

// --- Reporting ---

// explainViolations renders violations with their remediation, and with the
// probe evidence returned by probe (which may be nil).
func explainViolations(fuzzerID string, violations []FieldSetViolation, known sets.Set[string], probe func(FieldSetViolation) []string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "fuzzer %s hides proto fields from fuzzing (%d field-set violation(s)):\n", fuzzerID, len(violations))
	for _, v := range violations {
		status := "NEW"
		if known.Has(v.Key()) {
			status = "grandfathered in known_fieldset_violations.txt"
		}
		fmt.Fprintf(&b, "\n  [%s] %s (%s)\n", v.Kind, v.Path, status)
		fmt.Fprintf(&b, "    Problem: %s.\n", v.Summary())
		if probe != nil {
			for _, line := range probe(v) {
				fmt.Fprintf(&b, "    %s\n", line)
			}
		}
		fmt.Fprintf(&b, "    Fix: %s\n", v.Fix())
	}
	fmt.Fprintf(&b, "\nSee pkg/fuzztesting/fieldsets.go. Known legacy violations are grandfathered in pkg/fuzztesting/known_fieldset_violations.txt; set %s=true to fail on those too.\n", strictFieldSetsEnv)
	return b.String()
}
