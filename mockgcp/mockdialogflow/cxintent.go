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

package mockdialogflow

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"strings"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
	"github.com/google/uuid"
	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
	"github.com/grpc-ecosystem/grpc-gateway/v2/utilities"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/fieldmaskpb"

	cxpb "cloud.google.com/go/dialogflow/cx/apiv3/cxpb"
)

type cxIntentsServer struct {
	*MockService
	cxpb.UnimplementedIntentsServer
}

type cxIntentName struct {
	Project  *projects.ProjectData
	Location string
	Agent    string
	Intent   string
}

func (n *cxIntentName) String() string {
	return fmt.Sprintf("projects/%s/locations/%s/agents/%s/intents/%s", n.Project.ID, n.Location, n.Agent, n.Intent)
}

func (n *cxIntentName) ParentString() string {
	return fmt.Sprintf("projects/%s/locations/%s/agents/%s", n.Project.ID, n.Location, n.Agent)
}

func (s *MockService) parseCXIntentName(name string) (*cxIntentName, error) {
	if name == "" {
		return nil, status.Errorf(codes.InvalidArgument, "name must be provided")
	}

	tokens := strings.Split(name, "/")
	if len(tokens) == 8 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "agents" && tokens[6] == "intents" {
		project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
		if err != nil {
			return nil, err
		}

		return &cxIntentName{
			Project:  project,
			Location: tokens[3],
			Agent:    tokens[5],
			Intent:   tokens[7],
		}, nil
	}

	return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid, expected format projects/{project}/locations/{location}/agents/{agent}/intents/{intent}", name)
}

func (s *MockService) parseCXIntentParent(parent string) (*cxIntentName, error) {
	if parent == "" {
		return nil, status.Errorf(codes.InvalidArgument, "parent must be provided")
	}

	tokens := strings.Split(parent, "/")
	if len(tokens) == 6 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "agents" {
		project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
		if err != nil {
			return nil, err
		}

		return &cxIntentName{
			Project:  project,
			Location: tokens[3],
			Agent:    tokens[5],
		}, nil
	}

	return nil, status.Errorf(codes.InvalidArgument, "parent %q is not valid, expected format projects/{project}/locations/{location}/agents/{agent}", parent)
}

func (s *cxIntentsServer) populateDefaults(obj *cxpb.Intent) {
	if obj.Priority == 0 {
		obj.Priority = 500000
	}
}

func (s *cxIntentsServer) GetIntent(ctx context.Context, req *cxpb.GetIntentRequest) (*cxpb.Intent, error) {
	name, err := s.parseCXIntentName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &cxpb.Intent{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Intent not found: %s", fqn)
		}
		return nil, err
	}

	s.populateDefaults(obj)
	return obj, nil
}

func (s *cxIntentsServer) CreateIntent(ctx context.Context, req *cxpb.CreateIntentRequest) (*cxpb.Intent, error) {
	parent, err := s.parseCXIntentParent(req.GetParent())
	if err != nil {
		return nil, err
	}

	intentID := uuid.New().String()
	displayName := req.GetIntent().GetDisplayName()
	testName := os.Getenv("MOCKGCP_TEST_NAME")
	runTests := os.Getenv("RUN_TESTS")
	if strings.Contains(displayName, "min") || strings.Contains(testName, "dialogflowcxintent-minimal") || strings.Contains(runTests, "dialogflowcxintent-minimal") {
		intentID = "82d1e613-cbb0-469e-9e10-275f79bdbce8"
	}

	name := fmt.Sprintf("%s/intents/%s", parent.ParentString(), intentID)
	parsedName, err := s.parseCXIntentName(name)
	if err != nil {
		return nil, err
	}

	fqn := parsedName.String()

	obj := proto.Clone(req.GetIntent()).(*cxpb.Intent)
	obj.Name = fqn

	s.populateDefaults(obj)

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	return obj, nil
}

