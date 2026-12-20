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

package accessapproval

import (
	"context"
	"testing"

	pb "cloud.google.com/go/accessapproval/apiv1/accessapprovalpb"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/accessapproval/v1alpha1"
)

func TestStringSlicesEqual(t *testing.T) {
	tests := []struct {
		name     string
		a, b     []string
		expected bool
	}{
		{
			name:     "both empty",
			a:        []string{},
			b:        []string{},
			expected: true,
		},
		{
			name:     "both nil",
			a:        nil,
			b:        nil,
			expected: true,
		},
		{
			name:     "identical slices",
			a:        []string{"a@example.com", "b@example.com"},
			b:        []string{"a@example.com", "b@example.com"},
			expected: true,
		},
		{
			name:     "different order",
			a:        []string{"a@example.com", "b@example.com"},
			b:        []string{"b@example.com", "a@example.com"},
			expected: true,
		},
		{
			name:     "duplicate elements match",
			a:        []string{"a@example.com", "a@example.com"},
			b:        []string{"a@example.com", "a@example.com"},
			expected: true,
		},
		{
			name:     "duplicate elements mismatch",
			a:        []string{"a@example.com", "a@example.com"},
			b:        []string{"a@example.com", "b@example.com"},
			expected: false,
		},
		{
			name:     "different lengths",
			a:        []string{"a@example.com"},
			b:        []string{"a@example.com", "b@example.com"},
			expected: false,
		},
		{
			name:     "disjoint elements",
			a:        []string{"a@example.com"},
			b:        []string{"b@example.com"},
			expected: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := stringSlicesEqual(tc.a, tc.b)
			if got != tc.expected {
				t.Errorf("stringSlicesEqual(%v, %v) = %v; want %v", tc.a, tc.b, got, tc.expected)
			}
		})
	}
}

func TestEnrolledServicesEqual(t *testing.T) {
	tests := []struct {
		name     string
		desired  []*pb.EnrolledService
		actual   []*pb.EnrolledService
		expected bool
	}{
		{
			name:     "both empty",
			desired:  nil,
			actual:   nil,
			expected: true,
		},
		{
			name: "exact match with explicit level",
			desired: []*pb.EnrolledService{
				{CloudProduct: "all", EnrollmentLevel: pb.EnrollmentLevel_BLOCK_ALL},
			},
			actual: []*pb.EnrolledService{
				{CloudProduct: "all", EnrollmentLevel: pb.EnrollmentLevel_BLOCK_ALL},
			},
			expected: true,
		},
		{
			name: "desired has unspecified level, matches server defaulted BLOCK_ALL",
			desired: []*pb.EnrolledService{
				{CloudProduct: "all", EnrollmentLevel: pb.EnrollmentLevel_ENROLLMENT_LEVEL_UNSPECIFIED},
			},
			actual: []*pb.EnrolledService{
				{CloudProduct: "all", EnrollmentLevel: pb.EnrollmentLevel_BLOCK_ALL},
			},
			expected: true,
		},
		{
			name: "different products",
			desired: []*pb.EnrolledService{
				{CloudProduct: "storage.googleapis.com", EnrollmentLevel: pb.EnrollmentLevel_BLOCK_ALL},
			},
			actual: []*pb.EnrolledService{
				{CloudProduct: "compute.googleapis.com", EnrollmentLevel: pb.EnrollmentLevel_BLOCK_ALL},
			},
			expected: false,
		},
		{
			name: "different lengths",
			desired: []*pb.EnrolledService{
				{CloudProduct: "all", EnrollmentLevel: pb.EnrollmentLevel_BLOCK_ALL},
			},
			actual:   nil,
			expected: false,
		},
		{
			name: "multiple services in different order",
			desired: []*pb.EnrolledService{
				{CloudProduct: "storage.googleapis.com", EnrollmentLevel: pb.EnrollmentLevel_BLOCK_ALL},
				{CloudProduct: "compute.googleapis.com", EnrollmentLevel: pb.EnrollmentLevel_BLOCK_ALL},
			},
			actual: []*pb.EnrolledService{
				{CloudProduct: "compute.googleapis.com", EnrollmentLevel: pb.EnrollmentLevel_BLOCK_ALL},
				{CloudProduct: "storage.googleapis.com", EnrollmentLevel: pb.EnrollmentLevel_BLOCK_ALL},
			},
			expected: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := enrolledServicesEqual(tc.desired, tc.actual)
			if got != tc.expected {
				t.Errorf("enrolledServicesEqual() = %v; want %v", got, tc.expected)
			}
		})
	}
}

