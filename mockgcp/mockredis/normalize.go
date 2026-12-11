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

package mockredis

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/mockgcpregistry"
)

var _ mockgcpregistry.SupportsNormalization = &MockService{}

func (s *MockService) ConfigureVisitor(url string, replacements mockgcpregistry.NormalizingVisitor) {
	if !strings.Contains(url, "redis.googleapis.com") {
		return
	}
	replacements.ReplacePath(".pscConnections[].address", "10.11.12.13")
	replacements.ReplacePath(".clusterEndpoints[].connections[].pscAutoConnection.address", "10.11.12.13")
	replacements.ReplacePath(".clusterEndpoints[].connections[].pscAutoConnection.pscConnectionId", "${pscConnectionID}")
	replacements.ReplacePath(".clusterEndpoints[].connections[].pscConnection.address", "10.11.12.13")
	replacements.ReplacePath(".clusterEndpoints[].connections[].pscConnection.pscConnectionId", "${pscConnectionID}")
	replacements.ReplacePath(".response.pscConnections[].address", "10.11.12.13")
	replacements.ReplacePath(".response.clusterEndpoints[].connections[].pscAutoConnection.address", "10.11.12.13")
	replacements.ReplacePath(".response.clusterEndpoints[].connections[].pscAutoConnection.pscConnectionId", "${pscConnectionID}")
	replacements.ReplacePath(".response.clusterEndpoints[].connections[].pscConnection.address", "10.11.12.13")
	replacements.ReplacePath(".response.clusterEndpoints[].connections[].pscConnection.pscConnectionId", "${pscConnectionID}")
	replacements.ReplacePath(".discoveryEndpoints[].address", "10.11.12.13")
	replacements.ReplacePath(".response.discoveryEndpoints[].address", "10.11.12.13")
	replacements.ReplacePath(".encryptionInfo.lastUpdateTime", "2024-04-01T12:34:56.123456Z")
	replacements.ReplacePath(".response.encryptionInfo.lastUpdateTime", "2024-04-01T12:34:56.123456Z")
	replacements.ReplacePath(".response.uid", "0123456789abcdef")
	replacements.ReplacePath(".crossClusterReplicationConfig.updateTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".response.crossClusterReplicationConfig.updateTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".crossClusterReplicationConfig.membership.primaryCluster.uid", "0123456789abcdef")
	replacements.ReplacePath(".crossClusterReplicationConfig.membership.secondaryClusters[].uid", "0123456789abcdef")
	replacements.ReplacePath(".crossClusterReplicationConfig.primaryCluster.uid", "0123456789abcdef")
	replacements.ReplacePath(".crossClusterReplicationConfig.secondaryClusters[].uid", "0123456789abcdef")
	replacements.ReplacePath(".response.crossClusterReplicationConfig.membership.primaryCluster.uid", "0123456789abcdef")
	replacements.ReplacePath(".response.crossClusterReplicationConfig.membership.secondaryClusters[].uid", "0123456789abcdef")
	replacements.ReplacePath(".response.crossClusterReplicationConfig.primaryCluster.uid", "0123456789abcdef")
	replacements.ReplacePath(".response.crossClusterReplicationConfig.secondaryClusters[].uid", "0123456789abcdef")

	replacements.ReplacePath(".status.observedState.pscConnections[].pscConnectionID", "${pscConnectionID}")
	replacements.ReplacePath(".status.observedState.pscConnections[].address", "10.11.12.13")
	replacements.ReplacePath(".status.observedState.clusterEndpoints[].connections[].pscAutoConnection.pscConnectionID", "${pscConnectionID}")
	replacements.ReplacePath(".status.observedState.clusterEndpoints[].connections[].pscAutoConnection.address", "10.11.12.13")
	replacements.ReplacePath(".status.observedState.clusterEndpoints[].connections[].pscConnection.pscConnectionID", "${pscConnectionID}")
	replacements.ReplacePath(".status.observedState.clusterEndpoints[].connections[].pscConnection.address", "10.11.12.13")
	replacements.ReplacePath(".status.observedState.discoveryEndpoints[].address", "10.11.12.13")
	replacements.ReplacePath(".status.observedState.crossClusterReplicationConfig.updateTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".status.observedState.crossClusterReplicationConfig.membership.primaryCluster.uid", "0123456789abcdef")
	replacements.ReplacePath(".status.observedState.crossClusterReplicationConfig.primaryCluster.uid", "0123456789abcdef")
	replacements.ReplacePath(".status.observedState.crossClusterReplicationConfig.membership.secondaryClusters[].uid", "0123456789abcdef")
	replacements.ReplacePath(".status.observedState.crossClusterReplicationConfig.secondaryClusters[].uid", "0123456789abcdef")

	// Standardize zone locations to us-central1-a
	replacements.ReplacePath(".currentLocationId", "us-central1-a")
	replacements.ReplacePath(".response.currentLocationId", "us-central1-a")
	replacements.ReplacePath(".locationId", "us-central1-a")
	replacements.ReplacePath(".response.locationId", "us-central1-a")
	replacements.ReplacePath(".nodes[].zone", "us-central1-a")
	replacements.ReplacePath(".response.nodes[].zone", "us-central1-a")

	// Remove maintenance fields since they are volatile and not supported by the mock
	replacements.RemovePath(".availableMaintenanceVersions")
	replacements.RemovePath(".response.availableMaintenanceVersions")
	replacements.RemovePath(".maintenanceVersion")
	replacements.RemovePath(".response.maintenanceVersion")
	replacements.RemovePath(".effectiveMaintenanceVersion")
	replacements.RemovePath(".response.effectiveMaintenanceVersion")
	replacements.RemovePath(".status.observedState.effectiveMaintenanceVersion")
	replacements.RemovePath(".satisfiesPzi")
	replacements.RemovePath(".response.satisfiesPzi")
	replacements.RemovePath(".status.observedState.satisfiesPzi")

	// AuthTokens normalization
	replacements.ReplacePath(".createTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".response.createTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".authTokens[].createTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".response.authTokens[].createTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".token", "00000000-0000-0000-0000-000000000001")
	replacements.ReplacePath(".response.token", "00000000-0000-0000-0000-000000000001")
	replacements.ReplacePath(".authTokens[].token", "00000000-0000-0000-0000-000000000001")
	replacements.ReplacePath(".response.authTokens[].token", "00000000-0000-0000-0000-000000000001")
	replacements.ReplacePath(".status.observedState.token", "00000000-0000-0000-0000-000000000001")

	// Sort connections slice to ensure deterministic comparison
	replacements.SortSlice(".clusterEndpoints[].connections")
	replacements.SortSlice(".response.clusterEndpoints[].connections")
	replacements.SortSlice(".status.observedState.clusterEndpoints[].connections")

	// Normalize activeZones for MULTI_ZONE when zones is unset in HTTP payloads
	transformZoneDistributionConfig := func(m map[string]any) {
		isMultiZone := false
		switch mode := m["mode"].(type) {
		case string:
			if mode == "MULTI_ZONE" {
				isMultiZone = true
			}
		case float64:
			if int(mode) == 1 { // pb.ZoneDistributionConfig_MULTI_ZONE
				isMultiZone = true
			}
		case int:
			if mode == 1 {
				isMultiZone = true
			}
		}
		if !isMultiZone {
			return
		}
		if zones, ok := m["zones"].([]any); ok && len(zones) > 0 {
			return
		}
		var firstZone string
		switch az := m["activeZones"].(type) {
		case []any:
			if len(az) > 1 {
				if s, ok := az[0].(string); ok {
					firstZone = s
				}
			}
		case []string:
			if len(az) > 1 {
				firstZone = az[0]
			}
		}
		if firstZone == "" {
			return
		}
		lastDash := strings.LastIndex(firstZone, "-")
		if lastDash == -1 {
			return
		}
		location := firstZone[:lastDash]
		m["activeZones"] = []any{
			fmt.Sprintf("%s-a", location),
			fmt.Sprintf("%s-b", location),
			fmt.Sprintf("%s-c", location),
		}
	}
	replacements.TransformObject(".zoneDistributionConfig", transformZoneDistributionConfig)
	replacements.TransformObject(".response.zoneDistributionConfig", transformZoneDistributionConfig)

	// Normalize status.observedState.zoneDistributionConfig.activeZones for KRM objects when spec.zoneDistributionConfig does not specify SINGLE_ZONE or explicit zones
	transformKRMActiveZones := func(root map[string]any) {
		status, ok := root["status"].(map[string]any)
		if !ok {
			return
		}
		observedState, ok := status["observedState"].(map[string]any)
		if !ok {
			return
		}
		zdcObserved, ok := observedState["zoneDistributionConfig"].(map[string]any)
		if !ok {
			return
		}
		if spec, ok := root["spec"].(map[string]any); ok {
			if zdcSpec, ok := spec["zoneDistributionConfig"].(map[string]any); ok {
				if mode, ok := zdcSpec["mode"].(string); ok && mode == "SINGLE_ZONE" {
					return
				}
				if zones, ok := zdcSpec["zones"].([]any); ok && len(zones) > 0 {
					return
				}
			}
		}
		var firstZone string
		switch az := zdcObserved["activeZones"].(type) {
		case []any:
			if len(az) > 1 {
				if s, ok := az[0].(string); ok {
					firstZone = s
				}
			}
		case []string:
			if len(az) > 1 {
				firstZone = az[0]
			}
		}
		if firstZone == "" {
			return
		}
		lastDash := strings.LastIndex(firstZone, "-")
		if lastDash == -1 {
			return
		}
		location := firstZone[:lastDash]
		zdcObserved["activeZones"] = []any{
			fmt.Sprintf("%s-a", location),
			fmt.Sprintf("%s-b", location),
			fmt.Sprintf("%s-c", location),
		}
	}
	replacements.TransformObject("", transformKRMActiveZones)
}

func (s *MockService) Previsit(event mockgcpregistry.Event, replacements mockgcpregistry.NormalizingVisitor) {
	if strings.Contains(event.URL(), "https://redis.googleapis.com") || strings.Contains(event.URL(), "https://compute.googleapis.com") {
		normalizeSA := func(path string, value string) {
			re := regexp.MustCompile(`(?i)projects/[^/]+/regions/([^/]+)/serviceAttachments/gcp-memorystore-auto-([a-f0-9]+)-psc-sa(-2)?`)
			if re.MatchString(value) {
				match := re.FindStringSubmatch(value)
				normalized := fmt.Sprintf("projects/${projectNumber}/regions/%s/serviceAttachments/gcp-memorystore-auto-abcdef0123456789-psc-sa%s", match[1], match[3])
				replacements.ReplaceStringValue(value, normalized)
			}
		}
		event.VisitRequestStringValues(normalizeSA)
		event.VisitResponseStringValues(normalizeSA)
	}

	if strings.Contains(event.URL(), "https://redis.googleapis.com") {
		event.VisitResponseStringValues(func(path string, value string) {
			if strings.HasSuffix(path, ".forwardingRule") {
				tokens := strings.Split(value, "/")
				if len(tokens) >= 2 && tokens[len(tokens)-2] == "forwardingRules" {
					// e.g. https://www.googleapis.com/compute/v1/projects/${projectId}/regions/us-central1/forwardingRules/sca-auto-fr-bed6...
					name := tokens[len(tokens)-1]
					if strings.HasPrefix(name, "sca-auto-fr-") || strings.HasPrefix(name, "ssc-auto-fr-") {
						if strings.HasSuffix(name, "-2") {
							replacements.ReplaceStringValue(name, "${forwardingRuleID}-2")
						} else {
							replacements.ReplaceStringValue(name, "${forwardingRuleID}")
						}
					}
				}
			}
		})
	}
}
