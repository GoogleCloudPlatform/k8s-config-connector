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

package mockalloydb

import (
	"strings"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/mockgcpregistry"
)

var _ mockgcpregistry.SupportsNormalization = &MockService{}

const (
	placeholderClusterUID = "11111111-1111-1111-1111-111111111111"
	placeholderSizeBytes  = "12345678"
)

func (s *MockService) ConfigureVisitor(url string, replacements mockgcpregistry.NormalizingVisitor) {
	if !strings.Contains(url, "alloydb.googleapis.com") {
		return
	}
	replacements.ReplacePath(".continuousBackupInfo.enabledTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".response.continuousBackupInfo.enabledTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".createCompletionTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".response.createCompletionTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".ipAddress", "10.1.2.3")
	replacements.ReplacePath(".response.ipAddress", "10.1.2.3")
	replacements.ReplacePath(".primary.createTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".primary.generateTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".backupSource.backupUid", "1a1a1a-222b-3cc3-d444-e555ee555555")
	replacements.ReplacePath(".response.backupSource.backupUid", "1a1a1a-222b-3cc3-d444-e555ee555555")
	replacements.ReplacePath(".serviceAccountEmail", "c-${projectNumber}-12345678@gcp-sa-alloydb.iam.gserviceaccount.com")
	replacements.ReplacePath(".response.serviceAccountEmail", "c-${projectNumber}-12345678@gcp-sa-alloydb.iam.gserviceaccount.com")

	replacements.ReplacePath(".clusterUid", placeholderClusterUID)
	replacements.ReplacePath(".response.clusterUid", placeholderClusterUID)
	replacements.ReplacePath(".createCompletionTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".response.createCompletionTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".expiryTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".response.expiryTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".sizeBytes", placeholderSizeBytes)
	replacements.ReplacePath(".response.sizeBytes", placeholderSizeBytes)
}

func (s *MockService) Previsit(event mockgcpregistry.Event, replacements mockgcpregistry.NormalizingVisitor) {
}
