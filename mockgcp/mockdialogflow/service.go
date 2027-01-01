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
// http.host: dialogflow.googleapis.com
// proto.service: google.cloud.dialogflow.v2beta1.SipTrunks

package mockdialogflow

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"strings"

	"google.golang.org/grpc"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/httpmux"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/operations"
	grpcpb "github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/generated/google/cloud/dialogflow/v2beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/mockgcpregistry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"

	pb_v2 "cloud.google.com/go/dialogflow/apiv2/dialogflowpb"
	pb "cloud.google.com/go/dialogflow/apiv2beta1/dialogflowpb"
	cxpb "cloud.google.com/go/dialogflow/cx/apiv3/cxpb"
)

func init() {
	mockgcpregistry.Register(New)
}

// MockService represents a mocked dialogflow service.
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
	return []string{
		"dialogflow.googleapis.com",
		"{location}-dialogflow.googleapis.com",
	}
}

func (s *MockService) Register(grpcServer *grpc.Server) {
	pb.RegisterConversationProfilesServer(grpcServer, &conversationProfilesServer{MockService: s})
	pb.RegisterSipTrunksServer(grpcServer, &sipTrunksServer{MockService: s})
	pb.RegisterGeneratorsServer(grpcServer, &generatorsServer{MockService: s})
	pb.RegisterKnowledgeBasesServer(grpcServer, &knowledgeBasesServer{MockService: s})
	pb.RegisterEncryptionSpecServiceServer(grpcServer, &encryptionSpecServer{MockService: s})
	pb.RegisterEnvironmentsServer(grpcServer, &environmentsServer{MockService: s})
	pb.RegisterAgentsServer(grpcServer, &agentsServer{MockService: s})
	pb.RegisterEntityTypesServer(grpcServer, &esEntityTypesServer{MockService: s})
	pb_v2.RegisterConversationDatasetsServer(grpcServer, &conversationDatasetsServer{MockService: s})
	pb_v2.RegisterConversationModelsServer(grpcServer, &conversationModelsServer{MockService: s})
	pb_v2.RegisterCompanionAgentsServer(grpcServer, &companionAgentsServer{MockService: s})
	pb_v2.RegisterGeneratorEvaluationsServer(grpcServer, &generatorEvaluationsServer{MockService: s})
	pb_v2.RegisterToolsServer(grpcServer, &dialogflowToolsServer{MockService: s})
	cxpb.RegisterWebhooksServer(grpcServer, &webhooksServer{MockService: s})
	cxpb.RegisterAgentsServer(grpcServer, &cxAgentsServer{MockService: s})
	cxpb.RegisterPlaybooksServer(grpcServer, &playbooksServer{MockService: s})
	cxpb.RegisterFlowsServer(grpcServer, &flowsServer{MockService: s})
	cxpb.RegisterGeneratorsServer(grpcServer, &cxGeneratorsServer{MockService: s})
	cxpb.RegisterToolsServer(grpcServer, &toolsServer{MockService: s})
	cxpb.RegisterEntityTypesServer(grpcServer, &entityTypesServer{MockService: s})
	cxpb.RegisterTransitionRouteGroupsServer(grpcServer, &transitionRouteGroupsServer{MockService: s})
	cxpb.RegisterSecuritySettingsServiceServer(grpcServer, &securitySettingsServer{MockService: s})
	cxpb.RegisterVersionsServer(grpcServer, &versionsServer{MockService: s})
	cxpb.RegisterEnvironmentsServer(grpcServer, &cxEnvironmentsServer{MockService: s})
	cxpb.RegisterPagesServer(grpcServer, &pagesServer{MockService: s})
	cxpb.RegisterIntentsServer(grpcServer, &cxIntentsServer{MockService: s})
}

