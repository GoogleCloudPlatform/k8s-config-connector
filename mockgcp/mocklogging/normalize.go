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

package mocklogging

import (
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/mockgcpregistry"
)

var _ mockgcpregistry.SupportsNormalization = &MockService{}

func (s *MockService) ConfigureVisitor(url string, replacements mockgcpregistry.NormalizingVisitor) {
	// Bucket
	replacements.ReplacePath(".buckets[].createTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".buckets[].updateTime", mockgcpregistry.PlaceholderTimestamp)

	// LogMetric
	replacements.RemovePath(".resourceName")

	// LogScope
	replacements.ReplacePath(".createTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".updateTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".logScopes[].createTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".logScopes[].updateTime", mockgcpregistry.PlaceholderTimestamp)

	// Settings
	// loggingServiceAccountId is returned by real GCP in JSON but not in the google.logging.v2.Settings protobuf
	replacements.RemovePath(".loggingServiceAccountId")
	replacements.RemovePath(".response.loggingServiceAccountId")
}

func (s *MockService) Previsit(event mockgcpregistry.Event, replacements mockgcpregistry.NormalizingVisitor) {
}
