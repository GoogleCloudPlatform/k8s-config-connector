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

package mockmanagedkafka

import (
	"context"
	"fmt"
	"net/http"

	"google.golang.org/grpc"

	pb "cloud.google.com/go/managedkafka/apiv1/managedkafkapb"
	schemaregistrypb "cloud.google.com/go/managedkafka/schemaregistry/apiv1/schemaregistrypb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/httptogrpc"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/operations"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/mockgcpregistry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
)

func init() {
	mockgcpregistry.Register(New)
}

// MockService represents a mocked managedkafka service.
type MockService struct {
	*common.MockEnvironment
	storage storage.Storage

	operations *operations.Operations

	v1               *managedKafka
	connectv1        *managedKafkaConnect
	schemaregistryv1 *managedKafkaSchemaRegistry
}

// New creates a MockService.
func New(env *common.MockEnvironment, storage storage.Storage) mockgcpregistry.MockService {
	s := &MockService{
		MockEnvironment: env,
		storage:         storage,
		operations:      operations.NewOperationsService(storage),
	}
	s.v1 = &managedKafka{MockService: s}
	s.connectv1 = &managedKafkaConnect{MockService: s}
	s.schemaregistryv1 = &managedKafkaSchemaRegistry{MockService: s}
	return s
}

func (s *MockService) ExpectedHosts() []string {
	return []string{"managedkafka.googleapis.com"}
}

func (s *MockService) Register(grpcServer *grpc.Server) {
	pb.RegisterManagedKafkaServer(grpcServer, s.v1)
	pb.RegisterManagedKafkaConnectServer(grpcServer, s.connectv1)
	schemaregistrypb.RegisterManagedSchemaRegistryServer(grpcServer, s.schemaregistryv1)
}

func (s *MockService) NewHTTPMux(ctx context.Context, conn *grpc.ClientConn) (http.Handler, error) {
	grpcMux, err := httptogrpc.NewGRPCMux(conn)
	if err != nil {
		return nil, fmt.Errorf("error building grpc service: %w", err)
	}

	grpcMux.AddService(pb.NewManagedKafkaClient(conn))
	grpcMux.AddService(pb.NewManagedKafkaConnectClient(conn))
	grpcMux.AddService(schemaregistrypb.NewManagedSchemaRegistryClient(conn), httptogrpc.EmitUnpopulated())

	grpcMux.AddOperationsPath("/v1/{prefix=**}/operations/{name}", conn)

	// // Returns slightly non-standard errors
	// grpcMux.RewriteError = func(ctx context.Context, error *httpmux.ErrorResponse) {
	// 	if error.Code == 404 {
	// 		error.Errors = nil
	// 	}
	// }

	return grpcMux, nil
}
