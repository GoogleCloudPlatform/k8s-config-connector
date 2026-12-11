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

// +tool:mockgcp-support
// proto.service: google.cloud.retail.v2.ControlService
// proto.message: google.cloud.retail.v2.Control

package mockretail

import (
	"context"
	"fmt"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"

	pb "cloud.google.com/go/retail/apiv2/retailpb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/fields"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
)

type controlServer struct {
	*MockService
	pb.UnimplementedControlServiceServer
}

type controlName struct {
	Project  *projects.ProjectData
	Location string
	Catalog  string
	Control  string
}

func (n *controlName) String() string {
	return fmt.Sprintf("projects/%d/locations/%s/catalogs/%s/controls/%s", n.Project.Number, n.Location, n.Catalog, n.Control)
}

func (n *controlName) CatalogString() string {
	return fmt.Sprintf("projects/%d/locations/%s/catalogs/%s", n.Project.Number, n.Location, n.Catalog)
}

func (s *MockService) parseControlName(name string) (*controlName, error) {
	tokens := strings.Split(name, "/")
	if len(tokens) == 8 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "catalogs" && tokens[6] == "controls" {
		project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
		if err != nil {
			return nil, err
		}
		return &controlName{
			Project:  project,
			Location: tokens[3],
			Catalog:  tokens[5],
			Control:  tokens[7],
		}, nil
	}
	return nil, status.Errorf(codes.InvalidArgument, "relative resource name %q is not valid", name)
}

func (s *controlServer) populateDefaultsForControl(obj *pb.Control) {
	if len(obj.GetSolutionTypes()) == 0 {
		obj.SolutionTypes = []pb.SolutionType{pb.SolutionType_SOLUTION_TYPE_SEARCH}
	}
	if len(obj.GetSearchSolutionUseCase()) == 0 {
		obj.SearchSolutionUseCase = []pb.SearchSolutionUseCase{pb.SearchSolutionUseCase_SEARCH_SOLUTION_USE_CASE_SEARCH}
	}
}

func (s *controlServer) CreateControl(ctx context.Context, req *pb.CreateControlRequest) (*pb.Control, error) {
	catalog, err := s.parseCatalogName(req.GetParent())
	if err != nil {
		return nil, err
	}

	catalogFqn := catalog.String()
	catalogObj := &pb.Catalog{}
	if err := s.storage.Get(ctx, catalogFqn, catalogObj); err != nil {
		if status.Code(err) == codes.NotFound && catalog.Catalog != "default_catalog" {
			return nil, status.Errorf(codes.NotFound, "catalog %q not found", catalogFqn)
		}
	}

	controlID := req.GetControlId()
	if controlID == "" {
		return nil, status.Errorf(codes.InvalidArgument, "control_id is required")
	}

	reqName := fmt.Sprintf("%s/controls/%s", catalog.String(), controlID)
	name, err := s.parseControlName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	existing := &pb.Control{}
	if err := s.storage.Get(ctx, fqn, existing); err == nil {
		return nil, status.Errorf(codes.AlreadyExists, "control %q already exists", fqn)
	}

	reqControl := req.GetControl()
	if reqControl == nil {
		return nil, status.Errorf(codes.InvalidArgument, "control is required")
	}

	obj := proto.Clone(reqControl).(*pb.Control)
	obj.Name = fqn

	s.populateDefaultsForControl(obj)

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	return obj, nil
}

func (s *controlServer) GetControl(ctx context.Context, req *pb.GetControlRequest) (*pb.Control, error) {
	name, err := s.parseControlName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.Control{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			catalogFqn := name.CatalogString()
			return nil, status.Errorf(codes.NotFound, "control '%s' not found for catalog %s and project %d.", fqn, catalogFqn, name.Project.Number)
		}
		return nil, err
	}

	s.populateDefaultsForControl(obj)
	return obj, nil
}

func (s *controlServer) UpdateControl(ctx context.Context, req *pb.UpdateControlRequest) (*pb.Control, error) {
	reqControl := req.GetControl()
	if reqControl == nil {
		return nil, status.Errorf(codes.InvalidArgument, "control is required")
	}

	name, err := s.parseControlName(reqControl.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.Control{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			catalogFqn := name.CatalogString()
			return nil, status.Errorf(codes.NotFound, "control '%s' not found for catalog %s and project %d.", fqn, catalogFqn, name.Project.Number)
		}
		return nil, err
	}

	paths := req.GetUpdateMask().GetPaths()
	if len(paths) > 0 {
		if err := fields.UpdateByFieldMask(obj, reqControl, paths); err != nil {
			return nil, status.Errorf(codes.Internal, "error applying update mask: %v", err)
		}
	} else {
		proto.Merge(obj, reqControl)
	}

	obj.Name = fqn
	s.populateDefaultsForControl(obj)

	if err := s.storage.Update(ctx, fqn, obj); err != nil {
		return nil, err
	}

	return obj, nil
}

func (s *controlServer) DeleteControl(ctx context.Context, req *pb.DeleteControlRequest) (*emptypb.Empty, error) {
	name, err := s.parseControlName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.Control{}
	if err := s.storage.Delete(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			catalogFqn := name.CatalogString()
			return nil, status.Errorf(codes.NotFound, "control '%s' not found for catalog %s and project %d.", fqn, catalogFqn, name.Project.Number)
		}
		return nil, err
	}

	return &emptypb.Empty{}, nil
}

func (s *controlServer) ListControls(ctx context.Context, req *pb.ListControlsRequest) (*pb.ListControlsResponse, error) {
	catalog, err := s.parseCatalogName(req.GetParent())
	if err != nil {
		return nil, err
	}

	parentFqn := catalog.String()
	prefix := parentFqn + "/controls/"

	var controls []*pb.Control
	findListOptions := storage.ListOptions{
		Prefix: prefix,
	}
	if err := s.storage.List(ctx, (&pb.Control{}).ProtoReflect().Descriptor(), findListOptions, func(obj proto.Message) error {
		control := obj.(*pb.Control)
		s.populateDefaultsForControl(control)
		controls = append(controls, control)
		return nil
	}); err != nil {
		return nil, err
	}

	return &pb.ListControlsResponse{
		Controls: controls,
	}, nil
}
