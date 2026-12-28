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

// +tool:mockgcp-support
// proto.service: google.appengine.v1.Firewall

package mockappengine

import (
	"context"
	"fmt"
	"net/http"

	pb "cloud.google.com/go/appengine/apiv1/appenginepb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/httptogrpc"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/operations"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/mockgcpregistry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
	"google.golang.org/grpc"
)

func init() {
	mockgcpregistry.Register(New)
}

// MockService represents a mocked appengine service.
type MockService struct {
	*common.MockEnvironment
	storage    storage.Storage
	operations *operations.Operations
}

// New creates a MockService.
func New(env *common.MockEnvironment, storage storage.Storage) mockgcpregistry.MockService {
	s := &MockService{
		MockEnvironment: env,
		storage:         storage,
		operations:      operations.NewOperationsService(storage),
	}
	return s
}

func (s *MockService) ExpectedHosts() []string {
	return []string{"appengine.googleapis.com"}
}

func (s *MockService) Register(grpcServer *grpc.Server) {
	pb.RegisterApplicationsServer(grpcServer, &applicationsServer{MockService: s})
	pb.RegisterAuthorizedCertificatesServer(grpcServer, &authorizedCertificatesServer{MockService: s})
	pb.RegisterDomainMappingsServer(grpcServer, &domainMappingsServer{MockService: s})
	pb.RegisterFirewallServer(grpcServer, &firewallServer{MockService: s})
	pb.RegisterServicesServer(grpcServer, &servicesServer{MockService: s})
	pb.RegisterVersionsServer(grpcServer, &versionsServer{MockService: s})
}

func (s *MockService) NewHTTPMux(ctx context.Context, conn *grpc.ClientConn) (http.Handler, error) {
	grpcMux, err := httptogrpc.NewGRPCMux(conn)
	if err != nil {
		return nil, fmt.Errorf("error building appengine httptogrpc mux: %w", err)
	}

	grpcMux.AddService(pb.NewApplicationsClient(conn))
	grpcMux.AddService(pb.NewAuthorizedCertificatesClient(conn))
	grpcMux.AddService(pb.NewDomainMappingsClient(conn))
	grpcMux.AddService(pb.NewFirewallClient(conn))
	grpcMux.AddService(pb.NewServicesClient(conn))
	grpcMux.AddService(pb.NewVersionsClient(conn))
	grpcMux.AddOperationsPath("/v1/{prefix=apps/*}/operations/{name}", conn)

	return grpcMux, nil
}
