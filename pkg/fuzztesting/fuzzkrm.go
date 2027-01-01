// Copyright 2024 Google LLC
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
	"math/rand"
	"os"
	"reflect"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/test/fuzz"
	"github.com/google/go-cmp/cmp"
	"google.golang.org/protobuf/encoding/prototext"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/testing/protocmp"
	"k8s.io/apimachinery/pkg/util/sets"
)

type FuzzFn func(t *testing.T, seed int64)

// registeredFuzzFn is a fuzz function plus the direct controller service
// (pkg/controller/direct/<service>) that registered it.
type registeredFuzzFn struct {
	fn      FuzzFn
	service string
}

var (
	fuzzers                  []registeredFuzzFn
	registeredFuzzers        []any
	registeredNoProtoFuzzers []any
)

func RegisterKRMFuzzer(fuzzer KRMFuzzer) {
	RegisterFuzzer(fuzzer.FuzzSpec)
	RegisterFuzzer(fuzzer.FuzzStatus)
	registeredFuzzers = append(registeredFuzzers, fuzzer)
}

func RegisterKRMSpecFuzzer(fuzzer KRMFuzzer) {
	RegisterFuzzer(fuzzer.FuzzSpec)
	registeredFuzzers = append(registeredFuzzers, fuzzer)
}

func RegisterFuzzer(fuzzer FuzzFn) {
	fuzzers = append(fuzzers, registeredFuzzFn{fn: fuzzer, service: callerService()})
}

var directServiceRegex = regexp.MustCompile(`/pkg/controller/direct/([a-z0-9]+)[./]`)

// callerService returns the pkg/controller/direct/<service> package that is
// registering a fuzzer, or "" if the registration comes from elsewhere.
func callerService() string {
	pcs := make([]uintptr, 16)
	n := runtime.Callers(3, pcs)
	frames := runtime.CallersFrames(pcs[:n])
	for {
		frame, more := frames.Next()
		if m := directServiceRegex.FindStringSubmatch(frame.Function); m != nil {
			return m[1]
		}
		if !more {
			return ""
		}
	}
}

// fuzzersForServices filters fuzzers to the comma-separated services in
// FUZZ_SERVICES (all fuzzers when unset).
func fuzzersForServices() []FuzzFn {
	wanted := map[string]bool{}
	for _, s := range strings.Split(os.Getenv("FUZZ_SERVICES"), ",") {
		if s = strings.TrimSpace(s); s != "" {
			wanted[s] = true
		}
	}
	var out []FuzzFn
	for _, f := range fuzzers {
		if len(wanted) == 0 || wanted[f.service] {
			out = append(out, f.fn)
		}
	}
	return out
}

// FuzzerCountsByService returns the number of registered fuzz functions per
// direct controller service ("" for fuzzers registered outside
// pkg/controller/direct/<service>).
func FuzzerCountsByService() map[string]int {
	counts := map[string]int{}
	for _, f := range fuzzers {
		counts[f.service]++
	}
	return counts
}

func ChooseFuzzer(n int64) FuzzFn {
	all := fuzzersForServices()
	if len(all) == 0 {
		return func(t *testing.T, seed int64) {
			t.Skipf("no fuzzers registered for FUZZ_SERVICES=%q", os.Getenv("FUZZ_SERVICES"))
		}
	}
	totalShards := os.Getenv("FUZZ_TOTAL_SHARDS")
	shardIdxStr := os.Getenv("FUZZ_SHARD_INDEX")
	if totalShards != "" && shardIdxStr != "" {
		total, _ := strconv.Atoi(totalShards)
		shardIdx, _ := strconv.Atoi(shardIdxStr)
		if total > 1 && shardIdx >= 0 {
			var sharded []FuzzFn
			for i, f := range all {
				if i%total == shardIdx {
					sharded = append(sharded, f)
				}
			}
			if len(sharded) > 0 {
				all = sharded
			}
		}
	}
	return all[n%int64(len(all))]
}

func GetRegisteredFuzzers() []any {
	var all []any
	all = append(all, registeredFuzzers...)
	all = append(all, registeredNoProtoFuzzers...)
	return all
}

