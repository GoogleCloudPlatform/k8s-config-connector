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
	"sort"
	"strings"

	"google.golang.org/protobuf/reflect/protoreflect"
	"k8s.io/apimachinery/pkg/util/sets"
)

// This file contains the logic that decides which proto fields a KRM fuzzer
// actually fuzzes, and the validation that rejects field declarations which
// would silently hide fields from fuzzing.
//
// A KRM fuzzer declares every proto field path in one of three sets:
//
//   - SpecFields: round-trips through SpecFromProto / SpecToProto.
//   - StatusFields: round-trips through StatusFromProto / StatusToProto.
//   - UnimplementedFields: not round-tripped by either mapper.
//
// FuzzSpec fuzzes the SpecFields and clears StatusFields + UnimplementedFields;
// FuzzStatus does the opposite. Declarations are resolved "most specific
// wins": f.SpecField(".config") plus f.StatusField(".config.state") means
// ".config.state" is a status field and the rest of ".config" is spec, so a
// message whose sub-fields are split between spec and status is fuzzed
// correctly in both directions.
//
// Field declarations that hide fields from fuzzing are reported as
// FieldSetViolations:
//
//   - FieldSetCollision: the same path is declared in more than one set. Both
//     FuzzSpec and FuzzStatus clear it, so it is never fuzzed at all.
//   - FieldSetShadowed: a target path is nested under a path declared in
//     another set, and is still cleared together with it, so it is never
//     fuzzed. This only happens in two cases: KRMTypedFuzzer_NoProto, whose
//     reflection-based filler skips the whole ancestor; and KRMTypedFuzzer
//     targets that were never fuzzed before declarations were resolved "most
//     specific wins" and are listed in known_fieldset_violations.txt.
//   - FieldSetKRMExposed: a path declared Unimplemented_NotYetTriaged,
//     Unimplemented_Internal or inserted directly into UnimplementedFields is
//     exposed by the KRM Spec/Status Go types (i.e. users can set or read it
//     through the CRD), but the fuzzer never checks that the mapper preserves it.

// FieldSetViolationKind classifies a FieldSetViolation.
type FieldSetViolationKind string

const (
	// FieldSetCollision means a path is declared in more than one of
	// SpecFields, StatusFields and UnimplementedFields.
	FieldSetCollision FieldSetViolationKind = "collision"
	// FieldSetShadowed means a target path is nested under a path declared in
	// another set, and is cleared together with it (see above for when).
	FieldSetShadowed FieldSetViolationKind = "shadowed"
	// FieldSetKRMExposed means a path declared as unimplemented (and not
	// categorized as identity, labels/annotations, etag or JSON bookkeeping)
	// is exposed by the KRM Spec or Status Go types.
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
		return fmt.Sprintf("%q is declared in %s but nested under %q, declared in %s, so it is cleared together with its ancestor and never fuzzed", v.Path, v.Sets[0], v.Ancestor, v.Sets[1])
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
		return fmt.Sprintf("make the mapper round-trip %q and remove its entry from %s (KRMTypedFuzzer then fuzzes it: the most specific declaration wins); for no-proto fuzzers, declare the other sub-fields of %q individually instead of the whole ancestor.", v.Path, KnownFieldSetViolationsFile, v.Ancestor)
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

// StrictFieldSetsEnv is the environment variable that makes FuzzSpec /
// FuzzStatus fail on every field-set violation, including the legacy ones
// grandfathered in known_fieldset_violations.txt.
const StrictFieldSetsEnv = "FUZZ_STRICT"

// StrictFieldSets reports whether FUZZ_STRICT is set to a true value.
func StrictFieldSets() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(StrictFieldSetsEnv))) {
	case "1", "t", "true", "y", "yes":
		return true
	}
	return false
}

// --- Field paths ---

