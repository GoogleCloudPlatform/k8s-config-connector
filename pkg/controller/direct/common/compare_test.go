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

package common

import (
	"context"
	"reflect"
	"strings"
	"testing"

	pb "cloud.google.com/go/filestore/apiv1/filestorepb"
	monitoringpb "cloud.google.com/go/monitoring/apiv3/v2/monitoringpb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"

	"github.com/google/go-cmp/cmp"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/testing/protocmp"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/fieldmaskpb"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/util/sets"
)

func protoMapToMap(m protoreflect.Map) map[string]interface{} {
	res := make(map[string]interface{})
	m.Range(func(k protoreflect.MapKey, v protoreflect.Value) bool {
		if mv, ok := v.Interface().(protoreflect.Message); ok {
			res[k.String()] = mv.Interface()
		} else {
			res[k.String()] = v.Interface()
		}
		return true
	})
	return res
}

func protoListToList(l protoreflect.List) []interface{} {
	res := make([]interface{}, l.Len())
	for i := 0; i < l.Len(); i++ {
		v := l.Get(i)
		if m, ok := v.Interface().(protoreflect.Message); ok {
			res[i] = m.Interface()
		} else {
			res[i] = v.Interface()
		}
	}
	return res
}

func TestCompareProtoMessageStructuredDiff(t *testing.T) {
	fooVal, err := structpb.NewValue("foo")
	if err != nil {
		t.Fatal(err)
	}
	barVal, err := structpb.NewValue("bar")
	if err != nil {
		t.Fatal(err)
	}

	descA := &descriptorpb.FieldDescriptorProto{
		Name: stringPtr("field1"),
		Options: &descriptorpb.FieldOptions{
			Deprecated: boolPtr(false),
		},
	}
	descB := &descriptorpb.FieldDescriptorProto{
		Name: stringPtr("field2"),
		Options: &descriptorpb.FieldOptions{
			Deprecated: boolPtr(true),
		},
	}

	tests := []struct {
		name      string
		msgA      proto.Message
		msgB      proto.Message
		wantPaths sets.Set[string]
		wantDiffs []structuredreporting.DiffField
	}{
		{
			name:      "identical",
			msgA:      fooVal,
			msgB:      fooVal,
			wantPaths: sets.Set[string]{},
			wantDiffs: []structuredreporting.DiffField{},
		},
		{
			name:      "identical different memory",
			msgA:      fooVal,
			msgB:      &structpb.Value{Kind: &structpb.Value_StringValue{StringValue: "foo"}},
			wantPaths: sets.Set[string]{},
			wantDiffs: []structuredreporting.DiffField{},
		},
		{
			name:      "descA vs descA",
			msgA:      descA,
			msgB:      descA,
			wantPaths: sets.Set[string]{},
			wantDiffs: []structuredreporting.DiffField{},
		},
		{
			name: "descA vs descA different memory",
			msgA: descA,
			msgB: &descriptorpb.FieldDescriptorProto{
				Name: stringPtr("field1"),
				Options: &descriptorpb.FieldOptions{
					Deprecated: boolPtr(false),
				},
			},
			wantPaths: sets.Set[string]{},
			wantDiffs: []structuredreporting.DiffField{},
		},
		{
			name:      "different string value",
			msgA:      fooVal,
			msgB:      barVal,
			wantPaths: sets.New("string_value"),
			wantDiffs: []structuredreporting.DiffField{
				{ID: "string_value", Old: "bar", New: "foo"},
			},
		},
		{
			name:      "nested message value",
			msgA:      descA,
			msgB:      descB,
			wantPaths: sets.New("name", "options.deprecated"),
			wantDiffs: []structuredreporting.DiffField{
				{
					ID:  "name",
					Old: "field2",
					New: "field1",
				},
				{
					ID:  "options.deprecated",
					Old: true,
					New: false,
				},
			},
		},
		{
			name: "list change",
			msgA: &descriptorpb.DescriptorProto{
				Field: []*descriptorpb.FieldDescriptorProto{descA},
			},
			msgB: &descriptorpb.DescriptorProto{
				Field: []*descriptorpb.FieldDescriptorProto{descB},
			},
			wantPaths: sets.New("field"),
			wantDiffs: []structuredreporting.DiffField{
				{
					ID:  "field",
					Old: []interface{}{descB},
					New: []interface{}{descA},
				},
			},
		},
		{
			name: "list item added",
			msgA: &descriptorpb.DescriptorProto{
				Field: []*descriptorpb.FieldDescriptorProto{descA, descB},
			},
			msgB: &descriptorpb.DescriptorProto{
				Field: []*descriptorpb.FieldDescriptorProto{descA},
			},
			wantPaths: sets.New("field"),
			wantDiffs: []structuredreporting.DiffField{
				{
					ID:  "field",
					Old: []interface{}{descA},
					New: []interface{}{descA, descB},
				},
			},
		},
		{
			name:      "timestamp change",
			msgA:      &timestamppb.Timestamp{Seconds: 100},
			msgB:      &timestamppb.Timestamp{Seconds: 200},
			wantPaths: sets.New("seconds"),
			wantDiffs: []structuredreporting.DiffField{
				{
					ID:  "seconds",
					Old: int64(200),
					New: int64(100),
				},
			},
		},
		{
			name:      "duration change",
			msgA:      &durationpb.Duration{Seconds: 10},
			msgB:      &durationpb.Duration{Seconds: 20},
			wantPaths: sets.New("seconds"),
			wantDiffs: []structuredreporting.DiffField{
				{
					ID:  "seconds",
					Old: int64(20),
					New: int64(10),
				},
			},
		},
		{
			name: "map change",
			msgA: &structpb.Struct{
				Fields: map[string]*structpb.Value{
					"key1": fooVal,
				},
			},
			msgB: &structpb.Struct{
				Fields: map[string]*structpb.Value{
					"key1": barVal,
				},
			},
			wantPaths: sets.New("fields"),
			wantDiffs: []structuredreporting.DiffField{
				{
					ID: "fields",
					Old: map[string]interface{}{
						"key1": barVal,
					},
					New: map[string]interface{}{
						"key1": fooVal,
					},
				},
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			paths, diff, err := CompareProtoMessageStructuredDiff(tc.msgA, tc.msgB, BasicDiff)
			if err != nil {
				t.Fatalf("CompareProtoMessageStructuredDiff() error = %v", err)
			}
			if !paths.Equal(tc.wantPaths) {
				t.Errorf("CompareProtoMessageStructuredDiff() paths = %v, want %v", paths, tc.wantPaths)
			}

			gotDiffs := []structuredreporting.DiffField{}
			if diff != nil {
				gotDiffs = diff.Fields
			}

			if len(gotDiffs) != len(tc.wantDiffs) {
				t.Errorf("CompareProtoMessageStructuredDiff() diffs len = %d, want %d", len(gotDiffs), len(tc.wantDiffs))
			}
			for i, d := range tc.wantDiffs {
				if i >= len(gotDiffs) {
					break
				}
				got := gotDiffs[i]
				if got.ID != d.ID {
					t.Errorf("diff[%d].ID = %q, want %q", i, got.ID, d.ID)
				}

				normalize := func(v interface{}) interface{} {
					if pm, ok := v.(protoreflect.Map); ok {
						return protoMapToMap(pm)
					}
					if pl, ok := v.(protoreflect.List); ok {
						return protoListToList(pl)
					}
					return v
				}

				gotOld := normalize(got.Old)
				gotNew := normalize(got.New)

				if diff := cmp.Diff(d.Old, gotOld, protocmp.Transform()); diff != "" {
					t.Errorf("diff[%d].Old mismatch (-want +got):\n%s", i, diff)
				}
				if diff := cmp.Diff(d.New, gotNew, protocmp.Transform()); diff != "" {
					t.Errorf("diff[%d].New mismatch (-want +got):\n%s", i, diff)
				}
			}
		})
	}
}

func stringPtr(s string) *string {
	return &s
}

func boolPtr(b bool) *bool {
	return &b
}

type sampleKRMNestedSub struct {
	StrVal    *string           `json:"strVal,omitempty"`
	IntVal    *int64            `json:"intVal,omitempty"`
	BoolVal   *bool             `json:"boolVal,omitempty"`
	FloatVal  *float64          `json:"floatVal,omitempty"`
	MapVal    map[string]string `json:"mapVal,omitempty"`
	ListVal   []string          `json:"listVal,omitempty"`
	NonPtrStr string            `json:"nonPtrStr,omitempty"`
	NonPtrInt int64             `json:"nonPtrInt,omitempty"`
}

