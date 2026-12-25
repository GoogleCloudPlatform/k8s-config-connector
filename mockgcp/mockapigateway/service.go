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

package mockapigateway

// +tool:mockgcp-service
// http.host: apigateway.googleapis.com
// proto.service: google.cloud.apigateway.v1.ApiGatewayService

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"google.golang.org/grpc"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/httpmux"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/operations"
	pb "github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/generated/mockgcp/cloud/apigateway/v1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/mockgcpregistry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
)

func init() {
	mockgcpregistry.Register(New)
}

// MockService represents a mocked apigateway service.
type MockService struct {
	*common.MockEnvironment
	storage storage.Storage

	operations *operations.Operations

	v1 *ApiGatewayV1
}

type ApiGatewayV1 struct {
	*MockService
	pb.UnimplementedApiGatewayServiceServer
}

// New creates a MockService.
func New(env *common.MockEnvironment, storage storage.Storage) mockgcpregistry.MockService {
	s := &MockService{
		MockEnvironment: env,
		storage:         storage,
		operations:      operations.NewOperationsService(storage),
	}
	s.v1 = &ApiGatewayV1{MockService: s}
	return s
}

func (s *MockService) ExpectedHosts() []string {
	return []string{"apigateway.googleapis.com"}
}

func (s *MockService) Register(grpcServer *grpc.Server) {
	pb.RegisterApiGatewayServiceServer(grpcServer, s.v1)
}

type responseWrapper struct {
	http.ResponseWriter
	body       *bytes.Buffer
	statusCode int
}

func (w *responseWrapper) WriteHeader(statusCode int) {
	w.statusCode = statusCode
}

func (w *responseWrapper) Write(b []byte) (int, error) {
	return w.body.Write(b)
}

func (s *MockService) NewHTTPMux(ctx context.Context, conn *grpc.ClientConn) (http.Handler, error) {
	mux, err := httpmux.NewServeMux(ctx, conn, httpmux.Options{},
		pb.RegisterApiGatewayServiceHandler,
		s.operations.RegisterOperationsPath("/v1/{prefix=**}/operations/{name}"),
		s.operations.RegisterOperationsPath("/v1beta/{prefix=**}/operations/{name}"))
	if err != nil {
		return nil, err
	}

	mux.RewriteError = func(ctx context.Context, error *httpmux.ErrorResponse) {
		if error.Code == 404 && strings.HasPrefix(error.Message, "Resource '") {
			error.Errors = nil
		}
	}

	rewriteBetaToV1 := func(w http.ResponseWriter, r *http.Request) {
		isBeta := strings.HasPrefix(r.URL.Path, "/v1beta/")
		if isBeta {
			u2 := *r.URL
			u2.Path = "/v1/" + strings.TrimPrefix(r.URL.Path, "/v1beta/")
			r = httpmux.RewriteRequest(r, &u2)
		}

		rec := &responseWrapper{ResponseWriter: w, body: &bytes.Buffer{}}
		mux.ServeHTTP(rec, r)

		respBytes := rec.body.Bytes()
		if len(respBytes) > 0 {
			if isBeta {
				respBytes = bytes.ReplaceAll(respBytes, []byte(`google.cloud.apigateway.v1.`), []byte(`google.cloud.apigateway.v1beta.`))
				// Inject gatewayConfig if gatewayServiceAccount is present but gatewayConfig is missing (v1beta API returns gatewayConfig)
				if bytes.Contains(respBytes, []byte(`"gatewayServiceAccount"`)) && !bytes.Contains(respBytes, []byte(`"gatewayConfig"`)) {
					var data map[string]any
					if err := json.Unmarshal(respBytes, &data); err == nil {
						addGatewayConfig := func(m map[string]any) {
							if sa, ok := m["gatewayServiceAccount"].(string); ok && sa != "" {
								m["gatewayConfig"] = map[string]any{
									"backendConfig": map[string]any{
										"googleServiceAccount": sa,
									},
								}
							}
						}
						addGatewayConfig(data)
						if resp, ok := data["response"].(map[string]any); ok {
							addGatewayConfig(resp)
						}
						if modified, err := json.Marshal(data); err == nil {
							respBytes = modified
						}
					}
				}
			}
		}

		w.Header().Set("Content-Length", fmt.Sprintf("%d", len(respBytes)))
		if rec.statusCode != 0 {
			w.WriteHeader(rec.statusCode)
		} else {
			w.WriteHeader(http.StatusOK)
		}
		w.Write(respBytes)
	}

	return http.HandlerFunc(rewriteBetaToV1), nil
}
