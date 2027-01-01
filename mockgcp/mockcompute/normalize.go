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

package mockcompute

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/regions"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/mockgcpregistry"
	"k8s.io/klog/v2"
)

const PlaceholderFingerprint = "abcdef0123A="
const PlaceholderID = "1234567890"

var _ mockgcpregistry.SupportsNormalization = &MockService{}

func (s *MockService) ConfigureVisitor(url string, replacements mockgcpregistry.NormalizingVisitor) {
	if !strings.Contains(url, "compute.googleapis.com") && !strings.Contains(url, "/compute/") {
		return
	}

	replacements.TransformObject("", func(m map[string]any) {
		isComputeResource := func(obj map[string]any) bool {
			kind, _ := obj["kind"].(string)
			if strings.HasPrefix(kind, "compute#") {
				return true
			}
			if kind == "" {
				// GCE Address request body:
				if obj["address"] != nil && (obj["addressType"] != nil || obj["purpose"] != nil || obj["prefixLength"] != nil) {
					return true
				}
				// GCE Subnetwork request body:
				if obj["ipCidrRange"] != nil && (obj["network"] != nil || obj["privateIpGoogleAccess"] != nil) {
					return true
				}
				// GCE Disk request body:
				if (obj["sizeGb"] != nil && (obj["type"] != nil || obj["sourceImage"] != nil || obj["sourceDisk"] != nil || obj["replicaZones"] != nil)) || obj["sourceImage"] != nil || obj["sourceDisk"] != nil {
					return true
				}
				// GCE Image request body:
				if obj["sourceDisk"] != nil || obj["rawDisk"] != nil {
					return true
				}
				// GCE Instance request body:
				if obj["networkInterfaces"] != nil || obj["disks"] != nil || obj["machineType"] != nil {
					return true
				}
				// GCE Route request body:
				if obj["destRange"] != nil || obj["nextHopNetwork"] != nil {
					return true
				}
				// GCE BackendService request body:
				if obj["backends"] != nil || obj["healthChecks"] != nil || obj["loadBalancingScheme"] != nil {
					return true
				}
				// GCE ForwardingRule request body:
				if (obj["IPAddress"] != nil && (obj["loadBalancingScheme"] != nil || obj["IPProtocol"] != nil || obj["target"] != nil || obj["backendService"] != nil)) || (obj["loadBalancingScheme"] != nil && obj["IPProtocol"] != nil) {
					return true
				}
			}
			return false
		}

		if !isComputeResource(m) {
			return
		}

		cleanComputeResource := func(obj map[string]any) {
			// Remove platform-specific/volatile fields
			delete(obj, "enableConfidentialCompute")
			delete(obj, "locked")
			delete(obj, "multiWriter")
			delete(obj, "satisfiesPzi")
			delete(obj, "sizeGb")
			delete(obj, "recommendedSize")
			delete(obj, "resourceMetadata")
			delete(obj, "loadBalancer")
			delete(obj, "cpuPlatform")
			delete(obj, "lastStartTimestamp")
			delete(obj, "lastAttachTimestamp")

			if disks, ok := obj["disks"].([]any); ok {
				for _, d := range disks {
					if dMap, ok := d.(map[string]any); ok {
						delete(dMap, "lastAttachTimestamp")
					}
				}
			}
			if nics, ok := obj["networkInterfaces"].([]any); ok {
				for _, nic := range nics {
					if nicMap, ok := nic.(map[string]any); ok {
						if nicMap["fingerprint"] != nil {
							nicMap["fingerprint"] = PlaceholderFingerprint
						}
					}
				}
			}
			if props, ok := obj["properties"].(map[string]any); ok {
				if md, ok := props["metadata"].(map[string]any); ok {
					if md["fingerprint"] != nil {
						md["fingerprint"] = PlaceholderFingerprint
					}
				}
			}

			if obj["creationTimestamp"] != nil {
				obj["creationTimestamp"] = mockgcpregistry.PlaceholderTimestamp
			}
			if obj["updateTimestamp"] != nil {
				obj["updateTimestamp"] = mockgcpregistry.PlaceholderTimestamp
			}
			if obj["startTimestamp"] != nil {
				obj["startTimestamp"] = mockgcpregistry.PlaceholderTimestamp
			}
			if obj["expireTime"] != nil {
				obj["expireTime"] = mockgcpregistry.PlaceholderTimestamp
			}
			if rs, ok := obj["resourceStatus"].(map[string]any); ok {
				if rs["consistencyMembershipResolutionTime"] != nil {
					rs["consistencyMembershipResolutionTime"] = mockgcpregistry.PlaceholderTimestamp
				}
			}
			if obj["labelFingerprint"] != nil {
				obj["labelFingerprint"] = PlaceholderFingerprint
			}
			if obj["etag"] != nil {
				obj["etag"] = PlaceholderFingerprint
			}
			if obj["address"] != nil {
				obj["address"] = "8.8.8.8"
			}
			if obj["IPAddress"] != nil {
				obj["IPAddress"] = "8.8.8.8"
			}
			if obj["ipAddress"] != nil {
				obj["ipAddress"] = "8.8.8.8"
			}
			if obj["stateDetails"] != nil {
				obj["stateDetails"] = "[2024-04-01T12:34:56.123456Z]: Connected."
			}
			if obj["name"] == "default" {
				delete(obj, "peerings")
			}
			if peerings, ok := obj["peerings"].([]any); ok {
				for _, p := range peerings {
					if pMap, ok := p.(map[string]any); ok {
						if pMap["stateDetails"] != nil {
							pMap["stateDetails"] = "[2024-04-01T12:34:56.123456Z]: Connected."
						}
					}
				}
			}
			if vpnInterfaces, ok := obj["vpnInterfaces"].([]any); ok {
				for _, vi := range vpnInterfaces {
					if viMap, ok := vi.(map[string]any); ok {
						if viMap["ipAddress"] != nil {
							viMap["ipAddress"] = "8.8.8.8"
						}
					}
				}
			}
		}

		// Clean top-level
		cleanComputeResource(m)

		// Clean items slice if list
		if items, ok := m["items"].([]any); ok {
			for _, item := range items {
				if itemMap, ok := item.(map[string]any); ok {
					cleanComputeResource(itemMap)
				}
			}
		}

		// Handle aggregatedList (map of region/zone -> subnetwork/disk/instance list)
		if itemsMap, ok := m["items"].(map[string]any); ok {
			for _, val := range itemsMap {
				if regionMap, ok := val.(map[string]any); ok {
					for _, subList := range []string{"subnetworks", "disks", "instances", "addresses"} {
						if subSlice, ok := regionMap[subList].([]any); ok {
							for _, item := range subSlice {
								if itemMap, ok := item.(map[string]any); ok {
									cleanComputeResource(itemMap)
									if itemMap["fingerprint"] != nil {
										itemMap["fingerprint"] = PlaceholderFingerprint
									}
									if itemMap["id"] != nil {
										itemMap["id"] = PlaceholderID
									}
								}
							}
						}
					}
				}
			}
		}
	})

	replacements.SortSlice(".subnetworks")

	// Subnets
	for _, region := range regions.GetAllRegions(context.Background()) {
		prefix := fmt.Sprintf(".items.regions/%s.subnetworks[]", region.Name)
		replacements.ReplacePath(prefix+".creationTimestamp", mockgcpregistry.PlaceholderTimestamp)
		replacements.ReplacePath(prefix+".fingerprint", PlaceholderFingerprint)
		replacements.ReplacePath(prefix+".id", PlaceholderID)
	}

	// BackendService
	replacements.SortSlice(".backends")

	replacements.ReplacePath(".properties.metadata.fingerprint", PlaceholderFingerprint)

	// FutureReservation
	replacements.ReplacePath(".status.existingMatchingUsageInfo.timestamp", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".status.observedState.status.existingMatchingUsageInfo.timestamp", mockgcpregistry.PlaceholderTimestamp)

	// License
	replacements.ReplacePath(".licenseCode", int64(1234567890))
	replacements.ReplacePath(".status.observedState.licenseCode", int64(1234567890))

	// GlobalFrontendSettings nested operation response
	if strings.Contains(url, "/globalFrontendSettings") {
		replacements.TransformObject(".operation", func(m map[string]any) {
			if m["kind"] == "compute#operation" {
				m["insertTime"] = mockgcpregistry.PlaceholderTimestamp
				m["startTime"] = mockgcpregistry.PlaceholderTimestamp
				m["id"] = "000000000000000000000"
				m["user"] = "user@example.com"
			}
		})
	}

	transformComputeResources := func(m map[string]any) {
		if m["kind"] == "compute#urlMap" {
			delete(m, "status")
		}
		if m["kind"] == "compute#securityPolicy" {
			delete(m, "selfLinkWithId")
			if rules, ok := m["rules"].([]any); ok {
				for _, r := range rules {
					if ruleMap, ok := r.(map[string]any); ok {
						delete(ruleMap, "ruleNumber")
					}
				}
			}
		}
		if m["kind"] == "compute#router" {
			if nats, ok := m["nats"].([]any); ok {
				for _, natAny := range nats {
					if nat, ok := natAny.(map[string]any); ok {
						if subnetworks, ok := nat["subnetworks"].([]any); ok {
							for _, subnetworkAny := range subnetworks {
								if subnetwork, ok := subnetworkAny.(map[string]any); ok {
									if name, ok := subnetwork["name"].(string); ok {
										subnetwork["name"] = toRelativePath(name)
									}
								}
							}
						}
						if rules, ok := nat["rules"].([]any); ok {
							for _, ruleAny := range rules {
								if rule, ok := ruleAny.(map[string]any); ok {
									if action, ok := rule["action"].(map[string]any); ok {
										if activeRanges, ok := action["sourceNatActiveRanges"].([]any); ok {
											for i, r := range activeRanges {
												if s, ok := r.(string); ok {
													activeRanges[i] = toRelativePath(s)
												}
											}
										}
										if drainRanges, ok := action["sourceNatDrainRanges"].([]any); ok {
											for i, r := range drainRanges {
												if s, ok := r.(string); ok {
													drainRanges[i] = toRelativePath(s)
												}
											}
										}
									}
								}
							}
						}
					}
				}
			}
		}
	}

	replacements.TransformObject("", transformComputeResources)
	replacements.TransformObject(".items[]", transformComputeResources)
	replacements.TransformObject(".response", transformComputeResources)

	// Route and Operation
	replacements.TransformObject("", func(m map[string]any) {
		if m["kind"] == "compute#route" {
			delete(m, "description")
			delete(m, "warnings")
		}
		if m["kind"] == "compute#operation" {
			delete(m, "warnings")
		}
	})
}

