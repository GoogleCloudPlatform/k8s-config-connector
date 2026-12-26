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

package clouddeploy

import (
	pb "cloud.google.com/go/deploy/apiv1/deploypb"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/clouddeploy/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
)

// ExecutionConfigObservedState_v1alpha1_FromProto maps pb.ExecutionConfig to KRM.
// Handcoded to recognize execution environment usage enum value 6 ("ANALYSIS")
// in TargetSnapshots returned by Cloud Deploy API.
func ExecutionConfigObservedState_v1alpha1_FromProto(mapCtx *direct.MapContext, in *pb.ExecutionConfig) *krm.ExecutionConfigObservedState {
	if in == nil {
		return nil
	}
	out := &krm.ExecutionConfigObservedState{}
	for _, u := range in.Usages {
		if int32(u) == 6 {
			out.Usages = append(out.Usages, "ANALYSIS")
		} else if s := direct.ZeroBasedEnum_FromProto(mapCtx, u); s != nil {
			out.Usages = append(out.Usages, *s)
		}
	}
	out.DefaultPool = DefaultPoolObservedState_v1alpha1_FromProto(mapCtx, in.GetDefaultPool())
	out.PrivatePool = PrivatePoolObservedState_v1alpha1_FromProto(mapCtx, in.GetPrivatePool())
	out.WorkerPool = direct.LazyPtr(in.GetWorkerPool())
	out.ExecutionTimeout = direct.StringDuration_FromProto(mapCtx, in.GetExecutionTimeout())
	out.ArtifactStorage = direct.LazyPtr(in.GetArtifactStorage())
	out.ServiceAccount = direct.LazyPtr(in.GetServiceAccount())
	out.Verbose = direct.LazyPtr(in.GetVerbose())
	return out
}

// ExecutionConfigObservedState_v1alpha1_ToProto maps KRM ExecutionConfigObservedState to pb.ExecutionConfig.
func ExecutionConfigObservedState_v1alpha1_ToProto(mapCtx *direct.MapContext, in *krm.ExecutionConfigObservedState) *pb.ExecutionConfig {
	if in == nil {
		return nil
	}
	out := &pb.ExecutionConfig{}
	for _, s := range in.Usages {
		if s == "ANALYSIS" {
			out.Usages = append(out.Usages, pb.ExecutionConfig_ExecutionEnvironmentUsage(6))
		} else {
			u := direct.Enum_ToProto[pb.ExecutionConfig_ExecutionEnvironmentUsage](mapCtx, &s)
			out.Usages = append(out.Usages, u)
		}
	}
	if oneof := DefaultPoolObservedState_v1alpha1_ToProto(mapCtx, in.DefaultPool); oneof != nil {
		out.ExecutionEnvironment = &pb.ExecutionConfig_DefaultPool{DefaultPool: oneof}
	}
	if oneof := PrivatePoolObservedState_v1alpha1_ToProto(mapCtx, in.PrivatePool); oneof != nil {
		out.ExecutionEnvironment = &pb.ExecutionConfig_PrivatePool{PrivatePool: oneof}
	}
	out.WorkerPool = direct.ValueOf(in.WorkerPool)
	out.ExecutionTimeout = direct.StringDuration_ToProto(mapCtx, in.ExecutionTimeout)
	out.ArtifactStorage = direct.ValueOf(in.ArtifactStorage)
	out.ServiceAccount = direct.ValueOf(in.ServiceAccount)
	out.Verbose = direct.ValueOf(in.Verbose)
	return out
}
