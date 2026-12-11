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

package mockmonitoring

import (
	"slices"
	"strings"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/mockgcpregistry"
)

var _ mockgcpregistry.SupportsNormalization = &MockService{}

const (
	emailPlaceholder = "user@example.com"
	timePlaceholder  = mockgcpregistry.PlaceholderTimestamp
)

var placeholderMonitoredResourceTypes = []any{
	"aws_ec2_instance",
	"aws_lambda_function",
	"aws_sqs_queue",
	"baremetalsolution.googleapis.com/Instance",
	"cloud_composer_environment",
	"cloud_composer_workflow",
	"cloud_dataproc_batch",
	"dataflow_job",
	"gae_instance",
	"gce_instance",
	"generic_node",
	"generic_task",
	"gke_container",
	"global",
	"k8s_cluster",
	"k8s_container",
	"k8s_node",
	"k8s_pod",
	"k8s_service",
	"prometheus_target",
}

func isMonitoringAPI(url string) bool {
	return strings.Contains(url, "monitoring.googleapis.com") || strings.Contains(url, "google.monitoring.")
}

func (s *MockService) ConfigureVisitor(url string, replacements mockgcpregistry.NormalizingVisitor) {
	if !isMonitoringAPI(url) {
		return
	}

	replacements.ReplacePath(".creationRecord.mutateTime", timePlaceholder)
	replacements.ReplacePath(".notificationChannels[].creationRecord.mutateTime", timePlaceholder)
	replacements.ReplacePath(".alertPolicies[].creationRecord.mutateTime", timePlaceholder)

	replacements.ReplacePath(".mutationRecord.mutateTime", timePlaceholder)
	replacements.ReplacePath(".notificationChannels[].mutationRecord.mutateTime", timePlaceholder)
	replacements.ReplacePath(".alertPolicies[].mutationRecord.mutateTime", timePlaceholder)

	replacements.ReplacePath(".mutationRecords[].mutateTime", timePlaceholder)
	replacements.ReplacePath(".notificationChannels[].mutationRecords[].mutateTime", timePlaceholder)
	replacements.ReplacePath(".alertPolicies[].mutationRecords[].mutateTime", timePlaceholder)

	replacements.ReplacePath(".creationRecord.mutatedBy", emailPlaceholder)
	replacements.ReplacePath(".mutationRecord.mutatedBy", emailPlaceholder)
	replacements.ReplacePath(".mutationRecords[].mutatedBy", emailPlaceholder)
	replacements.ReplacePath(".alertPolicies[].creationRecord.mutatedBy", emailPlaceholder)
	replacements.ReplacePath(".alertPolicies[].mutationRecord.mutatedBy", emailPlaceholder)
	replacements.ReplacePath(".alertPolicies[].mutationRecords[].mutatedBy", emailPlaceholder)

	// MetricDescriptor
	replacements.ReplacePath(".monitoredResourceTypes", slices.Clone(placeholderMonitoredResourceTypes))
	replacements.ReplacePath(".status.monitoredResourceTypes", slices.Clone(placeholderMonitoredResourceTypes))
	replacements.ReplacePath(".metricDescriptors[].monitoredResourceTypes", slices.Clone(placeholderMonitoredResourceTypes))
}

func (s *MockService) Previsit(event mockgcpregistry.Event, replacements mockgcpregistry.NormalizingVisitor) {
	if !isMonitoringAPI(event.URL()) {
		return
	}

	visitLink := func(name string) {
		tokens := strings.Split(name, "/")
		n := len(tokens)
		if n > 2 && tokens[n-2] == "conditions" {
			replacements.ReplaceStringValue(tokens[n-1], "${conditionID}")
		}
		if n > 2 && tokens[n-2] == "dashboards" {
			replacements.ReplaceStringValue(tokens[n-1], "${dashboardID}")
		}
	}

	event.VisitResponseStringValues(func(path string, value string) {
		switch path {
		case ".name":
			visitLink(value)
		case ".conditions[].name":
			// In alertPolicy
			//  e.g. "name": "projects/${projectId}/alertPolicies/${alertPolicyID}/conditions/5683099026496458999"
			visitLink(value)
		}
	})
}
