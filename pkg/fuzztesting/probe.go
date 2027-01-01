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
	"reflect"
	"runtime"
	"sort"
	"strings"

	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"google.golang.org/protobuf/encoding/prototext"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// A probe sets one proto leaf field (and nothing else) to a known non-zero
// value, maps the message proto -> KRM -> proto with a mapper pair, and checks
// that the value survived. Probes are deterministic, so they turn a field-set
// violation ("this field is never fuzzed") into concrete evidence ("and the
// mapper drops it").

type probeOutcome string

const (
	probeRoundTrips probeOutcome = "ok"
	probeDropped    probeOutcome = "DROPPED"
	probeChanged    probeOutcome = "CHANGED"
	probeError      probeOutcome = "ERROR"
	probeSkipped    probeOutcome = "skipped"
)

// probeLeaf is a proto field that can be set to a known value.
type probeLeaf struct {
	path    string
	krmPath string
	steps   []protoreflect.FieldDescriptor
}

type probeResult struct {
	leaf    probeLeaf
	outcome probeOutcome
	detail  string
}

const (
	maxProbeDepth        = 8
	maxProbeLinesPerSide = 12
	probeString          = "kcc-probe"
	probeMapKeyString    = "kcc-probe-key"
)

// resolveProtoPath returns the field descriptors along the proto field path p.
func resolveProtoPath(md protoreflect.MessageDescriptor, p string) ([]protoreflect.FieldDescriptor, bool) {
	var steps []protoreflect.FieldDescriptor
	for _, name := range protoPathSegments(p) {
		if md == nil {
			return nil, false
		}
		fd := md.Fields().ByName(protoreflect.Name(name))
		if fd == nil {
			return nil, false
		}
		steps = append(steps, fd)
		md = nil
		if fd.IsMap() {
			md = fd.MapValue().Message()
		} else if fd.Kind() == protoreflect.MessageKind || fd.Kind() == protoreflect.GroupKind {
			md = fd.Message()
		}
	}
	return steps, len(steps) > 0
}

// probeLeaves enumerates the leaf fields at or below the proto field path p
// that the KRM type krmRoot exposes. skip, if set, prunes declared sub-paths.
func probeLeaves(md protoreflect.MessageDescriptor, p string, krmRoot reflect.Type, krmPrefix string, skip func(path string) bool) []probeLeaf {
	p = normalizeFieldPath(p)
	steps, ok := resolveProtoPath(md, p)
	if !ok || krmRoot == nil {
		return nil
	}
	krmPath, krmType, ok := resolveKRMField(krmRoot, md, p)
	if !ok {
		return nil
	}
	var out []probeLeaf
	onPath := map[protoreflect.FullName]bool{}
	var walk func(path string, steps []protoreflect.FieldDescriptor, krmPath string, krmType reflect.Type, depth int)
	walk = func(path string, steps []protoreflect.FieldDescriptor, krmPath string, krmType reflect.Type, depth int) {
		last := steps[len(steps)-1]
		child := probeChildMessage(last)
		if child == nil || depth >= maxProbeDepth || krmElemType(krmType).Kind() != reflect.Struct {
			out = append(out, probeLeaf{path: path, krmPath: krmPrefix + "." + krmPath, steps: steps})
			return
		}
		if onPath[child.FullName()] {
			return
		}
		onPath[child.FullName()] = true
		defer delete(onPath, child.FullName())
		prefix := path
		if last.IsList() || last.IsMap() {
			prefix += "[]"
		}
		fields := child.Fields()
		for i := 0; i < fields.Len(); i++ {
			fd := fields.Get(i)
			childPath := prefix + "." + string(fd.Name())
			if skip != nil && skip(childPath) {
				continue
			}
			childKRMPath, childKRMType, ok := resolveKRMField(krmRoot, md, childPath)
			if !ok {
				continue
			}
			walk(childPath, append(append([]protoreflect.FieldDescriptor(nil), steps...), fd), childKRMPath, childKRMType, depth+1)
		}
	}
	walk(p, steps, krmPath, krmType, 0)
	return out
}

// probeChildMessage returns the message type to descend into below fd, or nil
// if fd is probed as a single value.
func probeChildMessage(fd protoreflect.FieldDescriptor) protoreflect.MessageDescriptor {
	var md protoreflect.MessageDescriptor
	switch {
	case fd.IsMap():
		md = fd.MapValue().Message()
	case fd.Kind() == protoreflect.MessageKind || fd.Kind() == protoreflect.GroupKind:
		md = fd.Message()
	}
	if md == nil || isWellKnownProbeMessage(md) {
		return nil
	}
	return md
}

