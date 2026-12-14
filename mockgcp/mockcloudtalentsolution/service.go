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

package mockcloudtalentsolution

import (
	"context"
	"net/http"
	"regexp"
	"sync"

	"google.golang.org/grpc"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/mockgcpregistry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
)

func init() {
	mockgcpregistry.Register(New)
}

// MockService represents a mocked cloudtalentsolution service.
type MockService struct {
	*common.MockEnvironment
	storage storage.Storage

	mu        sync.Mutex
	tenants   map[string]*Tenant
	companies map[string]*Company
}

// New creates a MockService.
func New(env *common.MockEnvironment, storage storage.Storage) mockgcpregistry.MockService {
	s := &MockService{
		MockEnvironment: env,
		storage:         storage,
		tenants:         make(map[string]*Tenant),
		companies:       make(map[string]*Company),
	}
	return s
}

func (s *MockService) ExpectedHosts() []string {
	return []string{"jobs.googleapis.com"}
}

func (s *MockService) Register(grpcServer *grpc.Server) {
	// Not registering gRPC server, we will handle HTTP directly
}

func (s *MockService) NewHTTPMux(ctx context.Context, conn *grpc.ClientConn) (http.Handler, error) {
	mux := http.NewServeMux()
	s.registerHandlers(mux)
	return mux, nil
}

func (s *MockService) registerHandlers(mux *http.ServeMux) {
	mux.HandleFunc("/v4/projects/", s.handleTalentRequest)
}

func (s *MockService) handleTalentRequest(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path

	// Regular expression for /v4/projects/{project}/tenants
	tenantsRegex := regexp.MustCompile(`^/v4/projects/([^/]+)/tenants$`)
	// Regular expression for /v4/projects/{project}/tenants/{tenant}
	tenantRegex := regexp.MustCompile(`^/v4/projects/([^/]+)/tenants/([^/]+)$`)
	// Regular expression for /v4/projects/{project}/tenants/{tenant}/companies
	companiesRegex := regexp.MustCompile(`^/v4/projects/([^/]+)/tenants/([^/]+)/companies$`)
	// Regular expression for /v4/projects/{project}/tenants/{tenant}/companies/{company}
	companyRegex := regexp.MustCompile(`^/v4/projects/([^/]+)/tenants/([^/]+)/companies/([^/]+)$`)

	w.Header().Set("Content-Type", "application/json")

	if matches := companyRegex.FindStringSubmatch(path); len(matches) > 0 {
		s.handleCompany(w, r, matches[1], matches[2], matches[3])
		return
	}

	if matches := companiesRegex.FindStringSubmatch(path); len(matches) > 0 {
		s.handleCompanies(w, r, matches[1], matches[2])
		return
	}

	if matches := tenantRegex.FindStringSubmatch(path); len(matches) > 0 {
		s.handleTenant(w, r, matches[1], matches[2])
		return
	}

	if matches := tenantsRegex.FindStringSubmatch(path); len(matches) > 0 {
		s.handleTenants(w, r, matches[1])
		return
	}

	w.WriteHeader(http.StatusNotFound)
}
