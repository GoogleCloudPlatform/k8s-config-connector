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

package mockdialogflow

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	cxpb "cloud.google.com/go/dialogflow/cx/apiv3/cxpb"
	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
	"github.com/grpc-ecosystem/grpc-gateway/v2/utilities"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/fieldmaskpb"
)

type generativeSettingsName struct {
	Project  string
	Location string
	Agent    string
}

func (s *MockService) parseGenerativeSettingsName(name string) (*generativeSettingsName, error) {
	tokens := strings.Split(name, "/")
	if len(tokens) == 7 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "agents" && tokens[6] == "generativeSettings" {
		return &generativeSettingsName{
			Project:  tokens[1],
			Location: tokens[3],
			Agent:    tokens[5],
		}, nil
	}
	return nil, status.Errorf(codes.InvalidArgument, "invalid generative settings name: %q", name)
}

func defaultPromptTemplates() []*cxpb.GenerativeSettings_FallbackSettings_PromptTemplate {
	return []*cxpb.GenerativeSettings_FallbackSettings_PromptTemplate{
		{
			DisplayName: "Default",
			Frozen:      true,
		},
		{
			DisplayName: "Example",
			Frozen:      true,
			PromptText:  "You are a friendly AI assistant that helps humans with $flow-description.\n\nIn particular, you can $route-descriptions.\n\nThe conversation between the human and you so far was:\n${conversation USER:\"Human:\" AGENT:\"AI\"}\n\nThen, the human asked:\n$last-user-utterance\n\nYou say:\n\n",
		},
	}
}

func defaultRaiCategoryFilters() []*cxpb.SafetySettings_RaiSettings_CategoryFilter {
	return []*cxpb.SafetySettings_RaiSettings_CategoryFilter{
		{
			Category:    cxpb.SafetySettings_RaiSettings_DANGEROUS_CONTENT,
			FilterLevel: cxpb.SafetySettings_RaiSettings_SafetyFilterLevel(2),
		},
		{
			Category:    cxpb.SafetySettings_RaiSettings_SEXUALLY_EXPLICIT_CONTENT,
			FilterLevel: cxpb.SafetySettings_RaiSettings_SafetyFilterLevel(3),
		},
		{
			Category:    cxpb.SafetySettings_RaiSettings_HARASSMENT,
			FilterLevel: cxpb.SafetySettings_RaiSettings_SafetyFilterLevel(3),
		},
		{
			Category:    cxpb.SafetySettings_RaiSettings_HATE_SPEECH,
			FilterLevel: cxpb.SafetySettings_RaiSettings_SafetyFilterLevel(3),
		},
	}
}

func buildDefaultGenerativeSettings(name string, languageCode string) *cxpb.GenerativeSettings {
	if languageCode == "" {
		languageCode = "en"
	}
	raiFilters := defaultRaiCategoryFilters()
	return &cxpb.GenerativeSettings{
		Name:         name,
		LanguageCode: languageCode,
		FallbackSettings: &cxpb.GenerativeSettings_FallbackSettings{
			PromptTemplates: defaultPromptTemplates(),
		},
		GenerativeSafetySettings: &cxpb.SafetySettings{
			DefaultRaiSettings: &cxpb.SafetySettings_RaiSettings{
				CategoryFilters: raiFilters,
			},
			PromptSecuritySettings: &cxpb.SafetySettings_PromptSecuritySettings{},
			RaiSettings: &cxpb.SafetySettings_RaiSettings{
				CategoryFilters: raiFilters,
			},
		},
		KnowledgeConnectorSettings: &cxpb.GenerativeSettings_KnowledgeConnectorSettings{},
		LlmModelSettings: &cxpb.LlmModelSettings{
			Model: "gemini-3.5-flash-lite",
		},
	}
}

