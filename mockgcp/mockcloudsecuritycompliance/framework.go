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

package mockcloudsecuritycompliance

import (
	"context"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"

	pb "cloud.google.com/go/cloudsecuritycompliance/apiv1/cloudsecuritycompliancepb"
)

func (s *configServer) GetFramework(ctx context.Context, req *pb.GetFrameworkRequest) (*pb.Framework, error) {
	name := req.GetName()
	if name == "" {
		return nil, status.Errorf(codes.InvalidArgument, "name is required")
	}

	obj := &pb.Framework{}
	if err := s.storage.Get(ctx, name, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Requested entity was not found.")
		}
		return nil, err
	}

	return obj, nil
}

func (s *configServer) CreateFramework(ctx context.Context, req *pb.CreateFrameworkRequest) (*pb.Framework, error) {
	parent := req.GetParent()
	if parent == "" {
		return nil, status.Errorf(codes.InvalidArgument, "parent is required")
	}
	frameworkID := req.GetFrameworkId()
	if frameworkID == "" {
		return nil, status.Errorf(codes.InvalidArgument, "framework_id is required")
	}

	fqn := parent + "/frameworks/" + frameworkID

	obj := proto.Clone(req.GetFramework()).(*pb.Framework)
	obj.Name = fqn
	obj.MajorRevisionId = 1
	obj.Type = pb.Framework_CUSTOM
	obj.SupportedCloudProviders = []pb.CloudProvider{pb.CloudProvider_GCP}
	obj.SupportedTargetResourceTypes = []pb.TargetResourceType{
		pb.TargetResourceType_TARGET_RESOURCE_CRM_TYPE_ORG,
		pb.TargetResourceType_TARGET_RESOURCE_CRM_TYPE_PROJECT,
		pb.TargetResourceType_TARGET_RESOURCE_CRM_TYPE_FOLDER,
	}
	hasCustomFramework := false
	for _, c := range obj.Category {
		if c == pb.FrameworkCategory_CUSTOM_FRAMEWORK {
			hasCustomFramework = true
			break
		}
	}
	if !hasCustomFramework {
		obj.Category = append(obj.Category, pb.FrameworkCategory_CUSTOM_FRAMEWORK)
	}

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}
	return obj, nil
}

func (s *configServer) UpdateFramework(ctx context.Context, req *pb.UpdateFrameworkRequest) (*pb.Framework, error) {
	reqObj := req.GetFramework()
	if reqObj == nil {
		return nil, status.Errorf(codes.InvalidArgument, "framework is required")
	}
	fqn := reqObj.GetName()
	if fqn == "" {
		return nil, status.Errorf(codes.InvalidArgument, "name is required")
	}

	existing := &pb.Framework{}
	if err := s.storage.Get(ctx, fqn, existing); err != nil {
		return nil, err
	}

	obj := proto.Clone(existing).(*pb.Framework)
	paths := req.GetUpdateMask().GetPaths()
	if len(paths) == 0 {
		obj = proto.Clone(reqObj).(*pb.Framework)
		obj.Name = fqn
	} else {
		for _, path := range paths {
			switch path {
			case "displayName", "display_name":
				obj.DisplayName = reqObj.GetDisplayName()
			case "description":
				obj.Description = reqObj.GetDescription()
			case "category":
				obj.Category = reqObj.GetCategory()
			case "cloudControlDetails", "cloud_control_details":
				obj.CloudControlDetails = reqObj.GetCloudControlDetails()
			}
		}
	}

	obj.MajorRevisionId = existing.GetMajorRevisionId() + 1
	obj.Type = existing.GetType()
	obj.SupportedCloudProviders = existing.GetSupportedCloudProviders()
	obj.SupportedTargetResourceTypes = existing.GetSupportedTargetResourceTypes()

	storedObj := proto.Clone(obj).(*pb.Framework)
	hasCustomFramework := false
	for _, c := range storedObj.Category {
		if c == pb.FrameworkCategory_CUSTOM_FRAMEWORK {
			hasCustomFramework = true
			break
		}
	}
	if !hasCustomFramework {
		storedObj.Category = append(storedObj.Category, pb.FrameworkCategory_CUSTOM_FRAMEWORK)
	}

	if err := s.storage.Update(ctx, fqn, storedObj); err != nil {
		return nil, err
	}

	return obj, nil
}

func (s *configServer) DeleteFramework(ctx context.Context, req *pb.DeleteFrameworkRequest) (*emptypb.Empty, error) {
	name := req.GetName()
	if name == "" {
		return nil, status.Errorf(codes.InvalidArgument, "name is required")
	}

	obj := &pb.Framework{}
	if err := s.storage.Delete(ctx, name, obj); err != nil {
		return nil, err
	}

	return &emptypb.Empty{}, nil
}
