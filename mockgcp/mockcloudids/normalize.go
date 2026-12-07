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

package mockcloudids

import (
	"strings"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/mockgcpregistry"
)

var _ mockgcpregistry.SupportsNormalization = &MockService{}

func (s *MockService) ConfigureVisitor(url string, replacements mockgcpregistry.NormalizingVisitor) {
	if !strings.Contains(url, "ids.googleapis.com") {
		return
	}

	region := "us-west2"
	if idx := strings.Index(url, "/locations/"); idx != -1 {
		loc := url[idx+len("/locations/"):]
		if slash := strings.Index(loc, "/"); slash != -1 {
			loc = loc[:slash]
		}
		if q := strings.Index(loc, "?"); q != -1 {
			loc = loc[:q]
		}
		if lastDash := strings.LastIndex(loc, "-"); lastDash != -1 && len(loc)-lastDash == 2 {
			region = loc[:lastDash]
		} else if loc != "" {
			region = loc
		}
	}
	fwdRule := "projects/${tenantProjectId}/regions/" + region + "/forwardingRules/${forwardingRuleID}"

	replacements.ReplacePath(".createTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".response.createTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".updateTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".response.updateTime", mockgcpregistry.PlaceholderTimestamp)

	replacements.ReplacePath(".endpointForwardingRule", fwdRule)
	replacements.ReplacePath(".response.endpointForwardingRule", fwdRule)

	replacements.ReplacePath(".endpointIp", "10.11.12.13")
	replacements.ReplacePath(".response.endpointIp", "10.11.12.13")

	replacements.ReplacePath(".status.observedState.createTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".status.observedState.updateTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".status.observedState.endpointForwardingRule", fwdRule)
	replacements.ReplacePath(".status.observedState.endpointIP", "10.11.12.13")
}

func (s *MockService) Previsit(event mockgcpregistry.Event, replacements mockgcpregistry.NormalizingVisitor) {
}
