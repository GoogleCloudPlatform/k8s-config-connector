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

package mockcompute

import (
	"context"
	"strconv"
	"testing"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common"
	pb "github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/generated/mockgcp/cloud/compute/v1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestFirewallPoliciesFingerprintValidation(t *testing.T) {
	ctx := context.Background()
	env := &common.MockEnvironment{}
	memStorage := storage.NewInMemoryStorage()
	service := &FirewallPoliciesV1{
		MockService: &MockService{
			MockEnvironment:   env,
			storage:           memStorage,
			computeOperations: newComputeOperationsService(memStorage),
		},
	}

	// 1. Insert firewall policy
	insertOp, err := service.Insert(ctx, &pb.InsertFirewallPolicyRequest{
		ParentId: "organizations/123456789",
		FirewallPolicyResource: &pb.FirewallPolicy{
			ShortName:   PtrTo("test-policy"),
			Description: PtrTo("initial description"),
		},
	})
	if err != nil {
		t.Fatalf("failed to insert firewall policy: %v", err)
	}

	doneOp, err := service.computeOperations.getOperation(ctx, service.computeOperations.globalOrganizationOperationFQN(*insertOp.Name))
	if err != nil {
		t.Fatalf("failed to get finished insert operation: %v", err)
	}
	policyID := strconv.FormatUint(*doneOp.TargetId, 10)

	// Fetch created policy
	policy, err := service.Get(ctx, &pb.GetFirewallPolicyRequest{
		FirewallPolicy: policyID,
	})
	if err != nil {
		t.Fatalf("failed to get firewall policy: %v", err)
	}

	initialFingerprint := policy.GetFingerprint()
	if initialFingerprint == "" {
		t.Fatalf("expected non-empty initial fingerprint")
	}

	// 2. PATCH without fingerprint should fail with codes.FailedPrecondition
	_, err = service.Patch(ctx, &pb.PatchFirewallPolicyRequest{
		FirewallPolicy: policyID,
		FirewallPolicyResource: &pb.FirewallPolicy{
			Description: PtrTo("updated description without fingerprint"),
		},
	})
	if err == nil {
		t.Fatalf("expected error for patch without fingerprint, got nil")
	}
	if status.Code(err) != codes.FailedPrecondition {
		t.Fatalf("expected FailedPrecondition code, got %v", status.Code(err))
	}

	// 3. PATCH with mismatched fingerprint should fail with codes.FailedPrecondition
	_, err = service.Patch(ctx, &pb.PatchFirewallPolicyRequest{
		FirewallPolicy: policyID,
		FirewallPolicyResource: &pb.FirewallPolicy{
			Description: PtrTo("updated description with wrong fingerprint"),
			Fingerprint: PtrTo("invalid-fingerprint"),
		},
	})
	if err == nil {
		t.Fatalf("expected error for patch with invalid fingerprint, got nil")
	}
	if status.Code(err) != codes.FailedPrecondition {
		t.Fatalf("expected FailedPrecondition code, got %v", status.Code(err))
	}

	// 4. PATCH with matching fingerprint should succeed
	_, err = service.Patch(ctx, &pb.PatchFirewallPolicyRequest{
		FirewallPolicy: policyID,
		FirewallPolicyResource: &pb.FirewallPolicy{
			Description: PtrTo("updated description"),
			Fingerprint: PtrTo(initialFingerprint),
		},
	})
	if err != nil {
		t.Fatalf("expected patch with valid fingerprint to succeed, got: %v", err)
	}

	// Fetch updated policy and verify updated description and refreshed fingerprint
	updatedPolicy, err := service.Get(ctx, &pb.GetFirewallPolicyRequest{
		FirewallPolicy: policyID,
	})
	if err != nil {
		t.Fatalf("failed to get updated firewall policy: %v", err)
	}
	if updatedPolicy.GetDescription() != "updated description" {
		t.Errorf("expected description 'updated description', got '%s'", updatedPolicy.GetDescription())
	}
	newFingerprint := updatedPolicy.GetFingerprint()
	if newFingerprint == "" {
		t.Fatalf("expected non-empty new fingerprint")
	}
	if newFingerprint == initialFingerprint {
		t.Errorf("expected fingerprint to change after patch, got same fingerprint: %s", newFingerprint)
	}

	// 5. Subsequent PATCH with stale fingerprint should fail
	_, err = service.Patch(ctx, &pb.PatchFirewallPolicyRequest{
		FirewallPolicy: policyID,
		FirewallPolicyResource: &pb.FirewallPolicy{
			Description: PtrTo("second update with stale fingerprint"),
			Fingerprint: PtrTo(initialFingerprint),
		},
	})
	if err == nil {
		t.Fatalf("expected error for patch with stale fingerprint, got nil")
	}
	if status.Code(err) != codes.FailedPrecondition {
		t.Fatalf("expected FailedPrecondition code, got %v", status.Code(err))
	}

	// 6. Subsequent PATCH with new fingerprint should succeed
	_, err = service.Patch(ctx, &pb.PatchFirewallPolicyRequest{
		FirewallPolicy: policyID,
		FirewallPolicyResource: &pb.FirewallPolicy{
			Description: PtrTo("second update"),
			Fingerprint: PtrTo(newFingerprint),
		},
	})
	if err != nil {
		t.Fatalf("expected patch with new fingerprint to succeed, got: %v", err)
	}
}
