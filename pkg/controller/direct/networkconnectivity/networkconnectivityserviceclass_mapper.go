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
	networkconnectivitypb "cloud.google.com/go/networkconnectivity/apiv1/networkconnectivitypb"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/networkconnectivity/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
)

func NetworkConnectivityServiceClassObservedState_FromProto(mapCtx *direct.MapContext, in *networkconnectivitypb.ServiceClass) *krm.NetworkConnectivityServiceClassObservedState {
	if in == nil {
		return nil
	}
	out := &krm.NetworkConnectivityServiceClassObservedState{}
	out.ServiceClass = direct.LazyPtr(in.GetServiceClass())
	out.CreateTime = direct.StringTimestamp_FromProto(mapCtx, in.GetCreateTime())
	out.UpdateTime = direct.StringTimestamp_FromProto(mapCtx, in.GetUpdateTime())
	out.Etag = in.Etag
	return out
}

func NetworkConnectivityServiceClassObservedState_ToProto(mapCtx *direct.MapContext, in *krm.NetworkConnectivityServiceClassObservedState) *networkconnectivitypb.ServiceClass {
	if in == nil {
		return nil
	}
	out := &networkconnectivitypb.ServiceClass{}
	out.ServiceClass = direct.ValueOf(in.ServiceClass)
	out.CreateTime = direct.StringTimestamp_ToProto(mapCtx, in.CreateTime)
	out.UpdateTime = direct.StringTimestamp_ToProto(mapCtx, in.UpdateTime)
	out.Etag = in.Etag
	return out
}

func NetworkConnectivityServiceClassSpec_FromProto(mapCtx *direct.MapContext, in *networkconnectivitypb.ServiceClass) *krm.NetworkConnectivityServiceClassSpec {
	if in == nil {
		return nil
	}
	out := &krm.NetworkConnectivityServiceClassSpec{}
	out.Labels = in.Labels
	out.Description = direct.LazyPtr(in.GetDescription())
	return out
}

func NetworkConnectivityServiceClassSpec_ToProto(mapCtx *direct.MapContext, in *krm.NetworkConnectivityServiceClassSpec) *networkconnectivitypb.ServiceClass {
	if in == nil {
		return nil
	}
	out := &networkconnectivitypb.ServiceClass{}
	out.Labels = in.Labels
	out.Description = direct.ValueOf(in.Description)
	return out
}
