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

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "cloud.google.com/go/contactcenterinsights/apiv1/contactcenterinsightspb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/fields"
)

func (s *MockService) defaultSettings(name *settingsName) *pb.Settings {
	now := timestamppb.Now()
	return &pb.Settings{
		Name:            name.String(),
		CreateTime:      now,
		UpdateTime:      now,
		LanguageCode:    "en-GB",
		ConversationTtl: &durationpb.Duration{Seconds: 86400},
		PubsubNotificationSettings: map[string]string{
			"create-conversation": fmt.Sprintf("projects/%s/topics/test-topic", name.Project.ID),
		},
		RedactionConfig: &pb.RedactionConfig{
			DeidentifyTemplate: fmt.Sprintf("projects/%s/deidentifyTemplates/dummy", name.Project.ID),
			InspectTemplate:    fmt.Sprintf("projects/%s/locations/%s/inspectTemplates/dummy", name.Project.ID, name.Location),
		},
		SpeechConfig: &pb.SpeechConfig{
			SpeechRecognizer: fmt.Sprintf("projects/%s/locations/%s/recognizers/dummy", name.Project.ID, name.Location),
		},
		AnalysisConfig: &pb.Settings_AnalysisConfig{
			RuntimeIntegrationAnalysisPercentage: 10,
			UploadConversationAnalysisPercentage: 20,
			AnnotatorSelector: &pb.AnnotatorSelector{
				RunInterruptionAnnotator:  true,
				RunSilenceAnnotator:       true,
				RunSentimentAnnotator:     true,
				RunEntityAnnotator:        true,
				RunIntentAnnotator:        true,
				RunSummarizationAnnotator: true,
				SummarizationConfig: &pb.AnnotatorSelector_SummarizationConfig{
					ModelSource: &pb.AnnotatorSelector_SummarizationConfig_SummarizationModel_{
						SummarizationModel: pb.AnnotatorSelector_SummarizationConfig_BASELINE_MODEL,
					},
				},
			},
		},
	}
}

func (s *ContactCenterInsightsServer) GetSettings(ctx context.Context, req *pb.GetSettingsRequest) (*pb.Settings, error) {
	name, err := s.parseSettingsName(req.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.Settings{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			obj = s.defaultSettings(name)
			if err := s.storage.Create(ctx, fqn, obj); err != nil {
				return nil, err
			}
			return obj, nil
		}
		return nil, err
	}

	return obj, nil
}

func (s *ContactCenterInsightsServer) UpdateSettings(ctx context.Context, req *pb.UpdateSettingsRequest) (*pb.Settings, error) {
	if req.GetSettings() == nil {
		return nil, status.Errorf(codes.InvalidArgument, "settings is required")
	}

	reqName := req.GetSettings().GetName()
	if reqName == "" {
		return nil, status.Errorf(codes.InvalidArgument, "name is required")
	}

	name, err := s.parseSettingsName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.Settings{}
	var exists bool
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			exists = false
			obj = s.defaultSettings(name)
		} else {
			return nil, err
		}
	} else {
		exists = true
	}

	if req.UpdateMask != nil && len(req.UpdateMask.Paths) > 0 {
		if err := fields.UpdateByFieldMask(obj, req.Settings, req.UpdateMask.Paths); err != nil {
			return nil, status.Errorf(codes.Internal, "failed to update CCInsightsSetting fields: %v", err)
		}
	} else {
		createTime := obj.CreateTime
		obj = proto.Clone(req.Settings).(*pb.Settings)
		if createTime != nil {
			obj.CreateTime = createTime
		}
	}

	obj.Name = fqn
	obj.UpdateTime = timestamppb.Now()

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
