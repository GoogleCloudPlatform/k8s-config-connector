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

	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/google/go-cmp/cmp"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

var serviceDescriptor = (&descriptorpb.ServiceDescriptorProto{}).ProtoReflect().Descriptor()

func leafPaths(leaves []probeLeaf) []string {
	var out []string
	for _, l := range leaves {
		out = append(out, l.path+" -> "+l.krmPath)
	}
	return out
}

func TestProbeLeaves(t *testing.T) {
	spec := reflect.TypeFor[testServiceSpec]()
	status := reflect.TypeFor[testServiceObservedState]()

	// Only the leaves the KRM type exposes are probed.
	got := leafPaths(probeLeaves(serviceDescriptor, ".method", spec, "spec", nil))
	want := []string{
		".method[].name -> spec.method[].name",
		".method[].input_type -> spec.method[].inputType",
		".method[].output_type -> spec.method[].outputType",
		".method[].client_streaming -> spec.method[].clientStreaming",
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("spec leaves under .method (-want +got):\n%s", diff)
	}
	got = leafPaths(probeLeaves(serviceDescriptor, ".method", status, "status.observedState", nil))
	if diff := cmp.Diff([]string{".method[].server_streaming -> status.observedState.method[].serverStreaming"}, got); diff != "" {
		t.Errorf("status leaves under .method (-want +got):\n%s", diff)
	}
	// skip prunes sub-paths.
	got = leafPaths(probeLeaves(serviceDescriptor, ".method", spec, "spec", func(p string) bool { return p == ".method[].client_streaming" }))
	if len(got) != 3 {
		t.Errorf("leaves with skip = %v, want 3", got)
	}
	// A path the KRM type does not expose, or that does not exist, has no leaves.
	if got := probeLeaves(serviceDescriptor, ".method[].options", spec, "spec", nil); len(got) != 0 {
		t.Errorf("leaves under unexposed path = %v", leafPaths(got))
	}
	if got := probeLeaves(serviceDescriptor, ".nope", spec, "spec", nil); len(got) != 0 {
		t.Errorf("leaves under unknown path = %v", leafPaths(got))
	}
}

func probeServiceSpec(m testServiceMapper, filter func(*descriptorpb.ServiceDescriptorProto), path string) probeResult {
	leaves := probeLeaves(serviceDescriptor, path, reflect.TypeFor[testServiceSpec](), "spec", nil)
	if len(leaves) != 1 {
		panic("want exactly one leaf at " + path)
	}
	return runProbe(&descriptorpb.ServiceDescriptorProto{}, m.specFromProto, m.specToProto, filter, leaves[0])
}

func TestRunProbe(t *testing.T) {
	t.Run("round-trips", func(t *testing.T) {
		if r := probeServiceSpec(testServiceMapper{}, nil, ".method[].client_streaming"); r.outcome != probeRoundTrips {
			t.Errorf("outcome = %s (%s), want ok", r.outcome, r.detail)
		}
	})
	t.Run("dropped", func(t *testing.T) {
		r := probeServiceSpec(testServiceMapper{dropClientStreaming: true}, nil, ".method[].client_streaming")
		if r.outcome != probeDropped || r.detail != "set to true, absent after round-trip" {
			t.Errorf("got %s (%s), want DROPPED", r.outcome, r.detail)
		}
	})
	t.Run("skipped when the filter clears the field", func(t *testing.T) {
		filter := func(in *descriptorpb.ServiceDescriptorProto) {
			for _, m := range in.Method {
				m.ClientStreaming = nil
			}
		}
		if r := probeServiceSpec(testServiceMapper{dropClientStreaming: true}, filter, ".method[].client_streaming"); r.outcome != probeSkipped {
			t.Errorf("outcome = %s (%s), want skipped", r.outcome, r.detail)
		}
	})

	leaf := probeLeaves(serviceDescriptor, ".method[].name", reflect.TypeFor[testServiceSpec](), "spec", nil)[0]
	m := testServiceMapper{}
	for _, tc := range []struct {
		name       string
		toProto    func(*direct.MapContext, *testServiceSpec) *descriptorpb.ServiceDescriptorProto
		outcome    probeOutcome
		wantDetail string
	}{
		{"changed", func(ctx *direct.MapContext, in *testServiceSpec) *descriptorpb.ServiceDescriptorProto {
			out := m.specToProto(ctx, in)
			out.Method[0].Name = proto.String(strings.ToUpper(out.Method[0].GetName()))
			return out
		}, probeChanged, `set to "kcc-probe", got "KCC-PROBE" after round-trip`},
		{"nil result", func(*direct.MapContext, *testServiceSpec) *descriptorpb.ServiceDescriptorProto { return nil }, probeDropped, "ToProto returned nil"},
		{"mapping error", func(ctx *direct.MapContext, in *testServiceSpec) *descriptorpb.ServiceDescriptorProto {
			ctx.Errorf("boom")
			return nil
		}, probeError, "ToProto: boom"},
		{"panic", func(*direct.MapContext, *testServiceSpec) *descriptorpb.ServiceDescriptorProto { panic("kaboom") }, probeError, "panic: kaboom"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := runProbe(&descriptorpb.ServiceDescriptorProto{}, m.specFromProto, tc.toProto, nil, leaf)
			if r.outcome != tc.outcome || r.detail != tc.wantDetail {
				t.Errorf("got %s (%s), want %s (%s)", r.outcome, r.detail, tc.outcome, tc.wantDetail)
			}
		})
	}
}

