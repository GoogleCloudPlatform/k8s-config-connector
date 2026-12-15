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

package securityposture

import (
	pb "cloud.google.com/go/securityposture/apiv1/securityposturepb"
	orgpolicyv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/orgpolicy/v1beta1"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/securityposture/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	expr "google.golang.org/genproto/googleapis/type/expr"
)

func CustomConstraint_FromProto(mapCtx *direct.MapContext, in *pb.CustomConstraint) *krm.CustomConstraint {
	if in == nil {
		return nil
	}
	out := &krm.CustomConstraint{}
	if in.GetName() != "" {
		out.CustomConstraintRef = &orgpolicyv1beta1.CustomConstraintRef{
			External: in.GetName(),
		}
	}
	out.ResourceTypes = in.ResourceTypes
	out.MethodTypes = direct.EnumSlice_FromProto(mapCtx, in.MethodTypes)
	out.Condition = direct.LazyPtr(in.GetCondition())
	out.ActionType = direct.Enum_FromProto(mapCtx, in.GetActionType())
	out.DisplayName = direct.LazyPtr(in.GetDisplayName())
	out.Description = direct.LazyPtr(in.GetDescription())
	return out
}

func CustomConstraint_ToProto(mapCtx *direct.MapContext, in *krm.CustomConstraint) *pb.CustomConstraint {
	if in == nil {
		return nil
	}
	out := &pb.CustomConstraint{}
	if in.CustomConstraintRef != nil {
		out.Name = in.CustomConstraintRef.External
	}
	out.ResourceTypes = in.ResourceTypes
	out.MethodTypes = direct.EnumSlice_ToProto[pb.CustomConstraint_MethodType](mapCtx, in.MethodTypes)
	out.Condition = direct.ValueOf(in.Condition)
	out.ActionType = direct.Enum_ToProto[pb.CustomConstraint_ActionType](mapCtx, in.ActionType)
	out.DisplayName = direct.ValueOf(in.DisplayName)
	out.Description = direct.ValueOf(in.Description)
	return out
}

func Expr_FromProto(mapCtx *direct.MapContext, in *expr.Expr) *krm.Expr {
	if in == nil {
		return nil
	}
	out := &krm.Expr{}
	out.Expression = direct.LazyPtr(in.GetExpression())
	out.Title = direct.LazyPtr(in.GetTitle())
	out.Description = direct.LazyPtr(in.GetDescription())
	out.Location = direct.LazyPtr(in.GetLocation())
	return out
}

func Expr_ToProto(mapCtx *direct.MapContext, in *krm.Expr) *expr.Expr {
	if in == nil {
		return nil
	}
	out := &expr.Expr{}
	out.Expression = direct.ValueOf(in.Expression)
	out.Title = direct.ValueOf(in.Title)
	out.Description = direct.ValueOf(in.Description)
	out.Location = direct.ValueOf(in.Location)
	return out
}

func SecurityposturePostureDeploymentSpec_FromProto(mapCtx *direct.MapContext, in *pb.PostureDeployment) *krm.SecurityposturePostureDeploymentSpec {
	if in == nil {
		return nil
	}
	out := &krm.SecurityposturePostureDeploymentSpec{}
	out.TargetResource = direct.LazyPtr(in.GetTargetResource())
	if in.GetPostureId() != "" {
		out.PostureRef = &krm.SecurityposturePostureRef{
			External: in.GetPostureId(),
		}
	}
	out.PostureRevisionID = direct.LazyPtr(in.GetPostureRevisionId())
	out.Description = direct.LazyPtr(in.GetDescription())
	out.Annotations = in.Annotations
	return out
}

func SecurityposturePostureDeploymentSpec_ToProto(mapCtx *direct.MapContext, in *krm.SecurityposturePostureDeploymentSpec) *pb.PostureDeployment {
	if in == nil {
		return nil
	}
	out := &pb.PostureDeployment{}
	out.TargetResource = direct.ValueOf(in.TargetResource)
	if in.PostureRef != nil {
		out.PostureId = in.PostureRef.External
	}
	out.PostureRevisionId = direct.ValueOf(in.PostureRevisionID)
	out.Description = direct.ValueOf(in.Description)
	out.Annotations = in.Annotations
	return out
}
