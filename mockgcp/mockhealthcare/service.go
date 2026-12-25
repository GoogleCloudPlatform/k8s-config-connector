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

package mockhealthcare

import (
	"context"
	"net/http"
	"strings"
	"sync"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/httpmux"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/operations"
	pb "github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/generated/mockgcp/cloud/healthcare/v1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/mockgcpregistry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
	"google.golang.org/grpc"
)

func init() {
	mockgcpregistry.Register(New)
}

// MockService represents a mocked healthcare service.
type MockService struct {
	*common.MockEnvironment
	storage    storage.Storage
	operations *operations.Operations

	datasetsMu            sync.Mutex
	uninitializedDatasets map[string]bool
}

// New creates a MockService.
func New(env *common.MockEnvironment, storage storage.Storage) mockgcpregistry.MockService {
	s := &MockService{
		MockEnvironment:       env,
		storage:               storage,
		operations:            operations.NewOperationsService(storage),
		uninitializedDatasets: make(map[string]bool),
	}
	return s
}

func (s *MockService) ExpectedHosts() []string {
	return []string{"healthcare.googleapis.com"}
}

func (s *MockService) Register(grpcServer *grpc.Server) {
	pb.RegisterProjectsLocationsDatasetsServerServer(grpcServer, &datasetsServer{MockService: s})
	pb.RegisterProjectsLocationsDatasetsConsentStoresServerServer(grpcServer, &consentStoresServer{MockService: s})
}

func (s *MockService) NewHTTPMux(ctx context.Context, conn *grpc.ClientConn) (http.Handler, error) {
	mux, err := httpmux.NewServeMux(ctx, conn, httpmux.Options{},
		pb.RegisterProjectsLocationsDatasetsServerHandler,
		pb.RegisterProjectsLocationsDatasetsConsentStoresServerHandler,
		s.operations.RegisterOperationsPath("/v1/{prefix=**}/operations/{name}"),
	)
	if err != nil {
		return nil, err
	}

	mux.RewriteError = func(ctx context.Context, error *httpmux.ErrorResponse) {
		if error.Code == 404 {
			error.Errors = nil
		}
	}

	rewriteBetaToV1 := func(w http.ResponseWriter, r *http.Request) {
		u := r.URL
		if strings.HasPrefix(u.Path, "/v1beta1/") {
			u2 := *u
			u2.Path = "/v1/" + strings.TrimPrefix(u.Path, "/v1beta1/")
			r = httpmux.RewriteRequest(r, &u2)
		}

		if r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/operations/") {
			parts := strings.Split(r.URL.Path, "/operations/")
			datasetFQN := strings.TrimPrefix(parts[0], "/v1/")
			s.datasetsMu.Lock()
			delete(s.uninitializedDatasets, datasetFQN)
			s.datasetsMu.Unlock()
		}

		mux.ServeHTTP(w, r)
	}

	return http.HandlerFunc(rewriteBetaToV1), nil
}
