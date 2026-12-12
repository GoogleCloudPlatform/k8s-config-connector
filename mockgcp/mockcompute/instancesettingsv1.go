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

package mockcompute

import (
	"context"
	"fmt"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	pb "github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/generated/mockgcp/cloud/compute/v1"
)

type instanceSettingsV1 struct {
	*MockService
	pb.UnimplementedInstanceSettingsServiceServer
}

func (s *instanceSettingsV1) Get(ctx context.Context, req *pb.GetInstanceSettingRequest) (*pb.InstanceSettings, error) {
	reqName := fmt.Sprintf("projects/%s/zones/%s/instanceSettings", req.GetProject(), req.GetZone())
	name, err := s.parseZoneName(fmt.Sprintf("projects/%s/zones/%s", req.GetProject(), req.GetZone()))
	if err != nil {
		return nil, err
	}

	fqn := reqName
	obj := &pb.InstanceSettings{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			// Singleton instanceSettings exists by default in each zone.
			obj = s.defaultInstanceSettings(name.Project.ID, name.Zone)
			if err := s.storage.Create(ctx, fqn, obj); err != nil && status.Code(err) != codes.AlreadyExists {
				return nil, err
			}
			return obj, nil
		}
		return nil, err
	}

	return obj, nil
}

func (s *instanceSettingsV1) Patch(ctx context.Context, req *pb.PatchInstanceSettingRequest) (*pb.Operation, error) {
	reqName := fmt.Sprintf("projects/%s/zones/%s/instanceSettings", req.GetProject(), req.GetZone())
	name, err := s.parseZoneName(fmt.Sprintf("projects/%s/zones/%s", req.GetProject(), req.GetZone()))
	if err != nil {
		return nil, err
	}

	fqn := reqName
	obj := &pb.InstanceSettings{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			obj = s.defaultInstanceSettings(name.Project.ID, name.Zone)
			if err := s.storage.Create(ctx, fqn, obj); err != nil && status.Code(err) != codes.AlreadyExists {
				return nil, err
			}
		} else {
			return nil, err
		}
	}

	patchResource := req.GetInstanceSettingsResource()
	if patchResource != nil && patchResource.Fingerprint != nil && *patchResource.Fingerprint != "" {
		if obj.Fingerprint != nil && *patchResource.Fingerprint != *obj.Fingerprint {
			return nil, status.Errorf(codes.FailedPrecondition, "Condition Not Met: fingerprint mismatch")
		}
	}

	if req.GetUpdateMask() != "" {
		for _, mask := range strings.Split(req.GetUpdateMask(), ",") {
			mask = strings.TrimSpace(mask)
			if strings.HasPrefix(mask, "metadata.items.") {
				key := strings.TrimPrefix(mask, "metadata.items.")
				if obj.Metadata == nil {
					obj.Metadata = &pb.InstanceSettingsMetadata{
						Kind:  PtrTo("compute#metadata"),
						Items: make(map[string]string),
					}
				}
				if obj.Metadata.Items == nil {
					obj.Metadata.Items = make(map[string]string)
				}
				if patchResource != nil && patchResource.Metadata != nil && patchResource.Metadata.Items != nil {
					if val, ok := patchResource.Metadata.Items[key]; ok {
						obj.Metadata.Items[key] = val
					} else {
						delete(obj.Metadata.Items, key)
					}
				} else {
					delete(obj.Metadata.Items, key)
				}
			} else {
				switch mask {
				case "metadata", "metadata.items":
					if patchResource != nil && patchResource.Metadata != nil {
						obj.Metadata = proto.Clone(patchResource.Metadata).(*pb.InstanceSettingsMetadata)
						obj.Metadata.Kind = PtrTo("compute#metadata")
					} else {
						obj.Metadata = nil
					}
				}
			}
		}
	} else if patchResource != nil {
		if patchResource.Metadata != nil {
			if obj.Metadata == nil {
				obj.Metadata = &pb.InstanceSettingsMetadata{
					Kind:  PtrTo("compute#metadata"),
					Items: make(map[string]string),
				}
			}
			for k, v := range patchResource.Metadata.Items {
				obj.Metadata.Items[k] = v
			}
		}
	}

	if obj.Metadata != nil {
		obj.Metadata.Kind = PtrTo("compute#metadata")
	}

	// Update fingerprint on change
	obj.Fingerprint = PtrTo(computeFingerprint(obj))

	if err := s.storage.Update(ctx, fqn, obj); err != nil {
		return nil, err
	}

	id := s.generateID()
	selfLink := fmt.Sprintf("https://www.googleapis.com/compute/v1/projects/%s/zones/%s/instanceSettings", name.Project.ID, name.Zone)
	op := &pb.Operation{
		OperationType: PtrTo("update"),
		TargetLink:    PtrTo(selfLink),
		TargetId:      &id,
		User:          PtrTo("user@example.com"),
	}

	return s.startZonalLRO(ctx, name.Project.ID, name.Zone, op, func() (proto.Message, error) {
		return obj, nil
	})
}

func (s *MockService) defaultInstanceSettings(projectID, zone string) *pb.InstanceSettings {
	zoneLink := fmt.Sprintf("https://www.googleapis.com/compute/v1/projects/%s/zones/%s", projectID, zone)
	obj := &pb.InstanceSettings{
		Kind: PtrTo("compute#instanceSettings"),
		Zone: PtrTo(zoneLink),
	}
	obj.Fingerprint = PtrTo(computeFingerprint(obj))
	return obj
}
