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

package common

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/k8s"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/label"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"
	"google.golang.org/genproto/googleapis/api/annotations"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/fieldmaskpb"
	"google.golang.org/protobuf/types/known/timestamppb"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/util/sets"
	"k8s.io/klog/v2"
)

type CompareDiff func(fieldName protoreflect.Name, a, b proto.Message) (bool, error)

var BasicDiff = func(fieldName protoreflect.Name, a, b proto.Message) (bool, error) {
	aField := a.ProtoReflect().Descriptor().Fields().ByName(fieldName)
	bField := b.ProtoReflect().Descriptor().Fields().ByName(fieldName)

	// Skip output-only fields
	if IsFieldBehavior(aField, annotations.FieldBehavior_OUTPUT_ONLY) {
		return false, nil
	}
	// The field is previously unset
	if bField == nil {
		return true, nil
	}
	if !aField.Kind().IsValid() {
		return false, fmt.Errorf("unimplemented kind: %s", aField.Kind().String())
	}

	diff := false
	aVal := a.ProtoReflect().Get(aField)
	bVal := b.ProtoReflect().Get(bField)
	switch aField.Kind() {
	case protoreflect.MessageKind:
		if aField.IsList() || aField.IsMap() {
			if !equalListOrMapIgnoringNonComparedFields(aField, aVal, bVal) {
				diff = true
			}
		} else {
			m := aVal.Message().Interface()
			// Compare well-known proto type as a whole otherwise the diffPath (update field mask) could be wrong.
			switch m.(type) {
			case *timestamppb.Timestamp:
				if !aVal.Equal(bVal) {
					diff = true
				}
			case *durationpb.Duration:
				if !aVal.Equal(bVal) {
					diff = true
				}
			default:
				return false, fmt.Errorf("field %s not recursed", fieldName)
			}
		}
	default:
		if !aVal.Equal(bVal) {
			diff = true
		}
	}
	if diff && IsFieldBehavior(aField, annotations.FieldBehavior_IMMUTABLE) {
		return false, fmt.Errorf("change to immutable field %s", fieldName)
	}
	return diff, nil
}

// equalListOrMapIgnoringNonComparedFields compares list or map fields while stripping
// OUTPUT_ONLY and INPUT_ONLY sub-fields from message elements.
func equalListOrMapIgnoringNonComparedFields(fd protoreflect.FieldDescriptor, aVal, bVal protoreflect.Value) bool {
	if fd.IsList() && fd.Kind() == protoreflect.MessageKind {
		aList := aVal.List()
		bList := bVal.List()
		if aList.Len() != bList.Len() {
			return false
		}
		for i := 0; i < aList.Len(); i++ {
			aElem := proto.Clone(aList.Get(i).Message().Interface())
			bElem := proto.Clone(bList.Get(i).Message().Interface())
			clearNonComparedProtoFields(aElem.ProtoReflect())
			clearNonComparedProtoFields(bElem.ProtoReflect())
			if !proto.Equal(aElem, bElem) {
				return false
			}
		}
		return true
	}
	if fd.IsList() {
		aList := aVal.List()
		bList := bVal.List()
		if aList.Len() != bList.Len() {
			return false
		}
		for i := 0; i < aList.Len(); i++ {
			if !aList.Get(i).Equal(bList.Get(i)) {
				return false
			}
		}
		return true
	}
	if fd.IsMap() && fd.MapValue().Kind() == protoreflect.MessageKind {
		aMap := aVal.Map()
		bMap := bVal.Map()
		if aMap.Len() != bMap.Len() {
			return false
		}
		equal := true
		aMap.Range(func(k protoreflect.MapKey, aElemVal protoreflect.Value) bool {
			if !bMap.Has(k) {
				equal = false
				return false
			}
			aElem := proto.Clone(aElemVal.Message().Interface())
			bElem := proto.Clone(bMap.Get(k).Message().Interface())
			clearNonComparedProtoFields(aElem.ProtoReflect())
			clearNonComparedProtoFields(bElem.ProtoReflect())
			if !proto.Equal(aElem, bElem) {
				equal = false
				return false
			}
			return true
		})
		return equal
	}
	if fd.IsMap() {
		aMap := aVal.Map()
		bMap := bVal.Map()
		if aMap.Len() != bMap.Len() {
			return false
		}
		equal := true
		aMap.Range(func(k protoreflect.MapKey, aElemVal protoreflect.Value) bool {
			if !bMap.Has(k) {
				equal = false
				return false
			}
			if !aElemVal.Equal(bMap.Get(k)) {
				equal = false
				return false
			}
			return true
		})
		return equal
	}
	return aVal.Equal(bVal)
}

func CompareProtoMessage(a, b proto.Message, compareDiff CompareDiff) (sets.Set[string], error) {
	diffPaths := sets.Set[string]{}
	aDescriptor := a.ProtoReflect().Descriptor()

	for i := 0; i < aDescriptor.Fields().Len(); i++ {
		field := aDescriptor.Fields().Get(i)
		updatePath := updatePathFromField(a, aDescriptor.Fields().Get(i))

		aVal := a.ProtoReflect().Get(field)
		bVal := b.ProtoReflect().Get(field)
		if shouldRecurse(field, a.ProtoReflect()) {
			subPaths, err := CompareProtoMessage(aVal.Message().Interface(), bVal.Message().Interface(), compareDiff)
			if err != nil {
				return nil, err
			}
			for path := range subPaths {
				diffPaths.Insert(updatePath + "." + path)
			}
		} else {
			if diff, err := compareDiff(field.Name(), a, b); err != nil {
				return nil, err
			} else if diff {
				diffPaths.Insert(updatePath)
			}
		}
	}
	return diffPaths, nil
}

// CompareProtoMessageStructuredDiff computes the diff between two proto messages and returns both the set of changed field paths and a structured Diff object.
// Deprecated: CompareProtoMessageStructuredDiff is obsolete; please use common.DiffForTopLevelFields instead.
func CompareProtoMessageStructuredDiff(a, b proto.Message, compareDiff CompareDiff) (sets.Set[string], *structuredreporting.Diff, error) {
	diffPaths := sets.Set[string]{}
	diff := &structuredreporting.Diff{}
	aDescriptor := a.ProtoReflect().Descriptor()

	for i := 0; i < aDescriptor.Fields().Len(); i++ {
		field := aDescriptor.Fields().Get(i)
		updatePath := updatePathFromField(a, field)

		aVal := a.ProtoReflect().Get(field)
		bVal := b.ProtoReflect().Get(field)
		if shouldRecurse(field, a.ProtoReflect()) {
			subPaths, subDiff, err := CompareProtoMessageStructuredDiff(aVal.Message().Interface(), bVal.Message().Interface(), compareDiff)
			if err != nil {
				return nil, nil, err
			}
			for path := range subPaths {
				diffPaths.Insert(updatePath + "." + path)
			}
			if subDiff != nil {
				for _, d := range subDiff.Fields {
					diff.AddField(updatePath+"."+d.ID, d.Old, d.New)
				}
			}
		} else {
			if hasDiff, err := compareDiff(field.Name(), a, b); err != nil {
				return nil, nil, err
			} else if hasDiff {
				diffPaths.Insert(updatePath)
				diff.AddField(updatePath, bVal.Interface(), aVal.Interface())
			}
		}
	}
	return diffPaths, diff, nil
}

