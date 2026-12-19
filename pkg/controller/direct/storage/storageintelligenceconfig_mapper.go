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

package storage

import (
	pb "cloud.google.com/go/storage/control/apiv2/controlpb"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/storage/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
)

func IntelligenceConfig_EffectiveIntelligenceConfigObservedState_FromProto(mapCtx *direct.MapContext, in *pb.IntelligenceConfig_EffectiveIntelligenceConfig) *krm.IntelligenceConfig_EffectiveIntelligenceConfigObservedState {
	if in == nil {
		return nil
	}
	out := &krm.IntelligenceConfig_EffectiveIntelligenceConfigObservedState{}
	out.EffectiveEdition = direct.Enum_FromProto(mapCtx, in.GetEffectiveEdition())
	out.IntelligenceConfig = direct.LazyPtr(in.GetIntelligenceConfig())
	return out
}

func IntelligenceConfig_EffectiveIntelligenceConfigObservedState_ToProto(mapCtx *direct.MapContext, in *krm.IntelligenceConfig_EffectiveIntelligenceConfigObservedState) *pb.IntelligenceConfig_EffectiveIntelligenceConfig {
	if in == nil {
		return nil
	}
	out := &pb.IntelligenceConfig_EffectiveIntelligenceConfig{}
	out.EffectiveEdition = direct.Enum_ToProto[pb.IntelligenceConfig_EffectiveIntelligenceConfig_EffectiveEdition](mapCtx, in.EffectiveEdition)
	out.IntelligenceConfig = direct.ValueOf(in.IntelligenceConfig)
	return out
}

func IntelligenceConfig_Filter_FromProto(mapCtx *direct.MapContext, in *pb.IntelligenceConfig_Filter) *krm.IntelligenceConfig_Filter {
	if in == nil {
		return nil
	}
	out := &krm.IntelligenceConfig_Filter{}
	out.IncludedCloudStorageLocations = IntelligenceConfig_Filter_CloudStorageLocations_FromProto(mapCtx, in.GetIncludedCloudStorageLocations())
	out.ExcludedCloudStorageLocations = IntelligenceConfig_Filter_CloudStorageLocations_FromProto(mapCtx, in.GetExcludedCloudStorageLocations())
	out.IncludedCloudStorageBuckets = IntelligenceConfig_Filter_CloudStorageBuckets_FromProto(mapCtx, in.GetIncludedCloudStorageBuckets())
	out.ExcludedCloudStorageBuckets = IntelligenceConfig_Filter_CloudStorageBuckets_FromProto(mapCtx, in.GetExcludedCloudStorageBuckets())
	return out
}

func IntelligenceConfig_Filter_ToProto(mapCtx *direct.MapContext, in *krm.IntelligenceConfig_Filter) *pb.IntelligenceConfig_Filter {
	if in == nil {
		return nil
	}
	out := &pb.IntelligenceConfig_Filter{}
	if oneof := IntelligenceConfig_Filter_CloudStorageLocations_ToProto(mapCtx, in.IncludedCloudStorageLocations); oneof != nil {
		out.CloudStorageLocations = &pb.IntelligenceConfig_Filter_IncludedCloudStorageLocations{IncludedCloudStorageLocations: oneof}
	}
	if oneof := IntelligenceConfig_Filter_CloudStorageLocations_ToProto(mapCtx, in.ExcludedCloudStorageLocations); oneof != nil {
		out.CloudStorageLocations = &pb.IntelligenceConfig_Filter_ExcludedCloudStorageLocations{ExcludedCloudStorageLocations: oneof}
	}
	if oneof := IntelligenceConfig_Filter_CloudStorageBuckets_ToProto(mapCtx, in.IncludedCloudStorageBuckets); oneof != nil {
		out.CloudStorageBuckets = &pb.IntelligenceConfig_Filter_IncludedCloudStorageBuckets{IncludedCloudStorageBuckets: oneof}
	}
	if oneof := IntelligenceConfig_Filter_CloudStorageBuckets_ToProto(mapCtx, in.ExcludedCloudStorageBuckets); oneof != nil {
		out.CloudStorageBuckets = &pb.IntelligenceConfig_Filter_ExcludedCloudStorageBuckets{ExcludedCloudStorageBuckets: oneof}
	}
	return out
}

func IntelligenceConfig_Filter_CloudStorageBuckets_FromProto(mapCtx *direct.MapContext, in *pb.IntelligenceConfig_Filter_CloudStorageBuckets) *krm.IntelligenceConfig_Filter_CloudStorageBuckets {
	if in == nil {
		return nil
	}
	out := &krm.IntelligenceConfig_Filter_CloudStorageBuckets{}
	out.BucketIDRegexes = in.BucketIdRegexes
	return out
}

