// Copyright 2022 Google LLC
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

package mocknetworkservices

import (
	"context"
	"net/http"
	"strings"

	"google.golang.org/grpc"

	pb "cloud.google.com/go/networkservices/apiv1/networkservicespb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/httpmux"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/operations"
	pbhttp "github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/generated/google/cloud/networkservices/v1"
	edgecachepb "github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/generated/mockgcp/cloud/networkservices/v1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/mockgcpregistry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
)

func init() {
	mockgcpregistry.Register(New)
}

// MockService represents a mocked networkservices service.
type MockService struct {
	*common.MockEnvironment
	storage storage.Storage

	operations *operations.Operations

	v1 *NetworkServicesServer
}

type NetworkServicesServer struct {
	*MockService
	pb.UnimplementedNetworkServicesServer
	pb.UnimplementedDepServiceServer
}

// New creates a MockService.
func New(env *common.MockEnvironment, storage storage.Storage) mockgcpregistry.MockService {
	s := &MockService{
		MockEnvironment: env,
		storage:         storage,
		operations:      operations.NewOperationsService(storage),
	}
	s.v1 = &NetworkServicesServer{MockService: s}
	return s
}

func (s *MockService) ExpectedHosts() []string {
	return []string{"networkservices.googleapis.com"}
}

func (s *MockService) Register(grpcServer *grpc.Server) {
	pb.RegisterNetworkServicesServer(grpcServer, s.v1)
	pb.RegisterDepServiceServer(grpcServer, s.v1)
	edgecachepb.RegisterEdgeCacheServicesServerServer(grpcServer, &EdgeCacheServicesServer{MockService: s})
	edgecachepb.RegisterEdgeCacheOriginsServerServer(grpcServer, &EdgeCacheOriginsServer{MockService: s})
	edgecachepb.RegisterEdgeCacheKeysetsServerServer(grpcServer, &EdgeCacheKeysetsServer{MockService: s})
}

func (s *MockService) NewHTTPMux(ctx context.Context, conn *grpc.ClientConn) (http.Handler, error) {
	mux, err := httpmux.NewServeMux(ctx, conn, httpmux.Options{},
		pbhttp.RegisterNetworkServicesHandler,
		pbhttp.RegisterDepServiceHandler,
		edgecachepb.RegisterEdgeCacheServicesServerHandler,
		edgecachepb.RegisterEdgeCacheOriginsServerHandler,
		edgecachepb.RegisterEdgeCacheKeysetsServerHandler,
		s.RegisterAgentGatewayHandler,
		s.operations.RegisterOperationsPath("/v1/{prefix=**}/operations/{name}"),
		s.operations.RegisterOperationsPath("/v1beta1/{prefix=**}/operations/{name}"))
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
		if strings.HasPrefix(u.Path, "/v1beta1/projects/") && !strings.Contains(u.Path, "/operations") {
			u2 := *u
			u2.Path = "/v1" + strings.TrimPrefix(u.Path, "/v1beta1")
			r = httpmux.RewriteRequest(r, &u2)
		}
		mux.ServeHTTP(w, r)
	}

	return http.HandlerFunc(rewriteBetaToV1), nil
}