func shouldRecurse(field protoreflect.FieldDescriptor, message protoreflect.Message) bool {
	if field.Kind() != protoreflect.MessageKind {
		return false
	}
	if field.IsList() || field.IsMap() {
		return false
	}
	m := message.Get(field).Message().Interface()
	// Compare well-known proto type as a whole otherwise the diffPath (update field mask) could be wrong.
	switch m.(type) {
	case *timestamppb.Timestamp:
		return false
	case *durationpb.Duration:
		return false
	default:
		return true
	}
}

func updatePathFromField(obj proto.Message, field protoreflect.FieldDescriptor) string {
	d := obj.ProtoReflect().Descriptor()
	return strings.TrimPrefix(string(field.FullName()), string(d.FullName())+".")
}

func IsFieldBehavior(field protoreflect.FieldDescriptor, fieldBehavior annotations.FieldBehavior) bool {
	d := field.Options()
	fieldBehaviors := proto.GetExtension(d, annotations.E_FieldBehavior).([]annotations.FieldBehavior)
	for _, f := range fieldBehaviors {
		if f == fieldBehavior {
			return true
		}
	}
	return false
}

func DiffForTopLevelFields(ctx context.Context, desired protoreflect.Message, actual protoreflect.Message) (*structuredreporting.Diff, *fieldmaskpb.FieldMask, error) {
	diff := &structuredreporting.Diff{
		Controller: k8s.ReconcilerTypeDirect,
	}

	fields := actual.Type().Descriptor().Fields()
	for i := 0; i < fields.Len(); i++ {
		path := string(fields.Get(i).Name())
		fieldDiff := fieldHasChanged(ctx, path, desired, actual)
		if fieldDiff == nil {
			continue
		}
		diff.AddProtoField(fieldDiff.FieldPath, fields.Get(i), valToAny(fieldDiff.ActualValue), valToAny(fieldDiff.DesiredValue))
	}

	slices.SortFunc(diff.Fields, func(a, b structuredreporting.DiffField) int {
		return strings.Compare(a.ID, b.ID)
	})

	var paths []string
	for _, field := range diff.Fields {
		paths = append(paths, field.ID)
	}

	return diff, &fieldmaskpb.FieldMask{Paths: paths}, nil
}

type FieldChange struct {
	FieldPath    string
	ActualValue  protoreflect.Value
	DesiredValue protoreflect.Value
}

// fieldHasChanged compares the field at fieldPath in desired and actual messages.
// It returns a FieldChange if the field has changed, or nil if it has not changed.
// If there is an error retrieving the field, it returns the FieldChange with whatever
// values could be retrieved; the error is logged.
// If we can't prove that the field is unchanged, we assume it has changed.
func fieldHasChanged(ctx context.Context, fieldPath string, desired protoreflect.Message, actual protoreflect.Message) *FieldChange {
	log := klog.FromContext(ctx)

	change := &FieldChange{FieldPath: fieldPath}

	actualValue, foundActual, err := commonGetFieldByPath(actual, fieldPath)
	if err != nil {
		log.Error(err, "error fetching previous field value", "field", fieldPath)
		return change
	}
	change.ActualValue = actualValue

	desiredValue, foundDesired, err := commonGetFieldByPath(desired, fieldPath)
	if err != nil {
		log.Error(err, "error fetching desired field value", "field", fieldPath)
		return change
	}
	change.DesiredValue = desiredValue

	if foundActual != foundDesired {
		return change
	}
	if !foundActual && !foundDesired {
		// Both unset
		return change
	}
	if actualValue.Equal(desiredValue) {
		// Note: returning nil to indicate no change
		return nil
	}
	fd := actual.Descriptor().Fields().ByName(protoreflect.Name(fieldPath))
	if fd != nil {
		if fd.IsList() || fd.IsMap() {
			if actualValue.IsValid() && desiredValue.IsValid() {
				if equalListOrMapIgnoringNonComparedFields(fd, desiredValue, actualValue) {
					return nil
				}
			}
		} else if fd.Kind() == protoreflect.MessageKind {
			if actualValue.IsValid() && desiredValue.IsValid() {
				if proto.Equal(actualValue.Message().Interface(), desiredValue.Message().Interface()) {
					return nil
				}
			}
		}
	}
	return change
}

func commonGetFieldByPath(msg protoreflect.Message, fieldPath string) (protoreflect.Value, bool, error) {
	if msg == nil {
		return protoreflect.Value{}, false, nil
	}
	tokens := strings.SplitN(fieldPath, ".", 2)
	fieldName := protoreflect.Name(tokens[0])
	field := msg.Descriptor().Fields().ByName(fieldName)
	if field == nil {
		return protoreflect.Value{}, false, fmt.Errorf("field %q not found in %T", fieldName, msg)
	}
	v := msg.Get(field)
	if len(tokens) == 1 {
		return v, true, nil
	}
	switch field.Kind() {
	case protoreflect.MessageKind:
		return commonGetFieldByPath(v.Message(), tokens[1])
	default:
		return protoreflect.Value{}, false, fmt.Errorf("field %q in %T is not a message", fieldName, msg)
	}
}

func valToAny(v protoreflect.Value) any {
	if !v.IsValid() {
		return nil
	}
	return v.Interface()
}

// MergeUnsetFields recursively copies non-nil values from actual into desired for any pointer/slice fields where desired is nil.
func MergeUnsetFields(desired, actual reflect.Value) {
	if !desired.IsValid() || !actual.IsValid() {
		return
	}

	switch desired.Kind() {
	case reflect.Ptr:
		if desired.IsNil() && !actual.IsNil() {
			desired.Set(actual)
		} else if !desired.IsNil() && !actual.IsNil() {
			MergeUnsetFields(desired.Elem(), actual.Elem())
		}

	case reflect.Struct:
		for i := 0; i < desired.NumField(); i++ {
			field := desired.Type().Field(i)
			if field.IsExported() {
				MergeUnsetFields(desired.Field(i), actual.Field(i))
			}
		}

	case reflect.Slice, reflect.Map:
		if desired.IsNil() && !actual.IsNil() {
			desired.Set(actual)
		}
	}
}

