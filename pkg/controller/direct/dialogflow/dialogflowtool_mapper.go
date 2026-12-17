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

package dialogflow

import (
	pb "cloud.google.com/go/dialogflow/apiv2/dialogflowpb"
	connectorsv1alpha1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/connectors/v1alpha1"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/dialogflow/v1alpha1"
	secretmanagerv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/secretmanager/v1beta1"
	servicedirectoryv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/servicedirectory/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
)

func ActionConfirmationRequirement_FromProto(mapCtx *direct.MapContext, in map[string]pb.Tool_ConfirmationRequirement) map[string]string {
	if in == nil {
		return nil
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v.String()
	}
	return out
}

func ActionConfirmationRequirement_ToProto(mapCtx *direct.MapContext, in map[string]string) map[string]pb.Tool_ConfirmationRequirement {
	if in == nil {
		return nil
	}
	out := make(map[string]pb.Tool_ConfirmationRequirement, len(in))
	for k, v := range in {
		if val, ok := pb.Tool_ConfirmationRequirement_value[v]; ok {
			out[k] = pb.Tool_ConfirmationRequirement(val)
		} else {
			mapCtx.Errorf("unknown ConfirmationRequirement enum value: %s", v)
		}
	}
	return out
}

func DialogflowToolObservedState_FromProto(mapCtx *direct.MapContext, in *pb.Tool) *krm.DialogflowToolObservedState {
	if in == nil {
		return nil
	}
	out := &krm.DialogflowToolObservedState{}
	// MISSING: Name
	// MISSING: ExtensionSpec
	out.CreateTime = direct.StringTimestamp_FromProto(mapCtx, in.GetCreateTime())
	out.UpdateTime = direct.StringTimestamp_FromProto(mapCtx, in.GetUpdateTime())
	out.SatisfiesPzs = in.SatisfiesPzs
	out.SatisfiesPzi = in.SatisfiesPzi
	return out
}

func DialogflowToolObservedState_ToProto(mapCtx *direct.MapContext, in *krm.DialogflowToolObservedState) *pb.Tool {
	if in == nil {
		return nil
	}
	out := &pb.Tool{}
	// MISSING: Name
	// MISSING: ExtensionSpec
	out.CreateTime = direct.StringTimestamp_ToProto(mapCtx, in.CreateTime)
	out.UpdateTime = direct.StringTimestamp_ToProto(mapCtx, in.UpdateTime)
	out.SatisfiesPzs = in.SatisfiesPzs
	out.SatisfiesPzi = in.SatisfiesPzi
	return out
}

func DialogflowToolSpec_FromProto(mapCtx *direct.MapContext, in *pb.Tool) *krm.DialogflowToolSpec {
	if in == nil {
		return nil
	}
	out := &krm.DialogflowToolSpec{}
	// MISSING: Name
	out.ToolKey = direct.LazyPtr(in.GetToolKey())
	out.DisplayName = direct.LazyPtr(in.GetDisplayName())
	out.Description = direct.LazyPtr(in.GetDescription())
	out.ActionConfirmationRequirement = ActionConfirmationRequirement_FromProto(mapCtx, in.ActionConfirmationRequirement)
	// MISSING: ExtensionSpec
	out.FunctionSpec = Tool_FunctionTool_FromProto(mapCtx, in.GetFunctionSpec())
	out.ConnectorSpec = Tool_ConnectorTool_FromProto(mapCtx, in.GetConnectorSpec())
	out.OpenAPISpec = Tool_OpenAPITool_FromProto(mapCtx, in.GetOpenApiSpec())
	return out
}

func DialogflowToolSpec_ToProto(mapCtx *direct.MapContext, in *krm.DialogflowToolSpec) *pb.Tool {
	if in == nil {
		return nil
	}
	out := &pb.Tool{}
	// MISSING: Name
	out.ToolKey = direct.ValueOf(in.ToolKey)
	out.DisplayName = direct.ValueOf(in.DisplayName)
	out.Description = direct.ValueOf(in.Description)
	out.ActionConfirmationRequirement = ActionConfirmationRequirement_ToProto(mapCtx, in.ActionConfirmationRequirement)
	// MISSING: ExtensionSpec
	if oneof := Tool_FunctionTool_ToProto(mapCtx, in.FunctionSpec); oneof != nil {
		out.Specification = &pb.Tool_FunctionSpec{FunctionSpec: oneof}
	}
	if oneof := Tool_ConnectorTool_ToProto(mapCtx, in.ConnectorSpec); oneof != nil {
		out.Specification = &pb.Tool_ConnectorSpec{ConnectorSpec: oneof}
	}
	if oneof := Tool_OpenAPITool_ToProto(mapCtx, in.OpenAPISpec); oneof != nil {
		out.Specification = &pb.Tool_OpenApiSpec{OpenApiSpec: oneof}
	}
	return out
}

