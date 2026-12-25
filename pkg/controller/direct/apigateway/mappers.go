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

package apigateway

import (
	"encoding/base64"

	pb "cloud.google.com/go/apigateway/apiv1/apigatewaypb"
	krmv1alpha1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/apigateway/v1alpha1"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/apigateway/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
)

func APIGatewayAPIObservedState_FromProto(mapCtx *direct.MapContext, in *pb.Api) *krm.APIGatewayAPIObservedState {
	return APIGatewayAPIObservedState_v1beta1_FromProto(mapCtx, in)
}

func APIGatewayAPIObservedState_ToProto(mapCtx *direct.MapContext, in *krm.APIGatewayAPIObservedState) *pb.Api {
	return APIGatewayAPIObservedState_v1beta1_ToProto(mapCtx, in)
}

func APIGatewayAPISpec_FromProto(mapCtx *direct.MapContext, in *pb.Api) *krm.APIGatewayAPISpec {
	return APIGatewayAPISpec_v1beta1_FromProto(mapCtx, in)
}

func APIGatewayAPISpec_ToProto(mapCtx *direct.MapContext, in *krm.APIGatewayAPISpec) *pb.Api {
	return APIGatewayAPISpec_v1beta1_ToProto(mapCtx, in)
}

func APIGatewayAPIConfigSpec_FromProto(mapCtx *direct.MapContext, in *pb.ApiConfig) *krmv1alpha1.APIGatewayAPIConfigSpec {
	return APIGatewayAPIConfigSpec_v1alpha1_FromProto(mapCtx, in)
}

func APIGatewayAPIConfigSpec_ToProto(mapCtx *direct.MapContext, in *krmv1alpha1.APIGatewayAPIConfigSpec) *pb.ApiConfig {
	return APIGatewayAPIConfigSpec_v1alpha1_ToProto(mapCtx, in)
}

func APIGatewayAPIConfigStatus_FromProto(mapCtx *direct.MapContext, in *pb.ApiConfig) *krmv1alpha1.APIGatewayAPIConfigStatus {
	return APIGatewayAPIConfigStatus_v1alpha1_FromProto(mapCtx, in)
}

func APIGatewayAPIConfigStatus_ToProto(mapCtx *direct.MapContext, in *krmv1alpha1.APIGatewayAPIConfigStatus) *pb.ApiConfig {
	return APIGatewayAPIConfigStatus_v1alpha1_ToProto(mapCtx, in)
}

func APIGatewayAPIConfigStatus_v1alpha1_FromProto(mapCtx *direct.MapContext, in *pb.ApiConfig) *krmv1alpha1.APIGatewayAPIConfigStatus {
	if in == nil {
		return nil
	}
	out := &krmv1alpha1.APIGatewayAPIConfigStatus{}
	out.Name = direct.LazyPtr(in.GetName())
	out.ServiceConfigId = direct.LazyPtr(in.GetServiceConfigId())
	return out
}

func APIGatewayAPIConfigStatus_v1alpha1_ToProto(mapCtx *direct.MapContext, in *krmv1alpha1.APIGatewayAPIConfigStatus) *pb.ApiConfig {
	if in == nil {
		return nil
	}
	out := &pb.ApiConfig{}
	out.Name = direct.ValueOf(in.Name)
	out.ServiceConfigId = direct.ValueOf(in.ServiceConfigId)
	return out
}

func APIGatewayAPIConfigSpec_v1alpha1_FromProto(mapCtx *direct.MapContext, in *pb.ApiConfig) *krmv1alpha1.APIGatewayAPIConfigSpec {
	if in == nil {
		return nil
	}
	out := &krmv1alpha1.APIGatewayAPIConfigSpec{}
	out.DisplayName = direct.LazyPtr(in.GetDisplayName())
	if in.GetGatewayServiceAccount() != "" {
		out.GatewayConfig = &krmv1alpha1.ApiconfigGatewayConfig{
			BackendConfig: krmv1alpha1.ApiconfigBackendConfig{
				GoogleServiceAccount: in.GetGatewayServiceAccount(),
			},
		}
	}
	out.OpenapiDocuments = direct.Slice_FromProto(mapCtx, in.OpenapiDocuments, ApiconfigOpenapiDocuments_v1alpha1_FromProto)
	out.GrpcServices = direct.Slice_FromProto(mapCtx, in.GrpcServices, ApiconfigGrpcServices_v1alpha1_FromProto)
	out.ManagedServiceConfigs = direct.Slice_FromProto(mapCtx, in.ManagedServiceConfigs, ApiconfigManagedServiceConfigs_v1alpha1_FromProto)
	return out
}

