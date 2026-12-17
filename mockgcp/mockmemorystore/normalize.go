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

package mockmemorystore

import (
	"fmt"
	"net"
	"strings"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/mockgcpregistry"
)

var _ mockgcpregistry.SupportsNormalization = &MockService{}

const (
	PlaceholderUID                = "11111111-1111-1111-1111-111111111111"
	PlaceholderMaintenanceVersion = "MEMORYSTORE_20260101_01_01"
)

func (s *MockService) ConfigureVisitor(url string, replacements mockgcpregistry.NormalizingVisitor) {
	if !strings.HasPrefix(url, "https://memorystore.googleapis.com") && !strings.HasPrefix(url, "https://memorystore.mtls.googleapis.com") {
		return
	}

	replacements.ReplacePath(".crossInstanceReplicationConfig.updateTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".expireTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".maintenancePolicy.createTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".maintenancePolicy.updateTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".response.crossInstanceReplicationConfig.updateTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".response.expireTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".response.maintenancePolicy.createTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".response.maintenancePolicy.updateTime", mockgcpregistry.PlaceholderTimestamp)

	replacements.ReplacePath(".crossInstanceReplicationConfig.membership.primaryInstance.uid", PlaceholderUID)
	replacements.ReplacePath(".crossInstanceReplicationConfig.membership.secondaryInstances[].uid", PlaceholderUID)
	replacements.ReplacePath(".response.crossInstanceReplicationConfig.membership.primaryInstance.uid", PlaceholderUID)
	replacements.ReplacePath(".response.crossInstanceReplicationConfig.membership.secondaryInstances[].uid", PlaceholderUID)

	replacements.ReplacePath(".crossInstanceReplicationConfig.primaryInstance.uid", PlaceholderUID)
	replacements.ReplacePath(".crossInstanceReplicationConfig.secondaryInstances[].uid", PlaceholderUID)
	replacements.ReplacePath(".response.crossInstanceReplicationConfig.primaryInstance.uid", PlaceholderUID)
	replacements.ReplacePath(".response.crossInstanceReplicationConfig.secondaryInstances[].uid", PlaceholderUID)

	replacements.ReplacePath(".status.observedState.crossInstanceReplicationConfig.updateTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".status.observedState.crossInstanceReplicationConfig.membership.primaryInstance.uid", PlaceholderUID)
	replacements.ReplacePath(".status.observedState.crossInstanceReplicationConfig.primaryInstance.uid", PlaceholderUID)
	replacements.ReplacePath(".status.observedState.crossInstanceReplicationConfig.membership.secondaryInstances[].uid", PlaceholderUID)
	replacements.ReplacePath(".status.observedState.crossInstanceReplicationConfig.secondaryInstances[].uid", PlaceholderUID)
	// Backups
	replacements.ReplacePath(".backupFiles[].createTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".backupFiles[].fileName", "fakefilename.rdb")
	replacements.ReplacePath(".response.backupFiles[].createTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".instanceUid", PlaceholderUID)
	replacements.ReplacePath(".encryptionInfo.lastUpdateTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".response.encryptionInfo.lastUpdateTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".status.observedState.encryptionInfo.lastUpdateTime", mockgcpregistry.PlaceholderTimestamp)

	// AuthTokens
	replacements.ReplacePath(".authTokens[].createTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".authTokens[].token", "00000000-0000-0000-0000-000000000001")
	replacements.ReplacePath(".token", "00000000-0000-0000-0000-000000000001")

	// Maintenance versions
	replacements.ReplacePath(".effectiveMaintenanceVersion", PlaceholderMaintenanceVersion)
	replacements.ReplacePath(".response.effectiveMaintenanceVersion", PlaceholderMaintenanceVersion)
	replacements.ReplacePath(".status.observedState.effectiveMaintenanceVersion", PlaceholderMaintenanceVersion)
	replacements.RemovePath(".availableMaintenanceVersions")
	replacements.RemovePath(".response.availableMaintenanceVersions")
	replacements.RemovePath(".status.observedState.availableMaintenanceVersions")

	// Sort connections slice to ensure deterministic comparison
	replacements.SortSlice(".endpoints[].connections")
	replacements.SortSlice(".response.endpoints[].connections")
	replacements.SortSlice(".status.observedState.endpoints[].connections")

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
		}
	}
	replacements.TransformObject("", transformKRMActiveZones)
}

func (s *MockService) Previsit(event mockgcpregistry.Event, replacements mockgcpregistry.NormalizingVisitor) {
	if strings.Contains(event.URL(), "https://memorystore.googleapis.com") || strings.HasPrefix(event.URL(), "https://memorystore.mtls.googleapis.com") {

		var responseObj struct {
			Endpoints []struct {
				Connections []struct {
					PscAutoConnection *struct {
						IPAddress         string `json:"ipAddress"`
						ServiceAttachment string `json:"serviceAttachment"`
					} `json:"pscAutoConnection"`
					PscConnection *struct {
						IPAddress         string `json:"ipAddress"`
						ServiceAttachment string `json:"serviceAttachment"`
					} `json:"pscConnection"`
				} `json:"connections"`
			} `json:"endpoints"`
			Response *struct {
				Endpoints []struct {
					Connections []struct {
						PscAutoConnection *struct {
							IPAddress         string `json:"ipAddress"`
							ServiceAttachment string `json:"serviceAttachment"`
						} `json:"pscAutoConnection"`
						PscConnection *struct {
							IPAddress         string `json:"ipAddress"`
							ServiceAttachment string `json:"serviceAttachment"`
						} `json:"pscConnection"`
					} `json:"connections"`
				} `json:"endpoints"`
			} `json:"response"`
		}
		if ok := event.ParseResponseInto(&responseObj); ok {
			endpoints := responseObj.Endpoints
			if responseObj.Response != nil && len(responseObj.Response.Endpoints) > 0 {
				endpoints = responseObj.Response.Endpoints
			}
			seenIPs := make(map[string]string)
			for _, ep := range endpoints {
				for _, conn := range ep.Connections {
					if conn.PscAutoConnection != nil {
						ip := conn.PscAutoConnection.IPAddress
						sa := conn.PscAutoConnection.ServiceAttachment
						if ip != "" && net.ParseIP(ip) != nil {
							target := "${ipAddress}"
							if strings.HasSuffix(sa, "-2") {
								target = "${ipAddress}-2"
							}
							if existing, ok := seenIPs[ip]; !ok {
								seenIPs[ip] = target
								replacements.ReplaceStringValue(ip, target)
							} else if existing != target {
								// Do not register conflicting replacement
							}
						}
					}
					if conn.PscConnection != nil {
						ip := conn.PscConnection.IPAddress
						if ip != "" && net.ParseIP(ip) != nil {
							target := "${ipAddress}"
							if existing, ok := seenIPs[ip]; !ok {
								seenIPs[ip] = target
								replacements.ReplaceStringValue(ip, target)
							} else if existing != target {
								// Do not register conflicting replacement
							}
						}
					}
				}
			}
		}

		event.VisitResponseStringValues(func(path string, value string) {
			switch path {
			case ".name":
				tokens := strings.Split(value, "/")

				if len(tokens) == 8 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "backupCollections" && tokens[6] == "backups" {
					replacements.ReplaceStringValue(tokens[5], "${backupCollectionID}")
					replacements.ReplaceStringValue(tokens[7], "${backup}")
				}

			default:
				if strings.HasSuffix(path, ".serviceAttachment") {
					tokens := strings.Split(value, "/")

					if len(tokens) == 6 && tokens[0] == "projects" && tokens[2] == "regions" && tokens[4] == "serviceAttachments" {
						replacements.ReplaceStringValue(tokens[1], "${pscProjectNumber}")
						if strings.HasSuffix(tokens[5], "-2") {
							replacements.ReplaceStringValue(tokens[5], "${pscServiceAttachment}-2")
						} else {
							replacements.ReplaceStringValue(tokens[5], "${pscServiceAttachment}")
						}
					}
				}
				if strings.HasSuffix(path, ".forwardingRule") {
					tokens := strings.Split(value, "/")
					if len(tokens) == 11 && tokens[9] == "forwardingRules" {
						// e.g. https://www.googleapis.com/compute/v1/projects/${projectId}/regions/us-central1/forwardingRules/sca-auto-fr-bed6...
						if strings.HasSuffix(tokens[10], "-2") {
							replacements.ReplaceStringValue(tokens[10], "${forwardingRule}-2")
						} else {
							replacements.ReplaceStringValue(tokens[10], "${forwardingRule}")
						}
					}
				}
				if strings.HasSuffix(path, ".pscConnectionId") {
					replacements.ReplaceStringValue(value, "${pscConnectionId}")
				}
			}
		})
	}
}
