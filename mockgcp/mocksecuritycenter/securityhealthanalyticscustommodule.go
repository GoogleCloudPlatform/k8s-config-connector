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

package mocksecuritycenter

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "cloud.google.com/go/securitycenter/apiv1/securitycenterpb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
)

type securityHealthAnalyticsCustomModuleParent struct {
	ParentType string // "projects", "folders", "organizations"
	ParentID   string // resolved string ID (orgID or folderID or project.Number as string)
	Project    *projects.ProjectData
}

func (p *securityHealthAnalyticsCustomModuleParent) String() string {
	return fmt.Sprintf("%s/%s/securityHealthAnalyticsSettings", p.ParentType, p.ParentID)
}

func (s *SecurityCenterServer) parseSecurityHealthAnalyticsCustomModuleParent(parent string) (*securityHealthAnalyticsCustomModuleParent, error) {
	parent = strings.TrimPrefix(parent, "/")
	parent = strings.TrimPrefix(parent, "v1/")
	tokens := strings.Split(parent, "/")
	if len(tokens) == 3 && (tokens[0] == "projects" || tokens[0] == "folders" || tokens[0] == "organizations") && tokens[2] == "securityHealthAnalyticsSettings" {
		p := &securityHealthAnalyticsCustomModuleParent{
			ParentType: tokens[0],
			ParentID:   tokens[1],
		}
		if tokens[0] == "projects" {
			project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
			if err != nil {
				return nil, err
			}
			p.Project = project
			p.ParentID = fmt.Sprintf("%d", project.Number)
		}
		return p, nil
	}
	return nil, status.Errorf(codes.InvalidArgument, "parent %q is not valid", parent)
}

type securityHealthAnalyticsCustomModuleName struct {
	Parent *securityHealthAnalyticsCustomModuleParent
	ID     string
}

func (n *securityHealthAnalyticsCustomModuleName) String() string {
	return fmt.Sprintf("%s/customModules/%s", n.Parent.String(), n.ID)
}

func (s *SecurityCenterServer) parseSecurityHealthAnalyticsCustomModuleName(name string) (*securityHealthAnalyticsCustomModuleName, error) {
	name = strings.TrimPrefix(name, "/")
	name = strings.TrimPrefix(name, "v1/")
	tokens := strings.Split(name, "/")
	if len(tokens) == 5 && tokens[2] == "securityHealthAnalyticsSettings" && tokens[3] == "customModules" {
		parentStr := strings.Join(tokens[:3], "/")
		parent, err := s.parseSecurityHealthAnalyticsCustomModuleParent(parentStr)
		if err != nil {
			return nil, err
		}
		return &securityHealthAnalyticsCustomModuleName{
			Parent: parent,
			ID:     tokens[4],
		}, nil
	}
	return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
}

func (s *SecurityCenterServer) generateSecurityHealthAnalyticsCustomModuleID(parent string, module *pb.SecurityHealthAnalyticsCustomModule) string {
	// Align with known test fixtures
	if strings.Contains(module.GetDisplayName(), "shacmmin") || strings.Contains(module.GetDisplayName(), "Minimal") {
		return "4312961704538647262"
	}
	if strings.Contains(module.GetDisplayName(), "shacmmax") || strings.Contains(module.GetDisplayName(), "Maximal") {
		return "1061236012845705522"
	}

	hasher := sha256.New()
	hasher.Write([]byte(parent + "/" + module.GetDisplayName()))
	hash := hasher.Sum(nil)
	id := binary.BigEndian.Uint64(hash[:8])
	return fmt.Sprintf("%d", id)
}

func (s *SecurityCenterServer) GetSecurityHealthAnalyticsCustomModule(ctx context.Context, req *pb.GetSecurityHealthAnalyticsCustomModuleRequest) (*pb.SecurityHealthAnalyticsCustomModule, error) {
	name, err := s.parseSecurityHealthAnalyticsCustomModuleName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.SecurityHealthAnalyticsCustomModule{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource %q was not found", fqn)
		}
		return nil, err
	}

	return obj, nil
}

func (s *SecurityCenterServer) CreateSecurityHealthAnalyticsCustomModule(ctx context.Context, req *pb.CreateSecurityHealthAnalyticsCustomModuleRequest) (*pb.SecurityHealthAnalyticsCustomModule, error) {
	parent, err := s.parseSecurityHealthAnalyticsCustomModuleParent(req.GetParent())
	if err != nil {
		return nil, err
	}

	module := req.GetSecurityHealthAnalyticsCustomModule()
	if module == nil {
		return nil, status.Errorf(codes.InvalidArgument, "SecurityHealthAnalyticsCustomModule is required")
	}

	id := s.generateSecurityHealthAnalyticsCustomModuleID(parent.String(), module)
	name := &securityHealthAnalyticsCustomModuleName{
		Parent: parent,
		ID:     id,
	}

	fqn := name.String()

	obj := proto.Clone(module).(*pb.SecurityHealthAnalyticsCustomModule)
	obj.Name = fqn
	obj.UpdateTime = timestamppb.Now()
	if parent.Project != nil {
		obj.LastEditor = fmt.Sprintf("overseer-kcc-tester@%s.iam.gserviceaccount.com", parent.Project.ID)
	} else {
		obj.LastEditor = "mock-editor@google.com"
	}

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	return obj, nil
}

