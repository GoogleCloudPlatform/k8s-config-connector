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

package netapp

import (
	pb "cloud.google.com/go/netapp/apiv1/netapppb"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/netapp/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
)

func NetAppBackupSpec_FromProto(mapCtx *direct.MapContext, in *pb.Backup) *krm.NetAppBackupSpec {
	if in == nil {
		return nil
	}
	out := &krm.NetAppBackupSpec{}
	out.Description = direct.LazyPtr(in.GetDescription())
	if in.GetSourceVolume() != "" {
		out.SourceVolumeRef = &krm.NetAppVolumeRef{External: in.GetSourceVolume()}
	}
	if in.GetSourceSnapshot() != "" {
		out.SourceSnapshotRef = &krm.NetAppSnapshotRef{External: in.GetSourceSnapshot()}
	}
	out.Labels = in.Labels
	return out
}

func NetAppBackupSpec_ToProto(mapCtx *direct.MapContext, in *krm.NetAppBackupSpec) *pb.Backup {
	if in == nil {
		return nil
	}
	out := &pb.Backup{}
	out.Description = direct.ValueOf(in.Description)
	if in.SourceVolumeRef != nil {
		out.SourceVolume = in.SourceVolumeRef.External
	}
	if in.SourceSnapshotRef != nil {
		out.SourceSnapshot = direct.LazyPtr(in.SourceSnapshotRef.External)
	}
	out.Labels = in.Labels
	return out
}