var deterministicJSON = protojson.MarshalOptions{}

type compareConfig struct {
	fineGrained bool

	// List-ordering mode (mutually exclusive; default treats all lists as ordered).
	// Ordered lists preserve element order and MUST NOT be sorted; unordered lists
	// are order-insensitive and can be deterministically sorted before diffing:
	//   - hasSortAllListFields: all lists are unordered (all sorted).
	//   - hasUnorderedListPaths / unorderedListPaths: only listed paths are unordered (sorted); all others stay ordered (unsorted).
	//   - hasOrderedListPaths / orderedListPaths: only listed paths stay ordered (unsorted); all other lists are unordered (sorted).
	hasSortAllListFields  bool
	hasUnorderedListPaths bool
	hasOrderedListPaths   bool
	unorderedListPaths    sets.Set[string]
	orderedListPaths      sets.Set[string]
	emptyPathErr          bool
}

// CompareOption configures behavior of CompareSpecifiedSpec and CompareSpecifiedSpecAndLabels.
type CompareOption func(*compareConfig)

// WithFineGrained enables recursive subfield-level diffs and FieldMask paths
// (e.g. "automatic_scaling.min_idle_instances") instead of top-level field paths.
func WithFineGrained() CompareOption {
	return func(c *compareConfig) {
		c.fineGrained = true
	}
}

// WithSortAllListFields enables deterministic sorting of all repeated fields during
// diffing and keeps all slice elements atomic (no inner-default merging).
// Mutually exclusive with WithUnorderedListPaths and WithOrderedListPaths.
func WithSortAllListFields() CompareOption {
	return func(c *compareConfig) {
		c.hasSortAllListFields = true
	}
}

// WithUnorderedListPaths enables deterministic sorting only for the specified proto
// repeated (fd.IsList()) field paths using proto snake_case names (e.g. "config.taints",
// "handlers.methods"); all other lists stay ordered. KRM-slice-to-proto-map fields (such as
// deployment.files) are proto maps rather than lists and require WithSortAllListFields() to
// remain atomic. Mutually exclusive with WithSortAllListFields and WithOrderedListPaths.
func WithUnorderedListPaths(paths ...string) CompareOption {
	return func(c *compareConfig) {
		c.hasUnorderedListPaths = true
		if len(paths) == 0 {
			c.emptyPathErr = true
			return
		}
		if c.unorderedListPaths == nil {
			c.unorderedListPaths = sets.New[string]()
		}
		for _, p := range paths {
			if p == "" {
				c.emptyPathErr = true
				continue
			}
			c.unorderedListPaths.Insert(p)
		}
	}
}

// WithOrderedListPaths keeps only the specified proto repeated (fd.IsList()) field paths
// ordered (using proto snake_case names) and enables deterministic sorting for all other
// repeated fields. KRM-slice-to-proto-map fields are proto maps rather than lists and
// require WithSortAllListFields() to remain atomic.
// Mutually exclusive with WithSortAllListFields and WithUnorderedListPaths.
func WithOrderedListPaths(paths ...string) CompareOption {
	return func(c *compareConfig) {
		c.hasOrderedListPaths = true
		if len(paths) == 0 {
			c.emptyPathErr = true
			return
		}
		if c.orderedListPaths == nil {
			c.orderedListPaths = sets.New[string]()
		}
		for _, p := range paths {
			if p == "" {
				c.emptyPathErr = true
				continue
			}
			c.orderedListPaths.Insert(p)
		}
	}
}

func (c *compareConfig) validate(desc protoreflect.MessageDescriptor) error {
	if c == nil {
		return nil
	}
	if c.emptyPathErr {
		return fmt.Errorf("list paths in CompareOption cannot be empty")
	}
	modes := 0
	if c.hasSortAllListFields {
		modes++
	}
	if c.hasUnorderedListPaths {
		modes++
	}
	if c.hasOrderedListPaths {
		modes++
	}
	if modes > 1 {
		return fmt.Errorf("WithSortAllListFields, WithUnorderedListPaths, and WithOrderedListPaths are mutually exclusive")
	}
	for _, paths := range []sets.Set[string]{c.unorderedListPaths, c.orderedListPaths} {
		for _, p := range sets.List(paths) {
			if err := validateProtoListPath(desc, p); err != nil {
				return err
			}
		}
	}
	return nil
}

func protoMessageDescriptor[ProtoT proto.Message](msgs ...ProtoT) protoreflect.MessageDescriptor {
	for _, msg := range msgs {
		if m := protoReflectOrNil(msg); m != nil && m.IsValid() {
			return m.Descriptor()
		}
	}
	t := reflect.TypeFor[ProtoT]()
	if t != nil && t.Kind() == reflect.Ptr {
		if pb, ok := reflect.New(t.Elem()).Interface().(proto.Message); ok {
			if pr := pb.ProtoReflect(); pr.IsValid() {
				return pr.Descriptor()
			}
		}
	}
	return nil
}

func validateProtoListPath(desc protoreflect.MessageDescriptor, path string) error {
	if desc == nil {
		return nil
	}
	segments := strings.Split(path, ".")
	curr := desc
	for i, seg := range segments {
		if seg == "" {
			return fmt.Errorf("invalid list path %q in CompareOption: empty path segment", path)
		}
		fd := curr.Fields().ByName(protoreflect.Name(seg))
		if fd == nil {
			return fmt.Errorf("invalid list path %q in CompareOption: field %q not found on %s (expected proto snake_case field name)", path, seg, curr.FullName())
		}
		if i == len(segments)-1 {
			if !fd.IsList() {
				return fmt.Errorf("invalid list path %q in CompareOption: field %q on %s is not a repeated list field", path, seg, curr.FullName())
			}
			return nil
		}
		if fd.IsMap() {
			if fd.MapValue().Kind() != protoreflect.MessageKind {
				return fmt.Errorf("invalid list path %q in CompareOption: map field %q on %s does not have message values", path, seg, curr.FullName())
			}
			curr = fd.MapValue().Message()
			continue
		}
		if fd.Kind() != protoreflect.MessageKind {
			return fmt.Errorf("invalid list path %q in CompareOption: intermediate field %q on %s is not a message", path, seg, curr.FullName())
		}
		curr = fd.Message()
	}
	return nil
}

func validateProtoLabelsField(desc protoreflect.MessageDescriptor, labelsFieldName string) error {
	if labelsFieldName == "" {
		return fmt.Errorf("labelsFieldName cannot be empty; use CompareSpecifiedSpec if the resource has no labels field")
	}
	if desc == nil {
		return nil
	}
	fd := desc.Fields().ByName(protoreflect.Name(labelsFieldName))
	if fd == nil {
		return fmt.Errorf("labelsFieldName %q not found on %s; use CompareSpecifiedSpec if the resource has no labels field", labelsFieldName, desc.FullName())
	}
	if !fd.IsMap() || fd.MapKey().Kind() != protoreflect.StringKind || fd.MapValue().Kind() != protoreflect.StringKind {
		return fmt.Errorf("labelsFieldName %q on %s is not a map<string, string> field", labelsFieldName, desc.FullName())
	}
	return nil
}

