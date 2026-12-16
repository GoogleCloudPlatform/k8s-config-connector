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
// proto.service: google.cloud.apihub.v1.RuntimeProjectAttachmentService
// proto.message: google.cloud.apihub.v1.RuntimeProjectAttachment

package mockapihub

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	pb "cloud.google.com/go/apihub/apiv1/apihubpb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func (s *ApiHubServer) GetRuntimeProjectAttachment(ctx context.Context, req *pb.GetRuntimeProjectAttachmentRequest) (*pb.RuntimeProjectAttachment, error) {
	name, err := s.parseRuntimeProjectAttachmentName(req.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.RuntimeProjectAttachment{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", req.Name)
		}
		return nil, err
	}

	// Real GCP echoes the name format from req.Name
	obj.Name = req.Name

	return obj, nil
}

func (s *ApiHubServer) CreateRuntimeProjectAttachment(ctx context.Context, req *pb.CreateRuntimeProjectAttachmentRequest) (*pb.RuntimeProjectAttachment, error) {
	reqName := req.Parent + "/runtimeProjectAttachments/" + req.RuntimeProjectAttachmentId
	name, err := s.parseRuntimeProjectAttachmentName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := proto.Clone(req.RuntimeProjectAttachment).(*pb.RuntimeProjectAttachment)
	obj.Name = name.StringWithProjectNumber()

	now := timestamppb.Now()
	obj.CreateTime = now

	// Normalize runtime_project to projects/<projectNumber> as real GCP returns project number in output
	if obj.RuntimeProject != "" {
		runtimeProjectToken := strings.TrimPrefix(obj.RuntimeProject, "projects/")
		projectData, err := s.Projects.GetProjectByIDOrNumber(runtimeProjectToken)
		if err == nil && projectData != nil {
			obj.RuntimeProject = fmt.Sprintf("projects/%d", projectData.Number)
		} else if n, err := strconv.ParseInt(runtimeProjectToken, 10, 64); err == nil {
			obj.RuntimeProject = fmt.Sprintf("projects/%d", n)
		}
	}

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	return obj, nil
}

func (s *ApiHubServer) DeleteRuntimeProjectAttachment(ctx context.Context, req *pb.DeleteRuntimeProjectAttachmentRequest) (*emptypb.Empty, error) {
	name, err := s.parseRuntimeProjectAttachmentName(req.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	oldObj := &pb.RuntimeProjectAttachment{}
	if err := s.storage.Delete(ctx, fqn, oldObj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", req.Name)
		}
		return nil, err
	}

	return &emptypb.Empty{}, nil
}

func (s *ApiHubServer) ListRuntimeProjectAttachments(ctx context.Context, req *pb.ListRuntimeProjectAttachmentsRequest) (*pb.ListRuntimeProjectAttachmentsResponse, error) {
	name, err := s.parseRuntimeProjectAttachmentName(req.Parent + "/runtimeProjectAttachments/dummy")
	if err != nil {
		return nil, err
	}

	response := &pb.ListRuntimeProjectAttachmentsResponse{}

	findPrefix := "projects/" + name.Project.ID + "/locations/" + name.Location + "/runtimeProjectAttachments/"
	findPrefixWithNumber := fmt.Sprintf("projects/%d/locations/%s/runtimeProjectAttachments/", name.Project.Number, name.Location)

	kind := (&pb.RuntimeProjectAttachment{}).ProtoReflect().Descriptor()
	if err := s.storage.List(ctx, kind, storage.ListOptions{}, func(obj proto.Message) error {
		attachment := obj.(*pb.RuntimeProjectAttachment)
		if strings.HasPrefix(attachment.GetName(), findPrefix) || strings.HasPrefix(attachment.GetName(), findPrefixWithNumber) {
			response.RuntimeProjectAttachments = append(response.RuntimeProjectAttachments, attachment)
		}
		return nil
	}); err != nil {
		return nil, err
	}

	return response, nil
}

func (s *ApiHubServer) LookupRuntimeProjectAttachment(ctx context.Context, req *pb.LookupRuntimeProjectAttachmentRequest) (*pb.LookupRuntimeProjectAttachmentResponse, error) {
	tokens := strings.Split(req.Name, "/")
	if len(tokens) != 4 || tokens[0] != "projects" || tokens[2] != "locations" {
		return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", req.Name)
	}
	targetProject, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
	if err != nil {
		return nil, err
	}

	response := &pb.LookupRuntimeProjectAttachmentResponse{}
	targetProjectNumberStr := fmt.Sprintf("projects/%d", targetProject.Number)
	targetProjectIDStr := "projects/" + targetProject.ID

	kind := (&pb.RuntimeProjectAttachment{}).ProtoReflect().Descriptor()
	if err := s.storage.List(ctx, kind, storage.ListOptions{}, func(obj proto.Message) error {
		attachment := obj.(*pb.RuntimeProjectAttachment)
		if attachment.RuntimeProject == targetProjectNumberStr || attachment.RuntimeProject == targetProjectIDStr {
			response.RuntimeProjectAttachment = attachment
		}
		return nil
	}); err != nil {
		return nil, err
	}

	return response, nil
}
