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

package storagetransfer

import (
	"strconv"

	pb "cloud.google.com/go/storagetransfer/apiv1/storagetransferpb"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/storagetransfer/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
)

// AgentpoolBandwidthLimit_v1alpha1_FromProto maps proto BandwidthLimit to KRM AgentpoolBandwidthLimit.
// Handcoded because KRM LimitMbps is a string in the CRD schema while proto limit_mbps is an int64.
func AgentpoolBandwidthLimit_v1alpha1_FromProto(mapCtx *direct.MapContext, in *pb.AgentPool_BandwidthLimit) *krm.AgentpoolBandwidthLimit {
	if in == nil {
		return nil
	}
	out := &krm.AgentpoolBandwidthLimit{}
	out.LimitMbps = strconv.FormatInt(in.GetLimitMbps(), 10)
	return out
}

// AgentpoolBandwidthLimit_v1alpha1_ToProto maps KRM AgentpoolBandwidthLimit to proto BandwidthLimit.
// Handcoded because KRM LimitMbps is a string in the CRD schema while proto limit_mbps is an int64.
func AgentpoolBandwidthLimit_v1alpha1_ToProto(mapCtx *direct.MapContext, in *krm.AgentpoolBandwidthLimit) *pb.AgentPool_BandwidthLimit {
	if in == nil {
		return nil
	}
	out := &pb.AgentPool_BandwidthLimit{}
	if in.LimitMbps != "" {
		limit, err := strconv.ParseInt(in.LimitMbps, 10, 64)
		if err != nil {
			mapCtx.Errorf("cannot parse limitMbps %q as int64: %w", in.LimitMbps, err)
		} else {
			out.LimitMbps = limit
		}
	}
	return out
}