type sampleKRMSub struct {
	// Nested primitive pointers
	StrVal   *string  `json:"strVal,omitempty"`
	IntVal   *int64   `json:"intVal,omitempty"`
	BoolVal  *bool    `json:"boolVal,omitempty"`
	FloatVal *float64 `json:"floatVal,omitempty"`

	// Deeply nested struct pointer
	NestedSub *sampleKRMNestedSub `json:"nestedSub,omitempty"`

	// Nested maps
	StringMap map[string]string              `json:"stringMap,omitempty"`
	StructMap map[string]*sampleKRMNestedSub `json:"structMap,omitempty"`

	// Nested slices
	StringSlice []string              `json:"stringSlice,omitempty"`
	StructSlice []*sampleKRMNestedSub `json:"structSlice,omitempty"`

	// Non-pointer fields
	NonPtrStr string `json:"nonPtrStr,omitempty"`
	NonPtrInt int64  `json:"nonPtrInt,omitempty"`
}

type sampleKRMSpec struct {
	// Top-level primitive pointers
	StrField   *string  `json:"strField,omitempty"`
	IntField   *int64   `json:"intField,omitempty"`
	BoolField  *bool    `json:"boolField,omitempty"`
	FloatField *float64 `json:"floatField,omitempty"`

	// Top-level struct pointers
	SubStruct *sampleKRMSub `json:"subStruct,omitempty"`

	// Top-level maps
	StringMap map[string]string        `json:"stringMap,omitempty"`
	StructMap map[string]*sampleKRMSub `json:"structMap,omitempty"`

	// Top-level slices
	StringSlice []string        `json:"stringSlice,omitempty"`
	StructSlice []*sampleKRMSub `json:"structSlice,omitempty"`

	// Non-pointer fields
	NonPtrStr string `json:"nonPtrStr,omitempty"`
	NonPtrInt int64  `json:"nonPtrInt,omitempty"`
}

func int64Ptr(i int64) *int64 {
	return &i
}

func float64Ptr(f float64) *float64 {
	return &f
}

