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

package mockbigquery

import (
	"context"
	"testing"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common"
	pb "github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/generated/mockgcp/cloud/bigquery/v2"
	rmpb "github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/generated/mockgcp/cloud/resourcemanager/v3"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/mockresourcemanager"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

type fakeServerTransportStream struct {
	header metadata.MD
}

func (f *fakeServerTransportStream) Method() string { return "/test" }
func (f *fakeServerTransportStream) SetHeader(md metadata.MD) error {
	f.header = metadata.Join(f.header, md)
	return nil
}
func (f *fakeServerTransportStream) SendHeader(md metadata.MD) error {
	f.header = metadata.Join(f.header, md)
	return nil
}
func (f *fakeServerTransportStream) SetTrailer(md metadata.MD) error { return nil }

func testGRPCContext() context.Context {
	return grpc.NewContextWithServerTransportStream(context.Background(), &fakeServerTransportStream{})
}

func newTestDatasetsServer(t *testing.T) *datasetsServer {
	t.Helper()
	st := storage.NewInMemoryStorage()
	if err := st.Create(context.Background(), "projects/test-project", &rmpb.Project{
		Name:      "projects/123456789012",
		ProjectId: "test-project",
	}); err != nil {
		t.Fatalf("seeding test project: %v", err)
	}
	env := &common.MockEnvironment{
		Projects: mockresourcemanager.NewProjectStore(st),
	}
	svc := New(env, st).(*MockService)
	return &datasetsServer{MockService: svc}
}

func TestDatasetsCRR_Lifecycle(t *testing.T) {
	ctx := testGRPCContext()
	srv := newTestDatasetsServer(t)

	projectID := "test-project"
	datasetID := "replicated_ds"

	t.Run("reject failoverReservationId on insert", func(t *testing.T) {
		_, err := srv.InsertDataset(ctx, &pb.InsertDatasetRequest{
			ProjectId: PtrTo(projectID),
			Dataset: &pb.Dataset{
				DatasetReference:      &pb.DatasetReference{DatasetId: PtrTo(datasetID)},
				Location:              PtrTo("US"),
				FailoverReservationId: PtrTo("admin-proj.res1"),
				Replicas: []*pb.Replica{
					{Id: PtrTo("us"), Location: PtrTo("US")},
					{Id: PtrTo("eu"), Location: PtrTo("EU")},
				},
			},
		})
		if status.Code(err) != codes.InvalidArgument {
			t.Fatalf("InsertDataset with failoverReservationId: got code %v (err=%v), want InvalidArgument", status.Code(err), err)
		}
	})

	t.Run("reject missing primary replica on insert", func(t *testing.T) {
		_, err := srv.InsertDataset(ctx, &pb.InsertDatasetRequest{
			ProjectId: PtrTo(projectID),
			Dataset: &pb.Dataset{
				DatasetReference: &pb.DatasetReference{DatasetId: PtrTo(datasetID)},
				Location:         PtrTo("US"),
				Replicas: []*pb.Replica{
					{Id: PtrTo("eu"), Location: PtrTo("EU")},
				},
			},
		})
		if status.Code(err) != codes.InvalidArgument {
			t.Fatalf("InsertDataset without primary replica: got code %v (err=%v), want InvalidArgument", status.Code(err), err)
		}
	})

	// Insert CMEK dataset with 2 replicas.
	kmsUS := "projects/test-project/locations/us/keyRings/kr/cryptoKeys/k-us"
	kmsEU := "projects/test-project/locations/eu/keyRings/kr/cryptoKeys/k-eu"
	kmsAsia := "projects/test-project/locations/asia-northeast1/keyRings/kr/cryptoKeys/k-asia"

	created, err := srv.InsertDataset(ctx, &pb.InsertDatasetRequest{
		ProjectId: PtrTo(projectID),
		Dataset: &pb.Dataset{
			DatasetReference: &pb.DatasetReference{DatasetId: PtrTo(datasetID)},
			Location:         PtrTo("US"),
			DefaultEncryptionConfiguration: &pb.EncryptionConfiguration{
				KmsKeyName: PtrTo(kmsUS),
			},
			Replicas: []*pb.Replica{
				{
					Id:             PtrTo("eu-replica"),
					Location:       PtrTo("eu"),
					ReplicaOptions: &pb.ReplicaOptions{DefaultKmsKeyName: PtrTo(kmsEU)},
				},
				{
					Id:             PtrTo("us-replica"),
					Location:       PtrTo("us"),
					ReplicaOptions: &pb.ReplicaOptions{DefaultKmsKeyName: PtrTo(kmsUS)},
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("InsertDataset failed: %v", err)
	}
	if len(created.Replicas) != 2 {
		t.Fatalf("expected 2 replicas, got %d", len(created.Replicas))
	}
	if created.Replicas[0].GetReplicaState() != "PRIMARY" || created.Replicas[0].GetLocation() != "US" || created.Replicas[0].GetId() != "us-replica" {
		t.Errorf("unexpected primary replica: %+v", created.Replicas[0])
	}
	if created.Replicas[0].ReplicaOptions != nil {
		t.Errorf("expected write-only replicaOptions to be stripped, got %+v", created.Replicas[0].ReplicaOptions)
	}
	if created.Replicas[1].GetReplicaState() != "SECONDARY" || created.Replicas[1].GetLocation() != "EU" || created.Replicas[1].GetId() != "eu-replica" {
		t.Errorf("unexpected secondary replica: %+v", created.Replicas[1])
	}
	if created.Replicas[1].BackfillCompletionTime == nil || created.Replicas[1].CreationTime == nil {
		t.Errorf("expected secondary replica timestamps to be populated: %+v", created.Replicas[1])
	}

	// GetDataset view gating: default/BASIC omits replicas; BASIC_REPLICA_METADATA_VIEW and FULL return them.
	for _, view := range []string{"", "DATASET_VIEW_UNSPECIFIED", "BASIC", "METADATA", "ACL"} {
		got, err := srv.GetDataset(ctx, &pb.GetDatasetRequest{
			ProjectId:   PtrTo(projectID),
			DatasetId:   PtrTo(datasetID),
			DatasetView: PtrTo(view),
		})
		if err != nil {
			t.Fatalf("GetDataset(view=%q) failed: %v", view, err)
		}
		if len(got.Replicas) != 0 {
			t.Errorf("GetDataset(view=%q) returned %d replicas, want 0", view, len(got.Replicas))
		}
	}
	for _, view := range []string{"BASIC_REPLICA_METADATA_VIEW", "FULL"} {
		got, err := srv.GetDataset(ctx, &pb.GetDatasetRequest{
			ProjectId:   PtrTo(projectID),
			DatasetId:   PtrTo(datasetID),
			DatasetView: PtrTo(view),
		})
		if err != nil {
			t.Fatalf("GetDataset(view=%q) failed: %v", view, err)
		}
		if len(got.Replicas) != 2 {
			t.Errorf("GetDataset(view=%q) returned %d replicas, want 2", view, len(got.Replicas))
		}
	}

	// PatchDataset: unrelated friendlyName update preserves defaultEncryptionConfiguration and replicas.
	patched, err := srv.PatchDataset(ctx, &pb.PatchDatasetRequest{
		ProjectId: PtrTo(projectID),
		DatasetId: PtrTo(datasetID),
		Dataset: &pb.Dataset{
			FriendlyName: PtrTo("updated-name"),
		},
	})
	if err != nil {
		t.Fatalf("PatchDataset(friendlyName) failed: %v", err)
	}
	if patched.GetDefaultEncryptionConfiguration().GetKmsKeyName() != kmsUS {
		t.Errorf("PatchDataset wiped defaultEncryptionConfiguration: got %q, want %q", patched.GetDefaultEncryptionConfiguration().GetKmsKeyName(), kmsUS)
	}
	if len(patched.Replicas) != 2 {
		t.Errorf("PatchDataset wiped replicas: got %d, want 2", len(patched.Replicas))
	}

	// PatchDataset: associate failoverReservationId and verify per-replica failoverReservationUri.
	patched, err = srv.PatchDataset(ctx, &pb.PatchDatasetRequest{
		ProjectId: PtrTo(projectID),
		DatasetId: PtrTo(datasetID),
		Dataset: &pb.Dataset{
			FailoverReservationId: PtrTo("admin-proj.dr-res"),
		},
	})
	if err != nil {
		t.Fatalf("PatchDataset(failoverReservationId) failed: %v", err)
	}
	if patched.GetFailoverReservationId() != "admin-proj.dr-res" {
		t.Errorf("failoverReservationId = %q, want admin-proj.dr-res", patched.GetFailoverReservationId())
	}
	if got := patched.Replicas[0].GetFailoverReservationUri(); got != "projects/admin-proj/locations/US/reservations/dr-res" {
		t.Errorf("primary failoverReservationUri = %q", got)
	}
	if got := patched.Replicas[1].GetFailoverReservationUri(); got != "projects/admin-proj/locations/EU/reservations/dr-res" {
		t.Errorf("secondary failoverReservationUri = %q", got)
	}

	// PatchDataset: add a 3rd replica.
	patched, err = srv.PatchDataset(ctx, &pb.PatchDatasetRequest{
		ProjectId: PtrTo(projectID),
		DatasetId: PtrTo(datasetID),
		Dataset: &pb.Dataset{
			Replicas: []*pb.Replica{
				{Id: PtrTo("us-replica"), Location: PtrTo("US")},
				{Id: PtrTo("eu-replica"), Location: PtrTo("EU")},
				{
					Id:             PtrTo("asia-replica"),
					Location:       PtrTo("asia-northeast1"),
					ReplicaOptions: &pb.ReplicaOptions{DefaultKmsKeyName: PtrTo(kmsAsia)},
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("PatchDataset(add 3rd replica) failed: %v", err)
	}
	if len(patched.Replicas) != 3 {
		t.Fatalf("expected 3 replicas after add, got %d", len(patched.Replicas))
	}

	// PatchDataset: reject dropping a replica while failoverReservationId is still attached.
	_, err = srv.PatchDataset(ctx, &pb.PatchDatasetRequest{
		ProjectId: PtrTo(projectID),
		DatasetId: PtrTo(datasetID),
		Dataset: &pb.Dataset{
			Replicas: []*pb.Replica{
				{Id: PtrTo("us-replica"), Location: PtrTo("US")},
				{Id: PtrTo("eu-replica"), Location: PtrTo("EU")},
			},
		},
	})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("dropping replica while failoverReservationId attached: got %v, want InvalidArgument", status.Code(err))
	}

	// DeleteDataset: reject while failoverReservationId is attached.
	_, err = srv.DeleteDataset(ctx, &pb.DeleteDatasetRequest{
		ProjectId: PtrTo(projectID),
		DatasetId: PtrTo(datasetID),
	})
	if status.Code(err) != codes.FailedPrecondition {
		t.Fatalf("DeleteDataset with failoverReservationId: got %v, want FailedPrecondition", status.Code(err))
	}

	// PatchDataset: clear failoverReservationId using empty string.
	patched, err = srv.PatchDataset(ctx, &pb.PatchDatasetRequest{
		ProjectId: PtrTo(projectID),
		DatasetId: PtrTo(datasetID),
		Dataset: &pb.Dataset{
			FailoverReservationId: PtrTo(""),
		},
	})
	if err != nil {
		t.Fatalf("PatchDataset(clear failoverReservationId) failed: %v", err)
	}
	if patched.GetFailoverReservationId() != "" {
		t.Errorf("expected failoverReservationId to be cleared, got %q", patched.GetFailoverReservationId())
	}
	for _, r := range patched.Replicas {
		if r.GetFailoverReservationUri() != "" {
			t.Errorf("expected failoverReservationUri cleared on %q, got %q", r.GetId(), r.GetFailoverReservationUri())
		}
	}

	// PatchDataset: reject dropping primary replica.
	_, err = srv.PatchDataset(ctx, &pb.PatchDatasetRequest{
		ProjectId: PtrTo(projectID),
		DatasetId: PtrTo(datasetID),
		Dataset: &pb.Dataset{
			Replicas: []*pb.Replica{
				{Id: PtrTo("eu-replica"), Location: PtrTo("EU")},
			},
		},
	})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("dropping primary replica: got %v, want InvalidArgument", status.Code(err))
	}

	// DeleteDataset: reject while secondary replicas still exist.
	_, err = srv.DeleteDataset(ctx, &pb.DeleteDatasetRequest{
		ProjectId: PtrTo(projectID),
		DatasetId: PtrTo(datasetID),
	})
	if status.Code(err) != codes.FailedPrecondition {
		t.Fatalf("DeleteDataset with secondary replicas: got %v, want FailedPrecondition", status.Code(err))
	}

	// Drop all secondary replicas (retain primary only).
	patched, err = srv.PatchDataset(ctx, &pb.PatchDatasetRequest{
		ProjectId: PtrTo(projectID),
		DatasetId: PtrTo(datasetID),
		Dataset: &pb.Dataset{
			Replicas: []*pb.Replica{
				{Id: PtrTo("us-replica"), Location: PtrTo("US")},
			},
		},
	})
	if err != nil {
		t.Fatalf("PatchDataset(drop secondaries) failed: %v", err)
	}
	if len(patched.Replicas) != 1 {
		t.Fatalf("expected 1 replica after dropping secondaries, got %d", len(patched.Replicas))
	}

	// DeleteDataset now succeeds!
	if _, err := srv.DeleteDataset(ctx, &pb.DeleteDatasetRequest{
		ProjectId: PtrTo(projectID),
		DatasetId: PtrTo(datasetID),
	}); err != nil {
		t.Fatalf("DeleteDataset after cleanup failed: %v", err)
	}
}

func TestDatasetsNonCRR_Unchanged(t *testing.T) {
	ctx := testGRPCContext()
	srv := newTestDatasetsServer(t)

	projectID := "test-project"
	datasetID := "plain_ds"

	created, err := srv.InsertDataset(ctx, &pb.InsertDatasetRequest{
		ProjectId: PtrTo(projectID),
		Dataset: &pb.Dataset{
			DatasetReference: &pb.DatasetReference{DatasetId: PtrTo(datasetID)},
		},
	})
	if err != nil {
		t.Fatalf("InsertDataset failed: %v", err)
	}
	if len(created.Replicas) != 0 {
		t.Errorf("expected no replicas on non-CRR dataset, got %d", len(created.Replicas))
	}

	if _, err := srv.DeleteDataset(ctx, &pb.DeleteDatasetRequest{
		ProjectId: PtrTo(projectID),
		DatasetId: PtrTo(datasetID),
	}); err != nil {
		t.Fatalf("DeleteDataset on non-CRR dataset failed: %v", err)
	}
}
