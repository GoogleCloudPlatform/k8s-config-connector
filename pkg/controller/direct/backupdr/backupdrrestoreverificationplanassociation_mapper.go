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

package backupdr

import (
	pb "cloud.google.com/go/backupdr/apiv1/backupdrpb"
	krmbackupdrv1alpha1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/backupdr/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
)

func BackupDRRestoreVerificationPlanAssociationSpec_v1alpha1_ToProto(mapCtx *direct.MapContext, in *krmbackupdrv1alpha1.BackupDRRestoreVerificationPlanAssociationSpec) *pb.RestoreVerificationPlanAssociation {
	if in == nil {
		return nil
	}
	out := &pb.RestoreVerificationPlanAssociation{}
	out.Description = direct.ValueOf(in.Description)
	out.ResourceType = direct.ValueOf(in.ResourceType)
	if in.RestoreTemplateRef != nil {
		out.Association = &pb.RestoreVerificationPlanAssociation_RestoreTemplate{
			RestoreTemplate: in.RestoreTemplateRef.External,
		}
	}
	out.Labels = in.Labels
	return out
}
