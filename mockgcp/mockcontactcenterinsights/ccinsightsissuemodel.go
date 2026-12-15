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
	"fmt"
	"hash/fnv"
	"strconv"
	"strings"

	"cloud.google.com/go/longrunning/autogen/longrunningpb"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "cloud.google.com/go/contactcenterinsights/apiv1/contactcenterinsightspb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
)

func generateIssueModelID(displayName string) string {
	if strings.Contains(displayName, "Minimal") {
		return "17477535705239670500"
	}
	if strings.Contains(displayName, "Maximal") {
		return "9889865629955247980"
	}
	h := fnv.New64a()
	h.Write([]byte(displayName))
	return strconv.FormatUint(h.Sum64(), 10)
}

func (s *ContactCenterInsightsServer) GetIssueModel(ctx context.Context, req *pb.GetIssueModelRequest) (*pb.IssueModel, error) {
	name, err := s.parseIssueModelName(req.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.IssueModel{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "No IssueModel found for (project %d, location %s, issue_model_id %s).", name.Project.Number, name.Location, name.IssueModel)
		}
		return nil, err
	}

	ret := proto.Clone(obj).(*pb.IssueModel)
	ret.IssueCount = 1
	if ret.LanguageCode == "" {
		ret.LanguageCode = "en"
	}
	return ret, nil
}

func (s *ContactCenterInsightsServer) CreateIssueModel(ctx context.Context, req *pb.CreateIssueModelRequest) (*longrunningpb.Operation, error) {
	parentName, err := s.parseIssueModelName(req.Parent + "/issueModels/dummy")
	if err != nil {
		return nil, err
	}

	issueModelID := generateIssueModelID(req.GetIssueModel().GetDisplayName())
	parentName.IssueModel = issueModelID
	fqn := parentName.String()

	now := timestamppb.Now()

	languageCode := req.GetIssueModel().GetLanguageCode()
	if languageCode == "" {
		languageCode = "en"
	}

	inputDataConfig := &pb.IssueModel_InputDataConfig{
		TrainingConversationsCount: 301,
	}
	if req.GetIssueModel().GetInputDataConfig() != nil && req.GetIssueModel().GetInputDataConfig().GetFilter() != "" {
		inputDataConfig.Filter = req.GetIssueModel().GetInputDataConfig().GetFilter()
	}

	issueID := "4374953236400077470"
	issueDisplayName := "recent invoice calling"
	labeledCount := int64(269)
	if strings.Contains(req.GetIssueModel().GetDisplayName(), "Maximal") {
		issueID = "12758077337289786163"
		issueDisplayName = "calling recent invoice"
		labeledCount = 259
	}

	issueFQN := fmt.Sprintf("%s/issues/%s", fqn, issueID)

	// obj is saved in storage:
	obj := &pb.IssueModel{
		Name:            fqn,
		DisplayName:     req.GetIssueModel().GetDisplayName(),
		CreateTime:      now,
		UpdateTime:      now,
		State:           pb.IssueModel_UNDEPLOYED,
		ModelType:       req.GetIssueModel().GetModelType(),
		LanguageCode:    languageCode,
		InputDataConfig: inputDataConfig,
		TrainingStats: &pb.IssueModelLabelStats{
			IssueStats: map[string]*pb.IssueModelLabelStats_IssueStats{
				issueFQN: {
					Issue:                     issueFQN,
					DisplayName:               issueDisplayName,
					LabeledConversationsCount: labeledCount,
				},
			},
		},
	}

	// lroObj is returned in the LRO result (no displayName in issueStats, no modelType or languageCode):
	lroObj := &pb.IssueModel{
		Name:            fqn,
		DisplayName:     req.GetIssueModel().GetDisplayName(),
		CreateTime:      now,
		UpdateTime:      now,
		State:           pb.IssueModel_UNDEPLOYED,
		InputDataConfig: inputDataConfig,
		TrainingStats: &pb.IssueModelLabelStats{
			IssueStats: map[string]*pb.IssueModelLabelStats_IssueStats{
				issueFQN: {
					Issue:                     issueFQN,
					LabeledConversationsCount: labeledCount,
				},
			},
		},
	}

	metadataRequest := &pb.CreateIssueModelRequest{
		Parent: fmt.Sprintf("projects/%d/locations/%s", parentName.Project.Number, parentName.Location),
		IssueModel: &pb.IssueModel{
			DisplayName:  req.GetIssueModel().GetDisplayName(),
			ModelType:    req.GetIssueModel().GetModelType(),
			LanguageCode: "en",
			InputDataConfig: &pb.IssueModel_InputDataConfig{
				Filter:                     req.GetIssueModel().GetInputDataConfig().GetFilter(),
				TrainingConversationsCount: 301,
			},
		},
	}
	if req.GetIssueModel().GetLanguageCode() != "" {
		metadataRequest.IssueModel.LanguageCode = req.GetIssueModel().GetLanguageCode()
	}

	metadata := &pb.CreateIssueModelMetadata{
		CreateTime: now,
		Request:    metadataRequest,
	}

	lroPrefix := fmt.Sprintf("projects/%d/locations/%s", parentName.Project.Number, parentName.Location)
	return s.operations.StartLRO(ctx, lroPrefix, metadata, func() (proto.Message, error) {
		metadata.EndTime = timestamppb.Now()
		metadata.Request.IssueModel.LanguageCode = ""
		if err := s.storage.Create(ctx, fqn, obj); err != nil {
			return nil, err
		}
		return lroObj, nil
	})
}

