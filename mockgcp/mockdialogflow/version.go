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
	"strconv"
	"strings"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
	"github.com/grpc-ecosystem/grpc-gateway/v2/utilities"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/anypb"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/fieldmaskpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	cxpb "cloud.google.com/go/dialogflow/cx/apiv3/cxpb"
	"cloud.google.com/go/longrunning/autogen/longrunningpb"
)

type versionsServer struct {
	*MockService
	cxpb.UnimplementedVersionsServer
}

type versionName struct {
	Project  *projects.ProjectData
	Location string
	Agent    string
	Flow     string
	Version  string
}

func (n *versionName) String() string {
	return fmt.Sprintf("projects/%s/locations/%s/agents/%s/flows/%s/versions/%s", n.Project.ID, n.Location, n.Agent, n.Flow, n.Version)
}

func (n *versionName) ParentString() string {
	return fmt.Sprintf("projects/%s/locations/%s/agents/%s/flows/%s", n.Project.ID, n.Location, n.Agent, n.Flow)
}

func (s *MockService) parseVersionName(name string) (*versionName, error) {
	if name == "" {
		return nil, status.Errorf(codes.InvalidArgument, "name must be provided")
	}

	tokens := strings.Split(name, "/")
	if len(tokens) == 10 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "agents" && tokens[6] == "flows" && tokens[8] == "versions" {
		project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
		if err != nil {
			return nil, err
		}

		return &versionName{
			Project:  project,
			Location: tokens[3],
			Agent:    tokens[5],
			Flow:     tokens[7],
			Version:  tokens[9],
		}, nil
	}

	return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid, expected format projects/{project}/locations/{location}/agents/{agent}/flows/{flow}/versions/{version}", name)
}

func (s *MockService) parseVersionParent(parent string) (*versionName, error) {
	if parent == "" {
		return nil, status.Errorf(codes.InvalidArgument, "parent must be provided")
	}

	tokens := strings.Split(parent, "/")
	if len(tokens) == 8 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "agents" && tokens[6] == "flows" {
		project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
		if err != nil {
			return nil, err
		}

		return &versionName{
			Project:  project,
			Location: tokens[3],
			Agent:    tokens[5],
			Flow:     tokens[7],
		}, nil
	}

	return nil, status.Errorf(codes.InvalidArgument, "parent %q is not valid, expected format projects/{project}/locations/{location}/agents/{agent}/flows/{flow}", parent)
}

func (s *versionsServer) CreateVersion(ctx context.Context, req *cxpb.CreateVersionRequest) (*longrunningpb.Operation, error) {
	parent, err := s.parseVersionParent(req.GetParent())
	if err != nil {
		return nil, err
	}

	// Verify parent flow exists
	flowFqn := parent.ParentString()
	flowObj := &cxpb.Flow{}
	if err := s.storage.Get(ctx, flowFqn, flowObj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Flow not found: %s", flowFqn)
		}
		return nil, err
	}

	// Calculate next version ID
	nextVersionID := 1
	versionKind := (&cxpb.Version{}).ProtoReflect().Descriptor()
	prefix := parent.ParentString() + "/versions/"

	if err := s.storage.List(ctx, versionKind, storage.ListOptions{
		Prefix: prefix,
	}, func(obj proto.Message) error {
		item := obj.(*cxpb.Version)
		if strings.HasPrefix(item.GetName(), prefix) {
			suffix := strings.TrimPrefix(item.GetName(), prefix)
			if idNum, err := strconv.Atoi(suffix); err == nil && idNum >= nextVersionID {
				nextVersionID = idNum + 1
			}
		}
		return nil
	}); err != nil {
		return nil, err
	}

	// Snapshot NluSettings from flow
	nluSettings := &cxpb.NluSettings{
		ClassificationThreshold: 0.3,
		ModelType:               cxpb.NluSettings_MODEL_TYPE_ADVANCED,
	}
	if flowObj.GetNluSettings() != nil {
		nluSettings = proto.Clone(flowObj.GetNluSettings()).(*cxpb.NluSettings)
	}

	versionName := fmt.Sprintf("%s/versions/%d", parent.ParentString(), nextVersionID)
	fqn := versionName

	obj := proto.Clone(req.GetVersion()).(*cxpb.Version)
	obj.Name = fqn
	obj.CreateTime = timestamppb.Now()
	obj.State = cxpb.Version_SUCCEEDED
	obj.NluSettings = nluSettings

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	lroPrefix := fmt.Sprintf("projects/%s/locations/%s", parent.Project.ID, parent.Location)
	metadata := &cxpb.CreateVersionOperationMetadata{
		Version: fqn,
	}

	op, err := s.operations.StartLRO(ctx, lroPrefix, nil, func() (proto.Message, error) {
		return obj, nil
	})
	if err != nil {
		return nil, err
	}

	// Real GCP does not return metadata in the initial CreateVersion POST response,
	// but includes CreateVersionOperationMetadata when polling the operation.
	finished := &longrunningpb.Operation{}
	if err := s.storage.Get(ctx, op.GetName(), finished); err == nil {
		if metadataAny, err := anypb.New(metadata); err == nil {
			finished.Metadata = metadataAny
			_ = s.storage.Update(ctx, op.GetName(), finished)
		}
	}

	return op, nil
}

