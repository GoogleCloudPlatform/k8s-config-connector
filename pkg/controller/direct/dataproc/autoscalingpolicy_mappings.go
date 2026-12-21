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

package dataproc

import (
	pb "cloud.google.com/go/dataproc/v2/apiv1/dataprocpb"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/dataproc/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
)

func InstanceGroupAutoscalingPolicyConfig_v1beta1_FromProto(mapCtx *direct.MapContext, in *pb.InstanceGroupAutoscalingPolicyConfig) *krm.InstanceGroupAutoscalingPolicyConfig {
	if in == nil {
		return nil
	}
	out := &krm.InstanceGroupAutoscalingPolicyConfig{}
	out.MinInstances = direct.LazyPtr(int64(in.GetMinInstances()))
	out.MaxInstances = direct.LazyPtr(int64(in.GetMaxInstances()))
	out.Weight = direct.LazyPtr(int64(in.GetWeight()))
	return out
}

func InstanceGroupAutoscalingPolicyConfig_v1beta1_ToProto(mapCtx *direct.MapContext, in *krm.InstanceGroupAutoscalingPolicyConfig) *pb.InstanceGroupAutoscalingPolicyConfig {
	if in == nil {
		return nil
	}
	out := &pb.InstanceGroupAutoscalingPolicyConfig{}
	out.MinInstances = int32(direct.ValueOf(in.MinInstances))
	out.MaxInstances = int32(direct.ValueOf(in.MaxInstances))
	out.Weight = int32(direct.ValueOf(in.Weight))
	return out
}

func SecondaryInstanceGroupAutoscalingPolicyConfig_v1beta1_FromProto(mapCtx *direct.MapContext, in *pb.InstanceGroupAutoscalingPolicyConfig) *krm.SecondaryInstanceGroupAutoscalingPolicyConfig {
	if in == nil {
		return nil
	}
	out := &krm.SecondaryInstanceGroupAutoscalingPolicyConfig{}
	out.MinInstances = direct.LazyPtr(int64(in.GetMinInstances()))
	out.MaxInstances = direct.LazyPtr(int64(in.GetMaxInstances()))
	out.Weight = direct.LazyPtr(int64(in.GetWeight()))
	return out
}

func SecondaryInstanceGroupAutoscalingPolicyConfig_v1beta1_ToProto(mapCtx *direct.MapContext, in *krm.SecondaryInstanceGroupAutoscalingPolicyConfig) *pb.InstanceGroupAutoscalingPolicyConfig {
	if in == nil {
		return nil
	}
	out := &pb.InstanceGroupAutoscalingPolicyConfig{}
	out.MinInstances = int32(direct.ValueOf(in.MinInstances))
	out.MaxInstances = int32(direct.ValueOf(in.MaxInstances))
	out.Weight = int32(direct.ValueOf(in.Weight))
	return out
}

func BasicYarnAutoscalingConfig_v1beta1_FromProto(mapCtx *direct.MapContext, in *pb.BasicYarnAutoscalingConfig) *krm.BasicYarnAutoscalingConfig {
	if in == nil {
		return nil
	}
	out := &krm.BasicYarnAutoscalingConfig{}
	out.GracefulDecommissionTimeout = direct.StringDuration_FromProto(mapCtx, in.GetGracefulDecommissionTimeout())
	out.ScaleUpFactor = direct.LazyPtr(in.GetScaleUpFactor())
	out.ScaleDownFactor = direct.PtrTo(in.GetScaleDownFactor())
	out.ScaleUpMinWorkerFraction = direct.LazyPtr(in.GetScaleUpMinWorkerFraction())
	out.ScaleDownMinWorkerFraction = direct.LazyPtr(in.GetScaleDownMinWorkerFraction())
	return out
}

func BasicYarnAutoscalingConfig_v1beta1_ToProto(mapCtx *direct.MapContext, in *krm.BasicYarnAutoscalingConfig) *pb.BasicYarnAutoscalingConfig {
	if in == nil {
		return nil
	}
	out := &pb.BasicYarnAutoscalingConfig{}
	out.GracefulDecommissionTimeout = direct.StringDuration_ToProto(mapCtx, in.GracefulDecommissionTimeout)
	out.ScaleUpFactor = direct.ValueOf(in.ScaleUpFactor)
	out.ScaleDownFactor = direct.ValueOf(in.ScaleDownFactor)
	out.ScaleUpMinWorkerFraction = direct.ValueOf(in.ScaleUpMinWorkerFraction)
	out.ScaleDownMinWorkerFraction = direct.ValueOf(in.ScaleDownMinWorkerFraction)
	return out
}

func DataprocAutoscalingPolicySpec_v1beta1_FromProto(mapCtx *direct.MapContext, in *pb.AutoscalingPolicy) *krm.DataprocAutoscalingPolicySpec {
	if in == nil {
		return nil
	}
	out := &krm.DataprocAutoscalingPolicySpec{}
	// MISSING: ID
	// MISSING: Name
	out.BasicAlgorithm = BasicAutoscalingAlgorithm_v1beta1_FromProto(mapCtx, in.GetBasicAlgorithm())
	out.WorkerConfig = InstanceGroupAutoscalingPolicyConfig_v1beta1_FromProto(mapCtx, in.GetWorkerConfig())
	out.SecondaryWorkerConfig = SecondaryInstanceGroupAutoscalingPolicyConfig_v1beta1_FromProto(mapCtx, in.GetSecondaryWorkerConfig())
	out.ClusterType = direct.Enum_FromProto(mapCtx, in.GetClusterType())
	// MISSING: Labels
	return out
}

func DataprocAutoscalingPolicySpec_v1beta1_ToProto(mapCtx *direct.MapContext, in *krm.DataprocAutoscalingPolicySpec) *pb.AutoscalingPolicy {
	if in == nil {
		return nil
	}
	out := &pb.AutoscalingPolicy{}
	// MISSING: ID
	// MISSING: Name
	if oneof := BasicAutoscalingAlgorithm_v1beta1_ToProto(mapCtx, in.BasicAlgorithm); oneof != nil {
		out.Algorithm = &pb.AutoscalingPolicy_BasicAlgorithm{BasicAlgorithm: oneof}
	}
	out.WorkerConfig = InstanceGroupAutoscalingPolicyConfig_v1beta1_ToProto(mapCtx, in.WorkerConfig)
	out.SecondaryWorkerConfig = SecondaryInstanceGroupAutoscalingPolicyConfig_v1beta1_ToProto(mapCtx, in.SecondaryWorkerConfig)
	out.ClusterType = direct.Enum_ToProto[pb.AutoscalingPolicy_ClusterType](mapCtx, in.ClusterType)
	// MISSING: Labels
	return out
}
