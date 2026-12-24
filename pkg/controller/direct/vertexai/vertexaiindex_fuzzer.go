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

// +tool:fuzz-gen
// proto.message: google.cloud.aiplatform.v1beta1.Index
// api.group: vertexai.cnrm.cloud.google.com

package vertexai

import (
	pb "cloud.google.com/go/aiplatform/apiv1beta1/aiplatformpb"
	krmv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/vertexai/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/fuzztesting"
)

func init() {
	fuzztesting.RegisterKRMFuzzer(vertexAIIndexFuzzer())
}

func vertexAIIndexFuzzer() fuzztesting.KRMFuzzer {
	f := fuzztesting.NewKRMTypedFuzzer(&pb.Index{},
		VertexAIIndexSpec_FromProto, VertexAIIndexSpec_ToProto,
		VertexAIIndexObservedState_FromProto, VertexAIIndexObservedState_ToProto,
	)

	f.FilterSpec = func(in *pb.Index) {
		if in.Metadata != nil {
			md := &krmv1beta1.IndexMetadata{
				ContentsDeltaUri: direct.LazyPtr("gs://test-bucket/contents"),
				Config: &krmv1beta1.IndexConfig{
					Dimensions:                128,
					ApproximateNeighborsCount: direct.LazyPtr(100),
					DistanceMeasureType:       direct.LazyPtr("COSINE_DISTANCE"),
					FeatureNormType:           direct.LazyPtr("UNIT_L2_NORM"),
					ShardSize:                 direct.LazyPtr("SHARD_SIZE_MEDIUM"),
					AlgorithmConfig: &krmv1beta1.IndexAlgorithmConfig{
						TreeAhConfig: &krmv1beta1.IndexTreeAhConfig{
							LeafNodeEmbeddingCount:   direct.LazyPtr(1000),
							LeafNodesToSearchPercent: direct.LazyPtr(10),
						},
					},
				},
			}
			in.Metadata = IndexMetadata_v1beta1_ToProto(nil, md)
		}
	}

	// Field mapping comparison:
	// -------------------------------------------------------------------------
	// KRM Spec Field           | Proto Field               | Status
	// -------------------------------------------------------------------------
	// spec.displayName         | .display_name             | SpecField
	// spec.description         | .description              | SpecField
	// spec.metadata            | .metadata                 | SpecField
	// spec.indexUpdateMethod   | .index_update_method      | SpecField
	// spec.projectRef          | (resource URL parent)     | Identity
	// spec.region              | (resource URL location)   | Identity
	// spec.resourceID          | (resource URL ID)         | Identity
	// -------------------------------------------------------------------------
	// KRM Status Field         | Proto Field               | Status
	// -------------------------------------------------------------------------
	// status.observedState.name| .name                     | StatusField
	// status.observedState.    | .create_time              | StatusField
	//   createTime             |                           |
	// status.observedState.    | .metadata_schema_uri      | StatusField
	//   metadataSchemaUri      |                           |
	// status.observedState.    | .index_stats              | StatusField
	//   indexStats             |                           |
	// status.observedState.    | .index_stats.shards_count | StatusField
	//   indexStats[].shardsCount
	// status.observedState.    | .index_stats.vectors_count| StatusField
	//   indexStats[].vectorsCount
	// -------------------------------------------------------------------------

	// Spec fields
	f.SpecField(".display_name")
	f.SpecField(".description")
	f.SpecField(".metadata")
	f.SpecField(".index_update_method")

	// Status fields
	f.StatusField(".name")
	f.StatusField(".create_time")
	f.StatusField(".metadata_schema_uri")
	f.StatusField(".index_stats")
	f.StatusField(".index_stats.shards_count")
	f.StatusField(".index_stats.vectors_count")

	// Unimplemented / Not yet triaged fields
	f.Unimplemented_Etag()
	f.Unimplemented_NotYetTriaged(".deployed_indexes")
	f.Unimplemented_NotYetTriaged(".labels")
	f.Unimplemented_NotYetTriaged(".update_time")
	f.Unimplemented_NotYetTriaged(".index_stats.sparse_vectors_count")
	f.Unimplemented_NotYetTriaged(".encryption_spec")
	f.Unimplemented_NotYetTriaged(".satisfies_pzs")
	f.Unimplemented_NotYetTriaged(".satisfies_pzi")

	return f
}