func Tool_Authentication_FromProto(mapCtx *direct.MapContext, in *pb.Tool_Authentication) *krm.Tool_Authentication {
	if in == nil {
		return nil
	}
	out := &krm.Tool_Authentication{}
	out.APIKeyConfig = Tool_Authentication_APIKeyConfig_FromProto(mapCtx, in.GetApiKeyConfig())
	out.OauthConfig = Tool_Authentication_OAuthConfig_FromProto(mapCtx, in.GetOauthConfig())
	out.ServiceAgentAuthConfig = Tool_Authentication_ServiceAgentAuthConfig_FromProto(mapCtx, in.GetServiceAgentAuthConfig())
	out.BearerTokenConfig = Tool_Authentication_BearerTokenConfig_FromProto(mapCtx, in.GetBearerTokenConfig())
	return out
}

func Tool_Authentication_ToProto(mapCtx *direct.MapContext, in *krm.Tool_Authentication) *pb.Tool_Authentication {
	if in == nil {
		return nil
	}
	out := &pb.Tool_Authentication{}
	if oneof := Tool_Authentication_APIKeyConfig_ToProto(mapCtx, in.APIKeyConfig); oneof != nil {
		out.AuthConfig = &pb.Tool_Authentication_ApiKeyConfig_{ApiKeyConfig: oneof}
	}
	if oneof := Tool_Authentication_OAuthConfig_ToProto(mapCtx, in.OauthConfig); oneof != nil {
		out.AuthConfig = &pb.Tool_Authentication_OauthConfig{OauthConfig: oneof}
	}
	if oneof := Tool_Authentication_ServiceAgentAuthConfig_ToProto(mapCtx, in.ServiceAgentAuthConfig); oneof != nil {
		out.AuthConfig = &pb.Tool_Authentication_ServiceAgentAuthConfig_{ServiceAgentAuthConfig: oneof}
	}
	if oneof := Tool_Authentication_BearerTokenConfig_ToProto(mapCtx, in.BearerTokenConfig); oneof != nil {
		out.AuthConfig = &pb.Tool_Authentication_BearerTokenConfig_{BearerTokenConfig: oneof}
	}
	return out
}

func Tool_Authentication_APIKeyConfig_FromProto(mapCtx *direct.MapContext, in *pb.Tool_Authentication_ApiKeyConfig) *krm.Tool_Authentication_APIKeyConfig {
	if in == nil {
		return nil
	}
	out := &krm.Tool_Authentication_APIKeyConfig{}
	out.KeyName = direct.LazyPtr(in.GetKeyName())
	out.APIKey = direct.LazyPtr(in.GetApiKey())
	if in.GetSecretVersionForApiKey() != "" {
		out.SecretVersionForAPIKeyRef = &secretmanagerv1beta1.SecretManagerSecretVersionRef{External: in.GetSecretVersionForApiKey()}
	}
	out.RequestLocation = direct.Enum_FromProto(mapCtx, in.GetRequestLocation())
	return out
}

func Tool_Authentication_APIKeyConfig_ToProto(mapCtx *direct.MapContext, in *krm.Tool_Authentication_APIKeyConfig) *pb.Tool_Authentication_ApiKeyConfig {
	if in == nil {
		return nil
	}
	out := &pb.Tool_Authentication_ApiKeyConfig{}
	out.KeyName = direct.ValueOf(in.KeyName)
	out.ApiKey = direct.ValueOf(in.APIKey)
	if in.SecretVersionForAPIKeyRef != nil {
		out.SecretVersionForApiKey = in.SecretVersionForAPIKeyRef.External
	}
	out.RequestLocation = direct.Enum_ToProto[pb.Tool_Authentication_RequestLocation](mapCtx, in.RequestLocation)
	return out
}

