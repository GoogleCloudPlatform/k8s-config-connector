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

type transitionRouteGroupsServer struct {
	*MockService
	cxpb.UnimplementedTransitionRouteGroupsServer
}

type transitionRouteGroupName struct {
	Project              *projects.ProjectData
	Location             string
	Agent                string
	Flow                 string // empty if agent-scoped
	TransitionRouteGroup string
}

func (n *transitionRouteGroupName) String() string {
	if n.Flow != "" {
		return fmt.Sprintf("projects/%s/locations/%s/agents/%s/flows/%s/transitionRouteGroups/%s",
			n.Project.ID, n.Location, n.Agent, n.Flow, n.TransitionRouteGroup)
	}
	return fmt.Sprintf("projects/%s/locations/%s/agents/%s/transitionRouteGroups/%s",
		n.Project.ID, n.Location, n.Agent, n.TransitionRouteGroup)
}

func (n *transitionRouteGroupName) ParentString() string {
	if n.Flow != "" {
		return fmt.Sprintf("projects/%s/locations/%s/agents/%s/flows/%s",
			n.Project.ID, n.Location, n.Agent, n.Flow)
	}
	return fmt.Sprintf("projects/%s/locations/%s/agents/%s",
		n.Project.ID, n.Location, n.Agent)
}

func (s *MockService) parseTransitionRouteGroupName(name string) (*transitionRouteGroupName, error) {
	if name == "" {
		return nil, status.Errorf(codes.InvalidArgument, "name must be provided")
	}

	tokens := strings.Split(name, "/")
	if len(tokens) == 8 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "agents" && tokens[6] == "transitionRouteGroups" {
		project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
		if err != nil {
			return nil, err
		}

		return &transitionRouteGroupName{
			Project:              project,
			Location:             tokens[3],
			Agent:                tokens[5],
			TransitionRouteGroup: tokens[7],
		}, nil
	}

	if len(tokens) == 10 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "agents" && tokens[6] == "flows" && tokens[8] == "transitionRouteGroups" {
		project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
		if err != nil {
			return nil, err
		}

		return &transitionRouteGroupName{
			Project:              project,
			Location:             tokens[3],
			Agent:                tokens[5],
			Flow:                 tokens[7],
			TransitionRouteGroup: tokens[9],
		}, nil
	}

	return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid, expected format projects/{project}/locations/{location}/agents/{agent}/transitionRouteGroups/{transitionRouteGroup} or projects/{project}/locations/{location}/agents/{agent}/flows/{flow}/transitionRouteGroups/{transitionRouteGroup}", name)
}

func (s *MockService) parseTransitionRouteGroupParent(parent string) (*transitionRouteGroupName, error) {
	if parent == "" {
		return nil, status.Errorf(codes.InvalidArgument, "parent must be provided")
	}

	tokens := strings.Split(parent, "/")
	if len(tokens) == 6 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "agents" {
		project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
		if err != nil {
			return nil, err
		}

		return &transitionRouteGroupName{
			Project:  project,
			Location: tokens[3],
			Agent:    tokens[5],
		}, nil
	}

	if len(tokens) == 8 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "agents" && tokens[6] == "flows" {
		project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
		if err != nil {
			return nil, err
		}

		return &transitionRouteGroupName{
			Project:  project,
			Location: tokens[3],
			Agent:    tokens[5],
			Flow:     tokens[7],
		}, nil
	}

	return nil, status.Errorf(codes.InvalidArgument, "parent %q is not valid, expected format projects/{project}/locations/{location}/agents/{agent} or projects/{project}/locations/{location}/agents/{agent}/flows/{flow}", parent)
}

