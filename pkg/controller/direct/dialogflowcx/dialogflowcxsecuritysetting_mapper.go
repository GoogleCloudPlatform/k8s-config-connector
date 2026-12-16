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

package dialogflowcx

import (
	pb "cloud.google.com/go/dialogflow/cx/apiv3/cxpb"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/dialogflowcx/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
)

func DialogflowCXSecuritySettingSpec_FromProto(mapCtx *direct.MapContext, in *pb.SecuritySettings) *krm.DialogflowCXSecuritySettingSpec {
	if in == nil {
		return nil
	}
	out := &krm.DialogflowCXSecuritySettingSpec{}
	out.DisplayName = direct.LazyPtr(in.GetDisplayName())
	out.RedactionStrategy = direct.Enum_FromProto(mapCtx, in.GetRedactionStrategy())
	out.RedactionScope = direct.Enum_FromProto(mapCtx, in.GetRedactionScope())
	out.InspectTemplate = direct.LazyPtr(in.GetInspectTemplate())
	out.DeidentifyTemplate = direct.LazyPtr(in.GetDeidentifyTemplate())
	if in.DataRetention != nil {
		switch v := in.DataRetention.(type) {
		case *pb.SecuritySettings_RetentionWindowDays:
			out.RetentionWindowDays = direct.LazyPtr(v.RetentionWindowDays)
		case *pb.SecuritySettings_RetentionStrategy_:
			out.RetentionStrategy = direct.Enum_FromProto(mapCtx, v.RetentionStrategy)
		}
	}
	out.PurgeDataTypes = direct.EnumSlice_FromProto(mapCtx, in.PurgeDataTypes)
	out.AudioExportSettings = SecuritySettings_AudioExportSettings_FromProto(mapCtx, in.GetAudioExportSettings())
	out.InsightsExportSettings = SecuritySettings_InsightsExportSettings_FromProto(mapCtx, in.GetInsightsExportSettings())
	return out
}

func DialogflowCXSecuritySettingSpec_ToProto(mapCtx *direct.MapContext, in *krm.DialogflowCXSecuritySettingSpec) *pb.SecuritySettings {
	if in == nil {
		return nil
	}
	out := &pb.SecuritySettings{}
	out.DisplayName = direct.ValueOf(in.DisplayName)
	out.RedactionStrategy = direct.Enum_ToProto[pb.SecuritySettings_RedactionStrategy](mapCtx, in.RedactionStrategy)
	out.RedactionScope = direct.Enum_ToProto[pb.SecuritySettings_RedactionScope](mapCtx, in.RedactionScope)
	out.InspectTemplate = direct.ValueOf(in.InspectTemplate)
	out.DeidentifyTemplate = direct.ValueOf(in.DeidentifyTemplate)
	if in.RetentionWindowDays != nil {
		out.DataRetention = &pb.SecuritySettings_RetentionWindowDays{
			RetentionWindowDays: direct.ValueOf(in.RetentionWindowDays),
		}
	} else if in.RetentionStrategy != nil {
		out.DataRetention = &pb.SecuritySettings_RetentionStrategy_{
			RetentionStrategy: direct.Enum_ToProto[pb.SecuritySettings_RetentionStrategy](mapCtx, in.RetentionStrategy),
		}
	}
	out.PurgeDataTypes = direct.EnumSlice_ToProto[pb.SecuritySettings_PurgeDataType](mapCtx, in.PurgeDataTypes)
	out.AudioExportSettings = SecuritySettings_AudioExportSettings_ToProto(mapCtx, in.AudioExportSettings)
	out.InsightsExportSettings = SecuritySettings_InsightsExportSettings_ToProto(mapCtx, in.InsightsExportSettings)
	return out
}
