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

package mockcloudsupport

import (
	"strings"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/mockgcpregistry"
)

var _ mockgcpregistry.SupportsNormalization = &MockService{}

func (s *MockService) ConfigureVisitor(url string, replacements mockgcpregistry.NormalizingVisitor) {
}

func (s *MockService) Previsit(event mockgcpregistry.Event, replacements mockgcpregistry.NormalizingVisitor) {
	if !strings.Contains(event.URL(), "cloudsupport.googleapis.com") {
		return
	}

	normalizeFunc := func(path string, value string) {
		if strings.HasSuffix(path, "deleteTime") || strings.HasSuffix(path, "purgeTime") {
			replacements.ReplaceStringValue(value, mockgcpregistry.PlaceholderTimestamp)
		}
		if strings.Contains(value, "/supportEventSubscriptions/") {
			tokens := strings.Split(value, "/")
			for i := 0; i < len(tokens)-1; i++ {
				if tokens[i] == "supportEventSubscriptions" {
					id := tokens[i+1]
					if idx := strings.Index(id, "?"); idx != -1 {
						id = id[:idx]
					}
					if id != "" && id != "${subscriptionId}" {
						replacements.ReplaceStringValue(id, "${subscriptionId}")
					}
				}
			}
		}
	}
	event.VisitResponseStringValues(normalizeFunc)
	event.VisitRequestStringValues(normalizeFunc)
}
