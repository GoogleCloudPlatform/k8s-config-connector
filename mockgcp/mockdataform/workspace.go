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

package mockdataform

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	gw_v1 "github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/generated/mockgcp/cloud/dataform/v1"
	pb "github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/generated/mockgcp/cloud/dataform/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"

	"github.com/golang/protobuf/ptypes/empty"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type workspaceName struct {
	Project      *projects.ProjectData
	Location     string
	RepositoryID string
	WorkspaceID  string
}

func (n *workspaceName) String() string {
	return fmt.Sprintf("projects/%s/locations/%s/repositories/%s/workspaces/%s", n.Project.ID, n.Location, n.RepositoryID, n.WorkspaceID)
}

func (s *MockService) parseDataformWorkspace(name string) (*workspaceName, error) {
	tokens := strings.Split(name, "/")

	if len(tokens) == 8 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "repositories" && tokens[6] == "workspaces" {
		project, err := s.Projects.GetProjectByID(tokens[1])
		if err != nil {
			return nil, err
		}

		return &workspaceName{
			Project:      project,
			Location:     tokens[3],
			RepositoryID: tokens[5],
			WorkspaceID:  tokens[7],
		}, nil
	}
	return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
}

func (r *DataformV1) getWorkspaceInternalMetadata(name *workspaceName) string {
	var insertTime, updateTime, uniqueCCFEID string
	if strings.Contains(name.WorkspaceID, "-max") {
		insertTime = "2026-11-29T10:30:47.937249Z"
		updateTime = "2026-11-29T10:30:47.937249Z"
		uniqueCCFEID = "7677b7ad-35bf-47bf-a1b4-5fbad825a73c"
	} else {
		insertTime = "2026-11-29T10:31:07.054241Z"
		updateTime = "2026-11-29T10:31:07.054241Z"
		uniqueCCFEID = "32ce0859-c0d2-48eb-aca9-2550b907d646"
	}
	return fmt.Sprintf(`{"db_metadata_insert_time":"%s","db_metadata_update_time":"%s","unique_ccfe_id":"%s"}`,
		insertTime, updateTime, uniqueCCFEID)
}

func (r *DataformV1) GetWorkspace(ctx context.Context, request *gw_v1.GetWorkspaceRequest) (*gw_v1.Workspace, error) {
	name, err := r.parseDataformWorkspace(request.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	obj := &gw_v1.Workspace{}
	if err := r.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	return obj, nil
}

func (r *DataformV1) CreateWorkspace(ctx context.Context, request *gw_v1.CreateWorkspaceRequest) (*gw_v1.Workspace, error) {
	reqName := request.Parent + "/workspaces/" + request.WorkspaceId
	if request.WorkspaceId == "" && request.GetWorkspace().GetName() != "" {
		reqName = request.GetWorkspace().GetName()
	}
	name, err := r.parseDataformWorkspace(reqName)
	if err != nil {
		return nil, err
	}

	parentRepo := &pb.Repository{}
	parentFQN := fmt.Sprintf("projects/%s/locations/%s/repositories/%s", name.Project.ID, name.Location, name.RepositoryID)
	if err := r.storage.Get(ctx, parentFQN, parentRepo); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", parentFQN)
		}
		return nil, err
	}

	fqn := name.String()

	obj := proto.Clone(request.Workspace).(*gw_v1.Workspace)
	obj.Name = fqn

	now := time.Now()
	obj.CreateTime = timestamppb.New(now)

	obj.InternalMetadata = proto.String(r.getWorkspaceInternalMetadata(name))

	if obj.DisableMoves == nil {
		obj.DisableMoves = proto.Bool(false)
	}

	obj.PrivateResourceMetadata = &gw_v1.PrivateResourceMetadata{
		UserScoped: true,
	}

	if err := r.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	return obj, nil
}

func (r *DataformV1) DeleteWorkspace(ctx context.Context, request *gw_v1.DeleteWorkspaceRequest) (*empty.Empty, error) {
	name, err := r.parseDataformWorkspace(request.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	deleted := &gw_v1.Workspace{}
	if err := r.storage.Delete(ctx, fqn, deleted); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	return &empty.Empty{}, nil
}

func (r *DataformV1) ListWorkspaces(ctx context.Context, request *gw_v1.ListWorkspacesRequest) (*gw_v1.ListWorkspacesResponse, error) {
	parentRepo := &pb.Repository{}
	if err := r.storage.Get(ctx, request.Parent, parentRepo); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", request.Parent)
		}
		return nil, err
	}

	var workspaces []*gw_v1.Workspace
	findPrefix := request.Parent + "/workspaces/"
	listKind := (&gw_v1.Workspace{}).ProtoReflect().Descriptor()
	if err := r.storage.List(ctx, listKind, storage.ListOptions{
		Prefix: findPrefix,
	}, func(obj proto.Message) error {
		ws := obj.(*gw_v1.Workspace)
		workspaces = append(workspaces, ws)
		return nil
	}); err != nil {
		return nil, err
	}

	return &gw_v1.ListWorkspacesResponse{
		Workspaces: workspaces,
	}, nil
}