func Tool_Authentication_BearerTokenConfig_FromProto(mapCtx *direct.MapContext, in *pb.Tool_Authentication_BearerTokenConfig) *krm.Tool_Authentication_BearerTokenConfig {
	if in == nil {
		return nil
	}
	out := &krm.Tool_Authentication_BearerTokenConfig{}
	out.Token = direct.LazyPtr(in.GetToken())
	if in.GetSecretVersionForToken() != "" {
		out.SecretVersionForTokenRef = &secretmanagerv1beta1.SecretManagerSecretVersionRef{External: in.GetSecretVersionForToken()}
	}
	return out
}

func Tool_Authentication_BearerTokenConfig_ToProto(mapCtx *direct.MapContext, in *krm.Tool_Authentication_BearerTokenConfig) *pb.Tool_Authentication_BearerTokenConfig {
	if in == nil {
		return nil
	}
	out := &pb.Tool_Authentication_BearerTokenConfig{}
	out.Token = direct.ValueOf(in.Token)
	if in.SecretVersionForTokenRef != nil {
		out.SecretVersionForToken = in.SecretVersionForTokenRef.External
	}
	return out
}

func Tool_Authentication_OAuthConfig_FromProto(mapCtx *direct.MapContext, in *pb.Tool_Authentication_OAuthConfig) *krm.Tool_Authentication_OAuthConfig {
	if in == nil {
		return nil
	}
	out := &krm.Tool_Authentication_OAuthConfig{}
	out.OauthGrantType = direct.Enum_FromProto(mapCtx, in.GetOauthGrantType())
	out.ClientID = direct.LazyPtr(in.GetClientId())
	out.ClientSecret = direct.LazyPtr(in.GetClientSecret())
	if in.GetSecretVersionForClientSecret() != "" {
		out.SecretVersionForClientSecretRef = &secretmanagerv1beta1.SecretManagerSecretVersionRef{External: in.GetSecretVersionForClientSecret()}
	}
	out.TokenEndpoint = direct.LazyPtr(in.GetTokenEndpoint())
	out.Scopes = in.Scopes
	return out
}

func Tool_Authentication_OAuthConfig_ToProto(mapCtx *direct.MapContext, in *krm.Tool_Authentication_OAuthConfig) *pb.Tool_Authentication_OAuthConfig {
	if in == nil {
		return nil
	}
	out := &pb.Tool_Authentication_OAuthConfig{}
	out.OauthGrantType = direct.Enum_ToProto[pb.Tool_Authentication_OAuthConfig_OauthGrantType](mapCtx, in.OauthGrantType)
	out.ClientId = direct.ValueOf(in.ClientID)
	out.ClientSecret = direct.ValueOf(in.ClientSecret)
	if in.SecretVersionForClientSecretRef != nil {
		out.SecretVersionForClientSecret = in.SecretVersionForClientSecretRef.External
	}
	out.TokenEndpoint = direct.ValueOf(in.TokenEndpoint)
	out.Scopes = in.Scopes
	return out
}

func Tool_Authentication_ServiceAgentAuthConfig_FromProto(mapCtx *direct.MapContext, in *pb.Tool_Authentication_ServiceAgentAuthConfig) *krm.Tool_Authentication_ServiceAgentAuthConfig {
	if in == nil {
		return nil
	}
	out := &krm.Tool_Authentication_ServiceAgentAuthConfig{}
	out.ServiceAgentAuth = direct.Enum_FromProto(mapCtx, in.GetServiceAgentAuth())
	return out
}

func Tool_Authentication_ServiceAgentAuthConfig_ToProto(mapCtx *direct.MapContext, in *krm.Tool_Authentication_ServiceAgentAuthConfig) *pb.Tool_Authentication_ServiceAgentAuthConfig {
	if in == nil {
		return nil
	}
	out := &pb.Tool_Authentication_ServiceAgentAuthConfig{}
	out.ServiceAgentAuth = direct.Enum_ToProto[pb.Tool_Authentication_ServiceAgentAuthConfig_ServiceAgentAuth](mapCtx, in.ServiceAgentAuth)
	return out
}

func Tool_ConnectorTool_FromProto(mapCtx *direct.MapContext, in *pb.Tool_ConnectorTool) *krm.Tool_ConnectorTool {
	if in == nil {
		return nil
	}
	out := &krm.Tool_ConnectorTool{}
	if in.GetName() != "" {
		out.ConnectionRef = &connectorsv1alpha1.ConnectorsConnectionRef{External: in.GetName()}
	}
	out.Actions = direct.Slice_FromProto(mapCtx, in.Actions, Tool_ConnectorTool_Action_FromProto)
	return out
}

