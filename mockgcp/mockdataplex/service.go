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

// +tool:mockgcp-service
// http.host: dataplex.googleapis.com
// proto.service: google.cloud.dataplex.v1.CatalogService

package mockdataplex

import (
	"context"
	"net/http"

	"google.golang.org/grpc"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/httptogrpc"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/operations"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"

	// Note: we use the "real" proto (not mockgcp), because the client uses GRPC.
	pb "cloud.google.com/go/dataplex/apiv1/dataplexpb"
)

// MockService represents a mocked dataplex service.
type MockService struct {
	*common.MockEnvironment
	storage storage.Storage

	operations *operations.Operations

	// Store the underlying GRPC servers
	dataplexService         *DataplexService
	catalogService          *CatalogService
	dataProductService      *DataProductService
	dataScanService         *DataScanService
	businessGlossaryService *BusinessGlossaryService
	metadataService         *MetadataService
	cmekService             *CmekService
}

type DataplexService struct {
	*MockService
	pb.UnimplementedDataplexServiceServer
}

type MetadataService struct {
	*MockService
	pb.UnimplementedMetadataServiceServer
}

type CmekService struct {
	*MockService
	pb.UnimplementedCmekServiceServer
}

// New creates a MockService.
func New(env *common.MockEnvironment, storage storage.Storage) *MockService {
	s := &MockService{
		MockEnvironment: env,
		storage:         storage,
		operations:      operations.NewOperationsService(storage),
	}
	s.dataplexService = &DataplexService{MockService: s}
	s.catalogService = &CatalogService{MockService: s}
	s.dataProductService = &DataProductService{MockService: s}
	s.dataScanService = &DataScanService{MockService: s}
	s.businessGlossaryService = &BusinessGlossaryService{MockService: s}
	s.metadataService = &MetadataService{MockService: s}
	s.cmekService = &CmekService{MockService: s}
	return s
}

func (s *MockService) ExpectedHosts() []string {
	return []string{
		"dataplex.googleapis.com",
		"dataplex.{location}.rep.googleapis.com",
		"dataplex.{location}.rep.googleapis.com:443",
	}
}

func (s *MockService) Register(grpcServer *grpc.Server) {
	pb.RegisterDataplexServiceServer(grpcServer, s.dataplexService)
	pb.RegisterCatalogServiceServer(grpcServer, s.catalogService)
	pb.RegisterDataProductServiceServer(grpcServer, s.dataProductService)
	pb.RegisterDataScanServiceServer(grpcServer, s.dataScanService)
	pb.RegisterBusinessGlossaryServiceServer(grpcServer, s.businessGlossaryService)
	pb.RegisterMetadataServiceServer(grpcServer, s.metadataService)
	pb.RegisterCmekServiceServer(grpcServer, s.cmekService)
}

func (s *MockService) NewHTTPMux(ctx context.Context, conn *grpc.ClientConn) (http.Handler, error) {
	grpcMux, err := httptogrpc.NewGRPCMux(conn)
	if err != nil {
		return nil, err
	}

	grpcMux.AddService(pb.NewDataplexServiceClient(conn))
	grpcMux.AddService(pb.NewCatalogServiceClient(conn))
	grpcMux.AddService(pb.NewDataProductServiceClient(conn))
	grpcMux.AddService(pb.NewDataScanServiceClient(conn))
	grpcMux.AddService(pb.NewBusinessGlossaryServiceClient(conn))
	grpcMux.AddService(pb.NewMetadataServiceClient(conn))
	grpcMux.AddService(pb.NewCmekServiceClient(conn))
	grpcMux.AddOperationsPath("/v1/{prefix=**}/operations/{name}", conn)

	return grpcMux, nil
}