func TestMergeUnsetFields_ValidValues(t *testing.T) {
	tests := []struct {
		name    string
		desired *sampleKRMSpec
		actual  *sampleKRMSpec
		want    *sampleKRMSpec
	}{
		{
			name: "primitive pointers: adopts actual if nil, preserves desired if non-nil",
			desired: &sampleKRMSpec{
				StrField: stringPtr("user-specified"),
				// IntField, BoolField, FloatField left nil by user
			},
			actual: &sampleKRMSpec{
				StrField:   stringPtr("gcp-string"),
				IntField:   int64Ptr(42),
				BoolField:  boolPtr(true),
				FloatField: float64Ptr(3.14),
			},
			want: &sampleKRMSpec{
				StrField:   stringPtr("user-specified"), // Preserved user value
				IntField:   int64Ptr(42),                // Adopted actual GCP value
				BoolField:  boolPtr(true),               // Adopted actual GCP value
				FloatField: float64Ptr(3.14),            // Adopted actual GCP value
			},
		},
		{
			name: "nested struct pointers: merges recursively for unspecified subfields",
			desired: &sampleKRMSpec{
				SubStruct: &sampleKRMSub{
					StrVal: stringPtr("user-nested-string"),
					// IntVal, BoolVal, FloatVal left nil by user
				},
			},
			actual: &sampleKRMSpec{
				SubStruct: &sampleKRMSub{
					StrVal:   stringPtr("gcp-nested-string"),
					IntVal:   int64Ptr(100),
					BoolVal:  boolPtr(false),
					FloatVal: float64Ptr(2.718),
				},
			},
			want: &sampleKRMSpec{
				SubStruct: &sampleKRMSub{
					StrVal:   stringPtr("user-nested-string"), // Preserved user value
					IntVal:   int64Ptr(100),                   // Adopted actual GCP value
					BoolVal:  boolPtr(false),                  // Adopted actual GCP value
					FloatVal: float64Ptr(2.718),               // Adopted actual GCP value
				},
			},
		},
		{
			name: "deeply nested structs (3 levels): merges sub-sub-fields",
			desired: &sampleKRMSpec{
				SubStruct: &sampleKRMSub{
					NestedSub: &sampleKRMNestedSub{
						StrVal: stringPtr("user-deep-string"),
						// IntVal, BoolVal left nil
					},
				},
			},
			actual: &sampleKRMSpec{
				SubStruct: &sampleKRMSub{
					NestedSub: &sampleKRMNestedSub{
						StrVal:  stringPtr("gcp-deep-string"),
						IntVal:  int64Ptr(999),
						BoolVal: boolPtr(true),
					},
				},
			},
			want: &sampleKRMSpec{
				SubStruct: &sampleKRMSub{
					NestedSub: &sampleKRMNestedSub{
						StrVal:  stringPtr("user-deep-string"), // Preserved user value
						IntVal:  int64Ptr(999),                 // Adopted actual GCP value
						BoolVal: boolPtr(true),                 // Adopted actual GCP value
					},
				},
			},
		},
		{
			name:    "maps: adopts actual map if desired map is nil",
			desired: &sampleKRMSpec{
				// StringMap left nil
			},
			actual: &sampleKRMSpec{
				StringMap: map[string]string{"env": "prod"},
			},
			want: &sampleKRMSpec{
				StringMap: map[string]string{"env": "prod"}, // Adopted actual map
			},
		},
		{
			name: "slices: adopts actual slice if desired is nil, preserves if non-nil",
			desired: &sampleKRMSpec{
				StringSlice: []string{"user-item"},
				// StructSlice left nil
			},
			actual: &sampleKRMSpec{
				StringSlice: []string{"gcp-item-1", "gcp-item-2"},
				StructSlice: []*sampleKRMSub{{StrVal: stringPtr("gcp-sub")}},
			},
			want: &sampleKRMSpec{
				StringSlice: []string{"user-item"},                           // Preserved user slice
				StructSlice: []*sampleKRMSub{{StrVal: stringPtr("gcp-sub")}}, // Adopted actual slice
			},
		},
		{
			name: "non-pointer primitive fields: remain untouched",
			desired: &sampleKRMSpec{
				NonPtrStr: "user-value",
				// NonPtrInt left zero-value 0
			},
			actual: &sampleKRMSpec{
				NonPtrStr: "gcp-value",
				NonPtrInt: 999,
			},
			want: &sampleKRMSpec{
				NonPtrStr: "user-value", // Preserved user non-pointer value
				NonPtrInt: 0,            // Zero-value left untouched (not overwritten)
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			MergeUnsetFields(reflect.ValueOf(tc.desired), reflect.ValueOf(tc.actual))
			if diff := cmp.Diff(tc.want, tc.desired); diff != "" {
				t.Errorf("mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestMergeUnsetFields_InvalidValues(t *testing.T) {
	t.Run("handles invalid reflect values safely without panic", func(t *testing.T) {
		// Verify that invalid/zero reflect.Value inputs hit the top guard clause
		// (if !desired.IsValid() || !actual.IsValid() { return }) and return safely.
		MergeUnsetFields(reflect.Value{}, reflect.Value{})
	})
}

func TestSortRepeatedFields_ValidValues(t *testing.T) {
	tests := []struct {
		name  string
		input proto.Message
		want  proto.Message
	}{
		{
			name: "sorts primitive list in structpb.ListValue",
			input: func() proto.Message {
				list, err := structpb.NewList([]interface{}{"banana", "apple", "cherry"})
				if err != nil {
					t.Fatal(err)
				}
				return list
			}(),
			want: func() proto.Message {
				list, err := structpb.NewList([]interface{}{"apple", "banana", "cherry"})
				if err != nil {
					t.Fatal(err)
				}
				return list
			}(),
		},
		{
			name: "sorts repeated proto messages inside message",
			input: &descriptorpb.FileDescriptorProto{
				MessageType: []*descriptorpb.DescriptorProto{
					{Name: stringPtr("Zebra")},
					{Name: stringPtr("Alpha")},
				},
			},
			want: &descriptorpb.FileDescriptorProto{
				MessageType: []*descriptorpb.DescriptorProto{
					{Name: stringPtr("Alpha")},
					{Name: stringPtr("Zebra")},
				},
			},
		},
		{
			name: "traverses map values with nested messages across multiple unsorted map keys",
			input: func() proto.Message {
				m, err := structpb.NewStruct(map[string]interface{}{
					"z_config": map[string]interface{}{
						"items": []interface{}{"b", "a"},
					},
					"a_config": map[string]interface{}{
						"items": []interface{}{"y", "x", "z"},
					},
				})
				if err != nil {
					t.Fatal(err)
				}
				return m
			}(),
			want: func() proto.Message {
				m, err := structpb.NewStruct(map[string]interface{}{
					"z_config": map[string]interface{}{
						"items": []interface{}{"a", "b"},
					},
					"a_config": map[string]interface{}{
						"items": []interface{}{"x", "y", "z"},
					},
				})
				if err != nil {
					t.Fatal(err)
				}
				return m
			}(),
		},
		{
			name: "sorts nested lists inside elements of a list",
			input: &descriptorpb.FileDescriptorProto{
				MessageType: []*descriptorpb.DescriptorProto{
					{
						Name: stringPtr("Zebra"),
						Field: []*descriptorpb.FieldDescriptorProto{
							{Name: stringPtr("z_field_2")},
							{Name: stringPtr("z_field_1")},
						},
					},
					{
						Name: stringPtr("Alpha"),
						Field: []*descriptorpb.FieldDescriptorProto{
							{Name: stringPtr("a_field_2")},
							{Name: stringPtr("a_field_1")},
						},
					},
				},
			},
			want: &descriptorpb.FileDescriptorProto{
				MessageType: []*descriptorpb.DescriptorProto{
					{
						Name: stringPtr("Alpha"),
						Field: []*descriptorpb.FieldDescriptorProto{
							{Name: stringPtr("a_field_1")},
							{Name: stringPtr("a_field_2")},
						},
					},
					{
						Name: stringPtr("Zebra"),
						Field: []*descriptorpb.FieldDescriptorProto{
							{Name: stringPtr("z_field_1")},
							{Name: stringPtr("z_field_2")},
						},
					},
				},
			},
		},
		{
			name: "sorts nested lists inside a single-element list",
			input: &descriptorpb.FileDescriptorProto{
				MessageType: []*descriptorpb.DescriptorProto{
					{
						Name: stringPtr("Single"),
						Field: []*descriptorpb.FieldDescriptorProto{
							{Name: stringPtr("b_field")},
							{Name: stringPtr("a_field")},
						},
					},
				},
			},
			want: &descriptorpb.FileDescriptorProto{
				MessageType: []*descriptorpb.DescriptorProto{
					{
						Name: stringPtr("Single"),
						Field: []*descriptorpb.FieldDescriptorProto{
							{Name: stringPtr("a_field")},
							{Name: stringPtr("b_field")},
						},
					},
				},
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			SortRepeatedFields(tc.input.ProtoReflect())
			if diff := cmp.Diff(tc.want, tc.input, protocmp.Transform()); diff != "" {
				t.Errorf("mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestSortRepeatedFields_InvalidValues(t *testing.T) {
	t.Run("handles nil message safely without panic", func(t *testing.T) {
		// Verify that nil protoreflect.Message hits the guard clause (if msg == nil || !msg.IsValid()) and returns safely.
		SortRepeatedFields(nil)
	})
}

// TestCompareBrownfieldSpec tests the 5-step brownfield reconciliation workflow.
// We use *descriptorpb.FileDescriptorProto as the test ProtoT message because it is a standard
// library proto.Message with a rich variety of fields (primitives, top-level slices, sub-messages, booleans, and options)
// to exercise reflection, merging, normalization, and fieldmask generation hermetically.
func TestCompareBrownfieldSpec(t *testing.T) {
	// specFromProto maps from GCP live state (*descriptorpb.FileDescriptorProto) to KRM spec (*sampleKRMSpec):
	//   - in.Name                        -> res.StrField
	//   - in.GetPackage()                -> res.NonPtrStr
	//   - in.Options.Deprecated          -> res.BoolField
	//   - in.Service[0].Name             -> res.SubStruct.StrVal
	//   - in.MessageType[i].GetName()    -> res.StringSlice[i] (top-level repeated slice entry)
	//   - in.Options.UninterpretedOption -> res.StringMap
	specFromProto := func(mapCtx *direct.MapContext, in *descriptorpb.FileDescriptorProto) *sampleKRMSpec {
		if in == nil {
			return nil
		}
		res := &sampleKRMSpec{
			StrField:  in.Name,
			NonPtrStr: in.GetPackage(),
		}
		if in.Options != nil && in.Options.Deprecated != nil {
			val := *in.Options.Deprecated
			res.BoolField = &val
		}
		if len(in.Service) > 0 {
			res.SubStruct = &sampleKRMSub{
				StrVal: in.Service[0].Name,
			}
		}
		if len(in.MessageType) > 0 {
			for _, m := range in.MessageType {
				res.StringSlice = append(res.StringSlice, m.GetName())
			}
		}
		if in.Options != nil && len(in.Options.UninterpretedOption) > 0 {
			res.StringMap = make(map[string]string)
			for _, opt := range in.Options.UninterpretedOption {
				if len(opt.Name) > 0 {
					key := opt.Name[0].GetNamePart()
					val := string(opt.GetStringValue())
					res.StringMap[key] = val
				}
			}
		}
		return res
	}

	// specToProto maps from KRM spec (*sampleKRMSpec) to GCP desired state (*descriptorpb.FileDescriptorProto):
	//   - in.StrField                    -> res.Name
	//   - in.NonPtrStr                   -> res.Package
	//   - in.BoolField                   -> res.Options.Deprecated
	//   - in.SubStruct.StrVal            -> res.Service[0].Name
	//   - in.StringSlice[i]              -> res.MessageType[i].Name (top-level repeated slice entry)
	//   - in.StringMap                   -> res.Options.UninterpretedOption
	specToProto := func(mapCtx *direct.MapContext, in *sampleKRMSpec) *descriptorpb.FileDescriptorProto {
		if in == nil {
			return nil
		}
		res := &descriptorpb.FileDescriptorProto{
			Name:    in.StrField,
			Package: stringPtr(in.NonPtrStr),
		}
		if in.SubStruct != nil && in.SubStruct.StrVal != nil {
			res.Service = []*descriptorpb.ServiceDescriptorProto{
				{Name: in.SubStruct.StrVal},
			}
		}
		if len(in.StringSlice) > 0 {
			for _, s := range in.StringSlice {
				res.MessageType = append(res.MessageType, &descriptorpb.DescriptorProto{
					Name: stringPtr(s),
				})
			}
		}
		if in.BoolField != nil || len(in.StringMap) > 0 {
			res.Options = &descriptorpb.FileOptions{}
			if in.BoolField != nil {
				res.Options.Deprecated = in.BoolField
			}
			for k, v := range in.StringMap {
				res.Options.UninterpretedOption = append(res.Options.UninterpretedOption, &descriptorpb.UninterpretedOption{
					Name: []*descriptorpb.UninterpretedOption_NamePart{
						{NamePart: stringPtr(k)},
					},
					StringValue: []byte(v),
				})
			}
		}
		return res
	}

	tests := []struct {
		name               string
		desiredKRM         *sampleKRMSpec
		actualProto        *descriptorpb.FileDescriptorProto
		specFromProtoErr   bool
		normalize          func(ctx context.Context, pb *descriptorpb.FileDescriptorProto) error
		wantHasDiff        bool
		wantFieldMaskPaths sets.Set[string]
		wantErr            bool
	}{
		{
			name: "unspecified KRM fields adopt live GCP state across primitive, nested struct, map, and top-level slice fields (no diff)",
			desiredKRM: &sampleKRMSpec{
				StrField:  stringPtr("my-resource"),
				NonPtrStr: "non-ptr-value",
				// SubStruct, StringMap, StringSlice left nil by user
			},
			actualProto: &descriptorpb.FileDescriptorProto{
				Name:    stringPtr("my-resource"),   // maps to StrField
				Package: stringPtr("non-ptr-value"), // maps to NonPtrStr
				Service: []*descriptorpb.ServiceDescriptorProto{
					{Name: stringPtr("gcp-service-name")}, // maps to SubStruct.StrVal
				},
				MessageType: []*descriptorpb.DescriptorProto{
					{Name: stringPtr("Alpha")}, // maps to StringSlice (top-level repeated slice)
					{Name: stringPtr("Zebra")},
				},
				Options: &descriptorpb.FileOptions{
					Deprecated: boolPtr(true), // maps to BoolField
					UninterpretedOption: []*descriptorpb.UninterpretedOption{
						{
							Name: []*descriptorpb.UninterpretedOption_NamePart{
								{NamePart: stringPtr("env")}, // maps to StringMap["env"]
							},
							StringValue: []byte("prod"),
						},
					},
				},
			},
			normalize:          nil, // SortRepeatedFields runs automatically in CompareBrownfieldSpec Step 4
			wantHasDiff:        false,
			wantFieldMaskPaths: sets.New[string](),
		},
		{
			name: "user updates nested struct field in KRM, producing a diff on that field",
			desiredKRM: &sampleKRMSpec{
				StrField: stringPtr("my-resource"),
				SubStruct: &sampleKRMSub{
					StrVal: stringPtr("user-updated-service-name"), // Changed from live GCP state ("old-gcp-service-name")
				},
			},
			actualProto: &descriptorpb.FileDescriptorProto{
				Name: stringPtr("my-resource"), // maps to StrField (unchanged)
				Service: []*descriptorpb.ServiceDescriptorProto{
					{Name: stringPtr("old-gcp-service-name")}, // maps to SubStruct.StrVal (differs: "old-gcp-service-name" vs "user-updated-service-name")
				},
			},
			normalize:          nil, // Callers pass nil when no custom normalization is needed
			wantHasDiff:        true,
			wantFieldMaskPaths: sets.New("service"),
		},
		{
			name: "normalize hook normalizes specific field values (e.g. lowercasing strings), preventing false diffs",
			desiredKRM: &sampleKRMSpec{
				StrField: stringPtr("MY-RESOURCE-NAME"), // Upper-case in KRM
			},
			actualProto: &descriptorpb.FileDescriptorProto{
				Name: stringPtr("my-resource-name"), // maps to StrField (lowercased during normalize hook)
			},
			normalize: func(ctx context.Context, pb *descriptorpb.FileDescriptorProto) error {
				// Normalize hook active: lowercases field values in desired and actual proto to handle case-insensitivity
				if pb.Name != nil {
					lower := strings.ToLower(*pb.Name)
					pb.Name = &lower
				}
				return nil
			},
			wantHasDiff:        false,
			wantFieldMaskPaths: sets.New[string](),
		},
		{
			name: "automatically sorts top-level slice entries when desired KRM slice order differs from actual GCP proto order (no diff)",
			desiredKRM: &sampleKRMSpec{
				StrField:    stringPtr("my-resource"),
				StringSlice: []string{"Zebra", "Alpha"}, // Unsorted order in KRM
			},
			actualProto: &descriptorpb.FileDescriptorProto{
				Name: stringPtr("my-resource"), // maps to StrField
				MessageType: []*descriptorpb.DescriptorProto{ // maps to StringSlice (top-level repeated slice)
					{Name: stringPtr("Alpha")},
					{Name: stringPtr("Zebra")},
				},
			},
			normalize:          nil, // CompareBrownfieldSpec automatically sorts repeated fields without needing a custom normalize func
			wantHasDiff:        false,
			wantFieldMaskPaths: sets.New[string](),
		},
		{
			name: "specFromProto error is reported cleanly",
			desiredKRM: &sampleKRMSpec{
				StrField: stringPtr("my-resource"),
			},
			actualProto: &descriptorpb.FileDescriptorProto{
				Name: stringPtr("my-resource"), // maps to StrField
			},
			specFromProtoErr: true,
			normalize:        nil,
			wantErr:          true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			fromProto := func(mapCtx *direct.MapContext, in *descriptorpb.FileDescriptorProto) *sampleKRMSpec {
				if tc.specFromProtoErr {
					mapCtx.Errorf("simulated specFromProto mapping failure")
					return nil
				}
				return specFromProto(mapCtx, in)
			}

			toProto := func(mapCtx *direct.MapContext, in *sampleKRMSpec) *descriptorpb.FileDescriptorProto {
				return specToProto(mapCtx, in)
			}

			diff, fieldMask, err := CompareBrownfieldSpec(
				t.Context(),
				tc.desiredKRM,
				tc.actualProto,
				fromProto,
				toProto,
				tc.normalize,
			)

			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got nil")
				}
				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if tc.wantHasDiff {
				if diff == nil || !diff.HasDiff() {
					t.Errorf("expected diff, got no diff")
				}
			} else {
				if diff != nil && diff.HasDiff() {
					t.Errorf("expected no diff, got diff:\n%+v", diff)
				}
			}

			if fieldMask == nil {
				t.Fatalf("expected non-nil fieldMask")
			}

			if tc.wantFieldMaskPaths != nil {
				paths := sets.New(fieldMask.GetPaths()...)
				if !paths.Equal(tc.wantFieldMaskPaths) {
					t.Errorf("fieldmask paths mismatch: want %v, got %v", tc.wantFieldMaskPaths, paths)
				}
			}
		})
	}
}

type dummySpec struct {
	Description string `json:"description,omitempty"`
}

func TestCompareBrownfieldSpecAndLabels(t *testing.T) {
	specFromProto := func(mapCtx *direct.MapContext, in *pb.Instance) *dummySpec {
		if in == nil {
			return nil
		}
		return &dummySpec{Description: in.Description}
	}

	specToProto := func(mapCtx *direct.MapContext, in *dummySpec) *pb.Instance {
		if in == nil {
			return nil
		}
		return &pb.Instance{Description: in.Description}
	}

	tests := []struct {
		name               string
		desiredKRM         *dummySpec
		unstructuredLabels map[string]string
		actualProto        *pb.Instance
		wantFieldMaskPaths sets.Set[string]
	}{
		{
			name: "no spec change and no label change",
			desiredKRM: &dummySpec{
				Description: "hello",
			},
			unstructuredLabels: map[string]string{
				"env": "prod",
			},
			actualProto: &pb.Instance{
				Description: "hello",
				Labels: map[string]string{
					"env":             "prod",
					"managed-by-cnrm": "true",
				},
			},
			wantFieldMaskPaths: sets.New[string](),
		},
		{
			name: "spec change only",
			desiredKRM: &dummySpec{
				Description: "new description",
			},
			unstructuredLabels: map[string]string{
				"env": "prod",
			},
			actualProto: &pb.Instance{
				Description: "old description",
				Labels: map[string]string{
					"env":             "prod",
					"managed-by-cnrm": "true",
				},
			},
			wantFieldMaskPaths: sets.New("description"),
		},
		{
			name: "label change only",
			desiredKRM: &dummySpec{
				Description: "hello",
			},
			unstructuredLabels: map[string]string{
				"env": "staging",
			},
			actualProto: &pb.Instance{
				Description: "hello",
				Labels: map[string]string{
					"env":             "prod",
					"managed-by-cnrm": "true",
				},
			},
			wantFieldMaskPaths: sets.New("labels"),
		},
		{
			name: "both spec and label changes",
			desiredKRM: &dummySpec{
				Description: "new description",
			},
			unstructuredLabels: map[string]string{
				"env": "staging",
			},
			actualProto: &pb.Instance{
				Description: "old description",
				Labels: map[string]string{
					"env":             "prod",
					"managed-by-cnrm": "true",
				},
			},
			wantFieldMaskPaths: sets.New("description", "labels"),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			u := &unstructured.Unstructured{}
			u.SetLabels(tc.unstructuredLabels)

			diff, fieldMask, err := CompareBrownfieldSpecAndLabels(
				t.Context(),
				u,
				tc.desiredKRM,
				tc.actualProto,
				"labels",
				specFromProto,
				specToProto,
				nil,
			)

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if len(tc.wantFieldMaskPaths) > 0 {
				if diff == nil || !diff.HasDiff() {
					t.Errorf("expected diff, got no diff")
				}
			} else {
				if diff != nil && diff.HasDiff() {
					t.Errorf("expected no diff, got diff:\n%+v", diff)
				}
			}

			if fieldMask == nil {
				t.Fatalf("expected non-nil fieldMask")
			}

			paths := sets.New(fieldMask.GetPaths()...)
			if !paths.Equal(tc.wantFieldMaskPaths) {
				t.Errorf("fieldmask paths mismatch: want %v, got %v", tc.wantFieldMaskPaths, paths)
			}
		})
	}
}

func TestCompareBrownfieldSpecAndUserLabels(t *testing.T) {
	specFromProto := func(mapCtx *direct.MapContext, in *monitoringpb.AlertPolicy) *dummySpec {
		if in == nil {
			return nil
		}
		return &dummySpec{Description: in.DisplayName}
	}

	specToProto := func(mapCtx *direct.MapContext, in *dummySpec) *monitoringpb.AlertPolicy {
		if in == nil {
			return nil
		}
		return &monitoringpb.AlertPolicy{DisplayName: in.Description}
	}

	tests := []struct {
		name               string
		desiredKRM         *dummySpec
		unstructuredLabels map[string]string
		actualProto        *monitoringpb.AlertPolicy
		wantFieldMaskPaths sets.Set[string]
	}{
		{
			name: "no spec change and no label change",
			desiredKRM: &dummySpec{
				Description: "hello",
			},
			unstructuredLabels: map[string]string{
				"env": "prod",
			},
			actualProto: &monitoringpb.AlertPolicy{
				DisplayName: "hello",
				UserLabels: map[string]string{
					"env":             "prod",
					"managed-by-cnrm": "true",
				},
			},
			wantFieldMaskPaths: sets.New[string](),
		},
		{
			name: "user_labels change only",
			desiredKRM: &dummySpec{
				Description: "hello",
			},
			unstructuredLabels: map[string]string{
				"env": "staging",
			},
			actualProto: &monitoringpb.AlertPolicy{
				DisplayName: "hello",
				UserLabels: map[string]string{
					"env":             "prod",
					"managed-by-cnrm": "true",
				},
			},
			wantFieldMaskPaths: sets.New("user_labels"),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			u := &unstructured.Unstructured{}
			u.SetLabels(tc.unstructuredLabels)

			diff, fieldMask, err := CompareBrownfieldSpecAndLabels(
				t.Context(),
				u,
				tc.desiredKRM,
				tc.actualProto,
				"user_labels",
				specFromProto,
				specToProto,
				nil,
			)

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if len(tc.wantFieldMaskPaths) > 0 {
				if diff == nil || !diff.HasDiff() {
					t.Errorf("expected diff, got no diff")
				}
			} else {
				if diff != nil && diff.HasDiff() {
					t.Errorf("expected no diff, got diff:\n%+v", diff)
				}
			}

			if fieldMask == nil {
				t.Fatalf("expected non-nil fieldMask")
			}

			paths := sets.New(fieldMask.GetPaths()...)
			if !paths.Equal(tc.wantFieldMaskPaths) {
				t.Errorf("fieldmask paths mismatch: want %v, got %v", tc.wantFieldMaskPaths, paths)
			}
		})
	}
}

func TestSpecDiffResult_HasPathWithPrefix(t *testing.T) {
	tests := []struct {
		name     string
		res      *SpecDiffResult[proto.Message]
		prefix   string
		expected bool
	}{
		{
			name:     "nil receiver",
			res:      nil,
			prefix:   "foo",
			expected: false,
		},
		{
			name:     "nil fieldmask",
			res:      &SpecDiffResult[proto.Message]{},
			prefix:   "foo",
			expected: false,
		},
		{
			name: "exact match",
			res: &SpecDiffResult[proto.Message]{
				FieldMask: &fieldmaskpb.FieldMask{Paths: []string{"management"}},
			},
			prefix:   "management",
			expected: true,
		},
		{
			name: "subfield prefix match",
			res: &SpecDiffResult[proto.Message]{
				FieldMask: &fieldmaskpb.FieldMask{Paths: []string{"autoscaling.min_node_count"}},
			},
			prefix:   "autoscaling",
			expected: true,
		},
		{
			name: "nested subfield prefix match",
			res: &SpecDiffResult[proto.Message]{
				FieldMask: &fieldmaskpb.FieldMask{Paths: []string{"config.linux_node_config.swap_config.enabled"}},
			},
			prefix:   "config.linux_node_config",
			expected: true,
		},
		{
			name: "partial word match does not match without dot",
			res: &SpecDiffResult[proto.Message]{
				FieldMask: &fieldmaskpb.FieldMask{Paths: []string{"config.tags", "config.tag_keys"}},
			},
			prefix:   "config.tag",
			expected: false,
		},
		{
			name: "unrelated path does not match",
			res: &SpecDiffResult[proto.Message]{
				FieldMask: &fieldmaskpb.FieldMask{Paths: []string{"config.labels"}},
			},
			prefix:   "network_config",
			expected: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := tc.res.HasPathWithPrefix(tc.prefix)
			if got != tc.expected {
				t.Errorf("HasPathWithPrefix(%q) = %v, want %v", tc.prefix, got, tc.expected)
			}
		})
	}
}

func TestSpecDiffResult_RemovePathWithPrefix(t *testing.T) {
	t.Run("nil receiver does not panic", func(t *testing.T) {
		var res *SpecDiffResult[proto.Message]
		res.RemovePathWithPrefix("foo")
	})

	t.Run("nil fieldmask does not panic", func(t *testing.T) {
		res := &SpecDiffResult[proto.Message]{}
		res.RemovePathWithPrefix("foo")
	})

	t.Run("removes matching exact and subfield paths", func(t *testing.T) {
		res := &SpecDiffResult[proto.Message]{
			FieldMask: &fieldmaskpb.FieldMask{
				Paths: []string{
					"management",
					"autoscaling.min_node_count",
					"autoscaling.max_node_count",
					"config.tags",
					"config.taints",
				},
			},
		}

		res.RemovePathWithPrefix("autoscaling")
		if res.HasPathWithPrefix("autoscaling") {
			t.Errorf("expected autoscaling paths to be removed, remaining: %v", res.FieldMask.GetPaths())
		}
		if !res.HasPathWithPrefix("management") || !res.HasPathWithPrefix("config.tags") || !res.HasPathWithPrefix("config.taints") {
			t.Errorf("unrelated paths should remain, got %v", res.FieldMask.GetPaths())
		}
	})

	t.Run("does not remove partial word non-subfield match", func(t *testing.T) {
		res := &SpecDiffResult[proto.Message]{
			FieldMask: &fieldmaskpb.FieldMask{
				Paths: []string{
					"config.tags",
					"config.tag_keys",
				},
			},
		}

		res.RemovePathWithPrefix("config.tag")
		if len(res.FieldMask.GetPaths()) != 2 {
			t.Errorf("expected no paths removed for partial word match, got %v", res.FieldMask.GetPaths())
		}
	})

	t.Run("removes multiple prefixes and updates Empty", func(t *testing.T) {
		res := &SpecDiffResult[proto.Message]{
			FieldMask: &fieldmaskpb.FieldMask{
				Paths: []string{
					"config.tags",
					"config.taints",
					"config.labels",
				},
			},
		}

		res.RemovePathWithPrefix("config.tags", "config.taints")
		if res.HasPathWithPrefix("config.tags") || res.HasPathWithPrefix("config.taints") {
			t.Errorf("expected config.tags and config.taints removed, got %v", res.FieldMask.GetPaths())
		}
		if !res.HasPathWithPrefix("config.labels") {
			t.Errorf("expected config.labels to remain")
		}
		if res.Empty() {
			t.Errorf("expected res.Empty() == false")
		}

		res.RemovePathWithPrefix("config.labels")
		if !res.Empty() {
			t.Errorf("expected res.Empty() == true after removing all paths, got %v", res.FieldMask.GetPaths())
		}
	})
}

func TestCompareProtoMessage_IgnoresOutputOnlyInRepeatedMessages(t *testing.T) {
	desired := &pb.Instance{
		FileShares: []*pb.FileShareConfig{
			{
				Name:       "vol1",
				CapacityGb: 1024,
				NfsExportOptions: []*pb.NfsExportOptions{
					{
						IpRanges:   []string{"10.0.0.0/24"},
						AccessMode: pb.NfsExportOptions_READ_WRITE,
					},
				},
			},
		},
		Networks: []*pb.NetworkConfig{
			{
				Network: "default",
				Modes:   []pb.NetworkConfig_AddressMode{pb.NetworkConfig_MODE_IPV4},
			},
		},
	}

	// IpAddresses on NetworkConfig is annotated OUTPUT_ONLY in filestore.proto.
	actual := &pb.Instance{
		FileShares: []*pb.FileShareConfig{
			{
				Name:       "vol1",
				CapacityGb: 1024,
				NfsExportOptions: []*pb.NfsExportOptions{
					{
						IpRanges:   []string{"10.0.0.0/24"},
						AccessMode: pb.NfsExportOptions_READ_WRITE,
					},
				},
			},
		},
		Networks: []*pb.NetworkConfig{
			{
				Network:     "default",
				Modes:       []pb.NetworkConfig_AddressMode{pb.NetworkConfig_MODE_IPV4},
				IpAddresses: []string{"10.128.0.2"},
			},
		},
	}

	paths, err := CompareProtoMessage(desired, actual, BasicDiff)
	if err != nil {
		t.Fatalf("CompareProtoMessage() unexpected error: %v", err)
	}
	if len(paths) != 0 {
		t.Errorf("CompareProtoMessage() returned unexpected diff paths for OUTPUT_ONLY field in repeated message: %v", paths)
	}
}

type specifiedListElem struct {
	Name        *string           `json:"name,omitempty"`
	DefaultVal  *int64            `json:"defaultVal,omitempty"`
	InnerList   []string          `json:"innerList,omitempty"`
	ResourceRef *specifiedTestRef `json:"resourceRef,omitempty"`
}

type specifiedTestRef struct {
	Name      string `json:"name,omitempty"`
	Namespace string `json:"namespace,omitempty"`
	External  string `json:"external,omitempty"`
}

type specifiedMapElem struct {
	Val        *string `json:"val,omitempty"`
	DefaultVal *int64  `json:"defaultVal,omitempty"`
}

type specifiedTestSpec struct {
	Name        *string                      `json:"name,omitempty"`
	Description *string                      `json:"description,omitempty"`
	Sub         *sampleKRMSub                `json:"sub,omitempty"`
	StringSlice []string                     `json:"stringSlice,omitempty"`
	StringMap   map[string]string            `json:"stringMap,omitempty"`
	StructMap   map[string]*specifiedMapElem `json:"structMap,omitempty"`
	OrderedList []specifiedListElem          `json:"orderedList,omitempty"`
	OtherList   []specifiedListElem          `json:"otherList,omitempty"`
	OneofStr    *string                      `json:"oneofStr,omitempty"`
	OneofBool   *bool                        `json:"oneofBool,omitempty"`
}

func specifiedTestSpecFromProto(mapCtx *direct.MapContext, in *descriptorpb.FileDescriptorProto) *specifiedTestSpec {
	if in == nil {
		return nil
	}
	out := &specifiedTestSpec{
		Name:        in.Name,
		Description: in.Package,
	}
	if len(in.Dependency) > 0 {
		out.StringSlice = append([]string(nil), in.Dependency...)
	}
	for _, svc := range in.Service {
		elem := specifiedListElem{
			Name: svc.Name,
		}
		if svc.Options != nil && svc.Options.Deprecated != nil {
			if *svc.Options.Deprecated {
				v := int64(100)
				elem.DefaultVal = &v
			}
		}
		for _, m := range svc.Method {
			elem.InnerList = append(elem.InnerList, m.GetName())
			if m.InputType != nil {
				elem.ResourceRef = &specifiedTestRef{External: *m.InputType}
			}
		}
		out.OrderedList = append(out.OrderedList, elem)
	}
	for _, msg := range in.MessageType {
		elem := specifiedListElem{
			Name: msg.Name,
		}
		if msg.Options != nil && msg.Options.Deprecated != nil && *msg.Options.Deprecated {
			v := int64(200)
			elem.DefaultVal = &v
		}
		out.OtherList = append(out.OtherList, elem)
	}
	if in.Options != nil {
		if in.Options.GoPackage != nil || in.Options.JavaPackage != nil {
			out.Sub = &sampleKRMSub{
				StrVal: in.Options.GoPackage,
				IntVal: func() *int64 {
					if in.Options.JavaPackage == nil {
						return nil
					}
					v := int64(len(*in.Options.JavaPackage))
					return &v
				}(),
			}
		}
		for _, opt := range in.Options.UninterpretedOption {
			if len(opt.Name) == 0 {
				continue
			}
			k := opt.Name[0].GetNamePart()
			if strings.HasPrefix(k, "map.") {
				if out.StructMap == nil {
					out.StructMap = map[string]*specifiedMapElem{}
				}
				entry := &specifiedMapElem{Val: stringPtr(string(opt.GetStringValue()))}
				if opt.PositiveIntValue != nil {
					v := int64(*opt.PositiveIntValue)
					entry.DefaultVal = &v
				}
				out.StructMap[strings.TrimPrefix(k, "map.")] = entry
			} else {
				if out.StringMap == nil {
					out.StringMap = map[string]string{}
				}
				out.StringMap[k] = string(opt.GetStringValue())
			}
		}
	}
	return out
}

func specifiedTestSpecToProto(mapCtx *direct.MapContext, in *specifiedTestSpec) *descriptorpb.FileDescriptorProto {
	if in == nil {
		return nil
	}
	out := &descriptorpb.FileDescriptorProto{
		Name:       in.Name,
		Package:    in.Description,
		Dependency: append([]string(nil), in.StringSlice...),
	}
	for _, elem := range in.OrderedList {
		svc := &descriptorpb.ServiceDescriptorProto{
			Name: elem.Name,
		}
		if elem.DefaultVal != nil && *elem.DefaultVal == 100 {
			svc.Options = &descriptorpb.ServiceOptions{Deprecated: boolPtr(true)}
		}
		for _, mName := range elem.InnerList {
			svc.Method = append(svc.Method, &descriptorpb.MethodDescriptorProto{
				Name: stringPtr(mName),
			})
		}
		if elem.ResourceRef != nil && elem.ResourceRef.External != "" {
			if len(svc.Method) == 0 {
				svc.Method = append(svc.Method, &descriptorpb.MethodDescriptorProto{})
			}
			svc.Method[0].InputType = stringPtr(elem.ResourceRef.External)
		}
		out.Service = append(out.Service, svc)
	}
	for _, elem := range in.OtherList {
		msg := &descriptorpb.DescriptorProto{
			Name: elem.Name,
		}
		if elem.DefaultVal != nil && *elem.DefaultVal == 200 {
			msg.Options = &descriptorpb.MessageOptions{Deprecated: boolPtr(true)}
		}
		out.MessageType = append(out.MessageType, msg)
	}
	if in.Sub != nil || len(in.StringMap) > 0 || len(in.StructMap) > 0 {
		out.Options = &descriptorpb.FileOptions{}
		if in.Sub != nil {
			out.Options.GoPackage = in.Sub.StrVal
			if in.Sub.IntVal != nil {
				s := strings.Repeat("x", int(*in.Sub.IntVal))
				out.Options.JavaPackage = &s
			}
		}
		for k, v := range in.StringMap {
			out.Options.UninterpretedOption = append(out.Options.UninterpretedOption, &descriptorpb.UninterpretedOption{
				Name:        []*descriptorpb.UninterpretedOption_NamePart{{NamePart: stringPtr(k)}},
				StringValue: []byte(v),
			})
		}
		for k, v := range in.StructMap {
			opt := &descriptorpb.UninterpretedOption{
				Name:        []*descriptorpb.UninterpretedOption_NamePart{{NamePart: stringPtr("map." + k)}},
				StringValue: []byte(direct.ValueOf(v.Val)),
			}
			if v.DefaultVal != nil {
				u := uint64(*v.DefaultVal)
				opt.PositiveIntValue = &u
			}
			out.Options.UninterpretedOption = append(out.Options.UninterpretedOption, opt)
		}
	}
	return out
}

func TestCompareSpecifiedSpec_ListOrderingOptions(t *testing.T) {
	ctx := context.Background()

	t.Run("default preserves list order and produces diff on reordered list", func(t *testing.T) {
		desired := &specifiedTestSpec{
			StringSlice: []string{"b", "a"},
		}
		actual := &descriptorpb.FileDescriptorProto{
			Dependency: []string{"a", "b"},
		}
		res, err := CompareSpecifiedSpec(ctx, desired, actual, specifiedTestSpecFromProto, specifiedTestSpecToProto, nil)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if res.Empty() {
			t.Fatalf("expected diff when list order differs by default")
		}
		if diff := cmp.Diff([]string{"dependency"}, res.FieldMask.GetPaths()); diff != "" {
			t.Errorf("FieldMask.Paths mismatch (-want +got):\n%s", diff)
		}
	})

	t.Run("WithFineGrained produces subfield paths", func(t *testing.T) {
		desired := &specifiedTestSpec{
			Sub: &sampleKRMSub{StrVal: stringPtr("new-pkg")},
		}
		actual := &descriptorpb.FileDescriptorProto{
			Options: &descriptorpb.FileOptions{
				GoPackage:   stringPtr("old-pkg"),
				JavaPackage: stringPtr("abcd"),
			},
		}
		res, err := CompareSpecifiedSpec(ctx, desired, actual, specifiedTestSpecFromProto, specifiedTestSpecToProto, nil, WithFineGrained())
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if diff := cmp.Diff([]string{"options.go_package"}, res.FieldMask.GetPaths()); diff != "" {
			t.Errorf("FieldMask.Paths mismatch (-want +got):\n%s", diff)
		}
		if res.MergedDesired.GetOptions().GetJavaPackage() != "xxxx" {
			t.Errorf("expected MergedDesired to preserve unmanaged java_package, got %q", res.MergedDesired.GetOptions().GetJavaPackage())
		}
	})

	t.Run("WithSortAllListFields ignores order, keeps MergedDesired order, and keeps slices atomic", func(t *testing.T) {
		desired := &specifiedTestSpec{
			OrderedList: []specifiedListElem{
				{Name: stringPtr("svc-b")},
				{Name: stringPtr("svc-a")},
			},
		}
		actual := &descriptorpb.FileDescriptorProto{
			Service: []*descriptorpb.ServiceDescriptorProto{
				{Name: stringPtr("svc-a")},
				{Name: stringPtr("svc-b")},
			},
		}
		res, err := CompareSpecifiedSpec(ctx, desired, actual, specifiedTestSpecFromProto, specifiedTestSpecToProto, nil, WithSortAllListFields())
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !res.Empty() {
			t.Fatalf("expected no diff with WithSortAllListFields, got %v", res.FieldMask.GetPaths())
		}
		// MergedDesired must preserve original KRM slice order.
		if got := res.MergedDesired.GetService()[0].GetName(); got != "svc-b" {
			t.Errorf("expected MergedDesired.Service[0].Name == %q, got %q", "svc-b", got)
		}

		// WithSortAllListFields also keeps slice elements atomic (no inner default merge).
		desiredWithDefaultOmitted := &specifiedTestSpec{
			OrderedList: []specifiedListElem{{Name: stringPtr("svc-a")}},
		}
		actualWithDefault := &descriptorpb.FileDescriptorProto{
			Service: []*descriptorpb.ServiceDescriptorProto{
				{Name: stringPtr("svc-a"), Options: &descriptorpb.ServiceOptions{Deprecated: boolPtr(true)}},
			},
		}
		res2, err := CompareSpecifiedSpec(ctx, desiredWithDefaultOmitted, actualWithDefault, specifiedTestSpecFromProto, specifiedTestSpecToProto, nil, WithSortAllListFields())
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if res2.Empty() {
			t.Fatalf("expected diff when slice elements are atomic under WithSortAllListFields")
		}
	})

	t.Run("WithUnorderedListPaths sorts nested unordered path inside ordered outer list", func(t *testing.T) {
		desired := &specifiedTestSpec{
			// Outer "service" stays ordered, while nested "service.method" is unordered.
			OrderedList: []specifiedListElem{
				{Name: stringPtr("svc-a"), InnerList: []string{"m2", "m1"}},
			},
			// OtherList ("message_type") stays ordered: reordering produces a diff.
			OtherList: []specifiedListElem{
				{Name: stringPtr("msg-b")},
				{Name: stringPtr("msg-a")},
			},
		}
		actual := &descriptorpb.FileDescriptorProto{
			Service: []*descriptorpb.ServiceDescriptorProto{
				{
					Name: stringPtr("svc-a"),
					Method: []*descriptorpb.MethodDescriptorProto{
						{Name: stringPtr("m1")},
						{Name: stringPtr("m2")},
					},
				},
			},
			MessageType: []*descriptorpb.DescriptorProto{
				{Name: stringPtr("msg-a")},
				{Name: stringPtr("msg-b")},
			},
		}
		res, err := CompareSpecifiedSpec(ctx, desired, actual, specifiedTestSpecFromProto, specifiedTestSpecToProto, nil, WithUnorderedListPaths("service.method"))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if diff := cmp.Diff([]string{"message_type"}, res.FieldMask.GetPaths()); diff != "" {
			t.Errorf("expected only message_type diff, got (-want +got):\n%s", diff)
		}
		// InnerList original order is preserved on MergedDesired.
		if got := res.MergedDesired.GetService()[0].GetMethod()[0].GetName(); got != "m2" {
			t.Errorf("expected MergedDesired inner list order preserved (m2), got %q", got)
		}
	})

	t.Run("WithUnorderedListPaths merges ordered list defaults while keeping unordered list atomic", func(t *testing.T) {
		desired := &specifiedTestSpec{
			OrderedList: []specifiedListElem{
				{Name: stringPtr("svc-a")}, // ordered -> merges omitted DefaultVal=100
			},
			OtherList: []specifiedListElem{
				{Name: stringPtr("msg-a")}, // unordered -> stays atomic, DefaultVal=200 NOT merged
			},
		}
		actual := &descriptorpb.FileDescriptorProto{
			Service: []*descriptorpb.ServiceDescriptorProto{
				{Name: stringPtr("svc-a"), Options: &descriptorpb.ServiceOptions{Deprecated: boolPtr(true)}},
			},
			MessageType: []*descriptorpb.DescriptorProto{
				{Name: stringPtr("msg-a"), Options: &descriptorpb.MessageOptions{Deprecated: boolPtr(true)}},
			},
		}
		res, err := CompareSpecifiedSpec(ctx, desired, actual, specifiedTestSpecFromProto, specifiedTestSpecToProto, nil, WithUnorderedListPaths("message_type"))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if diff := cmp.Diff([]string{"message_type"}, res.FieldMask.GetPaths()); diff != "" {
			t.Errorf("expected only message_type diff, got (-want +got):\n%s", diff)
		}
	})

	t.Run("WithOrderedListPaths keeps specified path ordered and sorts all others", func(t *testing.T) {
		desired := &specifiedTestSpec{
			OrderedList: []specifiedListElem{
				{Name: stringPtr("svc-a")}, // omitted DefaultVal=100 should merge
			},
			OtherList: []specifiedListElem{
				{Name: stringPtr("msg-b")},
				{Name: stringPtr("msg-a")},
			},
		}
		actual := &descriptorpb.FileDescriptorProto{
			Service: []*descriptorpb.ServiceDescriptorProto{
				{Name: stringPtr("svc-a"), Options: &descriptorpb.ServiceOptions{Deprecated: boolPtr(true)}},
			},
			MessageType: []*descriptorpb.DescriptorProto{
				{Name: stringPtr("msg-a")},
				{Name: stringPtr("msg-b")},
			},
		}
		res, err := CompareSpecifiedSpec(ctx, desired, actual, specifiedTestSpecFromProto, specifiedTestSpecToProto, nil, WithOrderedListPaths("service"))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !res.Empty() {
			t.Fatalf("expected no diff when service merges defaults and message_type sorts, got %v", res.FieldMask.GetPaths())
		}
		if got := res.MergedDesired.GetMessageType()[0].GetName(); got != "msg-b" {
			t.Errorf("expected MergedDesired.MessageType[0].Name == %q, got %q", "msg-b", got)
		}
	})

	t.Run("WithOrderedListPaths keeps unordered path atomic when mixed", func(t *testing.T) {
		desired := &specifiedTestSpec{
			OrderedList: []specifiedListElem{
				{Name: stringPtr("svc-a")}, // ordered -> merges DefaultVal=100
			},
			OtherList: []specifiedListElem{
				{Name: stringPtr("msg-a")}, // unordered -> stays atomic, DefaultVal=200 NOT merged
			},
		}
		actual := &descriptorpb.FileDescriptorProto{
			Service: []*descriptorpb.ServiceDescriptorProto{
				{Name: stringPtr("svc-a"), Options: &descriptorpb.ServiceOptions{Deprecated: boolPtr(true)}},
			},
			MessageType: []*descriptorpb.DescriptorProto{
				{Name: stringPtr("msg-a"), Options: &descriptorpb.MessageOptions{Deprecated: boolPtr(true)}},
			},
		}
		res, err := CompareSpecifiedSpec(ctx, desired, actual, specifiedTestSpecFromProto, specifiedTestSpecToProto, nil, WithOrderedListPaths("service"))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if diff := cmp.Diff([]string{"message_type"}, res.FieldMask.GetPaths()); diff != "" {
			t.Errorf("expected only message_type diff, got (-want +got):\n%s", diff)
		}
	})

	t.Run("mutually exclusive and invalid CompareOptions return errors", func(t *testing.T) {
		desired := &specifiedTestSpec{}
		actual := &descriptorpb.FileDescriptorProto{}
		invalidOpts := [][]CompareOption{
			{WithSortAllListFields(), WithUnorderedListPaths("dependency")},
			{WithSortAllListFields(), WithOrderedListPaths("dependency")},
			{WithUnorderedListPaths("dependency"), WithOrderedListPaths("service")},
			{WithUnorderedListPaths("")},
			{WithOrderedListPaths("")},
		}
		for _, opts := range invalidOpts {
			if _, err := CompareSpecifiedSpec(ctx, desired, actual, specifiedTestSpecFromProto, specifiedTestSpecToProto, nil, opts...); err == nil {
				t.Errorf("expected validation error for options %+v, got nil", opts)
			}
		}
	})
}

func TestCompareSpecifiedSpec_MergingAndEdgeCases(t *testing.T) {
	ctx := context.Background()

	t.Run("preserves explicit non-nil empty slice and map instead of overwriting with actual", func(t *testing.T) {
		desired := &specifiedTestSpec{
			StringSlice: []string{},
			StringMap:   map[string]string{},
		}
		actual := &descriptorpb.FileDescriptorProto{
			Dependency: []string{"dep-a"},
			Options: &descriptorpb.FileOptions{
				UninterpretedOption: []*descriptorpb.UninterpretedOption{
					{Name: []*descriptorpb.UninterpretedOption_NamePart{{NamePart: stringPtr("k")}}, StringValue: []byte("v")},
				},
			},
		}
		res, err := CompareSpecifiedSpec(ctx, desired, actual, specifiedTestSpecFromProto, specifiedTestSpecToProto, nil)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		gotPaths := sets.New(res.FieldMask.GetPaths()...)
		wantPaths := sets.New("dependency", "options")
		if !gotPaths.Equal(wantPaths) {
			t.Errorf("expected paths %v, got %v", wantPaths, gotPaths)
		}
	})

	t.Run("merges omitted defaults in struct-valued maps regardless of list sorting option", func(t *testing.T) {
		desired := &specifiedTestSpec{
			StructMap: map[string]*specifiedMapElem{
				"k1": {Val: stringPtr("v1")}, // DefaultVal omitted
			},
		}
		v := uint64(42)
		actual := &descriptorpb.FileDescriptorProto{
			Options: &descriptorpb.FileOptions{
				UninterpretedOption: []*descriptorpb.UninterpretedOption{
					{
						Name:             []*descriptorpb.UninterpretedOption_NamePart{{NamePart: stringPtr("map.k1")}},
						StringValue:      []byte("v1"),
						PositiveIntValue: &v,
					},
				},
			},
		}
		res, err := CompareSpecifiedSpec(ctx, desired, actual, specifiedTestSpecFromProto, specifiedTestSpecToProto, nil, WithSortAllListFields())
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !res.Empty() {
			t.Fatalf("expected no diff when struct map entry adopts omitted default, got %v", res.FieldMask.GetPaths())
		}
	})

	t.Run("treats KRM Ref structs as atomic leaves using External in ordered slice conflict check", func(t *testing.T) {
		desired := &specifiedTestSpec{
			OrderedList: []specifiedListElem{
				{
					Name: stringPtr("svc-a"),
					ResourceRef: &specifiedTestRef{
						Name:      "my-ref",
						Namespace: "ns",
						External:  "projects/p/topics/t",
					},
				},
			},
		}
		actual := &descriptorpb.FileDescriptorProto{
			Service: []*descriptorpb.ServiceDescriptorProto{
				{
					Name:    stringPtr("svc-a"),
					Options: &descriptorpb.ServiceOptions{Deprecated: boolPtr(true)},
					Method: []*descriptorpb.MethodDescriptorProto{
						{InputType: stringPtr("projects/p/topics/t")},
					},
				},
			},
		}
		res, err := CompareSpecifiedSpec(ctx, desired, actual, specifiedTestSpecFromProto, specifiedTestSpecToProto, nil)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !res.Empty() {
			t.Fatalf("expected no diff when KRM Ref External matches, got %v", res.FieldMask.GetPaths())
		}
	})

	t.Run("preserves desired protobuf oneof selection when actual has sibling branch set", func(t *testing.T) {
		fromProto := func(_ *direct.MapContext, in *structpb.Value) *specifiedTestSpec {
			if in == nil {
				return nil
			}
			out := &specifiedTestSpec{}
			switch k := in.GetKind().(type) {
			case *structpb.Value_StringValue:
				out.OneofStr = &k.StringValue
			case *structpb.Value_BoolValue:
				out.OneofBool = &k.BoolValue
			}
			return out
		}
		toProto := func(_ *direct.MapContext, in *specifiedTestSpec) *structpb.Value {
			if in == nil {
				return nil
			}
			out := &structpb.Value{}
			if in.OneofStr != nil {
				out.Kind = &structpb.Value_StringValue{StringValue: *in.OneofStr}
			}
			// Assign OneofBool after OneofStr so merged sibling OneofBool would overwrite OneofStr without preserveDesiredOneofs.
			if in.OneofBool != nil {
				out.Kind = &structpb.Value_BoolValue{BoolValue: *in.OneofBool}
			}
			return out
		}
		desired := &specifiedTestSpec{OneofStr: stringPtr("chosen")}
		actual := structpb.NewBoolValue(true)

		res, err := CompareSpecifiedSpec(ctx, desired, actual, fromProto, toProto, nil)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if res.MergedDesired.GetStringValue() != "chosen" {
			t.Fatalf("expected MergedDesired to preserve StringValue=%q, got %v", "chosen", res.MergedDesired.GetKind())
		}
		gotPaths := sets.New(res.FieldMask.GetPaths()...)
		wantPaths := sets.New("bool_value", "string_value")
		if !gotPaths.Equal(wantPaths) {
			t.Errorf("expected paths %v, got %v", wantPaths, gotPaths)
		}
	})

	t.Run("safely handles typed-nil protos without panicking or calling normalize on nil", func(t *testing.T) {
		normalizeCalls := 0
		normalize := func(_ context.Context, pb *descriptorpb.FileDescriptorProto) error {
			normalizeCalls++
			_ = *pb.Name // would panic if called with nil pb
			return nil
		}
		var nilActual *descriptorpb.FileDescriptorProto
		res, err := CompareSpecifiedSpec(ctx, (*specifiedTestSpec)(nil), nilActual, specifiedTestSpecFromProto, specifiedTestSpecToProto, normalize)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !res.Empty() || normalizeCalls != 0 {
			t.Errorf("expected empty result and 0 normalize calls, got empty=%v calls=%d", res.Empty(), normalizeCalls)
		}
	})
}

func TestCompareSpecifiedSpecAndLabels(t *testing.T) {
	ctx := context.Background()

	fromProto := func(_ *direct.MapContext, in *pb.Instance) *specifiedTestSpec {
		if in == nil {
			return nil
		}
		return &specifiedTestSpec{Description: direct.LazyPtr(in.GetDescription())}
	}
	toProto := func(_ *direct.MapContext, in *specifiedTestSpec) *pb.Instance {
		if in == nil {
			return nil
		}
		return &pb.Instance{Description: direct.ValueOf(in.Description)}
	}

	u := &unstructured.Unstructured{}
	u.SetLabels(map[string]string{
		"env":                        "prod",
		"cnrm.cloud.google.com/skip": "ignored",
	})

	desired := &specifiedTestSpec{Description: stringPtr("my-inst")}
	actual := &pb.Instance{
		Description: "my-inst",
		Labels:      map[string]string{"env": "dev", "managed-by-cnrm": "true"},
	}

	res, err := CompareSpecifiedSpecAndLabels(ctx, u, desired, actual, "labels", fromProto, toProto, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if diff := cmp.Diff([]string{"labels"}, res.FieldMask.GetPaths()); diff != "" {
		t.Errorf("FieldMask.Paths mismatch (-want +got):\n%s", diff)
	}
	wantLabels := map[string]string{"env": "prod", "managed-by-cnrm": "true"}
	if diff := cmp.Diff(wantLabels, res.MergedDesired.GetLabels()); diff != "" {
		t.Errorf("MergedDesired.Labels mismatch (-want +got):\n%s", diff)
	}
}
