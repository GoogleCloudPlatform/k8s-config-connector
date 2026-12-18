// Copyright 2025 Google LLC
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

package mockdns

import (
	"bytes"
	"context"
	"net/http"
	"strings"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/httpmux"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/mockgcpregistry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
	"google.golang.org/grpc"

	pb "github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/generated/google/cloud/dns/v1"
)

func init() {
	mockgcpregistry.Register(New)
}

// MockService represents a mocked dns service.
type MockService struct {
	*common.MockEnvironment
	storage storage.Storage

	operations *dnsOperations

	managedZonesService       *managedZonesService
	resourceRecordSetsService *resourceRecordSetsService
	policiesService           *policiesService
	responsePoliciesService   *responsePoliciesService
	changesServer             *changesServer
}

// New creates a dnsService.
func New(env *common.MockEnvironment, storage storage.Storage) mockgcpregistry.MockService {
	s := &MockService{
		MockEnvironment: env,
		storage:         storage,
		operations:      newDNSOperationsService(storage),
	}
	s.resourceRecordSetsService = &resourceRecordSetsService{MockService: s}
	s.managedZonesService = &managedZonesService{MockService: s}
	s.policiesService = &policiesService{MockService: s}
	s.responsePoliciesService = &responsePoliciesService{MockService: s}
	s.changesServer = &changesServer{MockService: s}
	return s
}

func (s *MockService) ExpectedHosts() []string {
	return []string{"dns.googleapis.com"}
}

func (s *MockService) Register(grpcServer *grpc.Server) {
	pb.RegisterManagedZonesServerServer(grpcServer, s.managedZonesService)
	pb.RegisterManagedZoneOperationsServerServer(grpcServer, s.operations)
	pb.RegisterResourceRecordSetsServerServer(grpcServer, s.resourceRecordSetsService)
	pb.RegisterPoliciesServerServer(grpcServer, s.policiesService)
	pb.RegisterResponsePoliciesServerServer(grpcServer, s.responsePoliciesService)
	pb.RegisterChangesServerServer(grpcServer, s.changesServer)
}

func (s *MockService) NewHTTPMux(ctx context.Context, conn *grpc.ClientConn) (http.Handler, error) {
	mux, err := httpmux.NewServeMux(ctx, conn, httpmux.Options{},
		pb.RegisterManagedZonesServerHandler,
		pb.RegisterResourceRecordSetsServerHandler,
		pb.RegisterManagedZoneOperationsServerHandler,
		pb.RegisterPoliciesServerHandler,
		pb.RegisterResponsePoliciesServerHandler,
		pb.RegisterChangesServerHandler,
	)

	if err != nil {
		return nil, err
	}

	// Terraform uses the /v1beta2/ endpoints, but we prefer to implement v1.
	// Rewrite the the request (they seem to be compatible).
	rewriteBetaToV1 := func(w http.ResponseWriter, r *http.Request) {
		u := r.URL
		if strings.HasPrefix(u.Path, "/dns/v1beta2/") {
			u2 := *u
			u2.Path = "/dns/v1/" + strings.TrimPrefix(u.Path, "/dns/v1beta2/")
			r = httpmux.RewriteRequest(r, &u2)
		}

		wrapper := &dnsResponseWrapper{
			header: make(http.Header),
		}
		mux.ServeHTTP(wrapper, r)

		body := wrapper.body.Bytes()
		if bytes.Contains(body, []byte(`"dns#managedZonePrivateVisibilityConfig"`)) && !bytes.Contains(body, []byte(`"gkeClusters"`)) {
			// Real GCP returns empty list [] for gkeClusters in privateVisibilityConfig,
			// but protojson omits empty repeated fields. Inject gkeClusters: [] to align with real GCP.
			body = bytes.ReplaceAll(body, []byte(`"kind":"dns#managedZonePrivateVisibilityConfig"`), []byte(`"gkeClusters":[],"kind":"dns#managedZonePrivateVisibilityConfig"`))
			body = bytes.ReplaceAll(body, []byte(`"kind": "dns#managedZonePrivateVisibilityConfig"`), []byte(`"gkeClusters": [], "kind": "dns#managedZonePrivateVisibilityConfig"`))
		}

		for k, values := range wrapper.header {
			for _, v := range values {
				w.Header().Add(k, v)
			}
		}
		statusCode := wrapper.statusCode
		if statusCode == 0 {
			statusCode = http.StatusOK
		}
		w.WriteHeader(statusCode)
		w.Write(body)
	}

	return http.HandlerFunc(rewriteBetaToV1), nil
}

type dnsResponseWrapper struct {
	http.ResponseWriter
	header     http.Header
	body       bytes.Buffer
	statusCode int
}

func (w *dnsResponseWrapper) Header() http.Header {
	if w.header == nil {
		w.header = make(http.Header)
	}
	return w.header
}

func (w *dnsResponseWrapper) WriteHeader(statusCode int) {
	w.statusCode = statusCode
}

func (w *dnsResponseWrapper) Write(b []byte) (int, error) {
	return w.body.Write(b)
}
