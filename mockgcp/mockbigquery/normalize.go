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

package mockbigquery

import (
	"strings"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/mockgcpregistry"
)

var _ mockgcpregistry.SupportsNormalization = &MockService{}

func (s *MockService) ConfigureVisitor(url string, replacements mockgcpregistry.NormalizingVisitor) {
	// BigQuery Dataset Replica KRM ObservedState timestamps.
	replacements.ReplacePath(".status.observedState.replicas[].creationTime", mockgcpregistry.PlaceholderTime)
	replacements.ReplacePath(".status.observedState.replicas[].backfillCompletionTime", mockgcpregistry.PlaceholderTime)
	replacements.ReplacePath(".status.observedState.replicas[].primaryAssignmentTime", mockgcpregistry.PlaceholderTime)
	replacements.ReplacePath(".status.observedState.replicas[].primaryAssignmentCompletionTime", mockgcpregistry.PlaceholderTime)
	replacements.ReplacePath(".spec.replicas[].creationTime", mockgcpregistry.PlaceholderTime)
	replacements.ReplacePath(".spec.replicas[].backfillCompletionTime", mockgcpregistry.PlaceholderTime)
	replacements.ReplacePath(".spec.replicas[].primaryAssignmentTime", mockgcpregistry.PlaceholderTime)
	replacements.ReplacePath(".spec.replicas[].primaryAssignmentCompletionTime", mockgcpregistry.PlaceholderTime)

	if !strings.Contains(url, "bigquery.googleapis.com") {
		return
	}
	replacements.ReplacePath(".policyMember.iamPolicyUidPrincipal", "principal://bigquery.googleapis.com/projects/${projectNumber}/locations/us-central1/tables/${uniqueId}")
	replacements.ReplacePath(".statistics.creationTime", "123456789")
	replacements.ReplacePath(".statistics.startTime", "123456789")
	replacements.ReplacePath(".statistics.endTime", "123456789")
	replacements.ReplacePath(".user_email", "user@google.com")
	replacements.ReplacePath(".principal_subject", "user:user@google.com")

	// BigQuery Dataset Replica API timestamps (RFC3339 strings).
	replacements.ReplacePath(".replicas[].creationTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".replicas[].backfillCompletionTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".replicas[].primaryAssignmentTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".replicas[].primaryAssignmentCompletionTime", mockgcpregistry.PlaceholderTimestamp)
}

func (s *MockService) Previsit(event mockgcpregistry.Event, replacements mockgcpregistry.NormalizingVisitor) {
}
