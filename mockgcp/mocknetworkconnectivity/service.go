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

// +tool:mockgcp-service
// http.host: networkconnectivity.googleapis.com
// proto.service: google.cloud.networkconnectivity.v1.HubService
// proto.service: google.cloud.networkconnectivity.v1.PolicyBasedRoutingService

package mocknetworkconnectivity

import (
	"context"
	"net/http"

	networkconnectivitypb "cloud.google.com/go/networkconnectivity/apiv1/networkconnectivitypb"
	"google.golang.org/grpc"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/httpmux"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/operations"
	pb "github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/generated/mockgcp/cloud/networkconnectivity/v1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/mockgcpregistry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
)

func init() {
	mockgcpregistry.Register(New)
}

// MockService represents a mocked networkconnectivity service.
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
	return []string{"networkconnectivity.googleapis.com"}
}

func (s *MockService) Register(grpcServer *grpc.Server) {
	pb.RegisterProjectsLocationsServiceConnectionPoliciesServerServer(grpcServer, &serviceConnectionPolicies{MockService: s})
	pb.RegisterProjectsLocationsServiceConnectionMapsServerServer(grpcServer, &serviceConnectionMapsServer{MockService: s})
	pb.RegisterProjectsLocationsInternalRangesServerServer(grpcServer, &internalRanges{MockService: s})
	pb.RegisterProjectsLocationsRegionalEndpointsServerServer(grpcServer, &regionalEndpoints{MockService: s})
	pb.RegisterProjectsLocationsGlobalHubsServerServer(grpcServer, &hubsServer{MockService: s})
	pb.RegisterProjectsLocationsSpokesServerServer(grpcServer, &spokesServer{MockService: s})
	pb.RegisterProjectsLocationsMulticloudDataTransferConfigsServerServer(grpcServer, &multicloudDataTransferConfigsServer{MockService: s})

	destServer := &destinationsServer{MockService: s}
	pb.RegisterProjectsLocationsMulticloudDataTransferConfigsDestinationsServerServer(grpcServer, destServer)
	networkconnectivitypb.RegisterDataTransferServiceServer(grpcServer, destServer)

	pb.RegisterProjectsLocationsTransportsServerServer(grpcServer, &transportsServer{MockService: s})
	networkconnectivitypb.RegisterPolicyBasedRoutingServiceServer(grpcServer, &policyBasedRoutesServer{MockService: s})

	tokensServer := &serviceConnectionTokensServer{MockService: s}
	pb.RegisterProjectsLocationsServiceConnectionTokensServerServer(grpcServer, tokensServer)
	networkconnectivitypb.RegisterCrossNetworkAutomationServiceServer(grpcServer, tokensServer)

	groupsServer := &groupsServer{MockService: s}
	networkconnectivitypb.RegisterHubServiceServer(grpcServer, groupsServer)
}

func (s *MockService) NewHTTPMux(ctx context.Context, conn *grpc.ClientConn) (http.Handler, error) {
	mux, err := httpmux.NewServeMux(ctx, conn, httpmux.Options{},
		pb.RegisterProjectsLocationsServiceConnectionPoliciesServerHandler,
		pb.RegisterProjectsLocationsServiceConnectionMapsServerHandler,
		pb.RegisterProjectsLocationsInternalRangesServerHandler,
		pb.RegisterProjectsLocationsRegionalEndpointsServerHandler,
		pb.RegisterProjectsLocationsGlobalHubsServerHandler,
		pb.RegisterProjectsLocationsSpokesServerHandler,
		pb.RegisterProjectsLocationsMulticloudDataTransferConfigsServerHandler,
		pb.RegisterProjectsLocationsMulticloudDataTransferConfigsDestinationsServerHandler,
		pb.RegisterProjectsLocationsTransportsServerHandler,
		pb.RegisterProjectsLocationsServiceConnectionTokensServerHandler,
		s.operations.RegisterOperationsPath("/v1/{prefix=**}/operations/{name}"),
	)
	if err != nil {
		return nil, err
	}

	// Returns slightly non-standard errors
	mux.RewriteError = func(ctx context.Context, error *httpmux.ErrorResponse) {
		if error.Code == 404 {
			error.Errors = nil
		}
	}

	return mux, nil
}
