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
	pb "cloud.google.com/go/discoveryengine/apiv1/discoveryenginepb"
	krmdiscoveryenginev1alpha1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/discoveryengine/v1alpha1"
	kmsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/kms/v1beta1"
	monitoringv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/monitoring/v1beta1"
	servicedirectoryv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/servicedirectory/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
)

func ActionConfig_v1alpha1_ToProto(mapCtx *direct.MapContext, in *krmdiscoveryenginev1alpha1.ActionConfig) *pb.ActionConfig {
	if in == nil {
		return nil
	}
	out := &pb.ActionConfig{}
	if oneof := direct.Struct_ToProto(mapCtx, &in.ActionParams); oneof != nil {
		out.ActionConfigParams = &pb.ActionConfig_ActionParams{ActionParams: oneof}
	}
	if oneof := ActionConfig_JsonActionParams_ToProto(mapCtx, in.JsonActionParams); oneof != nil {
		out.ActionConfigParams = oneof
	}
	// MISSING: IsActionConfigured
	if in.ServiceRef != nil {
		out.ServiceName = in.ServiceRef.External
	}
	out.UseStaticSecrets = direct.ValueOf(in.UseStaticSecrets)
	out.CreateBapConnection = direct.ValueOf(in.CreateBapConnection)
	if in.UserDefinedScopesMapping != nil {
		out.UserDefinedScopesMapping = make(map[string]*pb.ActionConfig_ScopeList, len(in.UserDefinedScopesMapping))
		for k, v := range in.UserDefinedScopesMapping {
			out.UserDefinedScopesMapping[k] = ActionConfig_ScopeList_v1alpha1_ToProto(mapCtx, &v)
		}
	}
	return out
}

func ActionConfig_v1alpha1_FromProto(mapCtx *direct.MapContext, in *pb.ActionConfig) *krmdiscoveryenginev1alpha1.ActionConfig {
	if in == nil {
		return nil
	}
	out := &krmdiscoveryenginev1alpha1.ActionConfig{}
	if v := direct.Struct_FromProto(mapCtx, in.GetActionParams()); v != nil {
		out.ActionParams = *v
	}
	out.JsonActionParams = direct.LazyPtr(in.GetJsonActionParams())
	// MISSING: IsActionConfigured
	if in.GetServiceName() != "" {
		out.ServiceRef = &servicedirectoryv1beta1.ServiceDirectoryServiceRef{External: in.GetServiceName()}
	}
	out.UseStaticSecrets = direct.LazyPtr(in.GetUseStaticSecrets())
	out.CreateBapConnection = direct.LazyPtr(in.GetCreateBapConnection())
	if in.UserDefinedScopesMapping != nil {
		out.UserDefinedScopesMapping = make(map[string]krmdiscoveryenginev1alpha1.ActionConfig_ScopeList, len(in.UserDefinedScopesMapping))
		for k, v := range in.UserDefinedScopesMapping {
			out.UserDefinedScopesMapping[k] = *ActionConfig_ScopeList_v1alpha1_FromProto(mapCtx, v)
		}
	}
	return out
}

func AlertPolicyConfig_v1alpha1_ToProto(mapCtx *direct.MapContext, in *krmdiscoveryenginev1alpha1.AlertPolicyConfig) *pb.AlertPolicyConfig {
	if in == nil {
		return nil
	}
	out := &pb.AlertPolicyConfig{}
	if in.AlertPolicyRef != nil {
		out.AlertPolicyName = in.AlertPolicyRef.External
	}
	out.AlertEnrollments = direct.Slice_ToProto(mapCtx, in.AlertEnrollments, AlertPolicyConfig_AlertEnrollment_v1alpha1_ToProto)
	return out
}

func AlertPolicyConfig_v1alpha1_FromProto(mapCtx *direct.MapContext, in *pb.AlertPolicyConfig) *krmdiscoveryenginev1alpha1.AlertPolicyConfig {
	if in == nil {
		return nil
	}
	out := &krmdiscoveryenginev1alpha1.AlertPolicyConfig{}
	if in.GetAlertPolicyName() != "" {
		out.AlertPolicyRef = &monitoringv1beta1.MonitoringAlertPolicyRef{External: in.GetAlertPolicyName()}
	}
	out.AlertEnrollments = direct.Slice_FromProto(mapCtx, in.AlertEnrollments, AlertPolicyConfig_AlertEnrollment_v1alpha1_FromProto)
	return out
}

