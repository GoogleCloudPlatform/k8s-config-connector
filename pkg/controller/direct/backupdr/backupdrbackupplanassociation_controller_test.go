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
	"strings"
	"testing"
	"time"

	pb "cloud.google.com/go/backupdr/apiv1/backupdrpb"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/backupdr/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/apis/common/projects"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/lifecyclehandler"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/tools/record"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func newTestProjectMapper() *projects.ProjectMapper {
	cache := projects.NewProjectCache(nil, time.Hour)
	cache.InsertForTest("my-project", 123456789)
	return projects.NewProjectMapper(cache)
}

func TestBackupPlanAssociationUpdate_ProjectIDVsNumber(t *testing.T) {
	ctx := context.Background()
	scheme := runtime.NewScheme()
	_ = krm.AddToScheme(scheme)

	mapper := newTestProjectMapper()

	tests := []struct {
		name        string
		desired     *pb.BackupPlanAssociation
		actual      *pb.BackupPlanAssociation
		wantErr     bool
		errContains string
	}{
		{
			name: "actual has project number and desired has project ID - should not diff",
			desired: &pb.BackupPlanAssociation{
				ResourceType: "compute.googleapis.com/Instance",
				Resource:     "projects/my-project/zones/us-central1-a/instances/my-instance",
				BackupPlan:   "projects/my-project/locations/us-central1/backupPlans/my-plan",
			},
			actual: &pb.BackupPlanAssociation{
				ResourceType: "compute.googleapis.com/Instance",
				Resource:     "projects/123456789/zones/us-central1-a/instances/my-instance",
				BackupPlan:   "projects/123456789/locations/us-central1/backupPlans/my-plan",
			},
			wantErr: false,
		},
		{
			name: "actual and desired both have project ID - should not diff",
			desired: &pb.BackupPlanAssociation{
				ResourceType: "compute.googleapis.com/Instance",
				Resource:     "projects/my-project/zones/us-central1-a/instances/my-instance",
				BackupPlan:   "projects/my-project/locations/us-central1/backupPlans/my-plan",
			},
			actual: &pb.BackupPlanAssociation{
				ResourceType: "compute.googleapis.com/Instance",
				Resource:     "projects/my-project/zones/us-central1-a/instances/my-instance",
				BackupPlan:   "projects/my-project/locations/us-central1/backupPlans/my-plan",
			},
			wantErr: false,
		},
		{
			name: "different backup plan - should error as immutable",
			desired: &pb.BackupPlanAssociation{
				ResourceType: "compute.googleapis.com/Instance",
				Resource:     "projects/my-project/zones/us-central1-a/instances/my-instance",
				BackupPlan:   "projects/my-project/locations/us-central1/backupPlans/new-plan",
			},
			actual: &pb.BackupPlanAssociation{
				ResourceType: "compute.googleapis.com/Instance",
				Resource:     "projects/123456789/zones/us-central1-a/instances/my-instance",
				BackupPlan:   "projects/123456789/locations/us-central1/backupPlans/my-plan",
			},
			wantErr:     true,
			errContains: "BackupDRBackupPlanAssociation is immutable and cannot be updated, fields: [backup_plan]",
		},
		{
			name: "different resource - should error as immutable",
			desired: &pb.BackupPlanAssociation{
				ResourceType: "compute.googleapis.com/Instance",
				Resource:     "projects/my-project/zones/us-central1-a/instances/other-instance",
				BackupPlan:   "projects/my-project/locations/us-central1/backupPlans/my-plan",
			},
			actual: &pb.BackupPlanAssociation{
				ResourceType: "compute.googleapis.com/Instance",
				Resource:     "projects/123456789/zones/us-central1-a/instances/my-instance",
				BackupPlan:   "projects/123456789/locations/us-central1/backupPlans/my-plan",
			},
			wantErr:     true,
			errContains: "BackupDRBackupPlanAssociation is immutable and cannot be updated, fields: [resource]",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			id := &krm.BackupPlanAssociationIdentity{
				Project:               "my-project",
				Location:              "us-central1",
				BackupPlanAssociation: "my-bpa",
			}
			adapter := &BackupPlanAssociationAdapter{
				id:            id,
				desired:       tc.desired,
				actual:        tc.actual,
				projectMapper: mapper,
			}

			u := &unstructured.Unstructured{}
			u.SetGroupVersionKind(krm.BackupDRBackupPlanAssociationGVK)
			u.SetName("my-bpa")
			u.SetNamespace("default")

			k8sClient := fake.NewClientBuilder().WithScheme(scheme).WithStatusSubresource(u).WithRuntimeObjects(u).Build()
			lh := lifecyclehandler.LifecycleHandler{Recorder: record.NewFakeRecorder(100)}
			updateOp := directbase.NewUpdateOperation(lh, k8sClient, u)

			err := adapter.Update(ctx, updateOp)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got nil")
				}
				if !strings.Contains(err.Error(), tc.errContains) {
					t.Fatalf("expected error containing %q, got %q", tc.errContains, err.Error())
				}
			} else {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
			}
		})
	}
}

