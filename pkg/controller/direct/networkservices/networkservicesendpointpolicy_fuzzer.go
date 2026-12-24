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
// proto.message: google.cloud.networkservices.v1.EndpointPolicy
// api.group: networkservices.cnrm.cloud.google.com

package networkservices

import (
	pb "cloud.google.com/go/networkservices/apiv1/networkservicespb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/fuzztesting"
)

func init() {
	fuzztesting.RegisterKRMFuzzer(networkServicesEndpointPolicyFuzzer())
}

func networkServicesEndpointPolicyFuzzer() fuzztesting.KRMFuzzer {
	f := fuzztesting.NewKRMTypedFuzzer(&pb.EndpointPolicy{},
		NetworkServicesEndpointPolicySpec_FromProto, NetworkServicesEndpointPolicySpec_ToProto,
		NetworkServicesEndpointPolicyStatus_FromProto, NetworkServicesEndpointPolicyStatus_ToProto,
	)

	// Field comparison between KRM NetworkServicesEndpointPolicySpec and Proto EndpointPolicy:
	// - AuthorizationPolicyRef <=> .authorization_policy
	// - ClientTlsPolicyRef     <=> .client_tls_policy
	// - Description            <=> .description
	// - EndpointMatcher        <=> .endpoint_matcher
	// - Location               <=> (KRM only: location component of resource URL)
	// - ProjectRef             <=> (KRM only: project component of resource URL)
	// - ResourceID             <=> (KRM only: resource name component of resource URL)
	// - ServerTlsPolicyRef     <=> .server_tls_policy
	// - TrafficPortSelector    <=> .traffic_port_selector
	// - Type                   <=> .type
	//
	// Fields ignored because they are not part of KRM Spec:
	// - .name                  (Identity: URL)
	// - .labels                (handled by KCC metadata labels)
	// - .create_time           (Status)
	// - .update_time           (Status)

	f.SpecField(".authorization_policy")
	f.SpecField(".client_tls_policy")
	f.SpecField(".description")
	f.SpecField(".endpoint_matcher")
	f.SpecField(".server_tls_policy")
	f.SpecField(".traffic_port_selector")
	f.SpecField(".type")

	f.StatusField(".create_time")
	f.StatusField(".update_time")

	f.Unimplemented_Identity(".name")
	f.Unimplemented_LabelsAnnotations(".labels")

	return f
}
