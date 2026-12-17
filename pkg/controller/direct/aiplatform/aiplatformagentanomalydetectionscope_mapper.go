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

package aiplatform

import (
	pb "cloud.google.com/go/aiplatform/apiv1/aiplatformpb"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/aiplatform/v1alpha1"
	loggingv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/logging/v1beta1"
	observabilityv1alpha1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/observability/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
)

func AIPlatformAgentAnomalyDetectionScopeObservedState_FromProto(mapCtx *direct.MapContext, in *pb.AgentAnomalyDetectionScope) *krm.AIPlatformAgentAnomalyDetectionScopeObservedState {
	if in == nil {
		return nil
	}
	out := &krm.AIPlatformAgentAnomalyDetectionScopeObservedState{}
	out.State = direct.Enum_FromProto(mapCtx, in.GetState())
	return out
}

func AIPlatformAgentAnomalyDetectionScopeObservedState_ToProto(mapCtx *direct.MapContext, in *krm.AIPlatformAgentAnomalyDetectionScopeObservedState) *pb.AgentAnomalyDetectionScope {
	if in == nil {
		return nil
	}
	out := &pb.AgentAnomalyDetectionScope{}
	out.State = direct.Enum_ToProto[pb.AgentAnomalyDetectionScope_State](mapCtx, in.State)
	return out
}

func AIPlatformAgentAnomalyDetectionScopeSpec_FromProto(mapCtx *direct.MapContext, in *pb.AgentAnomalyDetectionScope) *krm.AIPlatformAgentAnomalyDetectionScopeSpec {
	if in == nil {
		return nil
	}
	out := &krm.AIPlatformAgentAnomalyDetectionScopeSpec{}
	out.DisplayName = direct.LazyPtr(in.GetDisplayName())

	if v := in.GetLogBuckets(); len(v) != 0 {
		for i := range v {
			out.LogBucketRefs = append(out.LogBucketRefs, loggingv1beta1.LoggingLogBucketRef{External: v[i]})
		}
	}

	if v := in.GetObservabilityBuckets(); len(v) != 0 {
		for i := range v {
			out.ObservabilityBucketRefs = append(out.ObservabilityBucketRefs, observabilityv1alpha1.ObservabilityDatasetRef{External: v[i]})
		}
	}

	out.AutoEnroll = direct.LazyPtr(in.GetAutoEnroll())
	out.EncryptionSpec = EncryptionSpec_FromProto(mapCtx, in.GetEncryptionSpec())
	return out
}

func AIPlatformAgentAnomalyDetectionScopeSpec_ToProto(mapCtx *direct.MapContext, in *krm.AIPlatformAgentAnomalyDetectionScopeSpec) *pb.AgentAnomalyDetectionScope {
	if in == nil {
		return nil
	}
	out := &pb.AgentAnomalyDetectionScope{}
	out.DisplayName = direct.ValueOf(in.DisplayName)

	if v := in.LogBucketRefs; len(v) != 0 {
		for i := range v {
			out.LogBuckets = append(out.LogBuckets, v[i].External)
		}
	}

	if v := in.ObservabilityBucketRefs; len(v) != 0 {
		for i := range v {
			out.ObservabilityBuckets = append(out.ObservabilityBuckets, v[i].External)
		}
	}

	out.AutoEnroll = direct.ValueOf(in.AutoEnroll)
	out.EncryptionSpec = EncryptionSpec_ToProto(mapCtx, in.EncryptionSpec)
	return out
}
