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

package mockdiscoveryengine

import (
	"context"
	"net"
	"testing"
	"time"

	pb "cloud.google.com/go/discoveryengine/apiv1/discoveryenginepb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/fieldmaskpb"
)

func TestDataConnectorLifecycle(t *testing.T) {
	ctx := context.Background()
	env := &common.MockEnvironment{
		Projects: &mockProjectStore{
			projectsByID: map[string]*projects.ProjectData{
				"test-project": {
					Number: 1234567890,
					ID:     "test-project",
				},
			},
			projectsByNumber: map[string]*projects.ProjectData{
				"1234567890": {
					Number: 1234567890,
					ID:     "test-project",
				},
			},
		},
	}
	st := storage.NewInMemoryStorage()
	svc := New(env, st)

	grpcServer := grpc.NewServer()
	svc.Register(grpcServer)

	buffer := 1024 * 1024
	lis := bufconn.Listen(buffer)
	go func() {
		_ = grpcServer.Serve(lis)
	}()
	t.Cleanup(func() {
		grpcServer.Stop()
		lis.Close()
	})

	conn, err := grpc.DialContext(ctx, "",
		grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) {
			return lis.Dial()
		}),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		t.Fatalf("failed to dial bufnet: %v", err)
	}
	t.Cleanup(func() { conn.Close() })

	dcClient := pb.NewDataConnectorServiceClient(conn)
	ccClient := pb.NewCollectionServiceClient(conn)

	// SetUpDataConnector
	setUpReq := &pb.SetUpDataConnectorRequest{
		Parent:                "projects/test-project/locations/global",
		CollectionId:          "test-coll",
		CollectionDisplayName: "Test Collection",
		DataConnector: &pb.DataConnector{
			DataSource:      "google_drive",
			RefreshInterval: durationpb.New(3600 * time.Second),
		},
	}
	op, err := dcClient.SetUpDataConnector(ctx, setUpReq)
	if err != nil {
		t.Fatalf("SetUpDataConnector failed: %v", err)
	}
	if op == nil {
		t.Fatalf("expected non-nil Operation")
	}

	// GetDataConnector
	getReq := &pb.GetDataConnectorRequest{
		Name: "projects/test-project/locations/global/collections/test-coll/dataConnector",
	}
	got, err := dcClient.GetDataConnector(ctx, getReq)
	if err != nil {
		t.Fatalf("GetDataConnector failed: %v", err)
	}
	if got.GetDataSource() != "google_drive" {
		t.Errorf("dataSource = %q, want google_drive", got.GetDataSource())
	}
	if got.GetState() != pb.DataConnector_CREATING {
		t.Errorf("state = %v, want CREATING", got.GetState())
	}

	// UpdateDataConnector
	updateReq := &pb.UpdateDataConnectorRequest{
		DataConnector: &pb.DataConnector{
			Name:            "projects/test-project/locations/global/collections/test-coll/dataConnector",
			RefreshInterval: durationpb.New(7200 * time.Second),
		},
		UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"refresh_interval"}},
	}
	updated, err := dcClient.UpdateDataConnector(ctx, updateReq)
	if err != nil {
		t.Fatalf("UpdateDataConnector failed: %v", err)
	}
	if updated.GetRefreshInterval().GetSeconds() != 7200 {
		t.Errorf("refreshInterval = %d, want 7200", updated.GetRefreshInterval().GetSeconds())
	}

	// DeleteCollection
	delReq := &pb.DeleteCollectionRequest{
		Name: "projects/test-project/locations/global/collections/test-coll",
	}
	delOp, err := ccClient.DeleteCollection(ctx, delReq)
	if err != nil {
		t.Fatalf("DeleteCollection failed: %v", err)
	}
	if delOp == nil {
		t.Fatalf("expected non-nil Operation for DeleteCollection")
	}

	// Verify GetDataConnector now returns NOT_FOUND
	_, err = dcClient.GetDataConnector(ctx, getReq)
	if status.Code(err) != codes.NotFound {
		t.Fatalf("expected NotFound after delete, got %v", err)
	}
}
