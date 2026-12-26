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

package mockidentitytoolkit

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/fields"
	pb "github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/generated/mockgcp/cloud/identitytoolkit/v2"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type projectsServer struct {
	*MockService
	pb.UnimplementedProjectsServerServer
}

type identityPlatformServer struct {
	*MockService
	pb.UnimplementedProjectsIdentityPlatformServerServer
}

func (s *projectsServer) parseConfigName(name string) (string, error) {
	// Format: projects/{project}/config
	parts := strings.Split(name, "/")
	if len(parts) == 3 && parts[0] == "projects" && parts[2] == "config" {
		return parts[1], nil
	}
	return "", status.Errorf(codes.InvalidArgument, "invalid config name %q", name)
}

func (s *identityPlatformServer) parseProjectName(name string) (string, error) {
	// Format: projects/{project}
	parts := strings.Split(name, "/")
	if len(parts) == 2 && parts[0] == "projects" {
		return parts[1], nil
	}
	return "", status.Errorf(codes.InvalidArgument, "invalid project name %q", name)
}

func (s *identityPlatformServer) InitializeAuthProjectsIdentityPlatform(ctx context.Context, req *pb.InitializeAuthProjectsIdentityPlatformRequest) (*pb.GoogleCloudIdentitytoolkitAdminV2InitializeIdentityPlatformResponse, error) {
	project, err := s.parseProjectName(req.GetProject())
	if err != nil {
		return nil, err
	}

	configFQN := fmt.Sprintf("projects/%s/config", project)
	obj := &pb.GoogleCloudIdentitytoolkitAdminV2Config{}
	if err := s.storage.Get(ctx, configFQN, obj); err != nil {
		if status.Code(err) != codes.NotFound {
			return nil, err
		}
		// Create default initialized config
		obj = s.buildDefaultConfig(project)
		if err := s.storage.Create(ctx, configFQN, obj); err != nil {
			return nil, err
		}
	}

	return &pb.GoogleCloudIdentitytoolkitAdminV2InitializeIdentityPlatformResponse{}, nil
}

