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

package compute

import (
	pb "cloud.google.com/go/compute/apiv1/computepb"
	krmcomputev1alpha1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/compute/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
)

func ComputeGlobalFrontendSettingObservedState_v1alpha1_FromProto(mapCtx *direct.MapContext, in *pb.GlobalFrontendSettings) *krmcomputev1alpha1.ComputeGlobalFrontendSettingObservedState {
	if in == nil {
		return nil
	}
	out := &krmcomputev1alpha1.ComputeGlobalFrontendSettingObservedState{}
	out.CreationTimestamp = in.CreationTimestamp
	out.Description = in.Description
	out.Etag = in.Etag
	out.ID = in.Id
	out.Kind = direct.LazyPtr("compute#globalFrontendSettings")
	out.SelfLink = in.SelfLink
	return out
}

func ComputeGlobalFrontendSettingObservedState_v1alpha1_ToProto(mapCtx *direct.MapContext, in *krmcomputev1alpha1.ComputeGlobalFrontendSettingObservedState) *pb.GlobalFrontendSettings {
	if in == nil {
		return nil
	}
	out := &pb.GlobalFrontendSettings{}
	out.CreationTimestamp = in.CreationTimestamp
	out.Description = in.Description
	out.Etag = in.Etag
	out.Id = in.ID
	out.SelfLink = in.SelfLink
	return out
}

func ComputeGlobalFrontendSettingSpec_v1alpha1_FromProto(mapCtx *direct.MapContext, in *pb.GlobalFrontendSettings) *krmcomputev1alpha1.ComputeGlobalFrontendSettingSpec {
	if in == nil {
		return nil
	}
	out := &krmcomputev1alpha1.ComputeGlobalFrontendSettingSpec{}
	out.BundleType = in.BundleType
	return out
}

func ComputeGlobalFrontendSettingSpec_v1alpha1_ToProto(mapCtx *direct.MapContext, in *krmcomputev1alpha1.ComputeGlobalFrontendSettingSpec) *pb.GlobalFrontendSettings {
	if in == nil {
		return nil
	}
	out := &pb.GlobalFrontendSettings{}
	out.BundleType = in.BundleType
	return out
}