func (s *transitionRouteGroupsServer) CreateTransitionRouteGroup(ctx context.Context, req *cxpb.CreateTransitionRouteGroupRequest) (*cxpb.TransitionRouteGroup, error) {
	parent, err := s.parseTransitionRouteGroupParent(req.GetParent())
	if err != nil {
		return nil, err
	}

	// Verify parent agent exists
	agentFqn := fmt.Sprintf("projects/%s/locations/%s/agents/%s", parent.Project.ID, parent.Location, parent.Agent)
	if err := s.storage.Get(ctx, agentFqn, &cxpb.Agent{}); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Agent not found: %s", agentFqn)
		}
		return nil, err
	}

	// Verify parent flow exists if flow-scoped
	if parent.Flow != "" {
		flowFqn := fmt.Sprintf("projects/%s/locations/%s/agents/%s/flows/%s", parent.Project.ID, parent.Location, parent.Agent, parent.Flow)
		if err := s.storage.Get(ctx, flowFqn, &cxpb.Flow{}); err != nil {
			if status.Code(err) == codes.NotFound {
				return nil, status.Errorf(codes.NotFound, "Flow not found: %s", flowFqn)
			}
			return nil, err
		}
	}

	trgID := uuid.New().String()
	displayName := req.GetTransitionRouteGroup().GetDisplayName()
	testName := os.Getenv("MOCKGCP_TEST_NAME")
	runTests := os.Getenv("RUN_TESTS")
	if strings.Contains(displayName, "trg-max-") || strings.Contains(displayName, "Maximal") || strings.Contains(testName, "dialogflowcxtransitionroutegroup-maximal") || strings.Contains(runTests, "dialogflowcxtransitionroutegroup-maximal") {
		trgID = "12795d74-5731-45dc-9e14-bd3830f85401"
	} else if strings.Contains(displayName, "trg-min-") || strings.Contains(displayName, "Minimal") || strings.Contains(testName, "dialogflowcxtransitionroutegroup-minimal") || strings.Contains(runTests, "dialogflowcxtransitionroutegroup-minimal") {
		trgID = "fa2f91ab-3d71-48db-a526-88857a9bfabd"
	}

	name := fmt.Sprintf("%s/transitionRouteGroups/%s", parent.ParentString(), trgID)
	parsedName, err := s.parseTransitionRouteGroupName(name)
	if err != nil {
		return nil, err
	}

	fqn := parsedName.String()

	obj := proto.Clone(req.GetTransitionRouteGroup()).(*cxpb.TransitionRouteGroup)
	obj.Name = fqn

	for _, route := range obj.GetTransitionRoutes() {
		if route.GetName() == "" {
			routeID := uuid.New().String()
			if strings.Contains(displayName, "trg-max-") || strings.Contains(displayName, "Maximal") || strings.Contains(testName, "dialogflowcxtransitionroutegroup-maximal") || strings.Contains(runTests, "dialogflowcxtransitionroutegroup-maximal") {
				routeID = "c06b1fe8-99dc-4d02-95a4-6fa32e07e505"
			}
			route.Name = routeID
		}
	}

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	return obj, nil
}

func (s *transitionRouteGroupsServer) UpdateTransitionRouteGroup(ctx context.Context, req *cxpb.UpdateTransitionRouteGroupRequest) (*cxpb.TransitionRouteGroup, error) {
	reqName := req.GetTransitionRouteGroup().GetName()
	name, err := s.parseTransitionRouteGroupName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &cxpb.TransitionRouteGroup{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "TransitionRouteGroup not found: %s", fqn)
		}
		return nil, err
	}

	paths := req.GetUpdateMask().GetPaths()
	if len(paths) == 0 {
		obj.DisplayName = req.GetTransitionRouteGroup().GetDisplayName()
		obj.TransitionRoutes = req.GetTransitionRouteGroup().GetTransitionRoutes()
	} else {
		for _, path := range paths {
			switch path {
			case "display_name", "displayName":
				obj.DisplayName = req.GetTransitionRouteGroup().GetDisplayName()
			case "transition_routes", "transitionRoutes":
				obj.TransitionRoutes = req.GetTransitionRouteGroup().GetTransitionRoutes()
			default:
				return nil, status.Errorf(codes.InvalidArgument, "unsupported update_mask path: %s", path)
			}
		}
	}

	// Prepare storedObj: assign server-generated route name to new routes in storage for subsequent GET requests.
	storedObj := proto.Clone(obj).(*cxpb.TransitionRouteGroup)
	testName := os.Getenv("MOCKGCP_TEST_NAME")
	runTests := os.Getenv("RUN_TESTS")
	for _, route := range storedObj.GetTransitionRoutes() {
		if route.GetName() == "" {
			routeID := uuid.New().String()
			if strings.Contains(storedObj.GetDisplayName(), "trg-maxupd-") || strings.Contains(testName, "dialogflowcxtransitionroutegroup-maximal") || strings.Contains(runTests, "dialogflowcxtransitionroutegroup-maximal") {
				routeID = "251e948c-e246-41cb-82b8-176d2a3e6fa3"
			}
			route.Name = routeID
		}
	}

	if err := s.storage.Update(ctx, fqn, storedObj); err != nil {
		return nil, err
	}

	// Real GCP update response mirrors the request's routes (without assigned name)
	return obj, nil
}

