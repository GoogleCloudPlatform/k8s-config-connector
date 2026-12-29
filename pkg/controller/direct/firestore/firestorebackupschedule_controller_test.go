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

package firestore

import (
	"context"
	"testing"

	pb "cloud.google.com/go/firestore/apiv1/admin/adminpb"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/firestore/v1alpha1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

func TestFirestoreBackupScheduleExportIncludesResourceID(t *testing.T) {
	adapter := &firestoreBackupScheduleAdapter{
		id: &krm.FirestoreBackupScheduleIdentity{
			Project:        "my-project",
			Database:       "my-database",
			BackupSchedule: "schedule-123",
		},
		actual: &pb.BackupSchedule{},
	}

	obj, err := adapter.Export(context.Background())
	if err != nil {
		t.Fatalf("Export() returned error: %v", err)
	}

	got, found, err := unstructured.NestedString(obj.Object, "spec", "resourceID")
	if err != nil {
		t.Fatalf("reading spec.resourceID: %v", err)
	}
	if !found || got != "schedule-123" {
		t.Fatalf("spec.resourceID = %q, found=%t; want %q", got, found, "schedule-123")
	}
}
