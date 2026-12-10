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

package apphub

import (
	pb "cloud.google.com/go/apphub/apiv1/apphubpb"
	krmapphubv1alpha1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/apphub/v1alpha1"
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
)

func AppHubBoundarySpec_v1alpha1_FromProto(mapCtx *direct.MapContext, in *pb.Boundary) *krmapphubv1alpha1.AppHubBoundarySpec {
	if in == nil {
		return nil
	}
	out := &krmapphubv1alpha1.AppHubBoundarySpec{}
	if in.GetCrmNode() != "" {
		out.CrmNodeRef = &refsv1beta1.ProjectRef{External: in.GetCrmNode()}
	}
	return out
}

func AppHubBoundarySpec_v1alpha1_ToProto(mapCtx *direct.MapContext, in *krmapphubv1alpha1.AppHubBoundarySpec) *pb.Boundary {
	if in == nil {
		return nil
	}
	out := &pb.Boundary{}
	if in.CrmNodeRef != nil && in.CrmNodeRef.External != "" {
		out.Scope = &pb.Boundary_CrmNode{CrmNode: in.CrmNodeRef.External}
	}
	return out
}
