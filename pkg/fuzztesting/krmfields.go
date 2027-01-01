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

	"google.golang.org/protobuf/reflect/protoreflect"
	"k8s.io/apimachinery/pkg/util/sets"
)

// resolveKRMField locates the proto field path protoPath (e.g.
// ".job_spec.worker_pool_specs[].machine_spec.gpu_partition_size") of the
// proto message md on the KRM Go type root (e.g. AIPlatformCustomJobSpec). It
// returns the JSON path of the matching KRM field (e.g.
// "jobSpec.workerPoolSpecs[].machineSpec.gpuPartitionSize") and its Go type.
//
// A proto field matches a KRM struct field using the same rules as the fuzzer
// generator (dev/tools/controllerbuilder/pkg/codegen/fuzzergenerator.go,
// lookupKRMFieldForProto); keep them in sync:
//
//   - the Go field name equals the proto field name, ignoring case and
//     underscores (storage_utilization_gib_per_node ~ StorageUtilizationGiBPerNode), or
//   - the field is the KRM reference for it: <name>Ref, or <name minus "s">Refs,
//     after trimming an ID / IDs / URI / Name / Names suffix from the proto
//     name (network ~ NetworkRef, subnetworks ~ SubnetworkRefs,
//     kms_key_name ~ KmsKeyRef). A reference only matches the last segment of
//     the path. A trimmed name does not match when the proto message also has
//     a field with that name (source_image_id does not match SourceImageRef
//     when source_image exists): the reference stands for the sibling.
//
// Embedded structs without a JSON name and `json:",inline"` fields are searched
// as if their fields were declared in the parent. Paths that continue into a
// non-struct KRM type (a string, map, apiextensionsv1.JSON, ...) do not match.
// md may be nil, in which case the sibling check is skipped.
func resolveKRMField(root reflect.Type, md protoreflect.MessageDescriptor, protoPath string) (string, reflect.Type, bool) {
	segments := protoPathSegments(protoPath)
	if root == nil || len(segments) == 0 {
		return "", nil, false
	}
	var jsonPath []string
	t := root
	for i, seg := range segments {
		st := krmElemType(t)
		if st.Kind() != reflect.Struct {
			return "", nil, false
		}
		f, isRef, ok := findKRMStructField(st, seg, protoSiblings(md, seg))
		if !ok || ((isRef || isKRMReferenceField(f)) && i != len(segments)-1) {
			// A KRM reference (e.g. NetworkRef) stands for the whole proto
			// field; its External/Name/Namespace fields are not proto fields.
			return "", nil, false
		}
		name := krmJSONName(f)
		if isKRMListType(f.Type) && i != len(segments)-1 {
			name += "[]"
		}
		jsonPath = append(jsonPath, name)
		t = f.Type
		md = protoChildMessage(md, seg)
	}
	return strings.Join(jsonPath, "."), t, true
}

// protoSiblings returns the normalized names of the fields of md other than
// name, or nil if md is nil.
func protoSiblings(md protoreflect.MessageDescriptor, name string) sets.Set[string] {
	if md == nil {
		return nil
	}
	out := sets.New[string]()
	fields := md.Fields()
	for i := 0; i < fields.Len(); i++ {
		if n := string(fields.Get(i).Name()); n != name {
			out.Insert(normIdent(n))
		}
	}
	return out
}

// protoChildMessage returns the message type of field name of md, or nil.
func protoChildMessage(md protoreflect.MessageDescriptor, name string) protoreflect.MessageDescriptor {
	if md == nil {
		return nil
	}
	fd := md.Fields().ByName(protoreflect.Name(name))
	if fd == nil {
		return nil
	}
	return valueMessage(fd)
}

// valueMessage returns the message type of the values of fd (the map values for
// maps, the elements for lists), or nil if they are not messages.
func valueMessage(fd protoreflect.FieldDescriptor) protoreflect.MessageDescriptor {
	if fd.IsMap() {
		return fd.MapValue().Message()
	}
	return fd.Message()
}

