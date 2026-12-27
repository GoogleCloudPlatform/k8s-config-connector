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

package mockvmwareengine

import (
	"regexp"
	"strings"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/mockgcpregistry"
)

var _ mockgcpregistry.SupportsNormalization = &MockService{}

var (
	reTenantProject         = regexp.MustCompile(`projects/([^/]+-tp)/global/networks/`)
	reStateDetailsTimestamp = regexp.MustCompile(`^\[\d{4}-\d{2}-\d{2}T[^\]]+\]`)
)

func normalizeStateDetails(s string) string {
	return reStateDetailsTimestamp.ReplaceAllString(s, "[2025-01-02T03:04:05.678-09:00]")
}

func (s *MockService) ConfigureVisitor(url string, replacements mockgcpregistry.NormalizingVisitor) {
	if !strings.Contains(url, "vmwareengine.googleapis.com") {
		return
	}
	replacements.TransformObject(".metadata", func(m map[string]any) {
		if val, found := m["requestedCancellation"]; found && val == false {
			delete(m, "requestedCancellation")
		}
	})

	replacements.ReplacePath(".createTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".response.createTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".updateTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".response.updateTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".metadata.createTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".metadata.endTime", mockgcpregistry.PlaceholderTimestamp)

	replacements.ReplacePath(".uid", "111111111111111111111")
	replacements.ReplacePath(".response.uid", "111111111111111111111")

	replacements.ReplacePath(".etag", "abcdef0123A=")
	replacements.ReplacePath(".response.etag", "abcdef0123A=")

	// PrivateConnection peeringId
	replacements.ReplacePath(".peeringId", "peering-55c50401-d392-4c50-94af-d4a1242f70ac")
	replacements.ReplacePath(".response.peeringId", "peering-55c50401-d392-4c50-94af-d4a1242f70ac")

	// HcxActivationKey activationKey
	replacements.ReplacePath(".activationKey", "00000000-0000-0000-0000-000000000000")
	replacements.ReplacePath(".response.activationKey", "00000000-0000-0000-0000-000000000000")
	replacements.ReplacePath(".status.observedState.activationKey", "00000000-0000-0000-0000-000000000000")

	replacements.TransformString(".stateDetails", normalizeStateDetails)
	replacements.TransformString(".response.stateDetails", normalizeStateDetails)
	replacements.TransformString(".status.observedState.stateDetails", normalizeStateDetails)
}

func (s *MockService) Previsit(event mockgcpregistry.Event, replacements mockgcpregistry.NormalizingVisitor) {
	if !strings.Contains(event.URL(), "vmwareengine.googleapis.com") {
		return
	}
	event.VisitResponseStringValues(func(path string, value string) {
		if strings.HasSuffix(path, ".vpcNetworks[].network") {
			if match := reTenantProject.FindStringSubmatch(value); len(match) > 1 {
				replacements.ReplaceStringValue(match[1], "${tenantProjectId}")
			}
		}
		if path == ".stateDetails" || path == ".response.stateDetails" {
			if match := reStateDetailsTimestamp.FindString(value); match != "" && match != "[2025-01-02T03:04:05.678-09:00]" {
				replacements.ReplaceStringValue(match, "[2025-01-02T03:04:05.678-09:00]")
			}
		}
	})
}