type KRMTypedFuzzer[ProtoT proto.Message, SpecType any, StatusType any] struct {
	ProtoType ProtoT

	SpecFromProto func(ctx *direct.MapContext, in ProtoT) *SpecType
	SpecToProto   func(ctx *direct.MapContext, in *SpecType) ProtoT

	StatusFromProto func(ctx *direct.MapContext, in ProtoT) *StatusType
	StatusToProto   func(ctx *direct.MapContext, in *StatusType) ProtoT

	UnimplementedFields sets.Set[string]
	SpecFields          sets.Set[string]
	StatusFields        sets.Set[string]

	FilterSpec   func(in ProtoT)
	FilterStatus func(in ProtoT)

	// unimplementedReasons records which helper method declared each
	// unimplemented path; paths inserted directly into UnimplementedFields
	// have no entry.
	unimplementedReasons map[string]sets.Set[string]
}

// markUnimplemented declares fieldPath unimplemented for the given reason.
func (f *KRMTypedFuzzer[ProtoT, SpecType, StatusType]) markUnimplemented(fieldPath, reason string) {
	if f.UnimplementedFields == nil {
		f.UnimplementedFields = sets.New[string]()
	}
	f.UnimplementedFields.Insert(fieldPath)
	if f.unimplementedReasons == nil {
		f.unimplementedReasons = map[string]sets.Set[string]{}
	}
	if f.unimplementedReasons[fieldPath] == nil {
		f.unimplementedReasons[fieldPath] = sets.New[string]()
	}
	f.unimplementedReasons[fieldPath].Insert(reason)
}

// SpecField marks the specified fieldPath as round-tripping to/from the Spec
func (f *KRMTypedFuzzer[ProtoT, SpecType, StatusType]) SpecField(fieldPath string) {
	f.SpecFields.Insert(fieldPath)
}

// StatusField marks the specified fieldPath as round-tripping to/from the Status
func (f *KRMTypedFuzzer[ProtoT, SpecType, StatusType]) StatusField(fieldPath string) {
	f.StatusFields.Insert(fieldPath)
}

// Unimplemented_Internal marks the specified fieldPath as not round-tripped,
// and should be used for fields that are considered internal implementation details of the service
func (f *KRMTypedFuzzer[ProtoT, SpecType, StatusType]) Unimplemented_Internal(fieldPath string) {
	f.markUnimplemented(fieldPath, reasonInternal)
}

// Unimplemented_Identity marks the specified fieldPath as not round-tripped,
// and should be used for fields that are considered identity (URL) rather than being part of the object itself.
func (f *KRMTypedFuzzer[ProtoT, SpecType, StatusType]) Unimplemented_Identity(fieldPath string) {
	f.markUnimplemented(fieldPath, reasonIdentity)
}

// Unimplemented_LabelsAnnotations marks the specified fieldPath as not round-tripped,
// and should be used for fields that are either labels or annotations
func (f *KRMTypedFuzzer[ProtoT, SpecType, StatusType]) Unimplemented_LabelsAnnotations(fieldPath string) {
	f.markUnimplemented(fieldPath, reasonLabelsAnnotations)
}

// Unimplemented_Etag marks the 'etag' field as not round-tripped.
func (f *KRMTypedFuzzer[ProtoT, SpecType, StatusType]) Unimplemented_Etag() {
	f.markUnimplemented(".etag", reasonEtag)
}

// Ignore_JSONBookkeeping marks the specified fieldPath as fields we expect to be missing, such as ServerResponse or ForceSendFields.
func (f *KRMTypedFuzzer[ProtoT, SpecType, StatusType]) Ignore_JSONBookkeeping(fieldPath string) {
	f.markUnimplemented(fieldPath, reasonJSONBookkeeping)
}

// Unimplemented_NotYetTriaged marks the specified fieldPath as not round-tripped,
// and should be used for fields that are added by the service and where we haven't decided whether or not to implement them.
// This should be the "starting point" for new fields added by services.
//
// It must not be used for fields that the KRM Spec/Status types expose: such a
// field can be set by users, so the mapper must round-trip it (see
// FieldSetKRMExposed).
func (f *KRMTypedFuzzer[ProtoT, SpecType, StatusType]) Unimplemented_NotYetTriaged(fieldPath string) {
	f.markUnimplemented(fieldPath, reasonNotYetTriaged)
}

