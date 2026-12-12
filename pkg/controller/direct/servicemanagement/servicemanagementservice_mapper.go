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

package servicemanagement

import (
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/servicemanagement/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	apipb "google.golang.org/genproto/googleapis/api"
	metricpb "google.golang.org/genproto/googleapis/api/metric"
	serviceconfigpb "google.golang.org/genproto/googleapis/api/serviceconfig"
)

func BackendRule_FromProto(mapCtx *direct.MapContext, in *serviceconfigpb.BackendRule) *krm.BackendRule {
	if in == nil {
		return nil
	}
	out := &krm.BackendRule{}
	out.Selector = direct.LazyPtr(in.GetSelector())
	out.Address = direct.LazyPtr(in.GetAddress())
	out.Deadline = direct.LazyPtr(in.GetDeadline())
	out.MinDeadline = direct.LazyPtr(in.GetMinDeadline())
	out.OperationDeadline = direct.LazyPtr(in.GetOperationDeadline())
	out.PathTranslation = direct.Enum_FromProto(mapCtx, in.GetPathTranslation())
	out.JwtAudience = direct.LazyPtr(in.GetJwtAudience())
	out.DisableAuth = direct.LazyPtr(in.GetDisableAuth())
	out.Protocol = direct.LazyPtr(in.GetProtocol())
	if in.OverridesByRequestProtocol != nil {
		out.OverridesByRequestProtocol = make(map[string]krm.BackendRule, len(in.OverridesByRequestProtocol))
		for k, v := range in.OverridesByRequestProtocol {
			if c := BackendRule_FromProto(mapCtx, v); c != nil {
				out.OverridesByRequestProtocol[k] = *c
			}
		}
	}
	return out
}

func BackendRule_ToProto(mapCtx *direct.MapContext, in *krm.BackendRule) *serviceconfigpb.BackendRule {
	if in == nil {
		return nil
	}
	out := &serviceconfigpb.BackendRule{}
	out.Selector = direct.ValueOf(in.Selector)
	out.Address = direct.ValueOf(in.Address)
	out.Deadline = direct.ValueOf(in.Deadline)
	out.MinDeadline = direct.ValueOf(in.MinDeadline)
	out.OperationDeadline = direct.ValueOf(in.OperationDeadline)
	out.PathTranslation = direct.Enum_ToProto[serviceconfigpb.BackendRule_PathTranslation](mapCtx, in.PathTranslation)
	if oneof := BackendRule_JwtAudience_ToProto(mapCtx, in.JwtAudience); oneof != nil {
		out.Authentication = oneof
	}
	if oneof := BackendRule_DisableAuth_ToProto(mapCtx, in.DisableAuth); oneof != nil {
		out.Authentication = oneof
	}
	out.Protocol = direct.ValueOf(in.Protocol)
	if in.OverridesByRequestProtocol != nil {
		out.OverridesByRequestProtocol = make(map[string]*serviceconfigpb.BackendRule, len(in.OverridesByRequestProtocol))
		for k, v := range in.OverridesByRequestProtocol {
			out.OverridesByRequestProtocol[k] = BackendRule_ToProto(mapCtx, &v)
		}
	}
	return out
}

func MetricDescriptor_MetricDescriptorMetadata_FromProto(mapCtx *direct.MapContext, in *metricpb.MetricDescriptor_MetricDescriptorMetadata) *krm.MetricDescriptor_MetricDescriptorMetadata {
	if in == nil {
		return nil
	}
	out := &krm.MetricDescriptor_MetricDescriptorMetadata{}
	out.LaunchStage = direct.Enum_FromProto(mapCtx, in.GetLaunchStage())
	out.SamplePeriod = direct.Duration_FromProto(mapCtx, in.GetSamplePeriod())
	out.IngestDelay = direct.Duration_FromProto(mapCtx, in.GetIngestDelay())
	if in.TimeSeriesResourceHierarchyLevel != nil {
		out.TimeSeriesResourceHierarchyLevel = make([]string, 0, len(in.TimeSeriesResourceHierarchyLevel))
		for _, v := range in.TimeSeriesResourceHierarchyLevel {
			if s := direct.Enum_FromProto(mapCtx, v); s != nil {
				out.TimeSeriesResourceHierarchyLevel = append(out.TimeSeriesResourceHierarchyLevel, *s)
			}
		}
	}
	return out
}

func MetricDescriptor_MetricDescriptorMetadata_ToProto(mapCtx *direct.MapContext, in *krm.MetricDescriptor_MetricDescriptorMetadata) *metricpb.MetricDescriptor_MetricDescriptorMetadata {
	if in == nil {
		return nil
	}
	out := &metricpb.MetricDescriptor_MetricDescriptorMetadata{}
	out.LaunchStage = direct.Enum_ToProto[apipb.LaunchStage](mapCtx, in.LaunchStage)
	out.SamplePeriod = direct.Duration_ToProto(mapCtx, in.SamplePeriod)
	out.IngestDelay = direct.Duration_ToProto(mapCtx, in.IngestDelay)
	if in.TimeSeriesResourceHierarchyLevel != nil {
		out.TimeSeriesResourceHierarchyLevel = make([]metricpb.MetricDescriptor_MetricDescriptorMetadata_TimeSeriesResourceHierarchyLevel, 0, len(in.TimeSeriesResourceHierarchyLevel))
		for _, v := range in.TimeSeriesResourceHierarchyLevel {
			out.TimeSeriesResourceHierarchyLevel = append(out.TimeSeriesResourceHierarchyLevel, direct.Enum_ToProto[metricpb.MetricDescriptor_MetricDescriptorMetadata_TimeSeriesResourceHierarchyLevel](mapCtx, &v))
		}
	}
	return out
}
