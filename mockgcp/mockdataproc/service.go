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

// +tool:mockgcp-service
// http.host: dataproc.googleapis.com
// proto.service: google.cloud.dataproc.v1.ClusterController

package mockdataproc

import (
	"context"
	"net/http"

	"google.golang.org/grpc"

	pb "cloud.google.com/go/dataproc/v2/apiv1/dataprocpb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/httptogrpc"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/operations"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/mockgcpregistry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
)

func init() {
	mockgcpregistry.Register(New)
}

// MockService represents a mocked dataproc service.
type MockService struct {
	*common.MockEnvironment
	storage storage.Storage

	operations *operations.Operations
}

type clusterControllerServer struct {
	*MockService
	pb.UnimplementedClusterControllerServer
}

type workflowTemplateServer struct {
	*MockService
	pb.UnimplementedWorkflowTemplateServiceServer
}

type nodeGroupControllerServer struct {
	*MockService
	pb.UnimplementedNodeGroupControllerServer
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
	return []string{"dataproc.googleapis.com"}
}

func (s *MockService) Register(grpcServer *grpc.Server) {
	pb.RegisterClusterControllerServer(grpcServer, &clusterControllerServer{MockService: s})
	pb.RegisterAutoscalingPolicyServiceServer(grpcServer, &autoscalingPolicyServiceServer{MockService: s})
	pb.RegisterWorkflowTemplateServiceServer(grpcServer, &workflowTemplateServer{MockService: s})
	pb.RegisterBatchControllerServer(grpcServer, &batchControllerServer{MockService: s})
	pb.RegisterJobControllerServer(grpcServer, &jobControllerServer{MockService: s})
	pb.RegisterSessionControllerServer(grpcServer, &sessionControllerServer{MockService: s})
	pb.RegisterSessionTemplateControllerServer(grpcServer, &sessionTemplateControllerServer{MockService: s})
	pb.RegisterNodeGroupControllerServer(grpcServer, &nodeGroupControllerServer{MockService: s})
}

func (s *MockService) NewHTTPMux(ctx context.Context, conn *grpc.ClientConn) (http.Handler, error) {
	mux, err := httptogrpc.NewGRPCMux(conn)
	if err != nil {
		return nil, err
	}

	mux.AddService(pb.NewClusterControllerClient(conn))
	mux.AddService(pb.NewAutoscalingPolicyServiceClient(conn))
	mux.AddService(pb.NewWorkflowTemplateServiceClient(conn))
	mux.AddService(pb.NewBatchControllerClient(conn))
	mux.AddService(pb.NewJobControllerClient(conn))
	mux.AddService(pb.NewSessionControllerClient(conn))
	mux.AddService(pb.NewSessionTemplateControllerClient(conn))
	mux.AddService(pb.NewNodeGroupControllerClient(conn))

	mux.AddOperationsPath("/v1/{prefix=**}/operations/{name}", conn)

	// Dataproc does not set Cache-Control
	mux.OverrideHeaders(func(response http.ResponseWriter) {
		response.Header().Del("Cache-Control")
	})

	return mux, nil
}
