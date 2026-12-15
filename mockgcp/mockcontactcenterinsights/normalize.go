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

package mockcontactcenterinsights

import (
	"strings"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/mockgcpregistry"
)

var _ mockgcpregistry.SupportsNormalization = &MockService{}

func (s *MockService) ConfigureVisitor(url string, replacements mockgcpregistry.NormalizingVisitor) {
	if !strings.Contains(url, "contactcenterinsights") {
		return
	}

	replacements.ReplacePath("createTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath("updateTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath("activationUpdateTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath("revisionCreateTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath("startTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath("endTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath("messageTime", "1970-01-01T00:00:01Z")

	replacements.ReplacePath(".createTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".updateTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".activationUpdateTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".revisionCreateTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".startTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".endTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".metadata.createTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".metadata.endTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".messageTime", "1970-01-01T00:00:01Z")

	replacements.ReplacePath(".snapshot.createTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".snapshot.updateTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".status.observedState.snapshot.createTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".status.observedState.snapshot.updateTime", mockgcpregistry.PlaceholderTimestamp)

	replacements.ReplacePath(".qaScorecardRevisions[].createTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".qaScorecardRevisions[].snapshot.createTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".qaScorecardRevisions[].snapshot.updateTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".response.qaScorecardRevisions[].createTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".response.qaScorecardRevisions[].snapshot.createTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".response.qaScorecardRevisions[].snapshot.updateTime", mockgcpregistry.PlaceholderTimestamp)

	replacements.RemovePath("source")
	replacements.RemovePath(".source")
	replacements.RemovePath(".response.source")

	replacements.RemovePath("correlationInfo")
	replacements.RemovePath(".correlationInfo")
	replacements.RemovePath(".response.correlationInfo")

	replacements.TransformObject(".status.observedState.trainingStats.issueStats", func(m map[string]any) {
		for k, v := range m {
			if strings.HasPrefix(k, "projects/") && strings.Contains(k, "/locations/") {
				tokens := strings.Split(k, "/")
				if len(tokens) >= 2 && isNumeric(tokens[1]) {
					newK := "projects/${projectNumber}/" + strings.Join(tokens[2:], "/")
					if newK != k {
						delete(m, k)
						m[newK] = v
					}
				}
			}
		}
	})
}

func (s *MockService) Previsit(event mockgcpregistry.Event, replacements mockgcpregistry.NormalizingVisitor) {
	if !strings.Contains(event.URL(), "contactcenterinsights") {
		return
	}

	replacements.ReplaceStringValue("type.googleapis.com/google.cloud.contactcenterinsights.v1main.InitializeEncryptionSpecMetadata", "type.googleapis.com/google.cloud.contactcenterinsights.v1.InitializeEncryptionSpecMetadata")
	replacements.ReplaceStringValue("type.googleapis.com/google.cloud.contactcenterinsights.v1main.CreateIssueModelMetadata", "type.googleapis.com/google.cloud.contactcenterinsights.v1.CreateIssueModelMetadata")

	previsitValue := func(val string) {
		if strings.Contains(val, "/phraseMatchers/") {
			tokens := strings.Split(val, "/")
			for i := 0; i < len(tokens)-1; i++ {
				if tokens[i] == "phraseMatchers" {
					id := tokens[i+1]
					if idx := strings.Index(id, "?"); idx != -1 {
						id = id[:idx]
					}
					if isNumeric(id) {
						replacements.ReplaceStringValue(id, "${phraseMatcherID}")
					}
				}
			}
		}
		if strings.Contains(val, "/analysisRules/") {
			tokens := strings.Split(val, "/")
			for i := 0; i < len(tokens)-1; i++ {
				if tokens[i] == "analysisRules" {
					id := tokens[i+1]
					if idx := strings.Index(id, "?"); idx != -1 {
						id = id[:idx]
					}
					if isNumeric(id) {
						replacements.ReplaceStringValue(id, "${analysisRuleId}")
					}
				}
			}
		}
		if strings.Contains(val, "/qaQuestions/") {
			tokens := strings.Split(val, "/")
			for i := 0; i < len(tokens)-1; i++ {
				if tokens[i] == "qaQuestions" {
					id := tokens[i+1]
					if idx := strings.Index(id, "?"); idx != -1 {
						id = id[:idx]
					}
					if isNumeric(id) {
						replacements.ReplaceStringValue(id, "${qaQuestionId}")
					}
				}
			}
		}
	}

	previsitValue(event.URL())

	event.VisitRequestStringValues(func(path string, value string) {
		previsitValue(value)
	})

	event.VisitResponseStringValues(func(path string, value string) {
		previsitValue(value)
	})
}
