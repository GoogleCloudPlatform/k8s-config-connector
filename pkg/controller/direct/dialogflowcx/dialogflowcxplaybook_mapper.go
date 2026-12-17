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

package dialogflowcx

import (
	pb "cloud.google.com/go/dialogflow/cx/apiv3/cxpb"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/dialogflowcx/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
)

func CodeBlock_FromProto(mapCtx *direct.MapContext, in *pb.CodeBlock) *krm.CodeBlock {
	if in == nil {
		return nil
	}
	out := &krm.CodeBlock{}
	out.Code = direct.LazyPtr(in.GetCode())
	return out
}

func CodeBlock_ToProto(mapCtx *direct.MapContext, in *krm.CodeBlock) *pb.CodeBlock {
	if in == nil {
		return nil
	}
	out := &pb.CodeBlock{}
	out.Code = direct.ValueOf(in.Code)
	return out
}

func DialogflowCXPlaybookObservedState_FromProto(mapCtx *direct.MapContext, in *pb.Playbook) *krm.DialogflowCXPlaybookObservedState {
	if in == nil {
		return nil
	}
	out := &krm.DialogflowCXPlaybookObservedState{}
	// MISSING: Name
	out.TokenCount = direct.LazyPtr(in.GetTokenCount())
	out.CreateTime = direct.StringTimestamp_FromProto(mapCtx, in.GetCreateTime())
	out.UpdateTime = direct.StringTimestamp_FromProto(mapCtx, in.GetUpdateTime())
	out.ReferencedPlaybooks = in.ReferencedPlaybooks
	out.ReferencedFlows = in.ReferencedFlows
	out.InlineActions = in.InlineActions
	out.Handlers = direct.Slice_FromProto(mapCtx, in.Handlers, HandlerObservedState_FromProto)
	return out
}

func DialogflowCXPlaybookObservedState_ToProto(mapCtx *direct.MapContext, in *krm.DialogflowCXPlaybookObservedState) *pb.Playbook {
	if in == nil {
		return nil
	}
	out := &pb.Playbook{}
	// MISSING: Name
	out.TokenCount = direct.ValueOf(in.TokenCount)
	out.CreateTime = direct.StringTimestamp_ToProto(mapCtx, in.CreateTime)
	out.UpdateTime = direct.StringTimestamp_ToProto(mapCtx, in.UpdateTime)
	out.ReferencedPlaybooks = in.ReferencedPlaybooks
	out.ReferencedFlows = in.ReferencedFlows
	out.InlineActions = in.InlineActions
	out.Handlers = direct.Slice_ToProto(mapCtx, in.Handlers, HandlerObservedState_ToProto)
	return out
}

func DialogflowCXPlaybookSpec_FromProto(mapCtx *direct.MapContext, in *pb.Playbook) *krm.DialogflowCXPlaybookSpec {
	if in == nil {
		return nil
	}
	out := &krm.DialogflowCXPlaybookSpec{}
	// MISSING: Name
	out.DisplayName = direct.LazyPtr(in.GetDisplayName())
	out.Goal = direct.LazyPtr(in.GetGoal())
	out.InputParameterDefinitions = direct.Slice_FromProto(mapCtx, in.InputParameterDefinitions, ParameterDefinition_FromProto)
	out.OutputParameterDefinitions = direct.Slice_FromProto(mapCtx, in.OutputParameterDefinitions, ParameterDefinition_FromProto)
	out.Instruction = Playbook_Instruction_FromProto(mapCtx, in.GetInstruction())
	out.ReferencedTools = in.ReferencedTools
	out.CodeBlock = CodeBlock_FromProto(mapCtx, in.GetCodeBlock())
	out.LlmModelSettings = LlmModelSettings_FromProto(mapCtx, in.GetLlmModelSettings())
	out.Handlers = direct.Slice_FromProto(mapCtx, in.Handlers, Handler_FromProto)
	out.PlaybookType = direct.Enum_FromProto(mapCtx, in.GetPlaybookType())
	return out
}

