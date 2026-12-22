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

package container

import (
	"testing"

	pb "cloud.google.com/go/container/apiv1/containerpb"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/container/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/google/go-cmp/cmp"
	"google.golang.org/protobuf/testing/protocmp"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

func TestKubeletConfig_Roundtrip(t *testing.T) {
	krmConfig := &krm.KubeletConfig{
		CPUManagerPolicy:            direct.LazyPtr("none"),
		CPUCfsQuota:                 direct.LazyPtr(true),
		CPUCfsQuotaPeriod:           direct.LazyPtr("100ms"),
		PodPidsLimit:                direct.LazyPtr(2048),
		ImageGcLowThresholdPercent:  direct.LazyPtr(60),
		ImageGcHighThresholdPercent: direct.LazyPtr(80),
		ImageMinimumGcAge:           direct.LazyPtr("2m0s"),
		ImageMaximumGcAge:           direct.LazyPtr("2h0m0s"),
		AllowedUnsafeSysctls: []string{
			"kernel.msg*",
			"kernel.sem",
			"net.core.somaxconn",
		},
	}

	mapCtx := &direct.MapContext{}
	protoConfig := KubeletConfig_ToProto(mapCtx, krmConfig)
	if err := mapCtx.Err(); err != nil {
		t.Fatalf("KubeletConfig_ToProto failed: %v", err)
	}

	expectedProto := &pb.NodeKubeletConfig{
		CpuManagerPolicy:            "none",
		CpuCfsQuota:                 wrapperspb.Bool(true),
		CpuCfsQuotaPeriod:           "100ms",
		PodPidsLimit:                2048,
		ImageGcLowThresholdPercent:  60,
		ImageGcHighThresholdPercent: 80,
		ImageMinimumGcAge:           "2m0s",
		ImageMaximumGcAge:           "2h0m0s",
		AllowedUnsafeSysctls: []string{
			"kernel.msg*",
			"kernel.sem",
			"net.core.somaxconn",
		},
	}

	if diff := cmp.Diff(expectedProto, protoConfig, protocmp.Transform()); diff != "" {
		t.Errorf("KubeletConfig_ToProto() diff (-want +got):\n%s", diff)
	}

	// Roundtrip: proto -> krm
	roundtrippedKRM := KubeletConfig_FromProto(mapCtx, protoConfig)
	if err := mapCtx.Err(); err != nil {
		t.Fatalf("KubeletConfig_FromProto failed: %v", err)
	}

	if diff := cmp.Diff(krmConfig, roundtrippedKRM); diff != "" {
		t.Errorf("KubeletConfig_FromProto() diff (-want +got):\n%s", diff)
	}

	// Roundtrip: krm -> proto -> krm -> proto
	roundtrippedProto := KubeletConfig_ToProto(mapCtx, roundtrippedKRM)
	if err := mapCtx.Err(); err != nil {
		t.Fatalf("KubeletConfig_ToProto second pass failed: %v", err)
	}

	if diff := cmp.Diff(protoConfig, roundtrippedProto, protocmp.Transform()); diff != "" {
		t.Errorf("roundtrip proto diff (-want +got):\n%s", diff)
	}
}
