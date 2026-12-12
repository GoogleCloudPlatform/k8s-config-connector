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

package mockbigqueryreservation

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	pb "cloud.google.com/go/bigquery/reservation/apiv1/reservationpb"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
	"google.golang.org/protobuf/proto"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
)

type mockProjectStore struct {
	projectsByID     map[string]*projects.ProjectData
	projectsByNumber map[string]*projects.ProjectData
}

func (m *mockProjectStore) GetProject(project *projects.ProjectName) (*projects.ProjectData, error) {
	return m.GetProjectByIDOrNumber(project.OriginalValue)
}

func (m *mockProjectStore) GetProjectByID(projectID string) (*projects.ProjectData, error) {
	if p, ok := m.projectsByID[projectID]; ok {
		return p, nil
	}
	return nil, status.Errorf(codes.NotFound, "project %q not found", projectID)
}

func (m *mockProjectStore) GetProjectByNumber(projectNumberAsString string) (*projects.ProjectData, error) {
	if p, ok := m.projectsByNumber[projectNumberAsString]; ok {
		return p, nil
	}
	return nil, status.Errorf(codes.NotFound, "project %q not found", projectNumberAsString)
}

func (m *mockProjectStore) GetProjectByIDOrNumber(projectIDOrNumber string) (*projects.ProjectData, error) {
	if p, ok := m.projectsByID[projectIDOrNumber]; ok {
		return p, nil
	}
	if p, ok := m.projectsByNumber[projectIDOrNumber]; ok {
		return p, nil
	}
	return nil, status.Errorf(codes.NotFound, "project %q not found", projectIDOrNumber)
}

func newTestMockService() *MockService {
	project := &projects.ProjectData{
		Number: 1234567890,
		ID:     "test-project",
	}
	env := &common.MockEnvironment{
		Projects: &mockProjectStore{
			projectsByID: map[string]*projects.ProjectData{
				"test-project": project,
			},
			projectsByNumber: map[string]*projects.ProjectData{
				"1234567890": project,
			},
		},
	}
	return &MockService{
		MockEnvironment: env,
		storage:         storage.NewInMemoryStorage(),
	}
}