func TestBackupPlanAssociationExport_ProjectIDVsNumber(t *testing.T) {
	ctx := context.Background()
	mapper := newTestProjectMapper()

	t.Run("compute instance resource", func(t *testing.T) {
		id := &krm.BackupPlanAssociationIdentity{
			Project:               "my-project",
			Location:              "us-central1",
			BackupPlanAssociation: "my-bpa",
		}
		adapter := &BackupPlanAssociationAdapter{
			id: id,
			actual: &pb.BackupPlanAssociation{
				Name:         id.String(),
				ResourceType: "compute.googleapis.com/Instance",
				Resource:     "projects/123456789/zones/us-central1-a/instances/my-instance",
				BackupPlan:   "projects/123456789/locations/us-central1/backupPlans/my-plan",
			},
			projectMapper: mapper,
		}

		u, err := adapter.Export(ctx)
		if err != nil {
			t.Fatalf("Export() failed: %v", err)
		}

		backupPlanRef, found, err := unstructured.NestedString(u.Object, "spec", "backupPlanRef", "external")
		if err != nil || !found {
			t.Fatalf("failed to get spec.backupPlanRef.external: found=%v, err=%v", found, err)
		}
		expectedBackupPlan := "projects/my-project/locations/us-central1/backupPlans/my-plan"
		if backupPlanRef != expectedBackupPlan {
			t.Errorf("spec.backupPlanRef.external = %q, want %q", backupPlanRef, expectedBackupPlan)
		}

		resourceRef, found, err := unstructured.NestedString(u.Object, "spec", "resource", "computeInstanceRef", "external")
		if err != nil || !found {
			t.Fatalf("failed to get spec.resource.computeInstanceRef.external: found=%v, err=%v", found, err)
		}
		expectedResource := "projects/my-project/zones/us-central1-a/instances/my-instance"
		if resourceRef != expectedResource {
			t.Errorf("spec.resource.computeInstanceRef.external = %q, want %q", resourceRef, expectedResource)
		}
	})

	t.Run("sql instance resource", func(t *testing.T) {
		id := &krm.BackupPlanAssociationIdentity{
			Project:               "my-project",
			Location:              "us-central1",
			BackupPlanAssociation: "my-bpa",
		}
		adapter := &BackupPlanAssociationAdapter{
			id: id,
			actual: &pb.BackupPlanAssociation{
				Name:         id.String(),
				ResourceType: "sqladmin.googleapis.com/Instance",
				Resource:     "projects/123456789/instances/my-sql-instance",
				BackupPlan:   "projects/123456789/locations/us-central1/backupPlans/my-plan",
			},
			projectMapper: mapper,
		}

		u, err := adapter.Export(ctx)
		if err != nil {
			t.Fatalf("Export() failed: %v", err)
		}

		resourceRef, found, err := unstructured.NestedString(u.Object, "spec", "resource", "sqlInstanceRef", "external")
		if err != nil || !found {
			t.Fatalf("failed to get spec.resource.sqlInstanceRef.external: found=%v, err=%v", found, err)
		}
		expectedResource := "projects/my-project/instances/my-sql-instance"
		if resourceRef != expectedResource {
			t.Errorf("spec.resource.sqlInstanceRef.external = %q, want %q", resourceRef, expectedResource)
		}
	})
}
