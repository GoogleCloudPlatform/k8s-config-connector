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

package mockgkehub

import (
	"strings"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/mockgcpregistry"
)

var _ mockgcpregistry.SupportsNormalization = &MockService{}

const (
	placeholderExternalID = "c772f869-1d6c-4d50-a92e-816c48322246"
)

func (s *MockService) ConfigureVisitor(url string, replacements mockgcpregistry.NormalizingVisitor) {
	if !strings.Contains(url, "gkehub.googleapis.com") {
		return
	}
	replacements.ReplacePath(".endpoint.kubernetesMetadata.updateTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".response.endpoint.kubernetesMetadata.updateTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".externalId", placeholderExternalID)
	replacements.ReplacePath(".response.externalId", placeholderExternalID)
}

func (s *MockService) Previsit(event mockgcpregistry.Event, replacements mockgcpregistry.NormalizingVisitor) {
}
