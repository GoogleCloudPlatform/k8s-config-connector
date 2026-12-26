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

package iam

import (
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/iam/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	pb "google.golang.org/genproto/googleapis/iam/v1beta"
)

func IAMWorkloadIdentityPoolSpec_FromProto(mapCtx *direct.MapContext, in *pb.WorkloadIdentityPool) *krm.IAMWorkloadIdentityPoolSpec {
	return IAMWorkloadIdentityPoolSpec_v1beta1_FromProto(mapCtx, in)
}

func IAMWorkloadIdentityPoolSpec_ToProto(mapCtx *direct.MapContext, in *krm.IAMWorkloadIdentityPoolSpec) *pb.WorkloadIdentityPool {
	return IAMWorkloadIdentityPoolSpec_v1beta1_ToProto(mapCtx, in)
}

func IAMWorkloadIdentityPoolStatus_FromProto(mapCtx *direct.MapContext, in *pb.WorkloadIdentityPool) *krm.IAMWorkloadIdentityPoolStatus {
	if in == nil {
		return nil
	}
	out := &krm.IAMWorkloadIdentityPoolStatus{}
	out.State = direct.Enum_FromProto(mapCtx, in.GetState())
	return out
}

func IAMWorkloadIdentityPoolStatus_ToProto(mapCtx *direct.MapContext, in *krm.IAMWorkloadIdentityPoolStatus) *pb.WorkloadIdentityPool {
	if in == nil {
		return nil
	}
	out := &pb.WorkloadIdentityPool{}
	out.State = direct.Enum_ToProto[pb.WorkloadIdentityPool_State](mapCtx, in.State)
	return out
}