func Tool_ConnectorTool_ToProto(mapCtx *direct.MapContext, in *krm.Tool_ConnectorTool) *pb.Tool_ConnectorTool {
	if in == nil {
		return nil
	}
	out := &pb.Tool_ConnectorTool{}
	if in.ConnectionRef != nil {
		out.Name = in.ConnectionRef.External
	}
	out.Actions = direct.Slice_ToProto(mapCtx, in.Actions, Tool_ConnectorTool_Action_ToProto)
	return out
}

func Tool_ConnectorTool_Action_FromProto(mapCtx *direct.MapContext, in *pb.Tool_ConnectorTool_Action) *krm.Tool_ConnectorTool_Action {
	if in == nil {
		return nil
	}
	out := &krm.Tool_ConnectorTool_Action{}
	out.ConnectionActionID = direct.LazyPtr(in.GetConnectionActionId())
	out.EntityOperation = Tool_ConnectorTool_Action_EntityOperation_FromProto(mapCtx, in.GetEntityOperation())
	out.InputFields = in.InputFields
	out.OutputFields = in.OutputFields
	return out
}

func Tool_ConnectorTool_Action_ToProto(mapCtx *direct.MapContext, in *krm.Tool_ConnectorTool_Action) *pb.Tool_ConnectorTool_Action {
	if in == nil {
		return nil
	}
	out := &pb.Tool_ConnectorTool_Action{}
	if oneof := Tool_ConnectorTool_Action_ConnectionActionId_ToProto(mapCtx, in.ConnectionActionID); oneof != nil {
		out.ActionSpec = oneof
	}
	if oneof := Tool_ConnectorTool_Action_EntityOperation_ToProto(mapCtx, in.EntityOperation); oneof != nil {
		out.ActionSpec = &pb.Tool_ConnectorTool_Action_EntityOperation_{EntityOperation: oneof}
	}
	out.InputFields = in.InputFields
	out.OutputFields = in.OutputFields
	return out
}

func Tool_ConnectorTool_Action_ConnectionActionId_ToProto(mapCtx *direct.MapContext, in *string) *pb.Tool_ConnectorTool_Action_ConnectionActionId {
	if in == nil {
		return nil
	}
	return &pb.Tool_ConnectorTool_Action_ConnectionActionId{ConnectionActionId: *in}
}

func Tool_ConnectorTool_Action_EntityOperation_FromProto(mapCtx *direct.MapContext, in *pb.Tool_ConnectorTool_Action_EntityOperation) *krm.Tool_ConnectorTool_Action_EntityOperation {
	if in == nil {
		return nil
	}
	out := &krm.Tool_ConnectorTool_Action_EntityOperation{}
	out.EntityID = direct.LazyPtr(in.GetEntityId())
	out.Operation = direct.Enum_FromProto(mapCtx, in.GetOperation())
	return out
}

func Tool_ConnectorTool_Action_EntityOperation_ToProto(mapCtx *direct.MapContext, in *krm.Tool_ConnectorTool_Action_EntityOperation) *pb.Tool_ConnectorTool_Action_EntityOperation {
	if in == nil {
		return nil
	}
	out := &pb.Tool_ConnectorTool_Action_EntityOperation{}
	out.EntityId = direct.ValueOf(in.EntityID)
	out.Operation = direct.Enum_ToProto[pb.Tool_ConnectorTool_Action_EntityOperation_OperationType](mapCtx, in.Operation)
	return out
}

func Tool_FunctionTool_FromProto(mapCtx *direct.MapContext, in *pb.Tool_FunctionTool) *krm.Tool_FunctionTool {
	if in == nil {
		return nil
	}
	out := &krm.Tool_FunctionTool{}
	if v := direct.Struct_FromProto(mapCtx, in.GetInputSchema()); v != nil {
		out.InputSchema = *v
	}
	if v := direct.Struct_FromProto(mapCtx, in.GetOutputSchema()); v != nil {
		out.OutputSchema = *v
	}
	out.MethodType = direct.Enum_FromProto(mapCtx, in.GetMethodType())
	return out
}

func Tool_FunctionTool_ToProto(mapCtx *direct.MapContext, in *krm.Tool_FunctionTool) *pb.Tool_FunctionTool {
	if in == nil {
		return nil
	}
	out := &pb.Tool_FunctionTool{}
	out.InputSchema = direct.Struct_ToProto(mapCtx, &in.InputSchema)
	out.OutputSchema = direct.Struct_ToProto(mapCtx, &in.OutputSchema)
	out.MethodType = direct.Enum_ToProto[pb.Tool_MethodType](mapCtx, in.MethodType)
	return out
}