func DialogflowCXPlaybookSpec_ToProto(mapCtx *direct.MapContext, in *krm.DialogflowCXPlaybookSpec) *pb.Playbook {
	if in == nil {
		return nil
	}
	out := &pb.Playbook{}
	// MISSING: Name
	out.DisplayName = direct.ValueOf(in.DisplayName)
	out.Goal = direct.ValueOf(in.Goal)
	out.InputParameterDefinitions = direct.Slice_ToProto(mapCtx, in.InputParameterDefinitions, ParameterDefinition_ToProto)
	out.OutputParameterDefinitions = direct.Slice_ToProto(mapCtx, in.OutputParameterDefinitions, ParameterDefinition_ToProto)
	out.Instruction = Playbook_Instruction_ToProto(mapCtx, in.Instruction)
	out.ReferencedTools = in.ReferencedTools
	out.CodeBlock = CodeBlock_ToProto(mapCtx, in.CodeBlock)
	out.LlmModelSettings = LlmModelSettings_ToProto(mapCtx, in.LlmModelSettings)
	out.Handlers = direct.Slice_ToProto(mapCtx, in.Handlers, Handler_ToProto)
	out.PlaybookType = direct.Enum_ToProto[pb.Playbook_PlaybookType](mapCtx, in.PlaybookType)
	return out
}

func FulfillmentObservedState_FromProto(mapCtx *direct.MapContext, in *pb.Fulfillment) *krm.FulfillmentObservedState {
	if in == nil {
		return nil
	}
	out := &krm.FulfillmentObservedState{}
	out.Messages = direct.Slice_FromProto(mapCtx, in.GetMessages(), ResponseMessageObservedState_FromProto)
	out.ConditionalCases = direct.Slice_FromProto(mapCtx, in.GetConditionalCases(), Fulfillment_ConditionalCasesObservedState_FromProto)
	return out
}

func FulfillmentObservedState_ToProto(mapCtx *direct.MapContext, in *krm.FulfillmentObservedState) *pb.Fulfillment {
	if in == nil {
		return nil
	}
	out := &pb.Fulfillment{}
	out.Messages = direct.Slice_ToProto(mapCtx, in.Messages, ResponseMessageObservedState_ToProto)
	out.ConditionalCases = direct.Slice_ToProto(mapCtx, in.ConditionalCases, Fulfillment_ConditionalCasesObservedState_ToProto)
	return out
}

func Fulfillment_ConditionalCasesObservedState_FromProto(mapCtx *direct.MapContext, in *pb.Fulfillment_ConditionalCases) *krm.Fulfillment_ConditionalCasesObservedState {
	if in == nil {
		return nil
	}
	out := &krm.Fulfillment_ConditionalCasesObservedState{}
	out.Cases = direct.Slice_FromProto(mapCtx, in.GetCases(), Fulfillment_ConditionalCases_CaseObservedState_FromProto)
	return out
}

func Fulfillment_ConditionalCasesObservedState_ToProto(mapCtx *direct.MapContext, in *krm.Fulfillment_ConditionalCasesObservedState) *pb.Fulfillment_ConditionalCases {
	if in == nil {
		return nil
	}
	out := &pb.Fulfillment_ConditionalCases{}
	out.Cases = direct.Slice_ToProto(mapCtx, in.Cases, Fulfillment_ConditionalCases_CaseObservedState_ToProto)
	return out
}

func HandlerObservedState_FromProto(mapCtx *direct.MapContext, in *pb.Handler) *krm.HandlerObservedState {
	if in == nil {
		return nil
	}
	out := &krm.HandlerObservedState{}
	out.EventHandler = Handler_EventHandlerObservedState_FromProto(mapCtx, in.GetEventHandler())
	out.LifecycleHandler = Handler_LifecycleHandlerObservedState_FromProto(mapCtx, in.GetLifecycleHandler())
	return out
}

func HandlerObservedState_ToProto(mapCtx *direct.MapContext, in *krm.HandlerObservedState) *pb.Handler {
	if in == nil {
		return nil
	}
	out := &pb.Handler{}
	if oneof := Handler_EventHandlerObservedState_ToProto(mapCtx, in.EventHandler); oneof != nil {
		out.Handler = &pb.Handler_EventHandler_{EventHandler: oneof}
	}
	if oneof := Handler_LifecycleHandlerObservedState_ToProto(mapCtx, in.LifecycleHandler); oneof != nil {
		out.Handler = &pb.Handler_LifecycleHandler_{LifecycleHandler: oneof}
	}
	return out
}

