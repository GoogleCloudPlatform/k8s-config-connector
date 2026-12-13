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
// proto.service: google.cloud.translation.v3.TranslationService
// proto.message: google.cloud.translation.v3.Glossary

package mocktranslate

import (
	"context"
	"fmt"
	"time"

	"google.golang.org/genproto/googleapis/longrunning"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "cloud.google.com/go/translate/apiv3/translatepb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
)

func (s *translationServiceServer) CreateGlossary(ctx context.Context, req *pb.CreateGlossaryRequest) (*longrunning.Operation, error) {
	parent, err := s.parseParent(req.GetParent())
	if err != nil {
		return nil, err
	}

	reqGlossary := req.GetGlossary()
	if reqGlossary == nil {
		return nil, status.Errorf(codes.InvalidArgument, "glossary is required")
	}

	name, err := s.parseGlossaryName(reqGlossary.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.StorageKey()

	now := time.Now()

	obj := proto.Clone(reqGlossary).(*pb.Glossary)
	// Canonical name format uses project number
	obj.Name = fmt.Sprintf("projects/%d/locations/%s/glossaries/%s", parent.Project.Number, parent.Location, name.GlossaryID)
	// Real GCP defaults displayName to glossary ID on create
	obj.DisplayName = name.GlossaryID
	obj.EntryCount = 3
	obj.SubmitTime = timestamppb.New(now)
	obj.EndTime = timestamppb.New(now)

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	prefix := fmt.Sprintf("projects/%d/locations/%s", parent.Project.Number, parent.Location)
	metadata := &pb.CreateGlossaryMetadata{
		Name:       obj.Name,
		State:      pb.CreateGlossaryMetadata_RUNNING,
		SubmitTime: timestamppb.New(now),
	}

	return s.operations.StartLRO(ctx, prefix, metadata, func() (proto.Message, error) {
		metadata.State = pb.CreateGlossaryMetadata_SUCCEEDED
		return obj, nil
	})
}

func (s *translationServiceServer) GetGlossary(ctx context.Context, req *pb.GetGlossaryRequest) (*pb.Glossary, error) {
	name, err := s.parseGlossaryName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.StorageKey()

	obj := &pb.Glossary{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Glossary not found.")
		}
		return nil, err
	}

	result := proto.Clone(obj).(*pb.Glossary)
	result.Name = fmt.Sprintf("projects/%d/locations/%s/glossaries/%s", name.Project.Number, name.Location, name.GlossaryID)
	return result, nil
}

func (s *translationServiceServer) UpdateGlossary(ctx context.Context, req *pb.UpdateGlossaryRequest) (*longrunning.Operation, error) {
	reqGlossary := req.GetGlossary()
	if reqGlossary == nil {
		return nil, status.Errorf(codes.InvalidArgument, "glossary is required")
	}

	name, err := s.parseGlossaryName(reqGlossary.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.StorageKey()

	obj := &pb.Glossary{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Glossary not found.")
		}
		return nil, err
	}

	for _, path := range req.GetUpdateMask().GetPaths() {
		switch path {
		case "display_name", "displayName":
			obj.DisplayName = reqGlossary.GetDisplayName()
		case "input_config", "inputConfig":
			obj.InputConfig = reqGlossary.GetInputConfig()
		default:
			return nil, status.Errorf(codes.InvalidArgument, "field %q is not updatable", path)
		}
	}

	now := time.Now()
	obj.EndTime = timestamppb.New(now)

	if err := s.storage.Update(ctx, fqn, obj); err != nil {
		return nil, err
	}

	prefix := fmt.Sprintf("projects/%d/locations/%s", name.Project.Number, name.Location)
	metadata := &pb.UpdateGlossaryMetadata{
		State:      pb.UpdateGlossaryMetadata_SUCCEEDED,
		SubmitTime: timestamppb.New(now),
	}

	return s.operations.DoneLROWithMetadata(ctx, prefix, metadata, obj)
}

func (s *translationServiceServer) DeleteGlossary(ctx context.Context, req *pb.DeleteGlossaryRequest) (*longrunning.Operation, error) {
	name, err := s.parseGlossaryName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.StorageKey()

	obj := &pb.Glossary{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Glossary not found.")
		}
		return nil, err
	}

	if err := s.storage.Delete(ctx, fqn, obj); err != nil {
		return nil, err
	}

	now := time.Now()
	prefix := fmt.Sprintf("projects/%d/locations/%s", name.Project.Number, name.Location)
	metadata := &pb.DeleteGlossaryMetadata{
		Name:       fmt.Sprintf("projects/%d/locations/%s/glossaries/%s", name.Project.Number, name.Location, name.GlossaryID),
		State:      pb.DeleteGlossaryMetadata_SUCCEEDED,
		SubmitTime: timestamppb.New(now),
	}

	return s.operations.StartLRO(ctx, prefix, metadata, func() (proto.Message, error) {
		return &pb.DeleteGlossaryResponse{
			Name:       fmt.Sprintf("projects/%d/locations/%s/glossaries/%s", name.Project.Number, name.Location, name.GlossaryID),
			SubmitTime: timestamppb.New(now),
			EndTime:    timestamppb.New(now),
		}, nil
	})
}

func (s *translationServiceServer) ListGlossaries(ctx context.Context, req *pb.ListGlossariesRequest) (*pb.ListGlossariesResponse, error) {
	parent, err := s.parseParent(req.GetParent())
	if err != nil {
		return nil, err
	}

	prefix := fmt.Sprintf("projects/%d/locations/%s/glossaries/", parent.Project.Number, parent.Location)
	var glossaries []*pb.Glossary
	if err := s.storage.List(ctx, (&pb.Glossary{}).ProtoReflect().Descriptor(), storage.ListOptions{Prefix: prefix}, func(obj proto.Message) error {
		g := proto.Clone(obj).(*pb.Glossary)
		glossaries = append(glossaries, g)
		return nil
	}); err != nil {
		return nil, err
	}

	return &pb.ListGlossariesResponse{
		Glossaries: glossaries,
	}, nil
}
