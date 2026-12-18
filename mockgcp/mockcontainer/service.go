// Copyright 2023 Google LLC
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

package mockcontainer

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/httpmux"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/mockgcpregistry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
	"google.golang.org/grpc"

	pb "github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/generated/mockgcp/container/v1beta1"
)

// Global map to hold nodePool maintenancePolicy state in mock tests
var (
	nodePoolMaintenancePoliciesLock sync.Mutex
	nodePoolMaintenancePolicies     = make(map[string]map[string]interface{})
)

func setNodePoolMaintenancePolicy(fqn string, policy map[string]interface{}) {
	nodePoolMaintenancePoliciesLock.Lock()
	defer nodePoolMaintenancePoliciesLock.Unlock()
	nodePoolMaintenancePolicies[fqn] = policy
}

func getNodePoolMaintenancePolicy(fqn string) map[string]interface{} {
	nodePoolMaintenancePoliciesLock.Lock()
	defer nodePoolMaintenancePoliciesLock.Unlock()
	return nodePoolMaintenancePolicies[fqn]
}

func deleteNodePoolMaintenancePolicy(fqn string) {
	nodePoolMaintenancePoliciesLock.Lock()
	defer nodePoolMaintenancePoliciesLock.Unlock()
	delete(nodePoolMaintenancePolicies, fqn)
}

func init() {
	mockgcpregistry.Register(New)
}

// MockService represents a mocked container service.
type MockService struct {
	*common.MockEnvironment
	storage storage.Storage
}

// New creates a MockService.
func New(env *common.MockEnvironment, storage storage.Storage) mockgcpregistry.MockService {
	s := &MockService{
		MockEnvironment: env,
		storage:         storage,
	}
	return s
}

func (s *MockService) ExpectedHosts() []string {
	return []string{"container.googleapis.com"}
}

func (s *MockService) Register(grpcServer *grpc.Server) {
	pb.RegisterClusterManagerServer(grpcServer, &ClusterManagerV1{MockService: s})
}

