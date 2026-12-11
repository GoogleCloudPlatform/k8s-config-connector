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

package observability

import (
	"strings"

	pb "cloud.google.com/go/observability/apiv1/observabilitypb"
	krmloggingv1alpha1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/logging/v1alpha1"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/observability/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
)

func ObservabilityScopeSpec_FromProto(mapCtx *direct.MapContext, in *pb.Scope) *krm.ObservabilityScopeSpec {
	if in == nil {
		return nil
	}
	out := &krm.ObservabilityScopeSpec{}
	if in.GetLogScope() != "" {
		ext := strings.TrimPrefix(in.GetLogScope(), "logging.googleapis.com/")
		ext = strings.TrimPrefix(ext, "//logging.googleapis.com/")
		out.LogScopeRef = &krmloggingv1alpha1.LoggingLogScopeRef{External: ext}
	}
	if in.GetTraceScope() != "" {
		out.TraceScopeRef = &krm.ObservabilityTraceScopeRef{External: in.GetTraceScope()}
	}
	return out
}

func ObservabilityScopeSpec_ToProto(mapCtx *direct.MapContext, in *krm.ObservabilityScopeSpec) *pb.Scope {
	if in == nil {
		return nil
	}
	out := &pb.Scope{}
	if in.LogScopeRef != nil && in.LogScopeRef.External != "" {
		ext := in.LogScopeRef.External
		if !strings.HasPrefix(ext, "logging.googleapis.com/") && !strings.HasPrefix(ext, "//logging.googleapis.com/") {
			ext = "logging.googleapis.com/" + ext
		}
		out.LogScope = ext
	}
	if in.TraceScopeRef != nil {
		out.TraceScope = in.TraceScopeRef.External
	}
	return out
}