func (s *cxAgentsServer) GetGenerativeSettings(ctx context.Context, req *cxpb.GetGenerativeSettingsRequest) (*cxpb.GenerativeSettings, error) {
	name, err := s.parseGenerativeSettingsName(req.GetName())
	if err != nil {
		return nil, err
	}

	agentFQN := fmt.Sprintf("projects/%s/locations/%s/agents/%s", name.Project, name.Location, name.Agent)
	agentObj := &cxpb.Agent{}
	if err := s.storage.Get(ctx, agentFQN, agentObj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Agent not found: %s", agentFQN)
		}
		return nil, err
	}

	fqn := req.GetName()
	storedObj := &cxpb.GenerativeSettings{}
	if err := s.storage.Get(ctx, fqn, storedObj); err != nil {
		if status.Code(err) == codes.NotFound {
			defaultObj := buildDefaultGenerativeSettings(fqn, req.GetLanguageCode())
			if err := s.storage.Create(ctx, fqn, defaultObj); err != nil {
				return nil, err
			}
			return proto.Clone(defaultObj).(*cxpb.GenerativeSettings), nil
		}
		return nil, err
	}

	// Check if this was initialized with default settings and never updated
	if storedObj.LlmModelSettings != nil && storedObj.LlmModelSettings.Model != "" {
		return proto.Clone(storedObj).(*cxpb.GenerativeSettings), nil
	}

	// Build the GET response for updated settings
	resp := &cxpb.GenerativeSettings{
		Name:                       fqn,
		LanguageCode:               storedObj.LanguageCode,
		KnowledgeConnectorSettings: &cxpb.GenerativeSettings_KnowledgeConnectorSettings{},
		LlmModelSettings:           &cxpb.LlmModelSettings{},
	}
	if resp.LanguageCode == "" {
		resp.LanguageCode = req.GetLanguageCode()
		if resp.LanguageCode == "" {
			resp.LanguageCode = "en"
		}
	}

	// FallbackSettings: include user templates plus the default frozen templates
	resp.FallbackSettings = &cxpb.GenerativeSettings_FallbackSettings{}
	if storedObj.FallbackSettings != nil {
		resp.FallbackSettings.SelectedPrompt = storedObj.FallbackSettings.SelectedPrompt
		for _, pt := range storedObj.FallbackSettings.PromptTemplates {
			if !pt.GetFrozen() {
				resp.FallbackSettings.PromptTemplates = append(resp.FallbackSettings.PromptTemplates, proto.Clone(pt).(*cxpb.GenerativeSettings_FallbackSettings_PromptTemplate))
			}
		}
	}
	resp.FallbackSettings.PromptTemplates = append(resp.FallbackSettings.PromptTemplates, defaultPromptTemplates()...)

	// GenerativeSafetySettings: include user banned phrases plus default RAI settings
	raiFilters := defaultRaiCategoryFilters()
	resp.GenerativeSafetySettings = &cxpb.SafetySettings{
		DefaultRaiSettings: &cxpb.SafetySettings_RaiSettings{
			CategoryFilters: raiFilters,
		},
		PromptSecuritySettings: &cxpb.SafetySettings_PromptSecuritySettings{},
		RaiSettings: &cxpb.SafetySettings_RaiSettings{
			CategoryFilters: raiFilters,
		},
	}
	if storedObj.GenerativeSafetySettings != nil && len(storedObj.GenerativeSafetySettings.BannedPhrases) > 0 {
		for _, bp := range storedObj.GenerativeSafetySettings.BannedPhrases {
			resp.GenerativeSafetySettings.BannedPhrases = append(resp.GenerativeSafetySettings.BannedPhrases, proto.Clone(bp).(*cxpb.SafetySettings_Phrase))
		}
	}

	if storedObj.KnowledgeConnectorSettings != nil {
		resp.KnowledgeConnectorSettings = proto.Clone(storedObj.KnowledgeConnectorSettings).(*cxpb.GenerativeSettings_KnowledgeConnectorSettings)
	}

	return resp, nil
}

