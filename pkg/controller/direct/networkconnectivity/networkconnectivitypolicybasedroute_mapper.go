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

func NetworkConnectivityPolicyBasedRouteObservedState_FromProto(mapCtx *direct.MapContext, in *networkconnectivitypb.PolicyBasedRoute) *krm.NetworkConnectivityPolicyBasedRouteObservedState {
	if in == nil {
		return nil
	}
	out := &krm.NetworkConnectivityPolicyBasedRouteObservedState{}
	// MISSING: Name
	out.CreateTime = direct.StringTimestamp_FromProto(mapCtx, in.GetCreateTime())
	out.UpdateTime = direct.StringTimestamp_FromProto(mapCtx, in.GetUpdateTime())
	out.Warnings = direct.Slice_FromProto(mapCtx, in.Warnings, PolicyBasedRoute_WarningsObservedState_FromProto)
	out.SelfLink = direct.LazyPtr(in.GetSelfLink())
	out.Kind = direct.LazyPtr(in.GetKind())
	return out
}

func NetworkConnectivityPolicyBasedRouteObservedState_ToProto(mapCtx *direct.MapContext, in *krm.NetworkConnectivityPolicyBasedRouteObservedState) *networkconnectivitypb.PolicyBasedRoute {
	if in == nil {
		return nil
	}
	out := &networkconnectivitypb.PolicyBasedRoute{}
	// MISSING: Name
	out.CreateTime = direct.StringTimestamp_ToProto(mapCtx, in.CreateTime)
	out.UpdateTime = direct.StringTimestamp_ToProto(mapCtx, in.UpdateTime)
	out.Warnings = direct.Slice_ToProto(mapCtx, in.Warnings, PolicyBasedRoute_WarningsObservedState_ToProto)
	out.SelfLink = direct.ValueOf(in.SelfLink)
	out.Kind = direct.ValueOf(in.Kind)
	return out
}

func NetworkConnectivityPolicyBasedRouteSpec_FromProto(mapCtx *direct.MapContext, in *networkconnectivitypb.PolicyBasedRoute) *krm.NetworkConnectivityPolicyBasedRouteSpec {
	if in == nil {
		return nil
	}
	out := &krm.NetworkConnectivityPolicyBasedRouteSpec{}
	out.VirtualMachine = PolicyBasedRoute_VirtualMachine_FromProto(mapCtx, in.GetVirtualMachine())
	out.InterconnectAttachment = PolicyBasedRoute_InterconnectAttachment_FromProto(mapCtx, in.GetInterconnectAttachment())
	out.NextHopIlbIP = direct.LazyPtr(in.GetNextHopIlbIp())
	out.NextHopOtherRoutes = direct.Enum_FromProto(mapCtx, in.GetNextHopOtherRoutes())
	// MISSING: Name
	out.Labels = in.Labels
	out.Description = direct.LazyPtr(in.GetDescription())
	if in.GetNetwork() != "" {
		out.NetworkRef = &computerefs.ComputeNetworkRef{External: in.GetNetwork()}
	}
	out.Filter = PolicyBasedRoute_Filter_FromProto(mapCtx, in.GetFilter())
	out.Priority = direct.LazyPtr(in.GetPriority())
	return out
}

func NetworkConnectivityPolicyBasedRouteSpec_NextHopIlbIp_ToProto(mapCtx *direct.MapContext, in *string) *networkconnectivitypb.PolicyBasedRoute_NextHopIlbIp {
	if in == nil {
		return nil
	}
	return &networkconnectivitypb.PolicyBasedRoute_NextHopIlbIp{NextHopIlbIp: *in}
}

func NetworkConnectivityPolicyBasedRouteSpec_NextHopOtherRoutes_ToProto(mapCtx *direct.MapContext, in *string) *networkconnectivitypb.PolicyBasedRoute_NextHopOtherRoutes {
	if in == nil {
		return nil
	}
	return &networkconnectivitypb.PolicyBasedRoute_NextHopOtherRoutes{NextHopOtherRoutes: direct.Enum_ToProto[networkconnectivitypb.PolicyBasedRoute_OtherRoutes](mapCtx, in)}
}

func NetworkConnectivityPolicyBasedRouteSpec_ToProto(mapCtx *direct.MapContext, in *krm.NetworkConnectivityPolicyBasedRouteSpec) *networkconnectivitypb.PolicyBasedRoute {
	if in == nil {
		return nil
	}
	out := &networkconnectivitypb.PolicyBasedRoute{}
	if oneof := PolicyBasedRoute_VirtualMachine_ToProto(mapCtx, in.VirtualMachine); oneof != nil {
		out.Target = &networkconnectivitypb.PolicyBasedRoute_VirtualMachine_{VirtualMachine: oneof}
	}
	if oneof := PolicyBasedRoute_InterconnectAttachment_ToProto(mapCtx, in.InterconnectAttachment); oneof != nil {
		out.Target = &networkconnectivitypb.PolicyBasedRoute_InterconnectAttachment_{InterconnectAttachment: oneof}
	}
	if oneof := NetworkConnectivityPolicyBasedRouteSpec_NextHopIlbIp_ToProto(mapCtx, in.NextHopIlbIP); oneof != nil {
		out.NextHop = oneof
	}
	if oneof := NetworkConnectivityPolicyBasedRouteSpec_NextHopOtherRoutes_ToProto(mapCtx, in.NextHopOtherRoutes); oneof != nil {
		out.NextHop = oneof
	}
	// MISSING: Name
	out.Labels = in.Labels
	out.Description = direct.ValueOf(in.Description)
	if in.NetworkRef != nil {
		out.Network = in.NetworkRef.External
	}
	out.Filter = PolicyBasedRoute_Filter_ToProto(mapCtx, in.Filter)
	out.Priority = direct.ValueOf(in.Priority)
	return out
}

