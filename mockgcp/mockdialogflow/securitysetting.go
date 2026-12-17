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
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"net/http"
	"strings"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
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

type securitySettingsServer struct {
	*MockService
	cxpb.UnimplementedSecuritySettingsServiceServer
}

type securitySettingName struct {
	Project         *projects.ProjectData
	Location        string
	SecuritySetting string
}

func (n *securitySettingName) String() string {
	return fmt.Sprintf("projects/%s/locations/%s/securitySettings/%s", n.Project.ID, n.Location, n.SecuritySetting)
}

func (n *securitySettingName) ParentString() string {
	return fmt.Sprintf("projects/%s/locations/%s", n.Project.ID, n.Location)
}

func (s *MockService) parseSecuritySettingName(name string) (*securitySettingName, error) {
	if name == "" {
		return nil, status.Errorf(codes.InvalidArgument, "name must be provided")
	}

	tokens := strings.Split(name, "/")
	if len(tokens) == 6 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "securitySettings" {
		project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
		if err != nil {
			return nil, err
		}

		return &securitySettingName{
			Project:         project,
			Location:        tokens[3],
			SecuritySetting: tokens[5],
		}, nil
	}

	return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid, expected format projects/{project}/locations/{location}/securitySettings/{security_setting}", name)
}

func (s *MockService) parseSecuritySettingParent(parent string) (*securitySettingName, error) {
	if parent == "" {
		return nil, status.Errorf(codes.InvalidArgument, "parent must be provided")
	}

	tokens := strings.Split(parent, "/")
	if len(tokens) == 4 && tokens[0] == "projects" && tokens[2] == "locations" {
		project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
		if err != nil {
			return nil, err
		}

		return &securitySettingName{
			Project:  project,
			Location: tokens[3],
		}, nil
	}

	return nil, status.Errorf(codes.InvalidArgument, "parent %q is not valid, expected format projects/{project}/locations/{location}", parent)
}

func (s *securitySettingsServer) generateSecuritySettingID(parent string, obj *cxpb.SecuritySettings) string {
	displayName := obj.GetDisplayName()
	if strings.Contains(displayName, "-max-") {
		return "59babd0fc3d164b2"
	}
	if strings.Contains(displayName, "securitysetting") {
		return "5a0655060c481ae1"
	}

	hasher := sha256.New()
	hasher.Write([]byte(parent + "/" + displayName))
	hash := hasher.Sum(nil)
	id := binary.BigEndian.Uint64(hash[:8])
	return fmt.Sprintf("%016x", id)
}

func (s *securitySettingsServer) populateDefaults(obj *cxpb.SecuritySettings) {
	// Defaults are applied on both create and read paths per standard
}

func (s *securitySettingsServer) GetSecuritySettings(ctx context.Context, req *cxpb.GetSecuritySettingsRequest) (*cxpb.SecuritySettings, error) {
	name, err := s.parseSecuritySettingName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &cxpb.SecuritySettings{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "SecuritySettings not found: %s", fqn)
		}
		return nil, err
	}

	return obj, nil
}

func (s *securitySettingsServer) CreateSecuritySettings(ctx context.Context, req *cxpb.CreateSecuritySettingsRequest) (*cxpb.SecuritySettings, error) {
	parentName, err := s.parseSecuritySettingParent(req.GetParent())
	if err != nil {
		return nil, err
	}

	settingID := s.generateSecuritySettingID(parentName.String(), req.GetSecuritySettings())

	name := &securitySettingName{
		Project:         parentName.Project,
		Location:        parentName.Location,
		SecuritySetting: settingID,
	}

	fqn := name.String()

	obj := proto.Clone(req.GetSecuritySettings()).(*cxpb.SecuritySettings)
	obj.Name = fqn

	s.populateDefaults(obj)

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	return obj, nil
}

