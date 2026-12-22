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

package dlp

import (
	pb "cloud.google.com/go/dlp/apiv2/dlppb"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/dlp/v1alpha1"
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func SecretManagerCredential_FromProto(mapCtx *direct.MapContext, in *pb.SecretManagerCredential) *krm.SecretManagerCredential {
	if in == nil {
		return nil
	}
	out := &krm.SecretManagerCredential{}
	out.Username = direct.LazyPtr(in.GetUsername())
	if in.GetPasswordSecretVersionName() != "" {
		out.SecretRef = &refsv1beta1.SecretManagerSecretVersionRef{External: in.GetPasswordSecretVersionName()}
	}
	return out
}

func SecretManagerCredential_ToProto(mapCtx *direct.MapContext, in *krm.SecretManagerCredential) *pb.SecretManagerCredential {
	if in == nil {
		return nil
	}
	out := &pb.SecretManagerCredential{}
	out.Username = direct.ValueOf(in.Username)
	if in.SecretRef != nil {
		out.PasswordSecretVersionName = in.SecretRef.External
	}
	return out
}

func Empty_FromProto(mapCtx *direct.MapContext, in *emptypb.Empty) *krm.Empty {
	if in == nil {
		return nil
	}
	return &krm.Empty{}
}

func Empty_ToProto(mapCtx *direct.MapContext, in *krm.Empty) *emptypb.Empty {
	if in == nil {
		return nil
	}
	return &emptypb.Empty{}
}

func string_FromProto(mapCtx *direct.MapContext, in *timestamppb.Timestamp) *string {
	return direct.StringTimestamp_FromProto(mapCtx, in)
}

func string_ToProto(mapCtx *direct.MapContext, in *string) *timestamppb.Timestamp {
	return direct.StringTimestamp_ToProto(mapCtx, in)
}

func DiscoveryConfig_OrgConfig_FromProto(mapCtx *direct.MapContext, in *pb.DiscoveryConfig_OrgConfig) *krm.DiscoveryConfig_OrgConfig {
	if in == nil {
		return nil
	}
	out := &krm.DiscoveryConfig_OrgConfig{}
	out.Location = DiscoveryStartingLocation_FromProto(mapCtx, in.GetLocation())
	if in.GetProjectId() != "" {
		out.ProjectRef = &refsv1beta1.ProjectRef{External: in.GetProjectId()}
	}
	return out
}

func DiscoveryConfig_OrgConfig_ToProto(mapCtx *direct.MapContext, in *krm.DiscoveryConfig_OrgConfig) *pb.DiscoveryConfig_OrgConfig {
	if in == nil {
		return nil
	}
	out := &pb.DiscoveryConfig_OrgConfig{}
	out.Location = DiscoveryStartingLocation_ToProto(mapCtx, in.Location)
	if in.ProjectRef != nil {
		out.ProjectId = in.ProjectRef.External
	}
	return out
}

func SecretManagerCredential_v1alpha1_FromProto(mapCtx *direct.MapContext, in *pb.SecretManagerCredential) *krm.SecretManagerCredential {
	return SecretManagerCredential_FromProto(mapCtx, in)
}

func SecretManagerCredential_v1alpha1_ToProto(mapCtx *direct.MapContext, in *krm.SecretManagerCredential) *pb.SecretManagerCredential {
	return SecretManagerCredential_ToProto(mapCtx, in)
}

func DiscoveryConfig_OrgConfig_v1alpha1_FromProto(mapCtx *direct.MapContext, in *pb.DiscoveryConfig_OrgConfig) *krm.DiscoveryConfig_OrgConfig {
	return DiscoveryConfig_OrgConfig_FromProto(mapCtx, in)
}

func DiscoveryConfig_OrgConfig_v1alpha1_ToProto(mapCtx *direct.MapContext, in *krm.DiscoveryConfig_OrgConfig) *pb.DiscoveryConfig_OrgConfig {
	return DiscoveryConfig_OrgConfig_ToProto(mapCtx, in)
}

var (
	DLPConnectionSpec_FromProto          = DLPConnectionSpec_v1alpha1_FromProto
	DLPConnectionSpec_ToProto            = DLPConnectionSpec_v1alpha1_ToProto
	DLPConnectionObservedState_FromProto = DLPConnectionObservedState_v1alpha1_FromProto
	DLPConnectionObservedState_ToProto   = DLPConnectionObservedState_v1alpha1_ToProto

	DLPContentPolicySpec_FromProto          = DLPContentPolicySpec_v1alpha1_FromProto
	DLPContentPolicySpec_ToProto            = DLPContentPolicySpec_v1alpha1_ToProto
	DLPContentPolicyObservedState_FromProto = DLPContentPolicyObservedState_v1alpha1_FromProto
	DLPContentPolicyObservedState_ToProto   = DLPContentPolicyObservedState_v1alpha1_ToProto

	DLPDiscoveryConfigSpec_FromProto          = DLPDiscoveryConfigSpec_v1alpha1_FromProto
	DLPDiscoveryConfigSpec_ToProto            = DLPDiscoveryConfigSpec_v1alpha1_ToProto
	DLPDiscoveryConfigObservedState_FromProto = DLPDiscoveryConfigObservedState_v1alpha1_FromProto
	DLPDiscoveryConfigObservedState_ToProto   = DLPDiscoveryConfigObservedState_v1alpha1_ToProto

	DLPJobSpec_FromProto          = DLPJobSpec_v1alpha1_FromProto
	DLPJobSpec_ToProto            = DLPJobSpec_v1alpha1_ToProto
	DLPJobObservedState_FromProto = DLPJobObservedState_v1alpha1_FromProto
	DLPJobObservedState_ToProto   = DLPJobObservedState_v1alpha1_ToProto

	DiscoveryStartingLocation_FromProto = DiscoveryStartingLocation_v1alpha1_FromProto
	DiscoveryStartingLocation_ToProto   = DiscoveryStartingLocation_v1alpha1_ToProto

	InspectJobConfig_ToProto      = InspectJobConfig_v1alpha1_ToProto
	RiskAnalysisJobConfig_ToProto = RiskAnalysisJobConfig_v1alpha1_ToProto

	Empty_v1alpha1_FromProto  = Empty_FromProto
	Empty_v1alpha1_ToProto    = Empty_ToProto
	string_v1alpha1_FromProto = string_FromProto
	string_v1alpha1_ToProto   = string_ToProto
)