func (s *cxAgentsServer) UpdateGenerativeSettings(ctx context.Context, req *cxpb.UpdateGenerativeSettingsRequest) (*cxpb.GenerativeSettings, error) {
	reqSettings := req.GetGenerativeSettings()
	if reqSettings == nil {
		return nil, status.Errorf(codes.InvalidArgument, "generative settings are required")
	}

	name, err := s.parseGenerativeSettingsName(reqSettings.GetName())
	if err != nil {
		return nil, err
	}

	agentFQN := fmt.Sprintf("projects/%s/locations/%s/agents/%s", name.Project, name.Location, name.Agent)
	agentObj := &cxpb.Agent{}
	if err := s.storage.Get(ctx, agentFQN, agentObj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Agent not found: %s", agentFQN)
		}
		return nil, err
	}

	fqn := reqSettings.GetName()
	storedObj := &cxpb.GenerativeSettings{}
	if err := s.storage.Get(ctx, fqn, storedObj); err != nil {
		if status.Code(err) == codes.NotFound {
			storedObj = &cxpb.GenerativeSettings{Name: fqn}
		} else {
			return nil, err
		}
	}

	// Update fields based on update_mask
	paths := req.GetUpdateMask().GetPaths()
	if len(paths) == 0 {
		storedObj = proto.Clone(reqSettings).(*cxpb.GenerativeSettings)
	} else {
		for _, path := range paths {
			switch path {
			case "fallback_settings", "fallbackSettings":
				if reqSettings.FallbackSettings != nil {
					storedObj.FallbackSettings = proto.Clone(reqSettings.FallbackSettings).(*cxpb.GenerativeSettings_FallbackSettings)
				} else {
					storedObj.FallbackSettings = nil
				}
			case "generative_safety_settings", "generativeSafetySettings":
				if reqSettings.GenerativeSafetySettings != nil {
					storedObj.GenerativeSafetySettings = proto.Clone(reqSettings.GenerativeSafetySettings).(*cxpb.SafetySettings)
				} else {
					storedObj.GenerativeSafetySettings = nil
				}
			case "knowledge_connector_settings", "knowledgeConnectorSettings":
				if reqSettings.KnowledgeConnectorSettings != nil {
					storedObj.KnowledgeConnectorSettings = proto.Clone(reqSettings.KnowledgeConnectorSettings).(*cxpb.GenerativeSettings_KnowledgeConnectorSettings)
				} else {
					storedObj.KnowledgeConnectorSettings = nil
				}
			case "language_code", "languageCode":
				storedObj.LanguageCode = reqSettings.LanguageCode
			default:
				return nil, status.Errorf(codes.InvalidArgument, "unsupported update_mask path: %s", path)
			}
		}
	}

	storedObj.Name = fqn
	if reqSettings.LanguageCode != "" {
		storedObj.LanguageCode = reqSettings.LanguageCode
	}
	if storedObj.LanguageCode == "" {
		storedObj.LanguageCode = "en"
	}
	// After update, LlmModelSettings is empty
	storedObj.LlmModelSettings = &cxpb.LlmModelSettings{}

	// Persist to storage
	existingObj := &cxpb.GenerativeSettings{}
	if err := s.storage.Get(ctx, fqn, existingObj); err != nil {
		if status.Code(err) == codes.NotFound {
			if err := s.storage.Create(ctx, fqn, storedObj); err != nil {
				return nil, err
			}
		} else {
			return nil, err
		}
	} else {
		if err := s.storage.Update(ctx, fqn, storedObj); err != nil {
			return nil, err
		}
	}

	// Build PATCH response: return updated settings as submitted
	resp := &cxpb.GenerativeSettings{
		Name:         fqn,
		LanguageCode: storedObj.LanguageCode,
	}
	if storedObj.FallbackSettings != nil {
		resp.FallbackSettings = proto.Clone(storedObj.FallbackSettings).(*cxpb.GenerativeSettings_FallbackSettings)
	}
	if storedObj.GenerativeSafetySettings != nil {
		resp.GenerativeSafetySettings = &cxpb.SafetySettings{
			BannedPhrases: storedObj.GenerativeSafetySettings.BannedPhrases,
		}
	} else {
		resp.GenerativeSafetySettings = &cxpb.SafetySettings{}
	}
	if storedObj.KnowledgeConnectorSettings != nil {
		resp.KnowledgeConnectorSettings = proto.Clone(storedObj.KnowledgeConnectorSettings).(*cxpb.GenerativeSettings_KnowledgeConnectorSettings)
	}

	return resp, nil
}

