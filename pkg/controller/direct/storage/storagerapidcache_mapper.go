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

func StorageRapidCacheSpec_FromProto(mapCtx *direct.MapContext, in *pb.RapidCache) *krm.StorageRapidCacheSpec {
	if in == nil {
		return nil
	}
	out := &krm.StorageRapidCacheSpec{}
	out.Zone = direct.LazyPtr(in.GetZone())
	out.CacheType = direct.LazyPtr(in.GetCacheType())
	out.TTL = direct.StringDuration_FromProto(mapCtx, in.GetTtl())
	out.AdmissionPolicy = direct.LazyPtr(in.GetAdmissionPolicy())
	return out
}

func StorageRapidCacheSpec_ToProto(mapCtx *direct.MapContext, in *krm.StorageRapidCacheSpec) *pb.RapidCache {
	if in == nil {
		return nil
	}
	out := &pb.RapidCache{}
	out.Zone = direct.ValueOf(in.Zone)
	out.CacheType = direct.ValueOf(in.CacheType)
	out.Ttl = direct.StringDuration_ToProto(mapCtx, in.TTL)
	out.AdmissionPolicy = direct.ValueOf(in.AdmissionPolicy)
	return out
}

func StorageRapidCacheObservedState_FromProto(mapCtx *direct.MapContext, in *pb.RapidCache) *krm.StorageRapidCacheObservedState {
	if in == nil {
		return nil
	}
	out := &krm.StorageRapidCacheObservedState{}
	out.State = direct.LazyPtr(in.GetState())
	out.CreateTime = direct.StringTimestamp_FromProto(mapCtx, in.GetCreateTime())
	out.UpdateTime = direct.StringTimestamp_FromProto(mapCtx, in.GetUpdateTime())
	pendingUpdate := in.GetPendingUpdate()
	out.PendingUpdate = &pendingUpdate
	return out
}

func StorageRapidCacheObservedState_ToProto(mapCtx *direct.MapContext, in *krm.StorageRapidCacheObservedState) *pb.RapidCache {
	if in == nil {
		return nil
	}
	out := &pb.RapidCache{}
	out.State = direct.ValueOf(in.State)
	out.CreateTime = direct.StringTimestamp_ToProto(mapCtx, in.CreateTime)
	out.UpdateTime = direct.StringTimestamp_ToProto(mapCtx, in.UpdateTime)
	out.PendingUpdate = direct.ValueOf(in.PendingUpdate)
	return out
}
