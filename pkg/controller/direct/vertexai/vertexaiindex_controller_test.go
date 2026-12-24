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

package vertexai

import (
	"context"
	"net/http"
	"testing"

	refs "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs"
	krmv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/vertexai/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/types/known/structpb"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestVertexAIIndex_ComputeMBUR(t *testing.T) {
	a := &vertexAIIndexAdapter{
		desired: &krmv1beta1.VertexAIIndex{
			Spec: krmv1beta1.VertexAIIndexSpec{
				Metadata: &krmv1beta1.IndexMetadata{
					ContentsDeltaUri: direct.LazyPtr("gs://test-bucket/contents"),
				},
			},
		},
	}

	hash1, err := a.computeMBUR()
	if err != nil {
		t.Fatalf("computeMBUR() error: %v", err)
	}
	if hash1 == "" {
		t.Errorf("computeMBUR() returned empty hash")
	}

	// Same URI produces same hash
	hash2, err := a.computeMBUR()
	if err != nil {
		t.Fatalf("computeMBUR() error: %v", err)
	}
	if hash1 != hash2 {
		t.Errorf("hash1 (%s) != hash2 (%s)", hash1, hash2)
	}

	// Empty / nil metadata returns empty hash
	a.desired.Spec.Metadata = nil
	hashEmpty, err := a.computeMBUR()
	if err != nil {
		t.Fatalf("computeMBUR() error: %v", err)
	}
	if hashEmpty != "" {
		t.Errorf("expected empty hash for nil metadata, got %q", hashEmpty)
	}
}

func TestVertexAIIndex_MetadataProtoConversion(t *testing.T) {
	mapCtx := &direct.MapContext{}

	// Test ToProto with contentsDeltaUri populates isCompleteOverwrite
	krmMeta := &krmv1beta1.IndexMetadata{
		ContentsDeltaUri: direct.LazyPtr("gs://test-bucket/contents"),
		Config: &krmv1beta1.IndexConfig{
			Dimensions: 128,
		},
	}
	protoVal := IndexMetadata_v1beta1_ToProto(mapCtx, krmMeta)
	if mapCtx.Err() != nil {
		t.Fatalf("ToProto error: %v", mapCtx.Err())
	}
	st := protoVal.GetStructValue()
	if st == nil {
		t.Fatalf("expected StructValue in metadata")
	}
	overwriteVal, ok := st.Fields["isCompleteOverwrite"]
	if !ok || !overwriteVal.GetBoolValue() {
		t.Errorf("expected isCompleteOverwrite: true, got %v", overwriteVal)
	}

	// Test FromProto with string leafNodeEmbeddingCount (real GCP format)
	jsonWithStrEmbedding := `{"config":{"algorithmConfig":{"treeAhConfig":{"leafNodeEmbeddingCount":"500","leafNodesToSearchPercent":7}},"dimensions":2}}`
	pbVal := &structpb.Value{}
	if err := protojson.Unmarshal([]byte(jsonWithStrEmbedding), pbVal); err != nil {
		t.Fatalf("protojson.Unmarshal failed: %v", err)
	}

	parsedMeta := IndexMetadata_v1beta1_FromProto(mapCtx, pbVal)
	if mapCtx.Err() != nil {
		t.Fatalf("FromProto error: %v", mapCtx.Err())
	}
	if parsedMeta == nil || parsedMeta.Config == nil || parsedMeta.Config.AlgorithmConfig == nil || parsedMeta.Config.AlgorithmConfig.TreeAhConfig == nil {
		t.Fatalf("unexpected nil parsed metadata structure: %+v", parsedMeta)
	}
	count := parsedMeta.Config.AlgorithmConfig.TreeAhConfig.LeafNodeEmbeddingCount
	if count == nil || *count != 500 {
		t.Errorf("expected leafNodeEmbeddingCount: 500, got %v", count)
	}
}

func TestVertexAIIndex_AdapterForObject(t *testing.T) {
	ctx := context.Background()
	scheme := runtime.NewScheme()
	_ = krmv1beta1.AddToScheme(scheme)
	reader := fake.NewClientBuilder().WithScheme(scheme).Build()

	m := &modelIndex{
		config: config.ControllerConfig{
			HTTPClient: &http.Client{},
		},
	}

	u := &unstructured.Unstructured{}
	u.SetGroupVersionKind(krmv1beta1.VertexAIIndexGVK)
	u.SetName("test-index")
	u.SetNamespace("test-ns")
	obj := &krmv1beta1.VertexAIIndex{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-index",
			Namespace: "test-ns",
		},
		Spec: krmv1beta1.VertexAIIndexSpec{
			DisplayName: "Test Index",
			Region:      "us-central1",
			ProjectRef: refs.ProjectRef{
				External: "test-project",
			},
		},
	}
	uMap, _ := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	u.Object = uMap

	adapter, err := m.AdapterForObject(ctx, &directbase.AdapterForObjectOperation{
		Reader: reader,
		Object: u,
	})
	if err != nil {
		t.Fatalf("AdapterForObject() error: %v", err)
	}

	idxAdapter, ok := adapter.(*vertexAIIndexAdapter)
	if !ok {
		t.Fatalf("unexpected adapter type: %T", adapter)
	}
	if idxAdapter.id.Project != "test-project" {
		t.Errorf("expected project test-project, got %q", idxAdapter.id.Project)
	}
	if idxAdapter.id.Location != "us-central1" {
		t.Errorf("expected location us-central1, got %q", idxAdapter.id.Location)
	}
}
