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

package mockcloudcontrolspartner

import (
	"context"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
	apierrors "k8s.io/apimachinery/pkg/api/errors"

	pb "cloud.google.com/go/cloudcontrolspartner/apiv1/cloudcontrolspartnerpb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
)

type cloudControlsPartnerServer struct {
	*MockService
	pb.UnimplementedCloudControlsPartnerCoreServer
}

func (s *cloudControlsPartnerServer) GetCustomer(ctx context.Context, req *pb.GetCustomerRequest) (*pb.Customer, error) {
	name, err := s.parseCustomerName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	obj := &pb.Customer{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if apierrors.IsNotFound(err) {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	return obj, nil
}

func (s *cloudControlsPartnerServer) CreateCustomer(ctx context.Context, req *pb.CreateCustomerRequest) (*pb.Customer, error) {
	customerID := req.GetCustomerId()
	if customerID == "" && req.GetCustomer() != nil {
		tokens := strings.Split(req.GetCustomer().GetName(), "/")
		if len(tokens) == 6 && tokens[4] == "customers" {
			customerID = tokens[5]
		}
	}
	if customerID == "" {
		return nil, status.Errorf(codes.InvalidArgument, "customer_id is required")
	}

	reqName := req.GetParent() + "/customers/" + customerID
	name, err := s.parseCustomerName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := proto.Clone(req.GetCustomer()).(*pb.Customer)
	obj.Name = fqn
	if obj.GetCustomerOnboardingState() == nil {
		obj.CustomerOnboardingState = &pb.CustomerOnboardingState{}
	}
	if obj.GetOrganizationDomain() == "" {
		obj.OrganizationDomain = "example.com"
	}

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	return obj, nil
}

func (s *cloudControlsPartnerServer) UpdateCustomer(ctx context.Context, req *pb.UpdateCustomerRequest) (*pb.Customer, error) {
	if req.GetCustomer() == nil {
		return nil, status.Errorf(codes.InvalidArgument, "customer is required")
	}

	name, err := s.parseCustomerName(req.GetCustomer().GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	existing := &pb.Customer{}
	if err := s.storage.Get(ctx, fqn, existing); err != nil {
		if apierrors.IsNotFound(err) {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	paths := req.GetUpdateMask().GetPaths()
	if len(paths) == 0 {
		paths = []string{"display_name"}
	}

	for _, path := range paths {
		switch path {
		case "display_name", "displayName", "customer.display_name", "customer.displayName":
			existing.DisplayName = req.GetCustomer().GetDisplayName()
		}
	}

	if err := s.storage.Update(ctx, fqn, existing); err != nil {
		return nil, err
	}

	return existing, nil
}

func (s *cloudControlsPartnerServer) DeleteCustomer(ctx context.Context, req *pb.DeleteCustomerRequest) (*emptypb.Empty, error) {
	name, err := s.parseCustomerName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	existing := &pb.Customer{}
	if err := s.storage.Get(ctx, fqn, existing); err != nil {
		if apierrors.IsNotFound(err) {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	if err := s.storage.Delete(ctx, fqn, existing); err != nil {
		return nil, err
	}

	return &emptypb.Empty{}, nil
}

func (s *cloudControlsPartnerServer) ListCustomers(ctx context.Context, req *pb.ListCustomersRequest) (*pb.ListCustomersResponse, error) {
	prefix := req.GetParent() + "/customers/"

	res := &pb.ListCustomersResponse{}
	findKind := (&pb.Customer{}).ProtoReflect().Descriptor()
	if err := s.storage.List(ctx, findKind, storage.ListOptions{Prefix: prefix}, func(obj proto.Message) error {
		customer := obj.(*pb.Customer)
		res.Customers = append(res.Customers, customer)
		return nil
	}); err != nil {
		return nil, err
	}

	return res, nil
}
