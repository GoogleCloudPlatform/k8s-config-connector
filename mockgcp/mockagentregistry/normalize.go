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

package mockagentregistry

import (
	"regexp"
	"strings"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/mockgcpregistry"
)

var _ mockgcpregistry.SupportsNormalization = &MockService{}

func (s *MockService) ConfigureVisitor(url string, replacements mockgcpregistry.NormalizingVisitor) {
	if !strings.Contains(url, "agentregistry.googleapis.com") {
		return
	}

	replacements.ReplacePath(".createTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".response.createTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".updateTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".response.updateTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".metadata.createTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".metadata.endTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".scanResult.scanTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".response.scanResult.scanTime", mockgcpregistry.PlaceholderTimestamp)

	replacements.TransformObject(".error", func(m map[string]any) {
		delete(m, "errors")
	})
}

func (s *MockService) Previsit(event mockgcpregistry.Event, replacements mockgcpregistry.NormalizingVisitor) {
	if !strings.Contains(event.URL(), "agentregistry.googleapis.com") {
		return
	}

	event.VisitResponseStringValues(func(path string, value string) {
		// Normalize any residual KMS key hashes from previous test runs on real GCP
		if strings.Contains(value, "/keyRings/key-ring-") {
			re := regexp.MustCompile(`key-ring-([a-z0-9]+)`)
			if m := re.FindStringSubmatch(value); len(m) > 1 && m[1] != "${uniqueId}" {
				replacements.ReplaceStringValue(m[1], "${uniqueId}")
			}
		}
	})
}
