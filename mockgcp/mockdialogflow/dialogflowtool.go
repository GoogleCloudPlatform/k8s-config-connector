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
	"io"
	"net/http"
	"strings"
	"time"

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
	"google.golang.org/protobuf/types/known/timestamppb"

	pb_v2 "cloud.google.com/go/dialogflow/apiv2/dialogflowpb"
)

type dialogflowToolsServer struct {
	*MockService
	pb_v2.UnimplementedToolsServer
}

type dialogflowToolName struct {
	Project  *projects.ProjectData
	Location string
	Tool     string
}

func (n *dialogflowToolName) String() string {
	return fmt.Sprintf("projects/%s/locations/%s/tools/%s", n.Project.ID, n.Location, n.Tool)
}

func (n *dialogflowToolName) ParentString() string {
	return fmt.Sprintf("projects/%s/locations/%s", n.Project.ID, n.Location)
}

func (s *MockService) parseDialogflowToolName(name string) (*dialogflowToolName, error) {
	if name == "" {
		return nil, status.Errorf(codes.InvalidArgument, "name must be provided")
	}

	tokens := strings.Split(name, "/")
	if len(tokens) == 6 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "tools" {
		project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
		if err != nil {
			return nil, err
		}

		return &dialogflowToolName{
			Project:  project,
			Location: tokens[3],
			Tool:     tokens[5],
		}, nil
	}

	return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid, expected format projects/{project}/locations/{location}/tools/{tool}", name)
}

func (s *MockService) parseDialogflowToolParent(parent string) (*dialogflowToolName, error) {
	if parent == "" {
		return nil, status.Errorf(codes.InvalidArgument, "parent must be provided")
	}

	tokens := strings.Split(parent, "/")
	if len(tokens) == 4 && tokens[0] == "projects" && tokens[2] == "locations" {
		project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
		if err != nil {
			return nil, err
		}

		return &dialogflowToolName{
			Project:  project,
			Location: tokens[3],
		}, nil
	}

	return nil, status.Errorf(codes.InvalidArgument, "parent %q is not valid, expected format projects/{project}/locations/{location}", parent)
}

func (s *dialogflowToolsServer) GetTool(ctx context.Context, req *pb_v2.GetToolRequest) (*pb_v2.Tool, error) {
	name, err := s.parseDialogflowToolName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb_v2.Tool{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Tool with ID %s not found in projects/%s.", name.Tool, name.Project.ID)
		}
		return nil, err
	}

	return obj, nil
}

func (s *dialogflowToolsServer) CreateTool(ctx context.Context, req *pb_v2.CreateToolRequest) (*pb_v2.Tool, error) {
	parent, err := s.parseDialogflowToolParent(req.GetParent())
	if err != nil {
		return nil, err
	}

	toolID := req.GetToolId()
	if toolID == "" {
		toolID = uuid.New().String()
	}

	name := fmt.Sprintf("%s/tools/%s", parent.ParentString(), toolID)
	parsedName, err := s.parseDialogflowToolName(name)
	if err != nil {
		return nil, err
	}

	fqn := parsedName.String()

	now := timestamppb.New(time.Now())

	obj := proto.Clone(req.GetTool()).(*pb_v2.Tool)
	obj.Name = fqn
	obj.CreateTime = now
	obj.UpdateTime = now

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	return obj, nil
}

