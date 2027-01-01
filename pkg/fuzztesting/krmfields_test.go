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
	"testing"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

// KRM-like Go types covering the shapes resolveKRMField must handle.
type krmTestNetworkRef struct {
	External  string `json:"external,omitempty"`
	Name      string `json:"name,omitempty"`
	Namespace string `json:"namespace,omitempty"`
}

type krmTestCommon struct {
	DisplayName *string `json:"displayName,omitempty"`
}

type krmTestParent struct {
	Location *string `json:"location,omitempty"`
}

// KRMTestEmbedded is exported because krmTestSpec embeds it as a named field.
type KRMTestEmbedded struct {
	ProjectID *string `json:"projectID,omitempty"`
}

type krmTestAutoscalingTargets struct {
	StorageUtilizationGiBPerNode *int32 `json:"storageUtilizationGiBPerNode,omitempty"`
}

type krmTestWorkerPool struct {
	MachineSpec *struct {
		GpuPartitionSize *string `json:"gpuPartitionSize,omitempty"`
	} `json:"machineSpec,omitempty"`
}

type krmTestSpec struct {
	krmTestCommon `json:",inline"`
	Parent        krmTestParent `json:",inline"`

	KRMTestEmbedded `json:"embedded"`

	AutoscalingTargets *krmTestAutoscalingTargets   `json:"autoscalingTargets,omitempty"`
	WorkerPoolSpecs    []krmTestWorkerPool          `json:"workerPoolSpecs,omitempty"`
	ByName             map[string]krmTestWorkerPool `json:"byName,omitempty"`
	Labels             map[string]string            `json:"labels,omitempty"`
	Data               []byte                       `json:"data,omitempty"`
	NetworkRef         *krmTestNetworkRef           `json:"networkRef,omitempty"`
	SubnetworkRefs     []krmTestNetworkRef          `json:"subnetworkRefs,omitempty"`
	SourceImageRef     *krmTestNetworkRef           `json:"sourceImageRef,omitempty"`
	Ignored            *string                      `json:"-"`
	unexported         *string                      //nolint:unused
}

func TestResolveKRMField(t *testing.T) {
	root := reflect.TypeFor[krmTestSpec]()
	for _, tc := range []struct {
		protoPath string
		want      string
		ok        bool
	}{
		// Case and underscores are ignored: proto "gib" vs KRM "GiB".
		{".autoscaling_targets.storage_utilization_gib_per_node", "autoscalingTargets.storageUtilizationGiBPerNode", true},
		// Lists and maps are traversed, with or without the [] marker.
		{".worker_pool_specs[].machine_spec.gpu_partition_size", "workerPoolSpecs[].machineSpec.gpuPartitionSize", true},
		{".worker_pool_specs.machine_spec.gpu_partition_size", "workerPoolSpecs[].machineSpec.gpuPartitionSize", true},
		{".by_name[].machine_spec", "byName.machineSpec", true},
		// Embedded and `json:",inline"` structs are flattened.
		{".display_name", "displayName", true},
		{".location", "location", true},
		// An embedded struct with a JSON name is a regular field.
		{".krm_test_embedded.project_id", "embedded.projectID", true},
		{".project_id", "", false},
		// References: <name>Ref, <name>Refs, after trimming ID/URI/Name suffixes.
		{".network", "networkRef", true},
		{".network_id", "networkRef", true},
		{".subnetworks", "subnetworkRefs", true},
		{".source_image_uri", "sourceImageRef", true},
		{".source_image_name", "sourceImageRef", true},
		{".subnetwork_names", "subnetworkRefs", true},
		// A reference stands for the whole field: no traversal into it.
		{".network.name", "", false},
		{".network_ref.name", "", false},
		// Paths continuing into non-struct KRM types do not match.
		{".labels.foo", "", false},
		{".data.foo", "", false},
		{".autoscaling_targets.storage_utilization_gib_per_node.x", "", false},
		// Unknown, `json:"-"` and unexported fields do not match.
		{".nope", "", false},
		{".ignored", "", false},
		{".unexported", "", false},
		{"", "", false},
	} {
		got, _, ok := resolveKRMField(root, nil, tc.protoPath)
		if got != tc.want || ok != tc.ok {
			t.Errorf("resolveKRMField(%q) = %q, %v; want %q, %v", tc.protoPath, got, ok, tc.want, tc.ok)
		}
	}
	if _, _, ok := resolveKRMField(nil, nil, ".a"); ok {
		t.Errorf("resolveKRMField(nil root) matched")
	}
}

// TestResolveKRMFieldSkipsReferenceForSibling checks that "source_image_id"
// does not match SourceImageRef when the proto message also has
// "source_image": the reference stands for that sibling.
func TestResolveKRMFieldSkipsReferenceForSibling(t *testing.T) {
	md := mustBuildImageDescriptor(t)
	root := reflect.TypeFor[krmTestSpec]()
	if got, _, ok := resolveKRMField(root, md, ".source_image"); !ok || got != "sourceImageRef" {
		t.Errorf("resolveKRMField(.source_image) = %q, %v; want sourceImageRef", got, ok)
	}
	if got, _, ok := resolveKRMField(root, md, ".source_image_id"); ok {
		t.Errorf("resolveKRMField(.source_image_id) = %q; want no match because sibling .source_image exists", got)
	}
	// Without the proto descriptor the sibling cannot be seen.
	if _, _, ok := resolveKRMField(root, nil, ".source_image_id"); !ok {
		t.Errorf("resolveKRMField(.source_image_id) without descriptor: want a match")
	}
}

func mustBuildImageDescriptor(t *testing.T) protoreflect.MessageDescriptor {
	t.Helper()
	str := descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum()
	opt := descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum()
	fd, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Syntax:  proto.String("proto3"),
		Name:    proto.String("image.proto"),
		Package: proto.String("google.cloud.test.v1"),
		MessageType: []*descriptorpb.DescriptorProto{{
			Name: proto.String("Image"),
			Field: []*descriptorpb.FieldDescriptorProto{
				{Name: proto.String("source_image"), JsonName: proto.String("sourceImage"), Number: proto.Int32(1), Type: str, Label: opt},
				{Name: proto.String("source_image_id"), JsonName: proto.String("sourceImageId"), Number: proto.Int32(2), Type: str, Label: opt},
			},
		}},
	}, nil)
	if err != nil {
		t.Fatalf("protodesc.NewFile: %v", err)
	}
	return fd.Messages().ByName("Image")
}
