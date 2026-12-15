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

package mockgeminidataanalytics

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
)

type mockProjectStore struct {
	projectsByID     map[string]*projects.ProjectData
	projectsByNumber map[string]*projects.ProjectData
}

func (m *mockProjectStore) GetProject(projectName *projects.ProjectName) (*projects.ProjectData, error) {
	return m.GetProjectByID(projectName.ProjectID)
}

func (m *mockProjectStore) GetProjectByID(projectID string) (*projects.ProjectData, error) {
	project, found := m.projectsByID[projectID]
	if !found {
		return nil, status.Errorf(codes.NotFound, "project %q not found", projectID)
	}
	return project, nil
}

func (m *mockProjectStore) GetProjectByNumber(projectNumberAsString string) (*projects.ProjectData, error) {
	project, found := m.projectsByNumber[projectNumberAsString]
	if !found {
		return nil, status.Errorf(codes.NotFound, "project %q not found", projectNumberAsString)
	}
	return project, nil
}

func (m *mockProjectStore) GetProjectByIDOrNumber(projectIDOrNumber string) (*projects.ProjectData, error) {
	if project, found := m.projectsByID[projectIDOrNumber]; found {
		return project, nil
	}
	if project, found := m.projectsByNumber[projectIDOrNumber]; found {
		return project, nil
	}
	return nil, status.Errorf(codes.NotFound, "project %q not found", projectIDOrNumber)
}

func TestServiceCreation(t *testing.T) {
	env := &common.MockEnvironment{}
	st := storage.NewInMemoryStorage()
	svc := New(env, st)
	if svc == nil {
		t.Fatalf("expected New() to return a non-nil MockService")
	}
	expectedHosts := svc.ExpectedHosts()
	expected := []string{
		"geminidataanalytics.googleapis.com",
		"geminidataanalytics.{location}.rep.googleapis.com",
		"geminidataanalytics.{location}.rep.googleapis.com:443",
	}
	if !reflect.DeepEqual(expectedHosts, expected) {
		t.Errorf("unexpected expected hosts: got %v, want %v", expectedHosts, expected)
	}
}

func TestHostLocationValidation(t *testing.T) {
	ctx := context.Background()
	env := &common.MockEnvironment{
		Projects: &mockProjectStore{
			projectsByID: map[string]*projects.ProjectData{
				"p1": {
					Number: 1234567890,
					ID:     "p1",
				},
			},
			projectsByNumber: map[string]*projects.ProjectData{
				"1234567890": {
					Number: 1234567890,
					ID:     "p1",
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

	handler, err := svc.NewHTTPMux(ctx, conn)
	if err != nil {
		t.Fatalf("NewHTTPMux failed: %v", err)
	}

	tests := []struct {
		name       string
		host       string
		path       string
		wantStatus int
		wantError  bool
		wantMsg    string
	}{
		{
			name:       "valid global request to geminidataanalytics.googleapis.com",
			host:       "geminidataanalytics.googleapis.com",
			path:       "/v1/projects/p1/locations/global/dataAgents/a1",
			wantStatus: http.StatusNotFound, // Passed through to service, resource not found
			wantError:  false,
		},
		{
			name:       "valid global request with port to geminidataanalytics.googleapis.com:443",
			host:       "geminidataanalytics.googleapis.com:443",
			path:       "/v1/projects/p1/locations/global/dataAgents/a1",
			wantStatus: http.StatusNotFound,
			wantError:  false,
		},
		{
			name:       "valid us request to geminidataanalytics.us.rep.googleapis.com",
			host:       "geminidataanalytics.us.rep.googleapis.com",
			path:       "/v1/projects/p1/locations/us/dataAgents/a1",
			wantStatus: http.StatusNotFound, // Passed through to service, resource not found
			wantError:  false,
		},
		{
			name:       "valid us-central1 request to geminidataanalytics.us-central1.rep.googleapis.com:443",
			host:       "geminidataanalytics.us-central1.rep.googleapis.com:443",
			path:       "/v1/projects/p1/locations/us-central1/dataAgents/a1",
			wantStatus: http.StatusNotFound,
			wantError:  false,
		},
		{
			name:       "mismatched us request to geminidataanalytics.googleapis.com returns 400",
			host:       "geminidataanalytics.googleapis.com",
			path:       "/v1/projects/p1/locations/us/dataAgents/a1",
			wantStatus: http.StatusBadRequest,
			wantError:  true,
			wantMsg:    `Incorrect API endpoint used. The current endpoint can only serve traffic from "global" region, but got "us" region from the API request. Please use "https://geminidataanalytics.us.rep.googleapis.com" endpoint to send your API request.`,
		},
		{
			name:       "mismatched global request to geminidataanalytics.us.rep.googleapis.com returns 400",
			host:       "geminidataanalytics.us.rep.googleapis.com",
			path:       "/v1/projects/p1/locations/global/dataAgents/a1",
			wantStatus: http.StatusBadRequest,
			wantError:  true,
			wantMsg:    `Incorrect API endpoint used. The current endpoint can only serve traffic from "us" region, but got "global" region from the API request. Please use "https://geminidataanalytics.googleapis.com" endpoint to send your API request.`,
		},
		{
			name:       "mismatched europe-west1 request to geminidataanalytics.us.rep.googleapis.com returns 400",
			host:       "geminidataanalytics.us.rep.googleapis.com",
			path:       "/v1/projects/p1/locations/europe-west1/dataAgents/a1",
			wantStatus: http.StatusBadRequest,
			wantError:  true,
			wantMsg:    `Incorrect API endpoint used. The current endpoint can only serve traffic from "us" region, but got "europe-west1" region from the API request. Please use "https://geminidataanalytics.europe-west1.rep.googleapis.com" endpoint to send your API request.`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.path, nil)
			req.Host = tc.host
			rec := httptest.NewRecorder()

			handler.ServeHTTP(rec, req)

			if rec.Code != tc.wantStatus {
				t.Fatalf("status code = %d, want %d; body: %s", rec.Code, tc.wantStatus, rec.Body.String())
			}

			if tc.wantError {
				var body struct {
					Error struct {
						Code    int    `json:"code"`
						Message string `json:"message"`
						Status  string `json:"status"`
					} `json:"error"`
				}
				if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
					t.Fatalf("failed to parse error response: %v", err)
				}
				if body.Error.Code != http.StatusBadRequest {
					t.Errorf("error.code = %d, want %d", body.Error.Code, http.StatusBadRequest)
				}
				if body.Error.Status != "INVALID_ARGUMENT" {
					t.Errorf("error.status = %q, want INVALID_ARGUMENT", body.Error.Status)
				}
				if tc.wantMsg != "" && body.Error.Message != tc.wantMsg {
					t.Errorf("error.message = %q, want %q", body.Error.Message, tc.wantMsg)
				}
			}
		})
	}
}