func IntelligenceConfig_Filter_CloudStorageBuckets_ToProto(mapCtx *direct.MapContext, in *krm.IntelligenceConfig_Filter_CloudStorageBuckets) *pb.IntelligenceConfig_Filter_CloudStorageBuckets {
	if in == nil {
		return nil
	}
	out := &pb.IntelligenceConfig_Filter_CloudStorageBuckets{}
	out.BucketIdRegexes = in.BucketIDRegexes
	return out
}

func IntelligenceConfig_Filter_CloudStorageLocations_FromProto(mapCtx *direct.MapContext, in *pb.IntelligenceConfig_Filter_CloudStorageLocations) *krm.IntelligenceConfig_Filter_CloudStorageLocations {
	if in == nil {
		return nil
	}
	out := &krm.IntelligenceConfig_Filter_CloudStorageLocations{}
	out.Locations = in.Locations
	return out
}

func IntelligenceConfig_Filter_CloudStorageLocations_ToProto(mapCtx *direct.MapContext, in *krm.IntelligenceConfig_Filter_CloudStorageLocations) *pb.IntelligenceConfig_Filter_CloudStorageLocations {
	if in == nil {
		return nil
	}
	out := &pb.IntelligenceConfig_Filter_CloudStorageLocations{}
	out.Locations = in.Locations
	return out
}

func IntelligenceConfig_TrialConfigObservedState_FromProto(mapCtx *direct.MapContext, in *pb.IntelligenceConfig_TrialConfig) *krm.IntelligenceConfig_TrialConfigObservedState {
	if in == nil {
		return nil
	}
	out := &krm.IntelligenceConfig_TrialConfigObservedState{}
	out.ExpireTime = direct.StringTimestamp_FromProto(mapCtx, in.GetExpireTime())
	return out
}

func IntelligenceConfig_TrialConfigObservedState_ToProto(mapCtx *direct.MapContext, in *krm.IntelligenceConfig_TrialConfigObservedState) *pb.IntelligenceConfig_TrialConfig {
	if in == nil {
		return nil
	}
	out := &pb.IntelligenceConfig_TrialConfig{}
	out.ExpireTime = direct.StringTimestamp_ToProto(mapCtx, in.ExpireTime)
	return out
}

func StorageIntelligenceConfigObservedState_FromProto(mapCtx *direct.MapContext, in *pb.IntelligenceConfig) *krm.StorageIntelligenceConfigObservedState {
	if in == nil {
		return nil
	}
	out := &krm.StorageIntelligenceConfigObservedState{}
	out.UpdateTime = direct.StringTimestamp_FromProto(mapCtx, in.GetUpdateTime())
	out.EffectiveIntelligenceConfig = IntelligenceConfig_EffectiveIntelligenceConfigObservedState_FromProto(mapCtx, in.GetEffectiveIntelligenceConfig())
	out.TrialConfig = IntelligenceConfig_TrialConfigObservedState_FromProto(mapCtx, in.GetTrialConfig())
	return out
}

func StorageIntelligenceConfigObservedState_ToProto(mapCtx *direct.MapContext, in *krm.StorageIntelligenceConfigObservedState) *pb.IntelligenceConfig {
	if in == nil {
		return nil
	}
	out := &pb.IntelligenceConfig{}
	out.UpdateTime = direct.StringTimestamp_ToProto(mapCtx, in.UpdateTime)
	out.EffectiveIntelligenceConfig = IntelligenceConfig_EffectiveIntelligenceConfigObservedState_ToProto(mapCtx, in.EffectiveIntelligenceConfig)
	out.TrialConfig = IntelligenceConfig_TrialConfigObservedState_ToProto(mapCtx, in.TrialConfig)
	return out
}

func StorageIntelligenceConfigSpec_FromProto(mapCtx *direct.MapContext, in *pb.IntelligenceConfig) *krm.StorageIntelligenceConfigSpec {
	if in == nil {
		return nil
	}
	out := &krm.StorageIntelligenceConfigSpec{}
	out.EditionConfig = direct.Enum_FromProto(mapCtx, in.GetEditionConfig())
	out.Filter = IntelligenceConfig_Filter_FromProto(mapCtx, in.GetFilter())
	return out
}

func StorageIntelligenceConfigSpec_ToProto(mapCtx *direct.MapContext, in *krm.StorageIntelligenceConfigSpec) *pb.IntelligenceConfig {
	if in == nil {
		return nil
	}
	out := &pb.IntelligenceConfig{}
	out.EditionConfig = direct.Enum_ToProto[pb.IntelligenceConfig_EditionConfig](mapCtx, in.EditionConfig)
	out.Filter = IntelligenceConfig_Filter_ToProto(mapCtx, in.Filter)
	return out
}
