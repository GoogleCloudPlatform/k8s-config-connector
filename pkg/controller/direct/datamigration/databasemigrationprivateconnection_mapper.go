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

package datamigration

import (
	pb "cloud.google.com/go/clouddms/apiv1/clouddmspb"
	computerefs "github.com/GoogleCloudPlatform/k8s-config-connector/apis/compute/refs"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/datamigration/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
)

func DatabaseMigrationPrivateConnectionObservedState_FromProto(mapCtx *direct.MapContext, in *pb.PrivateConnection) *krm.DatabaseMigrationPrivateConnectionObservedState {
	if in == nil {
		return nil
	}
	out := &krm.DatabaseMigrationPrivateConnectionObservedState{}
	out.CreateTime = direct.StringTimestamp_FromProto(mapCtx, in.GetCreateTime())
	out.UpdateTime = direct.StringTimestamp_FromProto(mapCtx, in.GetUpdateTime())
	out.State = direct.Enum_FromProto(mapCtx, in.GetState())
	out.Error = direct.Status_FromProto(mapCtx, in.GetError())
	return out
}

func DatabaseMigrationPrivateConnectionObservedState_ToProto(mapCtx *direct.MapContext, in *krm.DatabaseMigrationPrivateConnectionObservedState) *pb.PrivateConnection {
	if in == nil {
		return nil
	}
	out := &pb.PrivateConnection{}
	out.CreateTime = direct.StringTimestamp_ToProto(mapCtx, in.CreateTime)
	out.UpdateTime = direct.StringTimestamp_ToProto(mapCtx, in.UpdateTime)
	out.State = direct.Enum_ToProto[pb.PrivateConnection_State](mapCtx, in.State)
	out.Error = direct.Status_ToProto(mapCtx, in.Error)
	return out
}

func DatabaseMigrationPrivateConnectionSpec_FromProto(mapCtx *direct.MapContext, in *pb.PrivateConnection) *krm.DatabaseMigrationPrivateConnectionSpec {
	if in == nil {
		return nil
	}
	out := &krm.DatabaseMigrationPrivateConnectionSpec{}
	out.Labels = in.Labels
	out.DisplayName = direct.LazyPtr(in.GetDisplayName())
	out.VpcPeeringConfig = VpcPeeringConfig_FromProto(mapCtx, in.GetVpcPeeringConfig())
	return out
}

func DatabaseMigrationPrivateConnectionSpec_ToProto(mapCtx *direct.MapContext, in *krm.DatabaseMigrationPrivateConnectionSpec) *pb.PrivateConnection {
	if in == nil {
		return nil
	}
	out := &pb.PrivateConnection{}
	out.Labels = in.Labels
	out.DisplayName = direct.ValueOf(in.DisplayName)
	if oneof := VpcPeeringConfig_ToProto(mapCtx, in.VpcPeeringConfig); oneof != nil {
		out.Connectivity = &pb.PrivateConnection_VpcPeeringConfig{VpcPeeringConfig: oneof}
	}
	return out
}

func VpcPeeringConfig_FromProto(mapCtx *direct.MapContext, in *pb.VpcPeeringConfig) *krm.VpcPeeringConfig {
	if in == nil {
		return nil
	}
	out := &krm.VpcPeeringConfig{}
	if in.GetVpcName() != "" {
		out.VpcNameRef = &computerefs.ComputeNetworkRef{External: in.GetVpcName()}
	}
	out.Subnet = direct.LazyPtr(in.GetSubnet())
	return out
}

func VpcPeeringConfig_ToProto(mapCtx *direct.MapContext, in *krm.VpcPeeringConfig) *pb.VpcPeeringConfig {
	if in == nil {
		return nil
	}
	out := &pb.VpcPeeringConfig{}
	if in.VpcNameRef != nil {
		out.VpcName = in.VpcNameRef.External
	}
	out.Subnet = direct.ValueOf(in.Subnet)
	return out
}