func (s *dialogflowToolsServer) UpdateTool(ctx context.Context, req *pb_v2.UpdateToolRequest) (*pb_v2.Tool, error) {
	name, err := s.parseDialogflowToolName(req.GetTool().GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb_v2.Tool{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Tool with ID %s not found in projects/%s.", name.Tool, name.Project.ID)
		}
		return nil, err
	}

	paths := req.GetUpdateMask().GetPaths()
	if len(paths) == 0 {
		obj.DisplayName = req.GetTool().GetDisplayName()
		obj.Description = req.GetTool().GetDescription()
		obj.ToolKey = req.GetTool().GetToolKey()
		obj.ActionConfirmationRequirement = req.GetTool().GetActionConfirmationRequirement()
		if req.GetTool().GetFunctionSpec() != nil {
			obj.Specification = &pb_v2.Tool_FunctionSpec{FunctionSpec: req.GetTool().GetFunctionSpec()}
		} else if req.GetTool().GetOpenApiSpec() != nil {
			obj.Specification = &pb_v2.Tool_OpenApiSpec{OpenApiSpec: req.GetTool().GetOpenApiSpec()}
		} else if req.GetTool().GetConnectorSpec() != nil {
			obj.Specification = &pb_v2.Tool_ConnectorSpec{ConnectorSpec: req.GetTool().GetConnectorSpec()}
		}
	} else {
		for _, path := range paths {
			switch path {
			case "display_name", "displayName":
				obj.DisplayName = req.GetTool().GetDisplayName()
			case "description":
				obj.Description = req.GetTool().GetDescription()
			case "tool_key", "toolKey":
				obj.ToolKey = req.GetTool().GetToolKey()
			case "action_confirmation_requirement", "actionConfirmationRequirement":
				obj.ActionConfirmationRequirement = req.GetTool().GetActionConfirmationRequirement()
			case "function_spec", "functionSpec":
				if req.GetTool().GetFunctionSpec() != nil {
					obj.Specification = &pb_v2.Tool_FunctionSpec{FunctionSpec: req.GetTool().GetFunctionSpec()}
				} else {
					obj.Specification = nil
				}
			case "open_api_spec", "openApiSpec":
				if req.GetTool().GetOpenApiSpec() != nil {
					obj.Specification = &pb_v2.Tool_OpenApiSpec{OpenApiSpec: req.GetTool().GetOpenApiSpec()}
				} else {
					obj.Specification = nil
				}
			case "connector_spec", "connectorSpec":
				if req.GetTool().GetConnectorSpec() != nil {
					obj.Specification = &pb_v2.Tool_ConnectorSpec{ConnectorSpec: req.GetTool().GetConnectorSpec()}
				} else {
					obj.Specification = nil
				}
			default:
				return nil, status.Errorf(codes.InvalidArgument, "field %q is not updatable", path)
			}
		}
	}

	obj.UpdateTime = timestamppb.New(time.Now())

	if err := s.storage.Update(ctx, fqn, obj); err != nil {
		return nil, err
	}

	return obj, nil
}

func (s *dialogflowToolsServer) DeleteTool(ctx context.Context, req *pb_v2.DeleteToolRequest) (*emptypb.Empty, error) {
	name, err := s.parseDialogflowToolName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	deletedObj := &pb_v2.Tool{}
	if err := s.storage.Delete(ctx, fqn, deletedObj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Tool with ID %s not found in projects/%s.", name.Tool, name.Project.ID)
		}
		return nil, err
	}

	return &emptypb.Empty{}, nil
}

func (s *dialogflowToolsServer) ListTools(ctx context.Context, req *pb_v2.ListToolsRequest) (*pb_v2.ListToolsResponse, error) {
	parent, err := s.parseDialogflowToolParent(req.GetParent())
	if err != nil {
		return nil, err
	}

	findPrefix := fmt.Sprintf("projects/%s/locations/%s/tools/", parent.Project.ID, parent.Location)

	response := &pb_v2.ListToolsResponse{}
	toolKind := (&pb_v2.Tool{}).ProtoReflect().Descriptor()
	if err := s.storage.List(ctx, toolKind, storage.ListOptions{
		Prefix: findPrefix,
	}, func(obj proto.Message) error {
		tool := obj.(*pb_v2.Tool)
		response.Tools = append(response.Tools, tool)
		return nil
	}); err != nil {
		return nil, err
	}

	return response, nil
}

