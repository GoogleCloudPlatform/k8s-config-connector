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

package alloydb

import (
	pb "cloud.google.com/go/alloydb/apiv1beta/alloydbpb"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/alloydb/v1beta1"
	refs "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
)

func AlloyDBInstanceSpec_FromProto(mapCtx *direct.MapContext, in *pb.Instance) *krm.AlloyDBInstanceSpec {
	if in == nil {
		return nil
	}
	out := &krm.AlloyDBInstanceSpec{}
	out.Annotations = in.GetAnnotations()
	out.AvailabilityType = direct.Enum_FromProto(mapCtx, in.GetAvailabilityType())
	out.ConnectionPoolConfig = Instance_ConnectionPoolConfig_FromProto(mapCtx, in.GetConnectionPoolConfig())
	out.DatabaseFlags = in.GetDatabaseFlags()
	out.DisplayName = direct.LazyPtr(in.GetDisplayName())
	out.GCEZone = direct.LazyPtr(in.GetGceZone())
	out.InstanceTypeRef = Instance_InstanceType_FromProto(mapCtx, in.GetInstanceType())
	out.MachineConfig = Instance_MachineConfig_FromProto(mapCtx, in.GetMachineConfig())
	out.NetworkConfig = Instance_InstanceNetworkConfig_FromProto(mapCtx, in.GetNetworkConfig())
	out.ReadPoolConfig = Instance_ReadPoolConfig_FromProto(mapCtx, in.GetReadPoolConfig())
	out.QueryInsightsInstanceConfig = Instance_QueryInsightsInstanceConfig_FromProto(mapCtx, in.GetQueryInsightsConfig())
	out.ObservabilityInstanceConfig = Instance_ObservabilityInstanceConfig_FromProto(mapCtx, in.GetObservabilityConfig())
	out.PSCInstanceConfig = Instance_PSCInstanceConfig_FromProto(mapCtx, in.GetPscInstanceConfig())
	out.ClientConnectionConfig = Instance_ClientConnectionConfig_FromProto(mapCtx, in.GetClientConnectionConfig())

	return out
}

func AlloyDBInstanceSpec_ToProto(mapCtx *direct.MapContext, in *krm.AlloyDBInstanceSpec) *pb.Instance {
	if in == nil {
		return nil
	}
	out := &pb.Instance{}
	out.Annotations = in.Annotations
	out.AvailabilityType = direct.Enum_ToProto[pb.Instance_AvailabilityType](mapCtx, in.AvailabilityType)
	out.ConnectionPoolConfig = Instance_ConnectionPoolConfig_ToProto(mapCtx, in.ConnectionPoolConfig)
	out.DatabaseFlags = in.DatabaseFlags
	out.DisplayName = direct.ValueOf(in.DisplayName)
	out.GceZone = direct.ValueOf(in.GCEZone)
	out.InstanceType = Instance_InstanceType_ToProto(mapCtx, in.InstanceTypeRef)
	out.MachineConfig = Instance_MachineConfig_ToProto(mapCtx, in.MachineConfig)
	out.NetworkConfig = Instance_InstanceNetworkConfig_ToProto(mapCtx, in.NetworkConfig)
	out.ReadPoolConfig = Instance_ReadPoolConfig_ToProto(mapCtx, in.ReadPoolConfig)
	out.QueryInsightsConfig = Instance_QueryInsightsInstanceConfig_ToProto(mapCtx, in.QueryInsightsInstanceConfig)
	out.ObservabilityConfig = Instance_ObservabilityInstanceConfig_ToProto(mapCtx, in.ObservabilityInstanceConfig)
	out.PscInstanceConfig = Instance_PSCInstanceConfig_ToProto(mapCtx, in.PSCInstanceConfig)
	out.ClientConnectionConfig = Instance_ClientConnectionConfig_ToProto(mapCtx, in.ClientConnectionConfig)
	return out
}