func Handler_EventHandlerObservedState_FromProto(mapCtx *direct.MapContext, in *pb.Handler_EventHandler) *krm.Handler_EventHandlerObservedState {
	if in == nil {
		return nil
	}
	out := &krm.Handler_EventHandlerObservedState{}
	// MISSING: Event
	// MISSING: Condition
	out.Fulfillment = FulfillmentObservedState_FromProto(mapCtx, in.GetFulfillment())
	return out
}

func Handler_EventHandlerObservedState_ToProto(mapCtx *direct.MapContext, in *krm.Handler_EventHandlerObservedState) *pb.Handler_EventHandler {
	if in == nil {
		return nil
	}
	out := &pb.Handler_EventHandler{}
	// MISSING: Event
	// MISSING: Condition
	out.Fulfillment = FulfillmentObservedState_ToProto(mapCtx, in.Fulfillment)
	return out
}

func Handler_EventHandler_FromProto(mapCtx *direct.MapContext, in *pb.Handler_EventHandler) *krm.Handler_EventHandler {
	if in == nil {
		return nil
	}
	out := &krm.Handler_EventHandler{}
	out.Event = direct.LazyPtr(in.GetEvent())
	out.Condition = direct.LazyPtr(in.GetCondition())
	out.Fulfillment = Fulfillment_FromProto(mapCtx, in.GetFulfillment())
	return out
}

func Handler_EventHandler_ToProto(mapCtx *direct.MapContext, in *krm.Handler_EventHandler) *pb.Handler_EventHandler {
	if in == nil {
		return nil
	}
	out := &pb.Handler_EventHandler{}
	out.Event = direct.ValueOf(in.Event)
	out.Condition = direct.ValueOf(in.Condition)
	out.Fulfillment = Fulfillment_ToProto(mapCtx, in.Fulfillment)
	return out
}

func Handler_FromProto(mapCtx *direct.MapContext, in *pb.Handler) *krm.Handler {
	if in == nil {
		return nil
	}
	out := &krm.Handler{}
	out.EventHandler = Handler_EventHandler_FromProto(mapCtx, in.GetEventHandler())
	out.LifecycleHandler = Handler_LifecycleHandler_FromProto(mapCtx, in.GetLifecycleHandler())
	return out
}

func Handler_LifecycleHandlerObservedState_FromProto(mapCtx *direct.MapContext, in *pb.Handler_LifecycleHandler) *krm.Handler_LifecycleHandlerObservedState {
	if in == nil {
		return nil
	}
	out := &krm.Handler_LifecycleHandlerObservedState{}
	// MISSING: LifecycleStage
	// MISSING: Condition
	out.Fulfillment = FulfillmentObservedState_FromProto(mapCtx, in.GetFulfillment())
	return out
}

func Handler_LifecycleHandlerObservedState_ToProto(mapCtx *direct.MapContext, in *krm.Handler_LifecycleHandlerObservedState) *pb.Handler_LifecycleHandler {
	if in == nil {
		return nil
	}
	out := &pb.Handler_LifecycleHandler{}
	// MISSING: LifecycleStage
	// MISSING: Condition
	out.Fulfillment = FulfillmentObservedState_ToProto(mapCtx, in.Fulfillment)
	return out
}

func Handler_LifecycleHandler_FromProto(mapCtx *direct.MapContext, in *pb.Handler_LifecycleHandler) *krm.Handler_LifecycleHandler {
	if in == nil {
		return nil
	}
	out := &krm.Handler_LifecycleHandler{}
	out.LifecycleStage = direct.LazyPtr(in.GetLifecycleStage())
	out.Condition = direct.LazyPtr(in.GetCondition())
	out.Fulfillment = Fulfillment_FromProto(mapCtx, in.GetFulfillment())
	return out
}

func Handler_LifecycleHandler_ToProto(mapCtx *direct.MapContext, in *krm.Handler_LifecycleHandler) *pb.Handler_LifecycleHandler {
	if in == nil {
		return nil
	}
	out := &pb.Handler_LifecycleHandler{}
	out.LifecycleStage = direct.ValueOf(in.LifecycleStage)
	out.Condition = direct.ValueOf(in.Condition)
	out.Fulfillment = Fulfillment_ToProto(mapCtx, in.Fulfillment)
	return out
}

