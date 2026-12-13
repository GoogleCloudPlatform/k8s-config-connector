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

package mockdiscoveryengine

import (
	"encoding/json"
	"strings"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/mockgcpregistry"
)

var _ mockgcpregistry.SupportsNormalization = &MockService{}

func (s *MockService) ConfigureVisitor(url string, replacements mockgcpregistry.NormalizingVisitor) {
	if !strings.Contains(url, "discoveryengine") {
		return
	}
	replacements.ReplacePath(".startTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".endTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".metadata.createTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".metadata.updateTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".updateTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".response.updateTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.RemovePath(".servingConfigDataStore")
	replacements.RemovePath(".response.servingConfigDataStore")
	replacements.ReplaceStringValue("type.googleapis.com/google.cloud.discoveryengine.v1.DataConnector", "type.googleapis.com/google.cloud.discoveryengine.v1main.DataConnector")
	replacements.ReplacePath(".configId", "${configID}")
	replacements.ReplacePath(".response.configId", "${configID}")
	replacements.ReplacePath(".status.observedState.configID", "${configID}")

	transformFunc := func(m map[string]any) {
		name, _ := m["name"].(string)
		if strings.Contains(name, "/operations/") || m["done"] == true {
			if meta, ok := m["metadata"].(map[string]any); ok {
				if meta["@type"] == "type.googleapis.com/google.cloud.discoveryengine.v1.DeleteCmekConfigMetadata" {
					return
				}
				if meta["@type"] == "type.googleapis.com/google.cloud.discoveryengine.v1.UpdateCmekConfigMetadata" {
					if resp, ok := m["response"].(map[string]any); ok {
						delete(resp, "kmsKeyVersion")
						delete(resp, "notebooklmState")
						delete(resp, "state")
					}
				}
			}
			if resp, ok := m["response"].(map[string]any); ok {
				if len(resp) == 0 || (len(resp) == 1 && resp["@type"] == "type.googleapis.com/google.protobuf.Empty") {
					delete(m, "response")
				}
			}
		} else if strings.Contains(name, "/widgetConfigs/") {
			// For WidgetConfigs responses, real GCP returns top-level deprecated fields
			if m["configId"] != nil {
				if m["enableQualityFeedback"] == nil {
					m["enableQualityFeedback"] = true
				}
				if m["fieldsUiComponentsMap"] == nil {
					m["fieldsUiComponentsMap"] = map[string]any{
						"thumbnail": map[string]any{"deviceVisibility": []any{float64(1), float64(2)}},
						"title":     map[string]any{"deviceVisibility": []any{float64(1), float64(2)}},
						"url":       map[string]any{"deviceVisibility": []any{float64(1), float64(2)}},
					}
				}
			}
		} else if strings.Contains(name, "/engines/") {
			// For Engines, the real log does not have createTime, updateTime, marketplaceAgentVisibility, observabilityConfig, sessionConfig
			delete(m, "createTime")
			delete(m, "updateTime")
			delete(m, "marketplaceAgentVisibility")
			delete(m, "observabilityConfig")
			delete(m, "sessionConfig")
		} else if strings.Contains(name, "/dataStores/") {
			// For DataStores, the real log has createTime, naturalLanguageQueryUnderstandingConfig, solutionTypes
			if m["createTime"] != nil {
				m["createTime"] = mockgcpregistry.PlaceholderTimestamp
			}
		} else if strings.Contains(name, "/collections/") && strings.HasSuffix(name, "/dataConnector") {
			if m["createTime"] != nil {
				m["createTime"] = mockgcpregistry.PlaceholderTimestamp
			}
			if m["updateTime"] != nil {
				m["updateTime"] = mockgcpregistry.PlaceholderTimestamp
			}
		}

		if js, ok := m["jsonSchema"].(string); ok && js != "" {
			var parsed any
			if err := json.Unmarshal([]byte(js), &parsed); err == nil {
				if b, err := json.Marshal(parsed); err == nil {
					m["jsonSchema"] = string(b)
				}
			}
		}
	}

	replacements.TransformObject("", transformFunc)
	replacements.TransformObject(".response", transformFunc)
}

func (s *MockService) Previsit(event mockgcpregistry.Event, replacements mockgcpregistry.NormalizingVisitor) {
	if !strings.Contains(event.URL(), "discoveryengine") {
		return
	}

	normalizeID := func(path string, value string) {
		if path == ".name" || strings.HasSuffix(path, ".name") || path == "name" {
			tokens := strings.Split(value, "/")
			if len(tokens) >= 10 && tokens[len(tokens)-2] == "sessions" {
				sessionID := tokens[len(tokens)-1]
				replacements.ReplaceStringValue(sessionID, "session-${uniqueId}")
			}
			if len(tokens) >= 10 && tokens[len(tokens)-2] == "conversations" {
				conversationID := tokens[len(tokens)-1]
				replacements.ReplaceStringValue(conversationID, "conversation-${uniqueId}")
			}
		}
	}

	event.VisitResponseStringValues(normalizeID)
	event.VisitRequestStringValues(normalizeID)

	// Normalize numeric IDs in the URL if we haven't seen them in a "name" field yet
	url := event.URL()
	if idx := strings.Index(url, "?"); idx != -1 {
		url = url[:idx]
	}
	tokens := strings.Split(url, "/")
	for i := range tokens {
		if i > 0 && i < len(tokens)-1 {
			if tokens[i] == "sessions" || tokens[i] == "conversations" {
				id := tokens[i+1]
				// Basic check for numeric-ish ID
				if len(id) > 10 {
					if tokens[i] == "sessions" {
						replacements.ReplaceStringValue(id, "session-${uniqueId}")
					} else {
						replacements.ReplaceStringValue(id, "conversation-${uniqueId}")
					}
				}
			}
		}
	}
}