func BapConfig_ToolspecOverride_v1alpha1_FromProto(mapCtx *direct.MapContext, in *pb.BAPConfig_ToolspecOverride) *krmdiscoveryenginev1alpha1.BapConfig_ToolspecOverride {
	if in == nil {
		return nil
	}
	out := &krmdiscoveryenginev1alpha1.BapConfig_ToolspecOverride{}
	for _, tool := range in.Tools {
		if v := direct.Struct_FromProto(mapCtx, tool); v != nil {
			out.Tools = append(out.Tools, *v)
		}
	}
	out.BaseVersion = direct.LazyPtr(in.GetBaseVersion())
	return out
}

func BapConfig_ToolspecOverride_v1alpha1_ToProto(mapCtx *direct.MapContext, in *krmdiscoveryenginev1alpha1.BapConfig_ToolspecOverride) *pb.BAPConfig_ToolspecOverride {
	if in == nil {
		return nil
	}
	out := &pb.BAPConfig_ToolspecOverride{}
	for _, tool := range in.Tools {
		if v := direct.Struct_ToProto(mapCtx, &tool); v != nil {
			out.Tools = append(out.Tools, v)
		}
	}
	out.BaseVersion = direct.ValueOf(in.BaseVersion)
	return out
}

func DataConnector_EndUserConfig_v1alpha1_ToProto(mapCtx *direct.MapContext, in *krmdiscoveryenginev1alpha1.DataConnector_EndUserConfig) *pb.DataConnector_EndUserConfig {
	if in == nil {
		return nil
	}
	out := &pb.DataConnector_EndUserConfig{}
	if oneof := direct.Struct_ToProto(mapCtx, &in.AuthParams); oneof != nil {
		out.AuthConfig = &pb.DataConnector_EndUserConfig_AuthParams{AuthParams: oneof}
	}
	if oneof := DataConnector_EndUserConfig_JsonAuthParams_ToProto(mapCtx, in.JsonAuthParams); oneof != nil {
		out.AuthConfig = oneof
	}
	out.AdditionalParams = direct.Struct_ToProto(mapCtx, &in.AdditionalParams)
	out.Tenant = Tenant_v1alpha1_ToProto(mapCtx, in.Tenant)
	return out
}

func DataConnector_FederatedConfig_v1alpha1_ToProto(mapCtx *direct.MapContext, in *krmdiscoveryenginev1alpha1.DataConnector_FederatedConfig) *pb.DataConnector_FederatedConfig {
	if in == nil {
		return nil
	}
	out := &pb.DataConnector_FederatedConfig{}
	if oneof := direct.Struct_ToProto(mapCtx, &in.AuthParams); oneof != nil {
		out.AuthConfig = &pb.DataConnector_FederatedConfig_AuthParams{AuthParams: oneof}
	}
	if oneof := DataConnector_FederatedConfig_JsonAuthParams_ToProto(mapCtx, in.JsonAuthParams); oneof != nil {
		out.AuthConfig = oneof
	}
	out.AdditionalParams = direct.Struct_ToProto(mapCtx, &in.AdditionalParams)
	return out
}

func DataConnector_SourceEntity_v1alpha1_ToProto(mapCtx *direct.MapContext, in *krmdiscoveryenginev1alpha1.DataConnector_SourceEntity) *pb.DataConnector_SourceEntity {
	if in == nil {
		return nil
	}
	out := &pb.DataConnector_SourceEntity{}
	if oneof := direct.Struct_ToProto(mapCtx, &in.Params); oneof != nil {
		out.EntityParams = &pb.DataConnector_SourceEntity_Params{Params: oneof}
	}
	if oneof := DataConnector_SourceEntity_JsonParams_ToProto(mapCtx, in.JsonParams); oneof != nil {
		out.EntityParams = oneof
	}
	out.EntityName = direct.ValueOf(in.EntityName)
	out.KeyPropertyMappings = in.KeyPropertyMappings
	// MISSING: DataStore
	out.StartingSchema = Schema_v1alpha1_ToProto(mapCtx, in.StartingSchema)
	out.HealthcareFhirConfig = HealthcareFhirConfig_v1alpha1_ToProto(mapCtx, in.HealthcareFhirConfig)
	return out
}