func (c *compareConfig) shouldSortList(path string) bool {
	if c == nil {
		return false
	}
	if c.hasSortAllListFields {
		return true
	}
	if c.hasUnorderedListPaths {
		return c.unorderedListPaths != nil && c.unorderedListPaths.Has(path)
	}
	if c.hasOrderedListPaths {
		return c.orderedListPaths == nil || !c.orderedListPaths.Has(path)
	}
	return false
}

func (c *compareConfig) needsListSorting() bool {
	if c == nil {
		return false
	}
	return c.hasSortAllListFields || c.hasUnorderedListPaths || c.hasOrderedListPaths
}

// SortRepeatedFields recursively traverses all populated fields in msg,
// identifies repeated (list) fields, and sorts them deterministically in place.
func SortRepeatedFields(msg protoreflect.Message) {
	sortRepeatedFields(msg, "", &compareConfig{hasSortAllListFields: true})
}

// sortRepeatedFields recursively walks all populated fields in msg, identifies list
// fields by proto path, and delegates to sortProtoReflectList to sort configured
// unordered lists deterministically while preserving configured ordered lists.
func sortRepeatedFields(msg protoreflect.Message, prefix string, cfg *compareConfig) {
	if msg == nil || !msg.IsValid() {
		return
	}
	msg.Range(func(fd protoreflect.FieldDescriptor, val protoreflect.Value) bool {
		path := joinProtoPath(prefix, string(fd.Name()))
		if fd.IsList() {
			sortProtoReflectList(val.List(), path, cfg)
		} else if fd.IsMap() {
			val.Map().Range(func(_ protoreflect.MapKey, v protoreflect.Value) bool {
				if msgVal, ok := v.Interface().(protoreflect.Message); ok {
					sortRepeatedFields(msgVal, path, cfg)
				}
				return true
			})
		} else if fd.Kind() == protoreflect.MessageKind {
			sortRepeatedFields(val.Message(), path, cfg)
		}
		return true
	})
}

func sortProtoReflectList(list protoreflect.List, listPath string, cfg *compareConfig) {
	n := list.Len()
	if n == 0 {
		return
	}
	if !cfg.shouldSortList(listPath) {
		for i := 0; i < n; i++ {
			if msgVal, ok := list.Get(i).Interface().(protoreflect.Message); ok {
				sortRepeatedFields(msgVal, listPath, cfg)
			}
		}
		return
	}
	if n == 1 {
		val := list.Get(0)
		if msgVal, ok := val.Interface().(protoreflect.Message); ok {
			sortRepeatedFields(msgVal, listPath, cfg)
		}
		return
	}

	type itemKey struct {
		val protoreflect.Value
		key string
	}

	items := make([]itemKey, n)
	for i := 0; i < n; i++ {
		val := list.Get(i)
		var key string
		if msgVal, ok := val.Interface().(protoreflect.Message); ok {
			sortRepeatedFields(msgVal, listPath, cfg)
			if pb, ok := msgVal.Interface().(proto.Message); ok {
				bytes, err := deterministicJSON.Marshal(pb)
				if err == nil {
					key = string(bytes)
				}
			}
			if key == "" {
				key = fmt.Sprintf("%+v", msgVal.Interface())
			}
		} else {
			key = fmt.Sprintf("%+v", val.Interface())
		}
		items[i] = itemKey{val: val, key: key}
	}

	slices.SortFunc(items, func(a, b itemKey) int {
		return strings.Compare(a.key, b.key)
	})

	for i := 0; i < n; i++ {
		list.Set(i, items[i].val)
	}
}

func joinProtoPath(prefix, name string) string {
	if prefix == "" {
		return name
	}
	return prefix + "." + name
}

// mergeUnsetFieldsAtomicSlices adopts omitted fields from actual into desired for
// pointers, structs (treating KRM *Ref structs as leaves), nil slices, and struct-valued
// map entries, while keeping non-nil slices atomic (no inner element merging).
func mergeUnsetFieldsAtomicSlices(desired, actual reflect.Value) {
	if !desired.IsValid() || !actual.IsValid() {
		return
	}

	switch desired.Kind() {
	case reflect.Ptr:
		if desired.IsNil() && !actual.IsNil() {
			if desired.CanSet() {
				desired.Set(actual)
			}
		} else if !desired.IsNil() && !actual.IsNil() {
			mergeUnsetFieldsAtomicSlices(desired.Elem(), actual.Elem())
		}

	case reflect.Struct:
		if _, isRef := krmRefExternal(desired); isRef {
			return
		}
		for i := 0; i < desired.NumField(); i++ {
			if desired.Type().Field(i).IsExported() {
				mergeUnsetFieldsAtomicSlices(desired.Field(i), actual.Field(i))
			}
		}

	case reflect.Slice:
		if desired.IsNil() && !actual.IsNil() && desired.CanSet() {
			desired.Set(actual)
		}

	case reflect.Map:
		mergeUnsetMapFieldsWith(desired, actual, mergeUnsetFieldsAtomicSlices)
	}
}

func mergeUnsetMapFieldsWith(desired, actual reflect.Value, mergeElem func(desired, actual reflect.Value)) {
	if desired.IsNil() && !actual.IsNil() {
		if desired.CanSet() {
			desired.Set(actual)
		}
		return
	}
	if desired.IsNil() || actual.IsNil() || !isStructElemType(desired.Type().Elem()) {
		return
	}
	elemKind := desired.Type().Elem().Kind()
	for _, k := range desired.MapKeys() {
		dVal := desired.MapIndex(k)
		aVal := actual.MapIndex(k)
		if !dVal.IsValid() || !aVal.IsValid() {
			continue
		}
		if elemKind == reflect.Ptr {
			if dVal.IsNil() && !aVal.IsNil() {
				desired.SetMapIndex(k, aVal)
			} else if !dVal.IsNil() && !aVal.IsNil() {
				mergeElem(dVal, aVal)
			}
		} else {
			dCopy := reflect.New(dVal.Type()).Elem()
			dCopy.Set(dVal)
			mergeElem(dCopy, aVal)
			desired.SetMapIndex(k, dCopy)
		}
	}
}

