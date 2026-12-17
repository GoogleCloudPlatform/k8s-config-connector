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

package mockbigquerybiglake

import (
	"regexp"
	"strings"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/mockgcpregistry"
)

var _ mockgcpregistry.SupportsNormalization = &MockService{}

var saRegex = regexp.MustCompile(`blirc-[^@]+@gcp-sa-biglakerestcatalog\.iam\.gserviceaccount\.com`)

func (s *MockService) ConfigureVisitor(url string, replacements mockgcpregistry.NormalizingVisitor) {
	if !strings.Contains(url, "biglake") {
		return
	}

	replacements.ReplacePath(".createTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".updateTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".deleteTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".create-time", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".update-time", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".delete-time", mockgcpregistry.PlaceholderTimestamp)
}

func (s *MockService) Previsit(event mockgcpregistry.Event, replacements mockgcpregistry.NormalizingVisitor) {
	if !strings.Contains(event.URL(), "biglake") {
		return
	}

	event.VisitResponseStringValues(func(path string, value string) {
		for _, match := range saRegex.FindAllString(value, -1) {
			if match != "blirc-${projectNumber}-00000000@gcp-sa-biglakerestcatalog.iam.gserviceaccount.com" {
				replacements.ReplaceStringValue(match, "blirc-${projectNumber}-00000000@gcp-sa-biglakerestcatalog.iam.gserviceaccount.com")
			}
		}
		if strings.HasSuffix(path, "biglake-service-account-id") ||
			strings.HasSuffix(path, "biglake-service-account-unique-id") ||
			strings.HasSuffix(path, "biglakeServiceAccountUniqueID") ||
			strings.HasSuffix(path, "biglakeServiceAccountUniqueId") {
			if value != "" && value != "111111111111111111111" {
				replacements.ReplaceStringValue(value, "111111111111111111111")
			}
		}
	})
}