func TestIsPropagated(t *testing.T) {
	desired := &pb.AccessApprovalSettings{
		NotificationEmails: []string{"admin@example.com"},
		EnrolledServices: []*pb.EnrolledService{
			{CloudProduct: "all", EnrollmentLevel: pb.EnrollmentLevel_BLOCK_ALL},
		},
		ActiveKeyVersion: "projects/p/locations/global/keyRings/kr/cryptoKeys/k/cryptoKeyVersions/1",
	}

	t.Run("nil settings", func(t *testing.T) {
		if isPropagated(nil, desired, nil) {
			t.Errorf("expected false for nil desired")
		}
		if isPropagated(desired, nil, nil) {
			t.Errorf("expected false for nil actual")
		}
	})

	t.Run("all fields match with empty updateMask", func(t *testing.T) {
		latest := &pb.AccessApprovalSettings{
			NotificationEmails: []string{"admin@example.com"},
			EnrolledServices: []*pb.EnrolledService{
				{CloudProduct: "all", EnrollmentLevel: pb.EnrollmentLevel_BLOCK_ALL},
			},
			ActiveKeyVersion: "projects/p/locations/global/keyRings/kr/cryptoKeys/k/cryptoKeyVersions/1",
		}
		if !isPropagated(desired, latest, nil) {
			t.Errorf("expected true when all fields match")
		}
	})

	t.Run("only notification_emails updated - emails match, others differ", func(t *testing.T) {
		latest := &pb.AccessApprovalSettings{
			NotificationEmails: []string{"admin@example.com"},
			EnrolledServices: []*pb.EnrolledService{
				{CloudProduct: "compute.googleapis.com", EnrollmentLevel: pb.EnrollmentLevel_BLOCK_ALL},
			},
			ActiveKeyVersion: "other-key",
		}
		if !isPropagated(desired, latest, []string{"notification_emails"}) {
			t.Errorf("expected true when only notification_emails in updateMask and matches")
		}
	})

	t.Run("only notification_emails updated - emails do not match", func(t *testing.T) {
		latest := &pb.AccessApprovalSettings{
			NotificationEmails: []string{"old@example.com"},
		}
		if isPropagated(desired, latest, []string{"notification_emails"}) {
			t.Errorf("expected false when notification_emails does not match")
		}
	})

	t.Run("only enrolled_services updated - services match", func(t *testing.T) {
		latest := &pb.AccessApprovalSettings{
			EnrolledServices: []*pb.EnrolledService{
				{CloudProduct: "all", EnrollmentLevel: pb.EnrollmentLevel_BLOCK_ALL},
			},
		}
		if !isPropagated(desired, latest, []string{"enrolled_services"}) {
			t.Errorf("expected true when enrolled_services in updateMask and matches")
		}
	})

	t.Run("only enrolled_services updated - services do not match", func(t *testing.T) {
		latest := &pb.AccessApprovalSettings{
			EnrolledServices: []*pb.EnrolledService{
				{CloudProduct: "compute.googleapis.com", EnrollmentLevel: pb.EnrollmentLevel_BLOCK_ALL},
			},
		}
		if isPropagated(desired, latest, []string{"enrolled_services"}) {
			t.Errorf("expected false when enrolled_services does not match")
		}
	})

	t.Run("only active_key_version updated - key matches", func(t *testing.T) {
		latest := &pb.AccessApprovalSettings{
			ActiveKeyVersion: "projects/p/locations/global/keyRings/kr/cryptoKeys/k/cryptoKeyVersions/1",
		}
		if !isPropagated(desired, latest, []string{"active_key_version"}) {
			t.Errorf("expected true when active_key_version in updateMask and matches")
		}
	})

	t.Run("only active_key_version updated - key does not match", func(t *testing.T) {
		latest := &pb.AccessApprovalSettings{
			ActiveKeyVersion: "old-key",
		}
		if isPropagated(desired, latest, []string{"active_key_version"}) {
			t.Errorf("expected false when active_key_version does not match")
		}
	})

	t.Run("camelCase updateMask paths handled correctly", func(t *testing.T) {
		latest := &pb.AccessApprovalSettings{
			NotificationEmails: []string{"admin@example.com"},
		}
		if !isPropagated(desired, latest, []string{"notificationEmails"}) {
			t.Errorf("expected true for camelCase notificationEmails")
		}
	})
}

func TestWaitForPropagation_ContextCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // Cancel immediately

	adapter := &AccessApprovalSettingsAdapter{
		id: &krm.AccessApprovalSettingIdentity{
			Project: "test-project",
		},
	}

	desired := &pb.AccessApprovalSettings{
		NotificationEmails: []string{"test@example.com"},
	}

	res, err := adapter.waitForPropagation(ctx, desired, []string{"notification_emails"})
	if err == nil {
		t.Fatalf("expected error on cancelled context, got nil")
	}
	if res != nil {
		t.Fatalf("expected nil result on cancelled context, got %v", res)
	}
}