// IdentityField marks a field as not supported in the mapper, because it is part of the identity (URL) rather than being part of the object itself.
func (f *KRMTypedFuzzer[ProtoT, SpecType, StatusType]) IdentityField(fieldPath string) {
	f.markUnimplemented(fieldPath, reasonIdentityField)
}

type KRMFuzzer interface {
	FuzzSpec(t *testing.T, seed int64)
	FuzzStatus(t *testing.T, seed int64)
}

func NewKRMTypedFuzzer[ProtoT proto.Message, SpecType any, StatusType any](
	protoType ProtoT,
	specFromProto func(ctx *direct.MapContext, in ProtoT) *SpecType, specToProto func(ctx *direct.MapContext, in *SpecType) ProtoT,
	statusFromProto func(ctx *direct.MapContext, in ProtoT) *StatusType, statusToProto func(ctx *direct.MapContext, in *StatusType) ProtoT,
) *KRMTypedFuzzer[ProtoT, SpecType, StatusType] {
	return &KRMTypedFuzzer[ProtoT, SpecType, StatusType]{
		ProtoType:           protoType,
		SpecFromProto:       specFromProto,
		SpecToProto:         specToProto,
		StatusFromProto:     statusFromProto,
		StatusToProto:       statusToProto,
		UnimplementedFields: sets.New[string](),
		SpecFields:          sets.New[string](),
		StatusFields:        sets.New[string](),
	}
}

func (f *KRMTypedFuzzer[ProtoT, SpecType, StatusType]) FuzzSpec(t *testing.T, seed int64) {
	requireValidFieldSets(t, f)
	f.specFuzzTest().Fuzz(t, seed)
}

func (f *KRMTypedFuzzer[ProtoT, SpecType, StatusType]) FuzzStatus(t *testing.T, seed int64) {
	if f.StatusFromProto == nil || f.StatusToProto == nil {
		t.Skip("Status FromProto or ToProto is nil, skipping status fuzz test")
		return
	}
	requireValidFieldSets(t, f)
	f.statusFuzzTest().Fuzz(t, seed)
}

// specFuzzTest clears the StatusFields and UnimplementedFields, and fuzzes
// everything else (SpecFields, and fields that are not declared at all).
func (f *KRMTypedFuzzer[ProtoT, SpecType, StatusType]) specFuzzTest() *FuzzTest[ProtoT, SpecType] {
	fuzzer := NewFuzzTest(f.ProtoType, f.SpecFromProto, f.SpecToProto)
	fuzzer.TargetFields = normalizeFieldPaths(f.SpecFields).Difference(f.legacyErasedTargets())
	fuzzer.IgnoreFields = f.StatusFields
	fuzzer.UnimplementedFields = f.UnimplementedFields
	fuzzer.Filter = f.FilterSpec
	return fuzzer
}

// statusFuzzTest clears the SpecFields and UnimplementedFields, and fuzzes
// everything else (StatusFields, and fields that are not declared at all).
func (f *KRMTypedFuzzer[ProtoT, SpecType, StatusType]) statusFuzzTest() *FuzzTest[ProtoT, StatusType] {
	fuzzer := NewFuzzTest(f.ProtoType, f.StatusFromProto, f.StatusToProto)
	fuzzer.TargetFields = normalizeFieldPaths(f.StatusFields).Difference(f.legacyErasedTargets())
	fuzzer.IgnoreFields = f.SpecFields
	fuzzer.UnimplementedFields = f.UnimplementedFields
	fuzzer.Filter = f.FilterStatus
	return fuzzer
}

// legacyErasedTargets returns the target paths that are grandfathered as
// FieldSetShadowed: they are still cleared together with the ancestor declared
// in another set (the behavior before declarations were resolved "most
// specific wins"). It is empty in strict mode.
func (f *KRMTypedFuzzer[ProtoT, SpecType, StatusType]) legacyErasedTargets() sets.Set[string] {
	out := sets.New[string]()
	if StrictFieldSets() {
		return out
	}
	for _, v := range cachedFieldSetViolations(f) {
		if v.Kind == FieldSetShadowed {
			out.Insert(v.Path)
		}
	}
	return out
}

// grandfatheredShadowed returns the shadowed targets that are listed in
// known_fieldset_violations.txt.
func (f *KRMTypedFuzzer[ProtoT, SpecType, StatusType]) grandfatheredShadowed() []FieldSetViolation {
	known := knownViolationsFor(f.FuzzerID())
	var out []FieldSetViolation
	for _, v := range f.declarations().shadowed() {
		if known.Has(v.Key()) {
			out = append(out, v)
		}
	}
	return out
}