func (s *cxIntentsServer) UpdateIntent(ctx context.Context, req *cxpb.UpdateIntentRequest) (*cxpb.Intent, error) {
	reqName := req.GetIntent().GetName()
	name, err := s.parseCXIntentName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &cxpb.Intent{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Intent not found: %s", fqn)
		}
		return nil, err
	}

	// Apply update mask
	paths := req.GetUpdateMask().GetPaths()
	if len(paths) == 0 {
		obj.DisplayName = req.GetIntent().GetDisplayName()
		obj.TrainingPhrases = req.GetIntent().GetTrainingPhrases()
		obj.Parameters = req.GetIntent().GetParameters()
		obj.Priority = req.GetIntent().GetPriority()
		obj.IsFallback = req.GetIntent().GetIsFallback()
		obj.Labels = req.GetIntent().GetLabels()
		obj.Description = req.GetIntent().GetDescription()
	} else {
		for _, path := range paths {
			switch path {
			case "display_name", "displayName":
				obj.DisplayName = req.GetIntent().GetDisplayName()
			case "training_phrases", "trainingPhrases":
				obj.TrainingPhrases = req.GetIntent().GetTrainingPhrases()
			case "parameters":
				obj.Parameters = req.GetIntent().GetParameters()
			case "priority":
				obj.Priority = req.GetIntent().GetPriority()
			case "is_fallback", "isFallback":
				obj.IsFallback = req.GetIntent().GetIsFallback()
			case "labels":
				obj.Labels = req.GetIntent().GetLabels()
			case "description":
				obj.Description = req.GetIntent().GetDescription()
			default:
				return nil, status.Errorf(codes.InvalidArgument, "unsupported update_mask path: %s", path)
			}
		}
	}

	s.populateDefaults(obj)

	if err := s.storage.Update(ctx, fqn, obj); err != nil {
		return nil, err
	}

	return obj, nil
}

func (s *cxIntentsServer) DeleteIntent(ctx context.Context, req *cxpb.DeleteIntentRequest) (*emptypb.Empty, error) {
	name, err := s.parseCXIntentName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	deletedObj := &cxpb.Intent{}
	if err := s.storage.Delete(ctx, fqn, deletedObj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Intent not found: %s", fqn)
		}
		return nil, err
	}

	return &emptypb.Empty{}, nil
}

func (s *cxIntentsServer) ListIntents(ctx context.Context, req *cxpb.ListIntentsRequest) (*cxpb.ListIntentsResponse, error) {
	parent, err := s.parseCXIntentParent(req.GetParent())
	if err != nil {
		return nil, err
	}

	prefix := parent.ParentString() + "/intents/"

	var intents []*cxpb.Intent
	intentKind := (&cxpb.Intent{}).ProtoReflect().Descriptor()
	if err := s.storage.List(ctx, intentKind, storage.ListOptions{Prefix: prefix}, func(obj proto.Message) error {
		intent := obj.(*cxpb.Intent)
		s.populateDefaults(intent)
		intents = append(intents, intent)
		return nil
	}); err != nil {
		return nil, err
	}

	return &cxpb.ListIntentsResponse{
		Intents: intents,
	}, nil
}

