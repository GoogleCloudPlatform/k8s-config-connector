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

package run

import (
	pb "cloud.google.com/go/run/apiv2/runpb"
	krmbinaryauthorizationv1alpha1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/binaryauthorization/v1alpha1"
	krmrunv1alpha1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/run/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
)

func RunInstance_BinaryAuthorization_v1alpha1_FromProto(mapCtx *direct.MapContext, in *pb.BinaryAuthorization) *krmrunv1alpha1.RunInstance_BinaryAuthorization {
	if in == nil {
		return nil
	}
	out := &krmrunv1alpha1.RunInstance_BinaryAuthorization{}
	switch x := in.BinauthzMethod.(type) {
	case *pb.BinaryAuthorization_UseDefault:
		val := x.UseDefault
		out.UseDefault = &val
	case *pb.BinaryAuthorization_Policy:
		if x.Policy != "" {
			out.PolicyRef = &krmbinaryauthorizationv1alpha1.BinaryAuthorizationPlatformPolicyRef{External: x.Policy}
		}
	}
	out.BreakglassJustification = direct.LazyPtr(in.GetBreakglassJustification())
	return out
}

func RunInstance_BinaryAuthorization_v1alpha1_ToProto(mapCtx *direct.MapContext, in *krmrunv1alpha1.RunInstance_BinaryAuthorization) *pb.BinaryAuthorization {
	if in == nil {
		return nil
	}
	out := &pb.BinaryAuthorization{}
	if in.UseDefault != nil {
		out.BinauthzMethod = &pb.BinaryAuthorization_UseDefault{UseDefault: *in.UseDefault}
	}
	if in.PolicyRef != nil {
		out.BinauthzMethod = &pb.BinaryAuthorization_Policy{Policy: in.PolicyRef.External}
	}
	out.BreakglassJustification = direct.ValueOf(in.BreakglassJustification)
	return out
}
