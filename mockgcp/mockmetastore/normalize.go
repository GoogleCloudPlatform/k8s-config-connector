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

package mockmetastore

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/mockgcpregistry"
)

var _ mockgcpregistry.SupportsNormalization = &MockService{}

var (
	bucketUUIDRegex             = regexp.MustCompile(`^(gs://gcs-bucket-[a-zA-Z0-9_\-${}]+)-[0-9a-f]{8}(-[0-9a-f]+)+(.*)$`)
	thriftEndpointRegex         = regexp.MustCompile(`^thrift://.+:9083$`)
	federationEndpointRegex     = regexp.MustCompile(`^https://standalone-federation-([a-zA-Z0-9_\-${}]+)-[a-z0-9]+-[a-z0-9]+-([a-z0-9]+)\.a\.run\.app:443$`)
	mockFederationEndpointRegex = regexp.MustCompile(`^federation-endpoint-([a-zA-Z0-9_\-${}]+)$`)
)

func NormalizeMetastoreBucketURI(s string) string {
	if matches := bucketUUIDRegex.FindStringSubmatch(s); len(matches) > 0 {
		return matches[1] + matches[3]
	}
	return s
}

func NormalizeMetastoreEndpointURI(s string) string {
	if thriftEndpointRegex.MatchString(s) {
		return "thrift://10.0.0.1:9083"
	}
	if matches := federationEndpointRegex.FindStringSubmatch(s); len(matches) > 2 {
		return fmt.Sprintf("https://standalone-federation-%s-00000-0000000000-%s.a.run.app:443", matches[1], matches[2])
	}
	if matches := mockFederationEndpointRegex.FindStringSubmatch(s); len(matches) > 1 {
		return fmt.Sprintf("https://standalone-federation-%s-00000-0000000000-uc.a.run.app:443", matches[1])
	}
	return s
}

func (s *MockService) ConfigureVisitor(url string, replacements mockgcpregistry.NormalizingVisitor) {
	if !strings.Contains(url, "metastore.googleapis.com") {
		return
	}

	replacements.TransformObject("", func(m map[string]any) {
		if val, found := m["done"]; found && val == false {
			delete(m, "done")
		}
	})
	replacements.TransformObject(".metadata", func(m map[string]any) {
		if val, found := m["requestedCancellation"]; found && val == false {
			delete(m, "requestedCancellation")
		}
	})

	for _, path := range []string{
		".artifactGcsUri",
		".response.artifactGcsUri",
		".serviceRevision.artifactGcsUri",
		".response.serviceRevision.artifactGcsUri",
		".status.observedState.artifactGCSURI",
		".hiveMetastoreConfig.configOverrides.hive.metastore.warehouse.dir",
		".response.hiveMetastoreConfig.configOverrides.hive.metastore.warehouse.dir",
		".serviceRevision.hiveMetastoreConfig.configOverrides.hive.metastore.warehouse.dir",
		".response.serviceRevision.hiveMetastoreConfig.configOverrides.hive.metastore.warehouse.dir",
		".status.observedState.serviceRevision.hiveMetastoreConfig.configOverrides.hive.metastore.warehouse.dir",
	} {
		replacements.TransformString(path, NormalizeMetastoreBucketURI)
	}

	for _, path := range []string{
		".endpointUri",
		".response.endpointUri",
		".serviceRevision.endpointUri",
		".response.serviceRevision.endpointUri",
		".status.observedState.endpointURI",
	} {
		replacements.TransformString(path, NormalizeMetastoreEndpointURI)
	}

	replacements.ReplacePath(".serviceRevision.uid", "111111111111111111111")
	replacements.ReplacePath(".response.serviceRevision.uid", "111111111111111111111")
}

func (s *MockService) Previsit(event mockgcpregistry.Event, replacements mockgcpregistry.NormalizingVisitor) {
}
