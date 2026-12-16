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

package mockdataproc

import (
	"regexp"
	"strings"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/mockgcpregistry"
)

var (
	_ mockgcpregistry.SupportsNormalization = &MockService{}

	stagingBucketRegex = regexp.MustCompile(`gs://dataproc-staging-[a-z0-9-]+-(?:[0-9]+|\$\{projectNumber\})-([a-z0-9]{8})/`)
)

func isDataprocAPI(url string) bool {
	return strings.Contains(url, "dataproc.googleapis.com") || strings.Contains(url, "google.cloud.dataproc.")
}

func (s *MockService) ConfigureVisitor(url string, replacements mockgcpregistry.NormalizingVisitor) {
	if !isDataprocAPI(url) {
		return
	}

	// Cluster
	replacements.ReplacePath(".status.stateStartTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".response.status.stateStartTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".clusters[].status.stateStartTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".metadata.status.stateStartTime", mockgcpregistry.PlaceholderTimestamp)

	replacements.ReplacePath(".statusHistory[].stateStartTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".response.statusHistory[].stateStartTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".clusters[].statusHistory[].stateStartTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".metadata.statusHistory[].stateStartTime", mockgcpregistry.PlaceholderTimestamp)

	// Volatile fields in cluster
	replacements.ReplacePath(".labels.goog-dataproc-cluster-create-timestamp", "1234567890")
	replacements.ReplacePath(".response.labels.goog-dataproc-cluster-create-timestamp", "1234567890")
	replacements.ReplacePath(".clusters[].labels.goog-dataproc-cluster-create-timestamp", "1234567890")
	replacements.ReplacePath(".metadata.labels.goog-dataproc-cluster-create-timestamp", "1234567890")

	for _, p := range []string{
		".config.masterConfig.instanceReferences[].instanceId",
		".config.workerConfig.instanceReferences[].instanceId",
		".config.secondaryWorkerConfig.instanceReferences[].instanceId",
		".response.config.masterConfig.instanceReferences[].instanceId",
		".response.config.workerConfig.instanceReferences[].instanceId",
		".response.config.secondaryWorkerConfig.instanceReferences[].instanceId",
		".clusters[].config.masterConfig.instanceReferences[].instanceId",
		".clusters[].config.workerConfig.instanceReferences[].instanceId",
		".clusters[].config.secondaryWorkerConfig.instanceReferences[].instanceId",
	} {
		replacements.ReplacePath(p, "1234567890123456789")
	}

	normalizeRM := func(m map[string]any) {
		if rm, ok := m["resourceManagerTags"].(map[string]any); ok && len(rm) > 0 {
			normalized := make(map[string]any, len(rm))
			for k, v := range rm {
				newK := k
				if strings.HasPrefix(k, "tagKeys/") {
					newK = "tagKeys/${tagKeyID}"
				}
				newV := v
				if s, ok := v.(string); ok && strings.HasPrefix(s, "tagValues/") {
					newV = "tagValues/${tagValueID}"
				}
				normalized[newK] = newV
			}
			m["resourceManagerTags"] = normalized
		}
	}
	replacements.TransformObject(".config.gceClusterConfig", normalizeRM)
	replacements.TransformObject(".response.config.gceClusterConfig", normalizeRM)
	replacements.TransformObject(".clusters[].config.gceClusterConfig", normalizeRM)

	replacements.ReplacePath(".config.gceClusterConfig.resourceManagerTags", map[string]any{
		"tagKeys/${tagKeyID}": "tagValues/${tagValueID}",
	})
	replacements.ReplacePath(".response.config.gceClusterConfig.resourceManagerTags", map[string]any{
		"tagKeys/${tagKeyID}": "tagValues/${tagValueID}",
	})
	replacements.ReplacePath(".clusters[].config.gceClusterConfig.resourceManagerTags", map[string]any{
		"tagKeys/${tagKeyID}": "tagValues/${tagValueID}",
	})

	// Job
	replacements.ReplacePath(".statusHistory[].stateStartTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".status.stateStartTime", mockgcpregistry.PlaceholderTimestamp)

	// Session
	if strings.Contains(url, "/sessions") {
		replacements.ReplacePath(".runtimeConfig.version", "2.2.0")
		replacements.ReplacePath(".response.runtimeConfig.version", "2.2.0")
		replacements.ReplacePath(".runtimeInfo.version", "2.2.0")
		replacements.ReplacePath(".response.runtimeInfo.version", "2.2.0")
		replacements.ReplacePath(".sessions[].runtimeConfig.version", "2.2.0")
		replacements.ReplacePath(".sessions[].runtimeInfo.version", "2.2.0")
		replacements.ReplacePath(".spec.runtimeConfig.version", "2.2.0")
		replacements.ReplacePath(".status.observedState.runtimeInfo.version", "2.2.0")
		replacements.ReplacePath(".status.runtimeInfo.version", "2.2.0")
	}

	// Batch
	replacements.RemovePath(".cohortInfo")
	replacements.RemovePath(".response.cohortInfo")
	replacements.RemovePath(".runtimeInfo.cohortInfo")
	replacements.RemovePath(".response.runtimeInfo.cohortInfo")
	replacements.RemovePath(".runtimeInfo.propertiesInfo")
	replacements.RemovePath(".response.runtimeInfo.propertiesInfo")

	// metrics are volatile and more "data plane"
	for _, metric := range []string{
		"dfs-capacity-present",
		"dfs-capacity-remaining",
		"dfs-capacity-total",
		"dfs-capacity-used"} {

		replacements.ReplacePath(".metrics.hdfsMetrics."+metric, 12345)
		replacements.ReplacePath(".response.metrics.hdfsMetrics."+metric, 12345)
		replacements.ReplacePath(".clusters[].metrics.hdfsMetrics."+metric, 12345)
	}
}

func (s *MockService) Previsit(event mockgcpregistry.Event, replacements mockgcpregistry.NormalizingVisitor) {
	if !strings.Contains(event.URL(), "dataproc.googleapis.com") {
		return
	}

	isSession := strings.Contains(event.URL(), "/sessions")
	if !isSession {
		event.VisitResponseStringValues(func(path string, value string) {
			if strings.Contains(value, "/sessions/") || strings.Contains(value, ".Session") {
				isSession = true
			}
		})
	}

	if isSession {
		var sessionUUID string
		event.VisitResponseStringValues(func(path string, value string) {
			if strings.HasSuffix(path, "sessionUuid") || (strings.HasSuffix(path, ".uuid") && !strings.Contains(value, "/")) {
				if value != "" && value != "00000000-0000-0000-0000-000000000001" {
					sessionUUID = value
				}
			}
		})
		if sessionUUID != "" {
			replacements.ReplaceStringValue(sessionUUID, "00000000-0000-0000-0000-000000000001")
		}
		return
	}

	// Let's find any UUID-like string in the response and register a replacement for it!
	uuidRegex := regexp.MustCompile(`[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`)

	// For non-batch events (e.g. cluster operations), normalize operation IDs to 00000000-0000-0000-0000-000000000001
	isBatch := strings.Contains(event.URL(), "/batches")
	if !isBatch {
		event.VisitResponseStringValues(func(path string, value string) {
			if strings.Contains(value, "/batches/") || strings.Contains(value, ".Batch") {
				isBatch = true
			}
		})
	}

	if isBatch {
		event.VisitResponseStringValues(func(path string, value string) {
			if path == ".creator" || path == ".response.creator" {
				replacements.ReplaceStringValue(value, "${creatorID}")
			}
		})
	}

	if !isBatch {
		opIDRegex := regexp.MustCompile(`operation-\d+-[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`)
		event.VisitResponseStringValues(func(path string, value string) {
			for _, match := range opIDRegex.FindAllString(value, -1) {
				replacements.ReplaceStringValue(match, "00000000-0000-0000-0000-000000000001")
			}
		})
	}

	// First find the cluster UUID if present in any of the clusterUuid fields
	var clusterUUID string
	event.VisitResponseStringValues(func(path string, value string) {
		if strings.HasSuffix(path, "clusterUuid") {
			clusterUUID = value
		}
	})

	// If cluster UUID is found, replace it with ${dataStoreClusterUUID} globally
	if clusterUUID != "" {
		replacements.ReplaceStringValue(clusterUUID, "${dataStoreClusterUUID}")
	}

	// Find operation IDs if present and skip them from uuid replacement so httplog can normalize to ${operationID}
	var opIDs []string
	event.VisitResponseStringValues(func(path string, value string) {
		if strings.Contains(value, "/operations/") {
			tokens := strings.Split(value, "/operations/")
			if len(tokens) == 2 && tokens[1] != "" {
				opIDs = append(opIDs, tokens[1])
			}
		}
	})

	event.VisitResponseStringValues(func(path string, value string) {
		if match := stagingBucketRegex.FindStringSubmatch(value); len(match) == 2 {
			replacements.ReplaceStringValue(match[1], "12345678")
		}
	})

	event.VisitResponseStringValues(func(path string, value string) {
		for _, match := range uuidRegex.FindAllString(value, -1) {
			// Skip the cluster UUID since it is already mapped to ${dataStoreClusterUUID}
			if match == clusterUUID {
				continue
			}
			isOpID := false
			for _, opID := range opIDs {
				if match == opID || strings.Contains(opID, match) {
					isOpID = true
					break
				}
			}
			if isOpID {
				continue
			}
			replacements.ReplaceStringValue(match, "00000000-0000-0000-0000-000000000001")
		}
	})

	event.VisitResponseStringValues(func(path string, value string) {
		switch path {
		case ".config.configBucket":
			replacements.ReplaceStringValue(value, "${dataStoreConfigBucketPath}")
		case ".config.tempBucket":
			replacements.ReplaceStringValue(value, "${dataStoreTempBucketPath}")
		}
		if strings.HasSuffix(path, "goog-dataproc-cluster-create-timestamp") {
			if value != "" && value != "1234567890" {
				replacements.ReplaceStringValue(value, "1234567890")
			}
		}
		if strings.HasSuffix(path, "instanceReferences[].instanceId") {
			if value != "" && value != "1234567890123456789" {
				replacements.ReplaceStringValue(value, "1234567890123456789")
			}
		}
		if strings.Contains(path, "resourceManagerTags") {
			parts := strings.Split(path, "/")
			if len(parts) >= 2 {
				tagKeyID := parts[len(parts)-1]
				if tagKeyID != "" && tagKeyID != "${tagKeyID}" {
					replacements.ReplaceStringValue(tagKeyID, "${tagKeyID}")
				}
			}
			valParts := strings.Split(value, "/")
			if len(valParts) >= 2 {
				tagValueID := valParts[len(valParts)-1]
				if tagValueID != "" && tagValueID != "${tagValueID}" {
					replacements.ReplaceStringValue(tagValueID, "${tagValueID}")
				}
			}
		}
	})
}