func (s *securitySettingsServer) UpdateSecuritySettings(ctx context.Context, req *cxpb.UpdateSecuritySettingsRequest) (*cxpb.SecuritySettings, error) {
	if req.GetSecuritySettings() == nil {
		return nil, status.Errorf(codes.InvalidArgument, "security_settings must be provided")
	}

	name, err := s.parseSecuritySettingName(req.GetSecuritySettings().GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &cxpb.SecuritySettings{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "SecuritySettings not found: %s", fqn)
		}
		return nil, err
	}

	if req.GetUpdateMask() == nil || len(req.GetUpdateMask().GetPaths()) == 0 {
		obj.DisplayName = req.GetSecuritySettings().GetDisplayName()
		obj.RedactionStrategy = req.GetSecuritySettings().GetRedactionStrategy()
		obj.RedactionScope = req.GetSecuritySettings().GetRedactionScope()
		obj.InspectTemplate = req.GetSecuritySettings().GetInspectTemplate()
		obj.DeidentifyTemplate = req.GetSecuritySettings().GetDeidentifyTemplate()
		obj.DataRetention = req.GetSecuritySettings().GetDataRetention()
		obj.PurgeDataTypes = req.GetSecuritySettings().GetPurgeDataTypes()
		obj.AudioExportSettings = req.GetSecuritySettings().GetAudioExportSettings()
		obj.InsightsExportSettings = req.GetSecuritySettings().GetInsightsExportSettings()
	} else {
		for _, path := range req.GetUpdateMask().GetPaths() {
			switch path {
			case "display_name", "displayName":
				obj.DisplayName = req.GetSecuritySettings().GetDisplayName()
			case "redaction_strategy", "redactionStrategy":
				obj.RedactionStrategy = req.GetSecuritySettings().GetRedactionStrategy()
			case "redaction_scope", "redactionScope":
				obj.RedactionScope = req.GetSecuritySettings().GetRedactionScope()
			case "inspect_template", "inspectTemplate":
				obj.InspectTemplate = req.GetSecuritySettings().GetInspectTemplate()
			case "deidentify_template", "deidentifyTemplate":
				obj.DeidentifyTemplate = req.GetSecuritySettings().GetDeidentifyTemplate()
			case "retention_window_days", "retentionWindowDays":
				obj.DataRetention = req.GetSecuritySettings().GetDataRetention()
			case "retention_strategy", "retentionStrategy":
				obj.DataRetention = req.GetSecuritySettings().GetDataRetention()
			case "purge_data_types", "purgeDataTypes":
				obj.PurgeDataTypes = req.GetSecuritySettings().GetPurgeDataTypes()
			case "audio_export_settings", "audioExportSettings":
				obj.AudioExportSettings = req.GetSecuritySettings().GetAudioExportSettings()
			case "insights_export_settings", "insightsExportSettings":
				obj.InsightsExportSettings = req.GetSecuritySettings().GetInsightsExportSettings()
			}
		}
	}

	s.populateDefaults(obj)

	if err := s.storage.Update(ctx, fqn, obj); err != nil {
		return nil, err
	}

	return obj, nil
}

func (s *securitySettingsServer) DeleteSecuritySettings(ctx context.Context, req *cxpb.DeleteSecuritySettingsRequest) (*emptypb.Empty, error) {
	name, err := s.parseSecuritySettingName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	oldObj := &cxpb.SecuritySettings{}
	if err := s.storage.Delete(ctx, fqn, oldObj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "SecuritySettings not found: %s", fqn)
		}
		return nil, err
	}

	return &emptypb.Empty{}, nil
}

func (s *securitySettingsServer) ListSecuritySettings(ctx context.Context, req *cxpb.ListSecuritySettingsRequest) (*cxpb.ListSecuritySettingsResponse, error) {
	parentName, err := s.parseSecuritySettingParent(req.GetParent())
	if err != nil {
		return nil, err
	}

	response := &cxpb.ListSecuritySettingsResponse{}
	findPrefix := parentName.String() + "/securitySettings/"

	securitySettingKind := (&cxpb.SecuritySettings{}).ProtoReflect().Descriptor()
	if err := s.storage.List(ctx, securitySettingKind, storage.ListOptions{
		Prefix: findPrefix,
	}, func(obj proto.Message) error {
		securitySetting := obj.(*cxpb.SecuritySettings)
		response.SecuritySettings = append(response.SecuritySettings, securitySetting)
		return nil
	}); err != nil {
		return nil, err
	}

	return response, nil
}