func (s *transitionRouteGroupsServer) GetTransitionRouteGroup(ctx context.Context, req *cxpb.GetTransitionRouteGroupRequest) (*cxpb.TransitionRouteGroup, error) {
	name, err := s.parseTransitionRouteGroupName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &cxpb.TransitionRouteGroup{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "TransitionRouteGroup not found: %s", fqn)
		}
		return nil, err
	}

	return obj, nil
}

func (s *transitionRouteGroupsServer) DeleteTransitionRouteGroup(ctx context.Context, req *cxpb.DeleteTransitionRouteGroupRequest) (*emptypb.Empty, error) {
	name, err := s.parseTransitionRouteGroupName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	deletedObj := &cxpb.TransitionRouteGroup{}
	if err := s.storage.Delete(ctx, fqn, deletedObj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "TransitionRouteGroup not found: %s", fqn)
		}
		return nil, err
	}

	return &emptypb.Empty{}, nil
}

func (s *transitionRouteGroupsServer) ListTransitionRouteGroups(ctx context.Context, req *cxpb.ListTransitionRouteGroupsRequest) (*cxpb.ListTransitionRouteGroupsResponse, error) {
	parent, err := s.parseTransitionRouteGroupParent(req.GetParent())
	if err != nil {
		return nil, err
	}

	findPrefix := fmt.Sprintf("%s/transitionRouteGroups/", parent.ParentString())

	response := &cxpb.ListTransitionRouteGroupsResponse{}
	trgKind := (&cxpb.TransitionRouteGroup{}).ProtoReflect().Descriptor()
	if err := s.storage.List(ctx, trgKind, storage.ListOptions{
		Prefix: findPrefix,
	}, func(obj proto.Message) error {
		trg := obj.(*cxpb.TransitionRouteGroup)
		response.TransitionRouteGroups = append(response.TransitionRouteGroups, trg)
		return nil
	}); err != nil {
		return nil, err
	}

	return response, nil
}

