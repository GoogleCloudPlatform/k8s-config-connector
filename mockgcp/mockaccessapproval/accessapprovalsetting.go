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

package mockaccessapproval

import (
	"context"
	"fmt"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"

	pb "cloud.google.com/go/accessapproval/apiv1/accessapprovalpb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
)

type accessApprovalServer struct {
	*MockService
	pb.UnimplementedAccessApprovalServer
}

type settingsName struct {
	Project      *projects.ProjectData
	Folder       string
	Organization string
}

func (n *settingsName) String() string {
	if n.Project != nil {
		return fmt.Sprintf("projects/%s/accessApprovalSettings", n.Project.ID)
	}
	if n.Folder != "" {
		return fmt.Sprintf("folders/%s/accessApprovalSettings", n.Folder)
	}
	return fmt.Sprintf("organizations/%s/accessApprovalSettings", n.Organization)
}

func (s *MockService) parseSettingsName(name string) (*settingsName, error) {
	tokens := strings.Split(name, "/")
	if len(tokens) == 3 && tokens[2] == "accessApprovalSettings" {
		switch tokens[0] {
		case "projects":
			project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
			if err != nil {
				return nil, err
			}
			return &settingsName{
				Project: project,
			}, nil
		case "folders":
			return &settingsName{
				Folder: tokens[1],
			}, nil
		case "organizations":
			return &settingsName{
				Organization: tokens[1],
			}, nil
		}
	}
	return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
}

func (s *accessApprovalServer) defaultSettings(name *settingsName) *pb.AccessApprovalSettings {
	// TODO: The following fields returned by the live GCP API are not in the published proto:
	// - approval_policy: justification_based_approval_policy = 1
	// - preferred_request_expiration_days = 5
	// - agent_approval_policy
	// - effective_agent_approval_policy
	// - effective_approval_policy
	return &pb.AccessApprovalSettings{
		Name: name.String(),
		EnrolledServices: []*pb.EnrolledService{
			{
				CloudProduct:    "all",
				EnrollmentLevel: pb.EnrollmentLevel_BLOCK_ALL,
			},
		},
	}
}

func (s *accessApprovalServer) populateDefaults(obj *pb.AccessApprovalSettings, name *settingsName) {
	if obj.Name == "" {
		obj.Name = name.String()
	}
	if len(obj.EnrolledServices) == 0 {
		obj.EnrolledServices = []*pb.EnrolledService{
			{
				CloudProduct:    "all",
				EnrollmentLevel: pb.EnrollmentLevel_BLOCK_ALL,
			},
		}
	} else {
		for _, svc := range obj.EnrolledServices {
			if svc.EnrollmentLevel == pb.EnrollmentLevel_ENROLLMENT_LEVEL_UNSPECIFIED {
				svc.EnrollmentLevel = pb.EnrollmentLevel_BLOCK_ALL
			}
		}
	}
}

func (s *accessApprovalServer) GetAccessApprovalSettings(ctx context.Context, req *pb.GetAccessApprovalSettingsMessage) (*pb.AccessApprovalSettings, error) {
	name, err := s.parseSettingsName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.AccessApprovalSettings{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			obj = s.defaultSettings(name)
		} else {
			return nil, err
		}
	}

	s.populateDefaults(obj, name)
	return obj, nil
}

func (s *accessApprovalServer) UpdateAccessApprovalSettings(ctx context.Context, req *pb.UpdateAccessApprovalSettingsMessage) (*pb.AccessApprovalSettings, error) {
	reqSettings := req.GetSettings()
	if reqSettings == nil {
		return nil, status.Errorf(codes.InvalidArgument, "settings is required")
	}

	name, err := s.parseSettingsName(reqSettings.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	created := false
	existing := &pb.AccessApprovalSettings{}
	if err := s.storage.Get(ctx, fqn, existing); err != nil {
		if status.Code(err) == codes.NotFound {
			existing = s.defaultSettings(name)
			created = true
		} else {
			return nil, err
		}
	}

	paths := req.GetUpdateMask().GetPaths()
	if len(paths) == 0 {
		existing.NotificationEmails = append([]string(nil), reqSettings.GetNotificationEmails()...)
		existing.EnrolledServices = nil
		for _, svc := range reqSettings.GetEnrolledServices() {
			existing.EnrolledServices = append(existing.EnrolledServices, proto.Clone(svc).(*pb.EnrolledService))
		}
		existing.ActiveKeyVersion = reqSettings.GetActiveKeyVersion()
	} else {
		for _, path := range paths {
			switch path {
			case "notification_emails", "notificationEmails":
				existing.NotificationEmails = append([]string(nil), reqSettings.GetNotificationEmails()...)
			case "enrolled_services", "enrolledServices":
				existing.EnrolledServices = nil
				for _, svc := range reqSettings.GetEnrolledServices() {
					existing.EnrolledServices = append(existing.EnrolledServices, proto.Clone(svc).(*pb.EnrolledService))
				}
			case "active_key_version", "activeKeyVersion":
				existing.ActiveKeyVersion = reqSettings.GetActiveKeyVersion()
			default:
				return nil, status.Errorf(codes.InvalidArgument, "unsupported update_mask path %q", path)
			}
		}
	}

	s.populateDefaults(existing, name)

	if created {
		if err := s.storage.Create(ctx, fqn, existing); err != nil {
			return nil, err
		}
	} else {
		if err := s.storage.Update(ctx, fqn, existing); err != nil {
			return nil, err
		}
	}

	return existing, nil
}

func (s *accessApprovalServer) DeleteAccessApprovalSettings(ctx context.Context, req *pb.DeleteAccessApprovalSettingsMessage) (*emptypb.Empty, error) {
	name, err := s.parseSettingsName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	deleted := &pb.AccessApprovalSettings{}
	if err := s.storage.Delete(ctx, fqn, deleted); err != nil {
		if status.Code(err) != codes.NotFound {
			return nil, err
		}
	}

	return &emptypb.Empty{}, nil
}

func (s *accessApprovalServer) GetAccessApprovalServiceAccount(ctx context.Context, req *pb.GetAccessApprovalServiceAccountMessage) (*pb.AccessApprovalServiceAccount, error) {
	tokens := strings.Split(req.GetName(), "/")
	if len(tokens) == 3 && tokens[2] == "serviceAccount" {
		switch tokens[0] {
		case "projects":
			project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
			if err != nil {
				return nil, err
			}
			accountEmail := fmt.Sprintf("p%d-access-approval@gcp-sa-accessapproval.iam.gserviceaccount.com", project.Number)
			return &pb.AccessApprovalServiceAccount{
				Name:         req.GetName(),
				AccountEmail: accountEmail,
			}, nil
		case "folders", "organizations":
			return &pb.AccessApprovalServiceAccount{
				Name:         req.GetName(),
				AccountEmail: "access-approval@gcp-sa-accessapproval.iam.gserviceaccount.com",
			}, nil
		}
	}
	return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", req.GetName())
}
