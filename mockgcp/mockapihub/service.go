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

// +tool:mockgcp-service
// http.host: apihub.googleapis.com
// proto.service: google.cloud.apihub.v1.ApiHub

package mockapihub

import (
	"context"
	"net/http"
	"strings"

	"google.golang.org/grpc"
	"google.golang.org/protobuf/proto"

	pb "cloud.google.com/go/apihub/apiv1/apihubpb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/httpmux"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/httptogrpc"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/operations"
	pbhttp "github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/generated/google/cloud/apihub/v1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/mockgcpregistry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
)

func init() {
	mockgcpregistry.Register(New)
}

// MockService represents a mocked apihub service.
type MockService struct {
	*common.MockEnvironment
	storage storage.Storage

	operations *operations.Operations

	apiHubServer *ApiHubServer
}

// New creates a MockService.
func New(env *common.MockEnvironment, storage storage.Storage) mockgcpregistry.MockService {
	s := &MockService{
		MockEnvironment: env,
		storage:         storage,
		operations:      operations.NewOperationsService(storage),
	}
	s.apiHubServer = &ApiHubServer{MockService: s}
	return s
}

func (s *MockService) ExpectedHosts() []string {
	return []string{"apihub.googleapis.com"}
}

func (s *MockService) Register(grpcServer *grpc.Server) {
	pb.RegisterApiHubServer(grpcServer, s.apiHubServer)
	pb.RegisterApiHubDependenciesServer(grpcServer, s.apiHubServer)
	pb.RegisterApiHubCurateServer(grpcServer, s.apiHubServer)
	pb.RegisterApiHubPluginServer(grpcServer, s.apiHubServer)
	pb.RegisterProvisioningServer(grpcServer, s.apiHubServer)
	pb.RegisterRuntimeProjectAttachmentServiceServer(grpcServer, s.apiHubServer)
	pb.RegisterLintingServiceServer(grpcServer, s.apiHubServer)
	pb.RegisterHostProjectRegistrationServiceServer(grpcServer, s.apiHubServer)
}

func (s *MockService) NewHTTPMux(ctx context.Context, conn *grpc.ClientConn) (http.Handler, error) {
	mux, err := httpmux.NewServeMux(ctx, conn, httpmux.Options{},
		pbhttp.RegisterApiHubHandler,
		pbhttp.RegisterApiHubDependenciesHandler,
		pbhttp.RegisterProvisioningHandler,
		pbhttp.RegisterRuntimeProjectAttachmentServiceHandler,
		pbhttp.RegisterLintingServiceHandler,
		pbhttp.RegisterHostProjectRegistrationServiceHandler,
		s.operations.RegisterOperationsPath("/v1/{prefix=**}/operations/{name}"))
	if err != nil {
		return nil, err
	}

	mux.RewriteHeaders = func(ctx context.Context, response http.ResponseWriter, payload proto.Message) {
		response.Header().Del("Cache-Control")
	}

	curateMux, err := httptogrpc.NewGRPCMux(conn)
	if err != nil {
		return nil, err
	}
	curateMux.AddService(pb.NewApiHubCurateClient(conn))
	curateMux.AddService(pb.NewApiHubPluginClient(conn))

	pluginMux, err := httptogrpc.NewGRPCMux(conn)
	if err != nil {
		return nil, err
	}
	pluginMux.AddService(pb.NewApiHubPluginClient(conn))

	provisioningMux, err := httptogrpc.NewGRPCMux(conn)
	if err != nil {
		return nil, err
	}
	provisioningMux.AddService(pb.NewProvisioningClient(conn))

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/styleGuide") {
			mux.ServeHTTP(w, r)
			return
		}
		if strings.Contains(r.URL.Path, "/curations") || strings.Contains(r.URL.Path, "/plugins") {
			curateMux.ServeHTTP(w, r)
			return
		}
		if strings.Contains(r.URL.Path, "/plugins") {
			pluginMux.ServeHTTP(w, r)
			return
		}
		if strings.Contains(r.URL.Path, "/apiHubInstances") && r.Method == http.MethodDelete {
			provisioningMux.ServeHTTP(w, r)
			return
		}
		mux.ServeHTTP(w, r)
	}), nil
}
