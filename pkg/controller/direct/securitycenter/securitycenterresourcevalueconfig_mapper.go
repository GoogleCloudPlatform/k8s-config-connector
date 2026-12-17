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

package securitycenter

import (
	tagsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/tags/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
)

func SecurityCenterResourceValueConfigSpec_TagValues_ToProto(mapCtx *direct.MapContext, in []tagsv1beta1.TagsTagValueRef) []string {
	if in == nil {
		return nil
	}
	out := make([]string, 0, len(in))
	for _, v := range in {
		if v.External != "" {
			out = append(out, v.External)
		}
	}
	return out
}

func SecurityCenterResourceValueConfigSpec_TagValues_FromProto(mapCtx *direct.MapContext, in []string) []tagsv1beta1.TagsTagValueRef {
	if in == nil {
		return nil
	}
	out := make([]tagsv1beta1.TagsTagValueRef, 0, len(in))
	for _, v := range in {
		out = append(out, tagsv1beta1.TagsTagValueRef{
			External: v,
		})
	}
	return out
}
