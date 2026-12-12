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

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	pb "github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/generated/mockgcp/cloud/compute/v1"
)

type SnapshotSettingsV1 struct {
	*MockService
	pb.UnimplementedSnapshotSettingsServiceServer
}

func (s *SnapshotSettingsV1) Get(ctx context.Context, req *pb.GetSnapshotSettingRequest) (*pb.SnapshotSettings, error) {
	project, err := s.Projects.GetProjectByIDOrNumber(req.GetProject())
	if err != nil {
		return nil, status.Errorf(codes.NotFound, "project %q not found: %v", req.GetProject(), err)
	}

	fqn := "projects/" + project.ID + "/global/snapshotSettings"
	obj := &pb.SnapshotSettings{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			obj = s.defaultSnapshotSettings()
			if err := s.storage.Create(ctx, fqn, obj); err != nil {
				return nil, err
			}
		} else {
			return nil, err
		}
	}
	return obj, nil
}

func (s *SnapshotSettingsV1) Patch(ctx context.Context, req *pb.PatchSnapshotSettingRequest) (*pb.Operation, error) {
	project, err := s.Projects.GetProjectByIDOrNumber(req.GetProject())
	if err != nil {
		return nil, status.Errorf(codes.NotFound, "project %q not found: %v", req.GetProject(), err)
	}

	fqn := "projects/" + project.ID + "/global/snapshotSettings"
	obj := &pb.SnapshotSettings{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			obj = s.defaultSnapshotSettings()
			if err := s.storage.Create(ctx, fqn, obj); err != nil {
				return nil, err
			}
		} else {
			return nil, err
		}
	}

	newObj := proto.Clone(obj).(*pb.SnapshotSettings)
	patchObj := req.GetSnapshotSettingsResource()
	if patchObj != nil {
		if patchObj.StorageLocation != nil {
			newObj.StorageLocation = proto.Clone(patchObj.StorageLocation).(*pb.SnapshotSettingsStorageLocationSettings)
		}
	}

	if err := s.storage.Update(ctx, fqn, newObj); err != nil {
		return nil, err
	}

	targetLink := fmt.Sprintf("https://www.googleapis.com/compute/v1/projects/%s/global/snapshotSettings", project.ID)
	id := s.generateID()
	op := &pb.Operation{
		OperationType: PtrTo("update"),
		TargetId:      &id,
		TargetLink:    PtrTo(targetLink),
		User:          PtrTo("user@example.com"),
	}
	return s.startGlobalLRO(ctx, project.ID, op, func() (proto.Message, error) {
		return newObj, nil
	})
}

func (s *SnapshotSettingsV1) defaultSnapshotSettings() *pb.SnapshotSettings {
	return &pb.SnapshotSettings{
		StorageLocation: &pb.SnapshotSettingsStorageLocationSettings{
			Policy: PtrTo("NEAREST_MULTI_REGION"),
		},
	}
}
