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
	api "google.golang.org/api/iam/v1"
)

func IAMWorkforcePoolSpec_FromAPI(mapCtx *direct.MapContext, in *api.WorkforcePool) *krm.IAMWorkforcePoolSpec {
	if in == nil {
		return nil
	}
	out := &krm.IAMWorkforcePoolSpec{}
	out.Description = direct.LazyPtr(in.Description)
	out.Disabled = direct.LazyPtr(in.Disabled)
	out.DisplayName = direct.LazyPtr(in.DisplayName)
	out.SessionDuration = direct.LazyPtr(in.SessionDuration)
	return out
}

func IAMWorkforcePoolSpec_ToAPI(mapCtx *direct.MapContext, in *krm.IAMWorkforcePoolSpec) *api.WorkforcePool {
	if in == nil {
		return nil
	}
	out := &api.WorkforcePool{}
	out.Description = direct.ValueOf(in.Description)
	out.Disabled = direct.ValueOf(in.Disabled)
	out.DisplayName = direct.ValueOf(in.DisplayName)
	out.SessionDuration = direct.ValueOf(in.SessionDuration)
	return out
}

func IAMWorkforcePoolStatus_FromAPI(mapCtx *direct.MapContext, in *api.WorkforcePool) *krm.IAMWorkforcePoolStatus {
	if in == nil {
		return nil
	}
	out := &krm.IAMWorkforcePoolStatus{}
	out.State = direct.LazyPtr(in.State)
	return out
}

func IAMWorkforcePoolStatus_ToAPI(mapCtx *direct.MapContext, in *krm.IAMWorkforcePoolStatus) *api.WorkforcePool {
	if in == nil {
		return nil
	}
	out := &api.WorkforcePool{}
	out.State = direct.ValueOf(in.State)
	return out
}