func (s *MockService) Previsit(event mockgcpregistry.Event, replacements mockgcpregistry.NormalizingVisitor) {
	if !isComputeAPI(event) {
		return

	}
	kind := ""
	event.VisitResponseStringValues(func(path string, value string) {
		if path == ".kind" {
			kind = value
		}
	})

	if isGetOperation(event) {
		targetLink := ""
		targetId := ""

		event.VisitResponseStringValues(func(path string, value string) {
			switch path {
			case ".targetLink":
				targetLink = value
			case ".targetId":
				targetId = value
			}
		})

		if targetLink != "" && targetId != "" {
			tokens := strings.Split(targetLink, "/")
			n := len(tokens)
			if n >= 2 {
				kind := tokens[n-2]

				placeholder := "${" + strings.TrimSuffix(kind, "s") + "ID}"
				if strings.HasSuffix(kind, "ies") {
					placeholder = "${" + strings.TrimSuffix(kind, "ies") + "yID}"
				}
				switch kind {
				case "addresses":
					placeholder = "${addressID}"
				case "projects":
					placeholder = "${projectNumber}"
				}

				namePlaceholder := placeholder
				switch kind {
				case "routes":
					namePlaceholder = "${routeName}"
				case "projects":
					namePlaceholder = "${projectId}"
				}

				// We _should_ differentiate between ID and number.
				// But this causes too many diffs right now.

				klog.Infof("targetLink=%q, targetId=%q, placeholder=%q, kind=%q, namePlaceholder=%q", targetLink, targetId, placeholder, kind, namePlaceholder)

				replacements.ReplaceStringValue(targetId, placeholder)

				if v := tokens[n-1]; v == "default" || v == "instanceSettings" || v == "snapshotSettings" {
					// Don't replace singleton resources or "default" (used for both subnetwork and network)
					// We could instead do something like this:  replacements.ReplaceStringValue(kind + "/" + v, kind + "/" + placeholder)
				} else if strings.HasPrefix(v, "computeaddress-1a-") || strings.HasPrefix(v, "computeaddress-1b-") || strings.HasPrefix(v, "computeaddress-2a-") || strings.HasPrefix(v, "computeaddress-2b-") || strings.HasPrefix(v, "computeforwardingrule-1a-") || strings.HasPrefix(v, "computeforwardingrule-1b-") || strings.HasPrefix(v, "computeforwardingrule-2a-") || strings.HasPrefix(v, "computeforwardingrule-2b-") || strings.HasPrefix(v, "computenetworkattachment-1-") || strings.HasPrefix(v, "computenetworkattachment-2-") {
					// Keep numbered address, forwardingRule, and networkAttachment names to distinguish multiple dependencies, do not normalize them to ${addressID}, ${forwardingRuleID}, or ${networkAttachmentID}
				} else {
					replacements.ReplaceStringValue(v, namePlaceholder)
				}
			}
		}
	}

	if event.Method() == "POST" && strings.Contains(event.URL(), "/addresses") {
		name := ""
		hasExplicitAddress := false
		event.VisitRequestStringValues(func(path string, value string) {
			if path == ".name" {
				name = value
			}
			if path == ".address" && value != "" {
				hasExplicitAddress = true
			}
		})
		if name != "" && !hasExplicitAddress {
			if s.dynamicAddresses == nil {
				s.dynamicAddresses = make(map[string]bool)
			}
			s.dynamicAddresses[name] = true
		}
	}

	if kind == "compute#routeList" {
		// Sort the items list, because otherwise the order is by name, and the name includes an unpredictable hash.
		replacements.SortSliceBy(".items", "destRange")
	}

	event.VisitResponseStringValues(func(path string, value string) {
		switch path {
		case ".name", ".items[].name":
			switch kind {
			case "compute#route", "compute#routeList":
				replacements.ReplaceStringValue(value, "${routeName}")
			}
		case ".id", ".items[].id":
			switch kind {
			case "compute#route", "compute#routeList":
				replacements.ReplaceStringValue(value, "${routeID}")
			}
		}
	})

	// Normalize dynamically allocated compute#address IPs (e.g. VPC_PEERING / prefixLength or POST without address).
	if kind == "compute#address" {
		var name, address string
		var isDynamic bool
		event.VisitResponseStringValues(func(path string, value string) {
			switch path {
			case ".name":
				name = value
			case ".address":
				address = value
			case ".purpose":
				if value == "VPC_PEERING" {
					isDynamic = true
				}
			}
		})
		if name != "" && s.dynamicAddresses != nil && s.dynamicAddresses[name] {
			isDynamic = true
		}
		if isDynamic && address != "" && address != "8.8.8.8" {
			replacements.ReplaceStringValue(address, "8.8.8.8")
		}
	}

}

