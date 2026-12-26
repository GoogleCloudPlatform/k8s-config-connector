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

package codegen

import (
	"path/filepath"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

func TestPathCovers(t *testing.T) {
	for _, tc := range []struct {
		exclusion string
		field     string
		want      bool
	}{
		{".fleet", ".fleet", true},
		{".fleet", ".fleet.project", true},
		{".fleet", ".fleet.project.id", true},
		{".fleet", ".fleet_status", false},
		{".fleet", ".fleet_network", false},
		{".rules", ".rules[].action", true},
		{".rules[]", ".rules[].action", true},
		{".rules[].action", ".rules[].action", true},
		{".rules[].action", ".rules[].condition", false},
		{".rules[].action", ".rules", false},
		{"", ".fleet", false},
		{".fleet", "", false},
	} {
		got := pathCovers(tc.exclusion, tc.field)
		if got != tc.want {
			t.Errorf("pathCovers(%q, %q) = %v, want %v", tc.exclusion, tc.field, got, tc.want)
		}
	}
}

func TestParseFuzzerSource(t *testing.T) {
	src := `// Copyright 2026 Google LLC
//
// +tool:fuzz-gen
// proto.message: google.container.v1.Cluster
// api.group: container.cnrm.cloud.google.com
// krm.version: v1beta1

package container

func containerClusterFuzzer() fuzztesting.KRMFuzzer {
	f := fuzztesting.NewKRMTypedFuzzer(&pb.Cluster{},
		ContainerClusterSpec_FromProto, ContainerClusterSpec_ToProto,
		ClusterObservedState_FromProto, ClusterObservedState_ToProto,
	)

	f.SpecField(".description")
	f.StatusField(".status")
	f.Unimplemented_Identity(".name")
	f.Unimplemented_NotYetTriaged(".fleet")

	widgets := []string{".widget_a", ".widget_b"}
	for _, w := range widgets {
		f.Unimplemented_NotYetTriaged(w + ".subfield")
	}
	return f
}
`
	parsed, err := ParseFuzzerSource("containercluster_fuzzer.go", []byte(src))
	if err != nil {
		t.Fatalf("ParseFuzzerSource: %v", err)
	}

	if parsed.Kind != "ContainerCluster" {
		t.Errorf("got Kind %q, want %q", parsed.Kind, "ContainerCluster")
	}
	if parsed.ProtoMessage != "google.container.v1.Cluster" {
		t.Errorf("got ProtoMessage %q, want %q", parsed.ProtoMessage, "google.container.v1.Cluster")
	}
	if parsed.APIGroup != "container.cnrm.cloud.google.com" {
		t.Errorf("got APIGroup %q, want %q", parsed.APIGroup, "container.cnrm.cloud.google.com")
	}
	if parsed.APIVersion != "v1beta1" {
		t.Errorf("got APIVersion %q, want %q", parsed.APIVersion, "v1beta1")
	}

	wantExclusions := []string{".fleet", ".widget_a.subfield", ".widget_b.subfield"}
	if len(parsed.Exclusions) != len(wantExclusions) {
		t.Fatalf("got %d exclusions, want %d: %+v", len(parsed.Exclusions), len(wantExclusions), parsed.Exclusions)
	}
	for i, want := range wantExclusions {
		if parsed.Exclusions[i].Path != want {
			t.Errorf("exclusion[%d] = %q, want %q", i, parsed.Exclusions[i].Path, want)
		}
	}

	wantDeclared := []string{".description", ".status"}
	if len(parsed.DeclaredFields) != len(wantDeclared) {
		t.Fatalf("got %d declared fields, want %d", len(parsed.DeclaredFields), len(wantDeclared))
	}
	for i, want := range wantDeclared {
		if parsed.DeclaredFields[i] != want {
			t.Errorf("declared[%d] = %q, want %q", i, parsed.DeclaredFields[i], want)
		}
	}
}

func clusterWithFleetMessage(t *testing.T) protoreflect.MessageDescriptor {
	t.Helper()
	opt := descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL
	fleetMsg := &descriptorpb.DescriptorProto{
		Name: proto.String("Fleet"),
		Field: []*descriptorpb.FieldDescriptorProto{
			{Name: proto.String("project"), Number: proto.Int32(1), Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(), Label: opt.Enum()},
			{Name: proto.String("membership"), Number: proto.Int32(2), Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(), Label: opt.Enum()},
			{Name: proto.String("pre_registered"), Number: proto.Int32(3), Type: descriptorpb.FieldDescriptorProto_TYPE_BOOL.Enum(), Label: opt.Enum()},
		},
	}
	clusterMsg := &descriptorpb.DescriptorProto{
		Name: proto.String("Cluster"),
		Field: []*descriptorpb.FieldDescriptorProto{
			{Name: proto.String("name"), Number: proto.Int32(1), Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(), Label: opt.Enum()},
			{Name: proto.String("description"), Number: proto.Int32(2), Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(), Label: opt.Enum()},
			{Name: proto.String("fleet"), Number: proto.Int32(3), Type: descriptorpb.FieldDescriptorProto_TYPE_MESSAGE.Enum(), Label: opt.Enum(), TypeName: proto.String(".google.container.v1.Fleet")},
		},
	}
	fdp := &descriptorpb.FileDescriptorProto{
		Name:        proto.String("google/container/v1/cluster.proto"),
		Package:     proto.String("google.container.v1"),
		Syntax:      proto.String("proto3"),
		MessageType: []*descriptorpb.DescriptorProto{fleetMsg, clusterMsg},
		Options:     &descriptorpb.FileOptions{GoPackage: proto.String("cloud.google.com/go/container/apiv1/containerpb;containerpb")},
	}
	files, err := protodesc.NewFiles(&descriptorpb.FileDescriptorSet{File: []*descriptorpb.FileDescriptorProto{fdp}})
	if err != nil {
		t.Fatalf("building test cluster proto: %v", err)
	}
	fd, err := files.FindFileByPath(fdp.GetName())
	if err != nil {
		t.Fatalf("finding file: %v", err)
	}
	return fd.Messages().ByName("Cluster")
}

// TestValidateFuzzerExclusions_ExactExclusion tests detection of an exact-field exclusion
// on an implemented protobuf field.
func TestValidateFuzzerExclusions_ExactExclusion(t *testing.T) {
	files := map[string]string{
		"apis/fuzztest/v1alpha1/types.go": `package v1alpha1
type BasicSpec struct {
	DisplayName *string
}
type BasicObservedState struct{}
`,
		"pkg/controller/direct/fuzztest/mapper.go": fuzzerTestMapperFile("Basic", "BasicSpec"),
	}
	root := writeFuzzerTestTree(t, files)
	direct, err := loadGoPackageIndex(filepath.Join(root, filepath.FromSlash(fuzzerTestDirectDir)))
	if err != nil {
		t.Fatal(err)
	}
	krm := newFuzzerKRMLoader(fuzzerTestAPIGoPackage, filepath.Join(root, "apis"))

	fuzzerSrc := `package fuzztest
func basicFuzzer() fuzztesting.KRMFuzzer {
	f := fuzztesting.NewKRMTypedSpecFuzzer(&pb.Basic{}, BasicSpec_FromProto, BasicSpec_ToProto)
	f.Unimplemented_NotYetTriaged(".display_name")
	return f
}
`
	conflicts, err := ValidateFuzzerExclusions(FuzzerValidationInput{
		Kind:         "Basic",
		Version:      "v1alpha1",
		Message:      fuzzerTestMessage(t, "Basic"),
		Direct:       direct,
		KRM:          krm,
		FuzzerFile:   "basic_fuzzer.go",
		FuzzerSource: []byte(fuzzerSrc),
	})
	if err != nil {
		t.Fatalf("ValidateFuzzerExclusions: %v", err)
	}

	if len(conflicts) != 1 {
		t.Fatalf("got %d conflicts, want 1: %+v", len(conflicts), conflicts)
	}
	c := conflicts[0]
	if c.Field != ".display_name" {
		t.Errorf("got conflict field %q, want %q", c.Field, ".display_name")
	}
	if c.IsParent {
		t.Errorf("got IsParent=true for exact match, want false")
	}
	formatted := c.Format()
	if !strings.Contains(formatted, `implemented protobuf field ".display_name"`) {
		t.Errorf("formatted message missing field name: %s", formatted)
	}
	if !strings.Contains(formatted, "Remove the exclusion and enable round-trip coverage") {
		t.Errorf("formatted message missing exact advice: %s", formatted)
	}
}

// TestValidateFuzzerExclusions_ParentExclusion tests detection when a parent-level exclusion
// covers an implemented nested field.
func TestValidateFuzzerExclusions_ParentExclusion(t *testing.T) {
	files := map[string]string{
		"apis/fuzztest/v1alpha1/types.go": `package v1alpha1
type NestedSpec struct {
	Config *ConfigSpec
}
type ConfigSpec struct {
	Size *int32
}
type NestedObservedState struct{}
`,
		"pkg/controller/direct/fuzztest/mapper.go": fuzzerTestMapperFile("Nested", "NestedSpec", "ConfigSpec"),
	}
	root := writeFuzzerTestTree(t, files)
	direct, err := loadGoPackageIndex(filepath.Join(root, filepath.FromSlash(fuzzerTestDirectDir)))
	if err != nil {
		t.Fatal(err)
	}
	krm := newFuzzerKRMLoader(fuzzerTestAPIGoPackage, filepath.Join(root, "apis"))

	fuzzerSrc := `package fuzztest
func nestedFuzzer() fuzztesting.KRMFuzzer {
	f := fuzztesting.NewKRMTypedSpecFuzzer(&pb.Nested{}, NestedSpec_FromProto, NestedSpec_ToProto)
	f.Unimplemented_NotYetTriaged(".config")
	return f
}
`
	conflicts, err := ValidateFuzzerExclusions(FuzzerValidationInput{
		Kind:         "Nested",
		Version:      "v1alpha1",
		Message:      fuzzerTestMessage(t, "Nested"),
		Direct:       direct,
		KRM:          krm,
		FuzzerFile:   "nested_fuzzer.go",
		FuzzerSource: []byte(fuzzerSrc),
	})
	if err != nil {
		t.Fatalf("ValidateFuzzerExclusions: %v", err)
	}

	if len(conflicts) != 1 {
		t.Fatalf("got %d conflicts, want 1: %+v", len(conflicts), conflicts)
	}
	c := conflicts[0]
	if c.Field != ".config.size" {
		t.Errorf("got conflict field %q, want %q", c.Field, ".config.size")
	}
	if !c.IsParent {
		t.Errorf("got IsParent=false for parent exclusion, want true")
	}
	formatted := c.Format()
	if !strings.Contains(formatted, `implemented protobuf field ".config.size"`) {
		t.Errorf("formatted message missing field name: %s", formatted)
	}
	if !strings.Contains(formatted, "Remove or narrow the parent-level exclusion and enable") {
		t.Errorf("formatted message missing parent advice: %s", formatted)
	}
}

// TestValidateFuzzerExclusions_DeclaredSpecFieldWithParentExclusion tests detection when
// a field is declared in SpecField but shadowed by a parent-level exclusion.
func TestValidateFuzzerExclusions_DeclaredSpecFieldWithParentExclusion(t *testing.T) {
	fuzzerSrc := `package fuzztest
func someFuzzer() fuzztesting.KRMFuzzer {
	f := fuzztesting.NewKRMTypedSpecFuzzer(&pb.Cluster{}, ClusterSpec_FromProto, ClusterSpec_ToProto)
	f.SpecField(".fleet.project")
	f.Unimplemented_NotYetTriaged(".fleet")
	return f
}
`
	conflicts, err := ValidateFuzzerExclusions(FuzzerValidationInput{
		Kind:         "Cluster",
		Version:      "v1beta1",
		FuzzerFile:   "cluster_fuzzer.go",
		FuzzerSource: []byte(fuzzerSrc),
	})
	if err != nil {
		t.Fatalf("ValidateFuzzerExclusions: %v", err)
	}

	if len(conflicts) != 1 {
		t.Fatalf("got %d conflicts, want 1: %+v", len(conflicts), conflicts)
	}
	c := conflicts[0]
	if c.Field != ".fleet.project" {
		t.Errorf("got field %q, want %q", c.Field, ".fleet.project")
	}
	if !c.IsParent {
		t.Errorf("got IsParent=false, want true")
	}
}

// TestValidateFuzzerExclusions_AcceptsLegitimatelyUnimplemented verifies that legitimately
// unimplemented fields excluded via Unimplemented_NotYetTriaged produce no conflict.
func TestValidateFuzzerExclusions_AcceptsLegitimatelyUnimplemented(t *testing.T) {
	files := map[string]string{
		"apis/fuzztest/v1alpha1/types.go": `package v1alpha1
type BasicSpec struct {
	DisplayName *string
}
type BasicObservedState struct{}
`,
		"pkg/controller/direct/fuzztest/mapper.go": fuzzerTestMapperFile("Basic", "BasicSpec"),
	}
	root := writeFuzzerTestTree(t, files)
	direct, err := loadGoPackageIndex(filepath.Join(root, filepath.FromSlash(fuzzerTestDirectDir)))
	if err != nil {
		t.Fatal(err)
	}
	krm := newFuzzerKRMLoader(fuzzerTestAPIGoPackage, filepath.Join(root, "apis"))

	fuzzerSrc := `package fuzztest
func basicFuzzer() fuzztesting.KRMFuzzer {
	f := fuzztesting.NewKRMTypedSpecFuzzer(&pb.Basic{}, BasicSpec_FromProto, BasicSpec_ToProto)
	f.SpecField(".display_name")
	f.Unimplemented_NotYetTriaged(".unmapped")
	return f
}
`
	conflicts, err := ValidateFuzzerExclusions(FuzzerValidationInput{
		Kind:         "Basic",
		Version:      "v1alpha1",
		Message:      fuzzerTestMessage(t, "Basic"),
		Direct:       direct,
		KRM:          krm,
		FuzzerFile:   "basic_fuzzer.go",
		FuzzerSource: []byte(fuzzerSrc),
	})
	if err != nil {
		t.Fatalf("ValidateFuzzerExclusions: %v", err)
	}

	if len(conflicts) != 0 {
		t.Fatalf("got %d conflicts, want 0: %+v", len(conflicts), conflicts)
	}
}

// TestValidateFuzzerExclusions_AcceptsIntentionalExclusions verifies that intentional
// exclusions (identity, etag, labels/annotations) do not trigger false positives.
func TestValidateFuzzerExclusions_AcceptsIntentionalExclusions(t *testing.T) {
	files := map[string]string{
		"apis/fuzztest/v1alpha1/types.go": `package v1alpha1
type SpecialSpec struct {
	Labels map[string]string
}
type SpecialObservedState struct{}
`,
		"pkg/controller/direct/fuzztest/mapper.go": fuzzerTestMapperFile("Special", "SpecialSpec"),
	}
	root := writeFuzzerTestTree(t, files)
	direct, err := loadGoPackageIndex(filepath.Join(root, filepath.FromSlash(fuzzerTestDirectDir)))
	if err != nil {
		t.Fatal(err)
	}
	krm := newFuzzerKRMLoader(fuzzerTestAPIGoPackage, filepath.Join(root, "apis"))

	fuzzerSrc := `package fuzztest
func specialFuzzer() fuzztesting.KRMFuzzer {
	f := fuzztesting.NewKRMTypedSpecFuzzer(&pb.Special{}, SpecialSpec_FromProto, SpecialSpec_ToProto)
	f.Unimplemented_Identity(".name")
	f.Unimplemented_Etag()
	f.Unimplemented_LabelsAnnotations(".labels")
	f.Unimplemented_LabelsAnnotations(".annotations")
	return f
}
`
	conflicts, err := ValidateFuzzerExclusions(FuzzerValidationInput{
		Kind:         "Special",
		Version:      "v1alpha1",
		Message:      fuzzerTestMessage(t, "Special"),
		Direct:       direct,
		KRM:          krm,
		FuzzerFile:   "special_fuzzer.go",
		FuzzerSource: []byte(fuzzerSrc),
	})
	if err != nil {
		t.Fatalf("ValidateFuzzerExclusions: %v", err)
	}

	if len(conflicts) != 0 {
		t.Fatalf("got %d conflicts, want 0: %+v", len(conflicts), conflicts)
	}
}

// TestValidateFuzzerExclusions_AcceptsPartiallyImplementedNestedNarrowed verifies that
// narrowing exclusions to unmapped sibling fields resolves conflicts on partially implemented messages.
func TestValidateFuzzerExclusions_AcceptsPartiallyImplementedNestedNarrowed(t *testing.T) {
	files := map[string]string{
		"apis/fuzztest/v1alpha1/types.go": `package v1alpha1
type NestedSpec struct {
	Config *ConfigSpec
}
type ConfigSpec struct {
	Size *int32
}
type NestedObservedState struct{}
`,
		"pkg/controller/direct/fuzztest/mapper.go": fuzzerTestMapperFile("Nested", "NestedSpec", "ConfigSpec"),
	}
	root := writeFuzzerTestTree(t, files)
	direct, err := loadGoPackageIndex(filepath.Join(root, filepath.FromSlash(fuzzerTestDirectDir)))
	if err != nil {
		t.Fatal(err)
	}
	krm := newFuzzerKRMLoader(fuzzerTestAPIGoPackage, filepath.Join(root, "apis"))

	fuzzerSrc := `package fuzztest
func nestedFuzzer() fuzztesting.KRMFuzzer {
	f := fuzztesting.NewKRMTypedSpecFuzzer(&pb.Nested{}, NestedSpec_FromProto, NestedSpec_ToProto)
	f.SpecField(".config.size")
	f.Unimplemented_NotYetTriaged(".config.state")
	f.Unimplemented_NotYetTriaged(".config.extra")
	return f
}
`
	conflicts, err := ValidateFuzzerExclusions(FuzzerValidationInput{
		Kind:         "Nested",
		Version:      "v1alpha1",
		Message:      fuzzerTestMessage(t, "Nested"),
		Direct:       direct,
		KRM:          krm,
		FuzzerFile:   "nested_fuzzer.go",
		FuzzerSource: []byte(fuzzerSrc),
	})
	if err != nil {
		t.Fatalf("ValidateFuzzerExclusions: %v", err)
	}

	if len(conflicts) != 0 {
		t.Fatalf("got %d conflicts, want 0: %+v", len(conflicts), conflicts)
	}
}

// TestValidateFuzzerExclusions_ContainerClusterFleetProject_Regression reproduces the issue
// in #18466:
// 1. ContainerCluster has fleet.project implemented via KRM and mappers.
// 2. containercluster_fuzzer.go retains f.Unimplemented_NotYetTriaged(".fleet") at line 148.
// 3. Asserts the coverage gap is automatically detected with exact diagnostics.
// 4. Asserts narrowing the exclusion to .fleet.membership and .fleet.pre_registered resolves the failure.
func TestValidateFuzzerExclusions_ContainerClusterFleetProject_Regression(t *testing.T) {
	files := map[string]string{
		"apis/container/v1beta1/types.go": `package v1beta1
type ContainerClusterSpec struct {
	Description *string
	Fleet *Fleet
}
type Fleet struct {
	ProjectRef *ProjectRef
}
type ProjectRef struct {
	External string
}
type ContainerClusterObservedState struct{}
`,
		"pkg/controller/direct/container/mapper.go": `package container

import (
	pb "cloud.google.com/go/container/apiv1/containerpb"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/container/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
)

func ContainerClusterSpec_FromProto(mapCtx *direct.MapContext, in *pb.Cluster) *krm.ContainerClusterSpec {
	if in == nil {
		return nil
	}
	out := &krm.ContainerClusterSpec{}
	out.Description = direct.LazyPtr(in.GetDescription())
	out.Fleet = Fleet_FromProto(mapCtx, in.GetFleet())
	return out
}

func ContainerClusterSpec_ToProto(mapCtx *direct.MapContext, in *krm.ContainerClusterSpec) *pb.Cluster {
	if in == nil {
		return nil
	}
	out := &pb.Cluster{}
	out.Description = direct.ValueOf(in.Description)
	out.Fleet = Fleet_ToProto(mapCtx, in.Fleet)
	return out
}

func Fleet_FromProto(mapCtx *direct.MapContext, in *pb.Fleet) *krm.Fleet {
	if in == nil {
		return nil
	}
	out := &krm.Fleet{}
	if in.GetProject() != "" {
		out.ProjectRef = &krm.ProjectRef{External: in.GetProject()}
	}
	return out
}

func Fleet_ToProto(mapCtx *direct.MapContext, in *krm.Fleet) *pb.Fleet {
	if in == nil {
		return nil
	}
	out := &pb.Fleet{}
	if in.ProjectRef != nil {
		out.Project = in.ProjectRef.External
	}
	return out
}
`,
	}

	root := writeFuzzerTestTree(t, files)
	direct, err := loadGoPackageIndex(filepath.Join(root, "pkg/controller/direct/container"))
	if err != nil {
		t.Fatal(err)
	}
	krm := newFuzzerKRMLoader("github.com/GoogleCloudPlatform/k8s-config-connector/apis", filepath.Join(root, "apis"))
	msg := clusterWithFleetMessage(t)

	// Step 1: Fuzzer retains f.Unimplemented_NotYetTriaged(".fleet") at line 148
	// Pad source with lines to match line 148 in the real containercluster_fuzzer.go
	var srcBuilder strings.Builder
	srcBuilder.WriteString("package container\n\nfunc containerClusterFuzzer() fuzztesting.KRMFuzzer {\n\tf := fuzztesting.NewKRMTypedSpecFuzzer(&pb.Cluster{}, ContainerClusterSpec_FromProto, ContainerClusterSpec_ToProto)\n")
	for i := 5; i < 148; i++ {
		srcBuilder.WriteString("\t// padding line\n")
	}
	srcBuilder.WriteString("\tf.Unimplemented_NotYetTriaged(\".fleet\")\n\treturn f\n}\n")
	fuzzerSrcWithCoverageGap := srcBuilder.String()

	conflicts, err := ValidateFuzzerExclusions(FuzzerValidationInput{
		Kind:         "ContainerCluster",
		Version:      "v1beta1",
		Message:      msg,
		Direct:       direct,
		KRM:          krm,
		FuzzerFile:   "containercluster_fuzzer.go",
		FuzzerSource: []byte(fuzzerSrcWithCoverageGap),
	})
	if err != nil {
		t.Fatalf("ValidateFuzzerExclusions: %v", err)
	}

	if len(conflicts) != 1 {
		t.Fatalf("expected 1 conflict, got %d: %+v", len(conflicts), conflicts)
	}
	c := conflicts[0]
	if c.Kind != "ContainerCluster" {
		t.Errorf("got Kind %q, want %q", c.Kind, "ContainerCluster")
	}
	if c.Field != ".fleet.project" {
		t.Errorf("got Field %q, want %q", c.Field, ".fleet.project")
	}
	if c.Exclusion != ".fleet" {
		t.Errorf("got Exclusion %q, want %q", c.Exclusion, ".fleet")
	}
	if c.Line != 148 {
		t.Errorf("got Line %d, want 148", c.Line)
	}
	if !c.IsParent {
		t.Errorf("got IsParent=false, want true")
	}

	formatted := c.Format()
	expectedSubstrings := []string{
		"ContainerCluster: implemented protobuf field \".fleet.project\"",
		"is excluded from round-trip fuzz testing by:",
		"containercluster_fuzzer.go:148",
		"f.Unimplemented_NotYetTriaged(\".fleet\")",
		"Remove or narrow the parent-level exclusion and enable",
		"round-trip coverage for the newly implemented field.",
	}
	for _, substr := range expectedSubstrings {
		if !strings.Contains(formatted, substr) {
			t.Errorf("expected formatted output to contain %q, but got:\n%s", substr, formatted)
		}
	}

	// Step 2: Narrow the exclusion to .fleet.membership and .fleet.pre_registered
	fuzzerSrcNarrowed := `package container

func containerClusterFuzzer() fuzztesting.KRMFuzzer {
	f := fuzztesting.NewKRMTypedSpecFuzzer(&pb.Cluster{}, ContainerClusterSpec_FromProto, ContainerClusterSpec_ToProto)
	f.SpecField(".fleet.project")
	f.Unimplemented_NotYetTriaged(".fleet.membership")
	f.Unimplemented_NotYetTriaged(".fleet.pre_registered")
	return f
}
`
	conflictsNarrowed, err := ValidateFuzzerExclusions(FuzzerValidationInput{
		Kind:         "ContainerCluster",
		Version:      "v1beta1",
		Message:      msg,
		Direct:       direct,
		KRM:          krm,
		FuzzerFile:   "containercluster_fuzzer.go",
		FuzzerSource: []byte(fuzzerSrcNarrowed),
	})
	if err != nil {
		t.Fatalf("ValidateFuzzerExclusions (narrowed): %v", err)
	}

	if len(conflictsNarrowed) != 0 {
		t.Fatalf("expected 0 conflicts after narrowing exclusion, got %d: %+v", len(conflictsNarrowed), conflictsNarrowed)
	}
}

func TestFilterNewConflicts(t *testing.T) {
	// Base conflicts
	cPreExisting := FuzzerCoverageConflict{
		Kind:      "Foo",
		Field:     ".old_field",
		Exclusion: ".old_field",
		File:      "foo_fuzzer.go",
		Line:      10,
	}
	cNew := FuzzerCoverageConflict{
		Kind:      "Foo",
		Field:     ".new_field",
		Exclusion: ".new_field",
		File:      "foo_fuzzer.go",
		Line:      20,
	}

	// When baseRev is empty, all conflicts are returned
	all := FilterNewConflicts("/some/repo", "", []FuzzerCoverageConflict{cPreExisting, cNew})
	if len(all) != 2 {
		t.Errorf("got %d conflicts with empty baseRev, want 2", len(all))
	}
}

