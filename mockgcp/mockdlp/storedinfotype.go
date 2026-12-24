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
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/fields"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	emptypb "google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type storedInfoTypeName struct {
	Project          *projects.ProjectData
	Location         string
	StoredInfoTypeID string
}

func (n *storedInfoTypeName) String() string {
	if n.Location != "" {
		return "projects/" + n.Project.ID + "/locations/" + n.Location + "/storedInfoTypes/" + n.StoredInfoTypeID
	}
	return "projects/" + n.Project.ID + "/storedInfoTypes/" + n.StoredInfoTypeID
}

func (s *dlpServiceServer) parseStoredInfoTypeName(name string) (*storedInfoTypeName, error) {
	tokens := strings.Split(name, "/")
	if len(tokens) == 6 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "storedInfoTypes" {
		projectName, err := projects.ParseProjectName("projects/" + tokens[1])
		if err != nil {
			return nil, err
		}

		project, err := s.Projects.GetProject(projectName)
		if err != nil {
			return nil, err
		}

		return &storedInfoTypeName{
			Project:          project,
			Location:         tokens[3],
			StoredInfoTypeID: tokens[5],
		}, nil
	}
	if len(tokens) == 4 && tokens[0] == "projects" && tokens[2] == "storedInfoTypes" {
		projectName, err := projects.ParseProjectName("projects/" + tokens[1])
		if err != nil {
			return nil, err
		}

		project, err := s.Projects.GetProject(projectName)
		if err != nil {
			return nil, err
		}

		return &storedInfoTypeName{
			Project:          project,
			Location:         "",
			StoredInfoTypeID: tokens[3],
		}, nil
	}
	return nil, status.Errorf(
		codes.InvalidArgument,
		"name %q is not valid. expected format is projects/<projectID>/locations/<location>/storedInfoTypes/<storedInfoTypeID> or projects/<projectID>/storedInfoTypes/<storedInfoTypeID>",
		name,
	)
}

func (s *dlpServiceServer) CreateStoredInfoType(ctx context.Context, req *pb.CreateStoredInfoTypeRequest) (*pb.StoredInfoType, error) {
	parent, err := s.parseParent(req.GetParent())
	if err != nil {
		return nil, err
	}

	infoTypeID := req.GetStoredInfoTypeId()
	if infoTypeID == "" {
		infoTypeID = generateDeterministicStoredInfoTypeID(parent.String(), req.GetConfig().String())
	}

	name := &storedInfoTypeName{
		Project:          parent.Project,
		Location:         parent.Location,
		StoredInfoTypeID: infoTypeID,
	}

	if req.GetConfig() == nil {
		return nil, status.Errorf(codes.InvalidArgument, "config is required")
	}

	fqn := name.String()

	existing := &pb.StoredInfoType{}
	if err := s.storage.Get(ctx, fqn, existing); err == nil {
		return nil, status.Errorf(codes.AlreadyExists, "StoredInfoType with name %s already exists.", fqn)
	}

	now := timestamppb.Now()
	obj := &pb.StoredInfoType{
		Name: fqn,
		CurrentVersion: &pb.StoredInfoTypeVersion{
			Config:     proto.Clone(req.GetConfig()).(*pb.StoredInfoTypeConfig),
			CreateTime: now,
			State:      pb.StoredInfoTypeState_READY,
		},
	}

	populateDefaultsForStoredInfoType(obj)

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	return obj, nil
}

func (s *dlpServiceServer) GetStoredInfoType(ctx context.Context, req *pb.GetStoredInfoTypeRequest) (*pb.StoredInfoType, error) {
	name, err := s.parseStoredInfoTypeName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	obj := &pb.StoredInfoType{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Unknown storedInfoType %q.", fqn)
		}
		return nil, err
	}

	populateDefaultsForStoredInfoType(obj)

	return obj, nil
}

func (s *dlpServiceServer) UpdateStoredInfoType(ctx context.Context, req *pb.UpdateStoredInfoTypeRequest) (*pb.StoredInfoType, error) {
	name, err := s.parseStoredInfoTypeName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	existing := &pb.StoredInfoType{}
	if err := s.storage.Get(ctx, fqn, existing); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Unknown storedInfoType %q.", fqn)
		}
		return nil, err
	}

	updated := proto.Clone(existing).(*pb.StoredInfoType)

	if req.GetConfig() != nil {
		paths := req.GetUpdateMask().GetPaths()
		if len(paths) == 0 {
			if updated.CurrentVersion == nil {
				updated.CurrentVersion = &pb.StoredInfoTypeVersion{
					CreateTime: timestamppb.Now(),
					State:      pb.StoredInfoTypeState_READY,
				}
			}
			updated.CurrentVersion.Config = proto.Clone(req.GetConfig()).(*pb.StoredInfoTypeConfig)
		} else {
			if updated.CurrentVersion == nil {
				updated.CurrentVersion = &pb.StoredInfoTypeVersion{
					Config:     &pb.StoredInfoTypeConfig{},
					CreateTime: timestamppb.Now(),
					State:      pb.StoredInfoTypeState_READY,
				}
			}
			for _, path := range paths {
				switch path {
				case "config":
					updated.CurrentVersion.Config = proto.Clone(req.GetConfig()).(*pb.StoredInfoTypeConfig)
				default:
					if err := fields.UpdateByFieldMask(updated.CurrentVersion.Config, req.GetConfig(), []string{path}); err != nil {
						return nil, err
					}
				}
			}
		}
	}

	populateDefaultsForStoredInfoType(updated)

	if err := s.storage.Update(ctx, fqn, updated); err != nil {
		return nil, err
	}

	return updated, nil
}

func (s *dlpServiceServer) DeleteStoredInfoType(ctx context.Context, req *pb.DeleteStoredInfoTypeRequest) (*emptypb.Empty, error) {
	name, err := s.parseStoredInfoTypeName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	existing := &pb.StoredInfoType{}
	if err := s.storage.Get(ctx, fqn, existing); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Unknown storedInfoType %q.", fqn)
		}
		return nil, err
	}

	if err := s.storage.Delete(ctx, fqn, existing); err != nil {
		return nil, err
	}

	return &emptypb.Empty{}, nil
}

func (s *dlpServiceServer) ListStoredInfoTypes(ctx context.Context, req *pb.ListStoredInfoTypesRequest) (*pb.ListStoredInfoTypesResponse, error) {
	parent, err := s.parseParent(req.GetParent())
	if err != nil {
		return nil, err
	}

	response := &pb.ListStoredInfoTypesResponse{}
	findPrefix := parent.String() + "/storedInfoTypes/"

	kind := (&pb.StoredInfoType{}).ProtoReflect().Descriptor()
	if err := s.storage.List(ctx, kind, storage.ListOptions{
		Prefix: findPrefix,
	}, func(obj proto.Message) error {
		storedInfoType := obj.(*pb.StoredInfoType)
		populateDefaultsForStoredInfoType(storedInfoType)
		response.StoredInfoTypes = append(response.StoredInfoTypes, storedInfoType)
		return nil
	}); err != nil {
		return nil, err
	}

	return response, nil
}

func populateDefaultsForStoredInfoType(obj *pb.StoredInfoType) {
}

func generateDeterministicStoredInfoTypeID(parent, configStr string) string {
	h := sha256.New()
	h.Write([]byte(parent))
	h.Write([]byte(configStr))
	sum := h.Sum(nil)
	val := binary.BigEndian.Uint64(sum[:8])
	return fmt.Sprintf("%d", (val%900000000000000000)+100000000000000000)
}
