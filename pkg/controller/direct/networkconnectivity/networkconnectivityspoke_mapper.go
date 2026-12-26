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
	krmnetworkconnectivityv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/networkconnectivity/v1beta1"
	pb "github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/generated/mockgcp/cloud/networkconnectivity/v1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
)

// Handcoded mapping for SpokeLinkedInterconnectAttachments.Uris:
// Maps between []string in GCP proto and []SpokeInterconnectAttachmentRef in KRM.
func SpokeLinkedInterconnectAttachments_Uris_FromProto(mapCtx *direct.MapContext, in []string) []krmnetworkconnectivityv1beta1.SpokeInterconnectAttachmentRef {
	if in == nil {
		return nil
	}
	out := make([]krmnetworkconnectivityv1beta1.SpokeInterconnectAttachmentRef, len(in))
	for i, u := range in {
		out[i] = krmnetworkconnectivityv1beta1.SpokeInterconnectAttachmentRef{External: u}
	}
	return out
}

func SpokeLinkedInterconnectAttachments_Uris_ToProto(mapCtx *direct.MapContext, in []krmnetworkconnectivityv1beta1.SpokeInterconnectAttachmentRef) []string {
	if in == nil {
		return nil
	}
	out := make([]string, len(in))
	for i, ref := range in {
		out[i] = ref.External
	}
	return out
}

func SpokeLinkedInterconnectAttachments_ToProto(mapCtx *direct.MapContext, in *krmnetworkconnectivityv1beta1.SpokeLinkedInterconnectAttachments) *pb.LinkedInterconnectAttachments {
	if in == nil {
		return nil
	}
	out := &pb.LinkedInterconnectAttachments{}
	out.SiteToSiteDataTransfer = in.SiteToSiteDataTransfer
	out.Uris = SpokeLinkedInterconnectAttachments_Uris_ToProto(mapCtx, in.Uris)
	return out
}

func SpokeLinkedRouterApplianceInstances_ToProto(mapCtx *direct.MapContext, in *krmnetworkconnectivityv1beta1.SpokeLinkedRouterApplianceInstances) *pb.LinkedRouterApplianceInstances {
	if in == nil {
		return nil
	}
	out := &pb.LinkedRouterApplianceInstances{}
	out.Instances = direct.Slice_ToProto(mapCtx, in.Instances, SpokeInstances_ToProto)
	out.SiteToSiteDataTransfer = in.SiteToSiteDataTransfer
	return out
}

// Handcoded mapping for SpokeLinkedVPNTunnels.Uris:
// Maps between []string in GCP proto and []SpokeVPNTunnelRef in KRM.
func SpokeLinkedVPNTunnels_Uris_FromProto(mapCtx *direct.MapContext, in []string) []krmnetworkconnectivityv1beta1.SpokeVPNTunnelRef {
	if in == nil {
		return nil
	}
	out := make([]krmnetworkconnectivityv1beta1.SpokeVPNTunnelRef, len(in))
	for i, u := range in {
		out[i] = krmnetworkconnectivityv1beta1.SpokeVPNTunnelRef{External: u}
	}
	return out
}

func SpokeLinkedVPNTunnels_Uris_ToProto(mapCtx *direct.MapContext, in []krmnetworkconnectivityv1beta1.SpokeVPNTunnelRef) []string {
	if in == nil {
		return nil
	}
	out := make([]string, len(in))
	for i, ref := range in {
		out[i] = ref.External
	}
	return out
}

func SpokeLinkedVPNTunnels_ToProto(mapCtx *direct.MapContext, in *krmnetworkconnectivityv1beta1.SpokeLinkedVPNTunnels) *pb.LinkedVpnTunnels {
	if in == nil {
		return nil
	}
	out := &pb.LinkedVpnTunnels{}
	out.SiteToSiteDataTransfer = in.SiteToSiteDataTransfer
	out.Uris = SpokeLinkedVPNTunnels_Uris_ToProto(mapCtx, in.Uris)
	return out
}
