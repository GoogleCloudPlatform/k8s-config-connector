// Copyright 2022 Google LLC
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
	"fmt"
	"net"
	"strings"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/regions"
	pb "github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/generated/mockgcp/cloud/compute/v1"
	networkconnectivitypb "github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/generated/mockgcp/cloud/networkconnectivity/v1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
)

type SubnetsV1 struct {
	*MockService
	pb.UnimplementedSubnetworksServer
}

func (s *SubnetsV1) Get(ctx context.Context, req *pb.GetSubnetworkRequest) (*pb.Subnetwork, error) {
	name, err := s.newSubnetName(req.GetProject(), req.GetRegion(), req.GetSubnetwork())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.Subnetwork{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "The resource '%s' was not found", fqn)
		}
		return nil, err
	}

	return obj, nil
}

func (s *SubnetsV1) List(ctx context.Context, req *pb.ListSubnetworksRequest) (*pb.SubnetworkList, error) {
	name, err := s.newSubnetName(req.GetProject(), req.GetRegion(), "placeholder")
	if err != nil {
		return nil, err
	}

	findPrefix := strings.TrimSuffix(name.String(), "placeholder")

	response := &pb.SubnetworkList{}
	response.Id = PtrTo("0123456789")
	response.Kind = PtrTo("compute#subnetworkList")
	response.SelfLink = PtrTo(BuildComputeSelfLink(ctx, strings.TrimSuffix(findPrefix, "/")))

	findKind := (&pb.Subnetwork{}).ProtoReflect().Descriptor()
	if err := s.storage.List(ctx, findKind, storage.ListOptions{Prefix: findPrefix}, func(obj proto.Message) error {
		subnet := obj.(*pb.Subnetwork)
		isMatch, err := matchFilter(req.GetFilter(), subnet)
		if err != nil {
			return err
		}
		if isMatch {
			response.Items = append(response.Items, subnet)
		}
		return nil
	}); err != nil {
		return nil, err
	}

	return response, nil
}

func (s *SubnetsV1) AggregatedList(ctx context.Context, req *pb.AggregatedListSubnetworksRequest) (*pb.SubnetworkAggregatedList, error) {
	name, err := s.newSubnetName(req.GetProject(), "-", "-")
	if err != nil {
		return nil, err
	}

	if req.GetFilter() != "" {
		return nil, fmt.Errorf("filter %q not implemented by mockgcp", req.GetFilter())
	}

	findPrefix := strings.TrimSuffix(name.String(), "-/subnetworks/-")

	response := &pb.SubnetworkAggregatedList{}
	response.Id = PtrTo("0123456789")
	response.Kind = PtrTo("compute#subnetworkAggregatedList")
	response.SelfLink = PtrTo(BuildComputeSelfLink(ctx, fmt.Sprintf("projects/%s/aggregated/subnetworks", name.Project.ID)))
	response.Items = make(map[string]*pb.SubnetworksScopedList)

	// Add empty lists for all regions and zones (and global).
	response.Items["global"] = &pb.SubnetworksScopedList{}
	for _, region := range regions.GetAllRegions(ctx) {
		response.Items["regions/"+region.Name] = &pb.SubnetworksScopedList{}

		for _, zone := range region.Zones(ctx) {
			response.Items["zones/"+zone] = &pb.SubnetworksScopedList{}
		}
	}

	// Actually populate the lists
	findKind := (&pb.Subnetwork{}).ProtoReflect().Descriptor()
	if err := s.storage.List(ctx, findKind, storage.ListOptions{Prefix: findPrefix}, func(obj proto.Message) error {
		subnet := obj.(*pb.Subnetwork)

		key := fmt.Sprintf("regions/%s", lastComponent(subnet.GetRegion()))
		scopedList := response.Items[key]
		scopedList.Subnetworks = append(scopedList.Subnetworks, subnet)

		return nil
	}); err != nil {
		return nil, err
	}

	// Add a warning if there are no subnets in a region or zone.
	for name, scopedList := range response.Items {
		if len(scopedList.Subnetworks) != 0 {
			continue
		}

		scopedList.Warning = &pb.Warning{
			Code:    PtrTo("NO_RESULTS_ON_PAGE"),
			Message: PtrTo(fmt.Sprintf("No results for the scope '%s'.", name)),
			Data: []*pb.Data{
				{
					Key:   PtrTo("scope"),
					Value: PtrTo(name),
				},
			},
		}
	}

	return response, nil
}