// normalizeFieldPath canonicalizes a fuzzer field path, so that equivalent
// spellings compare equal: map keys / list indexes are dropped
// (".a[key].b" -> ".a[].b") and a trailing element marker is removed
// (".a[]" -> ".a"), because clearing every element of a field is the same as
// clearing the field.
func normalizeFieldPath(p string) string {
	if strings.Contains(p, "[") {
		var sb strings.Builder
		inBracket := false
		for _, r := range p {
			switch {
			case r == '[':
				inBracket = true
				sb.WriteRune(r)
			case r == ']':
				inBracket = false
				sb.WriteRune(r)
			case !inBracket:
				sb.WriteRune(r)
			}
		}
		p = sb.String()
	}
	for strings.HasSuffix(p, "[]") {
		p = strings.TrimSuffix(p, "[]")
	}
	return p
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
	return normalizeFieldPath(p[:dot])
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

// --- Clearing ---

// fieldClearer clears the fields that one fuzz direction must not fuzz.
//
// A populated field is cleared if its most specific declaration (the longest
// declared path that is the field or one of its ancestors) is an ignored path,
// unless a target path is nested below it. In that case the field is kept and
// only its non-target contents are cleared; containers that end up empty are
// pruned, exactly as if the ancestor had been cleared. A path that is both a
// target and ignored (a FieldSetCollision) is ignored, which matches the
// historical behavior.
type fieldClearer struct {
	targets         sets.Set[string]
	ignored         sets.Set[string]
	targetAncestors sets.Set[string]
}

func newFieldClearer(targets, ignored sets.Set[string]) *fieldClearer {
	c := &fieldClearer{
		ignored:         normalizeFieldPaths(ignored),
		targets:         sets.New[string](),
		targetAncestors: sets.New[string](),
	}
	for t := range normalizeFieldPaths(targets) {
		if c.ignored.Has(t) {
			continue
		}
		c.targets.Insert(t)
		c.targetAncestors.Insert(strictAncestors(t)...)
	}
	return c
}

type clearAction int

const (
	keepField clearAction = iota
	clearField
	pruneField
)

func (c *fieldClearer) action(path string) clearAction {
	for p := path; p != ""; p = parentFieldPath(p) {
		if c.ignored.Has(p) {
			if c.targetAncestors.Has(path) {
				return pruneField
			}
			return clearField
		}
		if c.targets.Has(p) {
			return keepField
		}
	}
	return keepField
}

// Clear clears the fields of msg that must not be fuzzed.
func (c *fieldClearer) Clear(msg protoreflect.Message) {
	c.clearMessage("", msg)
}

func (c *fieldClearer) clearMessage(prefix string, msg protoreflect.Message) {
	msg.Range(func(fd protoreflect.FieldDescriptor, v protoreflect.Value) bool {
		path := prefix + "." + string(fd.Name())
		switch c.action(path) {
		case clearField:
			msg.Clear(fd)
		case pruneField:
			if !c.clearChildren(path, msg, fd, v, true) {
				msg.Clear(fd)
			}
		default:
			c.clearChildren(path, msg, fd, v, false)
		}
		return true
	})
}

// clearChildren applies the clearer below a field. With prune set, it drops
// list elements / map values / the message itself when they end up empty,
// and returns false if nothing is left of the field.
func (c *fieldClearer) clearChildren(path string, msg protoreflect.Message, fd protoreflect.FieldDescriptor, v protoreflect.Value, prune bool) bool {
	switch {
	case fd.IsList():
		if fd.Kind() != protoreflect.MessageKind && fd.Kind() != protoreflect.GroupKind {
			return !prune
		}
		list := v.List()
		var kept []protoreflect.Value
		for i := 0; i < list.Len(); i++ {
			el := list.Get(i)
			c.clearMessage(path+"[]", el.Message())
			if !prune || !hasNoSetFields(el.Message()) {
				kept = append(kept, el)
			}
		}
		if !prune || len(kept) == list.Len() {
			return list.Len() > 0
		}
		if len(kept) == 0 {
			return false
		}
		newList := msg.NewField(fd).List()
		for _, el := range kept {
			newList.Append(el)
		}
		msg.Set(fd, protoreflect.ValueOfList(newList))
		return true
	case fd.IsMap():
		if fd.MapValue().Kind() != protoreflect.MessageKind && fd.MapValue().Kind() != protoreflect.GroupKind {
			return !prune
		}
		m := v.Map()
		var empty []protoreflect.MapKey
		m.Range(func(k protoreflect.MapKey, val protoreflect.Value) bool {
			c.clearMessage(path+"[]", val.Message())
			if prune && hasNoSetFields(val.Message()) {
				empty = append(empty, k)
			}
			return true
		})
		for _, k := range empty {
			m.Clear(k)
		}
		return m.Len() > 0
	case fd.Kind() == protoreflect.MessageKind || fd.Kind() == protoreflect.GroupKind:
		c.clearMessage(path, v.Message())
		return !prune || !hasNoSetFields(v.Message())
	default:
		// Scalars have no children: nothing below them can be a target.
		return !prune
	}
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
// ignores. KRMTypedFuzzer resolves these "most specific wins"; only fuzzers
// that cannot (KRMTypedFuzzer_NoProto) report them.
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

// krmExposure locates proto field paths on the KRM Spec/Status Go types.
type krmExposure struct {
	proto                    protoreflect.MessageDescriptor
	specType, statusType     reflect.Type
	specPrefix, statusPrefix string
}

func newKRMExposure(md protoreflect.MessageDescriptor, specType, statusType reflect.Type) krmExposure {
	e := krmExposure{proto: md, specType: specType, specPrefix: "spec"}
	if statusType != nil && statusType != reflect.TypeOf(NoStatus{}) {
		e.statusType = statusType
		e.statusPrefix = "status"
		if strings.HasSuffix(statusType.Name(), "ObservedState") {
			e.statusPrefix = "status.observedState"
		}
	}
	return e
}

// locate returns the KRM paths that expose the proto field path p.
func (e krmExposure) locate(p string) []string {
	var out []string
	if e.specType != nil {
		if krmPath, _, ok := resolveKRMField(e.specType, e.proto, p); ok {
			out = append(out, e.specPrefix+"."+krmPath)
		}
	}
	if e.statusType != nil {
		if krmPath, _, ok := resolveKRMField(e.statusType, e.proto, p); ok {
			out = append(out, e.statusPrefix+"."+krmPath)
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
	fmt.Fprintf(&b, "\nSee pkg/fuzztesting/fieldsets.go. Known legacy violations are grandfathered in pkg/fuzztesting/known_fieldset_violations.txt; set %s=true to fail on those too.\n", StrictFieldSetsEnv)
	return b.String()
}
