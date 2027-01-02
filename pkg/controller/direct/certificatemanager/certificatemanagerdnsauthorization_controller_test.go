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

package certificatemanager

import (
	"context"
	"testing"

	"cloud.google.com/go/certificatemanager/apiv1/certificatemanagerpb"
)

func TestCompareCertificateManagerDNSAuthorization_UnspecifiedType(t *testing.T) {
	ctx := context.Background()

	actual := &certificatemanagerpb.DnsAuthorization{
		Name:        "projects/test-project/locations/global/dnsAuthorizations/test-dns",
		Domain:      "example.com",
		Description: "old description",
		Type:        certificatemanagerpb.DnsAuthorization_PER_PROJECT_RECORD,
		Labels: map[string]string{
			"env": "prod",
		},
	}

	desired := &certificatemanagerpb.DnsAuthorization{
		Name:        "projects/test-project/locations/global/dnsAuthorizations/test-dns",
		Domain:      "example.com",
		Description: "new description",
		Type:        certificatemanagerpb.DnsAuthorization_TYPE_UNSPECIFIED,
		Labels: map[string]string{
			"env": "staging",
		},
	}

	_, updateMask, err := compareCertificateManagerDNSAuthorization(ctx, actual, desired)
	if err != nil {
		t.Fatalf("compareCertificateManagerDNSAuthorization failed: %v", err)
	}

	for _, path := range updateMask.GetPaths() {
		if path != "description" && path != "labels" {
			t.Errorf("unexpected path %q in updateMask; immutable fields like type must not be included", path)
		}
	}

	hasDescription := false
	hasLabels := false
	for _, path := range updateMask.GetPaths() {
		if path == "description" {
			hasDescription = true
		}
		if path == "labels" {
			hasLabels = true
		}
	}
	if !hasDescription {
		t.Errorf("expected 'description' in updateMask, got %v", updateMask.GetPaths())
	}
	if !hasLabels {
		t.Errorf("expected 'labels' in updateMask, got %v", updateMask.GetPaths())
	}
}