func AlloyDBInstanceStatus_FromProto(mapCtx *direct.MapContext, in *pb.Instance) *krm.AlloyDBInstanceStatus {
	if in == nil {
		return nil
	}
	out := &krm.AlloyDBInstanceStatus{}
	out.CreateTime = direct.StringTimestamp_FromProto(mapCtx, in.GetCreateTime())
	out.IPAddress = direct.LazyPtr(in.GetIpAddress())
	out.Name = direct.LazyPtr(in.GetName())
	out.OutboundPublicIPAddresses = in.GetOutboundPublicIpAddresses()
	out.PublicIPAddress = direct.LazyPtr(in.GetPublicIpAddress())
	out.Reconciling = direct.LazyPtr(in.Reconciling)
	out.State = direct.Enum_FromProto(mapCtx, in.GetState())
	out.Uid = direct.LazyPtr(in.Uid)
	out.UpdateTime = direct.StringTimestamp_FromProto(mapCtx, in.GetUpdateTime())

	observabilityConfigEnabled := in.GetObservabilityConfig() != nil && in.GetObservabilityConfig().GetEnabled()
	connectionPoolConfigEnabled := in.GetConnectionPoolConfig() != nil && in.GetConnectionPoolConfig().GetEnabled()
	pscConfigSet := in.GetPscInstanceConfig() != nil
	pscInfoSet := in.GetPscInstanceInfo() != nil
	if observabilityConfigEnabled || connectionPoolConfigEnabled || pscConfigSet || pscInfoSet {
		out.ObservedState = &krm.AlloyDBInstanceObservedState{}
	}
	if observabilityConfigEnabled {
		out.ObservedState.ObservabilityInstanceConfig = Instance_ObservabilityInstanceConfigObservedState_FromProto(mapCtx, in.GetObservabilityConfig())
	}
	if connectionPoolConfigEnabled {
		out.ObservedState.ConnectionPoolConfig = Instance_ConnectionPoolConfigObservedState_FromProto(mapCtx, in.GetConnectionPoolConfig())
	}
	if pscConfigSet {
		out.ObservedState.PSCInstanceConfig = Instance_PSCInstanceConfigObservedState_FromProto(mapCtx, in.GetPscInstanceConfig())
	}
	if pscInfoSet {
		out.ObservedState.PSCInstanceInfo = Instance_PSCInstanceInfoObservedState_FromProto(mapCtx, in.GetPscInstanceInfo())
	}

	return out
}

func AlloyDBInstanceStatus_ToProto(mapCtx *direct.MapContext, in *krm.AlloyDBInstanceStatus) *pb.Instance {
	if in == nil {
		return nil
	}
	out := &pb.Instance{}
	out.CreateTime = direct.StringTimestamp_ToProto(mapCtx, in.CreateTime)
	out.IpAddress = direct.ValueOf(in.IPAddress)
	out.Name = direct.ValueOf(in.Name)
	out.OutboundPublicIpAddresses = in.OutboundPublicIPAddresses
	out.PublicIpAddress = direct.ValueOf(in.PublicIPAddress)
	out.Reconciling = direct.ValueOf(in.Reconciling)
	out.State = direct.Enum_ToProto[pb.Instance_State](mapCtx, in.State)
	out.Uid = direct.ValueOf(in.Uid)
	out.UpdateTime = direct.StringTimestamp_ToProto(mapCtx, in.UpdateTime)
	if in.ObservedState != nil {
		out.ObservabilityConfig = Instance_ObservabilityInstanceConfigObservedState_ToProto(mapCtx, in.ObservedState.ObservabilityInstanceConfig)
		out.ConnectionPoolConfig = Instance_ConnectionPoolConfigObservedState_ToProto(mapCtx, in.ObservedState.ConnectionPoolConfig)
		out.PscInstanceConfig = Instance_PSCInstanceConfigObservedState_ToProto(mapCtx, in.ObservedState.PSCInstanceConfig)
		out.PscInstanceInfo = Instance_PSCInstanceInfoObservedState_ToProto(mapCtx, in.ObservedState.PSCInstanceInfo)
	}

	return out
}

func Instance_InstanceType_FromProto(mapCtx *direct.MapContext, in pb.Instance_InstanceType) *refs.AlloyDBClusterTypeRef {
	out := &refs.AlloyDBClusterTypeRef{}
	instanceType := direct.Enum_FromProto(mapCtx, in)
	if instanceType == nil {
		return nil
	}
	out.External = *instanceType
	return out
}

func Instance_InstanceType_ToProto(mapCtx *direct.MapContext, in *refs.AlloyDBClusterTypeRef) pb.Instance_InstanceType {
	if in == nil {
		return direct.Enum_ToProto[pb.Instance_InstanceType](mapCtx, nil)
	}
	return direct.Enum_ToProto[pb.Instance_InstanceType](mapCtx, direct.PtrTo(in.External))
}

func Instance_ConnectionPoolConfigObservedState_FromProto(mapCtx *direct.MapContext, in *pb.Instance_ConnectionPoolConfig) *krm.Instance_ConnectionPoolConfigObservedState {
	if in == nil {
		return nil
	}
	out := &krm.Instance_ConnectionPoolConfigObservedState{}
	// MISSING: Enabled
	// MISSING: Flags
	out.PoolerCount = &in.PoolerCount
	return out
}

func Instance_ConnectionPoolConfigObservedState_ToProto(mapCtx *direct.MapContext, in *krm.Instance_ConnectionPoolConfigObservedState) *pb.Instance_ConnectionPoolConfig {
	if in == nil {
		return nil
	}
	out := &pb.Instance_ConnectionPoolConfig{}
	// MISSING: Enabled
	// MISSING: Flags
	out.PoolerCount = *in.PoolerCount
	return out
}
