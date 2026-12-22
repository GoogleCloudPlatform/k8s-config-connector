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

package identityplatform

import (
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/identityplatform/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	api "google.golang.org/api/identitytoolkit/v2"
)

func ConfigBlockingFunctions_FromAPI(mapCtx *direct.MapContext, in *api.GoogleCloudIdentitytoolkitAdminV2BlockingFunctionsConfig) *krm.ConfigBlockingFunctions {
	if in == nil {
		return nil
	}
	out := &krm.ConfigBlockingFunctions{}
	if in.Triggers != nil {
		out.Triggers = make(map[string]krm.ConfigTriggers)
		for k, v := range in.Triggers {
			trigger := krm.ConfigTriggers{}
			if v.FunctionUri != "" {
				trigger.FunctionUriRef = &krm.ConfigFunctionUriRef{External: v.FunctionUri}
			}
			trigger.UpdateTime = direct.LazyPtr(v.UpdateTime)
			out.Triggers[k] = trigger
		}
	}
	return out
}

func ConfigBlockingFunctions_ToAPI(mapCtx *direct.MapContext, in *krm.ConfigBlockingFunctions) *api.GoogleCloudIdentitytoolkitAdminV2BlockingFunctionsConfig {
	if in == nil {
		return nil
	}
	out := &api.GoogleCloudIdentitytoolkitAdminV2BlockingFunctionsConfig{}
	if in.Triggers != nil {
		out.Triggers = make(map[string]api.GoogleCloudIdentitytoolkitAdminV2Trigger)
		for k, v := range in.Triggers {
			trigger := api.GoogleCloudIdentitytoolkitAdminV2Trigger{}
			if v.FunctionUriRef != nil {
				trigger.FunctionUri = v.FunctionUriRef.External
			}
			trigger.UpdateTime = direct.ValueOf(v.UpdateTime)
			out.Triggers[k] = trigger
		}
	}
	return out
}

func ConfigPassword_FromAPI(mapCtx *direct.MapContext, in string) *krm.ConfigPassword {
	if in == "" {
		return nil
	}
	return &krm.ConfigPassword{
		Value: direct.LazyPtr(in),
	}
}

func ConfigPassword_ToAPI(mapCtx *direct.MapContext, in *krm.ConfigPassword) string {
	if in == nil {
		return ""
	}
	return direct.ValueOf(in.Value)
}