func (s *SubnetsV1) Insert(ctx context.Context, req *pb.InsertSubnetworkRequest) (*pb.Operation, error) {
	name, err := s.newSubnetName(req.GetProject(), req.GetRegion(), req.GetSubnetworkResource().GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	id := s.generateID()

	obj := proto.CloneOf(req.GetSubnetworkResource())
	obj.SelfLink = PtrTo(BuildComputeSelfLink(ctx, fqn))
	obj.CreationTimestamp = PtrTo(s.nowString())
	obj.Id = &id
	obj.Kind = PtrTo("compute#subnetwork")
	if obj.LogConfig != nil && obj.LogConfig.Enable != nil {
		obj.EnableFlowLogs = PtrTo(obj.LogConfig.GetEnable())
	} else if obj.EnableFlowLogs == nil {
		obj.EnableFlowLogs = PtrTo(false)
	}
	if obj.LogConfig == nil {
		obj.LogConfig = &pb.SubnetworkLogConfig{
			Enable: PtrTo(false),
		}
	}
	if obj.PrivateIpGoogleAccess == nil {
		obj.PrivateIpGoogleAccess = PtrTo(false)
	}
	if obj.PrivateIpv6GoogleAccess == nil {
		obj.PrivateIpv6GoogleAccess = PtrTo("DISABLE_GOOGLE_ACCESS")
	}
	if obj.Purpose == nil {
		obj.Purpose = PtrTo("PRIVATE")
	}
	obj.Region = PtrTo(BuildComputeSelfLink(ctx, fmt.Sprintf("projects/%s/regions/%s", name.Project.ID, name.Region)))
	if obj.StackType == nil && obj.GetPurpose() != "PRIVATE_NAT" {
		obj.StackType = PtrTo("IPV4_ONLY")
	}
	networkName, err := s.parseNetworkSelfLink(obj.GetNetwork())
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "network %q is not valid", obj.GetNetwork())
	}
	obj.Network = PtrTo(BuildComputeSelfLink(ctx, fmt.Sprintf("projects/%s/global/networks/%s", networkName.Project.ID, networkName.Name)))

	if obj.GetIpCidrRange() == "" && obj.GetReservedInternalRange() != "" {
		if cidr, ok := s.getInternalRangeCidr(ctx, obj.GetReservedInternalRange()); ok {
			obj.IpCidrRange = PtrTo(cidr)
		} else {
			obj.IpCidrRange = PtrTo("10.128.0.0/20")
		}
	}
	for i, sec := range obj.SecondaryIpRanges {
		if sec.GetIpCidrRange() == "" && sec.GetReservedInternalRange() != "" {
			if cidr, ok := s.getInternalRangeCidr(ctx, sec.GetReservedInternalRange()); ok {
				sec.IpCidrRange = PtrTo(cidr)
			} else {
				sec.IpCidrRange = PtrTo(fmt.Sprintf("10.129.%d.0/24", i))
			}
		}
	}

	// Expand top-level reservedInternalRange
	if obj.GetReservedInternalRange() != "" {
		obj.ReservedInternalRange = PtrTo(expandNetworkConnectivityLink(obj.GetReservedInternalRange()))
	}

	// Expand reservedInternalRange in secondaryIpRanges
	for _, sec := range obj.SecondaryIpRanges {
		if sec.GetReservedInternalRange() != "" {
			sec.ReservedInternalRange = PtrTo(expandNetworkConnectivityLink(sec.GetReservedInternalRange()))
		}
	}

	if obj.GetStackType() == "IPV6_ONLY" {
		if obj.GetIpCidrRange() != "" || obj.GetReservedInternalRange() != "" {
			return nil, status.Errorf(codes.InvalidArgument, "Subnetworks with IPV6_ONLY stack type do not support specifying IP CIDR range.")
		}
		if pv6 := obj.GetPrivateIpv6GoogleAccess(); pv6 != "" && pv6 != "DISABLE_GOOGLE_ACCESS" {
			return nil, status.Errorf(codes.InvalidArgument, "Subnetworks with IPV6_ONLY stack type do not support private IPv6 google access.")
		}
		if obj.GetIpv6AccessType() != "EXTERNAL" && obj.GetIpv6AccessType() != "INTERNAL" {
			return nil, status.Errorf(codes.InvalidArgument, "Subnetworks with IPV6_ONLY stack type must specify ipv6AccessType as EXTERNAL or INTERNAL.")
		}
		obj.GatewayAddress = PtrTo("10.0.0.1")
		obj.IpCidrRange = PtrTo("")
		obj.Ipv6GceEndpoint = PtrTo("VM_AND_FR")
	} else {
		cidrIP, _, err := net.ParseCIDR(obj.GetIpCidrRange())
		if err != nil {
			return nil, status.Errorf(codes.InvalidArgument, "ipCidrRange %q is not valid", obj.GetIpCidrRange())
		}
		cidrIP = cidrIP.To4()
		if cidrIP == nil {
			return nil, status.Errorf(codes.InvalidArgument, "ipCidrRange %q is not valid", obj.GetIpCidrRange())
		}
		gatewayAddress := make(net.IP, len(cidrIP))
		copy(gatewayAddress, cidrIP)
		gatewayAddress[3] = 1
		obj.GatewayAddress = PtrTo(gatewayAddress.String())
	}

	populateSubnetworkIpv6Prefix(obj)

	if obj.AllowSubnetCidrRoutesOverlap == nil {
		obj.AllowSubnetCidrRoutesOverlap = PtrTo(false)
	}
	obj.Fingerprint = PtrTo(computeFingerprint(obj))
	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	// Add the subnetwork to the list in the network
	{
		networkFQN := networkName.String()
		network := &pb.Network{}
		if err := s.storage.Get(ctx, networkFQN, network); err != nil {
			return nil, err
		}

		network.Subnetworks = append(network.Subnetworks, obj.GetSelfLink())

		if err := s.storage.Update(ctx, networkFQN, network); err != nil {
			return nil, err
		}
	}

	op := &pb.Operation{
		TargetId:      obj.Id,
		TargetLink:    obj.SelfLink,
		OperationType: PtrTo("insert"),
		User:          PtrTo("user@example.com"),
	}
	return s.startRegionalLRO(ctx, name.Project.ID, name.Region, op, func() (proto.Message, error) {
		return obj, nil
	})
}

