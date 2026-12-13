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
	"testing"

	tagsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/tags/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/google/go-cmp/cmp"
)

func TestSecurityCenterResourceValueConfigSpec_TagValues_Mapper(t *testing.T) {
	mapCtx := &direct.MapContext{}

	t.Run("nil slices", func(t *testing.T) {
		if got := SecurityCenterResourceValueConfigSpec_TagValues_ToProto(mapCtx, nil); got != nil {
			t.Errorf("ToProto(nil) = %v, want nil", got)
		}
		if got := SecurityCenterResourceValueConfigSpec_TagValues_FromProto(mapCtx, nil); got != nil {
			t.Errorf("FromProto(nil) = %v, want nil", got)
		}
	})

	t.Run("round trip mapping", func(t *testing.T) {
		krmTags := []tagsv1beta1.TagsTagValueRef{
			{External: "tagValues/123456"},
			{External: "tagValues/789012"},
		}
		protoTags := []string{
			"tagValues/123456",
			"tagValues/789012",
		}

		toProto := SecurityCenterResourceValueConfigSpec_TagValues_ToProto(mapCtx, krmTags)
		if diff := cmp.Diff(protoTags, toProto); diff != "" {
			t.Errorf("ToProto mismatch (-want +got):\n%s", diff)
		}

		fromProto := SecurityCenterResourceValueConfigSpec_TagValues_FromProto(mapCtx, protoTags)
		if diff := cmp.Diff(krmTags, fromProto); diff != "" {
			t.Errorf("FromProto mismatch (-want +got):\n%s", diff)
		}
	})

	t.Run("skips empty external in ToProto", func(t *testing.T) {
		krmTags := []tagsv1beta1.TagsTagValueRef{
			{External: "tagValues/123456"},
			{External: ""},
			{External: "tagValues/789012"},
		}
		wantProto := []string{
			"tagValues/123456",
			"tagValues/789012",
		}

		toProto := SecurityCenterResourceValueConfigSpec_TagValues_ToProto(mapCtx, krmTags)
		if diff := cmp.Diff(wantProto, toProto); diff != "" {
			t.Errorf("ToProto mismatch (-want +got):\n%s", diff)
		}
	})
}
