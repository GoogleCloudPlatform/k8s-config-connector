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

package mocknetworkconnectivity

import (
	"regexp"
	"strings"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/mockgcpregistry"
)

var _ mockgcpregistry.SupportsNormalization = &MockService{}

func isNetworkConnectivityOperation(m map[string]any) bool {
	if metadata, ok := m["metadata"].(map[string]any); ok {
		if typeURL, ok := metadata["@type"].(string); ok {
			if strings.Contains(typeURL, "google.cloud.networkconnectivity") {
				return true
			}
		}
	}
	return false
}

func (s *MockService) ConfigureVisitor(url string, replacements mockgcpregistry.NormalizingVisitor) {
	if !strings.Contains(url, "networkconnectivity.googleapis.com") &&
		!strings.Contains(url, "google.cloud.networkconnectivity") {
		return
	}

	if strings.Contains(url, "/regionalEndpoints") {
		replacements.ReplacePath(".address", "10.128.0.2")
		replacements.ReplacePath(".response.address", "10.128.0.2")
	}
	replacements.ReplacePath(".createTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".updateTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".response.createTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".response.updateTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".endpoints[].updateTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".response.endpoints[].updateTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".effectiveTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".response.effectiveTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".stateTimeline.states[].effectiveTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".response.stateTimeline.states[].effectiveTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".expireTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".response.expireTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".metadata.createTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".metadata.endTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".uniqueId", "111111111111111111111")
	replacements.ReplacePath(".generatedActivationKey", "eyJ2ZXJzaW9uIjoxLCJkZXN0aW5hdGlvbkVudmlyb25tZW50VXJpIjoiaHR0cHM6Ly9wYXJ0bmVyLWludGVyY29ubmVjdC51cy1lYXN0LTEuYXBpLmF3cy9wcm92aWRlcnMvZ2NwL2Vudmlyb25tZW50cy9pYWQtcHVibGljIiwic2hhcmVkQ29ubmVjdGlvblV1aWQiOiJiZjBiYWM5NS0wYmYyLTQ1N2QtYmU0NS1iM2ZiY2I0NmY4ZjkiLCJjb25uZWN0aW9uU2l6ZU1icHMiOjEwMDAsImRlc3RpbmF0aW9uQWNjb3VudElkIjoiMTIzNDU2Nzg5MDEyIn0=")
	replacements.ReplacePath(".response.generatedActivationKey", "eyJ2ZXJzaW9uIjoxLCJkZXN0aW5hdGlvbkVudmlyb25tZW50VXJpIjoiaHR0cHM6Ly9wYXJ0bmVyLWludGVyY29ubmVjdC51cy1lYXN0LTEuYXBpLmF3cy9wcm92aWRlcnMvZ2NwL2Vudmlyb25tZW50cy9pYWQtcHVibGljIiwic2hhcmVkQ29ubmVjdGlvblV1aWQiOiJiZjBiYWM5NS0wYmYyLTQ1N2QtYmU0NS1iM2ZiY2I0NmY4ZjkiLCJjb25uZWN0aW9uU2l6ZU1icHMiOjEwMDAsImRlc3RpbmF0aW9uQWNjb3VudElkIjoiMTIzNDU2Nzg5MDEyIn0=")
	replacements.ReplacePath(".peeringNetwork", "projects/123456789012/global/networks/transport-1234567890abcdef-vpc")
	replacements.ReplacePath(".response.peeringNetwork", "projects/123456789012/global/networks/transport-1234567890abcdef-vpc")

	replacements.TransformObject("", func(m map[string]any) {
		if linked, ok := m["linkedRouterApplianceInstances"].(map[string]any); ok {
			if instances, ok := linked["instances"].([]any); ok {
				for _, instAny := range instances {
					if inst, ok := instAny.(map[string]any); ok {
						if vm, ok := inst["virtualMachine"].(string); ok {
							inst["virtualMachine"] = strings.TrimPrefix(vm, "https://www.googleapis.com/compute/v1/")
						}
					}
				}
			}
		}
	})

	transformInternalRange := func(m map[string]any) {
		if m["prefixLength"] != nil && m["ipCidrRange"] != nil {
			if cidr, ok := m["ipCidrRange"].(string); ok {
				parts := strings.Split(cidr, "/")
				if len(parts) == 2 && strings.HasPrefix(parts[0], "10.0.") {
					m["ipCidrRange"] = "10.0.1.0/" + parts[1]
				}
			}
		}
	}
	replacements.TransformObject("", transformInternalRange)
	replacements.TransformObject(".response", transformInternalRange)

	replacements.TransformObject("", func(m map[string]any) {
		if !isNetworkConnectivityOperation(m) {
			return
		}
		// Clean up Operation metadata
		if m["metadata"] != nil {
			if metadata, ok := m["metadata"].(map[string]any); ok {
				delete(metadata, "requestedCancellation")
			}
			// Real GCP LRO response does not return labels (unlike GET / Create response)
			if response, ok := m["response"].(map[string]any); ok {
				delete(response, "labels")
			}
			if done, ok := m["done"].(bool); ok && !done {
				delete(m, "done")
			}
		}
	})
}

var reAutogenFR = regexp.MustCompile(`autogen-fr-[a-z0-9-]+`)

func (s *MockService) Previsit(event mockgcpregistry.Event, replacements mockgcpregistry.NormalizingVisitor) {
	if !strings.Contains(event.URL(), "networkconnectivity.googleapis.com") {
		return
	}
	event.VisitResponseStringValues(func(path string, value string) {
		if strings.HasSuffix(path, ".pscForwardingRule") {
			if match := reAutogenFR.FindString(value); match != "" {
				replacements.ReplaceStringValue(match, "autogen-fr-00000000")
			}
		}
	})
}