func TestAssignmentBackgroundColumnMetadataIndex_GRPC(t *testing.T) {
	ctx := context.Background()
	svc := newTestMockService()
	srv := &ReservationV1{MockService: svc}

	parent1 := "projects/test-project/locations/us-west2/reservations/res-1"
	parent2 := "projects/test-project/locations/us-west2/reservations/res-2"
	assignmentID := "bg-col-metadata-index"
	wantName1 := parent1 + "/assignments/" + assignmentID
	wantName2 := parent2 + "/assignments/" + assignmentID

	created, err := srv.CreateAssignment(ctx, &pb.CreateAssignmentRequest{
		Parent:       parent1,
		AssignmentId: assignmentID,
		Assignment: &pb.Assignment{
			Assignee: "projects/test-project",
			JobType:  pb.Assignment_BACKGROUND_COLUMN_METADATA_INDEX,
		},
	})
	if err != nil {
		t.Fatalf("CreateAssignment() failed: %v", err)
	}
	if created.GetName() != wantName1 {
		t.Errorf("created.GetName() = %q, want %q", created.GetName(), wantName1)
	}
	if created.GetAssignee() != "projects/test-project" {
		t.Errorf("created.GetAssignee() = %q, want %q", created.GetAssignee(), "projects/test-project")
	}
	if created.GetJobType() != pb.Assignment_BACKGROUND_COLUMN_METADATA_INDEX {
		t.Errorf("created.GetJobType() = %v, want %v", created.GetJobType(), pb.Assignment_BACKGROUND_COLUMN_METADATA_INDEX)
	}
	if int32(created.GetJobType()) != 8 {
		t.Errorf("int32(created.GetJobType()) = %d, want 8", int32(created.GetJobType()))
	}
	if created.GetState() != pb.Assignment_ACTIVE {
		t.Errorf("created.GetState() = %v, want %v", created.GetState(), pb.Assignment_ACTIVE)
	}

	listed, err := srv.ListAssignments(ctx, &pb.ListAssignmentsRequest{Parent: parent1})
	if err != nil {
		t.Fatalf("ListAssignments(%q) failed: %v", parent1, err)
	}
	if len(listed.GetAssignments()) != 1 {
		t.Fatalf("len(listed.GetAssignments()) = %d, want 1", len(listed.GetAssignments()))
	}
	if listed.GetAssignments()[0].GetJobType() != pb.Assignment_BACKGROUND_COLUMN_METADATA_INDEX {
		t.Errorf("listed assignment JobType = %v, want %v", listed.GetAssignments()[0].GetJobType(), pb.Assignment_BACKGROUND_COLUMN_METADATA_INDEX)
	}

	moved, err := srv.MoveAssignment(ctx, &pb.MoveAssignmentRequest{
		Name:          wantName1,
		DestinationId: parent2,
	})
	if err != nil {
		t.Fatalf("MoveAssignment() failed: %v", err)
	}
	if moved.GetName() != wantName2 {
		t.Errorf("moved.GetName() = %q, want %q", moved.GetName(), wantName2)
	}
	if moved.GetJobType() != pb.Assignment_BACKGROUND_COLUMN_METADATA_INDEX {
		t.Errorf("moved.GetJobType() = %v, want %v", moved.GetJobType(), pb.Assignment_BACKGROUND_COLUMN_METADATA_INDEX)
	}

	listedAfterMoveOld, err := srv.ListAssignments(ctx, &pb.ListAssignmentsRequest{Parent: parent1})
	if err != nil {
		t.Fatalf("ListAssignments(%q) after move failed: %v", parent1, err)
	}
	if len(listedAfterMoveOld.GetAssignments()) != 0 {
		t.Errorf("len(listedAfterMoveOld.GetAssignments()) = %d, want 0", len(listedAfterMoveOld.GetAssignments()))
	}

	listedAfterMoveNew, err := srv.ListAssignments(ctx, &pb.ListAssignmentsRequest{Parent: parent2})
	if err != nil {
		t.Fatalf("ListAssignments(%q) after move failed: %v", parent2, err)
	}
	if len(listedAfterMoveNew.GetAssignments()) != 1 {
		t.Fatalf("len(listedAfterMoveNew.GetAssignments()) = %d, want 1", len(listedAfterMoveNew.GetAssignments()))
	}
	if listedAfterMoveNew.GetAssignments()[0].GetJobType() != pb.Assignment_BACKGROUND_COLUMN_METADATA_INDEX {
		t.Errorf("moved listed JobType = %v, want %v", listedAfterMoveNew.GetAssignments()[0].GetJobType(), pb.Assignment_BACKGROUND_COLUMN_METADATA_INDEX)
	}

	_, err = srv.UpdateAssignment(ctx, &pb.UpdateAssignmentRequest{
		Assignment: &pb.Assignment{
			Name:     wantName2,
			Assignee: "projects/test-project",
			JobType:  pb.Assignment_BACKGROUND_COLUMN_METADATA_INDEX,
			SchedulingPolicy: &pb.SchedulingPolicy{
				Concurrency: proto.Int64(10),
			},
		},
	})
	if status.Code(err) != codes.InvalidArgument {
		t.Errorf("UpdateAssignment with SchedulingPolicy and JobType code = %v, want %v (err=%v)", status.Code(err), codes.InvalidArgument, err)
	}

	if _, err := srv.DeleteAssignment(ctx, &pb.DeleteAssignmentRequest{Name: wantName2}); err != nil {
		t.Fatalf("DeleteAssignment() failed: %v", err)
	}

	listedAfterDelete, err := srv.ListAssignments(ctx, &pb.ListAssignmentsRequest{Parent: parent2})
	if err != nil {
		t.Fatalf("ListAssignments(%q) after delete failed: %v", parent2, err)
	}
	if len(listedAfterDelete.GetAssignments()) != 0 {
		t.Errorf("len(listedAfterDelete.GetAssignments()) = %d, want 0", len(listedAfterDelete.GetAssignments()))
	}
}

func decodeJSONMap(t *testing.T, body []byte) map[string]any {
	t.Helper()
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	var out map[string]any
	if err := dec.Decode(&out); err != nil {
		t.Fatalf("failed to decode JSON response %q: %v", string(body), err)
	}
	return out
}

