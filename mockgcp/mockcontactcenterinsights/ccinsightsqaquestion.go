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

package mockcontactcenterinsights

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"strconv"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "cloud.google.com/go/contactcenterinsights/apiv1/contactcenterinsightspb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/fields"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
)

func (s *ContactCenterInsightsServer) GetQaQuestion(ctx context.Context, req *pb.GetQaQuestionRequest) (*pb.QaQuestion, error) {
	name, err := s.parseQaQuestionName(req.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.QaQuestion{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	return obj, nil
}

func (s *ContactCenterInsightsServer) CreateQaQuestion(ctx context.Context, req *pb.CreateQaQuestionRequest) (*pb.QaQuestion, error) {
	parentName, err := s.parseQaScorecardRevisionName(req.Parent)
	if err != nil {
		return nil, err
	}

	parentFQN := parentName.String()
	parentObj := &pb.QaScorecardRevision{}
	if err := s.storage.Get(ctx, parentFQN, parentObj); err != nil {
		return nil, err
	}

	// Contact Center Insights assigns a server-generated numeric ID to QA questions.
	idStr := generateQaQuestionID(parentName.QaScorecard, parentName.Revision, req.QaQuestion.GetQuestionBody())
	reqName := req.Parent + "/qaQuestions/" + idStr
	name, err := s.parseQaQuestionName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := proto.Clone(req.QaQuestion).(*pb.QaQuestion)
	obj.Name = fqn

	now := timestamppb.Now()
	obj.CreateTime = now
	obj.UpdateTime = now

	// Ensure tuningMetadata is non-nil in storage so subsequent GET/UPDATE return it
	stored := proto.Clone(obj).(*pb.QaQuestion)
	if stored.TuningMetadata == nil {
		stored.TuningMetadata = &pb.QaQuestion_TuningMetadata{}
	}

	if err := s.storage.Create(ctx, fqn, stored); err != nil {
		return nil, err
	}

	return obj, nil
}

func (s *ContactCenterInsightsServer) UpdateQaQuestion(ctx context.Context, req *pb.UpdateQaQuestionRequest) (*pb.QaQuestion, error) {
	reqName := req.GetQaQuestion().GetName()
	name, err := s.parseQaQuestionName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.QaQuestion{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	if req.UpdateMask != nil && len(req.UpdateMask.Paths) > 0 {
		if err := fields.UpdateByFieldMask(obj, req.QaQuestion, req.UpdateMask.Paths); err != nil {
			return nil, status.Errorf(codes.Internal, "failed to update CCInsightsQaQuestion fields: %v", err)
		}
	} else {
		obj = proto.Clone(req.QaQuestion).(*pb.QaQuestion)
	}

	obj.Name = fqn

	now := timestamppb.Now()
	obj.UpdateTime = now

	if obj.TuningMetadata == nil {
		obj.TuningMetadata = &pb.QaQuestion_TuningMetadata{}
	}

	if err := s.storage.Update(ctx, fqn, obj); err != nil {
		return nil, err
	}

	return obj, nil
}

func (s *ContactCenterInsightsServer) DeleteQaQuestion(ctx context.Context, req *pb.DeleteQaQuestionRequest) (*emptypb.Empty, error) {
	name, err := s.parseQaQuestionName(req.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.QaQuestion{}
	if err := s.storage.Delete(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	return &emptypb.Empty{}, nil
}

func (s *ContactCenterInsightsServer) ListQaQuestions(ctx context.Context, req *pb.ListQaQuestionsRequest) (*pb.ListQaQuestionsResponse, error) {
	parentName, err := s.parseQaScorecardRevisionName(req.Parent)
	if err != nil {
		return nil, err
	}

	parentFQN := parentName.String()
	prefix := parentFQN + "/qaQuestions/"
	var list []*pb.QaQuestion
	findOptions := storage.ListOptions{
		Prefix: prefix,
	}
	if err := s.storage.List(ctx, (&pb.QaQuestion{}).ProtoReflect().Descriptor(), findOptions, func(obj proto.Message) error {
		list = append(list, obj.(*pb.QaQuestion))
		return nil
	}); err != nil {
		return nil, err
	}

	return &pb.ListQaQuestionsResponse{QaQuestions: list}, nil
}

func generateQaQuestionID(scorecard, revision, questionBody string) string {
	h := sha256.Sum256([]byte(fmt.Sprintf("%s/%s/%s", scorecard, revision, questionBody)))
	val := binary.BigEndian.Uint64(h[:8])
	return strconv.FormatUint(val, 10)
}