// wellKnownProbeMessages are probed as single values.
var wellKnownProbeMessages = map[protoreflect.FullName]bool{
	"google.protobuf.Any": true, "google.protobuf.Duration": true, "google.protobuf.Empty": true,
	"google.protobuf.FieldMask": true, "google.protobuf.ListValue": true, "google.protobuf.Struct": true,
	"google.protobuf.Timestamp": true, "google.protobuf.Value": true,
	"google.protobuf.BoolValue": true, "google.protobuf.BytesValue": true, "google.protobuf.DoubleValue": true,
	"google.protobuf.FloatValue": true, "google.protobuf.Int32Value": true, "google.protobuf.Int64Value": true,
	"google.protobuf.StringValue": true, "google.protobuf.UInt32Value": true, "google.protobuf.UInt64Value": true,
}

func isWellKnownProbeMessage(md protoreflect.MessageDescriptor) bool {
	return wellKnownProbeMessages[md.FullName()]
}

// runProbe sets leaf in an empty proto message, applies filter, and maps it
// through fromProto / toProto.
func runProbe[ProtoT proto.Message, KRMType any](protoType ProtoT, fromProto func(*direct.MapContext, ProtoT) *KRMType, toProto func(*direct.MapContext, *KRMType) ProtoT, filter func(ProtoT), leaf probeLeaf) (result probeResult) {
	result.leaf = leaf
	defer func() {
		if r := recover(); r != nil {
			result.outcome, result.detail = probeError, fmt.Sprintf("panic: %v", r)
		}
	}()
	p1 := proto.CloneOf(protoType)
	proto.Reset(p1)
	if err := setProbeLeaf(p1.ProtoReflect(), leaf.steps); err != nil {
		result.outcome, result.detail = probeSkipped, err.Error()
		return result
	}
	if filter != nil {
		filter(p1)
	}
	want, ok := readProbeLeaf(p1.ProtoReflect(), leaf.steps)
	if !ok {
		result.outcome, result.detail = probeSkipped, "cleared by the fuzzer's Filter function"
		return result
	}
	ctx := &direct.MapContext{}
	krm := fromProto(ctx, p1)
	if err := ctx.Err(); err != nil {
		result.outcome, result.detail = probeError, fmt.Sprintf("FromProto: %v", err)
		return result
	}
	p2 := toProto(ctx, krm)
	if err := ctx.Err(); err != nil {
		result.outcome, result.detail = probeError, fmt.Sprintf("ToProto: %v", err)
		return result
	}
	if rv := reflect.ValueOf(p2); !rv.IsValid() || (rv.Kind() == reflect.Pointer && rv.IsNil()) {
		result.outcome, result.detail = probeDropped, "ToProto returned nil"
		return result
	}
	got, ok := readProbeLeaf(p2.ProtoReflect(), leaf.steps)
	switch {
	case !ok:
		result.outcome, result.detail = probeDropped, fmt.Sprintf("set to %s, absent after round-trip", formatProbeValue(want))
	case !want.Equal(got):
		result.outcome, result.detail = probeChanged, fmt.Sprintf("set to %s, got %s after round-trip", formatProbeValue(want), formatProbeValue(got))
	default:
		result.outcome = probeRoundTrips
	}
	return result
}

// setProbeLeaf creates the containers along steps (one list element / one map
// entry per repeated level) and sets the last field to a probe value.
func setProbeLeaf(m protoreflect.Message, steps []protoreflect.FieldDescriptor) error {
	for i, fd := range steps {
		if i == len(steps)-1 {
			return setProbeValue(m, fd)
		}
		switch {
		case fd.IsList():
			m = m.Mutable(fd).List().AppendMutable().Message()
		case fd.IsMap():
			key, err := probeMapKey(fd.MapKey())
			if err != nil {
				return err
			}
			m = m.Mutable(fd).Map().Mutable(key).Message()
		default:
			m = m.Mutable(fd).Message()
		}
	}
	return nil
}

func setProbeValue(m protoreflect.Message, fd protoreflect.FieldDescriptor) error {
	switch {
	case fd.IsList():
		list := m.Mutable(fd).List()
		if fd.Kind() == protoreflect.MessageKind || fd.Kind() == protoreflect.GroupKind {
			return fillProbeMessage(list.AppendMutable().Message())
		}
		v, err := probeScalar(fd)
		if err != nil {
			return err
		}
		list.Append(v)
		return nil
	case fd.IsMap():
		key, err := probeMapKey(fd.MapKey())
		if err != nil {
			return err
		}
		mp := m.Mutable(fd).Map()
		if fd.MapValue().Kind() == protoreflect.MessageKind {
			return fillProbeMessage(mp.Mutable(key).Message())
		}
		v, err := probeScalar(fd.MapValue())
		if err != nil {
			return err
		}
		mp.Set(key, v)
		return nil
	case fd.Kind() == protoreflect.MessageKind || fd.Kind() == protoreflect.GroupKind:
		return fillProbeMessage(m.Mutable(fd).Message())
	default:
		v, err := probeScalar(fd)
		if err != nil {
			return err
		}
		m.Set(fd, v)
		return nil
	}
}

