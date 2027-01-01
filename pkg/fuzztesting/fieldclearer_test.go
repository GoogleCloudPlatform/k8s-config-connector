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
	"testing"

	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/test/fuzz"
	"github.com/google/go-cmp/cmp"
	"google.golang.org/protobuf/encoding/prototext"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/testing/protocmp"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/known/structpb"
	"k8s.io/apimachinery/pkg/util/sets"
)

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

// TestFieldClearerMatchesClearFields: unless a target is nested under an
// ignored path, the clearer behaves exactly like fuzz.ClearFields.
func TestFieldClearerMatchesClearFields(t *testing.T) {
	targets := sets.New(".method[].name", ".options.deprecated")
	ignoreSets := []sets.Set[string]{
		sets.New(".name"),
		sets.New(".method[].options", ".options.features"),
		sets.New(".method[].server_streaming", ".options.uninterpreted_option"),
		sets.New(".options.uninterpreted_option[].name", ".method[].options.features"),
	}
	for seed := int64(0); seed < 200; seed++ {
		orig := &descriptorpb.ServiceDescriptorProto{}
		fuzz.FillWithRandom(t, rand.New(rand.NewSource(seed)), orig)
		for _, ignore := range ignoreSets {
			want := proto.Clone(orig)
			fuzz.Visit("", want.ProtoReflect(), nil, &fuzz.ClearFields{Paths: ignore})
			got := proto.Clone(orig)
			newFieldClearer(targets, ignore).Clear(got.ProtoReflect())
			if diff := cmp.Diff(want, got, protocmp.Transform()); diff != "" {
				t.Fatalf("seed %d, ignore %v: diff from fuzz.ClearFields (-want +got):\n%s", seed, sets.List(ignore), diff)
			}
		}
	}
}
