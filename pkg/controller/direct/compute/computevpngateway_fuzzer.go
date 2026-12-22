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
// proto.message: google.cloud.compute.v1.VpnGateway
// api.group: compute.cnrm.cloud.google.com

package compute

import (
	pb "cloud.google.com/go/compute/apiv1/computepb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/fuzztesting"
)

func init() {
	fuzztesting.RegisterKRMFuzzer(computeVPNGatewayFuzzer())
}

func computeVPNGatewayFuzzer() fuzztesting.KRMFuzzer {
	f := fuzztesting.NewKRMTypedFuzzer(&pb.VpnGateway{},
		ComputeVPNGatewaySpec_v1beta1_FromProto, ComputeVPNGatewaySpec_v1beta1_ToProto,
		ComputeVPNGatewayStatus_v1beta1_FromProto, ComputeVPNGatewayStatus_v1beta1_ToProto,
	)

	// Field comparison: ComputeVPNGateway Spec vs pb.VpnGateway Proto
	// - Spec.Description                                maps to proto field .description
	// - Spec.NetworkRef                                 maps to proto field .network
	// - Spec.Region                                     maps to proto field .region
	// - Spec.ResourceID                                 maps to proto field .name (handled as Unimplemented_Identity)
	// - Spec.StackType                                  maps to proto field .stack_type
	// - Spec.VPNInterfaces                              maps to proto field .vpn_interfaces
	// - Spec.VPNInterfaces[].ID                         maps to proto field .vpn_interfaces[].id
	// - Spec.VPNInterfaces[].InterconnectAttachmentRef  maps to proto field .vpn_interfaces[].interconnect_attachment
	// - Spec.VPNInterfaces[].IPAddress                  maps to proto field .vpn_interfaces[].ip_address
	//
	// Status fields:
	// - Status.Conditions                               standard KRM status condition
	// - Status.ObservedGeneration                       standard KRM observed generation
	// - Status.SelfLink                                 maps to proto field .self_link

	// Spec fields
	f.SpecField(".description")
	f.SpecField(".network")
	f.SpecField(".region")
	f.SpecField(".stack_type")
	f.SpecField(".vpn_interfaces")
	f.SpecField(".vpn_interfaces[].id")
	f.SpecField(".vpn_interfaces[].interconnect_attachment")
	f.SpecField(".vpn_interfaces[].ip_address")

	// Status fields
	f.StatusField(".self_link")

	// Identity field
	f.Unimplemented_Identity(".name")

	// Internal fields
	f.Unimplemented_Internal(".creation_timestamp")
	f.Unimplemented_Internal(".id")
	f.Unimplemented_Internal(".kind")
	f.Unimplemented_Internal(".label_fingerprint")

	// Labels and Annotations
	f.Unimplemented_LabelsAnnotations(".labels")

	// Unimplemented / Not Yet Triaged fields
	f.Unimplemented_NotYetTriaged(".gateway_ip_version")
	f.Unimplemented_NotYetTriaged(".vpn_interfaces[].ipv6_address")
	f.Unimplemented_NotYetTriaged(".params")

	return f
}
