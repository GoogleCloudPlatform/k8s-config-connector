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
// proto.service: google.appengine.v1.Applications
// proto.message: google.appengine.v1.Application

package mockappengine

import (
	"context"
	"crypto/sha256"
	"fmt"
	"strings"

	pb "cloud.google.com/go/appengine/apiv1/appenginepb"
	longrunningpb "cloud.google.com/go/longrunning/autogen/longrunningpb"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type applicationsServer struct {
	*MockService
	pb.UnimplementedApplicationsServer
}

type applicationName struct {
	App string
}

func (n *applicationName) String() string {
	return fmt.Sprintf("apps/%s", n.App)
}

func parseApplicationName(name string) (*applicationName, error) {
	parts := strings.Split(name, "/")
	if len(parts) != 2 || parts[0] != "apps" || parts[1] == "" {
		return nil, status.Errorf(codes.InvalidArgument, "invalid application name: %q", name)
	}
	return &applicationName{
		App: parts[1],
	}, nil
}

func (s *applicationsServer) GetApplication(ctx context.Context, req *pb.GetApplicationRequest) (*pb.Application, error) {
	name, err := parseApplicationName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	obj := &pb.Application{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		return nil, err
	}
	return obj, nil
}

func (s *applicationsServer) CreateApplication(ctx context.Context, req *pb.CreateApplicationRequest) (*longrunningpb.Operation, error) {
	reqObj := req.GetApplication()
	if reqObj == nil {
		return nil, status.Errorf(codes.InvalidArgument, "application is required")
	}

	appID := reqObj.GetId()
	if appID == "" {
		return nil, status.Errorf(codes.InvalidArgument, "application.id is required")
	}

	name := &applicationName{App: appID}
	fqn := name.String()

	existing := &pb.Application{}
	if err := s.storage.Get(ctx, fqn, existing); err == nil {
		return nil, status.Errorf(codes.AlreadyExists, "application %q already exists", fqn)
	}

	obj := proto.Clone(reqObj).(*pb.Application)
	s.populateDefaultsForApplication(name, obj)

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	metadata := &pb.OperationMetadataV1{
		Method:     "google.appengine.v1.Applications.CreateApplication",
		InsertTime: timestamppb.Now(),
		Target:     fqn,
		User:       fmt.Sprintf("user@%s.iam.gserviceaccount.com", name.App),
	}
	prefix := fmt.Sprintf("apps/%s", name.App)
	return s.operations.StartLRO(ctx, prefix, metadata, func() (proto.Message, error) {
		metadata.EndTime = timestamppb.Now()
		return obj, nil
	})
}

func (s *MockService) populateDefaultsForApplication(name *applicationName, obj *pb.Application) {
	obj.Name = name.String()
	obj.Id = name.App
	if obj.LocationId == "" {
		obj.LocationId = "us-central"
	}
	if obj.AuthDomain == "" {
		obj.AuthDomain = "gmail.com"
	}
	if obj.ServingStatus == pb.Application_UNSPECIFIED {
		obj.ServingStatus = pb.Application_SERVING
	}
	if obj.CodeBucket == "" {
		obj.CodeBucket = fmt.Sprintf("staging.%s.appspot.com", name.App)
	}
	if obj.DefaultBucket == "" {
		obj.DefaultBucket = fmt.Sprintf("%s.appspot.com", name.App)
	}
	if obj.DefaultHostname == "" {
		obj.DefaultHostname = fmt.Sprintf("%s.uc.r.appspot.com", name.App)
	}
	if obj.GcrDomain == "" {
		obj.GcrDomain = "gcr.io"
	}
	if obj.Iap != nil {
		if obj.Iap.Oauth2ClientSecret != "" {
			h := sha256.Sum256([]byte(obj.Iap.Oauth2ClientSecret))
			obj.Iap.Oauth2ClientSecretSha256 = fmt.Sprintf("%x", h)
			obj.Iap.Oauth2ClientSecret = ""
		}
	}
}

func (s *applicationsServer) UpdateApplication(ctx context.Context, req *pb.UpdateApplicationRequest) (*longrunningpb.Operation, error) {
	name, err := parseApplicationName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	obj := &pb.Application{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		return nil, err
	}

	reqObj := req.GetApplication()
	if reqObj == nil {
		return nil, status.Errorf(codes.InvalidArgument, "application is required")
	}

	mask := req.GetUpdateMask()
	paths := mask.GetPaths()
	if len(paths) == 0 {
		return nil, status.Errorf(codes.InvalidArgument, "update_mask is required")
	}

	for _, path := range paths {
		switch path {
		case "auth_domain", "authDomain":
			obj.AuthDomain = reqObj.GetAuthDomain()
		case "default_cookie_expiration", "defaultCookieExpiration":
			obj.DefaultCookieExpiration = reqObj.GetDefaultCookieExpiration()
		case "serving_status", "servingStatus":
			obj.ServingStatus = reqObj.GetServingStatus()
		case "dispatch_rules", "dispatchRules":
			obj.DispatchRules = reqObj.GetDispatchRules()
		case "feature_settings", "featureSettings":
			obj.FeatureSettings = reqObj.GetFeatureSettings()
		case "feature_settings.split_health_checks", "featureSettings.splitHealthChecks":
			if obj.FeatureSettings == nil {
				obj.FeatureSettings = &pb.Application_FeatureSettings{}
			}
			if reqObj.GetFeatureSettings() != nil {
				obj.FeatureSettings.SplitHealthChecks = reqObj.GetFeatureSettings().GetSplitHealthChecks()
			}
		case "feature_settings.use_container_optimized_os", "featureSettings.useContainerOptimizedOs":
			if obj.FeatureSettings == nil {
				obj.FeatureSettings = &pb.Application_FeatureSettings{}
			}
			if reqObj.GetFeatureSettings() != nil {
				obj.FeatureSettings.UseContainerOptimizedOs = reqObj.GetFeatureSettings().GetUseContainerOptimizedOs()
			}
		case "iap":
			if reqObj.GetIap() != nil {
				if obj.Iap == nil {
					obj.Iap = &pb.Application_IdentityAwareProxy{}
				}
				obj.Iap.Enabled = reqObj.GetIap().GetEnabled()
				obj.Iap.Oauth2ClientId = reqObj.GetIap().GetOauth2ClientId()
				if reqObj.GetIap().GetOauth2ClientSecret() != "" {
					h := sha256.Sum256([]byte(reqObj.GetIap().GetOauth2ClientSecret()))
					obj.Iap.Oauth2ClientSecretSha256 = fmt.Sprintf("%x", h)
				}
				obj.Iap.Oauth2ClientSecret = ""
			} else {
				obj.Iap = nil
			}
		case "iap.enabled":
			if obj.Iap == nil {
				obj.Iap = &pb.Application_IdentityAwareProxy{}
			}
			if reqObj.GetIap() != nil {
				obj.Iap.Enabled = reqObj.GetIap().GetEnabled()
			}
		case "iap.oauth2_client_id", "iap.oauth2ClientId":
			if obj.Iap == nil {
				obj.Iap = &pb.Application_IdentityAwareProxy{}
			}
			if reqObj.GetIap() != nil {
				obj.Iap.Oauth2ClientId = reqObj.GetIap().GetOauth2ClientId()
			}
		case "iap.oauth2_client_secret", "iap.oauth2ClientSecret":
			if obj.Iap == nil {
				obj.Iap = &pb.Application_IdentityAwareProxy{}
			}
			if reqObj.GetIap() != nil && reqObj.GetIap().GetOauth2ClientSecret() != "" {
				h := sha256.Sum256([]byte(reqObj.GetIap().GetOauth2ClientSecret()))
				obj.Iap.Oauth2ClientSecretSha256 = fmt.Sprintf("%x", h)
			}
		case "service_account", "serviceAccount":
			obj.ServiceAccount = reqObj.GetServiceAccount()
		case "gcr_domain", "gcrDomain":
			obj.GcrDomain = reqObj.GetGcrDomain()
		default:
			return nil, status.Errorf(codes.InvalidArgument, "unsupported update_mask path: %q", path)
		}
	}

	if err := s.storage.Update(ctx, fqn, obj); err != nil {
		return nil, err
	}

	metadata := &pb.OperationMetadataV1{
		Method:     "google.appengine.v1.Applications.UpdateApplication",
		InsertTime: timestamppb.Now(),
		Target:     fqn,
		User:       fmt.Sprintf("user@%s.iam.gserviceaccount.com", name.App),
	}
	prefix := fmt.Sprintf("apps/%s", name.App)
	return s.operations.StartLRO(ctx, prefix, metadata, func() (proto.Message, error) {
		metadata.EndTime = timestamppb.Now()
		return obj, nil
	})
}

func (s *applicationsServer) RepairApplication(ctx context.Context, req *pb.RepairApplicationRequest) (*longrunningpb.Operation, error) {
	name, err := parseApplicationName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	obj := &pb.Application{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		return nil, err
	}

	metadata := &pb.OperationMetadataV1{
		Method:     "google.appengine.v1.Applications.RepairApplication",
		InsertTime: timestamppb.Now(),
		Target:     fqn,
		User:       fmt.Sprintf("user@%s.iam.gserviceaccount.com", name.App),
	}
	prefix := fmt.Sprintf("apps/%s", name.App)
	return s.operations.StartLRO(ctx, prefix, metadata, func() (proto.Message, error) {
		metadata.EndTime = timestamppb.Now()
		return obj, nil
	})
}