func TestAssignmentBackgroundColumnMetadataIndex_HTTPMux(t *testing.T) {
	ctx := context.Background()
	svc := newTestMockService()

	grpcServer := grpc.NewServer()
	svc.Register(grpcServer)

	lis := bufconn.Listen(1024 * 1024)
	go func() {
		_ = grpcServer.Serve(lis)
	}()
	t.Cleanup(func() {
		grpcServer.Stop()
		_ = lis.Close()
	})

	conn, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) {
			return lis.Dial()
		}),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		t.Fatalf("failed to create bufconn gRPC client: %v", err)
	}
	t.Cleanup(func() {
		_ = conn.Close()
	})

	handler, err := svc.NewHTTPMux(ctx, conn)
	if err != nil {
		t.Fatalf("NewHTTPMux() failed: %v", err)
	}

	basePath := "/v1/projects/test-project/locations/us-west2/reservations/res-1/assignments"

	t.Run("string_enum_encoding", func(t *testing.T) {
		createReq := httptest.NewRequest(
			http.MethodPost,
			basePath+"?assignmentId=assign-str",
			strings.NewReader(`{"assignee":"projects/test-project","jobType":"BACKGROUND_COLUMN_METADATA_INDEX"}`),
		)
		createReq.Host = "bigqueryreservation.googleapis.com"
		createReq.Header.Set("Content-Type", "application/json")
		createRec := httptest.NewRecorder()
		handler.ServeHTTP(createRec, createReq)

		if createRec.Code != http.StatusOK {
			t.Fatalf("POST status = %d, want %d; body: %s", createRec.Code, http.StatusOK, createRec.Body.String())
		}
		created := decodeJSONMap(t, createRec.Body.Bytes())
		if got, _ := created["jobType"].(string); got != "BACKGROUND_COLUMN_METADATA_INDEX" {
			t.Errorf("POST jobType = %v, want %q", created["jobType"], "BACKGROUND_COLUMN_METADATA_INDEX")
		}
		if got, _ := created["state"].(string); got != "ACTIVE" {
			t.Errorf("POST state = %v, want %q", created["state"], "ACTIVE")
		}

		listReq := httptest.NewRequest(http.MethodGet, basePath, nil)
		listReq.Host = "bigqueryreservation.googleapis.com"
		listRec := httptest.NewRecorder()
		handler.ServeHTTP(listRec, listReq)

		if listRec.Code != http.StatusOK {
			t.Fatalf("GET list status = %d, want %d; body: %s", listRec.Code, http.StatusOK, listRec.Body.String())
		}
		listed := decodeJSONMap(t, listRec.Body.Bytes())
		items, ok := listed["assignments"].([]any)
		if !ok || len(items) != 1 {
			t.Fatalf("GET assignments = %v, want 1 entry", listed["assignments"])
		}
		item, ok := items[0].(map[string]any)
		if !ok {
			t.Fatalf("GET assignments[0] unexpected type %T", items[0])
		}
		if got, _ := item["jobType"].(string); got != "BACKGROUND_COLUMN_METADATA_INDEX" {
			t.Errorf("GET jobType = %v, want %q", item["jobType"], "BACKGROUND_COLUMN_METADATA_INDEX")
		}
		if got, _ := item["state"].(string); got != "ACTIVE" {
			t.Errorf("GET state = %v, want %q", item["state"], "ACTIVE")
		}

		deleteReq := httptest.NewRequest(http.MethodDelete, basePath+"/assign-str", nil)
		deleteReq.Host = "bigqueryreservation.googleapis.com"
		deleteRec := httptest.NewRecorder()
		handler.ServeHTTP(deleteRec, deleteReq)

		if deleteRec.Code != http.StatusOK {
			t.Fatalf("DELETE status = %d, want %d; body: %s", deleteRec.Code, http.StatusOK, deleteRec.Body.String())
		}
	})

	t.Run("int_enum_encoding", func(t *testing.T) {
		altQuery := "%24alt=json%3Benum-encoding%3Dint"

		createReq := httptest.NewRequest(
			http.MethodPost,
			basePath+"?"+altQuery+"&assignmentId=assign-int",
			strings.NewReader(`{"assignee":"projects/test-project","jobType":8}`),
		)
		createReq.Host = "bigqueryreservation.googleapis.com"
		createReq.Header.Set("Content-Type", "application/json")
		createRec := httptest.NewRecorder()
		handler.ServeHTTP(createRec, createReq)

		if createRec.Code != http.StatusOK {
			t.Fatalf("POST status = %d, want %d; body: %s", createRec.Code, http.StatusOK, createRec.Body.String())
		}
		created := decodeJSONMap(t, createRec.Body.Bytes())
		if got, ok := created["jobType"].(json.Number); !ok || got.String() != "8" {
			t.Errorf("POST jobType = %v (%T), want 8", created["jobType"], created["jobType"])
		}
		if got, ok := created["state"].(json.Number); !ok || got.String() != "2" {
			t.Errorf("POST state = %v (%T), want 2", created["state"], created["state"])
		}

		listReq := httptest.NewRequest(http.MethodGet, basePath+"?"+altQuery, nil)
		listReq.Host = "bigqueryreservation.googleapis.com"
		listRec := httptest.NewRecorder()
		handler.ServeHTTP(listRec, listReq)

		if listRec.Code != http.StatusOK {
			t.Fatalf("GET list status = %d, want %d; body: %s", listRec.Code, http.StatusOK, listRec.Body.String())
		}
		listed := decodeJSONMap(t, listRec.Body.Bytes())
		items, ok := listed["assignments"].([]any)
		if !ok || len(items) != 1 {
			t.Fatalf("GET assignments = %v, want 1 entry", listed["assignments"])
		}
		item, ok := items[0].(map[string]any)
		if !ok {
			t.Fatalf("GET assignments[0] unexpected type %T", items[0])
		}
		if got, ok := item["jobType"].(json.Number); !ok || got.String() != "8" {
			t.Errorf("GET jobType = %v (%T), want 8", item["jobType"], item["jobType"])
		}
		if got, ok := item["state"].(json.Number); !ok || got.String() != "2" {
			t.Errorf("GET state = %v (%T), want 2", item["state"], item["state"])
		}

		deleteReq := httptest.NewRequest(http.MethodDelete, basePath+"/assign-int?"+altQuery, nil)
		deleteReq.Host = "bigqueryreservation.googleapis.com"
		deleteRec := httptest.NewRecorder()
		handler.ServeHTTP(deleteRec, deleteReq)

		if deleteRec.Code != http.StatusOK {
			t.Fatalf("DELETE status = %d, want %d; body: %s", deleteRec.Code, http.StatusOK, deleteRec.Body.String())
		}
	})
}