func DestinationConfig_v1alpha1_ToProto(mapCtx *direct.MapContext, in *krmdiscoveryenginev1alpha1.DestinationConfig) *pb.DestinationConfig {
	if in == nil {
		return nil
	}
	out := &pb.DestinationConfig{}
	if oneof := direct.Struct_ToProto(mapCtx, &in.Params); oneof != nil {
		out.DestinationConfigParams = &pb.DestinationConfig_Params{Params: oneof}
	}
	if oneof := DestinationConfig_JsonParams_ToProto(mapCtx, in.JsonParams); oneof != nil {
		out.DestinationConfigParams = oneof
	}
	out.Key = direct.ValueOf(in.Key)
	out.Destinations = direct.Slice_ToProto(mapCtx, in.Destinations, DestinationConfig_Destination_v1alpha1_ToProto)
	return out
}

func DiscoveryEngineDataConnectorObservedState_v1alpha1_FromProto(mapCtx *direct.MapContext, in *pb.DataConnector) *krmdiscoveryenginev1alpha1.DiscoveryEngineDataConnectorObservedState {
	if in == nil {
		return nil
	}
	out := &krmdiscoveryenginev1alpha1.DiscoveryEngineDataConnectorObservedState{}
	out.DataConnector = DataConnectorObservedState_v1alpha1_FromProto(mapCtx, in)
	return out
}

func DiscoveryEngineDataConnectorObservedState_v1alpha1_ToProto(mapCtx *direct.MapContext, in *krmdiscoveryenginev1alpha1.DiscoveryEngineDataConnectorObservedState) *pb.DataConnector {
	if in == nil {
		return nil
	}
	return DataConnectorObservedState_v1alpha1_ToProto(mapCtx, in.DataConnector)
}

func DataConnectorObservedState_v1alpha1_FromProto(mapCtx *direct.MapContext, in *pb.DataConnector) *krmdiscoveryenginev1alpha1.DataConnectorObservedState {
	if in == nil {
		return nil
	}
	out := &krmdiscoveryenginev1alpha1.DataConnectorObservedState{}
	// MISSING: Name
	out.State = direct.Enum_FromProto(mapCtx, in.GetState())
	out.Entities = direct.Slice_FromProto(mapCtx, in.Entities, DataConnector_SourceEntityObservedState_v1alpha1_FromProto)
	out.CreateTime = direct.StringTimestamp_FromProto(mapCtx, in.GetCreateTime())
	out.LatestPauseTime = direct.StringTimestamp_FromProto(mapCtx, in.GetLatestPauseTime())
	out.LastSyncTime = direct.StringTimestamp_FromProto(mapCtx, in.GetLastSyncTime())
	out.UpdateTime = direct.StringTimestamp_FromProto(mapCtx, in.GetUpdateTime())
	out.Errors = direct.Slice_FromProto(mapCtx, in.Errors, direct.Status_FromProto)
	out.ActionState = direct.Enum_FromProto(mapCtx, in.GetActionState())
	out.ActionConfig = ActionConfigObservedState_v1alpha1_FromProto(mapCtx, in.GetActionConfig())
	out.StaticIPAddresses = in.StaticIpAddresses
	out.OauthStaticIPAddresses = in.OauthStaticIpAddresses
	out.BlockingReasons = direct.EnumSlice_FromProto(mapCtx, in.BlockingReasons)
	out.PrivateConnectivityProjectID = direct.LazyPtr(in.GetPrivateConnectivityProjectId())
	out.ConnectorType = direct.Enum_FromProto(mapCtx, in.GetConnectorType())
	out.RealtimeState = direct.Enum_FromProto(mapCtx, in.GetRealtimeState())
	out.EgressFQDNs = in.EgressFqdns
	out.VpcscEnabled = direct.LazyPtr(in.GetVpcscEnabled())
	out.DynamicTools = direct.Slice_FromProto(mapCtx, in.DynamicTools, DynamicToolObservedState_v1alpha1_FromProto)
	return out
}