// restoreUnorderedListsToOriginalDesired reverts index-based element merging on user-populated
// unordered lists in mixed list mode (WithUnorderedListPaths or WithOrderedListPaths).
// Call after converting mergeUnsetFieldsGreenfield's result to mergedDesiredProto so unordered
// lists remain atomic while omitted (nil) lists keep defaults adopted from actual.
func restoreUnorderedListsToOriginalDesired(mergedDesiredProto, originalDesiredProto protoreflect.Message, prefix string, cfg *compareConfig) {
	if mergedDesiredProto == nil || !mergedDesiredProto.IsValid() || originalDesiredProto == nil || !originalDesiredProto.IsValid() {
		return
	}
	fields := mergedDesiredProto.Descriptor().Fields()
	for i := 0; i < fields.Len(); i++ {
		fd := fields.Get(i)
		path := joinProtoPath(prefix, string(fd.Name()))

		if fd.IsList() {
			if cfg.shouldSortList(path) {
				if originalDesiredProto.Has(fd) {
					copyProtoListField(mergedDesiredProto, originalDesiredProto, fd)
				}
				continue
			}
			if fd.Kind() == protoreflect.MessageKind && mergedDesiredProto.Has(fd) && originalDesiredProto.Has(fd) {
				mergedList := mergedDesiredProto.Get(fd).List()
				originalList := originalDesiredProto.Get(fd).List()
				for j := 0; j < mergedList.Len() && j < originalList.Len(); j++ {
					restoreUnorderedListsToOriginalDesired(mergedList.Get(j).Message(), originalList.Get(j).Message(), path, cfg)
				}
			}
			continue
		}

		if fd.IsMap() {
			if fd.MapValue().Kind() == protoreflect.MessageKind && mergedDesiredProto.Has(fd) && originalDesiredProto.Has(fd) {
				mergedMap := mergedDesiredProto.Get(fd).Map()
				originalMap := originalDesiredProto.Get(fd).Map()
				mergedMap.Range(func(k protoreflect.MapKey, mergedVal protoreflect.Value) bool {
					if originalMap.Has(k) {
						restoreUnorderedListsToOriginalDesired(mergedVal.Message(), originalMap.Get(k).Message(), path, cfg)
					}
					return true
				})
			}
			continue
		}

		if fd.Kind() == protoreflect.MessageKind && mergedDesiredProto.Has(fd) && originalDesiredProto.Has(fd) {
			restoreUnorderedListsToOriginalDesired(mergedDesiredProto.Get(fd).Message(), originalDesiredProto.Get(fd).Message(), path, cfg)
		}
	}
}

func copyProtoListField(target, source protoreflect.Message, fd protoreflect.FieldDescriptor) {
	if !source.Has(fd) {
		target.Clear(fd)
		return
	}
	sList := source.Get(fd).List()
	tList := target.Mutable(fd).List()
	tList.Truncate(0)
	for i := 0; i < sList.Len(); i++ {
		elem := sList.Get(i)
		if fd.Kind() == protoreflect.MessageKind {
			cloned := proto.Clone(elem.Message().Interface())
			tList.Append(protoreflect.ValueOfMessage(cloned.ProtoReflect()))
		} else {
			tList.Append(elem)
		}
	}
}

// CompareBrownfieldSpec executes the 5-step brownfield spec comparison pipeline:
//  1. actualProto -> actualKRM (specFromProto)
//  2. MergeUnsetFields(clonedDesiredKRM, actualKRM) - adopts actual values for top-level/nested fields unspecified in KRM
//  3. Specs -> Protos (specToProto for desired & actual)
//  4. Normalization & Slice Sorting (normalize callback & SortRepeatedFields)
//  5. DiffForTopLevelFields (generates structured Diff and FieldMask)
//
// The 'normalize' callback is optional (can be nil). Use it for custom, idempotent proto canonicalization
// before computing diffs.
//
// Common Use Cases for 'normalize':
//   - Reference & Link Canonicalization: Standardizing short resource names vs. fully-qualified GCP URLs/selfLinks
//     (e.g., "my-net" vs. "projects/my-proj/global/networks/my-net") or Project Number vs. Project ID in parent paths.
//   - Filtering System/Server Labels & Annotations: Stripping GCP server-added or internal system labels from 'actual'
//     (e.g., system labels injected by GKE, Dataproc, etc.) so they don't trigger false diffs.
//   - Value & Unit Formatting: Standardizing string casing, duration formats (e.g., "10s" vs. "10.0s"), or equivalent defaults.
//   - Custom Slice Sorting/Deduplication: Custom ordering of list elements when default JSON-based sorting isn't sufficient.
//
// DO NOT:
//   - Do NOT backfill or merge unspecified properties inside list elements. KCC manages list fields atomically once configured.
func CompareBrownfieldSpec[SpecType any, ProtoT interface {
	proto.Message
}](
	ctx context.Context,
	desiredKRM *SpecType,
	actualProto ProtoT,
	specFromProto func(mapCtx *direct.MapContext, in ProtoT) *SpecType,
	specToProto func(mapCtx *direct.MapContext, in *SpecType) ProtoT,
	normalize func(ctx context.Context, pb ProtoT) error,
) (*structuredreporting.Diff, *fieldmaskpb.FieldMask, error) {
	mapCtx := &direct.MapContext{}

	// Step 1: actualProto -> actualKRM (Spec_FromProto)
	actualKRM := specFromProto(mapCtx, actualProto)
	if err := mapCtx.Err(); err != nil {
		return nil, nil, err
	}

	// Step 2: Merge Unspecified Fields (MergeUnsetFields)
	// Deep copy desiredKRM via JSON to avoid mutating caller state, then merge unspecified fields from actualKRM.
	var clonedDesiredKRM *SpecType
	if desiredKRM != nil {
		bytes, err := json.Marshal(desiredKRM)
		if err != nil {
			return nil, nil, fmt.Errorf("cloning desiredKRM: %w", err)
		}
		clonedDesiredKRM = new(SpecType)
		if err := json.Unmarshal(bytes, clonedDesiredKRM); err != nil {
			return nil, nil, fmt.Errorf("cloning desiredKRM: %w", err)
		}
	}
	MergeUnsetFields(reflect.ValueOf(clonedDesiredKRM), reflect.ValueOf(actualKRM))

	// Step 3: Convert KRM Specs to Protos (Spec_ToProto)
	desiredProtoMasked := specToProto(mapCtx, clonedDesiredKRM)
	if err := mapCtx.Err(); err != nil {
		return nil, nil, err
	}

	actualProtoMasked := specToProto(mapCtx, actualKRM)
	if err := mapCtx.Err(); err != nil {
		return nil, nil, err
	}

	// Step 4: Normalization & Slice Sorting (normalize & SortRepeatedFields)
	if normalize != nil {
		if err := normalize(ctx, desiredProtoMasked); err != nil {
			return nil, nil, err
		}
		if err := normalize(ctx, actualProtoMasked); err != nil {
			return nil, nil, err
		}
	}
	SortRepeatedFields(proto.Message(desiredProtoMasked).ProtoReflect())
	SortRepeatedFields(proto.Message(actualProtoMasked).ProtoReflect())

	// Step 5: Top-Level Diff & FieldMask Generation (DiffForTopLevelFields)
	return DiffForTopLevelFields(ctx, proto.Message(desiredProtoMasked).ProtoReflect(), proto.Message(actualProtoMasked).ProtoReflect())
}