func (s *MockService) NewHTTPMux(ctx context.Context, conn *grpc.ClientConn) (http.Handler, error) {
	grpcMux, err := httpmux.NewServeMux(ctx, conn, httpmux.Options{},
		grpcpb.RegisterConversationProfilesHandler,
		grpcpb.RegisterSipTrunksHandler,
		grpcpb.RegisterGeneratorsHandler,
		grpcpb.RegisterKnowledgeBasesHandler,
		grpcpb.RegisterEncryptionSpecServiceHandler,
		grpcpb.RegisterEnvironmentsHandler,
		grpcpb.RegisterAgentsHandler,
		grpcpb.RegisterEntityTypesHandler,
		RegisterConversationDatasetsHandler,
		RegisterConversationModelsHandler,
		RegisterCompanionAgentsHandler,
		RegisterGeneratorEvaluationsHandler,
		RegisterDialogflowToolsHandler,
		RegisterWebhooksHandler,
		RegisterCXAgentsHandler,
		RegisterCXPlaybooksHandler,
		RegisterCXFlowsHandler,
		RegisterCXGeneratorsHandler,
		RegisterCXToolsHandler,
		RegisterCXEntityTypesHandler,
		RegisterCXGenerativeSettingsHandler,
		RegisterCXTransitionRouteGroupsHandler,
		RegisterCXSecuritySettingsHandler,
		RegisterCXVersionsHandler,
		RegisterCXEnvironmentsHandler,
		RegisterCXPagesHandler,
		RegisterCXIntentsHandler,
		s.operations.RegisterOperationsPath("/v3/{prefix=**}/operations/{name}"),
		s.operations.RegisterOperationsPath("/v3/operations/{name}"),
		s.operations.RegisterOperationsPath("/v2/{prefix=**}/operations/{name}"),
		s.operations.RegisterOperationsPath("/v2beta1/{prefix=**}/operations/{name}"),
		s.operations.RegisterOperationsPath("/v2/operations/{name}"),
		s.operations.RegisterOperationsPath("/v2beta1/operations/{name}"),
	)
	if err != nil {
		return nil, err
	}

	mux := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Rewrite /v2/ to /v2beta1/ for dialogflow
		if strings.HasPrefix(r.URL.Path, "/v2/") {
			r.URL.Path = "/v2beta1/" + strings.TrimPrefix(r.URL.Path, "/v2/")
		}
		if len(r.URL.Path) > 1 && strings.HasSuffix(r.URL.Path, "/") {
			r.URL.Path = strings.TrimSuffix(r.URL.Path, "/")
		}

		if r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/operations/") {
			rec := &dialogflowResponseWrapper{ResponseWriter: w, body: &bytes.Buffer{}}
			grpcMux.ServeHTTP(rec, r)

			respBytes := rec.body.Bytes()
			// Dialogflow CX REST API returns a google.protobuf.Struct in LRO metadata without the "value" field.
			// Go's protojson serialization includes "value": {} when serializing an empty Struct in an Any,
			// which prevents GAPIC REST unmarshaling from matching real GCP's behavior (missing "value" field).
			respBytes = bytes.ReplaceAll(respBytes, []byte(`, "value":{}`), nil)
			respBytes = bytes.ReplaceAll(respBytes, []byte(`,"value":{}`), nil)
			respBytes = bytes.ReplaceAll(respBytes, []byte(`"value":{}, `), nil)
			respBytes = bytes.ReplaceAll(respBytes, []byte(`"value":{},`), nil)
			respBytes = bytes.ReplaceAll(respBytes, []byte(",\n    \"value\": {}"), nil)

			w.Header().Set("Content-Length", fmt.Sprintf("%d", len(respBytes)))
			if rec.statusCode != 0 {
				w.WriteHeader(rec.statusCode)
			} else {
				w.WriteHeader(http.StatusOK)
			}
			w.Write(respBytes)
			return
		}
		grpcMux.ServeHTTP(w, r)
	})

	return mux, nil
}

type dialogflowResponseWrapper struct {
	http.ResponseWriter
	body       *bytes.Buffer
	statusCode int
}

func (w *dialogflowResponseWrapper) WriteHeader(statusCode int) {
	w.statusCode = statusCode
}

func (w *dialogflowResponseWrapper) Write(b []byte) (int, error) {
	return w.body.Write(b)
}

type sipTrunksServer struct {
	*MockService
	pb.UnimplementedSipTrunksServer
}
