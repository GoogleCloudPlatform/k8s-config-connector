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

package networkservices

import (
	pb "cloud.google.com/go/networkservices/apiv1/networkservicespb"
	certificatemanagerv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/certificatemanager/v1beta1"
	computerefs "github.com/GoogleCloudPlatform/k8s-config-connector/apis/compute/refs"
	computev1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/compute/v1beta1"
	networksecurityv1alpha1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/networksecurity/v1alpha1"
	networksecurityv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/networksecurity/v1beta1"
	krmnetworkservicesv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/networkservices/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
)

// NetworkServicesGatewaySpec_FromProto converts a Proto Gateway message to a KRM NetworkServicesGatewaySpec.
// Handcoded because of type mismatch in Ports field ([]int32 vs []int64) and custom reference types.
func NetworkServicesGatewaySpec_FromProto(mapCtx *direct.MapContext, in *pb.Gateway) *krmnetworkservicesv1beta1.NetworkServicesGatewaySpec {
	if in == nil {
		return nil
	}
	out := &krmnetworkservicesv1beta1.NetworkServicesGatewaySpec{}
	out.Addresses = in.Addresses
	if in.CertificateUrls != nil {
		out.CertificateRefs = make([]certificatemanagerv1beta1.CertificateManagerCertificateRef, len(in.CertificateUrls))
		for i, u := range in.CertificateUrls {
			out.CertificateRefs[i] = certificatemanagerv1beta1.CertificateManagerCertificateRef{
				External: u,
			}
		}
	}
	out.Description = direct.LazyPtr(in.GetDescription())
	if in.GetGatewaySecurityPolicy() != "" {
		out.GatewaySecurityPolicyRef = &networksecurityv1alpha1.NetworkSecurityGatewaySecurityPolicyRef{
			External: in.GetGatewaySecurityPolicy(),
		}
	}
	if in.GetNetwork() != "" {
		out.NetworkRef = &computerefs.ComputeNetworkRef{
			External: in.GetNetwork(),
		}
	}
	if in.Ports != nil {
		out.Ports = make([]int64, len(in.Ports))
		for i, p := range in.Ports {
			out.Ports[i] = int64(p)
		}
	}
	out.RoutingMode = direct.Enum_FromProto(mapCtx, in.GetRoutingMode())
	out.Scope = in.GetScope()
	if in.GetServerTlsPolicy() != "" {
		out.ServerTlsPolicyRef = &networksecurityv1beta1.NetworkSecurityServerTLSPolicyRef{
			External: in.GetServerTlsPolicy(),
		}
	}
	if in.GetSubnetwork() != "" {
		out.SubnetworkRef = &computev1beta1.ComputeSubnetworkRef{
			External: in.GetSubnetwork(),
		}
	}
	out.Type = direct.Enum_FromProto(mapCtx, in.GetType())
	return out
}

// NetworkServicesGatewaySpec_ToProto converts a KRM NetworkServicesGatewaySpec to a Proto Gateway message.
// Handcoded because of type mismatch in Ports field ([]int64 vs []int32) and custom reference types.
func NetworkServicesGatewaySpec_ToProto(mapCtx *direct.MapContext, in *krmnetworkservicesv1beta1.NetworkServicesGatewaySpec) *pb.Gateway {
	if in == nil {
		return nil
	}
	out := &pb.Gateway{}
	out.Addresses = in.Addresses
	if in.CertificateRefs != nil {
		out.CertificateUrls = make([]string, len(in.CertificateRefs))
		for i, ref := range in.CertificateRefs {
			out.CertificateUrls[i] = ref.External
		}
	}
	out.Description = direct.ValueOf(in.Description)
	if in.GatewaySecurityPolicyRef != nil {
		out.GatewaySecurityPolicy = in.GatewaySecurityPolicyRef.External
	}
	if in.NetworkRef != nil {
		out.Network = in.NetworkRef.External
	}
	if in.Ports != nil {
		out.Ports = make([]int32, len(in.Ports))
		for i, p := range in.Ports {
			out.Ports[i] = int32(p)
		}
	}
	out.RoutingMode = direct.Enum_ToProto[pb.Gateway_RoutingMode](mapCtx, in.RoutingMode)
	out.Scope = in.Scope
	if in.ServerTlsPolicyRef != nil {
		out.ServerTlsPolicy = in.ServerTlsPolicyRef.External
	}
	if in.SubnetworkRef != nil {
		out.Subnetwork = in.SubnetworkRef.External
	}
	out.Type = direct.Enum_ToProto[pb.Gateway_Type](mapCtx, in.Type)
	return out
}

// NetworkServicesGatewayStatus_FromProto converts a Proto Gateway message to a KRM NetworkServicesGatewayStatus.
func NetworkServicesGatewayStatus_FromProto(mapCtx *direct.MapContext, in *pb.Gateway) *krmnetworkservicesv1beta1.NetworkServicesGatewayStatus {
	if in == nil {
		return nil
	}
	out := &krmnetworkservicesv1beta1.NetworkServicesGatewayStatus{}
	out.SelfLink = direct.LazyPtr(in.GetSelfLink())
	out.CreateTime = direct.StringTimestamp_FromProto(mapCtx, in.GetCreateTime())
	out.UpdateTime = direct.StringTimestamp_FromProto(mapCtx, in.GetUpdateTime())
	return out
}

