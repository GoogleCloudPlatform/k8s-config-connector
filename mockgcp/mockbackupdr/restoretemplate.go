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
// proto.service: google.cloud.backupdr.v1.BackupDR
// proto.message: google.cloud.backupdr.v1.RestoreTemplate

package mockbackupdr

import (
	"context"
	"fmt"
	"strings"
	"time"

	longrunningpb "google.golang.org/genproto/googleapis/longrunning"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "cloud.google.com/go/backupdr/apiv1/backupdrpb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/fields"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
)

func (s *BackupDRV1) GetRestoreTemplate(ctx context.Context, req *pb.GetRestoreTemplateRequest) (*pb.RestoreTemplate, error) {
	name, err := s.parseRestoreTemplateName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.RestoreTemplate{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	return obj, nil
}

func (s *BackupDRV1) CreateRestoreTemplate(ctx context.Context, req *pb.CreateRestoreTemplateRequest) (*longrunningpb.Operation, error) {
	reqName := fmt.Sprintf("%s/restoreTemplates/%s", req.GetParent(), req.GetRestoreTemplateId())
	name, err := s.parseRestoreTemplateName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := proto.Clone(req.GetRestoreTemplate()).(*pb.RestoreTemplate)
	obj.Name = fqn
	now := time.Now()
	obj.CreateTime = timestamppb.New(now)
	obj.UpdateTime = timestamppb.New(now)
	obj.State = pb.RestoreTemplate_CREATING
	obj.Etag = fields.ComputeWeakEtag(obj)

	s.normalizeRestoreTemplate(obj)

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	lroPrefix := fmt.Sprintf("projects/%s/locations/%s", name.Project.ID, name.Location)
	lroMetadata := &pb.OperationMetadata{
		ApiVersion: "v1",
		CreateTime: timestamppb.New(now),
		Target:     name.String(),
		Verb:       "create",
	}
	return s.operations.StartLRO(ctx, lroPrefix, lroMetadata, func() (proto.Message, error) {
		obj.State = pb.RestoreTemplate_ACTIVE
		lroMetadata.EndTime = timestamppb.New(time.Now())
		if err := s.storage.Update(ctx, fqn, obj); err != nil {
			return nil, err
		}
		return obj, nil
	})
}

func (s *BackupDRV1) UpdateRestoreTemplate(ctx context.Context, req *pb.UpdateRestoreTemplateRequest) (*longrunningpb.Operation, error) {
	reqTemplate := req.GetRestoreTemplate()
	if reqTemplate == nil {
		return nil, status.Errorf(codes.InvalidArgument, "restore_template must be provided")
	}

	name, err := s.parseRestoreTemplateName(reqTemplate.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	obj := &pb.RestoreTemplate{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	paths := req.GetUpdateMask().GetPaths()
	if len(paths) == 0 {
		return nil, status.Errorf(codes.InvalidArgument, "update_mask must be provided")
	}

	for _, path := range paths {
		switch path {
		case "description":
			obj.Description = reqTemplate.GetDescription()
		case "labels":
			obj.Labels = reqTemplate.GetLabels()
		case "restoreProperties", "restore_properties":
			obj.RestoreProperties = reqTemplate.GetRestoreProperties()
		case "preRestoreConfig", "pre_restore_config":
			obj.PreRestoreConfig = reqTemplate.GetPreRestoreConfig()
		case "postRestoreConfig", "post_restore_config":
			obj.PostRestoreConfig = reqTemplate.GetPostRestoreConfig()
		case "verificationConfig", "verification_config":
			obj.VerificationConfig = reqTemplate.GetVerificationConfig()
		case "backupSelectionConfig", "backup_selection_config":
			obj.BackupSelectionConfig = reqTemplate.GetBackupSelectionConfig()
			s.normalizeRestoreTemplate(obj)
		default:
			return nil, status.Errorf(codes.InvalidArgument, "update_mask path %q not valid", path)
		}
	}

	now := time.Now()
	obj.UpdateTime = timestamppb.New(now)
	obj.Etag = fields.ComputeWeakEtag(obj)

	lroPrefix := fmt.Sprintf("projects/%s/locations/%s", name.Project.ID, name.Location)
	lroMetadata := &pb.OperationMetadata{
		ApiVersion: "v1",
		CreateTime: timestamppb.New(now),
		Target:     name.String(),
		Verb:       "update",
	}
	return s.operations.StartLRO(ctx, lroPrefix, lroMetadata, func() (proto.Message, error) {
		lroMetadata.EndTime = timestamppb.New(time.Now())
		if err := s.storage.Update(ctx, fqn, obj); err != nil {
			return nil, err
		}
		return obj, nil
	})
}

func (s *BackupDRV1) DeleteRestoreTemplate(ctx context.Context, req *pb.DeleteRestoreTemplateRequest) (*longrunningpb.Operation, error) {
	name, err := s.parseRestoreTemplateName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	deleted := &pb.RestoreTemplate{}
	if err := s.storage.Delete(ctx, fqn, deleted); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	now := time.Now()
	lroPrefix := fmt.Sprintf("projects/%s/locations/%s", name.Project.ID, name.Location)
	lroMetadata := &pb.OperationMetadata{
		ApiVersion: "v1",
		CreateTime: timestamppb.New(now),
		Target:     name.String(),
		Verb:       "delete",
	}

	return s.operations.StartLRO(ctx, lroPrefix, lroMetadata, func() (proto.Message, error) {
		lroMetadata.EndTime = timestamppb.New(time.Now())
		return &emptypb.Empty{}, nil
	})
}

func (s *BackupDRV1) ListRestoreTemplates(ctx context.Context, req *pb.ListRestoreTemplatesRequest) (*pb.ListRestoreTemplatesResponse, error) {
	name, err := s.parseRestoreTemplateName(req.GetParent() + "/restoreTemplates/dummy")
	if err != nil {
		return nil, err
	}

	response := &pb.ListRestoreTemplatesResponse{}

	findPrefix := strings.TrimSuffix(name.String(), "dummy")

	listKind := (&pb.RestoreTemplate{}).ProtoReflect().Descriptor()

	if err := s.storage.List(ctx, listKind, storage.ListOptions{}, func(obj proto.Message) error {
		template := obj.(*pb.RestoreTemplate)
		if strings.HasPrefix(template.GetName(), findPrefix) {
			response.RestoreTemplates = append(response.RestoreTemplates, template)
		}
		return nil
	}); err != nil {
		return nil, err
	}

	return response, nil
}

func (s *MockService) normalizeRestoreTemplate(obj *pb.RestoreTemplate) {
	if obj.GetBackupSelectionConfig() != nil {
		if ds := obj.GetBackupSelectionConfig().GetDataSource(); ds != "" {
			tokens := strings.Split(ds, "/")
			if len(tokens) >= 2 && tokens[0] == "projects" {
				project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
				if err == nil {
					tokens[1] = fmt.Sprintf("%d", project.Number)
					obj.BackupSelectionConfig.Source = &pb.BackupSelectionConfig_DataSource{
						DataSource: strings.Join(tokens, "/"),
					}
				}
			}
		}
	}
}

type restoreTemplateName struct {
	Project         *projects.ProjectData
	Location        string
	RestoreTemplate string
}

func (n *restoreTemplateName) String() string {
	return fmt.Sprintf("projects/%s/locations/%s/restoreTemplates/%s", n.Project.ID, n.Location, n.RestoreTemplate)
}

func (s *MockService) parseRestoreTemplateName(name string) (*restoreTemplateName, error) {
	tokens := strings.Split(name, "/")

	if len(tokens) == 6 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "restoreTemplates" {
		project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
		if err != nil {
			return nil, err
		}

		name := &restoreTemplateName{
			Project:         project,
			Location:        tokens[3],
			RestoreTemplate: tokens[5],
		}

		return name, nil
	}

	return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
}