func Tool_OpenAPITool_FromProto(mapCtx *direct.MapContext, in *pb.Tool_OpenApiTool) *krm.Tool_OpenAPITool {
	if in == nil {
		return nil
	}
	out := &krm.Tool_OpenAPITool{}
	out.TextSchema = direct.LazyPtr(in.GetTextSchema())
	out.Authentication = Tool_Authentication_FromProto(mapCtx, in.GetAuthentication())
	out.TLSConfig = Tool_TLSConfig_FromProto(mapCtx, in.GetTlsConfig())
	out.ServiceDirectoryConfig = Tool_ServiceDirectoryConfig_FromProto(mapCtx, in.GetServiceDirectoryConfig())
	return out
}

func Tool_OpenAPITool_ToProto(mapCtx *direct.MapContext, in *krm.Tool_OpenAPITool) *pb.Tool_OpenApiTool {
	if in == nil {
		return nil
	}
	out := &pb.Tool_OpenApiTool{}
	if oneof := Tool_OpenAPITool_TextSchema_ToProto(mapCtx, in.TextSchema); oneof != nil {
		out.Schema = oneof
	}
	out.Authentication = Tool_Authentication_ToProto(mapCtx, in.Authentication)
	out.TlsConfig = Tool_TLSConfig_ToProto(mapCtx, in.TLSConfig)
	out.ServiceDirectoryConfig = Tool_ServiceDirectoryConfig_ToProto(mapCtx, in.ServiceDirectoryConfig)
	return out
}

func Tool_OpenAPITool_TextSchema_ToProto(mapCtx *direct.MapContext, in *string) *pb.Tool_OpenApiTool_TextSchema {
	if in == nil {
		return nil
	}
	return &pb.Tool_OpenApiTool_TextSchema{TextSchema: *in}
}

func Tool_ServiceDirectoryConfig_FromProto(mapCtx *direct.MapContext, in *pb.Tool_ServiceDirectoryConfig) *krm.Tool_ServiceDirectoryConfig {
	if in == nil {
		return nil
	}
	out := &krm.Tool_ServiceDirectoryConfig{}
	if in.GetService() != "" {
		out.ServiceRef = &servicedirectoryv1beta1.ServiceDirectoryServiceRef{External: in.GetService()}
	}
	return out
}

func Tool_ServiceDirectoryConfig_ToProto(mapCtx *direct.MapContext, in *krm.Tool_ServiceDirectoryConfig) *pb.Tool_ServiceDirectoryConfig {
	if in == nil {
		return nil
	}
	out := &pb.Tool_ServiceDirectoryConfig{}
	if in.ServiceRef != nil {
		out.Service = in.ServiceRef.External
	}
	return out
}

func Tool_TLSConfig_FromProto(mapCtx *direct.MapContext, in *pb.Tool_TLSConfig) *krm.Tool_TLSConfig {
	if in == nil {
		return nil
	}
	out := &krm.Tool_TLSConfig{}
	out.CACerts = direct.Slice_FromProto(mapCtx, in.CaCerts, Tool_TLSConfig_CACert_FromProto)
	return out
}

func Tool_TLSConfig_ToProto(mapCtx *direct.MapContext, in *krm.Tool_TLSConfig) *pb.Tool_TLSConfig {
	if in == nil {
		return nil
	}
	out := &pb.Tool_TLSConfig{}
	out.CaCerts = direct.Slice_ToProto(mapCtx, in.CACerts, Tool_TLSConfig_CACert_ToProto)
	return out
}

func Tool_TLSConfig_CACert_FromProto(mapCtx *direct.MapContext, in *pb.Tool_TLSConfig_CACert) *krm.Tool_TLSConfig_CACert {
	if in == nil {
		return nil
	}
	out := &krm.Tool_TLSConfig_CACert{}
	out.DisplayName = direct.LazyPtr(in.GetDisplayName())
	out.Cert = in.GetCert()
	return out
}

func Tool_TLSConfig_CACert_ToProto(mapCtx *direct.MapContext, in *krm.Tool_TLSConfig_CACert) *pb.Tool_TLSConfig_CACert {
	if in == nil {
		return nil
	}
	out := &pb.Tool_TLSConfig_CACert{}
	out.DisplayName = direct.ValueOf(in.DisplayName)
	out.Cert = in.Cert
	return out
}
