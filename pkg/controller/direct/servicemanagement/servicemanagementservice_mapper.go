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
	"strings"

	pubsubv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/pubsub/v1beta1"
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/servicemanagement/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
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

func Usage_FromProto(mapCtx *direct.MapContext, in *serviceconfigpb.Usage) *krm.Usage {
	if in == nil {
		return nil
	}
	out := &krm.Usage{}
	out.Requirements = in.Requirements
	out.Rules = direct.Slice_FromProto(mapCtx, in.Rules, UsageRule_FromProto)
	if in.GetProducerNotificationChannel() != "" {
		out.ProducerNotificationChannelRef = &pubsubv1beta1.PubSubTopicRef{
			External: in.GetProducerNotificationChannel(),
		}
	}
	return out
}

func Usage_ToProto(mapCtx *direct.MapContext, in *krm.Usage) *serviceconfigpb.Usage {
	if in == nil {
		return nil
	}
	out := &serviceconfigpb.Usage{}
	out.Requirements = in.Requirements
	out.Rules = direct.Slice_ToProto(mapCtx, in.Rules, UsageRule_ToProto)
	if in.ProducerNotificationChannelRef != nil {
		out.ProducerNotificationChannel = in.ProducerNotificationChannelRef.External
	}
	return out
}

func ServiceManagementServiceSpec_FromProto(mapCtx *direct.MapContext, in *serviceconfigpb.Service) *krm.ServiceManagementServiceSpec {
	if in == nil {
		return nil
	}
	out := &krm.ServiceManagementServiceSpec{}
	// MISSING: Name
	out.Title = direct.LazyPtr(in.GetTitle())
	if in.GetProducerProjectId() != "" {
		projectID := in.GetProducerProjectId()
		if !strings.HasPrefix(projectID, "projects/") {
			projectID = "projects/" + projectID
		}
		out.ProducerProjectRef = &refsv1beta1.ProjectRef{
			External: projectID,
		}
	}
	out.APIs = direct.Slice_FromProto(mapCtx, in.Apis, API_FromProto)
	out.Types = direct.Slice_FromProto(mapCtx, in.Types, Type_FromProto)
	out.Enums = direct.Slice_FromProto(mapCtx, in.Enums, Enum_FromProto)
	out.Documentation = Documentation_FromProto(mapCtx, in.GetDocumentation())
	out.Backend = Backend_FromProto(mapCtx, in.GetBackend())
	out.HTTP = HTTP_FromProto(mapCtx, in.GetHttp())
	out.Quota = Quota_FromProto(mapCtx, in.GetQuota())
	out.Authentication = Authentication_FromProto(mapCtx, in.GetAuthentication())
	out.Context = Context_FromProto(mapCtx, in.GetContext())
	out.Usage = Usage_FromProto(mapCtx, in.GetUsage())
	out.Endpoints = direct.Slice_FromProto(mapCtx, in.Endpoints, Endpoint_FromProto)
	out.Control = Control_FromProto(mapCtx, in.GetControl())
	out.Logs = direct.Slice_FromProto(mapCtx, in.Logs, LogDescriptor_FromProto)
	out.Metrics = direct.Slice_FromProto(mapCtx, in.Metrics, MetricDescriptor_FromProto)
	out.MonitoredResources = direct.Slice_FromProto(mapCtx, in.MonitoredResources, MonitoredResourceDescriptor_FromProto)
	out.Billing = Billing_FromProto(mapCtx, in.GetBilling())
	out.Logging = Logging_FromProto(mapCtx, in.GetLogging())
	out.Monitoring = Monitoring_FromProto(mapCtx, in.GetMonitoring())
	out.SystemParameters = SystemParameters_FromProto(mapCtx, in.GetSystemParameters())
	out.Publishing = Publishing_FromProto(mapCtx, in.GetPublishing())
	out.ConfigVersion = UInt32Value_FromProto(mapCtx, in.GetConfigVersion())
	return out
}

func ServiceManagementServiceSpec_ToProto(mapCtx *direct.MapContext, in *krm.ServiceManagementServiceSpec) *serviceconfigpb.Service {
	if in == nil {
		return nil
	}
	out := &serviceconfigpb.Service{}
	// MISSING: Name
	out.Title = direct.ValueOf(in.Title)
	if in.ProducerProjectRef != nil {
		out.ProducerProjectId = strings.TrimPrefix(in.ProducerProjectRef.External, "projects/")
	}
	out.Apis = direct.Slice_ToProto(mapCtx, in.APIs, API_ToProto)
	out.Types = direct.Slice_ToProto(mapCtx, in.Types, Type_ToProto)
	out.Enums = direct.Slice_ToProto(mapCtx, in.Enums, Enum_ToProto)
	out.Documentation = Documentation_ToProto(mapCtx, in.Documentation)
	out.Backend = Backend_ToProto(mapCtx, in.Backend)
	out.Http = HTTP_ToProto(mapCtx, in.HTTP)
	out.Quota = Quota_ToProto(mapCtx, in.Quota)
	out.Authentication = Authentication_ToProto(mapCtx, in.Authentication)
	out.Context = Context_ToProto(mapCtx, in.Context)
	out.Usage = Usage_ToProto(mapCtx, in.Usage)
	out.Endpoints = direct.Slice_ToProto(mapCtx, in.Endpoints, Endpoint_ToProto)
	out.Control = Control_ToProto(mapCtx, in.Control)
	out.Logs = direct.Slice_ToProto(mapCtx, in.Logs, LogDescriptor_ToProto)
	out.Metrics = direct.Slice_ToProto(mapCtx, in.Metrics, MetricDescriptor_ToProto)
	out.MonitoredResources = direct.Slice_ToProto(mapCtx, in.MonitoredResources, MonitoredResourceDescriptor_ToProto)
	out.Billing = Billing_ToProto(mapCtx, in.Billing)
	out.Logging = Logging_ToProto(mapCtx, in.Logging)
	out.Monitoring = Monitoring_ToProto(mapCtx, in.Monitoring)
	out.SystemParameters = SystemParameters_ToProto(mapCtx, in.SystemParameters)
	out.Publishing = Publishing_ToProto(mapCtx, in.Publishing)
	out.ConfigVersion = UInt32Value_ToProto(mapCtx, in.ConfigVersion)
	return out
}
