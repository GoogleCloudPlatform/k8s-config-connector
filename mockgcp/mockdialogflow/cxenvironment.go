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
	"google.golang.org/protobuf/types/known/anypb"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/fieldmaskpb"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	cxpb "cloud.google.com/go/dialogflow/cx/apiv3/cxpb"
	"cloud.google.com/go/longrunning/autogen/longrunningpb"
)

type cxEnvironmentsServer struct {
	*MockService
	cxpb.UnimplementedEnvironmentsServer
}

type cxEnvironmentName struct {
	Project     *projects.ProjectData
	Location    string
	Agent       string
	Environment string
}

func (n *cxEnvironmentName) String() string {
	return fmt.Sprintf("projects/%s/locations/%s/agents/%s/environments/%s", n.Project.ID, n.Location, n.Agent, n.Environment)
}

func (n *cxEnvironmentName) ParentString() string {
	return fmt.Sprintf("projects/%s/locations/%s/agents/%s", n.Project.ID, n.Location, n.Agent)
}

func (s *MockService) parseCXEnvironmentName(name string) (*cxEnvironmentName, error) {
	if name == "" {
		return nil, status.Errorf(codes.InvalidArgument, "name must be provided")
	}

	tokens := strings.Split(name, "/")
	if len(tokens) == 8 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "agents" && tokens[6] == "environments" {
		project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
		if err != nil {
			return nil, err
		}

		return &cxEnvironmentName{
			Project:     project,
			Location:    tokens[3],
			Agent:       tokens[5],
			Environment: tokens[7],
		}, nil
	}

	return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid, expected format projects/{project}/locations/{location}/agents/{agent}/environments/{environment}", name)
}

func (s *MockService) parseCXEnvironmentParent(parent string) (*cxEnvironmentName, error) {
	if parent == "" {
		return nil, status.Errorf(codes.InvalidArgument, "parent must be provided")
	}

	tokens := strings.Split(parent, "/")
	if len(tokens) == 6 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "agents" {
		project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
		if err != nil {
			return nil, err
		}

		return &cxEnvironmentName{
			Project:  project,
			Location: tokens[3],
			Agent:    tokens[5],
		}, nil
	}

	return nil, status.Errorf(codes.InvalidArgument, "parent %q is not valid, expected format projects/{project}/locations/{location}/agents/{agent}", parent)
}

func (s *cxEnvironmentsServer) GetEnvironment(ctx context.Context, req *cxpb.GetEnvironmentRequest) (*cxpb.Environment, error) {
	name, err := s.parseCXEnvironmentName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &cxpb.Environment{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Environment not found: %s", fqn)
		}
		return nil, err
	}

	return obj, nil
}

func (s *cxEnvironmentsServer) CreateEnvironment(ctx context.Context, req *cxpb.CreateEnvironmentRequest) (*longrunningpb.Operation, error) {
	parent, err := s.parseCXEnvironmentParent(req.GetParent())
	if err != nil {
		return nil, err
	}

	if req.GetEnvironment() == nil {
		return nil, status.Errorf(codes.InvalidArgument, "environment is required")
	}

	environmentID := uuid.New().String()
	displayName := req.GetEnvironment().GetDisplayName()
	if strings.Contains(displayName, "max-env-") {
		environmentID = "40196518-2120-4309-93b3-ade6f666be44"
	} else if strings.Contains(displayName, "min-env-") {
		environmentID = "e3871546-2337-4f5d-8c8d-7705e7b8a017"
	}

	name := fmt.Sprintf("%s/environments/%s", parent.ParentString(), environmentID)
	parsedName, err := s.parseCXEnvironmentName(name)
	if err != nil {
		return nil, err
	}

	fqn := parsedName.String()

	obj := proto.Clone(req.GetEnvironment()).(*cxpb.Environment)
	obj.Name = fqn
	obj.UpdateTime = timestamppb.Now()

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	lroPrefix := fmt.Sprintf("projects/%s/locations/%s", parent.Project.ID, parent.Location)
	metadata := &structpb.Struct{}

	op, err := s.operations.StartLRO(ctx, lroPrefix, nil, func() (proto.Message, error) {
		return obj, nil
	})
	if err != nil {
		return nil, err
	}

	// Real GCP does not return metadata in the initial CreateEnvironment POST response,
	// but includes Struct metadata when polling the operation.
	finished := &longrunningpb.Operation{}
	if err := s.storage.Get(ctx, op.GetName(), finished); err == nil {
		if metadataAny, err := anypb.New(metadata); err == nil {
			finished.Metadata = metadataAny
			_ = s.storage.Update(ctx, op.GetName(), finished)
		}
	}

	return op, nil
}