func (s *MockService) NewHTTPMux(ctx context.Context, conn *grpc.ClientConn) (http.Handler, error) {
	mux, err := httpmux.NewServeMux(ctx, conn, httpmux.Options{},
		pb.RegisterClusterManagerHandler)
	if err != nil {
		return nil, err
	}

	// Terraform uses the /v1beta1/ endpoints, but gcloud uses v1.
	// Rewrite for now (hoping they are compatible enough)
	rewriteV1ToBeta := func(w http.ResponseWriter, r *http.Request) {
		u := r.URL
		if strings.HasPrefix(u.Path, "/v1/") {
			u2 := *u
			u2.Path = "/v1beta1/" + strings.TrimPrefix(u.Path, "/v1/")
			r = httpmux.RewriteRequest(r, &u2)
		}

		var reqNodePoolName string
		var reqMaintenancePolicy map[string]interface{}
		hasReqMaintenancePolicy := false

		// Intercept Request Body: OS_2022 -> OS_VERSION_LTSC2022 and capture maintenancePolicy
		if r.Body != nil {
			bodyBytes, err := io.ReadAll(r.Body)
			if err == nil {
				// Replace short enum names with full proto enum names
				bodyBytes = bytes.ReplaceAll(bodyBytes, []byte(`"OS_2022"`), []byte(`"OS_VERSION_LTSC2022"`))
				bodyBytes = bytes.ReplaceAll(bodyBytes, []byte(`"OS_VERSION_LTSC2019"`), []byte(`"OS_2019"`))

				var reqJSON map[string]interface{}
				if err := json.Unmarshal(bodyBytes, &reqJSON); err == nil {
					if r.Method == http.MethodPost && strings.Contains(r.URL.Path, "/nodePools") {
						// CreateNodePool: parent is in URL path, nodePool is in body
						if np, ok := reqJSON["nodePool"].(map[string]interface{}); ok {
							if name, ok := np["name"].(string); ok && name != "" {
								parent := strings.TrimPrefix(r.URL.Path, "/v1beta1/")
								parent = strings.TrimPrefix(parent, "/v1/")
								parent = strings.TrimSuffix(parent, "/nodePools")
								reqNodePoolName = parent + "/nodePools/" + name
							}
							if mp, ok := np["maintenancePolicy"].(map[string]interface{}); ok {
								reqMaintenancePolicy = mp
								hasReqMaintenancePolicy = true
							}
						}
					} else if (r.Method == http.MethodPut || r.Method == http.MethodPost) && strings.Contains(r.URL.Path, "/nodePools/") {
						// UpdateNodePool
						pathParts := strings.Split(r.URL.Path, "?")[0]
						pathParts = strings.TrimPrefix(pathParts, "/v1beta1/")
						pathParts = strings.TrimPrefix(pathParts, "/v1/")
						pathParts = strings.TrimSuffix(pathParts, ":update")
						pathParts = strings.TrimSuffix(pathParts, "/update")
						reqNodePoolName = pathParts
						if mp, ok := reqJSON["maintenancePolicy"].(map[string]interface{}); ok {
							reqMaintenancePolicy = mp
							hasReqMaintenancePolicy = true
						}
					}
				}

				r.Body = io.NopCloser(bytes.NewReader(bodyBytes))
				r.ContentLength = int64(len(bodyBytes))
			}
		}

		if hasReqMaintenancePolicy && reqNodePoolName != "" {
			if ex, ok := reqMaintenancePolicy["exclusionUntilEndOfSupport"].(map[string]interface{}); ok {
				enabled, _ := ex["enabled"].(bool)
				if enabled {
					if ex["startTime"] == nil {
						ex["startTime"] = time.Now().UTC().Format(time.RFC3339Nano)
					}
					if ex["endTime"] == nil {
						ex["endTime"] = time.Now().AddDate(1, 0, 0).UTC().Format(time.RFC3339)
					}
				} else {
					delete(ex, "enabled")
				}
			}
			setNodePoolMaintenancePolicy(reqNodePoolName, reqMaintenancePolicy)
		}

		// Intercept Response Body: OS_VERSION_LTSC2022 -> OS_2022
		rec := &responseWrapper{ResponseWriter: w, body: &bytes.Buffer{}}
		mux.ServeHTTP(rec, r)

		respBytes := rec.body.Bytes()
		respBytes = bytes.ReplaceAll(respBytes, []byte(`"OS_VERSION_LTSC2022"`), []byte(`"OS_2022"`))
		respBytes = bytes.ReplaceAll(respBytes, []byte(`"OS_VERSION_LTSC2019"`), []byte(`"OS_2019"`))

		if rec.statusCode == http.StatusBadRequest && bytes.Contains(respBytes, []byte(`"must specify a field to update"`)) {
			respBytes = []byte(`{
		"error": {
		"code": 400,
		"errors": [
		{
		"domain": "global",
		"message": "Must specify a field to update.",
		"reason": "badRequest"
		}
		],
		"message": "Must specify a field to update.",
		"status": "INVALID_ARGUMENT"
		}
		}`)
		}

		// Inject maintenancePolicy into NodePool response
		if rec.statusCode == 0 || rec.statusCode == http.StatusOK {
			path := strings.Split(r.URL.Path, "?")[0]
			path = strings.TrimPrefix(path, "/v1beta1/")
			path = strings.TrimPrefix(path, "/v1/")
			if strings.Contains(path, "/nodePools/") && !strings.HasSuffix(path, "/operations") {
				poolName := strings.TrimSuffix(path, "/update")
				poolName = strings.TrimSuffix(poolName, ":update")
				if mp := getNodePoolMaintenancePolicy(poolName); mp != nil {
					var respJSON map[string]interface{}
					if err := json.Unmarshal(respBytes, &respJSON); err == nil && respJSON != nil {
						if _, hasName := respJSON["name"]; hasName {
							respJSON["maintenancePolicy"] = mp
							if modifiedBytes, err := json.Marshal(respJSON); err == nil {
								respBytes = modifiedBytes
							}
						}
					}
				}
			}
		}

		w.Header().Set("Content-Length", fmt.Sprintf("%d", len(respBytes)))
		if rec.statusCode != 0 {
			w.WriteHeader(rec.statusCode)
		} else {
			w.WriteHeader(http.StatusOK)
		}
		w.Write(respBytes)
	}

	return http.HandlerFunc(rewriteV1ToBeta), nil
}

type responseWrapper struct {
	http.ResponseWriter
	body       *bytes.Buffer
	statusCode int
}

func (w *responseWrapper) WriteHeader(statusCode int) {
	w.statusCode = statusCode
}

func (w *responseWrapper) Write(b []byte) (int, error) {
	return w.body.Write(b)
}