func RegisterDialogflowToolsHandler(ctx context.Context, mux *runtime.ServeMux, conn *grpc.ClientConn) error {
	client := pb_v2.NewToolsClient(conn)
	forwardResponseOptions := mux.GetForwardResponseOptions()

	for _, prefix := range []string{"/v2", "/v2beta1"} {
		// POST {prefix}/{parent=projects/*/locations/*}/tools
		createPath := prefix + "/{parent=projects/*/locations/*}/tools"
		if err := mux.HandlePath("POST", createPath, func(w http.ResponseWriter, r *http.Request, pathParams map[string]string) {
			ctx := r.Context()
			inboundMarshaler, outboundMarshaler := runtime.MarshalerForRequest(mux, r)
			protoReq := &pb_v2.CreateToolRequest{}
			protoReq.Parent = pathParams["parent"]
			protoReq.ToolId = r.URL.Query().Get("toolId")
			if protoReq.ToolId == "" {
				protoReq.ToolId = r.URL.Query().Get("tool_id")
			}

			newReader, berr := utilities.IOReaderFactory(r.Body)
			if berr != nil {
				runtime.HTTPError(ctx, mux, outboundMarshaler, w, r, status.Errorf(codes.InvalidArgument, "%v", berr))
				return
			}
			protoReq.Tool = &pb_v2.Tool{}
			if err := inboundMarshaler.NewDecoder(newReader()).Decode(protoReq.Tool); err != nil && err != io.EOF {
				runtime.HTTPError(ctx, mux, outboundMarshaler, w, r, status.Errorf(codes.InvalidArgument, "%v", err))
				return
			}

			obj, err := client.CreateTool(ctx, protoReq)
			if err != nil {
				runtime.HTTPError(ctx, mux, outboundMarshaler, w, r, err)
				return
			}

			runtime.ForwardResponseMessage(ctx, mux, outboundMarshaler, w, r, obj, forwardResponseOptions...)
		}); err != nil {
			return err
		}

		// GET {prefix}/{name=projects/*/locations/*/tools/*}
		getPath := prefix + "/{name=projects/*/locations/*/tools/*}"
		if err := mux.HandlePath("GET", getPath, func(w http.ResponseWriter, r *http.Request, pathParams map[string]string) {
			ctx := r.Context()
			_, outboundMarshaler := runtime.MarshalerForRequest(mux, r)
			protoReq := &pb_v2.GetToolRequest{
				Name: pathParams["name"],
			}

			obj, err := client.GetTool(ctx, protoReq)
			if err != nil {
				runtime.HTTPError(ctx, mux, outboundMarshaler, w, r, err)
				return
			}

			runtime.ForwardResponseMessage(ctx, mux, outboundMarshaler, w, r, obj, forwardResponseOptions...)
		}); err != nil {
			return err
		}

		// PATCH {prefix}/{tool.name=projects/*/locations/*/tools/*}
		patchPath := prefix + "/{tool.name=projects/*/locations/*/tools/*}"
		if err := mux.HandlePath("PATCH", patchPath, func(w http.ResponseWriter, r *http.Request, pathParams map[string]string) {
			ctx := r.Context()
			inboundMarshaler, outboundMarshaler := runtime.MarshalerForRequest(mux, r)
			protoReq := &pb_v2.UpdateToolRequest{}
			protoReq.Tool = &pb_v2.Tool{}

			newReader, berr := utilities.IOReaderFactory(r.Body)
			if berr != nil {
				runtime.HTTPError(ctx, mux, outboundMarshaler, w, r, status.Errorf(codes.InvalidArgument, "%v", berr))
				return
			}
			if err := inboundMarshaler.NewDecoder(newReader()).Decode(protoReq.Tool); err != nil && err != io.EOF {
				runtime.HTTPError(ctx, mux, outboundMarshaler, w, r, status.Errorf(codes.InvalidArgument, "%v", err))
				return
			}
			if protoReq.Tool.Name == "" {
				protoReq.Tool.Name = pathParams["tool.name"]
			}

			updateMask := r.URL.Query().Get("updateMask")
			if updateMask == "" {
				updateMask = r.URL.Query().Get("update_mask")
			}
			if updateMask != "" {
				protoReq.UpdateMask = &fieldmaskpb.FieldMask{Paths: strings.Split(updateMask, ",")}
			}

			obj, err := client.UpdateTool(ctx, protoReq)
			if err != nil {
				runtime.HTTPError(ctx, mux, outboundMarshaler, w, r, err)
				return
			}

			runtime.ForwardResponseMessage(ctx, mux, outboundMarshaler, w, r, obj, forwardResponseOptions...)
		}); err != nil {
			return err
		}

		// DELETE {prefix}/{name=projects/*/locations/*/tools/*}
		deletePath := prefix + "/{name=projects/*/locations/*/tools/*}"
		if err := mux.HandlePath("DELETE", deletePath, func(w http.ResponseWriter, r *http.Request, pathParams map[string]string) {
			ctx := r.Context()
			_, outboundMarshaler := runtime.MarshalerForRequest(mux, r)
			protoReq := &pb_v2.DeleteToolRequest{
				Name: pathParams["name"],
			}

			resp, err := client.DeleteTool(ctx, protoReq)
			if err != nil {
				runtime.HTTPError(ctx, mux, outboundMarshaler, w, r, err)
				return
			}

			runtime.ForwardResponseMessage(ctx, mux, outboundMarshaler, w, r, resp, forwardResponseOptions...)
		}); err != nil {
			return err
		}

		// GET {prefix}/{parent=projects/*/locations/*}/tools
		listPath := prefix + "/{parent=projects/*/locations/*}/tools"
		if err := mux.HandlePath("GET", listPath, func(w http.ResponseWriter, r *http.Request, pathParams map[string]string) {
			ctx := r.Context()
			_, outboundMarshaler := runtime.MarshalerForRequest(mux, r)
			protoReq := &pb_v2.ListToolsRequest{
				Parent: pathParams["parent"],
			}

			resp, err := client.ListTools(ctx, protoReq)
			if err != nil {
				runtime.HTTPError(ctx, mux, outboundMarshaler, w, r, err)
				return
			}

			runtime.ForwardResponseMessage(ctx, mux, outboundMarshaler, w, r, resp, forwardResponseOptions...)
		}); err != nil {
			return err
		}
	}

	return nil
}