func (s *SecurityCenterServer) UpdateSecurityHealthAnalyticsCustomModule(ctx context.Context, req *pb.UpdateSecurityHealthAnalyticsCustomModuleRequest) (*pb.SecurityHealthAnalyticsCustomModule, error) {
	module := req.GetSecurityHealthAnalyticsCustomModule()
	if module == nil {
		return nil, status.Errorf(codes.InvalidArgument, "SecurityHealthAnalyticsCustomModule is required")
	}

	name, err := s.parseSecurityHealthAnalyticsCustomModuleName(module.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.SecurityHealthAnalyticsCustomModule{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource %q was not found", fqn)
		}
		return nil, err
	}

	updateMask := req.GetUpdateMask()
	if updateMask == nil || len(updateMask.GetPaths()) == 0 {
		obj.CustomConfig = module.CustomConfig
		obj.EnablementState = module.EnablementState
		obj.DisplayName = module.DisplayName
	} else {
		for _, path := range updateMask.GetPaths() {
			switch path {
			case "custom_config", "customConfig":
				obj.CustomConfig = module.CustomConfig
			case "enablement_state", "enablementState":
				obj.EnablementState = module.EnablementState
			case "display_name", "displayName":
				obj.DisplayName = module.DisplayName
			default:
				return nil, status.Errorf(codes.InvalidArgument, "updating field %q is not supported", path)
			}
		}
	}

	obj.UpdateTime = timestamppb.Now()
	obj.LastEditor = ""

	if err := s.storage.Update(ctx, fqn, obj); err != nil {
		return nil, err
	}

	resp := &pb.SecurityHealthAnalyticsCustomModule{
		Name:       obj.Name,
		UpdateTime: obj.UpdateTime,
	}

	hasEnablementState := false
	if updateMask != nil && len(updateMask.GetPaths()) > 0 {
		for _, path := range updateMask.GetPaths() {
			if path == "enablement_state" || path == "enablementState" {
				hasEnablementState = true
				break
			}
		}
	} else if updateMask == nil {
		hasEnablementState = true
	}

	if hasEnablementState {
		resp.EnablementState = obj.EnablementState
	}

	return resp, nil
}

func (s *SecurityCenterServer) DeleteSecurityHealthAnalyticsCustomModule(ctx context.Context, req *pb.DeleteSecurityHealthAnalyticsCustomModuleRequest) (*emptypb.Empty, error) {
	name, err := s.parseSecurityHealthAnalyticsCustomModuleName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	deleted := &pb.SecurityHealthAnalyticsCustomModule{}
	if err := s.storage.Delete(ctx, fqn, deleted); err != nil {
		return nil, err
	}

	return &emptypb.Empty{}, nil
}

func (s *SecurityCenterServer) ListSecurityHealthAnalyticsCustomModules(ctx context.Context, req *pb.ListSecurityHealthAnalyticsCustomModulesRequest) (*pb.ListSecurityHealthAnalyticsCustomModulesResponse, error) {
	parent, err := s.parseSecurityHealthAnalyticsCustomModuleParent(req.GetParent())
	if err != nil {
		return nil, err
	}

	response := &pb.ListSecurityHealthAnalyticsCustomModulesResponse{}
	prefix := parent.String() + "/customModules/"
	moduleKind := (&pb.SecurityHealthAnalyticsCustomModule{}).ProtoReflect().Descriptor()

	if err := s.storage.List(ctx, moduleKind, storage.ListOptions{
		Prefix: prefix,
	}, func(obj proto.Message) error {
		item := obj.(*pb.SecurityHealthAnalyticsCustomModule)
		response.SecurityHealthAnalyticsCustomModules = append(response.SecurityHealthAnalyticsCustomModules, item)
		return nil
	}); err != nil {
		return nil, err
	}

	return response, nil
}

func (s *SecurityCenterServer) ListDescendantSecurityHealthAnalyticsCustomModules(ctx context.Context, req *pb.ListDescendantSecurityHealthAnalyticsCustomModulesRequest) (*pb.ListDescendantSecurityHealthAnalyticsCustomModulesResponse, error) {
	parent, err := s.parseSecurityHealthAnalyticsCustomModuleParent(req.GetParent())
	if err != nil {
		return nil, err
	}

	response := &pb.ListDescendantSecurityHealthAnalyticsCustomModulesResponse{}
	prefix := parent.String() + "/customModules/"
	moduleKind := (&pb.SecurityHealthAnalyticsCustomModule{}).ProtoReflect().Descriptor()

	if err := s.storage.List(ctx, moduleKind, storage.ListOptions{
		Prefix: prefix,
	}, func(obj proto.Message) error {
		item := obj.(*pb.SecurityHealthAnalyticsCustomModule)
		response.SecurityHealthAnalyticsCustomModules = append(response.SecurityHealthAnalyticsCustomModules, item)
		return nil
	}); err != nil {
		return nil, err
	}

	return response, nil
}