func (s *SubnetsV1) Delete(ctx context.Context, req *pb.DeleteSubnetworkRequest) (*pb.Operation, error) {
	name, err := s.newSubnetName(req.GetProject(), req.GetRegion(), req.GetSubnetwork())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	existing := &pb.Subnetwork{}
	if err := s.storage.Get(ctx, fqn, existing); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "The resource '%s' was not found", fqn)
		}
		return nil, err
	}

	networkName, err := s.parseNetworkSelfLink(existing.GetNetwork())
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "network %q is not valid", existing.GetNetwork())
	}

	deleted := &pb.Subnetwork{}
	if err := s.storage.Delete(ctx, fqn, deleted); err != nil {
		return nil, err
	}

	// Remove the subnetwork from the list in the network
	{
		networkFQN := networkName.String()
		network := &pb.Network{}
		if err := s.storage.Get(ctx, networkFQN, network); err != nil {
			if status.Code(err) == codes.NotFound {
				// Parent network already deleted, skip updating its subnetworks list
			} else {
				return nil, err
			}
		} else {
			network.Subnetworks, _ = removeFromSlice(network.Subnetworks, deleted.GetSelfLink())
			if err := s.storage.Update(ctx, networkFQN, network); err != nil {
				return nil, err
			}
		}
	}

	op := &pb.Operation{
		TargetId:      deleted.Id,
		TargetLink:    deleted.SelfLink,
		OperationType: PtrTo("delete"),
		User:          PtrTo("user@example.com"),
	}
	return s.startRegionalLRO(ctx, name.Project.ID, name.Region, op, func() (proto.Message, error) {
		return deleted, nil
	})
}

func (s *SubnetsV1) SetPrivateIpGoogleAccess(ctx context.Context, req *pb.SetPrivateIpGoogleAccessSubnetworkRequest) (*pb.Operation, error) {
	name, err := s.newSubnetName(req.GetProject(), req.GetRegion(), req.GetSubnetwork())
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	obj := &pb.Subnetwork{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		return nil, err
	}

	obj.PrivateIpGoogleAccess = PtrTo(req.GetSubnetworksSetPrivateIpGoogleAccessRequestResource().GetPrivateIpGoogleAccess())

	if err := s.storage.Update(ctx, fqn, obj); err != nil {
		return nil, err
	}

	op := &pb.Operation{
		TargetId:      obj.Id,
		TargetLink:    obj.SelfLink,
		OperationType: PtrTo("setPrivateIpGoogleAccess"),
		User:          PtrTo("user@example.com"),
	}
	return s.startRegionalLRO(ctx, name.Project.ID, name.Region, op, func() (proto.Message, error) {
		return obj, nil
	})
}

