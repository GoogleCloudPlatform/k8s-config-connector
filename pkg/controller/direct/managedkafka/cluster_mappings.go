// Copyright 2025 Google LLC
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

package managedkafka

import (
	pb "cloud.google.com/go/managedkafka/apiv1/managedkafkapb"
	computev1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/compute/v1beta1"
	kmsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/kms/v1beta1"
	krmmanagedkafkav1alpha1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/managedkafka/v1alpha1"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/managedkafka/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/apis/privateca/privatecarefs"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
)

func GcpConfig_v1beta1_FromProto(mapCtx *direct.MapContext, in *pb.GcpConfig) *krm.GcpConfig {
	if in == nil {
		return nil
	}
	out := &krm.GcpConfig{}
	out.AccessConfig = AccessConfig_v1beta1_FromProto(mapCtx, in.GetAccessConfig())
	if in.GetKmsKey() != "" {
		out.KMSKeyRef = &kmsv1beta1.KMSCryptoKeyRef{External: in.GetKmsKey()}
	}
	return out
}
func GcpConfig_v1beta1_ToProto(mapCtx *direct.MapContext, in *krm.GcpConfig) *pb.GcpConfig {
	if in == nil {
		return nil
	}
	out := &pb.GcpConfig{}
	out.AccessConfig = AccessConfig_v1beta1_ToProto(mapCtx, in.AccessConfig)
	if in.KMSKeyRef != nil {
		out.KmsKey = in.KMSKeyRef.External
	}
	return out
}
func NetworkConfig_v1beta1_FromProto(mapCtx *direct.MapContext, in *pb.NetworkConfig) *krm.NetworkConfig {
	if in == nil {
		return nil
	}
	out := &krm.NetworkConfig{}
	if in.GetSubnet() != "" {
		out.SubnetRef = &computev1beta1.ComputeSubnetworkRef{External: in.GetSubnet()}
	}
	return out
}
func NetworkConfig_v1beta1_ToProto(mapCtx *direct.MapContext, in *krm.NetworkConfig) *pb.NetworkConfig {
	if in == nil {
		return nil
	}
	out := &pb.NetworkConfig{}
	if in.SubnetRef != nil {
		out.Subnet = in.SubnetRef.External
	}
	return out
}

func TrustConfig_CertificateAuthorityServiceConfig_v1beta1_FromProto(mapCtx *direct.MapContext, in *pb.TrustConfig_CertificateAuthorityServiceConfig) *krm.TrustConfig_CertificateAuthorityServiceConfig {
	if in == nil {
		return nil
	}
	out := &krm.TrustConfig_CertificateAuthorityServiceConfig{}
	if in.GetCaPool() != "" {
		out.CAPoolRef = &privatecarefs.PrivateCACAPoolRef{External: in.GetCaPool()}
	}
	return out
}

func TrustConfig_CertificateAuthorityServiceConfig_v1beta1_ToProto(mapCtx *direct.MapContext, in *krm.TrustConfig_CertificateAuthorityServiceConfig) *pb.TrustConfig_CertificateAuthorityServiceConfig {
	if in == nil {
		return nil
	}
	out := &pb.TrustConfig_CertificateAuthorityServiceConfig{}
	if in.CAPoolRef != nil {
		out.CaPool = privatecarefs.StripCAPoolPrefix(in.CAPoolRef.External)
	}
	return out
}

func TrustConfig_CertificateAuthorityServiceConfig_v1alpha1_FromProto(mapCtx *direct.MapContext, in *pb.TrustConfig_CertificateAuthorityServiceConfig) *krmmanagedkafkav1alpha1.TrustConfig_CertificateAuthorityServiceConfig {
	if in == nil {
		return nil
	}
	out := &krmmanagedkafkav1alpha1.TrustConfig_CertificateAuthorityServiceConfig{}
	if in.GetCaPool() != "" {
		out.CAPoolRef = &privatecarefs.PrivateCACAPoolRef{External: in.GetCaPool()}
	}
	return out
}

func TrustConfig_CertificateAuthorityServiceConfig_v1alpha1_ToProto(mapCtx *direct.MapContext, in *krmmanagedkafkav1alpha1.TrustConfig_CertificateAuthorityServiceConfig) *pb.TrustConfig_CertificateAuthorityServiceConfig {
	if in == nil {
		return nil
	}
	out := &pb.TrustConfig_CertificateAuthorityServiceConfig{}
	if in.CAPoolRef != nil {
		out.CaPool = privatecarefs.StripCAPoolPrefix(in.CAPoolRef.External)
	}
	return out
}
