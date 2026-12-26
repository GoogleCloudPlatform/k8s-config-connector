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

package backupdr

import (
	"context"
	"testing"

	pb "cloud.google.com/go/backupdr/apiv1/backupdrpb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
)

func TestCompareBackupVault_AccessRestrictionDefaultPreserved(t *testing.T) {
	ctx := context.Background()

	actual := &pb.BackupVault{
		Name:              "projects/test-project/locations/us-central1/backupVaults/vault-1",
		Description:       direct.LazyPtr("Initial description"),
		AccessRestriction: pb.BackupVault_WITHIN_ORGANIZATION,
	}

	desired := &pb.BackupVault{
		Name:              "projects/test-project/locations/us-central1/backupVaults/vault-1",
		Description:       direct.LazyPtr("Updated description"),
		AccessRestriction: pb.BackupVault_ACCESS_RESTRICTION_UNSPECIFIED, // unset in KRM spec
	}

	diffs, updateMask, err := compareBackupVault(ctx, actual, desired)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !diffs.HasDiff() {
		t.Errorf("expected diff on description, got none")
	}

	if desired.AccessRestriction != pb.BackupVault_WITHIN_ORGANIZATION {
		t.Errorf("expected desired.AccessRestriction to be preserved as WITHIN_ORGANIZATION, got %v", desired.AccessRestriction)
	}

	for _, p := range updateMask.Paths {
		if p == "accessRestriction" || p == "access_restriction" {
			t.Errorf("accessRestriction should not be in updateMask when unset in desired, got %v", updateMask.Paths)
		}
	}
}

func TestCompareBackupVault_AccessRestrictionChanged(t *testing.T) {
	ctx := context.Background()

	actual := &pb.BackupVault{
		Name:              "projects/test-project/locations/us-central1/backupVaults/vault-1",
		Description:       direct.LazyPtr("Initial description"),
		AccessRestriction: pb.BackupVault_WITHIN_ORGANIZATION,
	}

	desired := &pb.BackupVault{
		Name:              "projects/test-project/locations/us-central1/backupVaults/vault-1",
		Description:       direct.LazyPtr("Updated description"),
		AccessRestriction: pb.BackupVault_UNRESTRICTED,
	}

	_, updateMask, err := compareBackupVault(ctx, actual, desired)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	hasAccessRestriction := false
	for _, p := range updateMask.Paths {
		if p == "accessRestriction" || p == "access_restriction" {
			hasAccessRestriction = true
			break
		}
	}
	if !hasAccessRestriction {
		t.Errorf("expected accessRestriction in updateMask when changed, got %v", updateMask.Paths)
	}
}
