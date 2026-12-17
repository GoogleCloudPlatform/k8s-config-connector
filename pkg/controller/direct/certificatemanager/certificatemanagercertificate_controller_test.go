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

	pb "cloud.google.com/go/certificatemanager/apiv1/certificatemanagerpb"
)

func TestCompareCertificate_ImmutableFieldsExcludedFromUpdateMask(t *testing.T) {
	ctx := context.Background()

	actual := &pb.Certificate{
		Name:        "projects/test-project/locations/global/certificates/test-cert",
		Description: "old description",
		Labels: map[string]string{
			"env": "prod",
		},
		Type: &pb.Certificate_Managed{
			Managed: &pb.Certificate_ManagedCertificate{
				Domains: []string{"example.com"},
				State:   pb.Certificate_ManagedCertificate_ACTIVE,
			},
		},
	}

	desired := &pb.Certificate{
		Name:        "projects/test-project/locations/global/certificates/test-cert",
		Description: "new description",
		Labels: map[string]string{
			"env": "staging",
		},
		Type: &pb.Certificate_Managed{
			Managed: &pb.Certificate_ManagedCertificate{
				Domains: []string{"example.com", "extra.com"},
			},
		},
	}

	_, updateMask, err := compareCertificate(ctx, actual, desired)
	if err != nil {
		t.Fatalf("compareCertificate failed: %v", err)
	}

	for _, path := range updateMask.GetPaths() {
		if path != "description" && path != "labels" {
			t.Errorf("unexpected path %q in updateMask; only description and labels should be mutable", path)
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
