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
	"strings"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/mockgcpregistry"
)

var _ mockgcpregistry.SupportsNormalization = &MockService{}

func (s *MockService) ConfigureVisitor(url string, replacements mockgcpregistry.NormalizingVisitor) {
	if !strings.Contains(url, "dialogflow.googleapis.com") {
		return
	}

	replacements.ReplacePath(".createTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".response.createTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".updateTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".response.updateTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".environments[].updateTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".completeTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".response.completeTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".initialGenerator.createTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".initialGenerator.updateTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".response.initialGenerator.createTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".response.initialGenerator.updateTime", mockgcpregistry.PlaceholderTimestamp)

	replacements.TransformObject(".error", func(m map[string]any) {
		delete(m, "errors")
	})
}

func (s *MockService) Previsit(event mockgcpregistry.Event, replacements mockgcpregistry.NormalizingVisitor) {
	if !strings.Contains(event.URL(), "dialogflow.googleapis.com") {
		return
	}

	event.VisitResponseStringValues(func(path string, value string) {
		if path == ".name" && strings.Contains(value, "/knowledgeBases/") {
			tokens := strings.Split(value, "/")
			for i := 0; i < len(tokens)-1; i++ {
				if tokens[i] == "knowledgeBases" {
					kbID := tokens[i+1]
					replacements.ReplaceStringValue(kbID, "${knowledgeBaseID}")
				}
			}
		}
		if path == ".name" && strings.Contains(value, "/agent/entityTypes/") {
			tokens := strings.Split(value, "/")
			for i := 0; i < len(tokens)-1; i++ {
				if tokens[i] == "entityTypes" && i > 0 && tokens[i-1] == "agent" {
					entityTypeID := tokens[i+1]
					replacements.ReplaceStringValue(entityTypeID, "${entityTypeID}")
				}
			}
		}
		if strings.Contains(value, "/conversationDatasets/") {
			tokens := strings.Split(value, "/")
			for i := 0; i < len(tokens)-1; i++ {
				if tokens[i] == "conversationDatasets" {
					datasetID := tokens[i+1]
					replacements.ReplaceStringValue(datasetID, "${conversationDatasetID}")
				}
			}
		}
		if strings.Contains(value, "/conversationModels/") {
			tokens := strings.Split(value, "/")
			for i := 0; i < len(tokens)-1; i++ {
				if tokens[i] == "conversationModels" {
					modelID := tokens[i+1]
					replacements.ReplaceStringValue(modelID, "${conversationModelID}")
				}
			}
		}
		if path == ".name" && strings.Contains(value, "/sipTrunks/") {
			tokens := strings.Split(value, "/")
			for i := 0; i < len(tokens)-1; i++ {
				if tokens[i] == "sipTrunks" {
					sipTrunkID := tokens[i+1]
					replacements.ReplaceStringValue(sipTrunkID, "${sipTrunkID}")
				}
			}
		}
	})
}
