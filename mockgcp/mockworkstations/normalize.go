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

package mockworkstations

import (
	"regexp"
	"strings"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/mockgcpregistry"
)

var _ mockgcpregistry.SupportsNormalization = &MockService{}

var (
	clusterHostnameRegex      = regexp.MustCompile(`cluster-[a-z0-9]+\.cloudworkstations\.dev`)
	serviceAttachmentURIRegex = regexp.MustCompile(`https://www.googleapis.com/compute/v1/projects/[^/]+/regions/([^/]+)/serviceAttachments/k8s1-sa-[^/]+-cloudshell-gateway-[^/]+`)
)

func NormalizeWorkstationClusterHostname(s string) string {
	return clusterHostnameRegex.ReplaceAllString(s, "cluster-abcdef.cloudworkstations.dev")
}

func NormalizeWorkstationServiceAttachmentURI(s string) string {
	return serviceAttachmentURIRegex.ReplaceAllString(s, "https://www.googleapis.com/compute/v1/projects/$${projectId}/regions/$1/serviceAttachments/k8s1-sa-abcdef-cloudshell-gateway-abcdef")
}

func (s *MockService) ConfigureVisitor(url string, replacements mockgcpregistry.NormalizingVisitor) {
	if !strings.Contains(url, "workstations.googleapis.com") {
		return
	}

	for _, path := range []string{
		".host",
		".response.host",
		".status.observedState.host",
		".privateClusterConfig.clusterHostname",
		".response.privateClusterConfig.clusterHostname",
		".status.observedState.clusterHostname",
	} {
		replacements.TransformString(path, NormalizeWorkstationClusterHostname)
	}

	for _, path := range []string{
		".privateClusterConfig.serviceAttachmentUri",
		".response.privateClusterConfig.serviceAttachmentUri",
		".status.observedState.serviceAttachmentUri",
	} {
		replacements.TransformString(path, NormalizeWorkstationServiceAttachmentURI)
	}
}

func (s *MockService) Previsit(event mockgcpregistry.Event, replacements mockgcpregistry.NormalizingVisitor) {
}
