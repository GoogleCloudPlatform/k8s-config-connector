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

package mockrun

import (
	"regexp"
	"strings"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/mockgcpregistry"
)

var _ mockgcpregistry.SupportsNormalization = &MockService{}

func isJob(m map[string]any) bool {
	if m == nil {
		return false
	}
	if name, ok := m["name"].(string); ok && strings.Contains(name, "/jobs/") {
		return true
	}
	if t, ok := m["@type"].(string); ok && strings.Contains(t, "Job") {
		return true
	}
	if meta, ok := m["metadata"].(map[string]any); ok {
		if name, ok := meta["name"].(string); ok && strings.Contains(name, "/jobs/") {
			return true
		}
		if t, ok := meta["@type"].(string); ok && strings.Contains(t, "Job") {
			return true
		}
	}
	if resp, ok := m["response"].(map[string]any); ok {
		if name, ok := resp["name"].(string); ok && strings.Contains(name, "/jobs/") {
			return true
		}
		if t, ok := resp["@type"].(string); ok && strings.Contains(t, "Job") {
			return true
		}
	}
	return false
}

func (s *MockService) ConfigureVisitor(url string, replacements mockgcpregistry.NormalizingVisitor) {
	if !strings.Contains(url, "run.googleapis.com") {
		return
	}
	replacements.TransformObject("", func(m map[string]any) {
		if !isJob(m) {
			return
		}
		if _, ok := m["creator"]; ok {
			m["creator"] = "test@google.com"
		}
		if _, ok := m["lastModifier"]; ok {
			m["lastModifier"] = "test@google.com"
		}
		if meta, ok := m["metadata"].(map[string]any); ok {
			if _, ok := meta["creator"]; ok {
				meta["creator"] = "test@google.com"
			}
			if _, ok := meta["lastModifier"]; ok {
				meta["lastModifier"] = "test@google.com"
			}
		}
		if resp, ok := m["response"].(map[string]any); ok {
			if _, ok := resp["creator"]; ok {
				resp["creator"] = "test@google.com"
			}
			if _, ok := resp["lastModifier"]; ok {
				resp["lastModifier"] = "test@google.com"
			}
		}
	})
	replacements.ReplacePath(".metadata.terminalCondition.lastTransitionTime", "2025-01-01T00:00:00Z")
	replacements.ReplacePath(".terminalCondition.lastTransitionTime", "2025-01-01T00:00:00Z")
	replacements.ReplacePath(".response.terminalCondition.lastTransitionTime", "2025-01-01T00:00:00Z")
	replacements.ReplacePath(".conditions[].lastTransitionTime", "2025-01-01T00:00:00Z")
	replacements.ReplacePath(".metadata.conditions[].lastTransitionTime", "2025-01-01T00:00:00Z")
	replacements.ReplacePath(".response.conditions[].lastTransitionTime", "2025-01-01T00:00:00Z")
	replacements.ReplacePath(".response.metadata.conditions[].lastTransitionTime", "2025-01-01T00:00:00Z")
	replacements.ReplacePath(".metadata.etag", "abcdef0123A=")
	replacements.ReplacePath(".metadata.deleteTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".metadata.expireTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".response.deleteTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".response.expireTime", mockgcpregistry.PlaceholderTimestamp)

	replacements.TransformString(".terminalCondition.message", func(s string) string {
		if strings.HasPrefix(s, "Started instance in ") {
			return "Started instance in 8.18s."
		}
		return s
	})
	replacements.TransformString(".metadata.terminalCondition.message", func(s string) string {
		if strings.HasPrefix(s, "Started instance in ") {
			return "Started instance in 8.18s."
		}
		return s
	})
	replacements.TransformString(".response.terminalCondition.message", func(s string) string {
		if strings.HasPrefix(s, "Started instance in ") {
			return "Started instance in 8.18s."
		}
		return s
	})
	replacements.TransformString(".conditions[].message", func(s string) string {
		if strings.HasPrefix(s, "Imported container image") {
			return "Imported container image."
		}
		if strings.HasPrefix(s, "System will retry after ") {
			return "System will retry after 00:05 from lastTransitionTime for polling interval"
		}
		return s
	})
	replacements.TransformString(".response.conditions[].message", func(s string) string {
		if strings.HasPrefix(s, "Imported container image") {
			return "Imported container image."
		}
		if strings.HasPrefix(s, "System will retry after ") {
			return "System will retry after 00:05 from lastTransitionTime for polling interval"
		}
		return s
	})
	replacements.TransformObject(".terminalCondition", func(m map[string]any) {
		delete(m, "instanceReason")
	})
	replacements.TransformObject(".metadata.terminalCondition", func(m map[string]any) {
		delete(m, "instanceReason")
	})
	replacements.TransformObject(".response.terminalCondition", func(m map[string]any) {
		delete(m, "instanceReason")
	})
	replacements.ReplacePath(".deleteTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".expireTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".lastRestartTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".metadata.lastRestartTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".response.lastRestartTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".response.metadata.lastRestartTime", mockgcpregistry.PlaceholderTimestamp)

	if strings.Contains(url, "workerPools") {
		replacements.ReplacePath(".creator", "user@example.com")
		replacements.ReplacePath(".lastModifier", "user@example.com")
		replacements.ReplacePath(".response.creator", "user@example.com")
		replacements.ReplacePath(".response.lastModifier", "user@example.com")
		replacements.ReplacePath(".metadata.creator", "user@example.com")
		replacements.ReplacePath(".metadata.lastModifier", "user@example.com")
		replacements.ReplacePath(".status.observedState.creator", "user@example.com")
		replacements.ReplacePath(".status.observedState.lastModifier", "user@example.com")

		replacements.RemovePath(".metadata.scaling.scalingMode")
		replacements.RemovePath(".response.scaling.scalingMode")
		replacements.RemovePath(".scaling.scalingMode")
	}
}

var (
	revisionSuffixRegex = regexp.MustCompile(`-(\d+)-[a-zA-Z0-9]{3}$`)
	uriHashRegex        = regexp.MustCompile(`^(https://.+)-[a-z0-9]{10}(-([a-z0-9]+)(\.a)?\.run\.app(?:/.*)?)$`)
)

func (s *MockService) Previsit(event mockgcpregistry.Event, replacements mockgcpregistry.NormalizingVisitor) {
	if !strings.Contains(event.URL(), "run.googleapis.com") {
		return
	}

	event.VisitResponseStringValues(func(path string, value string) {
		if strings.HasSuffix(path, "latestCreatedRevision") ||
			strings.HasSuffix(path, "latestReadyRevision") ||
			strings.HasSuffix(path, "trafficStatuses[].revision") {
			shortRev := value
			if idx := strings.LastIndex(value, "/revisions/"); idx != -1 {
				shortRev = value[idx+len("/revisions/"):]
			}
			if revisionSuffixRegex.MatchString(shortRev) {
				normShortRev := revisionSuffixRegex.ReplaceAllString(shortRev, "-$1-abc")
				if shortRev != normShortRev {
					replacements.ReplaceStringValue(shortRev, normShortRev)
				}
				if value != shortRev {
					normFullRev := revisionSuffixRegex.ReplaceAllString(value, "-$1-abc")
					if value != normFullRev {
						replacements.ReplaceStringValue(value, normFullRev)
					}
				}
			}
		}

		if strings.HasSuffix(path, ".uri") || path == ".uri" {
			if uriHashRegex.MatchString(value) {
				normalized := uriHashRegex.ReplaceAllString(value, "$1-abcdef1234$2")
				if value != normalized {
					replacements.ReplaceStringValue(value, normalized)
				}
			}
		}
	})
}