// CompareBrownfieldSpecAndLabels executes CompareBrownfieldSpec and compares metadata.labels against actualProto labels using the specified labels field name in the proto message.
func CompareBrownfieldSpecAndLabels[SpecType any, ProtoT interface {
	proto.Message
}](
	ctx context.Context,
	u *unstructured.Unstructured,
	desiredKRM *SpecType,
	actualProto ProtoT,
	labelsFieldName string,
	specFromProto func(mapCtx *direct.MapContext, in ProtoT) *SpecType,
	specToProto func(mapCtx *direct.MapContext, in *SpecType) ProtoT,
	normalize func(ctx context.Context, pb ProtoT) error,
) (*structuredreporting.Diff, *fieldmaskpb.FieldMask, error) {
	diff, updateMask, err := CompareBrownfieldSpec(ctx, desiredKRM, actualProto, specFromProto, specToProto, normalize)
	if err != nil {
		return nil, nil, err
	}

	desiredLabels := label.GCPLabels(u)
	actualLabels := extractProtoLabels(actualProto, labelsFieldName)

	if !maps.Equal(actualLabels, desiredLabels) {
		if updateMask == nil {
			updateMask = &fieldmaskpb.FieldMask{}
		}
		updateMask.Paths = append(updateMask.Paths, labelsFieldName)
		if diff == nil {
			diff = &structuredreporting.Diff{}
		}
		diff.AddField(labelsFieldName, actualLabels, desiredLabels)
	}

	return diff, updateMask, nil
}

func extractProtoLabels(msg proto.Message, labelsFieldName string) map[string]string {
	if msg == nil {
		return nil
	}
	valOf := reflect.ValueOf(msg)
	if valOf.Kind() == reflect.Ptr && valOf.IsNil() {
		return nil
	}
	fd := msg.ProtoReflect().Descriptor().Fields().ByName(protoreflect.Name(labelsFieldName))
	if fd == nil || !fd.IsMap() {
		return nil
	}
	val := msg.ProtoReflect().Get(fd).Map()
	labels := make(map[string]string, val.Len())
	val.Range(func(k protoreflect.MapKey, v protoreflect.Value) bool {
		labels[k.String()] = v.String()
		return true
	})
	return labels
}

type SpecDiffResult[ProtoT proto.Message] struct {
	Diff      *structuredreporting.Diff
	FieldMask *fieldmaskpb.FieldMask

	// MergedDesired holds the desired spec merged with omitted fields from the actual/live
	// GCP resource (before normalizeProtoForDiff and list sorting are applied). Callers should
	// send unmerged desired by default when using fine-grained FieldMasks, and only send
	// MergedDesired when the API requires full sub-trees, top-level UpdateMasks (to avoid wiping
	// live sibling fields), or no UpdateMask.
	MergedDesired ProtoT
}

func (r *SpecDiffResult[ProtoT]) Empty() bool {
	return r == nil || r.FieldMask == nil || len(r.FieldMask.GetPaths()) == 0
}

func (r *SpecDiffResult[ProtoT]) HasPathWithPrefix(prefix string) bool {
	if r == nil || r.FieldMask == nil {
		return false
	}
	for _, p := range r.FieldMask.GetPaths() {
		if p == prefix || strings.HasPrefix(p, prefix+".") {
			return true
		}
	}
	return false
}

func (r *SpecDiffResult[ProtoT]) RemovePathWithPrefix(prefixes ...string) {
	if r == nil || r.FieldMask == nil {
		return
	}
	paths := r.FieldMask.GetPaths()
	// Filter paths iteratively per prefix so the inner loop operates on a progressively smaller slice.
	for _, prefix := range prefixes {
		if len(paths) == 0 {
			break
		}
		remaining := make([]string, 0, len(paths))
		for _, p := range paths {
			if p == prefix || strings.HasPrefix(p, prefix+".") {
				continue
			}
			remaining = append(remaining, p)
		}
		paths = remaining
	}
	r.FieldMask.Paths = paths
}

func DiffForFields(ctx context.Context, desired protoreflect.Message, actual protoreflect.Message, fineGrained bool) (*structuredreporting.Diff, *fieldmaskpb.FieldMask, error) {
	diff := &structuredreporting.Diff{
		Controller: k8s.ReconcilerTypeDirect,
	}
	if (desired == nil || !desired.IsValid()) && (actual == nil || !actual.IsValid()) {
		return diff, &fieldmaskpb.FieldMask{}, nil
	}
	if desired == nil || !desired.IsValid() {
		desired = actual.Type().New()
	}
	if actual == nil || !actual.IsValid() {
		actual = desired.Type().New()
	}

	var recurse func(prefix string, desiredParent, actualParent protoreflect.Message)
	recurse = func(prefix string, desiredParent, actualParent protoreflect.Message) {
		fields := actualParent.Descriptor().Fields()
		for i := 0; i < fields.Len(); i++ {
			f := fields.Get(i)
			fieldName := string(f.Name())
			path := fieldName
			if prefix != "" {
				path = prefix + "." + fieldName
			}

			if fineGrained && shouldRecurseIntoFieldForDiff(f, desiredParent, actualParent) {
				dSub := desiredParent.Get(f).Message()
				aSub := actualParent.Get(f).Message()
				recurse(path, dSub, aSub)
			} else {
				fieldDiff := fieldHasChangedAt(ctx, path, desiredParent, actualParent, f)
				if fieldDiff == nil {
					continue
				}
				diff.AddProtoField(fieldDiff.FieldPath, f, valToAny(fieldDiff.ActualValue), valToAny(fieldDiff.DesiredValue))
			}
		}
	}

	recurse("", desired, actual)

	slices.SortFunc(diff.Fields, func(a, b structuredreporting.DiffField) int {
		return strings.Compare(a.ID, b.ID)
	})

	var paths []string
	for _, field := range diff.Fields {
		paths = append(paths, field.ID)
	}

	return diff, &fieldmaskpb.FieldMask{Paths: paths}, nil
}