// shadowedCheckSeeds is how many fixed seeds decide that a grandfathered
// shadowed target can be fuzzed normally.
const shadowedCheckSeeds = 200

// shadowedTargetRoundTrips reports whether the fuzz direction that targets
// v.Path passes when it stops clearing that target. It uses fixed seeds, so
// the result is deterministic.
func (f *KRMTypedFuzzer[ProtoT, SpecType, StatusType]) shadowedTargetRoundTrips(t *testing.T, v FieldSetViolation) bool {
	if v.Sets[0] == setStatusFields {
		ft := f.statusFuzzTest()
		ft.TargetFields = ft.TargetFields.Union(sets.New(v.Path))
		return ft.roundTripsSeeds(t, shadowedCheckSeeds)
	}
	ft := f.specFuzzTest()
	ft.TargetFields = ft.TargetFields.Union(sets.New(v.Path))
	return ft.roundTripsSeeds(t, shadowedCheckSeeds)
}

// FuzzerID identifies the fuzzer in known_fieldset_violations.txt, e.g.
// "batch.BatchJobSpec:google.cloud.batch.v1.Job".
func (f *KRMTypedFuzzer[ProtoT, SpecType, StatusType]) FuzzerID() string {
	return krmTypeID(reflect.TypeFor[SpecType]()) + ":" + string(f.ProtoType.ProtoReflect().Descriptor().FullName())
}

func (f *KRMTypedFuzzer[ProtoT, SpecType, StatusType]) declarations() fieldDeclarations {
	return newFieldDeclarations(f.SpecFields, f.StatusFields, f.UnimplementedFields, f.unimplementedReasons)
}

func (f *KRMTypedFuzzer[ProtoT, SpecType, StatusType]) krmExposure() krmExposure {
	return newKRMExposure(f.ProtoType.ProtoReflect().Descriptor(), reflect.TypeFor[SpecType](), reflect.TypeFor[StatusType]())
}

// ValidateFieldSets returns the field-set violations of the fuzzer.
//
// Nested declarations in different sets (e.g. f.SpecField(".config") plus
// f.StatusField(".config.state")) are valid: FuzzSpec / FuzzStatus resolve
// them "most specific wins" and fuzz the nested target. The only exception are
// the targets grandfathered as FieldSetShadowed, which are still cleared with
// their ancestor (outside strict mode) until their mapper round-trips them;
// they are reported as violations too.
func (f *KRMTypedFuzzer[ProtoT, SpecType, StatusType]) ValidateFieldSets() []FieldSetViolation {
	d := f.declarations()
	violations := d.collisions()
	violations = append(violations, d.krmExposed(f.krmExposure())...)
	violations = append(violations, f.grandfatheredShadowed()...)
	return sortViolations(violations)
}

// ExplainFieldSetViolations renders violations, probing the hidden fields
// through the fuzzer's mappers.
func (f *KRMTypedFuzzer[ProtoT, SpecType, StatusType]) ExplainFieldSetViolations(violations []FieldSetViolation) string {
	return explainViolations(f.FuzzerID(), violations, knownViolationsFor(f.FuzzerID()), f.probeViolation)
}

