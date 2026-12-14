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

package mockdlp

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"strings"

	pb "cloud.google.com/go/dlp/apiv2/dlppb"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	emptypb "google.golang.org/protobuf/types/known/emptypb"
	timestamppb "google.golang.org/protobuf/types/known/timestamppb"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/fields"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
)

type inspectTemplateName struct {
	Project           *projects.ProjectData
	Location          string
	InspectTemplateID string
}

func (n *inspectTemplateName) String() string {
	if n.Location != "" {
		return "projects/" + n.Project.ID + "/locations/" + n.Location + "/inspectTemplates/" + n.InspectTemplateID
	}
	return "projects/" + n.Project.ID + "/inspectTemplates/" + n.InspectTemplateID
}

func (s *dlpServiceServer) parseInspectTemplateName(name string) (*inspectTemplateName, error) {
	tokens := strings.Split(name, "/")
	if len(tokens) == 6 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "inspectTemplates" {
		projectName, err := projects.ParseProjectName("projects/" + tokens[1])
		if err != nil {
			return nil, err
		}

		project, err := s.Projects.GetProject(projectName)
		if err != nil {
			return nil, err
		}

		return &inspectTemplateName{
			Project:           project,
			Location:          tokens[3],
			InspectTemplateID: tokens[5],
		}, nil
	}
	if len(tokens) == 4 && tokens[0] == "projects" && tokens[2] == "inspectTemplates" {
		projectName, err := projects.ParseProjectName("projects/" + tokens[1])
		if err != nil {
			return nil, err
		}

		project, err := s.Projects.GetProject(projectName)
		if err != nil {
			return nil, err
		}

		return &inspectTemplateName{
			Project:           project,
			Location:          "",
			InspectTemplateID: tokens[3],
		}, nil
	}
	return nil, status.Errorf(
		codes.InvalidArgument,
		"name %q is not valid. expected format is projects/<projectID>/locations/<location>/inspectTemplates/<inspectTemplateID> or projects/<projectID>/inspectTemplates/<inspectTemplateID>",
		name,
	)
}

func (s *dlpServiceServer) CreateInspectTemplate(ctx context.Context, req *pb.CreateInspectTemplateRequest) (*pb.InspectTemplate, error) {
	parent, err := s.parseParent(req.GetParent())
	if err != nil {
		return nil, err
	}

	templateID := req.GetTemplateId()
	if templateID == "" {
		templateID = generateDeterministicInspectTemplateID(parent.String(), req.GetInspectTemplate().GetDisplayName())
	}

	name := &inspectTemplateName{
		Project:           parent.Project,
		Location:          parent.Location,
		InspectTemplateID: templateID,
	}

	if req.GetInspectTemplate() == nil {
		return nil, status.Errorf(codes.InvalidArgument, "inspect_template is required")
	}

	fqn := name.String()

	existing := &pb.InspectTemplate{}
	if err := s.storage.Get(ctx, fqn, existing); err == nil {
		return nil, status.Errorf(codes.AlreadyExists, "InspectTemplate with name %s already exists.", fqn)
	}

	now := timestamppb.Now()
	obj := proto.Clone(req.GetInspectTemplate()).(*pb.InspectTemplate)
	obj.Name = fqn
	obj.CreateTime = now
	obj.UpdateTime = now

	populateDefaultsForInspectTemplate(obj)

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	return obj, nil
}

func (s *dlpServiceServer) GetInspectTemplate(ctx context.Context, req *pb.GetInspectTemplateRequest) (*pb.InspectTemplate, error) {
	name, err := s.parseInspectTemplateName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	obj := &pb.InspectTemplate{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Unknown template %q.", fqn)
		}
		return nil, err
	}

	populateDefaultsForInspectTemplate(obj)
	return obj, nil
}

func (s *dlpServiceServer) UpdateInspectTemplate(ctx context.Context, req *pb.UpdateInspectTemplateRequest) (*pb.InspectTemplate, error) {
	name, err := s.parseInspectTemplateName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	existing := &pb.InspectTemplate{}
	if err := s.storage.Get(ctx, fqn, existing); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Unknown template %q.", fqn)
		}
		return nil, err
	}

	updated := proto.Clone(existing).(*pb.InspectTemplate)

	if req.GetInspectTemplate() != nil {
		paths := req.GetUpdateMask().GetPaths()
		if len(paths) == 0 {
			updated = proto.Clone(req.GetInspectTemplate()).(*pb.InspectTemplate)
			updated.CreateTime = existing.CreateTime
		} else {
			if err := fields.UpdateByFieldMask(updated, req.GetInspectTemplate(), paths); err != nil {
				return nil, status.Errorf(codes.InvalidArgument, "applying update_mask: %v", err)
			}
		}
	}

	updated.Name = fqn
	updated.UpdateTime = timestamppb.Now()
	populateDefaultsForInspectTemplate(updated)

	if err := s.storage.Update(ctx, fqn, updated); err != nil {
		return nil, err
	}

	return updated, nil
}

func (s *dlpServiceServer) DeleteInspectTemplate(ctx context.Context, req *pb.DeleteInspectTemplateRequest) (*emptypb.Empty, error) {
	name, err := s.parseInspectTemplateName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	existing := &pb.InspectTemplate{}
	if err := s.storage.Get(ctx, fqn, existing); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Unknown template %q.", fqn)
		}
		return nil, err
	}

	if err := s.storage.Delete(ctx, fqn, existing); err != nil {
		return nil, err
	}

	return &emptypb.Empty{}, nil
}

func (s *dlpServiceServer) ListInspectTemplates(ctx context.Context, req *pb.ListInspectTemplatesRequest) (*pb.ListInspectTemplatesResponse, error) {
	parent, err := s.parseParent(req.GetParent())
	if err != nil {
		return nil, err
	}

	response := &pb.ListInspectTemplatesResponse{}
	findPrefix := parent.String() + "/inspectTemplates/"

	kind := (&pb.InspectTemplate{}).ProtoReflect().Descriptor()
	if err := s.storage.List(ctx, kind, storage.ListOptions{
		Prefix: findPrefix,
	}, func(obj proto.Message) error {
		inspectTemplate := obj.(*pb.InspectTemplate)
		populateDefaultsForInspectTemplate(inspectTemplate)
		response.InspectTemplates = append(response.InspectTemplates, inspectTemplate)
		return nil
	}); err != nil {
		return nil, err
	}

	return response, nil
}

func populateDefaultsForInspectTemplate(obj *pb.InspectTemplate) {
	if obj.InspectConfig != nil && obj.InspectConfig.Limits == nil {
		obj.InspectConfig.Limits = &pb.InspectConfig_FindingLimits{}
	}
}

func generateDeterministicInspectTemplateID(parent, displayName string) string {
	h := sha256.New()
	h.Write([]byte(parent))
	h.Write([]byte(displayName))
	sum := h.Sum(nil)
	val := binary.BigEndian.Uint64(sum[:8])
	return fmt.Sprintf("%d", (val%900000000000000000)+100000000000000000)
}