func probeScalar(fd protoreflect.FieldDescriptor) (protoreflect.Value, error) {
	switch fd.Kind() {
	case protoreflect.BoolKind:
		return protoreflect.ValueOfBool(true), nil
	case protoreflect.Int32Kind, protoreflect.Sint32Kind, protoreflect.Sfixed32Kind:
		return protoreflect.ValueOfInt32(7), nil
	case protoreflect.Int64Kind, protoreflect.Sint64Kind, protoreflect.Sfixed64Kind:
		return protoreflect.ValueOfInt64(7), nil
	case protoreflect.Uint32Kind, protoreflect.Fixed32Kind:
		return protoreflect.ValueOfUint32(7), nil
	case protoreflect.Uint64Kind, protoreflect.Fixed64Kind:
		return protoreflect.ValueOfUint64(7), nil
	case protoreflect.FloatKind:
		return protoreflect.ValueOfFloat32(1.5), nil
	case protoreflect.DoubleKind:
		return protoreflect.ValueOfFloat64(1.5), nil
	case protoreflect.StringKind:
		return protoreflect.ValueOfString(probeString), nil
	case protoreflect.BytesKind:
		return protoreflect.ValueOfBytes([]byte(probeString)), nil
	case protoreflect.EnumKind:
		values := fd.Enum().Values()
		for i := 0; i < values.Len(); i++ {
			if n := values.Get(i).Number(); n != 0 {
				return protoreflect.ValueOfEnum(n), nil
			}
		}
		return protoreflect.Value{}, fmt.Errorf("enum %s has no non-zero value", fd.Enum().FullName())
	}
	return protoreflect.Value{}, fmt.Errorf("cannot probe %v field %s", fd.Kind(), fd.FullName())
}

func probeMapKey(fd protoreflect.FieldDescriptor) (protoreflect.MapKey, error) {
	if fd.Kind() == protoreflect.StringKind {
		return protoreflect.ValueOfString(probeMapKeyString).MapKey(), nil
	}
	v, err := probeScalar(fd)
	if err != nil {
		return protoreflect.MapKey{}, err
	}
	return v.MapKey(), nil
}

// fillProbeMessage sets a message that is probed as a single value: a
// well-known type, or a message the KRM type represents as an opaque value.
func fillProbeMessage(m protoreflect.Message) error {
	md := m.Descriptor()
	fields := md.Fields()
	switch md.FullName() {
	case "google.protobuf.Duration":
		m.Set(fields.ByName("seconds"), protoreflect.ValueOfInt64(3600))
		return nil
	case "google.protobuf.Timestamp":
		m.Set(fields.ByName("seconds"), protoreflect.ValueOfInt64(1700000000))
		return nil
	case "google.protobuf.Empty":
		return nil
	case "google.protobuf.FieldMask":
		m.Mutable(fields.ByName("paths")).List().Append(protoreflect.ValueOfString("kcc_probe"))
		return nil
	case "google.protobuf.Struct":
		entry := m.Mutable(fields.ByName("fields")).Map().Mutable(protoreflect.ValueOfString(probeMapKeyString).MapKey()).Message()
		entry.Set(entry.Descriptor().Fields().ByName("string_value"), protoreflect.ValueOfString(probeString))
		return nil
	case "google.protobuf.Any", "google.protobuf.Value", "google.protobuf.ListValue":
		return fmt.Errorf("cannot probe %s", md.FullName())
	}
	if wellKnownProbeMessages[md.FullName()] {
		// Wrappers: google.protobuf.*Value{value}.
		if fd := fields.ByName("value"); fd != nil {
			v, err := probeScalar(fd)
			if err != nil {
				return err
			}
			m.Set(fd, v)
			return nil
		}
	}
	set := 0
	seenOneofs := map[protoreflect.FullName]bool{}
	for i := 0; i < fields.Len(); i++ {
		fd := fields.Get(i)
		if fd.IsList() || fd.IsMap() || fd.Kind() == protoreflect.MessageKind || fd.Kind() == protoreflect.GroupKind {
			continue
		}
		if od := fd.ContainingOneof(); od != nil && !od.IsSynthetic() {
			if seenOneofs[od.FullName()] {
				continue
			}
			seenOneofs[od.FullName()] = true
		}
		v, err := probeScalar(fd)
		if err != nil {
			continue
		}
		m.Set(fd, v)
		set++
	}
	if set == 0 && fields.Len() > 0 {
		return fmt.Errorf("cannot probe %s: no scalar fields", md.FullName())
	}
	return nil
}

