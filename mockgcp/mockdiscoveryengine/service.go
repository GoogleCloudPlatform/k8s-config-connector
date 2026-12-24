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

package mockdiscoveryengine

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"regexp"
	"strings"

	"google.golang.org/grpc"

	pb "cloud.google.com/go/discoveryengine/apiv1/discoveryenginepb"
	pb_v1beta "cloud.google.com/go/discoveryengine/apiv1beta/discoveryenginepb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/httptogrpc"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/operations"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/mockgcpregistry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
)

// +tool:mockgcp-service
// http.host: discoveryengine.googleapis.com
// proto.service: google.cloud.discoveryengine.v1.DataStoreService

func init() {
	mockgcpregistry.Register(New)
}

// MockService represents a mocked networkservices service.
type MockService struct {
	*common.MockEnvironment
	storage storage.Storage

	operations *operations.Operations
}

type dataStoreService struct {
	*MockService
	pb.UnimplementedDataStoreServiceServer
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
	return []string{
		"discoveryengine.googleapis.com",
		"discoveryengine.us.rep.googleapis.com",
		"{location}-discoveryengine.googleapis.com",
	}
}

func (s *MockService) Register(grpcServer *grpc.Server) {
	pb.RegisterDataStoreServiceServer(grpcServer, &dataStoreService{MockService: s})
	pb.RegisterConversationalSearchServiceServer(grpcServer, &conversationalSearchService{MockService: s})
	pb_v1beta.RegisterLicenseConfigServiceServer(grpcServer, &licenseConfigService{MockService: s})
	pb.RegisterEngineServiceServer(grpcServer, &engineService{MockService: s})
	pb_v1beta.RegisterUserStoreServiceServer(grpcServer, &userStoreService{MockService: s})
	pb_v1beta.RegisterServingConfigServiceServer(grpcServer, &servingConfigService{MockService: s})
	pb_v1beta.RegisterSampleQuerySetServiceServer(grpcServer, &sampleQuerySetService{MockService: s})
	pb.RegisterControlServiceServer(grpcServer, &controlService{MockService: s})
	pb.RegisterSiteSearchEngineServiceServer(grpcServer, &siteSearchEngineService{MockService: s})
	pb.RegisterSchemaServiceServer(grpcServer, &schemaService{MockService: s})
	pb.RegisterWidgetConfigServiceServer(grpcServer, &widgetConfigService{MockService: s})
	pb.RegisterAclConfigServiceServer(grpcServer, &aclConfigService{MockService: s})
	pb.RegisterAssistantServiceServer(grpcServer, &assistantService{MockService: s})
	pb.RegisterDataConnectorServiceServer(grpcServer, &dataConnectorService{MockService: s})
	pb.RegisterCollectionServiceServer(grpcServer, &collectionService{MockService: s})
	pb.RegisterCmekConfigServiceServer(grpcServer, &cmekConfigService{MockService: s})
	pb.RegisterIdentityMappingStoreServiceServer(grpcServer, &identityMappingStoreService{MockService: s})
}

var locationRegex = regexp.MustCompile(`/locations/([^/]+)`)

type hostLocationValidationHandler struct {
	handler http.Handler
}

func (h *hostLocationValidationHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	host := r.Host
	if strippedHost, _, err := net.SplitHostPort(host); err == nil {
		host = strippedHost
	}

	match := locationRegex.FindStringSubmatch(r.URL.Path)
	if len(match) > 1 {
		reqLoc := match[1]
		if idx := strings.Index(reqLoc, ":"); idx != -1 {
			reqLoc = reqLoc[:idx]
		}
		var expectedLoc string
		// MockGCP accepts both the global endpoint, locational endpoints ({location}-discoveryengine.googleapis.com),
		// and legacy REP endpoints (discoveryengine.{location}.rep.googleapis.com).
		if host == "discoveryengine.googleapis.com" {
			expectedLoc = "global"
		} else if strings.HasPrefix(host, "discoveryengine.") && strings.HasSuffix(host, ".rep.googleapis.com") {
			expectedLoc = strings.TrimSuffix(strings.TrimPrefix(host, "discoveryengine."), ".rep.googleapis.com")
		} else if strings.HasSuffix(host, "-discoveryengine.googleapis.com") {
			expectedLoc = strings.TrimSuffix(host, "-discoveryengine.googleapis.com")
		}

		if expectedLoc != "" && reqLoc != expectedLoc {
			var msg string
			if reqLoc == "global" {
				msg = fmt.Sprintf("Incorrect API endpoint used. The current endpoint can only serve traffic from %q region, but got %q region from the API request. Please use \"https://discoveryengine.googleapis.com\" endpoint to send your API request.", expectedLoc, reqLoc)
			} else if reqLoc == "us" {
				msg = fmt.Sprintf("Incorrect API endpoint used. The current endpoint can only serve traffic from %q region, but got %q region from the API request. Please use \"https://us-discoveryengine.googleapis.com\" or \"https://discoveryengine.us.rep.googleapis.com\" endpoint to send your API request.", expectedLoc, reqLoc)
			} else {
				msg = fmt.Sprintf("Incorrect API endpoint used. The current endpoint can only serve traffic from %q region, but got %q region from the API request. Please use \"https://%s-discoveryengine.googleapis.com\" endpoint to send your API request.", expectedLoc, reqLoc, reqLoc)
			}
			w.Header().Set("Content-Type", "application/json; charset=UTF-8")
			w.WriteHeader(http.StatusBadRequest)
			resp := map[string]any{
				"error": map[string]any{
					"code":    http.StatusBadRequest,
					"message": msg,
					"status":  "INVALID_ARGUMENT",
				},
			}
			_ = json.NewEncoder(w).Encode(resp)
			return
		}
	}

	h.handler.ServeHTTP(w, r)
}

func (s *MockService) NewHTTPMux(ctx context.Context, conn *grpc.ClientConn) (http.Handler, error) {
	mux, err := httptogrpc.NewGRPCMux(conn)
	if err != nil {
		return nil, err
	}

	mux.AddService(pb.NewDataStoreServiceClient(conn))
	mux.AddService(pb.NewConversationalSearchServiceClient(conn))
	mux.AddService(pb_v1beta.NewLicenseConfigServiceClient(conn))
	mux.AddService(pb.NewEngineServiceClient(conn))
	mux.AddService(pb_v1beta.NewUserStoreServiceClient(conn))
	mux.AddService(pb_v1beta.NewServingConfigServiceClient(conn))
	mux.AddService(pb_v1beta.NewSampleQuerySetServiceClient(conn))
	mux.AddService(pb.NewControlServiceClient(conn))
	mux.AddService(pb.NewSiteSearchEngineServiceClient(conn))
	mux.AddService(pb.NewSchemaServiceClient(conn))
	mux.AddService(pb.NewWidgetConfigServiceClient(conn))
	mux.AddService(pb.NewAclConfigServiceClient(conn))
	mux.AddService(pb.NewAssistantServiceClient(conn))
	mux.AddService(pb.NewDataConnectorServiceClient(conn))
	mux.AddService(pb.NewCollectionServiceClient(conn))
	mux.AddService(pb.NewCmekConfigServiceClient(conn))
	mux.AddService(pb.NewIdentityMappingStoreServiceClient(conn))
	mux.AddOperationsPath("/v1/{prefix=**}/operations/{name}", conn)

	return &hostLocationValidationHandler{handler: mux}, nil
}