// krmElemType dereferences pointers and descends into slice, array and map
// element types, stopping at []byte.
func krmElemType(t reflect.Type) reflect.Type {
	for {
		switch t.Kind() {
		case reflect.Pointer:
			t = t.Elem()
		case reflect.Slice, reflect.Array:
			if t.Elem().Kind() == reflect.Uint8 {
				return t
			}
			t = t.Elem()
		case reflect.Map:
			t = t.Elem()
		default:
			return t
		}
	}
}

// isKRMReferenceField mirrors the generator's isKRMReferenceField: a field
// named *Ref / *Refs (other than ExternalRef), or of a *Ref type.
func isKRMReferenceField(f reflect.StructField) bool {
	if f.Name == "ExternalRef" {
		return false
	}
	if strings.HasSuffix(f.Name, "Ref") || strings.HasSuffix(f.Name, "Refs") {
		return true
	}
	t := f.Type
	for t.Kind() == reflect.Pointer || t.Kind() == reflect.Slice || t.Kind() == reflect.Array {
		t = t.Elem()
	}
	return strings.HasSuffix(t.Name(), "Ref")
}

func isKRMListType(t reflect.Type) bool {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	return (t.Kind() == reflect.Slice || t.Kind() == reflect.Array) && t.Elem().Kind() != reflect.Uint8
}

// normIdent lower-cases s and drops underscores, so that proto and Go
// spellings of the same name compare equal.
func normIdent(s string) string {
	return strings.ToLower(strings.ReplaceAll(s, "_", ""))
}

// findKRMStructField finds the field of struct type st that corresponds to
// the proto field named protoName. siblings (normalized names of the other
// fields of the proto message, may be nil) disables reference matches through
// a trimmed name that is itself a proto field.
func findKRMStructField(st reflect.Type, protoName string, siblings sets.Set[string]) (field reflect.StructField, isRef bool, ok bool) {
	fields := krmStructFields(st)
	want := normIdent(protoName)
	for _, f := range fields {
		if normIdent(f.Name) == want {
			return f, false, true
		}
	}
	for _, suffix := range []string{"", "id", "ids", "uri", "name", "names"} {
		base := strings.TrimSuffix(want, suffix)
		if base == "" || (suffix != "" && (base == want || siblings.Has(base) || siblings.Has(base+"s"))) {
			continue
		}
		for _, f := range fields {
			if name := normIdent(f.Name); name == base+"ref" || name == strings.TrimSuffix(base, "s")+"refs" {
				return f, true, true
			}
		}
	}
	return reflect.StructField{}, false, false
}

// krmStructFields returns the JSON-visible fields of struct type st,
// flattening embedded structs without a JSON name and `json:",inline"` fields.
// An embedded struct with a JSON name (`json:"parent"`) is a regular field.
func krmStructFields(st reflect.Type) []reflect.StructField {
	var out []reflect.StructField
	for i := 0; i < st.NumField(); i++ {
		f := st.Field(i)
		name, opts, _ := strings.Cut(f.Tag.Get("json"), ",")
		if name == "-" {
			continue
		}
		if name == "" && (f.Anonymous || hasJSONTagOption(opts, "inline")) {
			ft := f.Type
			for ft.Kind() == reflect.Pointer {
				ft = ft.Elem()
			}
			if ft.Kind() == reflect.Struct {
				out = append(out, krmStructFields(ft)...)
			}
			continue
		}
		if !f.IsExported() {
			continue
		}
		out = append(out, f)
	}
	return out
}

func hasJSONTagOption(opts, want string) bool {
	for _, o := range strings.Split(opts, ",") {
		if o == want {
			return true
		}
	}
	return false
}

func krmJSONName(f reflect.StructField) string {
	if name, _, _ := strings.Cut(f.Tag.Get("json"), ","); name != "" {
		return name
	}
	return f.Name
}
