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

package e2e

import (
	"testing"

	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/test/resourcefixture"
)

func TestMatchesIAMTargetGroup(t *testing.T) {
	tests := []struct {
		name        string
		targetGroup string
		filter      string
		want        bool
	}{
		{
			name:        "empty filter matches everything",
			targetGroup: "pubsub.cnrm.cloud.google.com",
			filter:      "",
			want:        true,
		},
		{
			name:        "all filter matches everything",
			targetGroup: "pubsub.cnrm.cloud.google.com",
			filter:      "all",
			want:        true,
		},
		{
			name:        "short name match",
			targetGroup: "pubsub.cnrm.cloud.google.com",
			filter:      "pubsub",
			want:        true,
		},
		{
			name:        "full group name match",
			targetGroup: "pubsub.cnrm.cloud.google.com",
			filter:      "pubsub.cnrm.cloud.google.com",
			want:        true,
		},
		{
			name:        "comma separated list with short name",
			targetGroup: "pubsub.cnrm.cloud.google.com",
			filter:      "kms,pubsub,storage",
			want:        true,
		},
		{
			name:        "comma separated list with full names",
			targetGroup: "pubsub.cnrm.cloud.google.com",
			filter:      "kms.cnrm.cloud.google.com,pubsub.cnrm.cloud.google.com",
			want:        true,
		},
		{
			name:        "mismatch",
			targetGroup: "pubsub.cnrm.cloud.google.com",
			filter:      "kms,storage",
			want:        false,
		},
		{
			name:        "short name targetGroup matches short name filter",
			targetGroup: "pubsub",
			filter:      "pubsub",
			want:        true,
		},
		{
			name:        "short name targetGroup matches full name filter",
			targetGroup: "pubsub",
			filter:      "pubsub.cnrm.cloud.google.com",
			want:        true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := matchesIAMTargetGroup(tc.targetGroup, tc.filter)
			if got != tc.want {
				t.Errorf("matchesIAMTargetGroup(%q, %q) = %v, want %v", tc.targetGroup, tc.filter, got, tc.want)
			}
		})
	}
}

func TestIAMTargetAPIGroup(t *testing.T) {
	fixture := resourcefixture.ResourceFixture{
		TestKey: "test-fixture",
		Create: []byte(`apiVersion: iam.cnrm.cloud.google.com/v1beta1
kind: IAMPartialPolicy
metadata:
  name: iampartialpolicy-test
spec:
  resourceRef:
    apiVersion: pubsub.cnrm.cloud.google.com/v1beta1
    kind: PubSubTopic
    name: test-topic
`),
	}

	group, err := iamTargetAPIGroup(fixture)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if group != "pubsub.cnrm.cloud.google.com" {
		t.Errorf("expected pubsub.cnrm.cloud.google.com, got %q", group)
	}

	// Invalid yaml
	invalidFixture := resourcefixture.ResourceFixture{
		TestKey: "invalid",
		Create:  []byte(`{{{`),
	}
	if _, err := iamTargetAPIGroup(invalidFixture); err == nil {
		t.Errorf("expected error for invalid yaml, got nil")
	}

	// Missing resourceRef
	noRefFixture := resourcefixture.ResourceFixture{
		TestKey: "no-ref",
		Create: []byte(`apiVersion: iam.cnrm.cloud.google.com/v1beta1
kind: IAMPartialPolicy
metadata:
  name: no-ref
spec:
  bindings: []
`),
	}
	if _, err := iamTargetAPIGroup(noRefFixture); err == nil {
		t.Errorf("expected error for missing resourceRef, got nil")
	}
}