func Handler_ToProto(mapCtx *direct.MapContext, in *krm.Handler) *pb.Handler {
	if in == nil {
		return nil
	}
	out := &pb.Handler{}
	if oneof := Handler_EventHandler_ToProto(mapCtx, in.EventHandler); oneof != nil {
		out.Handler = &pb.Handler_EventHandler_{EventHandler: oneof}
	}
	if oneof := Handler_LifecycleHandler_ToProto(mapCtx, in.LifecycleHandler); oneof != nil {
		out.Handler = &pb.Handler_LifecycleHandler_{LifecycleHandler: oneof}
	}
	return out
}

func InlineSchema_FromProto(mapCtx *direct.MapContext, in *pb.InlineSchema) *krm.InlineSchema {
	if in == nil {
		return nil
	}
	out := &krm.InlineSchema{}
	out.Type = direct.Enum_FromProto(mapCtx, in.GetType())
	out.Items = TypeSchema_FromProto(mapCtx, in.GetItems())
	return out
}

func InlineSchema_ToProto(mapCtx *direct.MapContext, in *krm.InlineSchema) *pb.InlineSchema {
	if in == nil {
		return nil
	}
	out := &pb.InlineSchema{}
	out.Type = direct.Enum_ToProto[pb.DataType](mapCtx, in.Type)
	out.Items = TypeSchema_ToProto(mapCtx, in.Items)
	return out
}

func LlmModelSettings_FromProto(mapCtx *direct.MapContext, in *pb.LlmModelSettings) *krm.LlmModelSettings {
	if in == nil {
		return nil
	}
	out := &krm.LlmModelSettings{}
	out.Model = direct.LazyPtr(in.GetModel())
	out.PromptText = direct.LazyPtr(in.GetPromptText())
	return out
}

func LlmModelSettings_ToProto(mapCtx *direct.MapContext, in *krm.LlmModelSettings) *pb.LlmModelSettings {
	if in == nil {
		return nil
	}
	out := &pb.LlmModelSettings{}
	out.Model = direct.ValueOf(in.Model)
	out.PromptText = direct.ValueOf(in.PromptText)
	return out
}

func ParameterDefinition_FromProto(mapCtx *direct.MapContext, in *pb.ParameterDefinition) *krm.ParameterDefinition {
	if in == nil {
		return nil
	}
	out := &krm.ParameterDefinition{}
	out.Name = direct.LazyPtr(in.GetName())
	out.Type = direct.Enum_FromProto(mapCtx, in.GetType())
	out.TypeSchema = TypeSchema_FromProto(mapCtx, in.GetTypeSchema())
	out.Description = direct.LazyPtr(in.GetDescription())
	return out
}

func ParameterDefinition_ToProto(mapCtx *direct.MapContext, in *krm.ParameterDefinition) *pb.ParameterDefinition {
	if in == nil {
		return nil
	}
	out := &pb.ParameterDefinition{}
	out.Name = direct.ValueOf(in.Name)
	out.Type = direct.Enum_ToProto[pb.ParameterDefinition_ParameterType](mapCtx, in.Type)
	out.TypeSchema = TypeSchema_ToProto(mapCtx, in.TypeSchema)
	out.Description = direct.ValueOf(in.Description)
	return out
}

func Playbook_Instruction_FromProto(mapCtx *direct.MapContext, in *pb.Playbook_Instruction) *krm.Playbook_Instruction {
	if in == nil {
		return nil
	}
	out := &krm.Playbook_Instruction{}
	out.Guidelines = direct.LazyPtr(in.GetGuidelines())
	if len(in.Steps) > 0 {
		out.Steps = direct.Slice_FromProto(mapCtx, in.Steps, Playbook_Step_FromProto)
	}
	return out
}

func Playbook_Instruction_ToProto(mapCtx *direct.MapContext, in *krm.Playbook_Instruction) *pb.Playbook_Instruction {
	if in == nil {
		return nil
	}
	out := &pb.Playbook_Instruction{}
	out.Guidelines = direct.ValueOf(in.Guidelines)
	out.Steps = direct.Slice_ToProto(mapCtx, in.Steps, Playbook_Step_ToProto)
	return out
}

func Playbook_Step_FromProto(mapCtx *direct.MapContext, in *pb.Playbook_Step) *krm.Playbook_Step {
	if in == nil {
		return nil
	}
	out := &krm.Playbook_Step{}
	out.Text = direct.LazyPtr(in.GetText())
	if len(in.Steps) > 0 {
		out.Steps = direct.Slice_FromProto(mapCtx, in.Steps, Playbook_Step_FromProto)
	}
	return out
}

