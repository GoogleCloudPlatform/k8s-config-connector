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

package mockdomains

import (
	"context"
	"strings"
	"time"

	v1pb "google.golang.org/genproto/googleapis/cloud/domains/v1"
	"google.golang.org/genproto/googleapis/longrunning"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type registrationName struct {
	Project      string
	Location     string
	Registration string
}

func (n *registrationName) String() string {
	return "projects/" + n.Project + "/locations/" + n.Location + "/registrations/" + n.Registration
}

func (n *registrationName) Parent() string {
	return "projects/" + n.Project + "/locations/" + n.Location
}

func parseRegistrationName(name string) (*registrationName, error) {
	tokens := strings.Split(name, "/")
	if len(tokens) == 6 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "registrations" {
		return &registrationName{
			Project:      tokens[1],
			Location:     tokens[3],
			Registration: tokens[5],
		}, nil
	}
	return nil, status.Errorf(codes.InvalidArgument, "invalid registration name %q", name)
}

type domainsServer struct {
	*MockService
	v1pb.UnimplementedDomainsServer
}

func (s *domainsServer) RegisterDomain(ctx context.Context, req *v1pb.RegisterDomainRequest) (*longrunning.Operation, error) {
	domainName := req.GetRegistration().GetDomainName()
	if domainName == "" {
		return nil, status.Errorf(codes.InvalidArgument, "domain_name is required")
	}

	fqn := req.GetParent() + "/registrations/" + domainName
	name, err := parseRegistrationName(fqn)
	if err != nil {
		return nil, err
	}

	obj := proto.Clone(req.GetRegistration()).(*v1pb.Registration)
	obj.Name = name.String()
	obj.DomainName = domainName
	now := time.Now()
	obj.CreateTime = timestamppb.New(now)
	obj.ExpireTime = timestamppb.New(now.AddDate(1, 0, 0))
	obj.State = v1pb.Registration_ACTIVE
	obj.SupportedPrivacy = []v1pb.ContactPrivacy{
		v1pb.ContactPrivacy_PRIVATE_CONTACT_DATA,
		v1pb.ContactPrivacy_REDACTED_CONTACT_DATA,
		v1pb.ContactPrivacy_PUBLIC_CONTACT_DATA,
	}

	if obj.GetManagementSettings() == nil {
		obj.ManagementSettings = &v1pb.ManagementSettings{
			RenewalMethod:     v1pb.ManagementSettings_AUTOMATIC_RENEWAL,
			TransferLockState: v1pb.TransferLockState_UNLOCKED,
		}
	} else if obj.GetManagementSettings().GetRenewalMethod() == v1pb.ManagementSettings_RENEWAL_METHOD_UNSPECIFIED {
		obj.ManagementSettings.RenewalMethod = v1pb.ManagementSettings_AUTOMATIC_RENEWAL
	}

	if dns := obj.GetDnsSettings().GetGoogleDomainsDns(); dns != nil {
		if len(dns.GetNameServers()) == 0 {
			dns.NameServers = []string{"ns-cloud-a1.googledomains.com", "ns-cloud-a2.googledomains.com"}
		}
	}

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	lroMetadata := &v1pb.OperationMetadata{
		CreateTime: timestamppb.New(now),
		Target:     fqn,
		Verb:       "registerDomain",
		ApiVersion: "v1",
	}
	return s.operations.StartLRO(ctx, req.GetParent(), lroMetadata, func() (protoreflect.ProtoMessage, error) {
		lroMetadata.EndTime = timestamppb.New(time.Now())
		return proto.Clone(obj).(*v1pb.Registration), nil
	})
}

func (s *domainsServer) GetRegistration(ctx context.Context, req *v1pb.GetRegistrationRequest) (*v1pb.Registration, error) {
	name, err := parseRegistrationName(req.GetName())
	if err != nil {
		return nil, err
	}
	fqn := name.String()
	obj := &v1pb.Registration{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Registration %q was not found", fqn)
		}
		return nil, err
	}
	return obj, nil
}

func (s *domainsServer) UpdateRegistration(ctx context.Context, req *v1pb.UpdateRegistrationRequest) (*longrunning.Operation, error) {
	name, err := parseRegistrationName(req.GetRegistration().GetName())
	if err != nil {
		return nil, err
	}
	fqn := name.String()
	obj := &v1pb.Registration{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		return nil, err
	}

	updated := proto.Clone(obj).(*v1pb.Registration)
	paths := req.GetUpdateMask().GetPaths()
	if len(paths) == 0 {
		updated = proto.Clone(req.GetRegistration()).(*v1pb.Registration)
		updated.Name = obj.Name
		updated.CreateTime = obj.CreateTime
		updated.ExpireTime = obj.ExpireTime
		updated.State = obj.State
		updated.SupportedPrivacy = obj.SupportedPrivacy
	} else {
		for _, path := range paths {
			switch path {
			case "labels":
				updated.Labels = req.GetRegistration().GetLabels()
			case "management_settings", "managementSettings":
				updated.ManagementSettings = req.GetRegistration().GetManagementSettings()
			case "management_settings.transfer_lock_state", "managementSettings.transferLockState":
				if updated.ManagementSettings == nil {
					updated.ManagementSettings = &v1pb.ManagementSettings{}
				}
				updated.ManagementSettings.TransferLockState = req.GetRegistration().GetManagementSettings().GetTransferLockState()
			case "dns_settings", "dnsSettings":
				updated.DnsSettings = req.GetRegistration().GetDnsSettings()
			case "contact_settings", "contactSettings":
				updated.ContactSettings = req.GetRegistration().GetContactSettings()
			default:
				return nil, status.Errorf(codes.InvalidArgument, "field %q is not supported in update_mask", path)
			}
		}
	}

	if err := s.storage.Update(ctx, fqn, updated); err != nil {
		return nil, err
	}

	lroMetadata := &v1pb.OperationMetadata{
		CreateTime: timestamppb.New(time.Now()),
		Target:     fqn,
		Verb:       "updateRegistration",
		ApiVersion: "v1",
	}
	return s.operations.StartLRO(ctx, name.Parent(), lroMetadata, func() (protoreflect.ProtoMessage, error) {
		lroMetadata.EndTime = timestamppb.New(time.Now())
		return proto.Clone(updated).(*v1pb.Registration), nil
	})
}