func PolicyBasedRoute_Filter_FromProto(mapCtx *direct.MapContext, in *networkconnectivitypb.PolicyBasedRoute_Filter) *krm.PolicyBasedRoute_Filter {
	if in == nil {
		return nil
	}
	out := &krm.PolicyBasedRoute_Filter{}
	out.IPProtocol = direct.LazyPtr(in.GetIpProtocol())
	out.SrcRange = direct.LazyPtr(in.GetSrcRange())
	out.DestRange = direct.LazyPtr(in.GetDestRange())
	out.ProtocolVersion = direct.Enum_FromProto(mapCtx, in.GetProtocolVersion())
	return out
}

func PolicyBasedRoute_Filter_ToProto(mapCtx *direct.MapContext, in *krm.PolicyBasedRoute_Filter) *networkconnectivitypb.PolicyBasedRoute_Filter {
	if in == nil {
		return nil
	}
	out := &networkconnectivitypb.PolicyBasedRoute_Filter{}
	out.IpProtocol = direct.ValueOf(in.IPProtocol)
	out.SrcRange = direct.ValueOf(in.SrcRange)
	out.DestRange = direct.ValueOf(in.DestRange)
	out.ProtocolVersion = direct.Enum_ToProto[networkconnectivitypb.PolicyBasedRoute_Filter_ProtocolVersion](mapCtx, in.ProtocolVersion)
	return out
}

func PolicyBasedRoute_InterconnectAttachment_FromProto(mapCtx *direct.MapContext, in *networkconnectivitypb.PolicyBasedRoute_InterconnectAttachment) *krm.PolicyBasedRoute_InterconnectAttachment {
	if in == nil {
		return nil
	}
	out := &krm.PolicyBasedRoute_InterconnectAttachment{}
	out.Region = direct.LazyPtr(in.GetRegion())
	return out
}

func PolicyBasedRoute_InterconnectAttachment_ToProto(mapCtx *direct.MapContext, in *krm.PolicyBasedRoute_InterconnectAttachment) *networkconnectivitypb.PolicyBasedRoute_InterconnectAttachment {
	if in == nil {
		return nil
	}
	out := &networkconnectivitypb.PolicyBasedRoute_InterconnectAttachment{}
	out.Region = direct.ValueOf(in.Region)
	return out
}

func PolicyBasedRoute_VirtualMachine_FromProto(mapCtx *direct.MapContext, in *networkconnectivitypb.PolicyBasedRoute_VirtualMachine) *krm.PolicyBasedRoute_VirtualMachine {
	if in == nil {
		return nil
	}
	out := &krm.PolicyBasedRoute_VirtualMachine{}
	out.Tags = in.Tags
	return out
}

func PolicyBasedRoute_VirtualMachine_ToProto(mapCtx *direct.MapContext, in *krm.PolicyBasedRoute_VirtualMachine) *networkconnectivitypb.PolicyBasedRoute_VirtualMachine {
	if in == nil {
		return nil
	}
	out := &networkconnectivitypb.PolicyBasedRoute_VirtualMachine{}
	out.Tags = in.Tags
	return out
}

func PolicyBasedRoute_WarningsObservedState_FromProto(mapCtx *direct.MapContext, in *networkconnectivitypb.PolicyBasedRoute_Warnings) *krm.PolicyBasedRoute_WarningsObservedState {
	if in == nil {
		return nil
	}
	out := &krm.PolicyBasedRoute_WarningsObservedState{}
	out.Code = direct.Enum_FromProto(mapCtx, in.GetCode())
	out.Data = in.Data
	out.WarningMessage = direct.LazyPtr(in.GetWarningMessage())
	return out
}

func PolicyBasedRoute_WarningsObservedState_ToProto(mapCtx *direct.MapContext, in *krm.PolicyBasedRoute_WarningsObservedState) *networkconnectivitypb.PolicyBasedRoute_Warnings {
	if in == nil {
		return nil
	}
	out := &networkconnectivitypb.PolicyBasedRoute_Warnings{}
	out.Code = direct.Enum_ToProto[networkconnectivitypb.PolicyBasedRoute_Warnings_Code](mapCtx, in.Code)
	out.Data = in.Data
	out.WarningMessage = direct.ValueOf(in.WarningMessage)
	return out
}