func Playbook_Step_Text_ToProto(mapCtx *direct.MapContext, in *string) *pb.Playbook_Step_Text {
	if in == nil {
		return nil
	}
	return &pb.Playbook_Step_Text{Text: *in}
}

func Playbook_Step_ToProto(mapCtx *direct.MapContext, in *krm.Playbook_Step) *pb.Playbook_Step {
	if in == nil {
		return nil
	}
	out := &pb.Playbook_Step{}
	if oneof := Playbook_Step_Text_ToProto(mapCtx, in.Text); oneof != nil {
		out.Instruction = oneof
	}
	out.Steps = direct.Slice_ToProto(mapCtx, in.Steps, Playbook_Step_ToProto)
	return out
}

func TypeSchema_FromProto(mapCtx *direct.MapContext, in *pb.TypeSchema) *krm.TypeSchema {
	if in == nil {
		return nil
	}
	out := &krm.TypeSchema{}
	out.InlineSchema = InlineSchema_FromProto(mapCtx, in.GetInlineSchema())
	out.SchemaReference = TypeSchema_SchemaReference_FromProto(mapCtx, in.GetSchemaReference())
	return out
}

func TypeSchema_SchemaReference_FromProto(mapCtx *direct.MapContext, in *pb.TypeSchema_SchemaReference) *krm.TypeSchema_SchemaReference {
	if in == nil {
		return nil
	}
	out := &krm.TypeSchema_SchemaReference{}
	out.Tool = direct.LazyPtr(in.GetTool())
	out.Schema = direct.LazyPtr(in.GetSchema())
	return out
}

func TypeSchema_SchemaReference_ToProto(mapCtx *direct.MapContext, in *krm.TypeSchema_SchemaReference) *pb.TypeSchema_SchemaReference {
	if in == nil {
		return nil
	}
	out := &pb.TypeSchema_SchemaReference{}
	out.Tool = direct.ValueOf(in.Tool)
	out.Schema = direct.ValueOf(in.Schema)
	return out
}

func TypeSchema_ToProto(mapCtx *direct.MapContext, in *krm.TypeSchema) *pb.TypeSchema {
	if in == nil {
		return nil
	}
	out := &pb.TypeSchema{}
	if oneof := InlineSchema_ToProto(mapCtx, in.InlineSchema); oneof != nil {
		out.Schema = &pb.TypeSchema_InlineSchema{InlineSchema: oneof}
	}
	if oneof := TypeSchema_SchemaReference_ToProto(mapCtx, in.SchemaReference); oneof != nil {
		out.Schema = &pb.TypeSchema_SchemaReference_{SchemaReference: oneof}
	}
	return out
}

func TransitionRouteObservedState_FromProto(mapCtx *direct.MapContext, in *pb.TransitionRoute) *krm.TransitionRouteObservedState {
	if in == nil {
		return nil
	}
	out := &krm.TransitionRouteObservedState{}
	out.Name = direct.LazyPtr(in.GetName())
	out.TriggerFulfillment = FulfillmentObservedState_FromProto(mapCtx, in.GetTriggerFulfillment())
	return out
}

func TransitionRouteObservedState_ToProto(mapCtx *direct.MapContext, in *krm.TransitionRouteObservedState) *pb.TransitionRoute {
	if in == nil {
		return nil
	}
	out := &pb.TransitionRoute{}
	out.Name = direct.ValueOf(in.Name)
	out.TriggerFulfillment = FulfillmentObservedState_ToProto(mapCtx, in.TriggerFulfillment)
	return out
}

func Webhook_FromProto(mapCtx *direct.MapContext, in *pb.Webhook) *krm.Webhook {
	if in == nil {
		return nil
	}
	out := &krm.Webhook{}
	out.Name = direct.LazyPtr(in.GetName())
	out.DisplayName = direct.LazyPtr(in.GetDisplayName())
	out.GenericWebService = Webhook_GenericWebService_FromProto(mapCtx, in.GetGenericWebService())
	out.ServiceDirectory = Webhook_ServiceDirectoryConfig_FromProto(mapCtx, in.GetServiceDirectory())
	out.Timeout = direct.StringDuration_FromProto(mapCtx, in.GetTimeout())
	out.Disabled = direct.LazyPtr(in.GetDisabled())
	return out
}

