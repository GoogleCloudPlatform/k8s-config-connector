// Copyright 2024 Google LLC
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

package mocksql

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"

	sqlpb "cloud.google.com/go/sql/apiv1/sqlpb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/httpmux"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	gw_v1 "github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/generated/google/cloud/sql/v1"
	pb "github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/generated/mockgcp/cloud/sql/v1beta4"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/mockgcpregistry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
	"google.golang.org/grpc"
)

func init() {
	mockgcpregistry.Register(New)
}

type instanceDiskSettings struct {
	dataDiskType                  string
	dataDiskProvisionedIops       string
	dataDiskProvisionedThroughput string
}

// MockService represents a mocked sql service.
type MockService struct {
	storage storage.Storage

	projects   projects.ProjectStore
	operations *operations

	users *sqlUsersService

	diskSettingsLock sync.Mutex
	diskSettings     map[string]*instanceDiskSettings
}

// New creates a MockService.
func New(env *common.MockEnvironment, storage storage.Storage) mockgcpregistry.MockService {
	s := &MockService{
		storage:      storage,
		projects:     env.Projects,
		operations:   &operations{storage: storage},
		diskSettings: make(map[string]*instanceDiskSettings),
	}
	return s
}

func (s *MockService) ExpectedHosts() []string {
	return []string{"sqladmin.googleapis.com"}
}

func (s *MockService) Register(grpcServer *grpc.Server) {
	s.users = &sqlUsersService{MockService: s}
	pb.RegisterSqlDatabasesServiceServer(grpcServer, &sqlDatabaseServer{MockService: s})
	pb.RegisterSqlInstancesServiceServer(grpcServer, &sqlInstancesService{MockService: s})
	pb.RegisterSqlUsersServiceServer(grpcServer, s.users)
	pb.RegisterSqlOperationsServiceServer(grpcServer, &sqlOperationsService{MockService: s})
	pb.RegisterSqlSslCertsServiceServer(grpcServer, &sqlSslCertsServer{MockService: s})
	pb.RegisterSqlBackupRunsServiceServer(grpcServer, &sqlBackupRunsServer{MockService: s})
	sqlpb.RegisterBlueGreenDeploymentsServiceServer(grpcServer, &blueGreenDeploymentsServer{MockService: s})
}

