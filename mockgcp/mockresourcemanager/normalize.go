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

package mockresourcemanager

import (
	"net/url"
	"strings"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/mockgcpregistry"
	"k8s.io/klog/v2"
)

var _ mockgcpregistry.SupportsNormalization = &MockService{}

func (s *MockService) ConfigureVisitor(url string, replacements mockgcpregistry.NormalizingVisitor) {
	if !strings.Contains(url, "cloudresourcemanager.googleapis.com") {
		return
	}

	// Normalization for TagKeys and TagValues
	replacements.ReplacePath(".createTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".updateTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".etag", "abcdef0123A=")

	replacements.ReplacePath(".response.createTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".response.updateTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".response.etag", "abcdef0123A=")

	replacements.ReplacePath(".tagKeys[].createTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".tagKeys[].updateTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".tagKeys[].etag", "abcdef0123A=")

	replacements.ReplacePath(".tagValues[].createTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".tagValues[].updateTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".tagValues[].etag", "abcdef0123A=")

	replacements.ReplacePath(".response.tagKeys[].createTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".response.tagKeys[].updateTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".response.tagKeys[].etag", "abcdef0123A=")

	replacements.ReplacePath(".response.tagValues[].createTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".response.tagValues[].updateTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".response.tagValues[].etag", "abcdef0123A=")

	replacements.ReplacePath(".tagHolds[].createTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".response.tagHolds[].createTime", mockgcpregistry.PlaceholderTimestamp)

	if strings.Contains(url, ":getIamPolicy") || strings.Contains(url, ":setIamPolicy") {
		replacements.ReplacePath(".policy.etag", "abcdef0123A=")
		if strings.Contains(url, "/v1/projects/") {
			replacements.TransformObject("", func(m map[string]any) {
				policy := m
				if p, ok := m["policy"].(map[string]any); ok {
					policy = p
				}
				if bindingsRaw, ok := policy["bindings"].([]any); ok {
					var keptBindings []any
					for _, bRaw := range bindingsRaw {
						b, ok := bRaw.(map[string]any)
						if !ok {
							continue
						}
						role, _ := b["role"].(string)
						membersRaw, ok := b["members"].([]any)
						if !ok {
							continue
						}
						var keptMembers []any
						for _, mRaw := range membersRaw {
							member, ok := mRaw.(string)
							if !ok {
								continue
							}
							// Strip real user and group identities
							if strings.HasPrefix(member, "user:") || strings.HasPrefix(member, "group:") {
								continue
							}
							// Strip shared test runner service accounts
							if strings.HasPrefix(member, "serviceAccount:overseer-kcc-tester@") {
								continue
							}
							// Filter out baseline bindings that existed on the shared project before the test
							if s.baselineBindings != nil && s.baselineBindings[role+":"+member] {
								continue
							}
							keptMembers = append(keptMembers, member)
						}
						if len(keptMembers) > 0 {
							b["members"] = keptMembers
							keptBindings = append(keptBindings, b)
						}
					}
					if len(keptBindings) > 0 {
						policy["bindings"] = keptBindings
					} else {
						delete(policy, "bindings")
					}
				}
			})
		}
	}
}

func (s *MockService) Previsit(event mockgcpregistry.Event, replacements mockgcpregistry.NormalizingVisitor) {
	if !isCloudResourceManagerAPI(event) {
		return
	}

	u := event.URL()
	if strings.Contains(u, "/v1/projects/") {
		if strings.Contains(u, ":setIamPolicy") {
			s.seenSetIamPolicy = true
		} else if strings.Contains(u, ":getIamPolicy") && !s.seenSetIamPolicy {
			var resp struct {
				Bindings []struct {
					Role    string   `json:"role"`
					Members []string `json:"members"`
				} `json:"bindings"`
			}
			if event.ParseResponseInto(&resp) {
				if s.baselineBindings == nil {
					s.baselineBindings = make(map[string]bool)
				}
				for _, b := range resp.Bindings {
					for _, m := range b.Members {
						s.baselineBindings[b.Role+":"+m] = true
					}
				}
			}
		}
	}

	name := ""
	event.VisitResponseStringValues(func(path string, value string) {
		if path == ".name" || path == ".response.name" {
			name = value
		}
		if path == ".name" || path == ".response.name" || path == ".tagHolds[].name" || path == ".response.tagHolds[].name" {
			tokens := strings.Split(value, "/")
			if len(tokens) == 4 && tokens[0] == "tagValues" && tokens[2] == "tagHolds" {
				replacements.ReplaceStringValue(tokens[3], "${tagHoldID}")
			}
		}
		if path == ".projectNumber" {
			replacements.ReplaceStringValue(value, "${projectNumber}")
		}
	})

	if strings.HasPrefix(name, "folders/") {
		tokens := strings.Split(name, "/")
		if len(tokens) == 2 {
			replacements.ReplaceStringValue(tokens[1], "${folderID}")
		}
	}

	tokens := strings.Split(name, "/")
	if len(tokens) == 2 && tokens[0] == "tagKeys" {
		if tokens[1] == "namespaced" {
			// This is actually a search operation: https://cloud.google.com/resource-manager/reference/rest/v3/tagKeys/getNamespaced
		} else {
			replacements.ReplaceStringValue(tokens[1], "${tagKeyID}")
		}
	}
	if len(tokens) == 2 && tokens[0] == "tagValues" {
		if tokens[1] == "namespaced" {
			// This is actually a search operation: https://cloud.google.com/resource-manager/reference/rest/v3/tagValues/getNamespaced
		} else {
			replacements.ReplaceStringValue(tokens[1], "${tagValueID}")
		}
	}
	if len(tokens) == 2 && tokens[0] == "tagBindings" {
		replacements.ReplaceStringValue(tokens[1], "${tagBindingID}")
	}
}

// isCloudResourceManagerAPI returns true if this is a cloud resource manager URL
func isCloudResourceManagerAPI(event mockgcpregistry.Event) bool {
	u, err := url.Parse(event.URL())
	if err != nil {
		klog.Fatalf("cannot parse URL %q", event.URL())
	}
	switch u.Host {
	case "cloudresourcemanager.googleapis.com":
		return true
	}
	return false
}
