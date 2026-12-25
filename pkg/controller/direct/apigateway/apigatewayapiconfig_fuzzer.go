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

// +tool:fuzz-gen
// proto.message: google.cloud.apigateway.v1.ApiConfig
// api.group: apigateway.cnrm.cloud.google.com

package apigateway

import (
	pb "cloud.google.com/go/apigateway/apiv1/apigatewaypb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/fuzztesting"
)

func init() {
	fuzztesting.RegisterKRMSpecFuzzer(apiGatewayAPIConfigFuzzer())
}

func apiGatewayAPIConfigFuzzer() fuzztesting.KRMFuzzer {
	f := fuzztesting.NewKRMTypedSpecFuzzer(&pb.ApiConfig{},
		APIGatewayAPIConfigSpec_FromProto,
		APIGatewayAPIConfigSpec_ToProto,
	)

	// Field comparison of KRM APIGatewayAPIConfigSpec to proto google.cloud.apigateway.v1.ApiConfig:
	// - api: KRM spec-only parent API reference (forms GCP parent URL projects/{project}/locations/global/apis/{api})
	// - apiConfigIdPrefix: KRM spec-only unique ID generation helper
	// - displayName: maps to .display_name (SpecField)
	// - gatewayConfig.backendConfig.googleServiceAccount: maps to .gateway_service_account (SpecField)
	// - grpcServices: maps to .grpc_services (SpecField)
	//   - fileDescriptorSet: maps to .grpc_services[].file_descriptor_set (SpecField)
	//   - source: maps to .grpc_services[].source (SpecField)
	// - managedServiceConfigs: maps to .managed_service_configs (SpecField)
	// - openapiDocuments: maps to .openapi_documents (SpecField)
	//   - document: maps to .openapi_documents[].document (SpecField)
	// - projectRef: KRM spec-only GCP project reference (forms GCP parent URL)
	// - resourceID: KRM spec-only resource ID (forms GCP resource name)
	//
	// KRM Status fields (StatusField):
	// - createTime: output-only, maps to .create_time
	// - updateTime: output-only, maps to .update_time
	// - serviceConfigId: output-only, maps to .service_config_id
	// - state: output-only, maps to .state

	// Spec fields
	f.SpecField(".display_name")
	f.SpecField(".gateway_service_account")
	f.SpecField(".openapi_documents")
	f.SpecField(".openapi_documents[].document")
	f.SpecField(".openapi_documents[].document.path")
	f.SpecField(".openapi_documents[].document.contents")
	f.SpecField(".grpc_services")
	f.SpecField(".grpc_services[].file_descriptor_set")
	f.SpecField(".grpc_services[].file_descriptor_set.path")
	f.SpecField(".grpc_services[].file_descriptor_set.contents")
	f.SpecField(".grpc_services[].source")
	f.SpecField(".grpc_services[].source[].path")
	f.SpecField(".grpc_services[].source[].contents")
	f.SpecField(".managed_service_configs")
	f.SpecField(".managed_service_configs[].path")
	f.SpecField(".managed_service_configs[].contents")

	// Status fields
	f.StatusField(".create_time")
	f.StatusField(".update_time")
	f.StatusField(".service_config_id")
	f.StatusField(".state")

	// Identity fields
	f.Unimplemented_Identity(".name")

	// Labels/Annotations
	f.Unimplemented_LabelsAnnotations(".labels")

	f.FilterSpec = func(in *pb.ApiConfig) {
		for _, doc := range in.OpenapiDocuments {
			if doc.Document == nil {
				doc.Document = &pb.ApiConfig_File{}
			}
		}
		for _, grpc := range in.GrpcServices {
			if grpc.FileDescriptorSet == nil {
				grpc.FileDescriptorSet = &pb.ApiConfig_File{}
			}
		}
	}

	return f
}