// NetworkServicesGatewayStatus_ToProto converts a KRM NetworkServicesGatewayStatus to a Proto Gateway message.
func NetworkServicesGatewayStatus_ToProto(mapCtx *direct.MapContext, in *krmnetworkservicesv1beta1.NetworkServicesGatewayStatus) *pb.Gateway {
	if in == nil {
		return nil
	}
	out := &pb.Gateway{}
	out.SelfLink = direct.ValueOf(in.SelfLink)
	out.CreateTime = direct.StringTimestamp_ToProto(mapCtx, in.CreateTime)
	out.UpdateTime = direct.StringTimestamp_ToProto(mapCtx, in.UpdateTime)
	return out
}

func NetworkServicesGatewaySpec_v1beta1_FromProto(mapCtx *direct.MapContext, in *pb.Gateway) *krmnetworkservicesv1beta1.NetworkServicesGatewaySpec {
	return NetworkServicesGatewaySpec_FromProto(mapCtx, in)
}
func NetworkServicesGatewaySpec_v1beta1_ToProto(mapCtx *direct.MapContext, in *krmnetworkservicesv1beta1.NetworkServicesGatewaySpec) *pb.Gateway {
	return NetworkServicesGatewaySpec_ToProto(mapCtx, in)
}
func NetworkServicesGatewayStatus_v1beta1_FromProto(mapCtx *direct.MapContext, in *pb.Gateway) *krmnetworkservicesv1beta1.NetworkServicesGatewayStatus {
	return NetworkServicesGatewayStatus_FromProto(mapCtx, in)
}
func NetworkServicesGatewayStatus_v1beta1_ToProto(mapCtx *direct.MapContext, in *krmnetworkservicesv1beta1.NetworkServicesGatewayStatus) *pb.Gateway {
	return NetworkServicesGatewayStatus_ToProto(mapCtx, in)
}

// EndpointpolicyMetadataLabels_v1beta1_FromProto converts a Proto MetadataLabels message to KRM EndpointpolicyMetadataLabels.
// Handcoded because LabelName and LabelValue are required non-pointer strings in KRM.
func EndpointpolicyMetadataLabels_v1beta1_FromProto(mapCtx *direct.MapContext, in *pb.EndpointMatcher_MetadataLabelMatcher_MetadataLabels) *krmnetworkservicesv1beta1.EndpointpolicyMetadataLabels {
	if in == nil {
		return nil
	}
	out := &krmnetworkservicesv1beta1.EndpointpolicyMetadataLabels{}
	out.LabelName = in.GetLabelName()
	out.LabelValue = in.GetLabelValue()
	return out
}

// EndpointpolicyMetadataLabels_v1beta1_ToProto converts KRM EndpointpolicyMetadataLabels to a Proto MetadataLabels message.
// Handcoded because LabelName and LabelValue are required non-pointer strings in KRM.
func EndpointpolicyMetadataLabels_v1beta1_ToProto(mapCtx *direct.MapContext, in *krmnetworkservicesv1beta1.EndpointpolicyMetadataLabels) *pb.EndpointMatcher_MetadataLabelMatcher_MetadataLabels {
	if in == nil {
		return nil
	}
	out := &pb.EndpointMatcher_MetadataLabelMatcher_MetadataLabels{}
	out.LabelName = in.LabelName
	out.LabelValue = in.LabelValue
	return out
}

// NetworkServicesEndpointPolicySpec_v1beta1_FromProto converts a Proto EndpointPolicy message to a KRM NetworkServicesEndpointPolicySpec.
// Handcoded because of non-pointer Type field and custom reference types (AuthorizationPolicyRef, ClientTlsPolicyRef, ServerTlsPolicyRef).
func NetworkServicesEndpointPolicySpec_v1beta1_FromProto(mapCtx *direct.MapContext, in *pb.EndpointPolicy) *krmnetworkservicesv1beta1.NetworkServicesEndpointPolicySpec {
	if in == nil {
		return nil
	}
	out := &krmnetworkservicesv1beta1.NetworkServicesEndpointPolicySpec{}
	out.Type = direct.ValueOf(direct.Enum_FromProto(mapCtx, in.GetType()))
	if in.GetAuthorizationPolicy() != "" {
		out.AuthorizationPolicyRef = &krmnetworkservicesv1beta1.EndpointpolicyAuthorizationPolicyRef{
			External: in.GetAuthorizationPolicy(),
		}
	}
	if in.GetClientTlsPolicy() != "" {
		out.ClientTlsPolicyRef = &krmnetworkservicesv1beta1.EndpointpolicyClientTlsPolicyRef{
			External: in.GetClientTlsPolicy(),
		}
	}
	if in.GetServerTlsPolicy() != "" {
		out.ServerTlsPolicyRef = &krmnetworkservicesv1beta1.EndpointpolicyServerTlsPolicyRef{
			External: in.GetServerTlsPolicy(),
		}
	}
	out.EndpointMatcher = EndpointpolicyEndpointMatcher_v1beta1_FromProto(mapCtx, in.GetEndpointMatcher())
	out.TrafficPortSelector = EndpointpolicyTrafficPortSelector_v1beta1_FromProto(mapCtx, in.GetTrafficPortSelector())
	out.Description = direct.LazyPtr(in.GetDescription())
	return out
}