func (s *SubnetsV1) Patch(ctx context.Context, req *pb.PatchSubnetworkRequest) (*pb.Operation, error) {
	name, err := s.newSubnetName(req.GetProject(), req.GetRegion(), req.GetSubnetwork())
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	obj := &pb.Subnetwork{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		return nil, err
	}

	if patch := req.GetSubnetworkResource(); patch != nil {
		if patch.Description != nil {
			obj.Description = patch.Description
		}
		if patch.PrivateIpGoogleAccess != nil {
			obj.PrivateIpGoogleAccess = patch.PrivateIpGoogleAccess
		}
		if patch.Role != nil {
			obj.Role = patch.Role
		}
		if patch.LogConfig != nil {
			obj.LogConfig = patch.LogConfig
		}
		if patch.EnableFlowLogs != nil {
			obj.EnableFlowLogs = patch.EnableFlowLogs
		}
		if patch.SecondaryIpRanges != nil {
			obj.SecondaryIpRanges = patch.SecondaryIpRanges
			for i, sec := range obj.SecondaryIpRanges {
				if sec.GetIpCidrRange() == "" && sec.GetReservedInternalRange() != "" {
					if cidr, ok := s.getInternalRangeCidr(ctx, sec.GetReservedInternalRange()); ok {
						sec.IpCidrRange = PtrTo(cidr)
					} else {
						sec.IpCidrRange = PtrTo(fmt.Sprintf("10.129.%d.0/24", i))
					}
				}
			}
		}
		if patch.StackType != nil && patch.GetStackType() != obj.GetStackType() {
			if obj.GetStackType() == "IPV6_ONLY" || patch.GetStackType() == "IPV6_ONLY" {
				return nil, status.Errorf(codes.InvalidArgument, "Changing stackType between %q and %q is not supported.", obj.GetStackType(), patch.GetStackType())
			}
			obj.StackType = patch.StackType
		}
		if patch.Ipv6AccessType != nil && patch.GetIpv6AccessType() != obj.GetIpv6AccessType() {
			if obj.GetIpv6AccessType() != "" {
				return nil, status.Errorf(codes.InvalidArgument, "Changing ipv6AccessType from %q to %q is not supported.", obj.GetIpv6AccessType(), patch.GetIpv6AccessType())
			}
			obj.Ipv6AccessType = patch.Ipv6AccessType
		}
		populateSubnetworkIpv6Prefix(obj)
		if patch.PrivateIpv6GoogleAccess != nil {
			if obj.GetStackType() == "IPV6_ONLY" && patch.GetPrivateIpv6GoogleAccess() != "" && patch.GetPrivateIpv6GoogleAccess() != "DISABLE_GOOGLE_ACCESS" {
				return nil, status.Errorf(codes.InvalidArgument, "Subnetworks with IPV6_ONLY stack type do not support private IPv6 google access.")
			}
			obj.PrivateIpv6GoogleAccess = patch.PrivateIpv6GoogleAccess
		}
		if patch.LogConfig != nil {
			obj.LogConfig = proto.CloneOf(patch.LogConfig)
			if obj.LogConfig.Enable != nil {
				obj.EnableFlowLogs = PtrTo(obj.LogConfig.GetEnable())
			}
		}
	}

	// Expand top-level reservedInternalRange
	if obj.GetReservedInternalRange() != "" {
		obj.ReservedInternalRange = PtrTo(expandNetworkConnectivityLink(obj.GetReservedInternalRange()))
	}

	// Expand reservedInternalRange in secondaryIpRanges
	for _, sec := range obj.SecondaryIpRanges {
		if sec.GetReservedInternalRange() != "" {
			sec.ReservedInternalRange = PtrTo(expandNetworkConnectivityLink(sec.GetReservedInternalRange()))
		}
	}

	if err := s.storage.Update(ctx, fqn, obj); err != nil {
		return nil, err
	}

	op := &pb.Operation{
		TargetId:      obj.Id,
		TargetLink:    obj.SelfLink,
		OperationType: PtrTo("patch"),
		User:          PtrTo("user@example.com"),
	}
	if patch := req.GetSubnetworkResource(); patch != nil && patch.SecondaryIpRanges == nil {
		op.Progress = PtrTo(int32(100))
		op.Status = PtrTo(pb.Operation_DONE)
		op.EndTime = PtrTo(formatTime(time.Now()))
	}
	return s.startRegionalLRO(ctx, name.Project.ID, name.Region, op, func() (proto.Message, error) {
		return obj, nil
	})
}

