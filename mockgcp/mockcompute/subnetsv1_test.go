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

package mockcompute

import (
	"context"
	"testing"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	pb "github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/generated/mockgcp/cloud/compute/v1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const testNetworkSelfLink = "https://www.googleapis.com/compute/v1/projects/test-project/global/networks/test-network"

func newTestSubnetsServer(t *testing.T) (*SubnetsV1, context.Context) {
	t.Helper()
	ctx := context.Background()
	st := storage.NewInMemoryStorage()
	projectData := &projects.ProjectData{
		ID:     "test-project",
		Number: 123456789012,
	}
	projectStore := &mockProjectStore{
		projectsByID:     map[string]*projects.ProjectData{"test-project": projectData},
		projectsByNumber: map[string]*projects.ProjectData{"123456789012": projectData},
	}
	env := &common.MockEnvironment{
		Projects: projectStore,
	}
	svc := New(env, st).(*MockService)

	if err := st.Create(ctx, "projects/test-project/global/networks/test-network", &pb.Network{
		Name:                  PtrTo("test-network"),
		SelfLink:              PtrTo(testNetworkSelfLink),
		AutoCreateSubnetworks: PtrTo(false),
	}); err != nil {
		t.Fatalf("failed to seed parent network: %v", err)
	}

	return &SubnetsV1{MockService: svc}, ctx
}

func TestSubnetsV1_InsertIpv6OnlyExternal(t *testing.T) {
	server, ctx := newTestSubnetsServer(t)

	_, err := server.Insert(ctx, &pb.InsertSubnetworkRequest{
		Project: "test-project",
		Region:  "us-central1",
		SubnetworkResource: &pb.Subnetwork{
			Name:           PtrTo("ipv6-external"),
			Network:        PtrTo(testNetworkSelfLink),
			StackType:      PtrTo("IPV6_ONLY"),
			Ipv6AccessType: PtrTo("EXTERNAL"),
		},
	})
	if err != nil {
		t.Fatalf("Insert() unexpected error: %v", err)
	}

	got, err := server.Get(ctx, &pb.GetSubnetworkRequest{
		Project:    "test-project",
		Region:     "us-central1",
		Subnetwork: "ipv6-external",
	})
	if err != nil {
		t.Fatalf("Get() unexpected error: %v", err)
	}

	if got.GetStackType() != "IPV6_ONLY" {
		t.Errorf("StackType = %q, want %q", got.GetStackType(), "IPV6_ONLY")
	}
	if got.GetIpv6AccessType() != "EXTERNAL" {
		t.Errorf("Ipv6AccessType = %q, want %q", got.GetIpv6AccessType(), "EXTERNAL")
	}
	if got.GetExternalIpv6Prefix() == "" {
		t.Errorf("ExternalIpv6Prefix is empty, want non-empty")
	}
	if got.GetInternalIpv6Prefix() != "" {
		t.Errorf("InternalIpv6Prefix = %q, want empty", got.GetInternalIpv6Prefix())
	}
	if got.GetIpv6CidrRange() != "" {
		t.Errorf("Ipv6CidrRange = %q, want empty", got.GetIpv6CidrRange())
	}
	if got.GetIpCidrRange() != "" {
		t.Errorf("IpCidrRange = %q, want empty", got.GetIpCidrRange())
	}
	if got.GetGatewayAddress() != "10.0.0.1" {
		t.Errorf("GatewayAddress = %q, want %q", got.GetGatewayAddress(), "10.0.0.1")
	}
	if got.GetPrivateIpv6GoogleAccess() != "DISABLE_GOOGLE_ACCESS" {
		t.Errorf("PrivateIpv6GoogleAccess = %q, want %q", got.GetPrivateIpv6GoogleAccess(), "DISABLE_GOOGLE_ACCESS")
	}
}

func TestSubnetsV1_InsertIpv6OnlyInternal(t *testing.T) {
	server, ctx := newTestSubnetsServer(t)

	_, err := server.Insert(ctx, &pb.InsertSubnetworkRequest{
		Project: "test-project",
		Region:  "us-central1",
		SubnetworkResource: &pb.Subnetwork{
			Name:           PtrTo("ipv6-internal"),
			Network:        PtrTo(testNetworkSelfLink),
			StackType:      PtrTo("IPV6_ONLY"),
			Ipv6AccessType: PtrTo("INTERNAL"),
		},
	})
	if err != nil {
		t.Fatalf("Insert() unexpected error: %v", err)
	}

	got, err := server.Get(ctx, &pb.GetSubnetworkRequest{
		Project:    "test-project",
		Region:     "us-central1",
		Subnetwork: "ipv6-internal",
	})
	if err != nil {
		t.Fatalf("Get() unexpected error: %v", err)
	}

	if got.GetInternalIpv6Prefix() == "" {
		t.Errorf("InternalIpv6Prefix is empty, want non-empty")
	}
	if got.GetExternalIpv6Prefix() != "" {
		t.Errorf("ExternalIpv6Prefix = %q, want empty", got.GetExternalIpv6Prefix())
	}
	if got.GetIpv6CidrRange() != "" {
		t.Errorf("Ipv6CidrRange = %q, want empty", got.GetIpv6CidrRange())
	}
	if got.GetIpCidrRange() != "" {
		t.Errorf("IpCidrRange = %q, want empty", got.GetIpCidrRange())
	}
	if got.GetGatewayAddress() != "10.0.0.1" {
		t.Errorf("GatewayAddress = %q, want %q", got.GetGatewayAddress(), "10.0.0.1")
	}
}

func TestSubnetsV1_InsertValidation(t *testing.T) {
	cases := []struct {
		name   string
		subnet *pb.Subnetwork
	}{
		{
			name: "IPV6_ONLY rejects ipCidrRange",
			subnet: &pb.Subnetwork{
				Name:           PtrTo("bad-cidr"),
				Network:        PtrTo(testNetworkSelfLink),
				StackType:      PtrTo("IPV6_ONLY"),
				Ipv6AccessType: PtrTo("EXTERNAL"),
				IpCidrRange:    PtrTo("10.0.0.0/24"),
			},
		},
		{
			name: "IPV6_ONLY rejects reservedInternalRange",
			subnet: &pb.Subnetwork{
				Name:                  PtrTo("bad-reserved-range"),
				Network:               PtrTo(testNetworkSelfLink),
				StackType:             PtrTo("IPV6_ONLY"),
				Ipv6AccessType:        PtrTo("EXTERNAL"),
				ReservedInternalRange: PtrTo("networkconnectivity.googleapis.com/projects/test-project/locations/global/internalRanges/my-range"),
			},
		},
		{
			name: "IPV6_ONLY rejects ENABLE_BIDIRECTIONAL_ACCESS_TO_GOOGLE",
			subnet: &pb.Subnetwork{
				Name:                    PtrTo("bad-pv6-bi"),
				Network:                 PtrTo(testNetworkSelfLink),
				StackType:               PtrTo("IPV6_ONLY"),
				Ipv6AccessType:          PtrTo("EXTERNAL"),
				PrivateIpv6GoogleAccess: PtrTo("ENABLE_BIDIRECTIONAL_ACCESS_TO_GOOGLE"),
			},
		},
		{
			name: "IPV6_ONLY rejects ENABLE_OUTBOUND_VM_ACCESS_TO_GOOGLE",
			subnet: &pb.Subnetwork{
				Name:                    PtrTo("bad-pv6-out"),
				Network:                 PtrTo(testNetworkSelfLink),
				StackType:               PtrTo("IPV6_ONLY"),
				Ipv6AccessType:          PtrTo("EXTERNAL"),
				PrivateIpv6GoogleAccess: PtrTo("ENABLE_OUTBOUND_VM_ACCESS_TO_GOOGLE"),
			},
		},
		{
			name: "IPV6_ONLY rejects missing ipv6AccessType",
			subnet: &pb.Subnetwork{
				Name:      PtrTo("missing-access"),
				Network:   PtrTo(testNetworkSelfLink),
				StackType: PtrTo("IPV6_ONLY"),
			},
		},
		{
			name: "IPV6_ONLY rejects invalid ipv6AccessType",
			subnet: &pb.Subnetwork{
				Name:           PtrTo("invalid-access"),
				Network:        PtrTo(testNetworkSelfLink),
				StackType:      PtrTo("IPV6_ONLY"),
				Ipv6AccessType: PtrTo("UNKNOWN"),
			},
		},
		{
			name: "IPV4_ONLY rejects missing ipCidrRange without reservedInternalRange",
			subnet: &pb.Subnetwork{
				Name:      PtrTo("ipv4-missing-cidr"),
				Network:   PtrTo(testNetworkSelfLink),
				StackType: PtrTo("IPV4_ONLY"),
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			server, ctx := newTestSubnetsServer(t)
			_, err := server.Insert(ctx, &pb.InsertSubnetworkRequest{
				Project:            "test-project",
				Region:             "us-central1",
				SubnetworkResource: tc.subnet,
			})
			if status.Code(err) != codes.InvalidArgument {
				t.Errorf("Insert() code = %v (err=%v), want %v", status.Code(err), err, codes.InvalidArgument)
			}
		})
	}
}

func TestSubnetsV1_InsertIpv4ReservedInternalRange(t *testing.T) {
	server, ctx := newTestSubnetsServer(t)

	_, err := server.Insert(ctx, &pb.InsertSubnetworkRequest{
		Project: "test-project",
		Region:  "us-central1",
		SubnetworkResource: &pb.Subnetwork{
			Name:                  PtrTo("ipv4-reserved"),
			Network:               PtrTo(testNetworkSelfLink),
			ReservedInternalRange: PtrTo("networkconnectivity.googleapis.com/projects/test-project/locations/global/internalRanges/my-range"),
		},
	})
	if err != nil {
		t.Fatalf("Insert() unexpected error: %v", err)
	}

	got, err := server.Get(ctx, &pb.GetSubnetworkRequest{
		Project:    "test-project",
		Region:     "us-central1",
		Subnetwork: "ipv4-reserved",
	})
	if err != nil {
		t.Fatalf("Get() unexpected error: %v", err)
	}

	if got.GetStackType() != "IPV4_ONLY" {
		t.Errorf("StackType = %q, want %q", got.GetStackType(), "IPV4_ONLY")
	}
	if got.GetIpCidrRange() == "" {
		t.Errorf("IpCidrRange is empty, want resolved CIDR")
	}
	if got.GetGatewayAddress() == "" {
		t.Errorf("GatewayAddress is empty, want calculated IPv4 gateway")
	}
}

func TestSubnetsV1_PatchIpv6OnlyLogConfigAndRestrictions(t *testing.T) {
	server, ctx := newTestSubnetsServer(t)

	_, err := server.Insert(ctx, &pb.InsertSubnetworkRequest{
		Project: "test-project",
		Region:  "us-central1",
		SubnetworkResource: &pb.Subnetwork{
			Name:           PtrTo("ipv6-patch"),
			Network:        PtrTo(testNetworkSelfLink),
			StackType:      PtrTo("IPV6_ONLY"),
			Ipv6AccessType: PtrTo("EXTERNAL"),
		},
	})
	if err != nil {
		t.Fatalf("Insert() unexpected error: %v", err)
	}

	// Valid Patch: enable logConfig
	_, err = server.Patch(ctx, &pb.PatchSubnetworkRequest{
		Project:    "test-project",
		Region:     "us-central1",
		Subnetwork: "ipv6-patch",
		SubnetworkResource: &pb.Subnetwork{
			LogConfig: &pb.SubnetworkLogConfig{
				Enable:              PtrTo(true),
				AggregationInterval: PtrTo("INTERVAL_10_MIN"),
				FlowSampling:        PtrTo(float32(0.5)),
				Metadata:            PtrTo("INCLUDE_ALL_METADATA"),
				FilterExpr:          PtrTo("true"),
			},
		},
	})
	if err != nil {
		t.Fatalf("Patch(logConfig) unexpected error: %v", err)
	}

	got, err := server.Get(ctx, &pb.GetSubnetworkRequest{
		Project:    "test-project",
		Region:     "us-central1",
		Subnetwork: "ipv6-patch",
	})
	if err != nil {
		t.Fatalf("Get() unexpected error: %v", err)
	}
	if !got.GetEnableFlowLogs() {
		t.Errorf("EnableFlowLogs = false, want true")
	}
	if got.GetLogConfig().GetAggregationInterval() != "INTERVAL_10_MIN" {
		t.Errorf("LogConfig.AggregationInterval = %q, want %q", got.GetLogConfig().GetAggregationInterval(), "INTERVAL_10_MIN")
	}
	if got.GetLogConfig().GetFlowSampling() != 0.5 {
		t.Errorf("LogConfig.FlowSampling = %v, want 0.5", got.GetLogConfig().GetFlowSampling())
	}
	if got.GetLogConfig().GetMetadata() != "INCLUDE_ALL_METADATA" {
		t.Errorf("LogConfig.Metadata = %q, want %q", got.GetLogConfig().GetMetadata(), "INCLUDE_ALL_METADATA")
	}

	// Invalid Patch: enabling privateIpv6GoogleAccess on IPV6_ONLY
	_, err = server.Patch(ctx, &pb.PatchSubnetworkRequest{
		Project:    "test-project",
		Region:     "us-central1",
		Subnetwork: "ipv6-patch",
		SubnetworkResource: &pb.Subnetwork{
			StackType:               PtrTo("IPV6_ONLY"),
			Ipv6AccessType:          PtrTo("EXTERNAL"),
			PrivateIpv6GoogleAccess: PtrTo("ENABLE_BIDIRECTIONAL_ACCESS_TO_GOOGLE"),
		},
	})
	if status.Code(err) != codes.InvalidArgument {
		t.Errorf("Patch(privateIpv6GoogleAccess on IPV6_ONLY) code = %v, want %v", status.Code(err), codes.InvalidArgument)
	}

	// Invalid Patch: changing stackType from IPV6_ONLY -> IPV4_IPV6
	_, err = server.Patch(ctx, &pb.PatchSubnetworkRequest{
		Project:    "test-project",
		Region:     "us-central1",
		Subnetwork: "ipv6-patch",
		SubnetworkResource: &pb.Subnetwork{
			StackType: PtrTo("IPV4_IPV6"),
		},
	})
	if status.Code(err) != codes.InvalidArgument {
		t.Errorf("Patch(stackType IPV6_ONLY -> IPV4_IPV6) code = %v, want %v", status.Code(err), codes.InvalidArgument)
	}

	// Invalid Patch: changing ipv6AccessType once set
	_, err = server.Patch(ctx, &pb.PatchSubnetworkRequest{
		Project:    "test-project",
		Region:     "us-central1",
		Subnetwork: "ipv6-patch",
		SubnetworkResource: &pb.Subnetwork{
			Ipv6AccessType: PtrTo("INTERNAL"),
		},
	})
	if status.Code(err) != codes.InvalidArgument {
		t.Errorf("Patch(ipv6AccessType EXTERNAL -> INTERNAL) code = %v, want %v", status.Code(err), codes.InvalidArgument)
	}
}

func TestSubnetsV1_PatchStackTypeTransitionsFromIpv4Only(t *testing.T) {
	server, ctx := newTestSubnetsServer(t)

	_, err := server.Insert(ctx, &pb.InsertSubnetworkRequest{
		Project: "test-project",
		Region:  "us-central1",
		SubnetworkResource: &pb.Subnetwork{
			Name:        PtrTo("ipv4-subnet"),
			Network:     PtrTo(testNetworkSelfLink),
			IpCidrRange: PtrTo("10.10.0.0/24"),
		},
	})
	if err != nil {
		t.Fatalf("Insert() unexpected error: %v", err)
	}

	// Invalid Patch: IPV4_ONLY -> IPV6_ONLY
	_, err = server.Patch(ctx, &pb.PatchSubnetworkRequest{
		Project:    "test-project",
		Region:     "us-central1",
		Subnetwork: "ipv4-subnet",
		SubnetworkResource: &pb.Subnetwork{
			StackType: PtrTo("IPV6_ONLY"),
		},
	})
	if status.Code(err) != codes.InvalidArgument {
		t.Errorf("Patch(stackType IPV4_ONLY -> IPV6_ONLY) code = %v, want %v", status.Code(err), codes.InvalidArgument)
	}

	// Valid Patch: IPV4_ONLY -> IPV4_IPV6 with EXTERNAL access type
	_, err = server.Patch(ctx, &pb.PatchSubnetworkRequest{
		Project:    "test-project",
		Region:     "us-central1",
		Subnetwork: "ipv4-subnet",
		SubnetworkResource: &pb.Subnetwork{
			StackType:      PtrTo("IPV4_IPV6"),
			Ipv6AccessType: PtrTo("EXTERNAL"),
		},
	})
	if err != nil {
		t.Fatalf("Patch(IPV4_ONLY -> IPV4_IPV6) unexpected error: %v", err)
	}

	got, err := server.Get(ctx, &pb.GetSubnetworkRequest{
		Project:    "test-project",
		Region:     "us-central1",
		Subnetwork: "ipv4-subnet",
	})
	if err != nil {
		t.Fatalf("Get() unexpected error: %v", err)
	}
	if got.GetStackType() != "IPV4_IPV6" {
		t.Errorf("StackType = %q, want %q", got.GetStackType(), "IPV4_IPV6")
	}
	if got.GetIpv6AccessType() != "EXTERNAL" {
		t.Errorf("Ipv6AccessType = %q, want %q", got.GetIpv6AccessType(), "EXTERNAL")
	}
	if got.GetExternalIpv6Prefix() == "" {
		t.Errorf("ExternalIpv6Prefix is empty, want non-empty after upgrading to IPV4_IPV6")
	}
}
