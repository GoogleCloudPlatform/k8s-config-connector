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

package mockspanner

import (
	"strings"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/mockgcpregistry"
)

var _ mockgcpregistry.SupportsNormalization = &MockService{}

func isSpannerAPI(url string) bool {
	return strings.Contains(url, "spanner.googleapis.com") || strings.Contains(url, "google.spanner.")
}

func (s *MockService) ConfigureVisitor(url string, replacements mockgcpregistry.NormalizingVisitor) {
	if !isSpannerAPI(url) {
		return
	}
	replacements.ReplacePath(".metadata.startTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".metadata.endTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".metadata.instancePartition.createTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".metadata.instancePartition.updateTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".versionTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".oldestVersionTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".maxExpireTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".response.versionTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".response.oldestVersionTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".response.maxExpireTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".backup.versionTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.RemovePath(".resourceLocation")
	replacements.RemovePath(".metadata.instance.resourceLocation")
	replacements.RemovePath(".response.resourceLocation")
}

func (s *MockService) Previsit(event mockgcpregistry.Event, replacements mockgcpregistry.NormalizingVisitor) {
}
