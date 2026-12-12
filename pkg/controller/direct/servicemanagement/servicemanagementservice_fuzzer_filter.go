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
	metricpb "google.golang.org/genproto/googleapis/api/metric"
	pb "google.golang.org/genproto/googleapis/api/serviceconfig"
)

func serviceManagementServiceFuzzerFilterSpec(in *pb.Service) {
	if in == nil {
		return
	}
	for _, api := range in.Apis {
		if api != nil {
			api.Edition = ""
			for _, m := range api.Methods {
				if m != nil {
					m.Edition = ""
				}
			}
		}
	}
	for _, t := range in.Types {
		if t != nil {
			t.Edition = ""
		}
	}
	for _, e := range in.Enums {
		if e != nil {
			e.Edition = ""
		}
	}
	if in.Publishing != nil {
		for _, ms := range in.Publishing.MethodSettings {
			if ms != nil {
				ms.Batching = nil
			}
		}
		for _, ls := range in.Publishing.LibrarySettings {
			if ls != nil && ls.PhpSettings != nil {
				ls.PhpSettings.LibraryPackage = ""
			}
		}
	}
	if in.Backend != nil {
		for _, r := range in.Backend.Rules {
			filterBackendRule(r)
		}
	}
	for _, m := range in.Metrics {
		if m != nil && m.Metadata != nil {
			var levels []metricpb.MetricDescriptor_MetricDescriptorMetadata_TimeSeriesResourceHierarchyLevel
			for _, l := range m.Metadata.TimeSeriesResourceHierarchyLevel {
				if l != metricpb.MetricDescriptor_MetricDescriptorMetadata_TIME_SERIES_RESOURCE_HIERARCHY_LEVEL_UNSPECIFIED {
					levels = append(levels, l)
				}
			}
			m.Metadata.TimeSeriesResourceHierarchyLevel = levels
		}
	}
}

func filterBackendRule(r *pb.BackendRule) {
	if r == nil {
		return
	}
	r.LoadBalancingPolicy = ""
	for _, override := range r.OverridesByRequestProtocol {
		filterBackendRule(override)
	}
}
