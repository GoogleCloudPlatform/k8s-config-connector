// Copyright 2024 Google LLC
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

package workstations

import (
	pb "cloud.google.com/go/workstations/apiv1/workstationspb"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/workstations/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
)

func ApplyWorkstationConfigGCPDefaults(mapCtx *direct.MapContext, in *krm.WorkstationConfigSpec, out *pb.WorkstationConfig, actual *pb.WorkstationConfig) {
	if in.IdleTimeout == nil {
		// GCP default IdleTimeout is 20 minutes.
		defaultIdleTimeout := "1200s"
		out.IdleTimeout = direct.StringDuration_ToProto(mapCtx, &defaultIdleTimeout)
	}
	if in.RunningTimeout == nil {
		// GCP default RunningTimeout is 12 hours.
		defaultRunningTimeout := "43200s"
		out.RunningTimeout = direct.StringDuration_ToProto(mapCtx, &defaultRunningTimeout)
	}
	if in.Host == nil && actual != nil {
		// If desired host config is not specified, assume user wants the actual.
		out.Host = actual.Host
	}
	if in.Container == nil && actual != nil {
		// If desired container config is not specified, assume user wants the actual.
		out.Container = actual.Container
	}
	if in.ReplicaZones == nil && actual != nil {
		// If desired replica zones are not specified, assume user wants the actual.
		out.ReplicaZones = actual.ReplicaZones
	}
	preserveUnmappedWorkstationConfigFields(in, out, actual)
}

// preserveUnmappedWorkstationConfigFields copies fields that the KRM API does not expose,
// or that the spec leaves unset, from the actual resource. Without this, the update mask contains these fields with
// empty values, and every reconcile resets values that were set outside of KCC.
func preserveUnmappedWorkstationConfigFields(in *krm.WorkstationConfigSpec, out *pb.WorkstationConfig, actual *pb.WorkstationConfig) {
	if actual == nil {
		return
	}
	out.AllowedPorts = actual.AllowedPorts
	out.EphemeralDirectories = actual.EphemeralDirectories
	out.EnableAuditAgent = actual.EnableAuditAgent
	out.DisableTcpConnections = actual.DisableTcpConnections
	out.MaxUsableWorkstations = actual.MaxUsableWorkstations
	out.GrantWorkstationAdminRoleOnCreate = actual.GrantWorkstationAdminRoleOnCreate

	if outGce, actualGce := out.GetHost().GetGceInstance(), actual.GetHost().GetGceInstance(); outGce != nil && actualGce != nil {
		if in.Host == nil || in.Host.GceInstance == nil || in.Host.GceInstance.Accelerators == nil {
			outGce.Accelerators = actualGce.Accelerators
		}
		outGce.BoostConfigs = actualGce.BoostConfigs
		outGce.DisableSsh = actualGce.DisableSsh
		outGce.InstanceMetadata = actualGce.InstanceMetadata
		if in.Host == nil || in.Host.GceInstance == nil || in.Host.GceInstance.StartupScriptURI == nil {
			outGce.StartupScriptUri = actualGce.StartupScriptUri
		}
		outGce.VmTags = actualGce.VmTags
	}

	if len(out.PersistentDirectories) == len(actual.PersistentDirectories) {
		for i, dir := range out.PersistentDirectories {
			outPd, actualPd := dir.GetGcePd(), actual.PersistentDirectories[i].GetGcePd()
			if outPd != nil && actualPd != nil {
				outPd.MaxSizeGb = actualPd.MaxSizeGb
				outPd.ArchiveTimeout = actualPd.ArchiveTimeout
			}
		}
	}
}