func DataConnectorObservedState_v1alpha1_ToProto(mapCtx *direct.MapContext, in *krmdiscoveryenginev1alpha1.DataConnectorObservedState) *pb.DataConnector {
	if in == nil {
		return nil
	}
	out := &pb.DataConnector{}
	// MISSING: Name
	out.State = direct.Enum_ToProto[pb.DataConnector_State](mapCtx, in.State)
	out.Entities = direct.Slice_ToProto(mapCtx, in.Entities, DataConnector_SourceEntityObservedState_v1alpha1_ToProto)
	out.CreateTime = direct.StringTimestamp_ToProto(mapCtx, in.CreateTime)
	out.LatestPauseTime = direct.StringTimestamp_ToProto(mapCtx, in.LatestPauseTime)
	out.LastSyncTime = direct.StringTimestamp_ToProto(mapCtx, in.LastSyncTime)
	out.UpdateTime = direct.StringTimestamp_ToProto(mapCtx, in.UpdateTime)
	out.Errors = direct.Slice_ToProto(mapCtx, in.Errors, direct.Status_ToProto)
	out.ActionState = direct.Enum_ToProto[pb.DataConnector_State](mapCtx, in.ActionState)
	out.ActionConfig = ActionConfigObservedState_v1alpha1_ToProto(mapCtx, in.ActionConfig)
	out.StaticIpAddresses = in.StaticIPAddresses
	out.OauthStaticIpAddresses = in.OauthStaticIPAddresses
	out.BlockingReasons = direct.EnumSlice_ToProto[pb.DataConnector_BlockingReason](mapCtx, in.BlockingReasons)
	out.PrivateConnectivityProjectId = direct.ValueOf(in.PrivateConnectivityProjectID)
	out.ConnectorType = direct.Enum_ToProto[pb.ConnectorType](mapCtx, in.ConnectorType)
	out.RealtimeState = direct.Enum_ToProto[pb.DataConnector_State](mapCtx, in.RealtimeState)
	out.EgressFqdns = in.EgressFQDNs
	out.VpcscEnabled = direct.ValueOf(in.VpcscEnabled)
	out.DynamicTools = direct.Slice_ToProto(mapCtx, in.DynamicTools, DynamicToolObservedState_v1alpha1_ToProto)
	return out
}

func DiscoveryEngineDataConnectorSpec_v1alpha1_ToProto(mapCtx *direct.MapContext, in *krmdiscoveryenginev1alpha1.DiscoveryEngineDataConnectorSpec) *pb.DataConnector {
	if in == nil {
		return nil
	}
	return DataConnector_v1alpha1_ToProto(mapCtx, in.DataConnector)
}

func DiscoveryEngineDataConnectorSpec_v1alpha1_FromProto(mapCtx *direct.MapContext, in *pb.DataConnector) *krmdiscoveryenginev1alpha1.DiscoveryEngineDataConnectorSpec {
	if in == nil {
		return nil
	}
	out := &krmdiscoveryenginev1alpha1.DiscoveryEngineDataConnectorSpec{}
	out.DataConnector = DataConnector_v1alpha1_FromProto(mapCtx, in)
	return out
}

func DiscoveryEngineDataConnectorSetUpRequest_v1alpha1_ToProto(mapCtx *direct.MapContext, in *krmdiscoveryenginev1alpha1.DiscoveryEngineDataConnectorSpec) *pb.SetUpDataConnectorRequest {
	if in == nil {
		return nil
	}
	out := &pb.SetUpDataConnectorRequest{}
	// parent is derived from projectRef & location by controller
	out.CollectionId = direct.ValueOf(in.CollectionID)
	out.CollectionDisplayName = direct.ValueOf(in.CollectionDisplayName)
	out.DataConnector = DataConnector_v1alpha1_ToProto(mapCtx, in.DataConnector)
	return out
}