func Webhook_ToProto(mapCtx *direct.MapContext, in *krm.Webhook) *pb.Webhook {
	if in == nil {
		return nil
	}
	out := &pb.Webhook{}
	out.Name = direct.ValueOf(in.Name)
	out.DisplayName = direct.ValueOf(in.DisplayName)
	if oneof := Webhook_GenericWebService_ToProto(mapCtx, in.GenericWebService); oneof != nil {
		out.Webhook = &pb.Webhook_GenericWebService_{GenericWebService: oneof}
	}
	if oneof := Webhook_ServiceDirectoryConfig_ToProto(mapCtx, in.ServiceDirectory); oneof != nil {
		out.Webhook = &pb.Webhook_ServiceDirectory{ServiceDirectory: oneof}
	}
	out.Timeout = direct.StringDuration_ToProto(mapCtx, in.Timeout)
	out.Disabled = direct.ValueOf(in.Disabled)
	return out
}

func Webhook_GenericWebService_FromProto(mapCtx *direct.MapContext, in *pb.Webhook_GenericWebService) *krm.Webhook_GenericWebService {
	if in == nil {
		return nil
	}
	out := &krm.Webhook_GenericWebService{}
	out.URI = direct.LazyPtr(in.GetUri())
	out.Username = direct.LazyPtr(in.GetUsername())
	out.Password = direct.LazyPtr(in.GetPassword())
	out.RequestHeaders = in.RequestHeaders
	out.AllowedCACerts = in.AllowedCaCerts
	out.OauthConfig = Webhook_GenericWebService_OAuthConfig_FromProto(mapCtx, in.GetOauthConfig())
	out.ServiceAgentAuth = direct.Enum_FromProto(mapCtx, in.GetServiceAgentAuth())
	out.WebhookType = direct.Enum_FromProto(mapCtx, in.GetWebhookType())
	out.HTTPMethod = direct.Enum_FromProto(mapCtx, in.GetHttpMethod())
	out.RequestBody = direct.LazyPtr(in.GetRequestBody())
	out.ParameterMapping = in.ParameterMapping
	return out
}

func Webhook_GenericWebService_ToProto(mapCtx *direct.MapContext, in *krm.Webhook_GenericWebService) *pb.Webhook_GenericWebService {
	if in == nil {
		return nil
	}
	out := &pb.Webhook_GenericWebService{}
	out.Uri = direct.ValueOf(in.URI)
	out.Username = direct.ValueOf(in.Username)
	out.Password = direct.ValueOf(in.Password)
	out.RequestHeaders = in.RequestHeaders
	out.AllowedCaCerts = in.AllowedCACerts
	out.OauthConfig = Webhook_GenericWebService_OAuthConfig_ToProto(mapCtx, in.OauthConfig)
	out.ServiceAgentAuth = direct.Enum_ToProto[pb.Webhook_GenericWebService_ServiceAgentAuth](mapCtx, in.ServiceAgentAuth)
	out.WebhookType = direct.Enum_ToProto[pb.Webhook_GenericWebService_WebhookType](mapCtx, in.WebhookType)
	out.HttpMethod = direct.Enum_ToProto[pb.Webhook_GenericWebService_HttpMethod](mapCtx, in.HTTPMethod)
	out.RequestBody = direct.ValueOf(in.RequestBody)
	out.ParameterMapping = in.ParameterMapping
	return out
}

func Webhook_GenericWebService_OAuthConfig_FromProto(mapCtx *direct.MapContext, in *pb.Webhook_GenericWebService_OAuthConfig) *krm.Webhook_GenericWebService_OAuthConfig {
	if in == nil {
		return nil
	}
	out := &krm.Webhook_GenericWebService_OAuthConfig{}
	out.ClientID = direct.LazyPtr(in.GetClientId())
	out.ClientSecret = direct.LazyPtr(in.GetClientSecret())
	out.TokenEndpoint = direct.LazyPtr(in.GetTokenEndpoint())
	out.Scopes = in.Scopes
	return out
}