type subnetName struct {
	Project *projects.ProjectData
	Region  string
	Name    string
}

func (n *subnetName) String() string {
	return "projects/" + n.Project.ID + "/regions/" + n.Region + "/subnetworks/" + n.Name
}

// parseSubnetName parses a string into a subnetName.
// The expected form is `projects/*/regions/*/subnetworks/*`.
func (s *MockService) parseSubnetName(name string) (*subnetName, error) {
	tokens := strings.Split(name, "/")

	if len(tokens) == 6 && tokens[0] == "projects" && tokens[2] == "regions" && tokens[4] == "subnetworks" {
		return s.newSubnetName(tokens[1], tokens[3], tokens[5])
	} else {
		return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
	}
}

// parseSubnetSelfLink parses a selfLink string into a subnetName.
// The expected form is `https://www.googleapis.com/compute/{version}/projects/*/regions/*/subnetworks/*`.
func (s *MockService) parseSubnetSelfLink(selfLink string) (*subnetName, error) {
	name := selfLink
	name = strings.TrimPrefix(name, "https://www.googleapis.com/compute/beta/")
	name = strings.TrimPrefix(name, "https://www.googleapis.com/compute/v1/")
	name = strings.TrimPrefix(name, "https://compute.googleapis.com/compute/v1/")

	return s.parseSubnetName(name)
}

// newSubnetName builds a normalized subnetName from the constituent parts.
func (s *MockService) newSubnetName(project string, region string, name string) (*subnetName, error) {
	projectObj, err := s.Projects.GetProjectByID(project)
	if err != nil {
		return nil, err
	}

	return &subnetName{
		Project: projectObj,
		Region:  region,
		Name:    name,
	}, nil
}

func removeFromSlice[T comparable](s []T, removeValue T) ([]T, bool) {
	var keep []T
	removed := false
	for _, t := range s {
		if t == removeValue {
			removed = true
			continue
		}
		keep = append(keep, t)
	}
	return keep, removed
}

func (s *SubnetsV1) getInternalRangeCidr(ctx context.Context, reservedRange string) (string, bool) {
	if reservedRange == "" {
		return "", false
	}
	idx := strings.Index(reservedRange, "projects/")
	if idx == -1 {
		return "", false
	}
	fqn := reservedRange[idx:]

	internalRange := &networkconnectivitypb.InternalRange{}
	if err := s.storage.Get(ctx, fqn, internalRange); err != nil {
		return "", false
	}
	return internalRange.GetIpCidrRange(), true
}

func expandNetworkConnectivityLink(link string) string {
	if link == "" {
		return ""
	}
	if strings.HasPrefix(link, "https://") {
		return link
	}
	trimmed := strings.TrimPrefix(link, "networkconnectivity.googleapis.com/")
	trimmed = strings.TrimPrefix(trimmed, "networkconnectivity.googleapis.com/v1/")
	trimmed = strings.TrimPrefix(trimmed, "/")
	if strings.HasPrefix(trimmed, "projects/") {
		return "https://networkconnectivity.googleapis.com/v1/" + trimmed
	}
	return link
}

func populateSubnetworkIpv6Prefix(obj *pb.Subnetwork) {
	if obj.GetStackType() != "IPV4_IPV6" && obj.GetStackType() != "IPV6_ONLY" {
		return
	}
	switch obj.GetIpv6AccessType() {
	case "EXTERNAL":
		if obj.ExternalIpv6Prefix == nil {
			obj.ExternalIpv6Prefix = PtrTo("2600:1900:4001:293:0:0:0:0/64")
		}
		if len(obj.SystemReservedExternalIpv6Ranges) == 0 {
			obj.SystemReservedExternalIpv6Ranges = []string{
				"2600:1900:4001:293:0:0:0:0/96",
				"2600:1900:4001:293:ffff:ffff:0:0/96",
			}
		}
	case "INTERNAL":
		if obj.InternalIpv6Prefix == nil {
			obj.InternalIpv6Prefix = PtrTo("fd20:1234:5678:abcd::/64")
		}
	}
}