// NetworkServicesEndpointPolicySpec_v1beta1_ToProto converts a KRM NetworkServicesEndpointPolicySpec to a Proto EndpointPolicy message.
// Handcoded because of non-pointer Type field and custom reference types (AuthorizationPolicyRef, ClientTlsPolicyRef, ServerTlsPolicyRef).
func NetworkServicesEndpointPolicySpec_v1beta1_ToProto(mapCtx *direct.MapContext, in *krmnetworkservicesv1beta1.NetworkServicesEndpointPolicySpec) *pb.EndpointPolicy {
	if in == nil {
		return nil
	}
	out := &pb.EndpointPolicy{}
	out.Type = direct.Enum_ToProto[pb.EndpointPolicy_EndpointPolicyType](mapCtx, &in.Type)
	if in.AuthorizationPolicyRef != nil {
		out.AuthorizationPolicy = in.AuthorizationPolicyRef.External
	}
	if in.ClientTlsPolicyRef != nil {
		out.ClientTlsPolicy = in.ClientTlsPolicyRef.External
	}
	if in.ServerTlsPolicyRef != nil {
		out.ServerTlsPolicy = in.ServerTlsPolicyRef.External
	}
	out.EndpointMatcher = EndpointpolicyEndpointMatcher_v1beta1_ToProto(mapCtx, in.EndpointMatcher)
	out.TrafficPortSelector = EndpointpolicyTrafficPortSelector_v1beta1_ToProto(mapCtx, in.TrafficPortSelector)
	out.Description = direct.ValueOf(in.Description)
	return out
}

// NetworkServicesEndpointPolicyStatus_v1beta1_FromProto converts a Proto EndpointPolicy message to a KRM NetworkServicesEndpointPolicyStatus.
func NetworkServicesEndpointPolicyStatus_v1beta1_FromProto(mapCtx *direct.MapContext, in *pb.EndpointPolicy) *krmnetworkservicesv1beta1.NetworkServicesEndpointPolicyStatus {
	if in == nil {
		return nil
	}
	out := &krmnetworkservicesv1beta1.NetworkServicesEndpointPolicyStatus{}
	out.CreateTime = direct.StringTimestamp_FromProto(mapCtx, in.GetCreateTime())
	out.UpdateTime = direct.StringTimestamp_FromProto(mapCtx, in.GetUpdateTime())
	return out
}

// NetworkServicesEndpointPolicyStatus_v1beta1_ToProto converts a KRM NetworkServicesEndpointPolicyStatus to a Proto EndpointPolicy message.
func NetworkServicesEndpointPolicyStatus_v1beta1_ToProto(mapCtx *direct.MapContext, in *krmnetworkservicesv1beta1.NetworkServicesEndpointPolicyStatus) *pb.EndpointPolicy {
	if in == nil {
		return nil
	}
	out := &pb.EndpointPolicy{}
	out.CreateTime = direct.StringTimestamp_ToProto(mapCtx, in.CreateTime)
	out.UpdateTime = direct.StringTimestamp_ToProto(mapCtx, in.UpdateTime)
	return out
}

func NetworkServicesEndpointPolicySpec_FromProto(mapCtx *direct.MapContext, in *pb.EndpointPolicy) *krmnetworkservicesv1beta1.NetworkServicesEndpointPolicySpec {
	return NetworkServicesEndpointPolicySpec_v1beta1_FromProto(mapCtx, in)
}

func NetworkServicesEndpointPolicySpec_ToProto(mapCtx *direct.MapContext, in *krmnetworkservicesv1beta1.NetworkServicesEndpointPolicySpec) *pb.EndpointPolicy {
	return NetworkServicesEndpointPolicySpec_v1beta1_ToProto(mapCtx, in)
}

func NetworkServicesEndpointPolicyStatus_FromProto(mapCtx *direct.MapContext, in *pb.EndpointPolicy) *krmnetworkservicesv1beta1.NetworkServicesEndpointPolicyStatus {
	return NetworkServicesEndpointPolicyStatus_v1beta1_FromProto(mapCtx, in)
}

func NetworkServicesEndpointPolicyStatus_ToProto(mapCtx *direct.MapContext, in *krmnetworkservicesv1beta1.NetworkServicesEndpointPolicyStatus) *pb.EndpointPolicy {
	return NetworkServicesEndpointPolicyStatus_v1beta1_ToProto(mapCtx, in)
}
