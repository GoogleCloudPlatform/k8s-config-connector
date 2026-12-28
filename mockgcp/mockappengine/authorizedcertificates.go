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

// +tool:mockgcp-support
// proto.service: google.appengine.v1.AuthorizedCertificates
// proto.message: google.appengine.v1.AuthorizedCertificate

package mockappengine

import (
	"context"
	"fmt"
	"strings"
	"time"

	pb "cloud.google.com/go/appengine/apiv1/appenginepb"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	emptypb "google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type authorizedCertificatesServer struct {
	*MockService
	pb.UnimplementedAuthorizedCertificatesServer
}

type authorizedCertificateName struct {
	App                   string
	AuthorizedCertificate string
}

func (n *authorizedCertificateName) String() string {
	return fmt.Sprintf("apps/%s/authorizedCertificates/%s", n.App, n.AuthorizedCertificate)
}

func parseAuthorizedCertificateName(name string) (*authorizedCertificateName, error) {
	parts := strings.Split(name, "/")
	if len(parts) != 4 || parts[0] != "apps" || parts[2] != "authorizedCertificates" {
		return nil, status.Errorf(codes.InvalidArgument, "invalid authorized certificate name: %q", name)
	}
	return &authorizedCertificateName{
		App:                   parts[1],
		AuthorizedCertificate: parts[3],
	}, nil
}

func parseAuthorizedCertificateParent(parent string) (string, error) {
	parts := strings.Split(parent, "/")
	if len(parts) != 2 || parts[0] != "apps" {
		return "", status.Errorf(codes.InvalidArgument, "invalid parent name: %q", parent)
	}
	return parts[1], nil
}

func (s *authorizedCertificatesServer) GetAuthorizedCertificate(ctx context.Context, req *pb.GetAuthorizedCertificateRequest) (*pb.AuthorizedCertificate, error) {
	name, err := parseAuthorizedCertificateName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	obj := &pb.AuthorizedCertificate{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		return nil, err
	}
	return obj, nil
}

func (s *authorizedCertificatesServer) CreateAuthorizedCertificate(ctx context.Context, req *pb.CreateAuthorizedCertificateRequest) (*pb.AuthorizedCertificate, error) {
	appID, err := parseAuthorizedCertificateParent(req.GetParent())
	if err != nil {
		return nil, err
	}

	reqObj := req.GetCertificate()
	if reqObj == nil {
		return nil, status.Errorf(codes.InvalidArgument, "certificate is required")
	}

	// Deterministic ID for tests
	certID := "12345"

	fqn := fmt.Sprintf("apps/%s/authorizedCertificates/%s", appID, certID)
	obj := proto.Clone(reqObj).(*pb.AuthorizedCertificate)
	obj.Name = fqn
	obj.Id = certID

	if obj.DomainNames == nil {
		obj.DomainNames = []string{"example.com"}
	}
	if obj.ExpireTime == nil {
		obj.ExpireTime = timestamppb.New(time.Now().Add(365 * 24 * time.Hour))
	}

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	return obj, nil
}

func (s *authorizedCertificatesServer) UpdateAuthorizedCertificate(ctx context.Context, req *pb.UpdateAuthorizedCertificateRequest) (*pb.AuthorizedCertificate, error) {
	name, err := parseAuthorizedCertificateName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	obj := &pb.AuthorizedCertificate{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		return nil, err
	}

	reqObj := req.GetCertificate()
	if reqObj == nil {
		return nil, status.Errorf(codes.InvalidArgument, "certificate is required")
	}

	paths := req.GetUpdateMask().GetPaths()
	if len(paths) == 0 {
		// Update all mutable fields
		obj.DisplayName = reqObj.GetDisplayName()
		if reqObj.GetCertificateRawData() != nil {
			obj.CertificateRawData = reqObj.GetCertificateRawData()
		}
	} else {
		for _, path := range paths {
			switch path {
			case "display_name", "displayName":
				obj.DisplayName = reqObj.GetDisplayName()
			case "certificate_raw_data", "certificateRawData":
				obj.CertificateRawData = reqObj.GetCertificateRawData()
			default:
				return nil, status.Errorf(codes.InvalidArgument, "unsupported update mask path %q", path)
			}
		}
	}

	if err := s.storage.Update(ctx, fqn, obj); err != nil {
		return nil, err
	}

	return obj, nil
}

func (s *authorizedCertificatesServer) DeleteAuthorizedCertificate(ctx context.Context, req *pb.DeleteAuthorizedCertificateRequest) (*emptypb.Empty, error) {
	name, err := parseAuthorizedCertificateName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	obj := &pb.AuthorizedCertificate{}
	if err := s.storage.Delete(ctx, fqn, obj); err != nil {
		return nil, err
	}

	return &emptypb.Empty{}, nil
}
