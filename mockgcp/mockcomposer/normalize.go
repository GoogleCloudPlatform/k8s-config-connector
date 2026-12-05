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

package mockcomposer

import (
	"regexp"
	"strings"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/mockgcpregistry"
)

var (
	reAirflowURI      = regexp.MustCompile(`(?:https?://)?([0-9a-fA-F]+)-dot-[a-z0-9-]+\.composer\.googleusercontent\.com`)
	reAirflowByoidURI = regexp.MustCompile(`(?:https?://)?([0-9a-fA-F]+)-dot-[a-z0-9-]+\.composer\.byoid\.googleusercontent\.com`)
	reBucket          = regexp.MustCompile(`([a-z0-9-]+)-([0-9a-fA-F]{8})-bucket`)
	reUUID            = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
)

var _ mockgcpregistry.SupportsNormalization = &MockService{}

func (s *MockService) ConfigureVisitor(url string, replacements mockgcpregistry.NormalizingVisitor) {
	if !strings.Contains(url, "composer.googleapis.com") {
		return
	}
	replacements.ReplacePath(".createTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".updateTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".response.createTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".response.updateTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".metadata.createTime", mockgcpregistry.PlaceholderTimestamp)
	replacements.ReplacePath(".metadata.endTime", mockgcpregistry.PlaceholderTimestamp)
}

func (s *MockService) Previsit(event mockgcpregistry.Event, replacements mockgcpregistry.NormalizingVisitor) {
	if !strings.Contains(event.URL(), "composer.googleapis.com") {
		return
	}

	event.VisitResponseStringValues(func(path string, value string) {
		switch {
		case strings.HasSuffix(path, ".config.airflowUri"):
			if match := reAirflowURI.FindStringSubmatch(value); len(match) > 1 {
				if match[1] != "1234abcd1234abcd1234abcd1234abcd" {
					replacements.ReplaceStringValue(match[1], "1234abcd1234abcd1234abcd1234abcd")
				}
			}
		case strings.HasSuffix(path, ".config.airflowByoidUri"):
			if match := reAirflowByoidURI.FindStringSubmatch(value); len(match) > 1 {
				if match[1] != "1234abcd1234abcd1234abcd1234abcd" {
					replacements.ReplaceStringValue(match[1], "1234abcd1234abcd1234abcd1234abcd")
				}
			}
		case strings.HasSuffix(path, ".config.dagGcsPrefix"), strings.HasSuffix(path, ".storageConfig.bucket"):
			if match := reBucket.FindStringSubmatch(value); len(match) > 2 {
				if match[2] != "1234abcd" {
					oldBucket := match[0]
					newBucket := match[1] + "-1234abcd-bucket"
					replacements.ReplaceStringValue(oldBucket, newBucket)
				}
			}
		case strings.HasSuffix(path, ".uuid") || strings.HasSuffix(path, ".resourceUuid"):
			if reUUID.MatchString(value) && value != "1234abcd-1234-abcd-1234-abcd1234abcd" {
				replacements.ReplaceStringValue(value, "1234abcd-1234-abcd-1234-abcd1234abcd")
			}
		}
	})
}
