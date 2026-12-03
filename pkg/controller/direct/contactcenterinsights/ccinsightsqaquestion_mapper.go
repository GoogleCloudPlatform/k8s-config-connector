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

package contactcenterinsights

import (
	pb "cloud.google.com/go/contactcenterinsights/apiv1/contactcenterinsightspb"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/contactcenterinsights/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
)

func QaQuestion_AnswerChoice_FromProto(mapCtx *direct.MapContext, in *pb.QaQuestion_AnswerChoice) *krm.QaQuestion_AnswerChoice {
	if in == nil {
		return nil
	}
	out := &krm.QaQuestion_AnswerChoice{}
	out.Key = direct.LazyPtr(in.GetKey())
	out.Score = in.Score

	switch v := in.Value.(type) {
	case *pb.QaQuestion_AnswerChoice_BoolValue:
		out.BoolValue = &v.BoolValue
	case *pb.QaQuestion_AnswerChoice_StrValue:
		out.StrValue = direct.LazyPtr(v.StrValue)
	case *pb.QaQuestion_AnswerChoice_NumValue:
		out.NumValue = &v.NumValue
	case *pb.QaQuestion_AnswerChoice_NaValue:
		out.NaValue = &v.NaValue
	}
	return out
}

func QaQuestion_AnswerChoice_ToProto(mapCtx *direct.MapContext, in *krm.QaQuestion_AnswerChoice) *pb.QaQuestion_AnswerChoice {
	if in == nil {
		return nil
	}
	out := &pb.QaQuestion_AnswerChoice{}
	out.Key = direct.ValueOf(in.Key)
	out.Score = in.Score

	if in.BoolValue != nil {
		out.Value = &pb.QaQuestion_AnswerChoice_BoolValue{BoolValue: *in.BoolValue}
	} else if in.StrValue != nil {
		out.Value = &pb.QaQuestion_AnswerChoice_StrValue{StrValue: *in.StrValue}
	} else if in.NumValue != nil {
		out.Value = &pb.QaQuestion_AnswerChoice_NumValue{NumValue: *in.NumValue}
	} else if in.NaValue != nil {
		out.Value = &pb.QaQuestion_AnswerChoice_NaValue{NaValue: *in.NaValue}
	}
	return out
}