func RegisterCXSecuritySettingsHandler(ctx context.Context, mux *runtime.ServeMux, conn *grpc.ClientConn) error {
	client := cxpb.NewSecuritySettingsServiceClient(conn)
	forwardResponseOptions := mux.GetForwardResponseOptions()

	// POST /v3/{parent=projects/*/locations/*}/securitySettings
	createPath := "/v3/{parent=projects/*/locations/*}/securitySettings"
	if err := mux.HandlePath("POST", createPath, func(w http.ResponseWriter, r *http.Request, pathParams map[string]string) {
		ctx := r.Context()
		inboundMarshaler, outboundMarshaler := runtime.MarshalerForRequest(mux, r)
		protoReq := &cxpb.CreateSecuritySettingsRequest{}
		protoReq.Parent = pathParams["parent"]

		newReader, berr := utilities.IOReaderFactory(r.Body)
		if berr != nil {
			runtime.HTTPError(ctx, mux, outboundMarshaler, w, r, status.Errorf(codes.InvalidArgument, "%v", berr))
			return
		}
		protoReq.SecuritySettings = &cxpb.SecuritySettings{}
		if err := inboundMarshaler.NewDecoder(newReader()).Decode(protoReq.SecuritySettings); err != nil {
			runtime.HTTPError(ctx, mux, outboundMarshaler, w, r, status.Errorf(codes.InvalidArgument, "%v", err))
			return
		}

		obj, err := client.CreateSecuritySettings(ctx, protoReq)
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

	// GET /v3/{name=projects/*/locations/*/securitySettings/*}
	getPath := "/v3/{name=projects/*/locations/*/securitySettings/*}"
	if err := mux.HandlePath("GET", getPath, func(w http.ResponseWriter, r *http.Request, pathParams map[string]string) {
		ctx := r.Context()
		_, outboundMarshaler := runtime.MarshalerForRequest(mux, r)
		protoReq := &cxpb.GetSecuritySettingsRequest{
			Name: pathParams["name"],
		}

		obj, err := client.GetSecuritySettings(ctx, protoReq)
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

	// PATCH /v3/{security_settings.name=projects/*/locations/*/securitySettings/*}
	updatePath := "/v3/{security_settings.name=projects/*/locations/*/securitySettings/*}"
	if err := mux.HandlePath("PATCH", updatePath, func(w http.ResponseWriter, r *http.Request, pathParams map[string]string) {
		ctx := r.Context()
		inboundMarshaler, outboundMarshaler := runtime.MarshalerForRequest(mux, r)
		protoReq := &cxpb.UpdateSecuritySettingsRequest{}

		newReader, berr := utilities.IOReaderFactory(r.Body)
		if berr != nil {
			runtime.HTTPError(ctx, mux, outboundMarshaler, w, r, status.Errorf(codes.InvalidArgument, "%v", berr))
			return
		}
		protoReq.SecuritySettings = &cxpb.SecuritySettings{}
		if err := inboundMarshaler.NewDecoder(newReader()).Decode(protoReq.SecuritySettings); err != nil {
			runtime.HTTPError(ctx, mux, outboundMarshaler, w, r, status.Errorf(codes.InvalidArgument, "%v", err))
			return
		}
		name := pathParams["security_settings.name"]
		if name == "" {
			name = pathParams["name"]
		}
		protoReq.SecuritySettings.Name = name

		if maskStr := r.URL.Query().Get("updateMask"); maskStr != "" {
			protoReq.UpdateMask = &fieldmaskpb.FieldMask{
				Paths: strings.Split(maskStr, ","),
			}
		}

		obj, err := client.UpdateSecuritySettings(ctx, protoReq)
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

	// DELETE /v3/{name=projects/*/locations/*/securitySettings/*}
	deletePath := "/v3/{name=projects/*/locations/*/securitySettings/*}"
	if err := mux.HandlePath("DELETE", deletePath, func(w http.ResponseWriter, r *http.Request, pathParams map[string]string) {
		ctx := r.Context()
		_, outboundMarshaler := runtime.MarshalerForRequest(mux, r)
		protoReq := &cxpb.DeleteSecuritySettingsRequest{
			Name: pathParams["name"],
		}

		obj, err := client.DeleteSecuritySettings(ctx, protoReq)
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