func (s *versionsServer) GetVersion(ctx context.Context, req *cxpb.GetVersionRequest) (*cxpb.Version, error) {
	name, err := s.parseVersionName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &cxpb.Version{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Version not found: %s", fqn)
		}
		return nil, err
	}

	return obj, nil
}

func (s *versionsServer) UpdateVersion(ctx context.Context, req *cxpb.UpdateVersionRequest) (*cxpb.Version, error) {
	reqName := req.GetVersion().GetName()
	name, err := s.parseVersionName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &cxpb.Version{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Version not found: %s", fqn)
		}
		return nil, err
	}

	paths := req.GetUpdateMask().GetPaths()
	if len(paths) == 0 {
		obj.DisplayName = req.GetVersion().GetDisplayName()
		obj.Description = req.GetVersion().GetDescription()
	} else {
		for _, path := range paths {
			switch path {
			case "display_name", "displayName":
				obj.DisplayName = req.GetVersion().GetDisplayName()
			case "description":
				obj.Description = req.GetVersion().GetDescription()
			default:
				return nil, status.Errorf(codes.InvalidArgument, "unsupported update_mask path: %s", path)
			}
		}
	}

	if err := s.storage.Update(ctx, fqn, obj); err != nil {
		return nil, err
	}

	return obj, nil
}

func (s *versionsServer) DeleteVersion(ctx context.Context, req *cxpb.DeleteVersionRequest) (*emptypb.Empty, error) {
	name, err := s.parseVersionName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	deletedObj := &cxpb.Version{}
	if err := s.storage.Delete(ctx, fqn, deletedObj); err != nil {
		return nil, err
	}

	return &emptypb.Empty{}, nil
}

func (s *versionsServer) ListVersions(ctx context.Context, req *cxpb.ListVersionsRequest) (*cxpb.ListVersionsResponse, error) {
	parent, err := s.parseVersionParent(req.GetParent())
	if err != nil {
		return nil, err
	}

	// Verify parent flow exists
	flowFqn := parent.ParentString()
	flowObj := &cxpb.Flow{}
	if err := s.storage.Get(ctx, flowFqn, flowObj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Flow not found: %s", flowFqn)
		}
		return nil, err
	}

	var results []*cxpb.Version
	versionKind := (&cxpb.Version{}).ProtoReflect().Descriptor()
	prefix := parent.ParentString() + "/versions/"

	if err := s.storage.List(ctx, versionKind, storage.ListOptions{
		Prefix: prefix,
	}, func(obj proto.Message) error {
		item := obj.(*cxpb.Version)
		if strings.HasPrefix(item.GetName(), prefix) {
			results = append(results, proto.Clone(item).(*cxpb.Version))
		}
		return nil
	}); err != nil {
		return nil, err
	}

	return &cxpb.ListVersionsResponse{
		Versions: results,
	}, nil
}