// shouldRecurseIntoFieldForDiff reports whether fine-grained DiffForFields should descend into
// field's subfields rather than comparing field directly on desiredParent and actualParent.
// Stopping at the field boundary ensures atomic types, mismatched oneof arms, and zero-field
// or one-sided empty sub-messages emit field-level diffs instead of dropping presence or
// recursing across stale arm subfields.
func shouldRecurseIntoFieldForDiff(field protoreflect.FieldDescriptor, desiredParent, actualParent protoreflect.Message) bool {
	if field.Kind() != protoreflect.MessageKind || field.IsList() || field.IsMap() {
		return false
	}
	if field.Message().Fields().Len() == 0 {
		// Zero-field messages (e.g. google.protobuf.Empty) must be compared at field level.
		return false
	}
	dHas := desiredParent.Has(field)
	aHas := actualParent.Has(field)
	if !dHas && !aHas {
		return false
	}
	// When a real oneof arm is set on only one side (branch switched, set, or cleared),
	// emit the arm field path rather than recursing into stale/cleared subfields.
	// TODO: Switching oneof arms emits both the old and new arm names in FieldMask.Paths
	// (consistent with DiffForTopLevelFields). Under AIP-134/AIP-161 FieldMask semantics,
	// listing the cleared arm alongside the active arm should normally be fine (setting the
	// new arm replaces the oneof), though occasionally GCP APIs enforce stricter validation
	// and reject multiple arms of the same oneof in update_mask—if encountered, consider an
	// option to omit the cleared arm.
	if oo := field.ContainingOneof(); oo != nil && !oo.IsSynthetic() && dHas != aHas {
		return false
	}
	// When only one side sets a message with no populated subfields (explicit empty "{}"),
	// compare at field level so "{}" vs. nil produces a diff instead of recursing into zero children.
	if dHas && !aHas && !protoMessageHasSetFields(desiredParent.Get(field).Message()) {
		return false
	}
	if aHas && !dHas && !protoMessageHasSetFields(actualParent.Get(field).Message()) {
		return false
	}
	return shouldRecurse(field, actualParent)
}

func protoMessageHasSetFields(msg protoreflect.Message) bool {
	if msg == nil || !msg.IsValid() {
		return false
	}
	hasFields := false
	msg.Range(func(_ protoreflect.FieldDescriptor, _ protoreflect.Value) bool {
		hasFields = true
		return false
	})
	return hasFields
}

func fieldHasChangedAt(ctx context.Context, fieldPath string, desired protoreflect.Message, actual protoreflect.Message, fd protoreflect.FieldDescriptor) *FieldChange {
	change := &FieldChange{FieldPath: fieldPath}

	actualValue := actual.Get(fd)
	change.ActualValue = actualValue

	desiredValue := desired.Get(fd)
	change.DesiredValue = desiredValue

	foundActual := actual.Has(fd)
	foundDesired := desired.Has(fd)

	if fd != nil && fd.IsMap() {
		aLen := 0
		if actualValue.IsValid() {
			aLen = actualValue.Map().Len()
		}
		dLen := 0
		if desiredValue.IsValid() {
			dLen = desiredValue.Map().Len()
		}
		if aLen == 0 && dLen == 0 {
			return nil
		}
		if aLen != dLen {
			return change
		}
		aMap := actualValue.Map()
		dMap := desiredValue.Map()
		equal := true
		dMap.Range(func(k protoreflect.MapKey, dVal protoreflect.Value) bool {
			if !aMap.Has(k) {
				equal = false
				return false
			}
			aVal := aMap.Get(k)
			if fd.MapValue().Kind() == protoreflect.MessageKind {
				if !proto.Equal(aVal.Message().Interface(), dVal.Message().Interface()) {
					equal = false
					return false
				}
			} else {
				if !aVal.Equal(dVal) {
					equal = false
					return false
				}
			}
			return true
		})
		if equal {
			return nil
		}
		return change
	}

	if fd != nil && fd.IsList() {
		if !foundActual && !foundDesired {
			return nil
		}
		if actualValue.List().Len() == 0 && desiredValue.List().Len() == 0 {
			return nil
		}
		if actualValue.Equal(desiredValue) {
			return nil
		}
		return change
	}

	if !foundActual && !foundDesired {
		return nil
	}
	if foundActual != foundDesired {
		return change
	}

	if actualValue.Equal(desiredValue) {
		return nil
	}

	if fd != nil && fd.Kind() == protoreflect.MessageKind {
		if actualValue.IsValid() && desiredValue.IsValid() {
			if proto.Equal(actualValue.Message().Interface(), desiredValue.Message().Interface()) {
				return nil
			}
		}
	}

	return change
}

