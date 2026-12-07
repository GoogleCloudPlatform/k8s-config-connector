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
	"strings"
	"testing"

	pb "cloud.google.com/go/firestore/apiv1/admin/adminpb"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/firestore/v1beta1"
)

func TestFirestoreIndexCreateRejectsKnownIndexID(t *testing.T) {
	adapter := &firestoreIndexAdapter{
		id: &krm.FirestoreIndexIdentity{
			Project:         "my-project",
			Database:        "my-database",
			CollectionGroup: "Customer",
			Index:           "missing-index-id",
		},
	}

	err := adapter.Create(context.Background(), nil)
	if err == nil {
		t.Fatal("Create() succeeded for a known index ID, want acquisition error")
	}
	if !strings.Contains(err.Error(), "requested index does not exist") {
		t.Fatalf("Create() error = %q, want missing-index error", err)
	}
}

func TestFirestoreIndexUpdateRejectsAcquisitionDefinitionMismatch(t *testing.T) {
	adapter := &firestoreIndexAdapter{
		id: &krm.FirestoreIndexIdentity{
			Project:         "my-project",
			Database:        "my-database",
			CollectionGroup: "Customer",
			Index:           "existing-index-id",
		},
		acquisition: true,
		desired: &pb.Index{
			Fields: []*pb.Index_IndexField{
				indexOrderField("email", pb.Index_IndexField_ASCENDING),
			},
		},
		actual: &pb.Index{
			Fields: []*pb.Index_IndexField{
				indexOrderField("email", pb.Index_IndexField_DESCENDING),
				indexOrderField("__name__", pb.Index_IndexField_DESCENDING),
			},
		},
	}

	err := adapter.Update(context.Background(), nil)
	if err == nil {
		t.Fatal("Update() succeeded for a mismatched acquired index, want definition mismatch error")
	}
	if !strings.Contains(err.Error(), "existing index definition does not match spec") {
		t.Fatalf("Update() error = %q, want definition mismatch error", err)
	}
}