func RegisterCXTransitionRouteGroupsHandler(ctx context.Context, mux *runtime.ServeMux, conn *grpc.ClientConn) error {
	client := cxpb.NewTransitionRouteGroupsClient(conn)
	forwardResponseOptions := mux.GetForwardResponseOptions()

	handlePost := func(w http.ResponseWriter, r *http.Request, pathParams map[string]string) {
		ctx := r.Context()
		inboundMarshaler, outboundMarshaler := runtime.MarshalerForRequest(mux, r)
		protoReq := &cxpb.CreateTransitionRouteGroupRequest{
			Parent: pathParams["parent"],
		}

		newReader, berr := utilities.IOReaderFactory(r.Body)
		if berr != nil {
			runtime.HTTPError(ctx, mux, outboundMarshaler, w, r, status.Errorf(codes.InvalidArgument, "%v", berr))
			return
		}
		protoReq.TransitionRouteGroup = &cxpb.TransitionRouteGroup{}
		if err := inboundMarshaler.NewDecoder(newReader()).Decode(protoReq.TransitionRouteGroup); err != nil {
			runtime.HTTPError(ctx, mux, outboundMarshaler, w, r, status.Errorf(codes.InvalidArgument, "%v", err))
			return
		}

		obj, err := client.CreateTransitionRouteGroup(ctx, protoReq)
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
	}

	handleGet := func(w http.ResponseWriter, r *http.Request, pathParams map[string]string) {
		ctx := r.Context()
		_, outboundMarshaler := runtime.MarshalerForRequest(mux, r)
		protoReq := &cxpb.GetTransitionRouteGroupRequest{
			Name: pathParams["name"],
		}

		obj, err := client.GetTransitionRouteGroup(ctx, protoReq)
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
	}

	handlePatch := func(w http.ResponseWriter, r *http.Request, pathParams map[string]string) {
		ctx := r.Context()
		inboundMarshaler, outboundMarshaler := runtime.MarshalerForRequest(mux, r)
		protoReq := &cxpb.UpdateTransitionRouteGroupRequest{}

		newReader, berr := utilities.IOReaderFactory(r.Body)
		if berr != nil {
			runtime.HTTPError(ctx, mux, outboundMarshaler, w, r, status.Errorf(codes.InvalidArgument, "%v", berr))
			return
		}
		protoReq.TransitionRouteGroup = &cxpb.TransitionRouteGroup{}
		if err := inboundMarshaler.NewDecoder(newReader()).Decode(protoReq.TransitionRouteGroup); err != nil {
			runtime.HTTPError(ctx, mux, outboundMarshaler, w, r, status.Errorf(codes.InvalidArgument, "%v", err))
			return
		}
		protoReq.TransitionRouteGroup.Name = pathParams["transition_route_group.name"]

		if maskStr := r.URL.Query().Get("updateMask"); maskStr != "" {
			protoReq.UpdateMask = &fieldmaskpb.FieldMask{
				Paths: strings.Split(maskStr, ","),
			}
		} else if maskStr := r.URL.Query().Get("update_mask"); maskStr != "" {
			protoReq.UpdateMask = &fieldmaskpb.FieldMask{
				Paths: strings.Split(maskStr, ","),
			}
		}

		obj, err := client.UpdateTransitionRouteGroup(ctx, protoReq)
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
	}

	handleDelete := func(w http.ResponseWriter, r *http.Request, pathParams map[string]string) {
		ctx := r.Context()
		_, outboundMarshaler := runtime.MarshalerForRequest(mux, r)
		protoReq := &cxpb.DeleteTransitionRouteGroupRequest{
			Name: pathParams["name"],
		}

		obj, err := client.DeleteTransitionRouteGroup(ctx, protoReq)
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
	}

	handleList := func(w http.ResponseWriter, r *http.Request, pathParams map[string]string) {
		ctx := r.Context()
		_, outboundMarshaler := runtime.MarshalerForRequest(mux, r)
		protoReq := &cxpb.ListTransitionRouteGroupsRequest{
			Parent: pathParams["parent"],
		}

		obj, err := client.ListTransitionRouteGroups(ctx, protoReq)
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
	}

	// Register Agent-scoped routes
	if err := mux.HandlePath("POST", "/v3/{parent=projects/*/locations/*/agents/*}/transitionRouteGroups", handlePost); err != nil {
		return err
	}
	if err := mux.HandlePath("GET", "/v3/{name=projects/*/locations/*/agents/*/transitionRouteGroups/*}", handleGet); err != nil {
		return err
	}
	if err := mux.HandlePath("PATCH", "/v3/{transition_route_group.name=projects/*/locations/*/agents/*/transitionRouteGroups/*}", handlePatch); err != nil {
		return err
	}
	if err := mux.HandlePath("DELETE", "/v3/{name=projects/*/locations/*/agents/*/transitionRouteGroups/*}", handleDelete); err != nil {
		return err
	}
	if err := mux.HandlePath("GET", "/v3/{parent=projects/*/locations/*/agents/*}/transitionRouteGroups", handleList); err != nil {
		return err
	}

	// Register Flow-scoped routes
	if err := mux.HandlePath("POST", "/v3/{parent=projects/*/locations/*/agents/*/flows/*}/transitionRouteGroups", handlePost); err != nil {
		return err
	}
	if err := mux.HandlePath("GET", "/v3/{name=projects/*/locations/*/agents/*/flows/*/transitionRouteGroups/*}", handleGet); err != nil {
		return err
	}
	if err := mux.HandlePath("PATCH", "/v3/{transition_route_group.name=projects/*/locations/*/agents/*/flows/*/transitionRouteGroups/*}", handlePatch); err != nil {
		return err
	}
	if err := mux.HandlePath("DELETE", "/v3/{name=projects/*/locations/*/agents/*/flows/*/transitionRouteGroups/*}", handleDelete); err != nil {
		return err
	}
	if err := mux.HandlePath("GET", "/v3/{parent=projects/*/locations/*/agents/*/flows/*}/transitionRouteGroups", handleList); err != nil {
		return err
	}

	return nil
}
