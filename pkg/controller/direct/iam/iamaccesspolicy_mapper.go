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
	pb "cloud.google.com/go/iam/apiv3/iampb"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/iam/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	exprpb "google.golang.org/genproto/googleapis/type/expr"
)

func IAMAccessPolicyObservedState_FromProto(mapCtx *direct.MapContext, in *pb.AccessPolicy) *krm.IAMAccessPolicyObservedState {
	if in == nil {
		return nil
	}
	out := &krm.IAMAccessPolicyObservedState{}
	// MISSING: Name
	out.Uid = direct.LazyPtr(in.GetUid())
	out.CreateTime = direct.StringTimestamp_FromProto(mapCtx, in.GetCreateTime())
	out.UpdateTime = direct.StringTimestamp_FromProto(mapCtx, in.GetUpdateTime())
	out.Etag = direct.LazyPtr(in.GetEtag())
	return out
}

func IAMAccessPolicyObservedState_ToProto(mapCtx *direct.MapContext, in *krm.IAMAccessPolicyObservedState) *pb.AccessPolicy {
	if in == nil {
		return nil
	}
	out := &pb.AccessPolicy{}
	// MISSING: Name
	out.Uid = direct.ValueOf(in.Uid)
	out.CreateTime = direct.StringTimestamp_ToProto(mapCtx, in.CreateTime)
	out.UpdateTime = direct.StringTimestamp_ToProto(mapCtx, in.UpdateTime)
	out.Etag = direct.ValueOf(in.Etag)
	return out
}

func IAMAccessPolicySpec_FromProto(mapCtx *direct.MapContext, in *pb.AccessPolicy) *krm.IAMAccessPolicySpec {
	if in == nil {
		return nil
	}
	out := &krm.IAMAccessPolicySpec{}
	// MISSING: Name
	out.DisplayName = direct.LazyPtr(in.GetDisplayName())
	out.Annotations = in.Annotations
	out.Details = AccessPolicyDetails_FromProto(mapCtx, in.GetDetails())
	return out
}

func IAMAccessPolicySpec_ToProto(mapCtx *direct.MapContext, in *krm.IAMAccessPolicySpec) *pb.AccessPolicy {
	if in == nil {
		return nil
	}
	out := &pb.AccessPolicy{}
	// MISSING: Name
	out.DisplayName = direct.ValueOf(in.DisplayName)
	out.Annotations = in.Annotations
	out.Details = AccessPolicyDetails_ToProto(mapCtx, in.Details)
	return out
}

func AccessPolicyDetails_FromProto(mapCtx *direct.MapContext, in *pb.AccessPolicyDetails) *krm.AccessPolicyDetails {
	if in == nil {
		return nil
	}
	out := &krm.AccessPolicyDetails{}
	out.Rules = direct.Slice_FromProto(mapCtx, in.Rules, AccessPolicyRule_FromProto)
	return out
}

func AccessPolicyDetails_ToProto(mapCtx *direct.MapContext, in *krm.AccessPolicyDetails) *pb.AccessPolicyDetails {
	if in == nil {
		return nil
	}
	out := &pb.AccessPolicyDetails{}
	out.Rules = direct.Slice_ToProto(mapCtx, in.Rules, AccessPolicyRule_ToProto)
	return out
}

func AccessPolicyRule_FromProto(mapCtx *direct.MapContext, in *pb.AccessPolicyRule) *krm.AccessPolicyRule {
	if in == nil {
		return nil
	}
	out := &krm.AccessPolicyRule{}
	if in.Description != nil {
		out.Description = direct.LazyPtr(in.GetDescription())
	}
	if in.Effect != nil {
		out.Effect = direct.Enum_FromProto(mapCtx, in.GetEffect())
	}
	out.Principals = in.Principals
	out.ExcludedPrincipals = in.ExcludedPrincipals
	out.Operation = AccessPolicyRule_Operation_FromProto(mapCtx, in.GetOperation())
	out.Conditions = AccessPolicyRule_Conditions_FromProto(mapCtx, in.Conditions)
	return out
}

func AccessPolicyRule_ToProto(mapCtx *direct.MapContext, in *krm.AccessPolicyRule) *pb.AccessPolicyRule {
	if in == nil {
		return nil
	}
	out := &pb.AccessPolicyRule{}
	if in.Description != nil {
		out.Description = direct.LazyPtr(*in.Description)
	}
	if in.Effect != nil {
		out.Effect = direct.Enum_ToProto[pb.AccessPolicyRule_Effect](mapCtx, in.Effect).Enum()
	}
	out.Principals = in.Principals
	out.ExcludedPrincipals = in.ExcludedPrincipals
	out.Operation = AccessPolicyRule_Operation_ToProto(mapCtx, in.Operation)
	out.Conditions = AccessPolicyRule_Conditions_ToProto(mapCtx, in.Conditions)
	return out
}

func AccessPolicyRule_Operation_FromProto(mapCtx *direct.MapContext, in *pb.AccessPolicyRule_Operation) *krm.AccessPolicyRule_Operation {
	if in == nil {
		return nil
	}
	out := &krm.AccessPolicyRule_Operation{}
	out.Permissions = in.Permissions
	out.ExcludedPermissions = in.ExcludedPermissions
	return out
}

func AccessPolicyRule_Operation_ToProto(mapCtx *direct.MapContext, in *krm.AccessPolicyRule_Operation) *pb.AccessPolicyRule_Operation {
	if in == nil {
		return nil
	}
	out := &pb.AccessPolicyRule_Operation{}
	out.Permissions = in.Permissions
	out.ExcludedPermissions = in.ExcludedPermissions
	return out
}

func AccessPolicyRule_Conditions_FromProto(mapCtx *direct.MapContext, in map[string]*exprpb.Expr) map[string]krm.Expr {
	if in == nil {
		return nil
	}
	out := make(map[string]krm.Expr, len(in))
	for k, v := range in {
		if v != nil {
			if converted := Expr_FromProto(mapCtx, v); converted != nil {
				out[k] = *converted
			}
		}
	}
	return out
}

func AccessPolicyRule_Conditions_ToProto(mapCtx *direct.MapContext, in map[string]krm.Expr) map[string]*exprpb.Expr {
	if in == nil {
		return nil
	}
	out := make(map[string]*exprpb.Expr, len(in))
	for k, v := range in {
		vCopy := v
		out[k] = Expr_ToProto(mapCtx, &vCopy)
	}
	return out
}