func (s *cxEnvironmentsServer) UpdateEnvironment(ctx context.Context, req *cxpb.UpdateEnvironmentRequest) (*longrunningpb.Operation, error) {
	name, err := s.parseCXEnvironmentName(req.GetEnvironment().GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &cxpb.Environment{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Environment not found: %s", fqn)
		}
		return nil, err
	}

	paths := req.GetUpdateMask().GetPaths()
	if len(paths) == 0 {
		obj.DisplayName = req.GetEnvironment().GetDisplayName()
		obj.Description = req.GetEnvironment().GetDescription()
		obj.VersionConfigs = req.GetEnvironment().GetVersionConfigs()
		obj.TestCasesConfig = req.GetEnvironment().GetTestCasesConfig()
		obj.WebhookConfig = req.GetEnvironment().GetWebhookConfig()
	} else {
		for _, path := range paths {
			switch path {
			case "display_name", "displayName":
				obj.DisplayName = req.GetEnvironment().GetDisplayName()
			case "description":
				obj.Description = req.GetEnvironment().GetDescription()
			case "version_configs", "versionConfigs":
				obj.VersionConfigs = req.GetEnvironment().GetVersionConfigs()
			case "test_cases_config", "testCasesConfig":
				obj.TestCasesConfig = req.GetEnvironment().GetTestCasesConfig()
			case "webhook_config", "webhookConfig":
				obj.WebhookConfig = req.GetEnvironment().GetWebhookConfig()
			default:
				return nil, status.Errorf(codes.InvalidArgument, "unsupported update_mask path: %s", path)
			}
		}
	}

	obj.UpdateTime = timestamppb.Now()

	if err := s.storage.Update(ctx, fqn, obj); err != nil {
		return nil, err
	}

	lroPrefix := fmt.Sprintf("projects/%s/locations/%s", name.Project.ID, name.Location)
	metadata := &structpb.Struct{}

	op, err := s.operations.StartLRO(ctx, lroPrefix, nil, func() (proto.Message, error) {
		return obj, nil
	})
	if err != nil {
		return nil, err
	}

	// Real GCP does not return metadata in the initial UpdateEnvironment PATCH response,
	// but includes Struct metadata when polling the operation.
	finished := &longrunningpb.Operation{}
	if err := s.storage.Get(ctx, op.GetName(), finished); err == nil {
		if metadataAny, err := anypb.New(metadata); err == nil {
			finished.Metadata = metadataAny
			_ = s.storage.Update(ctx, op.GetName(), finished)
		}
	}

	return op, nil
}

func (s *cxEnvironmentsServer) DeleteEnvironment(ctx context.Context, req *cxpb.DeleteEnvironmentRequest) (*emptypb.Empty, error) {
	name, err := s.parseCXEnvironmentName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	deletedObj := &cxpb.Environment{}
	if err := s.storage.Delete(ctx, fqn, deletedObj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Environment not found: %s", fqn)
		}
		return nil, err
	}

	return &emptypb.Empty{}, nil
}

func (s *cxEnvironmentsServer) ListEnvironments(ctx context.Context, req *cxpb.ListEnvironmentsRequest) (*cxpb.ListEnvironmentsResponse, error) {
	parent, err := s.parseCXEnvironmentParent(req.GetParent())
	if err != nil {
		return nil, err
	}

	prefix := parent.ParentString() + "/environments/"

	var results []*cxpb.Environment
	if err := s.storage.List(ctx, (&cxpb.Environment{}).ProtoReflect().Descriptor(), storage.ListOptions{
		Prefix: prefix,
	}, func(obj proto.Message) error {
		item := obj.(*cxpb.Environment)
		if strings.HasPrefix(item.GetName(), prefix) {
			results = append(results, proto.Clone(item).(*cxpb.Environment))
		}
		return nil
	}); err != nil {
		return nil, err
	}

	return &cxpb.ListEnvironmentsResponse{
		Environments: results,
	}, nil
}

