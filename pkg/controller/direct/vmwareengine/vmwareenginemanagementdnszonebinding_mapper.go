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

package vmwareengine

import (
	pb "cloud.google.com/go/vmwareengine/apiv1/vmwareenginepb"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/vmwareengine/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
)

func VMwareEngineManagementDNSZoneBindingSpec_v1alpha1_ToProto(mapCtx *direct.MapContext, in *krm.VMwareEngineManagementDNSZoneBindingSpec) *pb.ManagementDnsZoneBinding {
	if in == nil {
		return nil
	}
	out := &pb.ManagementDnsZoneBinding{}
	out.Description = direct.ValueOf(in.Description)
	if in.VPCNetworkRef != nil {
		out.BindNetwork = &pb.ManagementDnsZoneBinding_VpcNetwork{VpcNetwork: in.VPCNetworkRef.External}
	}
	if in.VmwareEngineNetworkRef != nil {
		out.BindNetwork = &pb.ManagementDnsZoneBinding_VmwareEngineNetwork{VmwareEngineNetwork: in.VmwareEngineNetworkRef.External}
	}
	return out
}
