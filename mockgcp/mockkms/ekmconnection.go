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
// proto.service: google.cloud.kms.v1.EkmService
// proto.message: google.cloud.kms.v1.EkmConnection

package mockkms

import (
	"context"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "cloud.google.com/go/kms/apiv1/kmspb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/fields"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
)

type ekmServer struct {
	*MockService
	pb.UnimplementedEkmServiceServer
}

func (r *ekmServer) GetEkmConnection(ctx context.Context, req *pb.GetEkmConnectionRequest) (*pb.EkmConnection, error) {
	name, err := r.parseEkmConnectionName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.EkmConnection{}
	if err := r.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "EkmConnection %s not found.", fqn)
		}
		return nil, err
	}

	return obj, nil
}

func (r *ekmServer) CreateEkmConnection(ctx context.Context, req *pb.CreateEkmConnectionRequest) (*pb.EkmConnection, error) {
	reqName := fmt.Sprintf("%s/ekmConnections/%s", req.GetParent(), req.GetEkmConnectionId())
	name, err := r.parseEkmConnectionName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	now := time.Now()

	obj := proto.Clone(req.GetEkmConnection()).(*pb.EkmConnection)
	if obj == nil {
		obj = &pb.EkmConnection{}
	}
	obj.Name = fqn
	obj.CreateTime = timestamppb.New(now)

	r.populateDefaultsForEkmConnection(obj)

	if err := r.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	return obj, nil
}

func (r *ekmServer) UpdateEkmConnection(ctx context.Context, req *pb.UpdateEkmConnectionRequest) (*pb.EkmConnection, error) {
	reqName := req.GetEkmConnection().GetName()
	name, err := r.parseEkmConnectionName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	existing := &pb.EkmConnection{}
	if err := r.storage.Get(ctx, fqn, existing); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "EkmConnection %s not found.", fqn)
		}
		return nil, err
	}

	updated := proto.Clone(existing).(*pb.EkmConnection)

	paths := req.GetUpdateMask().GetPaths()
	if len(paths) == 0 {
		return nil, status.Errorf(codes.InvalidArgument, "update_mask must be provided")
	}

	if err := fields.UpdateByFieldMask(updated, req.GetEkmConnection(), paths); err != nil {
		return nil, err
	}

	r.populateDefaultsForEkmConnection(updated)

	if err := r.storage.Update(ctx, fqn, updated); err != nil {
		return nil, err
	}

	return updated, nil
}

func (r *ekmServer) ListEkmConnections(ctx context.Context, req *pb.ListEkmConnectionsRequest) (*pb.ListEkmConnectionsResponse, error) {
	namePrefix := req.GetParent() + "/ekmConnections/"
	response := &pb.ListEkmConnectionsResponse{}
	ekmKind := (&pb.EkmConnection{}).ProtoReflect().Descriptor()
	if err := r.storage.List(ctx, ekmKind, storage.ListOptions{}, func(obj proto.Message) error {
		ekm := obj.(*pb.EkmConnection)
		if strings.HasPrefix(ekm.GetName(), namePrefix) {
			response.EkmConnections = append(response.EkmConnections, ekm)
		}
		return nil
	}); err != nil {
		return nil, err
	}
	response.TotalSize = int32(len(response.EkmConnections))
	return response, nil
}

func (r *ekmServer) populateDefaultsForEkmConnection(obj *pb.EkmConnection) {
	if obj.KeyManagementMode == pb.EkmConnection_KEY_MANAGEMENT_MODE_UNSPECIFIED {
		obj.KeyManagementMode = pb.EkmConnection_MANUAL
	}

	for _, sr := range obj.GetServiceResolvers() {
		for _, cert := range sr.GetServerCertificates() {
			if len(cert.GetRawDer()) > 0 {
				parsedCert, err := x509.ParseCertificate(cert.GetRawDer())
				if err == nil {
					cert.Parsed = true
					cert.Issuer = parsedCert.Issuer.String()
					cert.Subject = parsedCert.Subject.String()
					cert.SubjectAlternativeDnsNames = parsedCert.DNSNames
					cert.NotBeforeTime = timestamppb.New(parsedCert.NotBefore)
					cert.NotAfterTime = timestamppb.New(parsedCert.NotAfter)
					cert.SerialNumber = parsedCert.SerialNumber.Text(16)
					sha := sha256.Sum256(cert.GetRawDer())
					cert.Sha256Fingerprint = hex.EncodeToString(sha[:])
				}
			}
		}
	}
	obj.Etag = computeEtag(obj)
}

func computeEtag(obj proto.Message) string {
	clone := proto.Clone(obj)
	if ekm, ok := clone.(*pb.EkmConnection); ok {
		ekm.Etag = ""
	}
	b, err := proto.Marshal(clone)
	if err != nil {
		panic(fmt.Sprintf("converting to proto: %v", err))
	}
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:16])
}

type EkmConnectionName struct {
	Project         *projects.ProjectData
	Location        string
	EkmConnectionID string
}

func (n *EkmConnectionName) String() string {
	return "projects/" + n.Project.ID + "/locations/" + n.Location + "/ekmConnections/" + n.EkmConnectionID
}

// parseEkmConnectionName parses a string into an EkmConnectionName.
// The expected form is `projects/*/locations/*/ekmConnections/*`.
func (r *ekmServer) parseEkmConnectionName(name string) (*EkmConnectionName, error) {
	tokens := strings.Split(name, "/")

	if len(tokens) == 6 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "ekmConnections" {
		project, err := r.Projects.GetProjectByID(tokens[1])
		if err != nil {
			return nil, err
		}

		return &EkmConnectionName{
			Project:         project,
			Location:        tokens[3],
			EkmConnectionID: tokens[5],
		}, nil
	}

	return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
}
