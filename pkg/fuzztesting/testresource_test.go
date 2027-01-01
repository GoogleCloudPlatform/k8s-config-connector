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
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"google.golang.org/protobuf/types/descriptorpb"
	"k8s.io/apimachinery/pkg/util/sets"
)

// The unit tests use descriptorpb.ServiceDescriptorProto as a stand-in for a
// GCP resource proto, with hand-written KRM types and mappers:
//
//	ServiceDescriptorProto            KRM
//	  name                            (identity, not in KRM)
//	  method[]                        spec.method[]
//	    name, input_type, output_type spec.method[].name/inputType/outputType
//	    client_streaming              spec.method[].clientStreaming
//	    server_streaming              status.observedState.method[].serverStreaming
//	    options                       (not in KRM)
//	  options
//	    deprecated                    spec.options.deprecated
//	    features, uninterpreted_option (not in KRM)
//
// so ".method" is a repeated message whose sub-fields are split between spec
// and status: FuzzStatus must fuzz server_streaming but not its siblings.

type testServiceSpec struct {
	Method  []testMethodSpec    `json:"method,omitempty"`
	Options *testServiceOptions `json:"options,omitempty"`
}

type testMethodSpec struct {
	Name            *string `json:"name,omitempty"`
	InputType       *string `json:"inputType,omitempty"`
	OutputType      *string `json:"outputType,omitempty"`
	ClientStreaming *bool   `json:"clientStreaming,omitempty"`
}

type testServiceOptions struct {
	Deprecated *bool `json:"deprecated,omitempty"`
}

type testServiceObservedState struct {
	Method []testMethodObservedState `json:"method,omitempty"`
}

type testMethodObservedState struct {
	ServerStreaming *bool `json:"serverStreaming,omitempty"`
}

// testServiceMapper maps the test resource; its fields inject mapper bugs.
type testServiceMapper struct {
	// dropClientStreaming makes the spec mapper silently drop the KRM-exposed
	// spec.method[].clientStreaming.
	dropClientStreaming bool
	// dropServerStreaming makes the status mapper silently drop the
	// KRM-exposed status.observedState.method[].serverStreaming.
	dropServerStreaming bool
}

func (m testServiceMapper) specFromProto(_ *direct.MapContext, in *descriptorpb.ServiceDescriptorProto) *testServiceSpec {
	if in == nil {
		return nil
	}
	out := &testServiceSpec{}
	for _, method := range in.GetMethod() {
		krm := testMethodSpec{Name: method.Name, InputType: method.InputType, OutputType: method.OutputType}
		if !m.dropClientStreaming {
			krm.ClientStreaming = method.ClientStreaming
		}
		out.Method = append(out.Method, krm)
	}
	if in.Options != nil {
		out.Options = &testServiceOptions{Deprecated: in.Options.Deprecated}
	}
	return out
}

func (m testServiceMapper) specToProto(_ *direct.MapContext, in *testServiceSpec) *descriptorpb.ServiceDescriptorProto {
	if in == nil {
		return nil
	}
	out := &descriptorpb.ServiceDescriptorProto{}
	for _, method := range in.Method {
		out.Method = append(out.Method, &descriptorpb.MethodDescriptorProto{
			Name: method.Name, InputType: method.InputType, OutputType: method.OutputType, ClientStreaming: method.ClientStreaming,
		})
	}
	if in.Options != nil {
		out.Options = &descriptorpb.ServiceOptions{Deprecated: in.Options.Deprecated}
	}
	return out
}

func (m testServiceMapper) statusFromProto(_ *direct.MapContext, in *descriptorpb.ServiceDescriptorProto) *testServiceObservedState {
	if in == nil {
		return nil
	}
	out := &testServiceObservedState{}
	for _, method := range in.GetMethod() {
		krm := testMethodObservedState{}
		if !m.dropServerStreaming {
			krm.ServerStreaming = method.ServerStreaming
		}
		out.Method = append(out.Method, krm)
	}
	return out
}

func (m testServiceMapper) statusToProto(_ *direct.MapContext, in *testServiceObservedState) *descriptorpb.ServiceDescriptorProto {
	if in == nil {
		return nil
	}
	out := &descriptorpb.ServiceDescriptorProto{}
	for _, method := range in.Method {
		out.Method = append(out.Method, &descriptorpb.MethodDescriptorProto{ServerStreaming: method.ServerStreaming})
	}
	return out
}

type testServiceFuzzer = KRMTypedFuzzer[*descriptorpb.ServiceDescriptorProto, testServiceSpec, testServiceObservedState]

// newTestServiceFuzzer declares the test resource correctly: the partial
// split of ".method" is expressed "most specific wins".
func newTestServiceFuzzer(m testServiceMapper) *testServiceFuzzer {
	f := NewKRMTypedFuzzer(&descriptorpb.ServiceDescriptorProto{},
		m.specFromProto, m.specToProto,
		m.statusFromProto, m.statusToProto,
	)
	f.Unimplemented_Identity(".name")
	f.SpecField(".method")
	f.StatusField(".method[].server_streaming")
	f.Unimplemented_NotYetTriaged(".method[].options")
	f.SpecField(".options")
	f.Unimplemented_NotYetTriaged(".options.features")
	f.Unimplemented_NotYetTriaged(".options.uninterpreted_option")
	return f
}

// withKnownFieldSetViolations makes knownViolationsFor return known for the
// duration of the test.
func withKnownFieldSetViolations(t interface{ Cleanup(func()) }, known map[string]sets.Set[string]) {
	old := loadKnownFieldSetViolations
	loadKnownFieldSetViolations = func() (map[string]sets.Set[string], error) { return known, nil }
	t.Cleanup(func() { loadKnownFieldSetViolations = old })
}
