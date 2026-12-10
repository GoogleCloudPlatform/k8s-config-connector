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
	computerefs "github.com/GoogleCloudPlatform/k8s-config-connector/apis/compute/refs"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/networkconnectivity/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
)

func NetworkConnectivityServiceConnectionTokenObservedState_FromProto(mapCtx *direct.MapContext, in *networkconnectivitypb.ServiceConnectionToken) *krm.NetworkConnectivityServiceConnectionTokenObservedState {
	if in == nil {
		return nil
	}
	out := &krm.NetworkConnectivityServiceConnectionTokenObservedState{}
	// MISSING: Name
	out.CreateTime = direct.StringTimestamp_FromProto(mapCtx, in.GetCreateTime())
	out.UpdateTime = direct.StringTimestamp_FromProto(mapCtx, in.GetUpdateTime())
	out.Token = direct.LazyPtr(in.GetToken())
	out.ExpireTime = direct.StringTimestamp_FromProto(mapCtx, in.GetExpireTime())
	out.Etag = in.Etag
	return out
}

func NetworkConnectivityServiceConnectionTokenObservedState_ToProto(mapCtx *direct.MapContext, in *krm.NetworkConnectivityServiceConnectionTokenObservedState) *networkconnectivitypb.ServiceConnectionToken {
	if in == nil {
		return nil
	}
	out := &networkconnectivitypb.ServiceConnectionToken{}
	// MISSING: Name
	out.CreateTime = direct.StringTimestamp_ToProto(mapCtx, in.CreateTime)
	out.UpdateTime = direct.StringTimestamp_ToProto(mapCtx, in.UpdateTime)
	out.Token = direct.ValueOf(in.Token)
	out.ExpireTime = direct.StringTimestamp_ToProto(mapCtx, in.ExpireTime)
	out.Etag = in.Etag
	return out
}

func NetworkConnectivityServiceConnectionTokenSpec_FromProto(mapCtx *direct.MapContext, in *networkconnectivitypb.ServiceConnectionToken) *krm.NetworkConnectivityServiceConnectionTokenSpec {
	if in == nil {
		return nil
	}
	out := &krm.NetworkConnectivityServiceConnectionTokenSpec{}
	// MISSING: Name
	out.Labels = in.Labels
	out.Description = direct.LazyPtr(in.GetDescription())
	if in.GetNetwork() != "" {
		out.NetworkRef = &computerefs.ComputeNetworkRef{External: in.GetNetwork()}
	}
	return out
}

func NetworkConnectivityServiceConnectionTokenSpec_ToProto(mapCtx *direct.MapContext, in *krm.NetworkConnectivityServiceConnectionTokenSpec) *networkconnectivitypb.ServiceConnectionToken {
	if in == nil {
		return nil
	}
	out := &networkconnectivitypb.ServiceConnectionToken{}
	// MISSING: Name
	out.Labels = in.Labels
	out.Description = direct.ValueOf(in.Description)
	if in.NetworkRef != nil {
		out.Network = in.NetworkRef.External
	}
	return out
}
