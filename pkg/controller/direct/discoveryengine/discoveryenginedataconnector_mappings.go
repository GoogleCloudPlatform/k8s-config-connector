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

package discoveryengine

import (
	"encoding/json"

	pb "cloud.google.com/go/discoveryengine/apiv1/discoveryenginepb"
	common "github.com/GoogleCloudPlatform/k8s-config-connector/apis/common"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/discoveryengine/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"google.golang.org/protobuf/types/known/structpb"
)

func DataConnectorSpec_ToProto(mapCtx *direct.MapContext, in *krm.DataConnectorSpec) *pb.DataConnector {
	if in == nil {
		return nil
	}
	out := &pb.DataConnector{}

	if len(in.Params.Raw) > 0 {
		var rawMap map[string]any
		if err := json.Unmarshal(in.Params.Raw, &rawMap); err != nil {
			mapCtx.Errorf("unmarshaling params: %w", err)
		} else {
			s, err := structpb.NewStruct(rawMap)
			if err != nil {
				mapCtx.Errorf("converting params to structpb: %w", err)
			} else {
				out.DataConnectorParams = &pb.DataConnector_Params{Params: s}
			}
		}
	} else if in.JsonParams != nil {
		out.DataConnectorParams = &pb.DataConnector_JsonParams{JsonParams: *in.JsonParams}
	}

	out.DataSource = direct.ValueOf(in.DataSource)
	out.RemoveParamKeys = in.RemoveParamKeys
	out.RefreshInterval = direct.StringDuration_ToProto(mapCtx, in.RefreshInterval)
	out.SyncMode = direct.Enum_ToProto[pb.DataConnector_SyncMode](mapCtx, in.SyncMode)
	out.KmsKeyName = direct.ValueOf(in.KMSKeyName)

	for _, mode := range in.ConnectorModes {
		out.ConnectorModes = append(out.ConnectorModes, direct.Enum_ToProto[pb.DataConnector_ConnectorMode](mapCtx, &mode))
	}

	out.StaticIpEnabled = direct.ValueOf(in.StaticIPEnabled)
	out.AclEnabled = direct.ValueOf(in.AclEnabled)
	out.CreateEuaSaas = direct.ValueOf(in.CreateEuaSaas)
	out.AutoRunDisabled = direct.ValueOf(in.AutoRunDisabled)
	out.IncrementalSyncDisabled = direct.ValueOf(in.IncrementalSyncDisabled)
	out.IncrementalRefreshInterval = direct.StringDuration_ToProto(mapCtx, in.IncrementalRefreshInterval)
	out.HybridIngestionDisabled = direct.ValueOf(in.HybridIngestionDisabled)
	out.ConnectorSourceId = direct.ValueOf(in.ConnectorSourceID)
	out.Tag = direct.ValueOf(in.Tag)

	if in.Metadata != nil {
		out.Metadata = DataConnector_ConnectorMetadata_v1alpha1_ToProto(mapCtx, in.Metadata)
	}

	return out
}

func DiscoveryEngineDataConnectorObservedState_FromProto(mapCtx *direct.MapContext, in *pb.DataConnector) *krm.DiscoveryEngineDataConnectorObservedState {
	if in == nil {
		return nil
	}
	out := &krm.DiscoveryEngineDataConnectorObservedState{}

	out.State = direct.Enum_FromProto(mapCtx, in.GetState())
	out.CreateTime = direct.StringTimestamp_FromProto(mapCtx, in.GetCreateTime())
	out.LatestPauseTime = direct.StringTimestamp_FromProto(mapCtx, in.GetLatestPauseTime())
	out.LastSyncTime = direct.StringTimestamp_FromProto(mapCtx, in.GetLastSyncTime())
	out.UpdateTime = direct.StringTimestamp_FromProto(mapCtx, in.GetUpdateTime())

	for _, st := range in.GetErrors() {
		out.Errors = append(out.Errors, common.Status{
			Code:    direct.LazyPtr(st.GetCode()),
			Message: direct.LazyPtr(st.GetMessage()),
		})
	}

	out.ActionState = direct.Enum_FromProto(mapCtx, in.GetActionState())
	out.StaticIPAddresses = in.GetStaticIpAddresses()
	out.OauthStaticIPAddresses = in.GetOauthStaticIpAddresses()

	for _, r := range in.GetBlockingReasons() {
		if s := direct.Enum_FromProto(mapCtx, r); s != nil {
			out.BlockingReasons = append(out.BlockingReasons, *s)
		}
	}

	out.PrivateConnectivityProjectID = direct.LazyPtr(in.GetPrivateConnectivityProjectId())
	out.ConnectorType = direct.Enum_FromProto(mapCtx, in.GetConnectorType())
	out.RealtimeState = direct.Enum_FromProto(mapCtx, in.GetRealtimeState())
	out.EgressFQDNs = in.GetEgressFqdns()
	out.VpcscEnabled = direct.LazyPtr(in.GetVpcscEnabled())

	return out
}
