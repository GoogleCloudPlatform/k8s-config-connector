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

package managedkafka

import (
	"strconv"

	pb "cloud.google.com/go/managedkafka/apiv1/managedkafkapb"
	krmmanagedkafkav1alpha1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/managedkafka/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
)

func ConsumerTopicMetadata_v1alpha1_FromProto(mapCtx *direct.MapContext, in *pb.ConsumerTopicMetadata) *krmmanagedkafkav1alpha1.ConsumerTopicMetadata {
	if in == nil {
		return nil
	}
	out := &krmmanagedkafkav1alpha1.ConsumerTopicMetadata{}
	if in.Partitions != nil {
		out.Partitions = make(map[string]krmmanagedkafkav1alpha1.ConsumerPartitionMetadata, len(in.Partitions))
		for k, v := range in.Partitions {
			if v != nil {
				if partition := ConsumerPartitionMetadata_v1alpha1_FromProto(mapCtx, v); partition != nil {
					out.Partitions[strconv.FormatInt(int64(k), 10)] = *partition
				}
			}
		}
	}
	return out
}

func ConsumerTopicMetadata_v1alpha1_ToProto(mapCtx *direct.MapContext, in *krmmanagedkafkav1alpha1.ConsumerTopicMetadata) *pb.ConsumerTopicMetadata {
	if in == nil {
		return nil
	}
	out := &pb.ConsumerTopicMetadata{}
	if in.Partitions != nil {
		out.Partitions = make(map[int32]*pb.ConsumerPartitionMetadata, len(in.Partitions))
		for k, v := range in.Partitions {
			intKey, err := strconv.ParseInt(k, 10, 32)
			if err != nil {
				mapCtx.Errorf("invalid partition key %q: %v", k, err)
				continue
			}
			out.Partitions[int32(intKey)] = ConsumerPartitionMetadata_v1alpha1_ToProto(mapCtx, &v)
		}
	}
	return out
}

func ConsumerPartitionMetadata_v1alpha1_FromProto(mapCtx *direct.MapContext, in *pb.ConsumerPartitionMetadata) *krmmanagedkafkav1alpha1.ConsumerPartitionMetadata {
	if in == nil {
		return nil
	}
	out := &krmmanagedkafkav1alpha1.ConsumerPartitionMetadata{}
	out.Offset = direct.LazyPtr(in.GetOffset())
	out.Metadata = direct.LazyPtr(in.GetMetadata())
	return out
}

func ConsumerPartitionMetadata_v1alpha1_ToProto(mapCtx *direct.MapContext, in *krmmanagedkafkav1alpha1.ConsumerPartitionMetadata) *pb.ConsumerPartitionMetadata {
	if in == nil {
		return nil
	}
	out := &pb.ConsumerPartitionMetadata{}
	out.Offset = direct.ValueOf(in.Offset)
	out.Metadata = direct.ValueOf(in.Metadata)
	return out
}
