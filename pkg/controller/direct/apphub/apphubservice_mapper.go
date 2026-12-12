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
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
)

func AppHubServiceSpec_v1alpha1_FromProto(mapCtx *direct.MapContext, in *pb.Service) *krmapphubv1alpha1.AppHubServiceSpec {
	if in == nil {
		return nil
	}
	out := &krmapphubv1alpha1.AppHubServiceSpec{}
	out.DisplayName = direct.LazyPtr(in.GetDisplayName())
	out.Description = direct.LazyPtr(in.GetDescription())
	out.Attributes = Attributes_v1alpha1_FromProto(mapCtx, in.GetAttributes())
	if in.GetDiscoveredService() != "" {
		out.DiscoveredService = &krmapphubv1alpha1.DiscoveredServiceRef{External: in.GetDiscoveredService()}
	}
	return out
}

func AppHubServiceSpec_v1alpha1_ToProto(mapCtx *direct.MapContext, in *krmapphubv1alpha1.AppHubServiceSpec) *pb.Service {
	if in == nil {
		return nil
	}
	out := &pb.Service{}
	out.DisplayName = direct.ValueOf(in.DisplayName)
	out.Description = direct.ValueOf(in.Description)
	out.Attributes = Attributes_v1alpha1_ToProto(mapCtx, in.Attributes)
	if in.DiscoveredService != nil {
		out.DiscoveredService = in.DiscoveredService.External
	}
	return out
}
