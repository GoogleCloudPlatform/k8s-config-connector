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

package mockdatacatalog

import (
	"net/url"
	"strings"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/mockgcpregistry"
)

var _ mockgcpregistry.SupportsNormalization = &MockService{}

func (s *MockService) ConfigureVisitor(url string, replacements mockgcpregistry.NormalizingVisitor) {
	if !strings.Contains(url, "datacatalog.googleapis.com") {
		return
	}

	replacements.ReplacePath(".createTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".updateTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".taxonomyTimestamps.createTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".taxonomyTimestamps.updateTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".etag", "abcdef0123A=")

	if strings.Contains(url, ":getIamPolicy") || strings.Contains(url, ":setIamPolicy") {
		replacements.ReplacePath(".policy.etag", "abcdef0123A=")
	}
}

func (s *MockService) Previsit(event mockgcpregistry.Event, replacements mockgcpregistry.NormalizingVisitor) {
	if !isDataCatalogAPI(event) {
		return
	}

	event.VisitResponseStringValues(func(path string, value string) {
		if path == ".name" {
			// projects/{project}/locations/{location}/taxonomies/{taxonomy}
			// projects/{project}/locations/{location}/taxonomies/{taxonomy}/policyTags/{policyTag}
			tokens := strings.Split(value, "/")
			if len(tokens) >= 6 && tokens[4] == "taxonomies" {
				replacements.ReplaceStringValue(tokens[5], "${taxonomyID}")
			}
			if len(tokens) >= 8 && tokens[6] == "policyTags" {
				replacements.ReplaceStringValue(tokens[7], "${policyTagID}")
			}
		}
	})
}

func isDataCatalogAPI(event mockgcpregistry.Event) bool {
	u, err := url.Parse(event.URL())
	if err != nil {
		return false
	}
	return u.Host == "datacatalog.googleapis.com"
}