// readProbeLeaf returns the value at the end of steps, following the first
// list element / the probe map key at each repeated level.
func readProbeLeaf(m protoreflect.Message, steps []protoreflect.FieldDescriptor) (protoreflect.Value, bool) {
	for i, fd := range steps {
		if !m.IsValid() || !m.Has(fd) {
			return protoreflect.Value{}, false
		}
		if i == len(steps)-1 {
			return m.Get(fd), true
		}
		switch {
		case fd.IsList():
			m = m.Get(fd).List().Get(0).Message()
		case fd.IsMap():
			key, err := probeMapKey(fd.MapKey())
			if err != nil || !m.Get(fd).Map().Has(key) {
				return protoreflect.Value{}, false
			}
			m = m.Get(fd).Map().Get(key).Message()
		default:
			m = m.Get(fd).Message()
		}
	}
	return protoreflect.Value{}, false
}

func formatProbeValue(v protoreflect.Value) string {
	switch x := v.Interface().(type) {
	case protoreflect.Message:
		return "{" + strings.TrimSpace(prototext.MarshalOptions{}.Format(x.Interface())) + "}"
	case protoreflect.List:
		var parts []string
		for i := 0; i < x.Len(); i++ {
			parts = append(parts, formatProbeValue(x.Get(i)))
		}
		return "[" + strings.Join(parts, ", ") + "]"
	case protoreflect.Map:
		var parts []string
		x.Range(func(k protoreflect.MapKey, v protoreflect.Value) bool {
			parts = append(parts, fmt.Sprintf("%v: %s", k.Interface(), formatProbeValue(v)))
			return true
		})
		sort.Strings(parts) // Range order is random
		return "{" + strings.Join(parts, ", ") + "}"
	case string:
		return fmt.Sprintf("%q", x)
	case []byte:
		return fmt.Sprintf("%q", x)
	default:
		return fmt.Sprintf("%v", x)
	}
}

// funcName returns the short name of a mapper function, e.g.
// "batch.BatchJobSpec_FromProto".
func funcName(fn any) string {
	v := reflect.ValueOf(fn)
	if !v.IsValid() || v.Kind() != reflect.Func || v.IsNil() {
		return "<nil>"
	}
	name := runtime.FuncForPC(v.Pointer()).Name()
	if i := strings.LastIndexByte(name, '/'); i >= 0 {
		name = name[i+1:]
	}
	return name
}

// probeSide groups the probes of one mapper pair.
type probeSide struct {
	name     string
	mappers  string
	krmType  reflect.Type
	prefix   string
	runProbe func(probeLeaf) probeResult
}

// describeProbes probes the KRM-exposed leaves under path in each side and
// renders the outcome.
func describeProbes(md protoreflect.MessageDescriptor, path string, sides []probeSide, skip func(string) bool, staleHint string) []string {
	var lines []string
	probed := 0
	for _, side := range sides {
		if side.krmType == nil || side.runProbe == nil {
			continue
		}
		leaves := probeLeaves(md, path, side.krmType, side.prefix, skip)
		if len(leaves) == 0 {
			continue
		}
		probed += len(leaves)
		var problems []probeResult
		skipped := 0
		for _, leaf := range leaves {
			r := side.runProbe(leaf)
			switch r.outcome {
			case probeRoundTrips:
			case probeSkipped:
				skipped++
			default:
				problems = append(problems, r)
			}
		}
		lines = append(lines, fmt.Sprintf("Probe (%s mapper %s): set each of the %d KRM-exposed leaf field(s) under %q alone and mapped it proto -> KRM -> proto:", side.name, side.mappers, len(leaves), path))
		if skipped == len(leaves) {
			lines = append(lines, fmt.Sprintf("  none of the %d could be probed; check the mapper by hand", skipped))
			continue
		}
		if len(problems) == 0 {
			msg := fmt.Sprintf("  all %d round-trip", len(leaves)-skipped)
			if skipped > 0 {
				msg += fmt.Sprintf(" (%d skipped)", skipped)
			}
			if staleHint != "" {
				msg += "; " + staleHint
			}
			lines = append(lines, msg)
			continue
		}
		lines = append(lines, fmt.Sprintf("  %d of %d not preserved by the mapper when set alone:", len(problems), len(leaves)))
		for i, r := range problems {
			if i == maxProbeLinesPerSide {
				lines = append(lines, fmt.Sprintf("    ... and %d more", len(problems)-i))
				break
			}
			lines = append(lines, fmt.Sprintf("    %-7s %s (KRM %s): %s", r.outcome, r.leaf.path, r.leaf.krmPath, r.detail))
		}
	}
	if probed == 0 {
		lines = append(lines, fmt.Sprintf("Probe: no KRM-exposed leaf field found under %q; check the mapper by hand.", path))
	}
	return lines
}