// isGetOperation returns true if this is an operation poll request
func isGetOperation(event mockgcpregistry.Event) bool {
	u := event.URL()
	// A normal GET poll
	if event.Method() == "GET" && strings.Contains(u, "/operations/") {
		return true
	}
	// A call to the /wait endpoint
	if event.Method() == "POST" && strings.Contains(u, "/operations/") && strings.Contains(u, "/wait") {
		return true
	}
	// A GRPC call
	if u == "/google.longrunning.Operations/GetOperation" {
		return true
	}
	return false
}

// isComputeAPI returns true if this is a compute URL
func isComputeAPI(event mockgcpregistry.Event) bool {
	u, err := url.Parse(event.URL())
	if err != nil {
		klog.Fatalf("cannot parse URL %q", event.URL())
	}
	switch u.Host {
	case "compute.googleapis.com":
		return true
	case "www.googleapis.com":
		return strings.Contains(u.Path, "/compute/")
	}
	return false
}

func toRelativePath(uri string) string {
	uri = strings.TrimPrefix(uri, "https://www.googleapis.com/compute/beta/")
	uri = strings.TrimPrefix(uri, "https://www.googleapis.com/compute/v1/")
	uri = strings.TrimPrefix(uri, "https://www.googleapis.com/compute/alpha/")
	return uri
}