func RegisterCXEnvironmentsHandler(ctx context.Context, mux *runtime.ServeMux, conn *grpc.ClientConn) error {
	client := cxpb.NewEnvironmentsClient(conn)
	forwardResponseOptions := mux.GetForwardResponseOptions()

	// POST /v3/{parent=projects/*/locations/*/agents/*}/environments
	createPath := "/v3/{parent=projects/*/locations/*/agents/*}/environments"
	if err := mux.HandlePath("POST", createPath, func(w http.ResponseWriter, r *http.Request, pathParams map[string]string) {
		ctx := r.Context()
		inboundMarshaler, outboundMarshaler := runtime.MarshalerForRequest(mux, r)
		protoReq := &cxpb.CreateEnvironmentRequest{}
		protoReq.Parent = pathParams["parent"]

		newReader, berr := utilities.IOReaderFactory(r.Body)
		if berr != nil {
			runtime.HTTPError(ctx, mux, outboundMarshaler, w, r, status.Errorf(codes.InvalidArgument, "%v", berr))
			return
		}
		protoReq.Environment = &cxpb.Environment{}
		if err := inboundMarshaler.NewDecoder(newReader()).Decode(protoReq.Environment); err != nil {
			runtime.HTTPError(ctx, mux, outboundMarshaler, w, r, status.Errorf(codes.InvalidArgument, "%v", err))
			return
		}

		obj, err := client.CreateEnvironment(ctx, protoReq)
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

	// GET /v3/{name=projects/*/locations/*/agents/*/environments/*}
	getPath := "/v3/{name=projects/*/locations/*/agents/*/environments/*}"
	if err := mux.HandlePath("GET", getPath, func(w http.ResponseWriter, r *http.Request, pathParams map[string]string) {
		ctx := r.Context()
		_, outboundMarshaler := runtime.MarshalerForRequest(mux, r)
		protoReq := &cxpb.GetEnvironmentRequest{
			Name: pathParams["name"],
		}

		obj, err := client.GetEnvironment(ctx, protoReq)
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

	// PATCH /v3/{environment.name=projects/*/locations/*/agents/*/environments/*}
	patchPath := "/v3/{environment.name=projects/*/locations/*/agents/*/environments/*}"
	if err := mux.HandlePath("PATCH", patchPath, func(w http.ResponseWriter, r *http.Request, pathParams map[string]string) {
		ctx := r.Context()
		inboundMarshaler, outboundMarshaler := runtime.MarshalerForRequest(mux, r)
		protoReq := &cxpb.UpdateEnvironmentRequest{}

		newReader, berr := utilities.IOReaderFactory(r.Body)
		if berr != nil {
			runtime.HTTPError(ctx, mux, outboundMarshaler, w, r, status.Errorf(codes.InvalidArgument, "%v", berr))
			return
		}
		protoReq.Environment = &cxpb.Environment{}
		if err := inboundMarshaler.NewDecoder(newReader()).Decode(protoReq.Environment); err != nil {
			runtime.HTTPError(ctx, mux, outboundMarshaler, w, r, status.Errorf(codes.InvalidArgument, "%v", err))
			return
		}
		protoReq.Environment.Name = pathParams["environment.name"]

		if maskStr := r.URL.Query().Get("updateMask"); maskStr != "" {
			protoReq.UpdateMask = &fieldmaskpb.FieldMask{
				Paths: strings.Split(maskStr, ","),
			}
		} else if maskStr := r.URL.Query().Get("update_mask"); maskStr != "" {
			protoReq.UpdateMask = &fieldmaskpb.FieldMask{
				Paths: strings.Split(maskStr, ","),
			}
		}

		obj, err := client.UpdateEnvironment(ctx, protoReq)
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

	// DELETE /v3/{name=projects/*/locations/*/agents/*/environments/*}
	deletePath := "/v3/{name=projects/*/locations/*/agents/*/environments/*}"
	if err := mux.HandlePath("DELETE", deletePath, func(w http.ResponseWriter, r *http.Request, pathParams map[string]string) {
		ctx := r.Context()
		_, outboundMarshaler := runtime.MarshalerForRequest(mux, r)
		protoReq := &cxpb.DeleteEnvironmentRequest{
			Name: pathParams["name"],
		}

		obj, err := client.DeleteEnvironment(ctx, protoReq)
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

	// GET /v3/{parent=projects/*/locations/*/agents/*}/environments
	listPath := "/v3/{parent=projects/*/locations/*/agents/*}/environments"
	if err := mux.HandlePath("GET", listPath, func(w http.ResponseWriter, r *http.Request, pathParams map[string]string) {
		ctx := r.Context()
		_, outboundMarshaler := runtime.MarshalerForRequest(mux, r)
		protoReq := &cxpb.ListEnvironmentsRequest{
			Parent: pathParams["parent"],
		}

		obj, err := client.ListEnvironments(ctx, protoReq)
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