func (s *MockService) NewHTTPMux(ctx context.Context, conn *grpc.ClientConn) (http.Handler, error) {
	mux, err := httpmux.NewServeMux(ctx, conn, httpmux.Options{},
		pb.RegisterSqlDatabasesServiceHandler,
		pb.RegisterSqlInstancesServiceHandler,
		pb.RegisterSqlUsersServiceHandler,
		pb.RegisterSqlOperationsServiceHandler,
		pb.RegisterSqlSslCertsServiceHandler,
		pb.RegisterSqlBackupRunsServiceHandler,
		gw_v1.RegisterBlueGreenDeploymentsServiceHandler)
	if err != nil {
		return nil, err
	}

	mux.RewriteError = func(ctx context.Context, error *httpmux.ErrorResponse) {
		if error.Code == 404 {
			for errIdx := range error.Errors {
				if strings.HasPrefix(error.Errors[errIdx].Message, "databaseInstance") {
					error.Errors[errIdx].Message = "The Cloud SQL instance does not exist."
					error.Errors[errIdx].Reason = "instanceDoesNotExist"
				}
			}
			if strings.HasPrefix(error.Message, "databaseInstance") {
				error.Message = "The Cloud SQL instance does not exist."
				error.Status = ""
			}
		}
	}

	handleRequest := func(w http.ResponseWriter, r *http.Request) {
		u := r.URL
		if strings.HasPrefix(u.Path, "/v1/projects/") && !strings.Contains(u.Path, "/blueGreenDeployments") {
			u2 := *u
			u2.Path = "/sql/v1beta4/projects/" + strings.TrimPrefix(u.Path, "/v1/projects/")
			r = httpmux.RewriteRequest(r, &u2)
		}

		path := r.URL.Path
		// Intercept request body to capture dataDiskProvisionedIops, dataDiskProvisionedThroughput, dataDiskType
		if r.Body != nil && (r.Method == http.MethodPost || r.Method == http.MethodPut || r.Method == http.MethodPatch) {
			bodyBytes, err := io.ReadAll(r.Body)
			if err == nil {
				r.Body = io.NopCloser(bytes.NewReader(bodyBytes))
				var reqMap map[string]any
				if err := json.Unmarshal(bodyBytes, &reqMap); err == nil {
					name, _ := reqMap["name"].(string)
					if name == "" && strings.Contains(path, "/instances/") {
						parts := strings.Split(path, "/instances/")
						if len(parts) > 1 {
							name = strings.Split(parts[1], "/")[0]
							name = strings.Split(name, "?")[0]
						}
					}
					if name != "" {
						if settings, ok := reqMap["settings"].(map[string]any); ok {
							s.diskSettingsLock.Lock()
							ds := s.diskSettings[name]
							if ds == nil {
								ds = &instanceDiskSettings{}
								s.diskSettings[name] = ds
							}
							if dt, ok := settings["dataDiskType"].(string); ok && dt != "" {
								ds.dataDiskType = dt
							}
							if iops, ok := settings["dataDiskProvisionedIops"].(string); ok && iops != "" {
								ds.dataDiskProvisionedIops = iops
							} else if iopsNum, ok := settings["dataDiskProvisionedIops"].(float64); ok {
								ds.dataDiskProvisionedIops = fmt.Sprintf("%.0f", iopsNum)
							}
							if tp, ok := settings["dataDiskProvisionedThroughput"].(string); ok && tp != "" {
								ds.dataDiskProvisionedThroughput = tp
							} else if tpNum, ok := settings["dataDiskProvisionedThroughput"].(float64); ok {
								ds.dataDiskProvisionedThroughput = fmt.Sprintf("%.0f", tpNum)
							}
							s.diskSettingsLock.Unlock()
						}
					}
				}
			}
		}

		if r.Method == http.MethodDelete && strings.Contains(path, "/instances/") {
			parts := strings.Split(path, "/instances/")
			if len(parts) > 1 {
				name := strings.Split(parts[1], "/")[0]
				name = strings.Split(name, "?")[0]
				s.diskSettingsLock.Lock()
				delete(s.diskSettings, name)
				s.diskSettingsLock.Unlock()
			}
		}

		rec := &sqlResponseWrapper{ResponseWriter: w}
		mux.ServeHTTP(rec, r)

		respBytes := rec.body.Bytes()
		if len(respBytes) > 0 {
			var respMap map[string]any
			if err := json.Unmarshal(respBytes, &respMap); err == nil && respMap["kind"] == "sql#instance" {
				name, _ := respMap["name"].(string)
				s.diskSettingsLock.Lock()
				ds := s.diskSettings[name]
				s.diskSettingsLock.Unlock()
				if ds != nil {
					settings, ok := respMap["settings"].(map[string]any)
					if !ok {
						settings = make(map[string]any)
						respMap["settings"] = settings
					}
					if ds.dataDiskType != "" {
						settings["dataDiskType"] = ds.dataDiskType
					}
					if ds.dataDiskProvisionedIops != "" {
						settings["dataDiskProvisionedIops"] = ds.dataDiskProvisionedIops
					}
					if ds.dataDiskProvisionedThroughput != "" {
						settings["dataDiskProvisionedThroughput"] = ds.dataDiskProvisionedThroughput
					}
					if modified, err := json.Marshal(respMap); err == nil {
						respBytes = modified
					}
				}
			}
		}
		w.Write(respBytes)
	}

	return http.HandlerFunc(handleRequest), nil
}

type sqlResponseWrapper struct {
	http.ResponseWriter
	body       bytes.Buffer
	statusCode int
}

func (w *sqlResponseWrapper) WriteHeader(statusCode int) {
	w.statusCode = statusCode
	w.ResponseWriter.WriteHeader(statusCode)
}

func (w *sqlResponseWrapper) Write(b []byte) (int, error) {
	if w.statusCode == 0 {
		w.statusCode = 200
	}
	return w.body.Write(b)
}