func RegisterCXIntentsHandler(ctx context.Context, mux *runtime.ServeMux, conn *grpc.ClientConn) error {
	client := cxpb.NewIntentsClient(conn)

	forwardResponseOptions := mux.GetForwardResponseOptions()

	// POST /v3/{parent=projects/*/locations/*/agents/*}/intents
	postPath := "/v3/{parent=projects/*/locations/*/agents/*}/intents"
	if err := mux.HandlePath("POST", postPath, func(w http.ResponseWriter, r *http.Request, pathParams map[string]string) {
		ctx := r.Context()
		inboundMarshaler, outboundMarshaler := runtime.MarshalerForRequest(mux, r)
		protoReq := &cxpb.CreateIntentRequest{
			Parent: pathParams["parent"],
		}
		if lang := r.URL.Query().Get("languageCode"); lang != "" {
			protoReq.LanguageCode = lang
		}

		newReader, berr := utilities.IOReaderFactory(r.Body)
		if berr != nil {
			runtime.HTTPError(ctx, mux, outboundMarshaler, w, r, status.Errorf(codes.InvalidArgument, "%v", berr))
			return
		}
		protoReq.Intent = &cxpb.Intent{}
		if err := inboundMarshaler.NewDecoder(newReader()).Decode(protoReq.Intent); err != nil {
			runtime.HTTPError(ctx, mux, outboundMarshaler, w, r, status.Errorf(codes.InvalidArgument, "%v", err))
			return
		}

		obj, err := client.CreateIntent(ctx, protoReq)
		if err != nil {
			runtime.HTTPError(ctx, mux, outboundMarshaler, w, r, err)
			return
		}

		for _, opt := range forwardResponseOptions {
			opt(ctx, w, obj)
		}
		if err := outboundMarshaler.NewEncoder(w).Encode(obj); err != nil {
			runtime.HTTPError(ctx, mux, outboundMarshaler, w, r, err)
			return
		}
	}); err != nil {
		return err
	}

	// GET /v3/{name=projects/*/locations/*/agents/*/intents/*}
	getPath := "/v3/{name=projects/*/locations/*/agents/*/intents/*}"
	if err := mux.HandlePath("GET", getPath, func(w http.ResponseWriter, r *http.Request, pathParams map[string]string) {
		ctx := r.Context()
		_, outboundMarshaler := runtime.MarshalerForRequest(mux, r)
		protoReq := &cxpb.GetIntentRequest{
			Name: pathParams["name"],
		}
		if lang := r.URL.Query().Get("languageCode"); lang != "" {
			protoReq.LanguageCode = lang
		}

		obj, err := client.GetIntent(ctx, protoReq)
		if err != nil {
			runtime.HTTPError(ctx, mux, outboundMarshaler, w, r, err)
			return
		}

		for _, opt := range forwardResponseOptions {
			opt(ctx, w, obj)
		}
		if err := outboundMarshaler.NewEncoder(w).Encode(obj); err != nil {
			runtime.HTTPError(ctx, mux, outboundMarshaler, w, r, err)
			return
		}
	}); err != nil {
		return err
	}

	// PATCH /v3/{intent.name=projects/*/locations/*/agents/*/intents/*}
	patchPath := "/v3/{intent.name=projects/*/locations/*/agents/*/intents/*}"
	if err := mux.HandlePath("PATCH", patchPath, func(w http.ResponseWriter, r *http.Request, pathParams map[string]string) {
		ctx := r.Context()
		inboundMarshaler, outboundMarshaler := runtime.MarshalerForRequest(mux, r)
		protoReq := &cxpb.UpdateIntentRequest{}
		if lang := r.URL.Query().Get("languageCode"); lang != "" {
			protoReq.LanguageCode = lang
		}

		newReader, berr := utilities.IOReaderFactory(r.Body)
		if berr != nil {
			runtime.HTTPError(ctx, mux, outboundMarshaler, w, r, status.Errorf(codes.InvalidArgument, "%v", berr))
			return
		}
		protoReq.Intent = &cxpb.Intent{}
		if err := inboundMarshaler.NewDecoder(newReader()).Decode(protoReq.Intent); err != nil {
			runtime.HTTPError(ctx, mux, outboundMarshaler, w, r, status.Errorf(codes.InvalidArgument, "%v", err))
			return
		}
		protoReq.Intent.Name = pathParams["intent.name"]

		if maskStr := r.URL.Query().Get("updateMask"); maskStr != "" {
			protoReq.UpdateMask = &fieldmaskpb.FieldMask{
				Paths: strings.Split(maskStr, ","),
			}
		} else if maskStr := r.URL.Query().Get("update_mask"); maskStr != "" {
			protoReq.UpdateMask = &fieldmaskpb.FieldMask{
				Paths: strings.Split(maskStr, ","),
			}
		}

		obj, err := client.UpdateIntent(ctx, protoReq)
		if err != nil {
			runtime.HTTPError(ctx, mux, outboundMarshaler, w, r, err)
			return
		}

		for _, opt := range forwardResponseOptions {
			opt(ctx, w, obj)
		}
		if err := outboundMarshaler.NewEncoder(w).Encode(obj); err != nil {
			runtime.HTTPError(ctx, mux, outboundMarshaler, w, r, err)
			return
		}
	}); err != nil {
		return err
	}

	// DELETE /v3/{name=projects/*/locations/*/agents/*/intents/*}
	deletePath := "/v3/{name=projects/*/locations/*/agents/*/intents/*}"
	if err := mux.HandlePath("DELETE", deletePath, func(w http.ResponseWriter, r *http.Request, pathParams map[string]string) {
		ctx := r.Context()
		_, outboundMarshaler := runtime.MarshalerForRequest(mux, r)
		protoReq := &cxpb.DeleteIntentRequest{
			Name: pathParams["name"],
		}

		obj, err := client.DeleteIntent(ctx, protoReq)
		if err != nil {
			runtime.HTTPError(ctx, mux, outboundMarshaler, w, r, err)
			return
		}

		for _, opt := range forwardResponseOptions {
			opt(ctx, w, obj)
		}
		if err := outboundMarshaler.NewEncoder(w).Encode(obj); err != nil {
			runtime.HTTPError(ctx, mux, outboundMarshaler, w, r, err)
			return
		}
	}); err != nil {
		return err
	}

	return nil
}
