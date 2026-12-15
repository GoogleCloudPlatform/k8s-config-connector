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

package mockgeminidataanalytics

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"regexp"
	"strings"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/httptogrpc"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/operations"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/mockgcpregistry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
	"google.golang.org/grpc"

	pb "cloud.google.com/go/geminidataanalytics/apiv1/geminidataanalyticspb"
	pb_v1beta "cloud.google.com/go/geminidataanalytics/apiv1beta/geminidataanalyticspb"
)

func init() {
	mockgcpregistry.Register(New)
}

// MockService represents a mocked geminidataanalytics service.
type MockService struct {
	*common.MockEnvironment
	storage storage.Storage

	operations *operations.Operations

	v1     *GeminiDataAnalyticsV1
	v1beta *GeminiDataAnalyticsV1beta
}

// New creates a MockService.
func New(env *common.MockEnvironment, storage storage.Storage) mockgcpregistry.MockService {
	s := &MockService{
		MockEnvironment: env,
		storage:         storage,
		operations:      operations.NewOperationsService(storage),
	}
	s.v1 = &GeminiDataAnalyticsV1{MockService: s}
	s.v1beta = &GeminiDataAnalyticsV1beta{MockService: s}
	return s
}

func (s *MockService) ExpectedHosts() []string {
	return []string{
		"geminidataanalytics.googleapis.com",
		"geminidataanalytics.{location}.rep.googleapis.com",
		"geminidataanalytics.{location}.rep.googleapis.com:443",
	}
}

func (s *MockService) Register(grpcServer *grpc.Server) {
	pb_v1beta.RegisterDataChatServiceServer(grpcServer, s.v1beta)
	pb.RegisterDataAgentServiceServer(grpcServer, s.v1)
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
		if host == "geminidataanalytics.googleapis.com" {
			expectedLoc = "global"
		} else if strings.HasPrefix(host, "geminidataanalytics.") && strings.HasSuffix(host, ".rep.googleapis.com") {
			expectedLoc = strings.TrimSuffix(strings.TrimPrefix(host, "geminidataanalytics."), ".rep.googleapis.com")
		}

		if expectedLoc != "" && reqLoc != expectedLoc {
			var correctEndpoint string
			if reqLoc == "global" {
				correctEndpoint = "https://geminidataanalytics.googleapis.com"
			} else {
				correctEndpoint = fmt.Sprintf("https://geminidataanalytics.%s.rep.googleapis.com", reqLoc)
			}
			msg := fmt.Sprintf("Incorrect API endpoint used. The current endpoint can only serve traffic from %q region, but got %q region from the API request. Please use %q endpoint to send your API request.", expectedLoc, reqLoc, correctEndpoint)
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
	grpcMux, err := httptogrpc.NewGRPCMux(conn)
	if err != nil {
		return nil, fmt.Errorf("error building grpc service: %w", err)
	}

	grpcMux.AddService(pb_v1beta.NewDataChatServiceClient(conn))
	grpcMux.AddService(pb.NewDataAgentServiceClient(conn))

	grpcMux.AddOperationsPath("/v1/{prefix=**}/operations/{name}", conn)

	return &hostLocationValidationHandler{handler: grpcMux}, nil
}