func DataConnector_v1alpha1_ToProto(mapCtx *direct.MapContext, in *krmdiscoveryenginev1alpha1.DataConnector) *pb.DataConnector {
	if in == nil {
		return nil
	}
	out := &pb.DataConnector{}
	if oneof := direct.Struct_ToProto(mapCtx, &in.Params); oneof != nil {
		out.DataConnectorParams = &pb.DataConnector_Params{Params: oneof}
	}
	if oneof := DataConnector_JsonParams_ToProto(mapCtx, in.JsonParams); oneof != nil {
		out.DataConnectorParams = oneof
	}
	// MISSING: Name
	out.DataSource = direct.ValueOf(in.DataSource)
	out.RemoveParamKeys = in.RemoveParamKeys
	out.RefreshInterval = direct.StringDuration_ToProto(mapCtx, in.RefreshInterval)
	out.NextSyncTime = DateTime_v1alpha1_ToProto(mapCtx, in.NextSyncTime)
	out.Entities = direct.Slice_ToProto(mapCtx, in.Entities, DataConnector_SourceEntity_v1alpha1_ToProto)
	out.SyncMode = direct.Enum_ToProto[pb.DataConnector_SyncMode](mapCtx, in.SyncMode)
	if in.KMSKeyRef != nil {
		out.KmsKeyName = in.KMSKeyRef.External
	}
	out.DestinationConfigs = direct.Slice_ToProto(mapCtx, in.DestinationConfigs, DestinationConfig_v1alpha1_ToProto)
	out.ActionConfig = ActionConfig_v1alpha1_ToProto(mapCtx, in.ActionConfig)
	out.EndUserConfig = DataConnector_EndUserConfig_v1alpha1_ToProto(mapCtx, in.EndUserConfig)
	out.FederatedConfig = DataConnector_FederatedConfig_v1alpha1_ToProto(mapCtx, in.FederatedConfig)
	out.ConnectorModes = direct.EnumSlice_ToProto[pb.DataConnector_ConnectorMode](mapCtx, in.ConnectorModes)
	out.StaticIpEnabled = direct.ValueOf(in.StaticIPEnabled)
	out.IdentityScheduleConfig = IdentityScheduleConfig_v1alpha1_ToProto(mapCtx, in.IdentityScheduleConfig)
	out.BapConfig = BapConfig_v1alpha1_ToProto(mapCtx, in.BapConfig)
	out.AlertPolicyConfigs = direct.Slice_ToProto(mapCtx, in.AlertPolicyConfigs, AlertPolicyConfig_v1alpha1_ToProto)
	out.RealtimeSyncConfig = DataConnector_RealtimeSyncConfig_v1alpha1_ToProto(mapCtx, in.RealtimeSyncConfig)
	out.AclEnabled = direct.ValueOf(in.AclEnabled)
	out.CreateEuaSaas = direct.ValueOf(in.CreateEuaSaas)
	out.AutoRunDisabled = direct.ValueOf(in.AutoRunDisabled)
	out.IncrementalSyncDisabled = direct.ValueOf(in.IncrementalSyncDisabled)
	out.IncrementalRefreshInterval = direct.StringDuration_ToProto(mapCtx, in.IncrementalRefreshInterval)
	out.HybridIngestionDisabled = direct.ValueOf(in.HybridIngestionDisabled)
	out.DataProtectionPolicy = DataProtectionPolicy_v1alpha1_ToProto(mapCtx, in.DataProtectionPolicy)
	// MISSING: EgressFqdns
	out.CliConfig = CliConfig_v1alpha1_ToProto(mapCtx, in.CliConfig)
	out.ConnectorSourceId = direct.ValueOf(in.ConnectorSourceID)
	out.Tag = direct.ValueOf(in.Tag)
	out.Metadata = DataConnector_ConnectorMetadata_v1alpha1_ToProto(mapCtx, in.Metadata)
	return out
}

func DataConnector_v1alpha1_FromProto(mapCtx *direct.MapContext, in *pb.DataConnector) *krmdiscoveryenginev1alpha1.DataConnector {
	if in == nil {
		return nil
	}
	out := &krmdiscoveryenginev1alpha1.DataConnector{}
	if v := direct.Struct_FromProto(mapCtx, in.GetParams()); v != nil {
		out.Params = *v
	}
	out.JsonParams = direct.LazyPtr(in.GetJsonParams())
	// MISSING: Name
	out.DataSource = direct.LazyPtr(in.GetDataSource())
	out.RemoveParamKeys = in.RemoveParamKeys
	out.RefreshInterval = direct.StringDuration_FromProto(mapCtx, in.GetRefreshInterval())
	out.NextSyncTime = DateTime_v1alpha1_FromProto(mapCtx, in.GetNextSyncTime())
	out.Entities = direct.Slice_FromProto(mapCtx, in.Entities, DataConnector_SourceEntity_v1alpha1_FromProto)
	out.SyncMode = direct.Enum_FromProto(mapCtx, in.GetSyncMode())
	if in.GetKmsKeyName() != "" {
		out.KMSKeyRef = &kmsv1beta1.KMSCryptoKeyRef{External: in.GetKmsKeyName()}
	}
	out.DestinationConfigs = direct.Slice_FromProto(mapCtx, in.DestinationConfigs, DestinationConfig_v1alpha1_FromProto)
	out.ActionConfig = ActionConfig_v1alpha1_FromProto(mapCtx, in.GetActionConfig())
	out.EndUserConfig = DataConnector_EndUserConfig_v1alpha1_FromProto(mapCtx, in.GetEndUserConfig())
	out.FederatedConfig = DataConnector_FederatedConfig_v1alpha1_FromProto(mapCtx, in.GetFederatedConfig())
	out.ConnectorModes = direct.EnumSlice_FromProto(mapCtx, in.ConnectorModes)
	out.StaticIPEnabled = direct.LazyPtr(in.GetStaticIpEnabled())
	out.IdentityScheduleConfig = IdentityScheduleConfig_v1alpha1_FromProto(mapCtx, in.GetIdentityScheduleConfig())
	out.BapConfig = BapConfig_v1alpha1_FromProto(mapCtx, in.GetBapConfig())
	out.AlertPolicyConfigs = direct.Slice_FromProto(mapCtx, in.AlertPolicyConfigs, AlertPolicyConfig_v1alpha1_FromProto)
	out.RealtimeSyncConfig = DataConnector_RealtimeSyncConfig_v1alpha1_FromProto(mapCtx, in.GetRealtimeSyncConfig())
	out.AclEnabled = direct.LazyPtr(in.GetAclEnabled())
	out.CreateEuaSaas = direct.LazyPtr(in.GetCreateEuaSaas())
	out.AutoRunDisabled = direct.LazyPtr(in.GetAutoRunDisabled())
	out.IncrementalSyncDisabled = direct.LazyPtr(in.GetIncrementalSyncDisabled())
	out.IncrementalRefreshInterval = direct.StringDuration_FromProto(mapCtx, in.GetIncrementalRefreshInterval())
	out.HybridIngestionDisabled = direct.LazyPtr(in.GetHybridIngestionDisabled())
	out.DataProtectionPolicy = DataProtectionPolicy_v1alpha1_FromProto(mapCtx, in.GetDataProtectionPolicy())
	// MISSING: EgressFqdns
	out.CliConfig = CliConfig_v1alpha1_FromProto(mapCtx, in.GetCliConfig())
	out.ConnectorSourceID = direct.LazyPtr(in.GetConnectorSourceId())
	out.Tag = direct.LazyPtr(in.GetTag())
	out.Metadata = DataConnector_ConnectorMetadata_v1alpha1_FromProto(mapCtx, in.GetMetadata())
	return out
}