func Webhook_GenericWebService_OAuthConfig_ToProto(mapCtx *direct.MapContext, in *krm.Webhook_GenericWebService_OAuthConfig) *pb.Webhook_GenericWebService_OAuthConfig {
	if in == nil {
		return nil
	}
	out := &pb.Webhook_GenericWebService_OAuthConfig{}
	out.ClientId = direct.ValueOf(in.ClientID)
	out.ClientSecret = direct.ValueOf(in.ClientSecret)
	out.TokenEndpoint = direct.ValueOf(in.TokenEndpoint)
	out.Scopes = in.Scopes
	return out
}

func Webhook_ServiceDirectoryConfig_FromProto(mapCtx *direct.MapContext, in *pb.Webhook_ServiceDirectoryConfig) *krm.Webhook_ServiceDirectoryConfig {
	if in == nil {
		return nil
	}
	out := &krm.Webhook_ServiceDirectoryConfig{}
	out.Service = direct.LazyPtr(in.GetService())
	out.GenericWebService = Webhook_GenericWebService_FromProto(mapCtx, in.GetGenericWebService())
	return out
}

func Webhook_ServiceDirectoryConfig_ToProto(mapCtx *direct.MapContext, in *krm.Webhook_ServiceDirectoryConfig) *pb.Webhook_ServiceDirectoryConfig {
	if in == nil {
		return nil
	}
	out := &pb.Webhook_ServiceDirectoryConfig{}
	out.Service = direct.ValueOf(in.Service)
	out.GenericWebService = Webhook_GenericWebService_ToProto(mapCtx, in.GenericWebService)
	return out
}

func ResponseMessageObservedState_FromProto(mapCtx *direct.MapContext, in *pb.ResponseMessage) *krm.ResponseMessageObservedState {
	if in == nil {
		return nil
	}
	out := &krm.ResponseMessageObservedState{}
	out.Text = ResponseMessage_TextObservedState_FromProto(mapCtx, in.GetText())
	out.OutputAudioText = ResponseMessage_OutputAudioTextObservedState_FromProto(mapCtx, in.GetOutputAudioText())
	out.EndInteraction = ResponseMessage_EndInteraction_FromProto(mapCtx, in.GetEndInteraction())
	out.PlayAudio = ResponseMessage_PlayAudioObservedState_FromProto(mapCtx, in.GetPlayAudio())
	out.MixedAudio = ResponseMessage_MixedAudioObservedState_FromProto(mapCtx, in.GetMixedAudio())
	return out
}

func ResponseMessageObservedState_ToProto(mapCtx *direct.MapContext, in *krm.ResponseMessageObservedState) *pb.ResponseMessage {
	if in == nil {
		return nil
	}
	out := &pb.ResponseMessage{}
	if oneof := ResponseMessage_TextObservedState_ToProto(mapCtx, in.Text); oneof != nil {
		out.Message = &pb.ResponseMessage_Text_{Text: oneof}
	}
	if oneof := ResponseMessage_OutputAudioTextObservedState_ToProto(mapCtx, in.OutputAudioText); oneof != nil {
		out.Message = &pb.ResponseMessage_OutputAudioText_{OutputAudioText: oneof}
	}
	if oneof := ResponseMessage_EndInteraction_ToProto(mapCtx, in.EndInteraction); oneof != nil {
		out.Message = &pb.ResponseMessage_EndInteraction_{EndInteraction: oneof}
	}
	if oneof := ResponseMessage_PlayAudioObservedState_ToProto(mapCtx, in.PlayAudio); oneof != nil {
		out.Message = &pb.ResponseMessage_PlayAudio_{PlayAudio: oneof}
	}
	if oneof := ResponseMessage_MixedAudioObservedState_ToProto(mapCtx, in.MixedAudio); oneof != nil {
		out.Message = &pb.ResponseMessage_MixedAudio_{MixedAudio: oneof}
	}
	return out
}

func ResponseMessage_TextObservedState_FromProto(mapCtx *direct.MapContext, in *pb.ResponseMessage_Text) *krm.ResponseMessage_TextObservedState {
	if in == nil {
		return nil
	}
	out := &krm.ResponseMessage_TextObservedState{}
	out.AllowPlaybackInterruption = direct.LazyPtr(in.GetAllowPlaybackInterruption())
	return out
}

