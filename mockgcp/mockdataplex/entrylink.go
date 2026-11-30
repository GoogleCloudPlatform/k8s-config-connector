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
// proto.service: google.cloud.dataplex.v1.CatalogService
// proto.message: google.cloud.dataplex.v1.EntryLink

package mockdataplex

import (
	"context"
	"fmt"
	"strings"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"

	// Note: we use the "real" proto (not mockgcp), because the client uses GRPC.
	pb "cloud.google.com/go/dataplex/apiv1/dataplexpb"
)

func (s *CatalogService) GetEntryLink(ctx context.Context, req *pb.GetEntryLinkRequest) (*pb.EntryLink, error) {
	name, err := s.parseEntryLinkName(req.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.EntryLink{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "EntryLink `%s` does not exist.", name)
		}
		return nil, err
	}

	clone := proto.Clone(obj).(*pb.EntryLink)
	if clone.EntryLinkType != "" {
		clone.EntryLinkType = s.formatProjectNumberInLink(clone.EntryLinkType)
	}
	for _, ref := range clone.EntryReferences {
		if ref.Name != "" {
			ref.Name = s.formatProjectNumberInLink(ref.Name)
		}
	}

	return clone, nil
}

func (s *CatalogService) CreateEntryLink(ctx context.Context, req *pb.CreateEntryLinkRequest) (*pb.EntryLink, error) {
	reqName := fmt.Sprintf("%s/entryLinks/%s", req.GetParent(), req.GetEntryLinkId())
	name, err := s.parseEntryLinkName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	now := time.Now()

	obj := proto.Clone(req.GetEntryLink()).(*pb.EntryLink)
	obj.Name = fqn
	obj.CreateTime = timestamppb.New(now)
	obj.UpdateTime = timestamppb.New(now)

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	return obj, nil
}

func (s *CatalogService) UpdateEntryLink(ctx context.Context, req *pb.UpdateEntryLinkRequest) (*pb.EntryLink, error) {
	name, err := s.parseEntryLinkName(req.GetEntryLink().GetName())
	if err != nil {
		return nil, err
	}
	fqn := name.String()
	now := time.Now()

	obj := &pb.EntryLink{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "EntryLink `%s` does not exist.", name)
		}
		return nil, err
	}

	proto.Merge(obj, req.GetEntryLink())
	obj.UpdateTime = timestamppb.New(now)

	if err := s.storage.Update(ctx, fqn, obj); err != nil {
		return nil, err
	}

	clone := proto.Clone(obj).(*pb.EntryLink)
	if clone.EntryLinkType != "" {
		clone.EntryLinkType = s.formatProjectNumberInLink(clone.EntryLinkType)
	}
	for _, ref := range clone.EntryReferences {
		if ref.Name != "" {
			ref.Name = s.formatProjectNumberInLink(ref.Name)
		}
	}

	return clone, nil
}

func (s *CatalogService) DeleteEntryLink(ctx context.Context, req *pb.DeleteEntryLinkRequest) (*pb.EntryLink, error) {
	name, err := s.parseEntryLinkName(req.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	deleted := &pb.EntryLink{}
	if err := s.storage.Delete(ctx, fqn, deleted); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "EntryLink `%s` does not exist.", name)
		}
		return nil, err
	}

	if deleted.EntryLinkType != "" {
		deleted.EntryLinkType = s.formatProjectNumberInLink(deleted.EntryLinkType)
	}
	for _, ref := range deleted.EntryReferences {
		if ref.Name != "" {
			ref.Name = s.formatProjectNumberInLink(ref.Name)
		}
	}

	return deleted, nil
}

type entryLinkName struct {
	Project      *projects.ProjectData
	Location     string
	EntryGroupID string
	EntryLinkID  string
}

func (n *entryLinkName) String() string {
	return fmt.Sprintf("projects/%s/locations/%s/entryGroups/%s/entryLinks/%s", n.Project.ID, n.Location, n.EntryGroupID, n.EntryLinkID)
}

// parseEntryLinkName parses a string into an entryLinkName.
// The expected form is `projects/*/locations/*/entryGroups/*/entryLinks/*`.
func (s *MockService) parseEntryLinkName(name string) (*entryLinkName, error) {
	tokens := strings.Split(name, "/")

	if len(tokens) == 8 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "entryGroups" && tokens[6] == "entryLinks" {
		project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
		if err != nil {
			return nil, err
		}

		return &entryLinkName{
			Project:      project,
			Location:     tokens[3],
			EntryGroupID: tokens[5],
			EntryLinkID:  tokens[7],
		}, nil
	}

	return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
}