func APIGatewayAPIConfigSpec_v1alpha1_ToProto(mapCtx *direct.MapContext, in *krmv1alpha1.APIGatewayAPIConfigSpec) *pb.ApiConfig {
	if in == nil {
		return nil
	}
	out := &pb.ApiConfig{}
	out.DisplayName = direct.ValueOf(in.DisplayName)
	if in.GatewayConfig != nil {
		out.GatewayServiceAccount = in.GatewayConfig.BackendConfig.GoogleServiceAccount
	}
	out.OpenapiDocuments = direct.Slice_ToProto(mapCtx, in.OpenapiDocuments, ApiconfigOpenapiDocuments_v1alpha1_ToProto)
	out.GrpcServices = direct.Slice_ToProto(mapCtx, in.GrpcServices, ApiconfigGrpcServices_v1alpha1_ToProto)
	out.ManagedServiceConfigs = direct.Slice_ToProto(mapCtx, in.ManagedServiceConfigs, ApiconfigManagedServiceConfigs_v1alpha1_ToProto)
	return out
}

// Handcoded mappers for APIGatewayAPIConfig sub-structs (v1alpha1).
// These custom types deviate from protobuf naming because the CRD schema uses
// ApiconfigOpenapiDocuments, ApiconfigGrpcServices, and ApiconfigManagedServiceConfigs,
// along with string contents instead of bytes.

func bytesToBase64(b []byte) string {
	if b == nil {
		return ""
	}
	return base64.StdEncoding.EncodeToString(b)
}

func base64ToBytes(s string) []byte {
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		return []byte(s)
	}
	return b
}

func ApiconfigOpenapiDocuments_v1alpha1_FromProto(mapCtx *direct.MapContext, in *pb.ApiConfig_OpenApiDocument) *krmv1alpha1.ApiconfigOpenapiDocuments {
	if in == nil {
		return nil
	}
	out := &krmv1alpha1.ApiconfigOpenapiDocuments{}
	if in.Document != nil {
		out.Document = krmv1alpha1.ApiconfigDocument{
			Path:     in.Document.Path,
			Contents: bytesToBase64(in.Document.Contents),
		}
	}
	return out
}

func ApiconfigOpenapiDocuments_v1alpha1_ToProto(mapCtx *direct.MapContext, in *krmv1alpha1.ApiconfigOpenapiDocuments) *pb.ApiConfig_OpenApiDocument {
	if in == nil {
		return nil
	}
	out := &pb.ApiConfig_OpenApiDocument{}
	out.Document = &pb.ApiConfig_File{
		Path:     in.Document.Path,
		Contents: base64ToBytes(in.Document.Contents),
	}
	return out
}

func ApiconfigGrpcServices_v1alpha1_FromProto(mapCtx *direct.MapContext, in *pb.ApiConfig_GrpcServiceDefinition) *krmv1alpha1.ApiconfigGrpcServices {
	if in == nil {
		return nil
	}
	out := &krmv1alpha1.ApiconfigGrpcServices{}
	if in.FileDescriptorSet != nil {
		out.FileDescriptorSet = krmv1alpha1.ApiconfigFileDescriptorSet{
			Path:     in.FileDescriptorSet.Path,
			Contents: bytesToBase64(in.FileDescriptorSet.Contents),
		}
	}
	if in.Source != nil {
		out.Source = make([]krmv1alpha1.ApiconfigSource, len(in.Source))
		for i, s := range in.Source {
			if s != nil {
				out.Source[i] = krmv1alpha1.ApiconfigSource{
					Path:     s.Path,
					Contents: bytesToBase64(s.Contents),
				}
			}
		}
	}
	return out
}

func ApiconfigGrpcServices_v1alpha1_ToProto(mapCtx *direct.MapContext, in *krmv1alpha1.ApiconfigGrpcServices) *pb.ApiConfig_GrpcServiceDefinition {
	if in == nil {
		return nil
	}
	out := &pb.ApiConfig_GrpcServiceDefinition{}
	out.FileDescriptorSet = &pb.ApiConfig_File{
		Path:     in.FileDescriptorSet.Path,
		Contents: base64ToBytes(in.FileDescriptorSet.Contents),
	}
	if in.Source != nil {
		out.Source = make([]*pb.ApiConfig_File, len(in.Source))
		for i, s := range in.Source {
			out.Source[i] = &pb.ApiConfig_File{
				Path:     s.Path,
				Contents: base64ToBytes(s.Contents),
			}
		}
	}
	return out
}

func ApiconfigManagedServiceConfigs_v1alpha1_FromProto(mapCtx *direct.MapContext, in *pb.ApiConfig_File) *krmv1alpha1.ApiconfigManagedServiceConfigs {
	if in == nil {
		return nil
	}
	out := &krmv1alpha1.ApiconfigManagedServiceConfigs{}
	out.Path = in.Path
	out.Contents = bytesToBase64(in.Contents)
	return out
}

func ApiconfigManagedServiceConfigs_v1alpha1_ToProto(mapCtx *direct.MapContext, in *krmv1alpha1.ApiconfigManagedServiceConfigs) *pb.ApiConfig_File {
	if in == nil {
		return nil
	}
	out := &pb.ApiConfig_File{}
	out.Path = in.Path
	out.Contents = base64ToBytes(in.Contents)
	return out
}
