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

package servicedirectory

import (
	"context"
	"testing"

	pb "cloud.google.com/go/servicedirectory/apiv1beta1/servicedirectorypb"
)

func TestNormalizeNetwork(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{
			input:    "projects/12345/global/networks/default",
			expected: "projects/12345/global/networks/default",
		},
		{
			input:    "projects/12345/locations/global/networks/default",
			expected: "projects/12345/global/networks/default",
		},
		{
			input:    "https://www.googleapis.com/compute/v1/projects/12345/locations/global/networks/default",
			expected: "projects/12345/global/networks/default",
		},
		{
			input:    "https://www.googleapis.com/compute/v1/projects/12345/global/networks/default",
			expected: "projects/12345/global/networks/default",
		},
	}

	for _, tc := range tests {
		actual := normalizeNetwork(tc.input)
		if actual != tc.expected {
			t.Errorf("normalizeNetwork(%q) = %q; want %q", tc.input, actual, tc.expected)
		}
	}
}

func TestCompareEndpoint_NetworkFormatsEquivalent(t *testing.T) {
	ctx := context.Background()

	actual := &pb.Endpoint{
		Name:    "projects/12345/locations/us-central1/namespaces/ns/services/svc/endpoints/ep",
		Address: "10.0.0.1",
		Port:    443,
		Network: "projects/12345/locations/global/networks/default",
	}

	desired := &pb.Endpoint{
		Name:    "projects/12345/locations/us-central1/namespaces/ns/services/svc/endpoints/ep",
		Address: "10.0.0.1",
		Port:    443,
		Network: "projects/12345/global/networks/default",
	}

	diffs, updateMask, err := compareEndpoint(ctx, actual, desired)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if diffs.HasDiff() {
		t.Errorf("expected no diff, got diffs")
	}

	if updateMask != nil && len(updateMask.Paths) > 0 {
		t.Errorf("expected empty updateMask, got %v", updateMask.Paths)
	}
}

func TestCompareEndpoint_NetworkExcludedFromUpdateMask(t *testing.T) {
	ctx := context.Background()

	actual := &pb.Endpoint{
		Name:    "projects/12345/locations/us-central1/namespaces/ns/services/svc/endpoints/ep",
		Address: "10.0.0.1",
		Port:    443,
		Network: "projects/12345/global/networks/network-a",
	}

	desired := &pb.Endpoint{
		Name:    "projects/12345/locations/us-central1/namespaces/ns/services/svc/endpoints/ep",
		Address: "10.0.0.1",
		Port:    80,
		Network: "projects/12345/global/networks/network-b",
	}

	_, updateMask, err := compareEndpoint(ctx, actual, desired)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	for _, p := range updateMask.Paths {
		if p == "network" {
			t.Errorf("network path should not be included in updateMask, got %v", updateMask.Paths)
		}
	}
}
