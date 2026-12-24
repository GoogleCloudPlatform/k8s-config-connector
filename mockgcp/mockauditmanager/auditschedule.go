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

package mockauditmanager

import (
	"context"
	"fmt"
	"strings"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "cloud.google.com/go/auditmanager/apiv1/auditmanagerpb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
)

type auditManagerServer struct {
	*MockService
	pb.UnimplementedAuditManagerServer
}

type auditScheduleName struct {
	Project       *projects.ProjectData
	Folder        string
	Organization  string
	Location      string
	AuditSchedule string
}

func (n *auditScheduleName) String() string {
	if n.Project != nil {
		return fmt.Sprintf("projects/%s/locations/%s/auditSchedules/%s", n.Project.ID, n.Location, n.AuditSchedule)
	}
	if n.Folder != "" {
		return fmt.Sprintf("folders/%s/locations/%s/auditSchedules/%s", n.Folder, n.Location, n.AuditSchedule)
	}
	return fmt.Sprintf("organizations/%s/locations/%s/auditSchedules/%s", n.Organization, n.Location, n.AuditSchedule)
}

func (n *auditScheduleName) Parent() string {
	if n.Project != nil {
		return fmt.Sprintf("projects/%s/locations/%s", n.Project.ID, n.Location)
	}
	if n.Folder != "" {
		return fmt.Sprintf("folders/%s/locations/%s", n.Folder, n.Location)
	}
	return fmt.Sprintf("organizations/%s/locations/%s", n.Organization, n.Location)
}

func (s *MockService) parseAuditScheduleName(name string) (*auditScheduleName, error) {
	tokens := strings.Split(name, "/")
	if len(tokens) == 6 && tokens[2] == "locations" && tokens[4] == "auditSchedules" {
		switch tokens[0] {
		case "projects":
			project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
			if err != nil {
				return nil, err
			}
			return &auditScheduleName{
				Project:       project,
				Location:      tokens[3],
				AuditSchedule: tokens[5],
			}, nil
		case "folders":
			return &auditScheduleName{
				Folder:        tokens[1],
				Location:      tokens[3],
				AuditSchedule: tokens[5],
			}, nil
		case "organizations":
			return &auditScheduleName{
				Organization:  tokens[1],
				Location:      tokens[3],
				AuditSchedule: tokens[5],
			}, nil
		}
	}
	return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
}

func (s *MockService) parseAuditScheduleParent(parent string) (*auditScheduleName, error) {
	tokens := strings.Split(parent, "/")
	if len(tokens) == 4 && tokens[2] == "locations" {
		switch tokens[0] {
		case "projects":
			project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
			if err != nil {
				return nil, err
			}
			return &auditScheduleName{
				Project:  project,
				Location: tokens[3],
			}, nil
		case "folders":
			return &auditScheduleName{
				Folder:   tokens[1],
				Location: tokens[3],
			}, nil
		case "organizations":
			return &auditScheduleName{
				Organization: tokens[1],
				Location:     tokens[3],
			}, nil
		}
	}
	return nil, status.Errorf(codes.InvalidArgument, "parent %q is not valid", parent)
}

func (s *auditManagerServer) populateDefaults(obj *pb.AuditSchedule) {
	// The GCP Audit Manager API does not persist or return display_name.
	obj.DisplayName = ""

	if obj.ScheduleConfig != nil {
		if obj.ScheduleConfig.EndTime == nil {
			obj.ScheduleConfig.EndTime = timestamppb.New(time.Unix(0, 0))
		}
	}
	if obj.State == pb.ScheduleState_SCHEDULE_STATE_UNSPECIFIED {
		obj.State = pb.ScheduleState_SCHEDULE_STATE_ACTIVE
	}
	if obj.ReportFormat == pb.AuditSchedule_AUDIT_REPORT_FORMAT_UNSPECIFIED {
		obj.ReportFormat = pb.AuditSchedule_AUDIT_REPORT_FORMAT_ODF
	}
	if obj.State != pb.ScheduleState_SCHEDULE_STATE_ACTIVE {
		obj.NextRunTime = nil
	}
}

func (s *auditManagerServer) GetAuditSchedule(ctx context.Context, req *pb.GetAuditScheduleRequest) (*pb.AuditSchedule, error) {
	name, err := s.parseAuditScheduleName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	obj := &pb.AuditSchedule{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "com.google.apps.framework.request.NotFoundException: Audit schedule not found: %s", req.GetName())
		}
		return nil, err
	}

	s.populateDefaults(obj)
	return obj, nil
}

