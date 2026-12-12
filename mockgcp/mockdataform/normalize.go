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

package mockdataform

import (
	"strings"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/mockgcpregistry"
)

var _ mockgcpregistry.SupportsNormalization = &MockService{}

func (s *MockService) ConfigureVisitor(url string, replacements mockgcpregistry.NormalizingVisitor) {
	if !strings.Contains(url, "dataform") {
		return
	}

	replacements.ReplacePath(".createTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".updateTime", mockgcpregistry.PlaceholderTimestamp)

	replacements.ReplacePath(".status.observedState.creatorIAMPrincipal", "user:user@example.com")
	replacements.ReplacePath(".creatorIamPrincipal", "user:user@example.com")
	replacements.ReplacePath(".response.creatorIamPrincipal", "user:user@example.com")

	// Strip the volatile and dynamic internalMetadata fields
	replacements.RemovePath(".internalMetadata")
	replacements.RemovePath(".response.internalMetadata")
	replacements.RemovePath(".teamFolders[].internalMetadata")
	replacements.RemovePath(".status.observedState.internalMetadata")
}

func (s *MockService) Previsit(event mockgcpregistry.Event, replacements mockgcpregistry.NormalizingVisitor) {
}
