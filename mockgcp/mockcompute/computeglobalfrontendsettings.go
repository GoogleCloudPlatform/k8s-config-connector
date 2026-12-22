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

package mockcompute

import (
	"context"
	"fmt"
	"io"
	"net/http"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	"cloud.google.com/go/compute/apiv1/computepb"
	pb "github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/generated/mockgcp/cloud/compute/v1"
	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
)

type GlobalFrontendSettingsV1 struct {
	*MockService
	computepb.UnimplementedGlobalFrontendSettingsServiceServer
}

func (s *GlobalFrontendSettingsV1) Get(ctx context.Context, req *computepb.GetGlobalFrontendSettingRequest) (*computepb.GlobalFrontendSettings, error) {
	project, err := s.Projects.GetProjectByIDOrNumber(req.GetProject())
	if err != nil {
		return nil, status.Errorf(codes.NotFound, "project %q not found: %v", req.GetProject(), err)
	}

	fqn := "projects/" + project.ID + "/global/globalFrontendSettings"
	obj := &computepb.GlobalFrontendSettings{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			obj = s.defaultGlobalFrontendSettings()
			if err := s.storage.Create(ctx, fqn, obj); err != nil {
				return nil, err
			}
		} else {
			return nil, err
		}
	}
	return obj, nil
}

func (s *GlobalFrontendSettingsV1) Patch(ctx context.Context, req *computepb.PatchGlobalFrontendSettingRequest) (*computepb.GlobalFrontendSettingsPatchResponse, error) {
	project, err := s.Projects.GetProjectByIDOrNumber(req.GetProject())
	if err != nil {
		return nil, status.Errorf(codes.NotFound, "project %q not found: %v", req.GetProject(), err)
	}

	fqn := "projects/" + project.ID + "/global/globalFrontendSettings"
	obj := &computepb.GlobalFrontendSettings{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			obj = s.defaultGlobalFrontendSettings()
			if err := s.storage.Create(ctx, fqn, obj); err != nil {
				return nil, err
			}
		} else {
			return nil, err
		}
	}

	newObj := proto.Clone(obj).(*computepb.GlobalFrontendSettings)
	patchObj := req.GetGlobalFrontendSettingsResource()
	if patchObj != nil {
		if patchObj.BundleType != nil {
			newObj.BundleType = patchObj.BundleType
		}
	}

	if newObj.CreationTimestamp == nil {
		newObj.CreationTimestamp = PtrTo("2024-04-01T12:34:56.123456Z")
	}
	if newObj.Id == nil {
		id := s.generateID()
		newObj.Id = &id
	}
	newObj.Name = PtrTo("419_")
	selfLink := fmt.Sprintf("https://www.googleapis.com/compute/v1/projects/%s/global/globalFrontendSettings", project.ID)
	newObj.SelfLink = PtrTo(selfLink)

	if err := s.storage.Update(ctx, fqn, newObj); err != nil {
		return nil, err
	}

	targetLink := fmt.Sprintf("https://www.googleapis.com/compute/v1/projects/%s/global/globalFrontendSettings", project.ID)
	opID := s.generateID()
	op := &pb.Operation{
		OperationType: PtrTo("patch"),
		TargetId:      &opID,
		TargetLink:    PtrTo(targetLink),
		User:          PtrTo("user@example.com"),
	}
	pbOp, err := s.startGlobalLRO(ctx, project.ID, op, func() (proto.Message, error) {
		return newObj, nil
	})
	if err != nil {
		return nil, err
	}

	bytes, err := protojson.Marshal(pbOp)
	if err != nil {
		return nil, err
	}
	computeOp := &computepb.Operation{}
	if err := protojson.Unmarshal(bytes, computeOp); err != nil {
		return nil, err
	}

	return &computepb.GlobalFrontendSettingsPatchResponse{
		Operation: computeOp,
	}, nil
}

func (s *GlobalFrontendSettingsV1) defaultGlobalFrontendSettings() *computepb.GlobalFrontendSettings {
	return &computepb.GlobalFrontendSettings{
		BundleType: PtrTo("INDIVIDUAL"),
		Name:       PtrTo("globalFrontendSettings"),
	}
}

func RegisterGlobalFrontendSettingsHandler(ctx context.Context, mux *runtime.ServeMux, s *GlobalFrontendSettingsV1) error {
	forwardResponseOptions := mux.GetForwardResponseOptions()

	// GET /compute/v1/projects/{project}/global/globalFrontendSettings
	getPath := "/compute/v1/projects/{project}/global/globalFrontendSettings"
	if err := mux.HandlePath("GET", getPath, func(w http.ResponseWriter, r *http.Request, pathParams map[string]string) {
		reqCtx := r.Context()
		_, outboundMarshaler := runtime.MarshalerForRequest(mux, r)
		protoReq := &computepb.GetGlobalFrontendSettingRequest{
			Project: pathParams["project"],
		}

		obj, err := s.Get(reqCtx, protoReq)
		if err != nil {
			runtime.HTTPError(reqCtx, mux, outboundMarshaler, w, r, err)
			return
		}

		runtime.ForwardResponseMessage(reqCtx, mux, outboundMarshaler, w, r, obj, forwardResponseOptions...)
	}); err != nil {
		return err
	}

	// PATCH /compute/v1/projects/{project}/global/globalFrontendSettings
	patchPath := "/compute/v1/projects/{project}/global/globalFrontendSettings"
	if err := mux.HandlePath("PATCH", patchPath, func(w http.ResponseWriter, r *http.Request, pathParams map[string]string) {
		reqCtx := r.Context()
		_, outboundMarshaler := runtime.MarshalerForRequest(mux, r)
		protoReq := &computepb.PatchGlobalFrontendSettingRequest{
			Project: pathParams["project"],
		}
		if updateMask := r.URL.Query().Get("updateMask"); updateMask != "" {
			protoReq.UpdateMask = &updateMask
		}

		bodyBytes, err := io.ReadAll(r.Body)
		if err != nil {
			runtime.HTTPError(reqCtx, mux, outboundMarshaler, w, r, status.Errorf(codes.InvalidArgument, "failed to read body: %v", err))
			return
		}
		if len(bodyBytes) > 0 {
			res := &computepb.GlobalFrontendSettings{}
			if err := protojson.Unmarshal(bodyBytes, res); err != nil {
				runtime.HTTPError(reqCtx, mux, outboundMarshaler, w, r, status.Errorf(codes.InvalidArgument, "failed to unmarshal body: %v", err))
				return
			}
			protoReq.GlobalFrontendSettingsResource = res
		}

		resp, err := s.Patch(reqCtx, protoReq)
		if err != nil {
			runtime.HTTPError(reqCtx, mux, outboundMarshaler, w, r, err)
			return
		}

		runtime.ForwardResponseMessage(reqCtx, mux, outboundMarshaler, w, r, resp, forwardResponseOptions...)
	}); err != nil {
		return err
	}

	return nil
}
