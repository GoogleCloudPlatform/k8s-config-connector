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
	"sort"
	"strconv"
	"strings"

	pb "cloud.google.com/go/servicemanagement/apiv1/servicemanagementpb"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/servicemanagement/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
)

func Rollout_TrafficPercentStrategy_FromProto(mapCtx *direct.MapContext, in *pb.Rollout_TrafficPercentStrategy) *krm.Rollout_TrafficPercentStrategy {
	if in == nil {
		return nil
	}
	out := &krm.Rollout_TrafficPercentStrategy{}
	if in.Percentages != nil {
		keys := make([]string, 0, len(in.Percentages))
		for k := range in.Percentages {
			keys = append(keys, k)
		}
		sort.Strings(keys)

		out.Percentages = make([]krm.Rollout_TrafficPercentage, 0, len(keys))
		for _, k := range keys {
			pct := in.Percentages[k]
			pctStr := strconv.FormatFloat(pct, 'f', -1, 64)
			out.Percentages = append(out.Percentages, krm.Rollout_TrafficPercentage{
				ServiceConfigRef: &krm.ServiceManagementServiceRef{
					External: k,
				},
				Percentage: &pctStr,
			})
		}
	}
	return out
}

func Rollout_TrafficPercentStrategy_ToProto(mapCtx *direct.MapContext, in *krm.Rollout_TrafficPercentStrategy) *pb.Rollout_TrafficPercentStrategy {
	if in == nil {
		return nil
	}
	out := &pb.Rollout_TrafficPercentStrategy{}
	if in.Percentages != nil {
		out.Percentages = make(map[string]float64, len(in.Percentages))
		for _, p := range in.Percentages {
			if p.ServiceConfigRef == nil {
				continue
			}
			configID := p.ServiceConfigRef.External
			if configID == "" {
				if p.ServiceConfigRef.Name != "" {
					mapCtx.Errorf("serviceConfigRef %q was not pre-resolved", p.ServiceConfigRef.Name)
				}
				continue
			}
			// Extract config ID if formatted as "services/{service}/configs/{config}"
			if id, err := p.ServiceConfigRef.ParseExternalToIdentity(); err == nil {
				if svcId, ok := id.(*krm.ServiceManagementServiceIdentity); ok && svcId.Config != "" {
					configID = svcId.Config
				}
			} else if idx := strings.LastIndex(configID, "/configs/"); idx != -1 {
				configID = configID[idx+len("/configs/"):]
			} else if idx := strings.LastIndex(configID, "/"); idx != -1 {
				configID = configID[idx+1:]
			}

			if p.Percentage != nil {
				val, err := strconv.ParseFloat(*p.Percentage, 64)
				if err != nil {
					mapCtx.Errorf("invalid percentage %q: %v", *p.Percentage, err)
					continue
				}
				out.Percentages[configID] = val
			} else {
				mapCtx.Errorf("percentage is required for serviceConfigRef %q", configID)
			}
		}
	}
	return out
}