func (f *KRMTypedFuzzer[ProtoT, SpecType, StatusType]) probeViolation(v FieldSetViolation) []string {
	e := f.krmExposure()
	sides := []probeSide{{
		name:    "spec",
		mappers: funcName(f.SpecFromProto) + "/" + funcName(f.SpecToProto),
		krmType: e.specType,
		prefix:  e.specPrefix,
		runProbe: func(leaf probeLeaf) probeResult {
			return runProbe(f.ProtoType, f.SpecFromProto, f.SpecToProto, f.FilterSpec, leaf)
		},
	}}
	if f.StatusFromProto != nil && f.StatusToProto != nil {
		sides = append(sides, probeSide{
			name:    "status",
			mappers: funcName(f.StatusFromProto) + "/" + funcName(f.StatusToProto),
			krmType: e.statusType,
			prefix:  e.statusPrefix,
			runProbe: func(leaf probeLeaf) probeResult {
				return runProbe(f.ProtoType, f.StatusFromProto, f.StatusToProto, f.FilterStatus, leaf)
			},
		})
	}
	if v.Kind == FieldSetShadowed {
		// Only the direction that targets the path is relevant.
		want := "spec"
		if v.Sets[0] == setStatusFields {
			want = "status"
		}
		var kept []probeSide
		for _, s := range sides {
			if s.name == want {
				kept = append(kept, s)
			}
		}
		sides = kept
	}
	// Sub-paths declared unimplemented are reported (or accepted) on their own.
	d := f.declarations()
	skip := func(path string) bool { return path != v.Path && d.unimplemented.Has(path) }
	staleHint := ""
	if v.Kind == FieldSetKRMExposed {
		staleHint = "the mapper already handles it, so only the declaration is wrong"
	}
	return describeProbes(f.ProtoType.ProtoReflect().Descriptor(), v.Path, sides, skip, staleHint)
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
// for the fuzzer that are no longer needed, sorted: the violation does not
// occur, or the mapper now round-trips the shadowed target.
func StaleKnownViolations(t *testing.T, v FieldSetValidator) []string {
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
			if violation.Kind == FieldSetShadowed {
				if f, ok := v.(interface {
					shadowedTargetRoundTrips(*testing.T, FieldSetViolation) bool
				}); ok && f.shadowedTargetRoundTrips(t, violation) {
					continue
				}
			}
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
	if stale := StaleKnownViolations(t, v); len(stale) > 0 {
		t.Fatal(StaleKnownViolationsMessage(stale))
	}
	if report := FieldSetFailure(v, StrictFieldSets()); report != "" {
		t.Fatal(report)
	}
}

type NoStatus struct{}

// NewKRMTypedSpecFuzzer is a convenience function for creating a fuzzer that only
// fuzzes the spec fields of a KRM type.
func NewKRMTypedSpecFuzzer[ProtoT proto.Message, SpecType any](
	protoType ProtoT,
	specFromProto func(ctx *direct.MapContext, in ProtoT) *SpecType,
	specToProto func(ctx *direct.MapContext, in *SpecType) ProtoT,
) *KRMTypedFuzzer[ProtoT, SpecType, NoStatus] {
	return &KRMTypedFuzzer[ProtoT, SpecType, NoStatus]{
		ProtoType:           protoType,
		SpecFromProto:       specFromProto,
		SpecToProto:         specToProto,
		StatusFromProto:     nil, // No status functions
		StatusToProto:       nil, // No status functions
		UnimplementedFields: sets.New[string](),
		SpecFields:          sets.New[string](),
		StatusFields:        sets.New[string](),
	}
}

type FuzzTest[ProtoT proto.Message, KRMType any] struct {
	ProtoType ProtoT

	FromProto func(ctx *direct.MapContext, in ProtoT) *KRMType
	ToProto   func(ctx *direct.MapContext, in *KRMType) ProtoT

	TargetFields        sets.Set[string]
	UnimplementedFields sets.Set[string]
	IgnoreFields        sets.Set[string]

	Filter func(in ProtoT)
}

func NewFuzzTest[ProtoT proto.Message, KRMType any](protoType ProtoT, fromProto func(ctx *direct.MapContext, in ProtoT) *KRMType, toProto func(ctx *direct.MapContext, in *KRMType) ProtoT) *FuzzTest[ProtoT, KRMType] {
	return &FuzzTest[ProtoT, KRMType]{
		ProtoType:           protoType,
		FromProto:           fromProto,
		ToProto:             toProto,
		TargetFields:        sets.New[string](),
		UnimplementedFields: sets.New[string](),
		IgnoreFields:        sets.New[string](),
	}
}

func (f *FuzzTest[ProtoT, KRMType]) Fuzz(t *testing.T, seed int64) {
	p1 := f.input(t, seed)
	krm, p2, err := f.roundTrip(p1)
	if err != nil {
		t.Logf("p1 = %v", prototext.Format(p1))
		t.Fatal(err)
	}

	if diff := cmp.Diff(p1, p2, protocmp.Transform()); diff != "" {
		t.Logf("p1 = %v", prototext.Format(p1))
		t.Logf("p2 = %v", prototext.Format(p2))
		t.Errorf("roundtrip failed for KRM %T; diff:\n%s", krm, diff)
		if hints := diagnoseRoundtripHints(p1, p2, fmt.Sprintf("%T", krm), f.TargetFields); len(hints) > 0 {
			for _, hint := range hints {
				t.Logf("HINT: %s", hint)
			}
			fmt.Fprintf(os.Stderr, "<hint_for_agent>%s</hint_for_agent>", strings.Join(hints, "\n"))
		}
	}
}

// input returns the proto message fuzzed for seed: filled with random values,
// with the fields that must not be fuzzed cleared, and filtered.
func (f *FuzzTest[ProtoT, KRMType]) input(t *testing.T, seed int64) ProtoT {
	randStream := rand.New(rand.NewSource(seed))

	p1 := proto.CloneOf(f.ProtoType)
	fuzz.FillWithRandom(t, randStream, p1)

	ignoreFields := sets.New[string]()
	ignoreFields = ignoreFields.Union(f.IgnoreFields)
	ignoreFields = ignoreFields.Union(f.UnimplementedFields)

	// Remove any output only or known-unimplemented fields, but never a
	// TargetField nested below one of them (most specific declaration wins).
	newFieldClearer(f.TargetFields, ignoreFields).Clear(p1.ProtoReflect())

	if f.Filter != nil {
		f.Filter(p1)
	}
	return p1
}

// roundTripsSeeds reports whether every seed in [0, seeds) round-trips.
func (f *FuzzTest[ProtoT, KRMType]) roundTripsSeeds(t *testing.T, seeds int64) bool {
	for seed := int64(0); seed < seeds; seed++ {
		p1 := f.input(t, seed)
		if _, p2, err := f.roundTrip(p1); err != nil || cmp.Diff(p1, p2, protocmp.Transform()) != "" {
			return false
		}
	}
	return true
}

// roundTrip maps p1 to KRM and back to proto.
func (f *FuzzTest[ProtoT, KRMType]) roundTrip(p1 ProtoT) (*KRMType, ProtoT, error) {
	ctx := &direct.MapContext{}
	krm := f.FromProto(ctx, p1)
	if err := ctx.Err(); err != nil {
		var zero ProtoT
		return krm, zero, fmt.Errorf("error mapping from proto to krm: %w", err)
	}
	p2 := f.ToProto(ctx, krm)
	if err := ctx.Err(); err != nil {
		return krm, p2, fmt.Errorf("error mapping from krm to proto: %w", err)
	}
	return krm, p2, nil
}

type roundtripDiffContext struct {
	rootProto    protoreflect.FullName
	krmType      string
	targetFields sets.Set[string]
}

func diagnoseRoundtripHints(m1, m2 proto.Message, krmType string, targetFields sets.Set[string]) []string {
	d := roundtripDiffContext{
		rootProto:    m1.ProtoReflect().Descriptor().FullName(),
		krmType:      krmType,
		targetFields: targetFields,
	}
	return deduplicateStrings(d.diffMessages("", m1.ProtoReflect(), m2.ProtoReflect()))
}

func (d roundtripDiffContext) diffMessages(prefix string, m1, m2 protoreflect.Message) []string {
	hints, reportedOneofs := d.diffOneofs(prefix, m1, m2)
	fields := m1.Descriptor().Fields()
	for i := 0; i < fields.Len(); i++ {
		fd := fields.Get(i)
		if od := fd.ContainingOneof(); od != nil && reportedOneofs[od.Name()] {
			continue
		}
		hints = append(hints, d.diffField(prefix+"."+string(fd.Name()), fd, m1, m2)...)
	}
	return hints
}

func (d roundtripDiffContext) diffOneofs(prefix string, m1, m2 protoreflect.Message) ([]string, map[protoreflect.Name]bool) {
	oneofs := m1.Descriptor().Oneofs()
	reported := make(map[protoreflect.Name]bool)
	var hints []string
	for i := 0; i < oneofs.Len(); i++ {
		od := oneofs.Get(i)
		if od.IsSynthetic() {
			continue
		}
		fd1, fd2 := m1.WhichOneof(od), m2.WhichOneof(od)
		if fd2 != nil && fd1 != fd2 {
			reported[od.Name()] = true
			path := prefix + "." + string(fd2.Name())
			hints = append(hints, fmt.Sprintf(
				"Proto oneof %q at %q was overwritten by branch %q on roundtrip for %s. In _FromProto, wrap the reference or struct allocation for %q in 'if in.Get...() != \"\"' (or check WhichOneof) so an unset oneof branch does not clobber other branches in _ToProto.",
				od.Name(), path, fd2.Name(), d.krmType, fd2.Name(),
			))
		}
	}
	return hints, reported
}

func (d roundtripDiffContext) diffField(path string, fd protoreflect.FieldDescriptor, m1, m2 protoreflect.Message) []string {
	if fd.IsList() {
		return d.diffListField(path, fd, m1, m2)
	}
	if fd.IsMap() {
		if !m1.Get(fd).Equal(m2.Get(fd)) {
			return []string{d.fieldMissingOrModifiedHint(path)}
		}
		return nil
	}
	if fd.Kind() == protoreflect.MessageKind {
		return d.diffMessageField(path, fd, m1, m2)
	}
	if hint := d.diffScalarField(path, fd, m1, m2); hint != "" {
		return []string{hint}
	}
	return nil
}

func (d roundtripDiffContext) diffListField(path string, fd protoreflect.FieldDescriptor, m1, m2 protoreflect.Message) []string {
	l1, l2 := m1.Get(fd).List(), m2.Get(fd).List()
	if fd.Kind() == protoreflect.MessageKind {
		if l1.Len() == l2.Len() {
			var hints []string
			for j := 0; j < l1.Len(); j++ {
				hints = append(hints, d.diffMessages(path+"[]", l1.Get(j).Message(), l2.Get(j).Message())...)
			}
			return hints
		}
		if l1.Len() > l2.Len() && listContainsEmptyMessage(l1) {
			return []string{d.emptySubMessageDroppedHint(path + "[]")}
		}
	}
	if !m1.Get(fd).Equal(m2.Get(fd)) {
		return []string{d.fieldMissingOrModifiedHint(path)}
	}
	return nil
}

func (d roundtripDiffContext) diffMessageField(path string, fd protoreflect.FieldDescriptor, m1, m2 protoreflect.Message) []string {
	has1, has2 := m1.Has(fd), m2.Has(fd)
	switch {
	case has1 && has2:
		return d.diffMessages(path, m1.Get(fd).Message(), m2.Get(fd).Message())
	case has1 && !has2 && hasNoSetFields(m1.Get(fd).Message()):
		return []string{d.emptySubMessageDroppedHint(path)}
	case has1 != has2:
		return []string{d.fieldMissingOrModifiedHint(path)}
	default:
		return nil
	}
}

func (d roundtripDiffContext) diffScalarField(path string, fd protoreflect.FieldDescriptor, m1, m2 protoreflect.Message) string {
	has1, has2 := m1.Has(fd), m2.Has(fd)
	if has1 == has2 && (!has1 || m1.Get(fd).Equal(m2.Get(fd))) {
		return ""
	}
	if fd.HasPresence() && has1 && !has2 && isZeroProtoScalar(fd, m1.Get(fd)) {
		if fd.Kind() == protoreflect.EnumKind {
			return fmt.Sprintf(
				"Proto optional enum %q lost zero-value (0 / UNSPECIFIED) presence on roundtrip for %s because direct.Enum_FromProto maps 0 to nil. Preserve zero-value enum presence in the mapper, or clear an explicit zero value of %q in f.FilterSpec / f.FilterStatus.",
				path, d.krmType, path,
			)
		}
		return fmt.Sprintf(
			"Proto optional field %q lost zero-value presence on roundtrip for %s. Ensure the corresponding KRM struct field is a pointer type (e.g. *string, *int64, *bool) and mapped with direct.LazyPtr / direct.ValueOf.",
			path, d.krmType,
		)
	}
	return d.fieldMissingOrModifiedHint(path)
}

func (d roundtripDiffContext) emptySubMessageDroppedHint(path string) string {
	return fmt.Sprintf(
		"Empty proto message at %q collapsed to nil on roundtrip for %s. Ensure _FromProto and _ToProto return an empty struct rather than nil when sub-fields are unset (remove any secondary 'if ... == nil { return nil }' check).",
		path, d.krmType,
	)
}

func (d roundtripDiffContext) fieldMissingOrModifiedHint(path string) string {
	if isPathCoveredBySet(path, d.targetFields) {
		return fmt.Sprintf(
			"Field %q is registered as a mapped field for %s, but its value was lost or modified during FromProto -> ToProto roundtrip. Fix _FromProto / _ToProto for %q (check for missing assignments or conditional 'if' guards), or configure f.FilterSpec / f.FilterStatus if %q requires proto state invariants.",
			path, d.krmType, path, path,
		)
	}
	return fmt.Sprintf(
		"Field %q of proto type %v was lost or modified on roundtrip for %s, and the fuzzer does not declare it for this direction. If the KRM type exposes it or a field below it, map it in _FromProto / _ToProto and declare it with `f.SpecField(%q)` or `f.StatusField(%q)`. Only if the KRM types do not expose it, add `f.Unimplemented_NotYetTriaged(%q)`.",
		path, d.rootProto, d.krmType, path, path, path,
	)
}

func listContainsEmptyMessage(list protoreflect.List) bool {
	for i := 0; i < list.Len(); i++ {
		if hasNoSetFields(list.Get(i).Message()) {
			return true
		}
	}
	return false
}

func hasNoSetFields(m protoreflect.Message) bool {
	empty := true
	m.Range(func(_ protoreflect.FieldDescriptor, _ protoreflect.Value) bool {
		empty = false
		return false
	})
	return empty
}

func isZeroProtoScalar(fd protoreflect.FieldDescriptor, v protoreflect.Value) bool {
	switch fd.Kind() {
	case protoreflect.BoolKind:
		return !v.Bool()
	case protoreflect.EnumKind:
		return v.Enum() == 0
	case protoreflect.Int32Kind, protoreflect.Sint32Kind, protoreflect.Sfixed32Kind,
		protoreflect.Int64Kind, protoreflect.Sint64Kind, protoreflect.Sfixed64Kind:
		return v.Int() == 0
	case protoreflect.Uint32Kind, protoreflect.Fixed32Kind,
		protoreflect.Uint64Kind, protoreflect.Fixed64Kind:
		return v.Uint() == 0
	case protoreflect.FloatKind, protoreflect.DoubleKind:
		return v.Float() == 0
	case protoreflect.StringKind:
		return v.String() == ""
	case protoreflect.BytesKind:
		return len(v.Bytes()) == 0
	}
	return false
}

func isPathCoveredBySet(path string, s sets.Set[string]) bool {
	if s.Len() == 0 {
		return false
	}
	for p := path; p != ""; {
		if s.Has(p) {
			return true
		}
		for strings.HasSuffix(p, "[]") {
			p = strings.TrimSuffix(p, "[]")
			if s.Has(p) {
				return true
			}
		}
		dot := strings.LastIndexByte(p, '.')
		if dot <= 0 {
			break
		}
		p = p[:dot]
	}
	return false
}

func deduplicateStrings(in []string) []string {
	seen := make(map[string]bool, len(in))
	var out []string
	for _, s := range in {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

// VisitValues is a helper function that visits all values in a proto message,
// calling the provided function for each value.
// It is useful for applying filters.
func VisitValues(m proto.Message, fn func(path string, fd protoreflect.FieldDescriptor, v protoreflect.Value) protoreflect.Value) {
	visitValues("", m.ProtoReflect(), fn)
}

func visitValues(parentPath string, m protoreflect.Message, fn func(path string, fd protoreflect.FieldDescriptor, v protoreflect.Value) protoreflect.Value) {
	m.Range(func(fd protoreflect.FieldDescriptor, v protoreflect.Value) bool {
		path := parentPath + "." + string(fd.Name())
		v2 := fn(path, fd, v)
		m.Set(fd, v2)

		switch fd.Kind() {
		case protoreflect.MessageKind, protoreflect.GroupKind:
			if fd.IsList() {
				list := v.List()
				for i := 0; i < list.Len(); i++ {
					visitValues(path+"[]", list.Get(i).Message(), fn)
				}
			} else if fd.IsMap() {
				mapField := v.Map()
				if fd.MapValue().Kind() == protoreflect.MessageKind {
					mapField.Range(func(mapKey protoreflect.MapKey, mapValue protoreflect.Value) bool {
						visitValues(path+"[key="+mapKey.String()+"]", mapValue.Message(), fn)
						return true
					})
				}
			} else {
				visitValues(path, v.Message(), fn)
			}
		}
		return true
	})
}
