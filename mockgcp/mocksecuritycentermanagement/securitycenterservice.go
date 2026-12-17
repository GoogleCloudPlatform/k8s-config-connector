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

package mocksecuritycentermanagement

import (
	"context"
	_ "embed"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "cloud.google.com/go/securitycentermanagement/apiv1/securitycentermanagementpb"
)

//go:embed default_container_threat_detection.json
var defaultContainerThreatDetectionJSON []byte

//go:embed default_event_threat_detection.json
var defaultEventThreatDetectionJSON []byte

func (s *SecurityCenterManagementServer) getDefaultSecurityCenterService(serviceID string) (*pb.SecurityCenterService, error) {
	var jsonBytes []byte
	switch serviceID {
	case "container-threat-detection":
		jsonBytes = defaultContainerThreatDetectionJSON
	case "event-threat-detection":
		jsonBytes = defaultEventThreatDetectionJSON
	default:
		return nil, status.Errorf(codes.NotFound, "service %q default config not found", serviceID)
	}

	svc := &pb.SecurityCenterService{}
	opts := protojson.UnmarshalOptions{
		DiscardUnknown: true,
	}
	if err := opts.Unmarshal(jsonBytes, svc); err != nil {
		return nil, status.Errorf(codes.Internal, "failed to unmarshal default service config: %v", err)
	}
	return svc, nil
}

func (s *SecurityCenterManagementServer) GetSecurityCenterService(ctx context.Context, req *pb.GetSecurityCenterServiceRequest) (*pb.SecurityCenterService, error) {
	name, err := s.parseSecurityCenterServiceName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.SecurityCenterService{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			// SecurityCenterService is a pre-existing singleton service in GCP.
			// Return default configuration if not yet explicitly stored.
			defaultSvc, err := s.getDefaultSecurityCenterService(name.ServiceID)
			if err != nil {
				return nil, err
			}
			obj = proto.Clone(defaultSvc).(*pb.SecurityCenterService)
			obj.Name = fqn
			obj.UpdateTime = timestamppb.New(time.Date(2024, 4, 1, 12, 34, 56, 123456000, time.UTC))
			if err := s.storage.Create(ctx, fqn, obj); err != nil {
				return nil, err
			}
			return obj, nil
		}
		return nil, err
	}

	return obj, nil
}

func (s *SecurityCenterManagementServer) UpdateSecurityCenterService(ctx context.Context, req *pb.UpdateSecurityCenterServiceRequest) (*pb.SecurityCenterService, error) {
	svc := req.GetSecurityCenterService()
	if svc == nil {
		return nil, status.Errorf(codes.InvalidArgument, "SecurityCenterService is required")
	}

	name, err := s.parseSecurityCenterServiceName(svc.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	exists := true
	obj := &pb.SecurityCenterService{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			exists = false
			defaultSvc, err := s.getDefaultSecurityCenterService(name.ServiceID)
			if err != nil {
				return nil, err
			}
			obj = proto.Clone(defaultSvc).(*pb.SecurityCenterService)
			obj.Name = fqn
		} else {
			return nil, err
		}
	}

	// Update fields according to updateMask
	paths := req.GetUpdateMask().GetPaths()
	if len(paths) == 0 {
		paths = []string{"intended_enablement_state", "modules"}
	}

	for _, path := range paths {
		switch path {
		case "intended_enablement_state", "intendedEnablementState":
			obj.IntendedEnablementState = svc.IntendedEnablementState
			if obj.IntendedEnablementState == pb.SecurityCenterService_ENABLEMENT_STATE_UNSPECIFIED ||
				obj.IntendedEnablementState == pb.SecurityCenterService_INHERITED {
				obj.EffectiveEnablementState = pb.SecurityCenterService_ENABLED
			} else {
				obj.EffectiveEnablementState = obj.IntendedEnablementState
			}
		case "modules":
			if obj.Modules == nil {
				obj.Modules = make(map[string]*pb.SecurityCenterService_ModuleSettings)
			}
			for modName, modSetting := range svc.GetModules() {
				existingMod := obj.Modules[modName]
				if existingMod == nil {
					existingMod = &pb.SecurityCenterService_ModuleSettings{}
					obj.Modules[modName] = existingMod
				}
				if modSetting.IntendedEnablementState != pb.SecurityCenterService_ENABLEMENT_STATE_UNSPECIFIED {
					existingMod.IntendedEnablementState = modSetting.IntendedEnablementState
					if existingMod.IntendedEnablementState == pb.SecurityCenterService_INHERITED {
						existingMod.EffectiveEnablementState = pb.SecurityCenterService_ENABLED
					} else {
						existingMod.EffectiveEnablementState = existingMod.IntendedEnablementState
					}
				}
			}
		default:
			return nil, status.Errorf(codes.InvalidArgument, "unsupported updateMask path %q", path)
		}
	}

	obj.UpdateTime = timestamppb.New(time.Date(2024, 4, 1, 12, 34, 56, 123456000, time.UTC))

	if exists {
		if err := s.storage.Update(ctx, fqn, obj); err != nil {
			return nil, err
		}
	} else {
		if err := s.storage.Create(ctx, fqn, obj); err != nil {
			return nil, err
		}
	}

	return obj, nil
}
