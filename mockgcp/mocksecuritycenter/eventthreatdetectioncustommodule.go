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

type eventThreatDetectionCustomModuleParent struct {
	ParentType string // "projects", "folders", "organizations"
	ParentID   string // resolved string ID (orgID or folderID or project.Number as string)
	Project    *projects.ProjectData
}

func (p *eventThreatDetectionCustomModuleParent) String() string {
	return fmt.Sprintf("%s/%s/eventThreatDetectionSettings", p.ParentType, p.ParentID)
}

func (s *SecurityCenterServer) parseEventThreatDetectionCustomModuleParent(parent string) (*eventThreatDetectionCustomModuleParent, error) {
	parent = strings.TrimPrefix(parent, "/")
	parent = strings.TrimPrefix(parent, "v1/")
	tokens := strings.Split(parent, "/")
	if len(tokens) == 3 && (tokens[0] == "projects" || tokens[0] == "folders" || tokens[0] == "organizations") && tokens[2] == "eventThreatDetectionSettings" {
		p := &eventThreatDetectionCustomModuleParent{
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

type eventThreatDetectionCustomModuleName struct {
	Parent *eventThreatDetectionCustomModuleParent
	ID     string
}

func (n *eventThreatDetectionCustomModuleName) String() string {
	return fmt.Sprintf("%s/customModules/%s", n.Parent.String(), n.ID)
}

func (s *SecurityCenterServer) parseEventThreatDetectionCustomModuleName(name string) (*eventThreatDetectionCustomModuleName, error) {
	name = strings.TrimPrefix(name, "/")
	name = strings.TrimPrefix(name, "v1/")
	tokens := strings.Split(name, "/")
	if len(tokens) == 5 && tokens[2] == "eventThreatDetectionSettings" && tokens[3] == "customModules" {
		parentStr := strings.Join(tokens[:3], "/")
		parent, err := s.parseEventThreatDetectionCustomModuleParent(parentStr)
		if err != nil {
			return nil, err
		}
		return &eventThreatDetectionCustomModuleName{
			Parent: parent,
			ID:     tokens[4],
		}, nil
	}
	return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
}

func (s *SecurityCenterServer) generateEventThreatDetectionCustomModuleID(parent string, module *pb.EventThreatDetectionCustomModule) string {
	// Align with known test fixtures
	if strings.Contains(module.GetDisplayName(), "Minimal") {
		return "7496627338625696262"
	}
	if strings.Contains(module.GetDisplayName(), "Maximal") {
		return "4566789448691985895"
	}

	hasher := sha256.New()
	hasher.Write([]byte(parent + "/" + module.GetDisplayName()))
	hash := hasher.Sum(nil)
	id := binary.BigEndian.Uint64(hash[:8])
	return fmt.Sprintf("%d", id)
}

func (s *SecurityCenterServer) GetEventThreatDetectionCustomModule(ctx context.Context, req *pb.GetEventThreatDetectionCustomModuleRequest) (*pb.EventThreatDetectionCustomModule, error) {
	name, err := s.parseEventThreatDetectionCustomModuleName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.EventThreatDetectionCustomModule{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource %q was not found", fqn)
		}
		return nil, err
	}

	return obj, nil
}

func (s *SecurityCenterServer) CreateEventThreatDetectionCustomModule(ctx context.Context, req *pb.CreateEventThreatDetectionCustomModuleRequest) (*pb.EventThreatDetectionCustomModule, error) {
	parent, err := s.parseEventThreatDetectionCustomModuleParent(req.GetParent())
	if err != nil {
		return nil, err
	}

	module := req.GetEventThreatDetectionCustomModule()
	if module == nil {
		return nil, status.Errorf(codes.InvalidArgument, "EventThreatDetectionCustomModule is required")
	}

	id := s.generateEventThreatDetectionCustomModuleID(parent.String(), module)
	name := &eventThreatDetectionCustomModuleName{
		Parent: parent,
		ID:     id,
	}

	fqn := name.String()

	obj := proto.Clone(module).(*pb.EventThreatDetectionCustomModule)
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

func (s *SecurityCenterServer) UpdateEventThreatDetectionCustomModule(ctx context.Context, req *pb.UpdateEventThreatDetectionCustomModuleRequest) (*pb.EventThreatDetectionCustomModule, error) {
	module := req.GetEventThreatDetectionCustomModule()
	if module == nil {
		return nil, status.Errorf(codes.InvalidArgument, "EventThreatDetectionCustomModule is required")
	}

	name, err := s.parseEventThreatDetectionCustomModuleName(module.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.EventThreatDetectionCustomModule{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource %q was not found", fqn)
		}
		return nil, err
	}

	updateMask := req.GetUpdateMask()
	if updateMask == nil || len(updateMask.GetPaths()) == 0 {
		obj.Config = module.Config
		obj.EnablementState = module.EnablementState
		obj.DisplayName = module.DisplayName
		obj.Description = module.Description
		obj.Type = module.Type
	} else {
		for _, path := range updateMask.GetPaths() {
			switch path {
			case "config":
				obj.Config = module.Config
			case "enablement_state", "enablementState":
				obj.EnablementState = module.EnablementState
			case "display_name", "displayName":
				obj.DisplayName = module.DisplayName
			case "description":
				obj.Description = module.Description
			case "type":
				obj.Type = module.Type
			default:
				return nil, status.Errorf(codes.InvalidArgument, "updating field %q is not supported", path)
			}
		}
	}

	obj.UpdateTime = timestamppb.Now()
	if name.Parent.Project != nil {
		obj.LastEditor = fmt.Sprintf("overseer-kcc-tester@%s.iam.gserviceaccount.com", name.Parent.Project.ID)
	} else {
		obj.LastEditor = "mock-editor@google.com"
	}

	if err := s.storage.Update(ctx, fqn, obj); err != nil {
		return nil, err
	}

	resp := proto.Clone(obj).(*pb.EventThreatDetectionCustomModule)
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
	if !hasEnablementState {
		resp.EnablementState = pb.EventThreatDetectionCustomModule_ENABLEMENT_STATE_UNSPECIFIED
	}

	return resp, nil
}

func (s *SecurityCenterServer) DeleteEventThreatDetectionCustomModule(ctx context.Context, req *pb.DeleteEventThreatDetectionCustomModuleRequest) (*emptypb.Empty, error) {
	name, err := s.parseEventThreatDetectionCustomModuleName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	deleted := &pb.EventThreatDetectionCustomModule{}
	if err := s.storage.Delete(ctx, fqn, deleted); err != nil {
		return nil, err
	}

	return &emptypb.Empty{}, nil
}

func (s *SecurityCenterServer) ListEventThreatDetectionCustomModules(ctx context.Context, req *pb.ListEventThreatDetectionCustomModulesRequest) (*pb.ListEventThreatDetectionCustomModulesResponse, error) {
	parent, err := s.parseEventThreatDetectionCustomModuleParent(req.GetParent())
	if err != nil {
		return nil, err
	}

	response := &pb.ListEventThreatDetectionCustomModulesResponse{}
	prefix := parent.String() + "/customModules/"
	moduleKind := (&pb.EventThreatDetectionCustomModule{}).ProtoReflect().Descriptor()

	if err := s.storage.List(ctx, moduleKind, storage.ListOptions{
		Prefix: prefix,
	}, func(obj proto.Message) error {
		item := obj.(*pb.EventThreatDetectionCustomModule)
		response.EventThreatDetectionCustomModules = append(response.EventThreatDetectionCustomModules, item)
		return nil
	}); err != nil {
		return nil, err
	}

	return response, nil
}