func RegisterCXVersionsHandler(ctx context.Context, mux *runtime.ServeMux, conn *grpc.ClientConn) error {
	client := cxpb.NewVersionsClient(conn)
	forwardResponseOptions := mux.GetForwardResponseOptions()

	// POST /v3/{parent=projects/*/locations/*/agents/*/flows/*}/versions
	createPath := "/v3/{parent=projects/*/locations/*/agents/*/flows/*}/versions"
	if err := mux.HandlePath("POST", createPath, func(w http.ResponseWriter, r *http.Request, pathParams map[string]string) {
		ctx := r.Context()
		inboundMarshaler, outboundMarshaler := runtime.MarshalerForRequest(mux, r)
		protoReq := &cxpb.CreateVersionRequest{}
		protoReq.Parent = pathParams["parent"]

		newReader, berr := utilities.IOReaderFactory(r.Body)
		if berr != nil {
			runtime.HTTPError(ctx, mux, outboundMarshaler, w, r, status.Errorf(codes.InvalidArgument, "%v", berr))
			return
		}
		protoReq.Version = &cxpb.Version{}
		if err := inboundMarshaler.NewDecoder(newReader()).Decode(protoReq.Version); err != nil {
			runtime.HTTPError(ctx, mux, outboundMarshaler, w, r, status.Errorf(codes.InvalidArgument, "%v", err))
			return
		}

		obj, err := client.CreateVersion(ctx, protoReq)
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

	// GET /v3/{name=projects/*/locations/*/agents/*/flows/*/versions/*}
	getPath := "/v3/{name=projects/*/locations/*/agents/*/flows/*/versions/*}"
	if err := mux.HandlePath("GET", getPath, func(w http.ResponseWriter, r *http.Request, pathParams map[string]string) {
		ctx := r.Context()
		_, outboundMarshaler := runtime.MarshalerForRequest(mux, r)
		protoReq := &cxpb.GetVersionRequest{
			Name: pathParams["name"],
		}

		obj, err := client.GetVersion(ctx, protoReq)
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

	// PATCH /v3/{version.name=projects/*/locations/*/agents/*/flows/*/versions/*}
	patchPath := "/v3/{version.name=projects/*/locations/*/agents/*/flows/*/versions/*}"
	if err := mux.HandlePath("PATCH", patchPath, func(w http.ResponseWriter, r *http.Request, pathParams map[string]string) {
		ctx := r.Context()
		inboundMarshaler, outboundMarshaler := runtime.MarshalerForRequest(mux, r)
		protoReq := &cxpb.UpdateVersionRequest{}

		newReader, berr := utilities.IOReaderFactory(r.Body)
		if berr != nil {
			runtime.HTTPError(ctx, mux, outboundMarshaler, w, r, status.Errorf(codes.InvalidArgument, "%v", berr))
			return
		}
		protoReq.Version = &cxpb.Version{}
		if err := inboundMarshaler.NewDecoder(newReader()).Decode(protoReq.Version); err != nil {
			runtime.HTTPError(ctx, mux, outboundMarshaler, w, r, status.Errorf(codes.InvalidArgument, "%v", err))
			return
		}
		protoReq.Version.Name = pathParams["version.name"]

		if maskStr := r.URL.Query().Get("updateMask"); maskStr != "" {
			protoReq.UpdateMask = &fieldmaskpb.FieldMask{
				Paths: strings.Split(maskStr, ","),
			}
		} else if maskStr := r.URL.Query().Get("update_mask"); maskStr != "" {
			protoReq.UpdateMask = &fieldmaskpb.FieldMask{
				Paths: strings.Split(maskStr, ","),
			}
		}

		obj, err := client.UpdateVersion(ctx, protoReq)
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

	// DELETE /v3/{name=projects/*/locations/*/agents/*/flows/*/versions/*}
	deletePath := "/v3/{name=projects/*/locations/*/agents/*/flows/*/versions/*}"
	if err := mux.HandlePath("DELETE", deletePath, func(w http.ResponseWriter, r *http.Request, pathParams map[string]string) {
		ctx := r.Context()
		_, outboundMarshaler := runtime.MarshalerForRequest(mux, r)
		protoReq := &cxpb.DeleteVersionRequest{
			Name: pathParams["name"],
		}

		obj, err := client.DeleteVersion(ctx, protoReq)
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

	// GET /v3/{parent=projects/*/locations/*/agents/*/flows/*}/versions
	listPath := "/v3/{parent=projects/*/locations/*/agents/*/flows/*}/versions"
	if err := mux.HandlePath("GET", listPath, func(w http.ResponseWriter, r *http.Request, pathParams map[string]string) {
		ctx := r.Context()
		_, outboundMarshaler := runtime.MarshalerForRequest(mux, r)
		protoReq := &cxpb.ListVersionsRequest{
			Parent: pathParams["parent"],
		}

		obj, err := client.ListVersions(ctx, protoReq)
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