func (s *auditManagerServer) CreateAuditSchedule(ctx context.Context, req *pb.CreateAuditScheduleRequest) (*pb.AuditSchedule, error) {
	parent, err := s.parseAuditScheduleParent(req.GetParent())
	if err != nil {
		return nil, err
	}

	reqObj := req.GetAuditSchedule()
	if reqObj == nil {
		return nil, status.Errorf(codes.InvalidArgument, "audit_schedule is required")
	}

	auditScheduleID := req.GetAuditScheduleId()
	if auditScheduleID == "" {
		tokens := strings.Split(reqObj.GetName(), "/")
		if len(tokens) == 6 {
			auditScheduleID = tokens[5]
		}
	}
	if auditScheduleID == "" {
		return nil, status.Errorf(codes.InvalidArgument, "audit_schedule_id is required")
	}

	parent.AuditSchedule = auditScheduleID
	fqn := parent.String()

	now := time.Now()
	obj := proto.Clone(reqObj).(*pb.AuditSchedule)
	obj.Name = fqn
	obj.CreateTime = timestamppb.New(now)
	obj.UpdateTime = timestamppb.New(now)
	obj.NextRunTime = timestamppb.New(now)

	s.populateDefaults(obj)

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	// Real GCP returns the created object without reportFormat in Create response.
	ret := proto.Clone(obj).(*pb.AuditSchedule)
	ret.ReportFormat = pb.AuditSchedule_AUDIT_REPORT_FORMAT_UNSPECIFIED
	return ret, nil
}

func (s *auditManagerServer) UpdateAuditSchedule(ctx context.Context, req *pb.UpdateAuditScheduleRequest) (*pb.AuditSchedule, error) {
	reqObj := req.GetAuditSchedule()
	if reqObj == nil {
		return nil, status.Errorf(codes.InvalidArgument, "audit_schedule is required")
	}

	name, err := s.parseAuditScheduleName(reqObj.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	existing := &pb.AuditSchedule{}
	if err := s.storage.Get(ctx, fqn, existing); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "com.google.apps.framework.request.NotFoundException: Audit schedule not found: %s", reqObj.GetName())
		}
		return nil, err
	}

	paths := req.GetUpdateMask().GetPaths()
	if len(paths) == 0 {
		paths = []string{"state", "schedule_config", "gcs_uri", "compliance_framework", "report_format", "report_export_formats", "parameter_overrides"}
	}

	for _, path := range paths {
		switch path {
		case "state":
			existing.State = reqObj.GetState()
		case "schedule_config", "scheduleConfig":
			existing.ScheduleConfig = reqObj.GetScheduleConfig()
		case "gcs_uri", "gcsUri":
			existing.GcsUri = reqObj.GetGcsUri()
		case "compliance_framework", "complianceFramework":
			existing.ComplianceFramework = reqObj.GetComplianceFramework()
		case "report_format", "reportFormat":
			existing.ReportFormat = reqObj.GetReportFormat()
		case "report_export_formats", "reportExportFormats":
			existing.ReportExportFormats = reqObj.GetReportExportFormats()
		case "parameter_overrides", "parameterOverrides":
			existing.ParameterOverrides = reqObj.GetParameterOverrides()
		}
	}

	now := time.Now()
	existing.UpdateTime = timestamppb.New(now)

	s.populateDefaults(existing)

	if err := s.storage.Update(ctx, fqn, existing); err != nil {
		return nil, err
	}

	// Real GCP Update response omits reportFormat and nextRunTime.
	ret := proto.Clone(existing).(*pb.AuditSchedule)
	ret.ReportFormat = pb.AuditSchedule_AUDIT_REPORT_FORMAT_UNSPECIFIED
	ret.NextRunTime = nil
	return ret, nil
}

func (s *auditManagerServer) ListAuditSchedules(ctx context.Context, req *pb.ListAuditSchedulesRequest) (*pb.ListAuditSchedulesResponse, error) {
	parent, err := s.parseAuditScheduleParent(req.GetParent())
	if err != nil {
		return nil, err
	}

	prefix := parent.Parent() + "/auditSchedules/"
	response := &pb.ListAuditSchedulesResponse{}
	findKind := (&pb.AuditSchedule{}).ProtoReflect().Descriptor()

	if err := s.storage.List(ctx, findKind, storage.ListOptions{Prefix: prefix}, func(obj proto.Message) error {
		schedule := proto.Clone(obj).(*pb.AuditSchedule)
		s.populateDefaults(schedule)
		response.AuditSchedules = append(response.AuditSchedules, schedule)
		return nil
	}); err != nil {
		return nil, err
	}

	return response, nil
}
