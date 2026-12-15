// Copyright 2025 Google LLC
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

package mockworkflowexecution

import (
	"regexp"
	"strings"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/mockgcpregistry"
)

var _ mockgcpregistry.SupportsNormalization = &MockService{}

var workflowExecutionUUIDRegex = regexp.MustCompile(`/executions/[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}`)

func normalizeExecutionName(s string) string {
	return workflowExecutionUUIDRegex.ReplaceAllString(s, "/executions/123456789")
}

func (s *MockService) ConfigureVisitor(url string, replacements mockgcpregistry.NormalizingVisitor) {
	if !strings.Contains(url, "workflowexecutions.googleapis.com") && !strings.Contains(url, "/google.cloud.workflows.executions.") {
		return
	}
	// Execution
	replacements.ReplacePath(".executions[].startTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".executions[].endTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.TransformString(".name", normalizeExecutionName)
	replacements.TransformString(".executions[].name", normalizeExecutionName)
	replacements.TransformString(".response.name", normalizeExecutionName)
}

func (s *MockService) Previsit(event mockgcpregistry.Event, replacements mockgcpregistry.NormalizingVisitor) {
	url := event.URL()
	if !strings.Contains(url, "workflowexecutions.googleapis.com") && !strings.Contains(url, "/google.cloud.workflows.executions.") {
		return
	}
	event.VisitResponseStringValues(func(path string, value string) {
		if strings.Contains(value, "/executions/") {
			match := workflowExecutionUUIDRegex.FindString(value)
			if match != "" {
				uuid := strings.TrimPrefix(match, "/executions/")
				replacements.ReplaceStringValue(uuid, "123456789")
			}
		}
	})
}