// CompareSpecifiedSpec compares desiredKRMSpec against actualProto over KRM-mapped fields
// only (ignoring unmapped and output-only fields on actualProto), without mutating inputs.
//
// Comparison semantics:
//   - Specified vs. omitted fields: Omitted (nil) fields in desiredKRMSpec adopt values from
//     actualProto so unmanaged fields do not produce diffs. Explicitly set fields—including
//     empty lists/maps and chosen oneof selections—are preserved. For struct-valued maps,
//     omitted nested fields are filled per matching key.
//   - List ordering (opts): By default, all lists are ordered—reordering produces a diff, and
//     in matching-length object lists, desired[i] inherits omitted nested fields from actual[i]
//     only if all fields set in desired[i] already match actual[i] (checked before
//     normalizeProtoForDiff). WithSortAllListFields, WithUnorderedListPaths, and
//     WithOrderedListPaths mark lists as unordered, comparing them order-insensitively and
//     keeping populated unordered lists atomic (no per-element merging).
//   - Normalization and diff output: Optional normalizeProtoForDiff canonicalizes cloned diff
//     copies without modifying MergedDesired. Diff and FieldMask report top-level proto fields
//     by default, or subfield paths with WithFineGrained. See SpecDiffResult.MergedDesired for
//     guidance on choosing between unmerged desired and MergedDesired in Update requests.
func CompareSpecifiedSpec[SpecType any, ProtoT interface {
	proto.Message
}](
	ctx context.Context,
	desiredKRMSpec *SpecType,
	actualProto ProtoT,
	specFromProto func(mapCtx *direct.MapContext, in ProtoT) *SpecType,
	specToProto func(mapCtx *direct.MapContext, in *SpecType) ProtoT,
	normalizeProtoForDiff func(ctx context.Context, pb ProtoT) error,
	opts ...CompareOption,
) (*SpecDiffResult[ProtoT], error) {
	cfg := &compareConfig{}
	for _, opt := range opts {
		if opt != nil {
			opt(cfg)
		}
	}
	desc := protoMessageDescriptor(actualProto)
	if err := cfg.validate(desc); err != nil {
		return nil, err
	}

	mapCtx := &direct.MapContext{}

	// Step 1: Convert actualProto -> actualKRMSpec -> actualProtoMasked:
	//   - actualProto -> actualKRMSpec (Spec_FromProto)
	//   - actualKRMSpec -> actualProtoMasked (Spec_ToProto, masking output-only/unmapped fields)
	actualKRMSpec := specFromProto(mapCtx, actualProto)
	if err := mapCtx.Err(); err != nil {
		return nil, err
	}
	actualProtoMasked := specToProto(mapCtx, actualKRMSpec)
	if err := mapCtx.Err(); err != nil {
		return nil, err
	}

	// Step 2: Preserve original input in desiredProto:
	//   - Convert desiredKRMSpec -> desiredProto before merging
	desiredProto := specToProto(mapCtx, desiredKRMSpec)
	if err := mapCtx.Err(); err != nil {
		return nil, err
	}
	if desc == nil {
		if postDesc := protoMessageDescriptor(actualProtoMasked, desiredProto); postDesc != nil {
			if err := cfg.validate(postDesc); err != nil {
				return nil, err
			}
		}
	}

	// Step 3: Build mergedDesiredKRMSpec from desiredKRMSpec and actualKRMSpec:
	//   - Clone desiredKRMSpec -> mergedDesiredKRMSpec
	//   - Merge omitted fields from actualKRMSpec into mergedDesiredKRMSpec:
	//     * WithSortAllListFields -> atomic slices (all lists are unordered)
	//     * Otherwise -> merge inner slice defaults via mergeUnsetFieldsGreenfield (in mixed mode,
	//       unordered lists also get merged here and are restored to atomic in Step 4)
	mergedDesiredKRMSpec, err := cloneKRMSpec(desiredKRMSpec)
	if err != nil {
		return nil, err
	}

	if cfg.hasSortAllListFields {
		mergeUnsetFieldsAtomicSlices(reflect.ValueOf(mergedDesiredKRMSpec), reflect.ValueOf(actualKRMSpec))
	} else {
		// TODO: sliceElemHasNoConflicts inside mergeUnsetFieldsGreenfield runs before
		// normalizeProtoForDiff and without unordered-list path awareness. If an ordered
		// list element omits a sibling field set on actual and has either a non-canonical
		// field (canonicalized only in normalizeProtoForDiff) or a reordered unordered child
		// list (in mixed mode), element matching treats it as a conflict and skips merging
		// that sibling field, causing a steady-state diff; work around per controller by
		// canonicalizing before calling CompareSpecifiedSpec until a post-normalization
		// proto merge is needed.
		mergeUnsetFieldsGreenfield(reflect.ValueOf(mergedDesiredKRMSpec), reflect.ValueOf(actualKRMSpec))
	}

	// Step 4: Build mergedDesiredProto from mergedDesiredKRMSpec and fix up merge conflicts against desiredProto:
	//   - Convert mergedDesiredKRMSpec -> mergedDesiredProto (Spec_ToProto)
	//   - Reset populated unordered lists back to desiredProto (in mixed list mode)
	//   - Keep desiredProto's chosen oneof selections
	mergedDesiredProto := specToProto(mapCtx, mergedDesiredKRMSpec)
	if err := mapCtx.Err(); err != nil {
		return nil, err
	}
	if cfg.hasUnorderedListPaths || cfg.hasOrderedListPaths {
		restoreUnorderedListsToOriginalDesired(protoReflectOrNil(mergedDesiredProto), protoReflectOrNil(desiredProto), "", cfg)
	}
	preserveDesiredOneofs(protoReflectOrNil(desiredProto), protoReflectOrNil(mergedDesiredProto))

	// Step 5: Prepare diff inputs without mutating mergedDesiredProto:
	//   - Clone mergedDesiredProto -> desiredProtoForDiff
	//   - Run optional normalizeProtoForDiff
	//   - Sort configured unordered lists
	var desiredProtoForDiff ProtoT
	if !isNilProto(mergedDesiredProto) {
		desiredProtoForDiff = proto.Clone(mergedDesiredProto).(ProtoT)
	}

	if normalizeProtoForDiff != nil {
		if !isNilProto(desiredProtoForDiff) {
			if err := normalizeProtoForDiff(ctx, desiredProtoForDiff); err != nil {
				return nil, err
			}
		}
		if !isNilProto(actualProtoMasked) {
			if err := normalizeProtoForDiff(ctx, actualProtoMasked); err != nil {
				return nil, err
			}
		}
	}
	if cfg.needsListSorting() {
		sortRepeatedFields(protoReflectOrNil(desiredProtoForDiff), "", cfg)
		sortRepeatedFields(protoReflectOrNil(actualProtoMasked), "", cfg)
	}

	// Step 6: Diff & FieldMask Generation (DiffForFields)
	diff, fieldMask, err := DiffForFields(
		ctx,
		protoReflectOrNil(desiredProtoForDiff),
		protoReflectOrNil(actualProtoMasked),
		cfg.fineGrained,
	)
	if err != nil {
		return nil, err
	}

	return &SpecDiffResult[ProtoT]{
		Diff:          diff,
		FieldMask:     fieldMask,
		MergedDesired: mergedDesiredProto,
	}, nil
}

// CompareSpecifiedSpecAndLabels executes CompareSpecifiedSpec, populates desired GCP labels
// onto MergedDesired, and compares metadata.labels against actualProto's labelsFieldName field.
func CompareSpecifiedSpecAndLabels[SpecType any, ProtoT interface {
	proto.Message
}](
	ctx context.Context,
	u *unstructured.Unstructured,
	desiredKRMSpec *SpecType,
	actualProto ProtoT,
	labelsFieldName string,
	specFromProto func(mapCtx *direct.MapContext, in ProtoT) *SpecType,
	specToProto func(mapCtx *direct.MapContext, in *SpecType) ProtoT,
	normalizeProtoForDiff func(ctx context.Context, pb ProtoT) error,
	opts ...CompareOption,
) (*SpecDiffResult[ProtoT], error) {
	desc := protoMessageDescriptor(actualProto)
	if err := validateProtoLabelsField(desc, labelsFieldName); err != nil {
		return nil, err
	}

	diffRes, err := CompareSpecifiedSpec(ctx, desiredKRMSpec, actualProto, specFromProto, specToProto, normalizeProtoForDiff, opts...)
	if err != nil {
		return nil, err
	}
	if desc == nil {
		if postDesc := protoMessageDescriptor(diffRes.MergedDesired); postDesc != nil {
			if err := validateProtoLabelsField(postDesc, labelsFieldName); err != nil {
				return nil, err
			}
		}
	}

	desiredLabels := label.GCPLabels(u)
	setProtoLabels(diffRes.MergedDesired, labelsFieldName, desiredLabels)
	actualLabels := extractProtoLabels(actualProto, labelsFieldName)
	diffRes.Diff, diffRes.FieldMask = appendLabelDiffIfChanged(diffRes.Diff, diffRes.FieldMask, labelsFieldName, actualLabels, desiredLabels)

	return diffRes, nil
}