func ResponseMessage_TextObservedState_ToProto(mapCtx *direct.MapContext, in *krm.ResponseMessage_TextObservedState) *pb.ResponseMessage_Text {
	if in == nil {
		return nil
	}
	out := &pb.ResponseMessage_Text{}
	out.AllowPlaybackInterruption = direct.ValueOf(in.AllowPlaybackInterruption)
	return out
}

func ResponseMessage_OutputAudioTextObservedState_FromProto(mapCtx *direct.MapContext, in *pb.ResponseMessage_OutputAudioText) *krm.ResponseMessage_OutputAudioTextObservedState {
	if in == nil {
		return nil
	}
	out := &krm.ResponseMessage_OutputAudioTextObservedState{}
	out.AllowPlaybackInterruption = direct.LazyPtr(in.GetAllowPlaybackInterruption())
	return out
}

func ResponseMessage_OutputAudioTextObservedState_ToProto(mapCtx *direct.MapContext, in *krm.ResponseMessage_OutputAudioTextObservedState) *pb.ResponseMessage_OutputAudioText {
	if in == nil {
		return nil
	}
	out := &pb.ResponseMessage_OutputAudioText{}
	out.AllowPlaybackInterruption = direct.ValueOf(in.AllowPlaybackInterruption)
	return out
}

func ResponseMessage_EndInteraction_FromProto(mapCtx *direct.MapContext, in *pb.ResponseMessage_EndInteraction) *krm.ResponseMessage_EndInteraction {
	if in == nil {
		return nil
	}
	out := &krm.ResponseMessage_EndInteraction{}
	return out
}

func ResponseMessage_EndInteraction_ToProto(mapCtx *direct.MapContext, in *krm.ResponseMessage_EndInteraction) *pb.ResponseMessage_EndInteraction {
	if in == nil {
		return nil
	}
	return &pb.ResponseMessage_EndInteraction{}
}

func ResponseMessage_PlayAudioObservedState_FromProto(mapCtx *direct.MapContext, in *pb.ResponseMessage_PlayAudio) *krm.ResponseMessage_PlayAudioObservedState {
	if in == nil {
		return nil
	}
	out := &krm.ResponseMessage_PlayAudioObservedState{}
	out.AllowPlaybackInterruption = direct.LazyPtr(in.GetAllowPlaybackInterruption())
	return out
}

func ResponseMessage_PlayAudioObservedState_ToProto(mapCtx *direct.MapContext, in *krm.ResponseMessage_PlayAudioObservedState) *pb.ResponseMessage_PlayAudio {
	if in == nil {
		return nil
	}
	out := &pb.ResponseMessage_PlayAudio{}
	out.AllowPlaybackInterruption = direct.ValueOf(in.AllowPlaybackInterruption)
	return out
}

func ResponseMessage_MixedAudioObservedState_FromProto(mapCtx *direct.MapContext, in *pb.ResponseMessage_MixedAudio) *krm.ResponseMessage_MixedAudioObservedState {
	if in == nil {
		return nil
	}
	out := &krm.ResponseMessage_MixedAudioObservedState{}
	out.Segments = direct.Slice_FromProto(mapCtx, in.Segments, ResponseMessage_MixedAudio_SegmentObservedState_FromProto)
	return out
}

func ResponseMessage_MixedAudioObservedState_ToProto(mapCtx *direct.MapContext, in *krm.ResponseMessage_MixedAudioObservedState) *pb.ResponseMessage_MixedAudio {
	if in == nil {
		return nil
	}
	out := &pb.ResponseMessage_MixedAudio{}
	out.Segments = direct.Slice_ToProto(mapCtx, in.Segments, ResponseMessage_MixedAudio_SegmentObservedState_ToProto)
	return out
}

func ResponseMessage_MixedAudio_SegmentObservedState_Audio_ToProto(mapCtx *direct.MapContext, in []byte) *pb.ResponseMessage_MixedAudio_Segment_Audio {
	if in == nil {
		return nil
	}
	return &pb.ResponseMessage_MixedAudio_Segment_Audio{Audio: in}
}

func ResponseMessage_MixedAudio_SegmentObservedState_Uri_ToProto(mapCtx *direct.MapContext, in *string) *pb.ResponseMessage_MixedAudio_Segment_Uri {
	if in == nil {
		return nil
	}
	return &pb.ResponseMessage_MixedAudio_Segment_Uri{Uri: *in}
}