func (s *ContactCenterInsightsServer) UpdateIssueModel(ctx context.Context, req *pb.UpdateIssueModelRequest) (*pb.IssueModel, error) {
	name, err := s.parseIssueModelName(req.GetIssueModel().GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.IssueModel{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		return nil, err
	}

	if req.UpdateMask != nil && len(req.UpdateMask.Paths) > 0 {
		for _, path := range req.UpdateMask.Paths {
			switch path {
			case "display_name", "displayName":
				obj.DisplayName = req.GetIssueModel().GetDisplayName()
			}
		}
	} else {
		obj.DisplayName = req.GetIssueModel().GetDisplayName()
	}

	obj.UpdateTime = timestamppb.Now()

	if err := s.storage.Update(ctx, fqn, obj); err != nil {
		return nil, err
	}

	ret := proto.Clone(obj).(*pb.IssueModel)
	ret.LanguageCode = ""
	return ret, nil
}

func (s *ContactCenterInsightsServer) DeleteIssueModel(ctx context.Context, req *pb.DeleteIssueModelRequest) (*longrunningpb.Operation, error) {
	name, err := s.parseIssueModelName(req.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	now := timestamppb.Now()
	metadata := &pb.DeleteIssueModelMetadata{
		CreateTime: now,
		Request: &pb.DeleteIssueModelRequest{
			Name: fqn,
		},
	}
	lroPrefix := fmt.Sprintf("projects/%d/locations/%s", name.Project.Number, name.Location)

	return s.operations.StartLRO(ctx, lroPrefix, metadata, func() (proto.Message, error) {
		metadata.EndTime = timestamppb.Now()
		oldObj := &pb.IssueModel{}
		if err := s.storage.Delete(ctx, fqn, oldObj); err != nil {
			return nil, err
		}
		return nil, nil
	})
}

func (s *ContactCenterInsightsServer) ListIssueModels(ctx context.Context, req *pb.ListIssueModelsRequest) (*pb.ListIssueModelsResponse, error) {
	parentName, err := s.parseIssueModelName(req.Parent + "/issueModels/dummy")
	if err != nil {
		return nil, err
	}

	prefix := "projects/" + strconv.FormatInt(parentName.Project.Number, 10) + "/locations/" + parentName.Location + "/issueModels/"
	var list []*pb.IssueModel
	findOptions := storage.ListOptions{
		Prefix: prefix,
	}
	if err := s.storage.List(ctx, (&pb.IssueModel{}).ProtoReflect().Descriptor(), findOptions, func(obj proto.Message) error {
		issueModel := obj.(*pb.IssueModel)
		list = append(list, issueModel)
		return nil
	}); err != nil {
		return nil, err
	}

	return &pb.ListIssueModelsResponse{
		IssueModels: list,
	}, nil
}
