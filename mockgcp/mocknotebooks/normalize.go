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

package mocknotebooks

import (
	"regexp"
	"strings"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/mockgcpregistry"
)

var _ mockgcpregistry.SupportsNormalization = &MockService{}

var reNotebookOutput = regexp.MustCompile(`notebook_at_\d{4}_\d{2}_\d{2}_\d{2}_\d{2}_\d{2}\.ipynb`)

func (s *MockService) ConfigureVisitor(url string, replacements mockgcpregistry.NormalizingVisitor) {
	if !strings.Contains(url, "notebooks.googleapis.com") && !strings.Contains(url, "google.cloud.notebooks") {
		return
	}

	// NotebookInstanceV2: v2 API
	if strings.Contains(url, "v2") || strings.Contains(url, "google.cloud.notebooks.v2") {
		replacements.ReplacePath(".creator", "user@example.com")
		replacements.ReplacePath(".response.creator", "user@example.com")
		replacements.ReplacePath(".metadata.creator", "user@example.com")
		replacements.ReplacePath(".status.observedState.creator", "user@example.com")

		replacements.ReplacePath(".proxyUri", "https://proxy.example.com")
		replacements.ReplacePath(".response.proxyUri", "https://proxy.example.com")
		replacements.ReplacePath(".metadata.proxyUri", "https://proxy.example.com")
		replacements.ReplacePath(".status.observedState.proxyUri", "https://proxy.example.com")
		replacements.ReplacePath(".status.observedState.proxyURI", "https://proxy.example.com")
	}

	// NotebooksExecution: executions API
	if strings.Contains(url, "executions") || strings.Contains(url, "Execution") {
		replacements.ReplacePath(".creator", "user@example.com")
		replacements.ReplacePath(".response.creator", "user@example.com")
		replacements.ReplacePath(".metadata.creator", "user@example.com")
		replacements.ReplacePath(".status.observedState.creator", "user@example.com")

		replacements.ReplacePath(".jobUri", "https://console.cloud.google.com/ai-platform/jobs/${jobID}")
		replacements.ReplacePath(".response.jobUri", "https://console.cloud.google.com/ai-platform/jobs/${jobID}")
		replacements.ReplacePath(".metadata.jobUri", "https://console.cloud.google.com/ai-platform/jobs/${jobID}")
		replacements.ReplacePath(".status.observedState.jobUri", "https://console.cloud.google.com/ai-platform/jobs/${jobID}")
		replacements.ReplacePath(".status.observedState.jobURI", "https://console.cloud.google.com/ai-platform/jobs/${jobID}")
	}

	// NotebooksSchedule: schedules API
	if strings.Contains(url, "schedules") || strings.Contains(url, "Schedule") {
		replacements.ReplacePath(".creator", "user@example.com")
		replacements.ReplacePath(".response.creator", "user@example.com")
		replacements.ReplacePath(".metadata.creator", "user@example.com")
		replacements.ReplacePath(".status.observedState.creator", "user@example.com")

		replacements.ReplacePath(".jobUri", "https://console.cloud.google.com/ai-platform/jobs/${jobID}")
		replacements.ReplacePath(".response.jobUri", "https://console.cloud.google.com/ai-platform/jobs/${jobID}")
		replacements.ReplacePath(".metadata.jobUri", "https://console.cloud.google.com/ai-platform/jobs/${jobID}")
		replacements.ReplacePath(".status.observedState.jobUri", "https://console.cloud.google.com/ai-platform/jobs/${jobID}")
		replacements.ReplacePath(".status.observedState.jobURI", "https://console.cloud.google.com/ai-platform/jobs/${jobID}")

		replacements.ReplacePath(".recentExecutions[].jobUri", "https://console.cloud.google.com/ai-platform/jobs/${jobID}")
		replacements.ReplacePath(".response.recentExecutions[].jobUri", "https://console.cloud.google.com/ai-platform/jobs/${jobID}")
		replacements.ReplacePath(".metadata.recentExecutions[].jobUri", "https://console.cloud.google.com/ai-platform/jobs/${jobID}")
		replacements.ReplacePath(".status.observedState.recentExecutions[].jobUri", "https://console.cloud.google.com/ai-platform/jobs/${jobID}")
		replacements.ReplacePath(".status.observedState.recentExecutions[].jobURI", "https://console.cloud.google.com/ai-platform/jobs/${jobID}")
	}
}

func (s *MockService) Previsit(event mockgcpregistry.Event, replacements mockgcpregistry.NormalizingVisitor) {
	if !strings.Contains(event.URL(), "notebooks.googleapis.com") && !strings.Contains(event.URL(), "google.cloud.notebooks") {
		return
	}
	if strings.Contains(event.URL(), "executions") || strings.Contains(event.URL(), "Execution") {
		normalizeNotebook := func(path string, value string) {
			if strings.HasSuffix(path, "outputNotebookFile") {
				if match := reNotebookOutput.FindString(value); match != "" {
					replacements.ReplaceStringValue(match, "notebook_at_1970_01_01_00_00_00.ipynb")
				}
			}
		}
		event.VisitResponseStringValues(normalizeNotebook)
		event.VisitRequestStringValues(normalizeNotebook)
	}
}