func (s *MockService) buildDefaultConfig(project string) *pb.GoogleCloudIdentitytoolkitAdminV2Config {
	name := fmt.Sprintf("projects/%s/config", project)
	subtype := "IDENTITY_PLATFORM"
	defaultHostingSite := project
	defaultLocale := "en"

	return &pb.GoogleCloudIdentitytoolkitAdminV2Config{
		Name:               &name,
		Subtype:            &subtype,
		DefaultHostingSite: &defaultHostingSite,
		AuthorizedDomains: []string{
			fmt.Sprintf("%s.firebaseapp.com", project),
			fmt.Sprintf("%s.web.app", project),
		},
		Client: &pb.GoogleCloudIdentitytoolkitAdminV2ClientConfig{
			ApiKey:            proto.String("AIzaSyFakeKeyForTesting1234567890"),
			FirebaseSubdomain: proto.String(project),
			Permissions:       &pb.GoogleCloudIdentitytoolkitAdminV2Permissions{},
		},
		Mfa: &pb.GoogleCloudIdentitytoolkitAdminV2MultiFactorAuthConfig{
			State: proto.String("DISABLED"),
		},
		SignIn: &pb.GoogleCloudIdentitytoolkitAdminV2SignInConfig{
			HashConfig: &pb.GoogleCloudIdentitytoolkitAdminV2HashConfig{
				Algorithm:     proto.String("SCRYPT"),
				SignerKey:     proto.String("Sxx7Rrdb1vGf67ofWR3GCtCpI1b5Lgn5dspxgdpRc5ugvrQ+UaNvYwEofF0+27tdWq4N6QovgeYVtZVmyS2fwg=="),
				SaltSeparator: proto.String("Bw=="),
				Rounds:        proto.Int32(8),
				MemoryCost:    proto.Int32(14),
			},
		},
		Notification: &pb.GoogleCloudIdentitytoolkitAdminV2NotificationConfig{
			DefaultLocale: &defaultLocale,
			SendEmail: &pb.GoogleCloudIdentitytoolkitAdminV2SendEmail{
				Method: proto.String("DEFAULT"),
				ResetPasswordTemplate: &pb.GoogleCloudIdentitytoolkitAdminV2EmailTemplate{
					SenderLocalPart: proto.String("noreply"),
					Subject:         proto.String("Reset your password for %APP_NAME%"),
					Body:            proto.String("<p>Hello,</p>\n<p>Follow this link to reset your %APP_NAME% password for your %EMAIL% account.</p>\n<p><a href='%LINK%'>%LINK%</a></p>\n<p>If you didn’t ask to reset your password, you can ignore this email.</p>\n<p>Thanks,</p>\n<p>Your %APP_NAME% team</p>"),
					BodyFormat:      proto.String("HTML"),
					ReplyTo:         proto.String("noreply"),
				},
				VerifyEmailTemplate: &pb.GoogleCloudIdentitytoolkitAdminV2EmailTemplate{
					SenderLocalPart: proto.String("noreply"),
					Subject:         proto.String("Verify your email for %APP_NAME%"),
					Body:            proto.String("<p>Hello %DISPLAY_NAME%,</p>\n<p>Follow this link to verify your email address.</p>\n<p><a href='%LINK%'>%LINK%</a></p>\n<p>If you didn’t ask to verify this address, you can ignore this email.</p>\n<p>Thanks,</p>\n<p>Your %APP_NAME% team</p>"),
					BodyFormat:      proto.String("HTML"),
					ReplyTo:         proto.String("noreply"),
				},
				ChangeEmailTemplate: &pb.GoogleCloudIdentitytoolkitAdminV2EmailTemplate{
					SenderLocalPart: proto.String("noreply"),
					Subject:         proto.String("Your sign-in email was changed for %APP_NAME%"),
					Body:            proto.String("<p>Hello %DISPLAY_NAME%,</p>\n<p>Your sign-in email for %APP_NAME% was changed to %NEW_EMAIL%.</p>\n<p>If you didn’t ask to change your email, follow this link to reset your sign-in email.</p>\n<p><a href='%LINK%'>%LINK%</a></p>\n<p>Thanks,</p>\n<p>Your %APP_NAME% team</p>"),
					BodyFormat:      proto.String("HTML"),
					ReplyTo:         proto.String("noreply"),
				},
				CallbackUri: proto.String(fmt.Sprintf("https://%s.firebaseapp.com/__/auth/action", project)),
				DnsInfo: &pb.GoogleCloudIdentitytoolkitAdminV2DnsInfo{
					CustomDomainState:             proto.String("NOT_STARTED"),
					DomainVerificationRequestTime: timestamppb.New(time.Unix(0, 0).UTC()),
				},
				RevertSecondFactorAdditionTemplate: &pb.GoogleCloudIdentitytoolkitAdminV2EmailTemplate{
					SenderLocalPart: proto.String("noreply"),
					Subject:         proto.String("You've added 2 step verification to your %APP_NAME% account."),
					Body:            proto.String("<p>Hello %DISPLAY_NAME%,</p>\n<p>Your account in %APP_NAME% has been updated with a phone number %SECOND_FACTOR% for 2-step verification.</p>\n<p>If you didn't add this phone number for 2-step verification, click the link below to remove it.</p>\n<p><a href='%LINK%'>%LINK%</a></p>\n<p>Thanks,</p>\n<p>Your %APP_NAME% team</p>"),
					BodyFormat:      proto.String("HTML"),
					ReplyTo:         proto.String("noreply"),
				},
			},
			SendSms: &pb.GoogleCloudIdentitytoolkitAdminV2SendSms{
				SmsTemplate: &pb.GoogleCloudIdentitytoolkitAdminV2SmsTemplate{
					Content: proto.String("%LOGIN_CODE% is your verification code for %APP_NAME%."),
				},
			},
		},
		Quota:             &pb.GoogleCloudIdentitytoolkitAdminV2QuotaConfig{},
		Monitoring:        &pb.GoogleCloudIdentitytoolkitAdminV2MonitoringConfig{RequestLogging: &pb.GoogleCloudIdentitytoolkitAdminV2RequestLogging{}},
		MultiTenant:       &pb.GoogleCloudIdentitytoolkitAdminV2MultiTenantConfig{},
		BlockingFunctions: &pb.GoogleCloudIdentitytoolkitAdminV2BlockingFunctionsConfig{},
		SmsRegionConfig: &pb.GoogleCloudIdentitytoolkitAdminV2SmsRegionConfig{
			AllowlistOnly: &pb.GoogleCloudIdentitytoolkitAdminV2AllowlistOnly{},
		},
		EmailPrivacyConfig: &pb.GoogleCloudIdentitytoolkitAdminV2EmailPrivacyConfig{
			EnableImprovedEmailPrivacy: proto.Bool(true),
		},
		MobileLinksConfig: &pb.GoogleCloudIdentitytoolkitAdminV2MobileLinksConfig{
			Domain: proto.String("HOSTING_DOMAIN"),
		},
	}
}

func (s *projectsServer) GetConfigProject(ctx context.Context, req *pb.GetConfigProjectRequest) (*pb.GoogleCloudIdentitytoolkitAdminV2Config, error) {
	project, err := s.parseConfigName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := fmt.Sprintf("projects/%s/config", project)
	obj := &pb.GoogleCloudIdentitytoolkitAdminV2Config{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "CONFIGURATION_NOT_FOUND")
		}
		return nil, err
	}

	return obj, nil
}

func (s *projectsServer) UpdateConfigProject(ctx context.Context, req *pb.UpdateConfigProjectRequest) (*pb.GoogleCloudIdentitytoolkitAdminV2Config, error) {
	project, err := s.parseConfigName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := fmt.Sprintf("projects/%s/config", project)
	obj := &pb.GoogleCloudIdentitytoolkitAdminV2Config{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			// In GCP, if config was not initialized before, it returns CONFIGURATION_NOT_FOUND
			return nil, status.Errorf(codes.NotFound, "CONFIGURATION_NOT_FOUND")
		}
		return nil, err
	}

	updated := req.GetProject()
	updateMask := req.GetUpdateMask()
	if updateMask != "" {
		paths := strings.Split(updateMask, ",")
		if err := fields.UpdateByFieldMask(obj, updated, paths); err != nil {
			return nil, status.Errorf(codes.Internal, "failed to update fields by mask: %v", err)
		}
	} else {
		proto.Merge(obj, updated)
	}

	obj.Name = proto.String(fqn)

	if err := s.storage.Update(ctx, fqn, obj); err != nil {
		return nil, err
	}

	return obj, nil
}