func TestProbeValues(t *testing.T) {
	// Map entries and oneofs.
	md := (&structpb.Struct{}).ProtoReflect().Descriptor()
	steps, ok := resolveProtoPath(md, ".fields[].string_value")
	if !ok {
		t.Fatalf("resolveProtoPath failed")
	}
	msg := &structpb.Struct{}
	if err := setProbeLeaf(msg.ProtoReflect(), steps); err != nil {
		t.Fatalf("setProbeLeaf: %v", err)
	}
	if got := msg.GetFields()[probeMapKeyString].GetStringValue(); got != probeString {
		t.Errorf("map value = %q, want %q", got, probeString)
	}
	if v, ok := readProbeLeaf(msg.ProtoReflect(), steps); !ok || v.String() != probeString {
		t.Errorf("readProbeLeaf = %v, %v", v, ok)
	}

	// Well-known types are set as single values.
	d := &durationpb.Duration{}
	if err := fillProbeMessage(d.ProtoReflect()); err != nil || d.GetSeconds() != 3600 {
		t.Errorf("Duration = %v, %v", d, err)
	}
	ts := &timestamppb.Timestamp{}
	if err := fillProbeMessage(ts.ProtoReflect()); err != nil || ts.GetSeconds() != 1700000000 {
		t.Errorf("Timestamp = %v, %v", ts, err)
	}
	s := &structpb.Struct{}
	if err := fillProbeMessage(s.ProtoReflect()); err != nil || s.GetFields()[probeMapKeyString].GetStringValue() != probeString {
		t.Errorf("Struct = %v, %v", s, err)
	}
	if err := fillProbeMessage((&structpb.Value{}).ProtoReflect()); err == nil {
		t.Errorf("google.protobuf.Value: want an error")
	}

	// Enums use their first non-zero value.
	enumField := (&descriptorpb.FieldDescriptorProto{}).ProtoReflect().Descriptor().Fields().ByName("label")
	if v, err := probeScalar(enumField); err != nil || v.Enum() != 1 {
		t.Errorf("probeScalar(enum) = %v, %v", v, err)
	}
}

func TestDescribeProbes(t *testing.T) {
	m := testServiceMapper{dropClientStreaming: true}
	sides := []probeSide{{
		name:    "spec",
		mappers: funcName(m.specFromProto) + "/" + funcName(m.specToProto),
		roots:   []krmRoot{{reflect.TypeFor[testServiceSpec](), "spec"}},
		runProbe: func(leaf probeLeaf) probeResult {
			return runProbe(&descriptorpb.ServiceDescriptorProto{}, m.specFromProto, m.specToProto, nil, leaf)
		},
	}}
	got := strings.Join(describeProbes(serviceDescriptor, ".method", sides, nil, ""), "\n")
	for _, want := range []string{
		`set each of the 4 KRM-exposed leaf field(s) under ".method" alone`,
		"1 of 4 not preserved by the mapper",
		"DROPPED .method[].client_streaming (KRM spec.method[].clientStreaming): set to true, absent after round-trip",
		"testServiceMapper.specFromProto",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("describeProbes output missing %q:\n%s", want, got)
		}
	}

	ok := testServiceMapper{}
	sides[0].runProbe = func(leaf probeLeaf) probeResult {
		return runProbe(&descriptorpb.ServiceDescriptorProto{}, ok.specFromProto, ok.specToProto, nil, leaf)
	}
	got = strings.Join(describeProbes(serviceDescriptor, ".method[].client_streaming", sides, nil, "stale"), "\n")
	if !strings.Contains(got, "all 1 round-trip; stale") {
		t.Errorf("describeProbes output for a mapped field:\n%s", got)
	}
	// Skipped probes prove nothing, so they must not clear the mapper.
	sides[0].runProbe = func(leaf probeLeaf) probeResult {
		return probeResult{leaf: leaf, outcome: probeSkipped}
	}
	got = strings.Join(describeProbes(serviceDescriptor, ".method[].client_streaming", sides, nil, "stale"), "\n")
	if !strings.Contains(got, "none of the 1 could be probed; check the mapper by hand") || strings.Contains(got, "stale") {
		t.Errorf("describeProbes output when every probe is skipped:\n%s", got)
	}
	got = strings.Join(describeProbes(serviceDescriptor, ".method[].options", sides, nil, ""), "\n")
	if !strings.Contains(got, `no KRM-exposed leaf field found under ".method[].options"`) {
		t.Errorf("describeProbes output for an unexposed field:\n%s", got)
	}
}
