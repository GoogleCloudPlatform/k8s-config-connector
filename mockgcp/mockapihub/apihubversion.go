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

package mockapihub

import (
	"context"
	"strings"

	pb "cloud.google.com/go/apihub/apiv1/apihubpb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func (s *ApiHubServer) enrichVersion(obj *pb.Version) {
	if obj == nil || obj.Name == "" {
		return
	}
	name, err := s.parseVersionName(obj.Name)
	if err != nil {
		return
	}
	projectID := name.Project.ID
	location := name.Location

	if obj.Lifecycle != nil {
		obj.Lifecycle.Attribute = "projects/" + projectID + "/locations/" + location + "/attributes/system-lifecycle"
		if ev := obj.Lifecycle.GetEnumValues(); ev != nil {
			for _, val := range ev.Values {
				if val.Id == "design" {
					val.DisplayName = "Design"
					val.Description = "Design"
				} else if val.Id == "develop" {
					val.DisplayName = "Develop"
					val.Description = "Develop"
				}
			}
		}
	}

	if obj.Compliance != nil {
		obj.Compliance.Attribute = "projects/" + projectID + "/locations/" + location + "/attributes/system-compliance"
	}

	if obj.Accreditation != nil {
		obj.Accreditation.Attribute = "projects/" + projectID + "/locations/" + location + "/attributes/system-accreditation"
	}

	for k, v := range obj.Attributes {
		if v != nil {
			v.Attribute = k
		}
	}
}

func (s *ApiHubServer) GetVersion(ctx context.Context, req *pb.GetVersionRequest) (*pb.Version, error) {
	name, err := s.parseVersionName(req.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.Version{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	s.enrichVersion(obj)
	return obj, nil
}

func (s *ApiHubServer) CreateVersion(ctx context.Context, req *pb.CreateVersionRequest) (*pb.Version, error) {
	reqName := req.Parent + "/versions/" + req.VersionId
	name, err := s.parseVersionName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := proto.Clone(req.Version).(*pb.Version)
	obj.Name = fqn

	now := timestamppb.Now()
	obj.CreateTime = now
	obj.UpdateTime = now

	s.enrichVersion(obj)

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	return obj, nil
}

func (s *ApiHubServer) UpdateVersion(ctx context.Context, req *pb.UpdateVersionRequest) (*pb.Version, error) {
	versionName := req.GetVersion().GetName()

	name, err := s.parseVersionName(versionName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.Version{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	updateMask := req.GetUpdateMask()
	paths := updateMask.GetPaths()
	if len(paths) == 0 {
		paths = []string{
			"display_name", "description", "documentation",
			"deployments", "lifecycle", "compliance", "accreditation", "attributes", "selected_deployment",
		}
	}

	for _, path := range paths {
		switch path {
		case "display_name", "displayName":
			obj.DisplayName = req.GetVersion().GetDisplayName()
		case "description":
			obj.Description = req.GetVersion().GetDescription()
		case "documentation":
			obj.Documentation = req.GetVersion().GetDocumentation()
		case "deployments":
			obj.Deployments = req.GetVersion().GetDeployments()
		case "selected_deployment", "selectedDeployment":
			obj.SelectedDeployment = req.GetVersion().GetSelectedDeployment()
		case "lifecycle":
			obj.Lifecycle = req.GetVersion().GetLifecycle()
		case "compliance":
			obj.Compliance = req.GetVersion().GetCompliance()
		case "accreditation":
			obj.Accreditation = req.GetVersion().GetAccreditation()
		case "attributes":
			obj.Attributes = req.GetVersion().GetAttributes()
		}
	}

	obj.UpdateTime = timestamppb.Now()

	s.enrichVersion(obj)

	if err := s.storage.Update(ctx, fqn, obj); err != nil {
		return nil, err
	}

	return obj, nil
}

func (s *ApiHubServer) DeleteVersion(ctx context.Context, req *pb.DeleteVersionRequest) (*emptypb.Empty, error) {
	name, err := s.parseVersionName(req.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.Version{}
	if err := s.storage.Delete(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	return &emptypb.Empty{}, nil
}

func (s *ApiHubServer) ListVersions(ctx context.Context, req *pb.ListVersionsRequest) (*pb.ListVersionsResponse, error) {
	name, err := s.parseVersionName(req.Parent + "/versions/dummy")
	if err != nil {
		return nil, err
	}

	response := &pb.ListVersionsResponse{}

	findPrefix := "projects/" + name.Project.ID + "/locations/" + name.Location + "/apis/" + name.ApiName + "/versions/"

	versionKind := (&pb.Version{}).ProtoReflect().Descriptor()
	if err := s.storage.List(ctx, versionKind, storage.ListOptions{}, func(obj proto.Message) error {
		version := obj.(*pb.Version)
		if strings.HasPrefix(version.GetName(), findPrefix) {
			s.enrichVersion(version)
			response.Versions = append(response.Versions, version)
		}
		return nil
	}); err != nil {
		return nil, err
	}

	return response, nil
}