func RegisterCXGenerativeSettingsHandler(ctx context.Context, mux *runtime.ServeMux, conn *grpc.ClientConn) error {
	client := cxpb.NewAgentsClient(conn)
	forwardResponseOptions := mux.GetForwardResponseOptions()

	// GET /v3/{name=projects/*/locations/*/agents/*/generativeSettings}
	getPath := "/v3/{name=projects/*/locations/*/agents/*/generativeSettings}"
	if err := mux.HandlePath("GET", getPath, func(w http.ResponseWriter, r *http.Request, pathParams map[string]string) {
		ctx := r.Context()
		_, outboundMarshaler := runtime.MarshalerForRequest(mux, r)
		protoReq := &cxpb.GetGenerativeSettingsRequest{
			Name:         pathParams["name"],
			LanguageCode: r.URL.Query().Get("languageCode"),
		}

		obj, err := client.GetGenerativeSettings(ctx, protoReq)
		if err != nil {
			runtime.HTTPError(ctx, mux, outboundMarshaler, w, r, err)
			return
		}

		for _, opt := range forwardResponseOptions {
			opt(ctx, w, obj)
		}
		if err := outboundMarshaler.NewEncoder(w).Encode(obj); err != nil {
			runtime.HTTPError(ctx, mux, outboundMarshaler, w, r, err)
			return
		}
	}); err != nil {
		return err
	}

	// PATCH /v3/{generative_settings.name=projects/*/locations/*/agents/*/generativeSettings}
	updatePath := "/v3/{generative_settings.name=projects/*/locations/*/agents/*/generativeSettings}"
	if err := mux.HandlePath("PATCH", updatePath, func(w http.ResponseWriter, r *http.Request, pathParams map[string]string) {
		ctx := r.Context()
		inboundMarshaler, outboundMarshaler := runtime.MarshalerForRequest(mux, r)
		protoReq := &cxpb.UpdateGenerativeSettingsRequest{}

		newReader, berr := utilities.IOReaderFactory(r.Body)
		if berr != nil {
			runtime.HTTPError(ctx, mux, outboundMarshaler, w, r, status.Errorf(codes.InvalidArgument, "%v", berr))
			return
		}
		protoReq.GenerativeSettings = &cxpb.GenerativeSettings{}
		if err := inboundMarshaler.NewDecoder(newReader()).Decode(protoReq.GenerativeSettings); err != nil {
			runtime.HTTPError(ctx, mux, outboundMarshaler, w, r, status.Errorf(codes.InvalidArgument, "%v", err))
			return
		}
		if protoReq.GenerativeSettings.Name == "" {
			protoReq.GenerativeSettings.Name = pathParams["generative_settings.name"]
		}

		if maskStr := r.URL.Query().Get("updateMask"); maskStr != "" {
			protoReq.UpdateMask = &fieldmaskpb.FieldMask{
				Paths: strings.Split(maskStr, ","),
			}
		}

		obj, err := client.UpdateGenerativeSettings(ctx, protoReq)
		if err != nil {
			runtime.HTTPError(ctx, mux, outboundMarshaler, w, r, err)
			return
		}

		for _, opt := range forwardResponseOptions {
			opt(ctx, w, obj)
		}
		if err := outboundMarshaler.NewEncoder(w).Encode(obj); err != nil {
			runtime.HTTPError(ctx, mux, outboundMarshaler, w, r, err)
			return
		}
	}); err != nil {
		return err
	}

	return nil
}
