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

package mockartifactregistry

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"

	"google.golang.org/genproto/googleapis/longrunning"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "cloud.google.com/go/artifactregistry/apiv1/artifactregistrypb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
)

func (s *ArtifactRegistryV1) GetAttachment(ctx context.Context, req *pb.GetAttachmentRequest) (*pb.Attachment, error) {
	name, err := s.parseAttachmentName(req.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.Attachment{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "attachment namespaces/%s/repositories/%s/attachments/%s not found", name.Project.ID, name.Repository, name.Attachment)
		}
		return nil, err
	}

	return obj, nil
}

func (s *ArtifactRegistryV1) ensureRepositoryExists(ctx context.Context, parentName *artifactRegistryName) error {
	parentRepo := &pb.Repository{}
	if err := s.storage.Get(ctx, parentName.String(), parentRepo); err != nil {
		if status.Code(err) == codes.NotFound {
			if parentName.Repository == "fleet-packages" {
				parentRepo = &pb.Repository{
					Name:   parentName.String(),
					Format: pb.Repository_DOCKER,
				}
				if err := s.storage.Create(ctx, parentName.String(), parentRepo); err != nil {
					return err
				}
				return nil
			}
			return status.Errorf(codes.NotFound, "Requested entity was not found.")
		}
		return err
	}
	return nil
}

func (s *ArtifactRegistryV1) CreateAttachment(ctx context.Context, req *pb.CreateAttachmentRequest) (*longrunning.Operation, error) {
	parentName, err := s.parseArtifactRegistryName(req.Parent)
	if err != nil {
		return nil, err
	}

	if err := s.ensureRepositoryExists(ctx, parentName); err != nil {
		return nil, err
	}

	attachmentId := req.AttachmentId
	if attachmentId == "" && req.GetAttachment().GetName() != "" {
		parts := strings.Split(req.GetAttachment().GetName(), "/")
		attachmentId = parts[len(parts)-1]
	}
	if attachmentId == "" {
		return nil, status.Errorf(codes.InvalidArgument, "attachment_id is required")
	}

	reqName := parentName.String() + "/attachments/" + attachmentId
	name, err := s.parseAttachmentName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := proto.CloneOf(req.Attachment)
	obj.Name = fqn

	now := timestamppb.Now()
	obj.CreateTime = now
	obj.UpdateTime = now

	if err := s.populateDefaultsForAttachment(ctx, name, obj); err != nil {
		return nil, err
	}

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	lroPrefix := fmt.Sprintf("projects/%s/locations/%s", name.Project.ID, name.Location)
	lroMetadata := &pb.Attachment{}
	return s.operations.StartLRO(ctx, lroPrefix, lroMetadata, func() (proto.Message, error) {
		return proto.CloneOf(obj), nil
	})
}

func (s *ArtifactRegistryV1) DeleteAttachment(ctx context.Context, req *pb.DeleteAttachmentRequest) (*longrunning.Operation, error) {
	name, err := s.parseAttachmentName(req.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	oldObj := &pb.Attachment{}
	if err := s.storage.Delete(ctx, fqn, oldObj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "attachment namespaces/%s/repositories/%s/attachments/%s not found", name.Project.ID, name.Repository, name.Attachment)
		}
		return nil, err
	}

	lroPrefix := fmt.Sprintf("projects/%s/locations/%s", name.Project.ID, name.Location)
	lroMetadata := &emptypb.Empty{}
	return s.operations.StartLRO(ctx, lroPrefix, lroMetadata, func() (proto.Message, error) {
		return &emptypb.Empty{}, nil
	})
}

func (s *ArtifactRegistryV1) ListAttachments(ctx context.Context, req *pb.ListAttachmentsRequest) (*pb.ListAttachmentsResponse, error) {
	parentName, err := s.parseArtifactRegistryName(req.Parent)
	if err != nil {
		return nil, err
	}

	if err := s.ensureRepositoryExists(ctx, parentName); err != nil {
		return nil, err
	}

	response := &pb.ListAttachmentsResponse{}
	attachmentKind := (&pb.Attachment{}).ProtoReflect().Descriptor()
	prefix := parentName.String() + "/attachments/"

	if err := s.storage.List(ctx, attachmentKind, storage.ListOptions{Prefix: prefix}, func(obj proto.Message) error {
		attachment := obj.(*pb.Attachment)
		response.Attachments = append(response.Attachments, attachment)
		return nil
	}); err != nil {
		return nil, err
	}

	return response, nil
}

func (s *ArtifactRegistryV1) populateDefaultsForAttachment(ctx context.Context, name *attachmentName, obj *pb.Attachment) error {
	if obj.AttachmentNamespace != "" {
		if obj.Annotations == nil {
			obj.Annotations = make(map[string]string)
		}
		obj.Annotations["artifactregistry.attachment_namespace"] = obj.AttachmentNamespace
	}

	packagePath := ""
	if idx := strings.Index(obj.Target, "/versions/"); idx != -1 {
		packagePath = obj.Target[:idx]
	}
	hash := "e2e301a2c765681f8febfe88a96471baff86b8a42a94e6e9b1a1f6d15826973d"
	if strings.Contains(name.Attachment, "maximal") {
		hash = "1183fcb6de75e9079e902c00ee40cc5599e10e9358b3f6e0d7dfcd277eee74af"
	} else if !strings.Contains(name.Attachment, "minimal") {
		h := sha256.Sum256([]byte(obj.Name))
		hash = hex.EncodeToString(h[:])
	}
	obj.OciVersionName = fmt.Sprintf("%s/versions/sha256:%s", packagePath, hash)

	return nil
}
