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

package networkconnectivity

import (
	pb "cloud.google.com/go/networkconnectivity/apiv1/networkconnectivitypb"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/networkconnectivity/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
)

func AutoAccept_FromProto(mapCtx *direct.MapContext, in *pb.AutoAccept) *krm.AutoAccept {
	if in == nil {
		return nil
	}
	out := &krm.AutoAccept{}
	out.AutoAcceptProjects = in.AutoAcceptProjects
	return out
}

func AutoAccept_ToProto(mapCtx *direct.MapContext, in *krm.AutoAccept) *pb.AutoAccept {
	if in == nil {
		return nil
	}
	out := &pb.AutoAccept{}
	out.AutoAcceptProjects = in.AutoAcceptProjects
	return out
}

func NetworkConnectivityGroupObservedState_FromProto(mapCtx *direct.MapContext, in *pb.Group) *krm.NetworkConnectivityGroupObservedState {
	if in == nil {
		return nil
	}
	out := &krm.NetworkConnectivityGroupObservedState{}
	// MISSING: Name
	out.CreateTime = direct.StringTimestamp_FromProto(mapCtx, in.GetCreateTime())
	out.UpdateTime = direct.StringTimestamp_FromProto(mapCtx, in.GetUpdateTime())
	out.Uid = direct.LazyPtr(in.GetUid())
	out.State = direct.Enum_FromProto(mapCtx, in.GetState())
	out.RouteTable = direct.LazyPtr(in.GetRouteTable())
	return out
}

func NetworkConnectivityGroupObservedState_ToProto(mapCtx *direct.MapContext, in *krm.NetworkConnectivityGroupObservedState) *pb.Group {
	if in == nil {
		return nil
	}
	out := &pb.Group{}
	// MISSING: Name
	out.CreateTime = direct.StringTimestamp_ToProto(mapCtx, in.CreateTime)
	out.UpdateTime = direct.StringTimestamp_ToProto(mapCtx, in.UpdateTime)
	out.Uid = direct.ValueOf(in.Uid)
	out.State = direct.Enum_ToProto[pb.State](mapCtx, in.State)
	out.RouteTable = direct.ValueOf(in.RouteTable)
	return out
}

func NetworkConnectivityGroupSpec_FromProto(mapCtx *direct.MapContext, in *pb.Group) *krm.NetworkConnectivityGroupSpec {
	if in == nil {
		return nil
	}
	out := &krm.NetworkConnectivityGroupSpec{}
	// MISSING: Name
	out.Labels = in.Labels
	out.Description = direct.LazyPtr(in.GetDescription())
	out.AutoAccept = AutoAccept_FromProto(mapCtx, in.GetAutoAccept())
	return out
}

func NetworkConnectivityGroupSpec_ToProto(mapCtx *direct.MapContext, in *krm.NetworkConnectivityGroupSpec) *pb.Group {
	if in == nil {
		return nil
	}
	out := &pb.Group{}
	// MISSING: Name
	out.Labels = in.Labels
	out.Description = direct.ValueOf(in.Description)
	out.AutoAccept = AutoAccept_ToProto(mapCtx, in.AutoAccept)
	return out
}