func (s *domainsServer) ConfigureManagementSettings(ctx context.Context, req *v1pb.ConfigureManagementSettingsRequest) (*longrunning.Operation, error) {
	name, err := parseRegistrationName(req.GetRegistration())
	if err != nil {
		return nil, err
	}
	fqn := name.String()
	obj := &v1pb.Registration{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		return nil, err
	}

	updated := proto.Clone(obj).(*v1pb.Registration)
	if updated.ManagementSettings == nil {
		updated.ManagementSettings = &v1pb.ManagementSettings{}
	}
	if req.GetManagementSettings() != nil {
		updated.ManagementSettings.TransferLockState = req.GetManagementSettings().GetTransferLockState()
	}

	if err := s.storage.Update(ctx, fqn, updated); err != nil {
		return nil, err
	}

	lroMetadata := &v1pb.OperationMetadata{
		CreateTime: timestamppb.New(time.Now()),
		Target:     fqn,
		Verb:       "configureManagementSettings",
		ApiVersion: "v1",
	}
	return s.operations.StartLRO(ctx, name.Parent(), lroMetadata, func() (protoreflect.ProtoMessage, error) {
		lroMetadata.EndTime = timestamppb.New(time.Now())
		return proto.Clone(updated).(*v1pb.Registration), nil
	})
}

func (s *domainsServer) ConfigureDnsSettings(ctx context.Context, req *v1pb.ConfigureDnsSettingsRequest) (*longrunning.Operation, error) {
	name, err := parseRegistrationName(req.GetRegistration())
	if err != nil {
		return nil, err
	}
	fqn := name.String()
	obj := &v1pb.Registration{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		return nil, err
	}

	updated := proto.Clone(obj).(*v1pb.Registration)
	updated.DnsSettings = req.GetDnsSettings()

	if err := s.storage.Update(ctx, fqn, updated); err != nil {
		return nil, err
	}

	lroMetadata := &v1pb.OperationMetadata{
		CreateTime: timestamppb.New(time.Now()),
		Target:     fqn,
		Verb:       "configureDnsSettings",
		ApiVersion: "v1",
	}
	return s.operations.StartLRO(ctx, name.Parent(), lroMetadata, func() (protoreflect.ProtoMessage, error) {
		lroMetadata.EndTime = timestamppb.New(time.Now())
		return proto.Clone(updated).(*v1pb.Registration), nil
	})
}

func (s *domainsServer) ConfigureContactSettings(ctx context.Context, req *v1pb.ConfigureContactSettingsRequest) (*longrunning.Operation, error) {
	name, err := parseRegistrationName(req.GetRegistration())
	if err != nil {
		return nil, err
	}
	fqn := name.String()
	obj := &v1pb.Registration{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		return nil, err
	}

	updated := proto.Clone(obj).(*v1pb.Registration)
	updated.ContactSettings = req.GetContactSettings()

	if err := s.storage.Update(ctx, fqn, updated); err != nil {
		return nil, err
	}

	lroMetadata := &v1pb.OperationMetadata{
		CreateTime: timestamppb.New(time.Now()),
		Target:     fqn,
		Verb:       "configureContactSettings",
		ApiVersion: "v1",
	}
	return s.operations.StartLRO(ctx, name.Parent(), lroMetadata, func() (protoreflect.ProtoMessage, error) {
		lroMetadata.EndTime = timestamppb.New(time.Now())
		return proto.Clone(updated).(*v1pb.Registration), nil
	})
}

func (s *domainsServer) DeleteRegistration(ctx context.Context, req *v1pb.DeleteRegistrationRequest) (*longrunning.Operation, error) {
	name, err := parseRegistrationName(req.GetName())
	if err != nil {
		return nil, err
	}
	fqn := name.String()
	oldObj := &v1pb.Registration{}
	if err := s.storage.Delete(ctx, fqn, oldObj); err != nil {
		return nil, err
	}

	lroMetadata := &v1pb.OperationMetadata{
		CreateTime: timestamppb.New(time.Now()),
		Target:     fqn,
		Verb:       "deleteRegistration",
		ApiVersion: "v1",
	}
	return s.operations.StartLRO(ctx, name.Parent(), lroMetadata, func() (protoreflect.ProtoMessage, error) {
		lroMetadata.EndTime = timestamppb.New(time.Now())
		return &emptypb.Empty{}, nil
	})
}