func Schema_v1alpha1_ToProto(mapCtx *direct.MapContext, in *krmdiscoveryenginev1alpha1.Schema) *pb.Schema {
	if in == nil {
		return nil
	}
	out := &pb.Schema{}
	if oneof := direct.Struct_ToProto(mapCtx, &in.StructSchema); oneof != nil {
		out.Schema = &pb.Schema_StructSchema{StructSchema: oneof}
	}
	if oneof := Schema_JsonSchema_ToProto(mapCtx, in.JsonSchema); oneof != nil {
		out.Schema = oneof
	}
	if in.SchemaRef != nil {
		out.Name = in.SchemaRef.External
	}
	return out
}

func Schema_v1alpha1_FromProto(mapCtx *direct.MapContext, in *pb.Schema) *krmdiscoveryenginev1alpha1.Schema {
	if in == nil {
		return nil
	}
	out := &krmdiscoveryenginev1alpha1.Schema{}
	if v := direct.Struct_FromProto(mapCtx, in.GetStructSchema()); v != nil {
		out.StructSchema = *v
	}
	out.JsonSchema = direct.LazyPtr(in.GetJsonSchema())
	if in.GetName() != "" {
		out.SchemaRef = &krmdiscoveryenginev1alpha1.DiscoveryEngineSchemaRef{External: in.GetName()}
	}
	return out
}

func HealthcareFhirConfig_v1alpha1_FromProto(mapCtx *direct.MapContext, in *pb.HealthcareFhirConfig) *krmdiscoveryenginev1alpha1.HealthcareFhirConfig {
	if in == nil {
		return nil
	}
	out := &krmdiscoveryenginev1alpha1.HealthcareFhirConfig{}
	out.EnableConfigurableSchema = direct.LazyPtr(in.GetEnableConfigurableSchema())
	out.EnableStaticIndexingForBatchIngestion = direct.LazyPtr(in.GetEnableStaticIndexingForBatchIngestion())
	out.InitialFilterGroups = in.InitialFilterGroups
	return out
}

func HealthcareFhirConfig_v1alpha1_ToProto(mapCtx *direct.MapContext, in *krmdiscoveryenginev1alpha1.HealthcareFhirConfig) *pb.HealthcareFhirConfig {
	if in == nil {
		return nil
	}
	out := &pb.HealthcareFhirConfig{}
	out.EnableConfigurableSchema = direct.ValueOf(in.EnableConfigurableSchema)
	out.EnableStaticIndexingForBatchIngestion = direct.ValueOf(in.EnableStaticIndexingForBatchIngestion)
	out.InitialFilterGroups = in.InitialFilterGroups
	return out
}
