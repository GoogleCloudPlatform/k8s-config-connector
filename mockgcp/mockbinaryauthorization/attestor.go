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
// proto.service: google.cloud.binaryauthorization.v1.BinauthzManagementServiceV1
// proto.message: google.cloud.binaryauthorization.v1.Attestor

package mockbinaryauthorization

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/pem"
	"fmt"
	"strings"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "cloud.google.com/go/binaryauthorization/apiv1/binaryauthorizationpb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/fields"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
)

func (s *BinauthzManagementServiceV1Server) CreateAttestor(ctx context.Context, req *pb.CreateAttestorRequest) (*pb.Attestor, error) {
	attestorID := req.GetAttestorId()
	if attestorID == "" && req.GetAttestor() != nil {
		tokens := strings.Split(req.GetAttestor().GetName(), "/")
		if len(tokens) == 4 {
			attestorID = tokens[3]
		}
	}
	reqName := fmt.Sprintf("%s/attestors/%s", req.GetParent(), attestorID)
	name, err := s.parseAttestorName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := proto.CloneOf(req.GetAttestor())
	obj.Name = fqn
	obj.UpdateTime = timestamppb.New(time.Now())

	s.populateDefaultsForAttestor(name, obj)

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	ret := proto.CloneOf(obj)
	ret.Etag = ""
	return ret, nil
}

func (s *BinauthzManagementServiceV1Server) GetAttestor(ctx context.Context, req *pb.GetAttestorRequest) (*pb.Attestor, error) {
	name, err := s.parseAttestorName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.Attestor{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource %s does not exist.", fqn)
		}
		return nil, err
	}

	ret := proto.CloneOf(obj)
	ret.Etag = fields.ComputeWeakEtag(obj)
	return ret, nil
}

func (s *BinauthzManagementServiceV1Server) UpdateAttestor(ctx context.Context, req *pb.UpdateAttestorRequest) (*pb.Attestor, error) {
	reqAttestor := req.GetAttestor()
	if reqAttestor == nil {
		return nil, status.Errorf(codes.InvalidArgument, "attestor is required")
	}

	name, err := s.parseAttestorName(reqAttestor.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.Attestor{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource %s does not exist.", fqn)
		}
		return nil, err
	}

	obj.Description = reqAttestor.GetDescription()
	if reqAttestor.GetUserOwnedGrafeasNote() != nil {
		obj.AttestorType = reqAttestor.GetAttestorType()
	}
	s.populateDefaultsForAttestor(name, obj)
	obj.UpdateTime = timestamppb.New(time.Now())
	obj.Etag = fields.ComputeWeakEtag(obj)

	if err := s.storage.Update(ctx, fqn, obj); err != nil {
		return nil, err
	}

	ret := proto.CloneOf(obj)
	return ret, nil
}

func (s *BinauthzManagementServiceV1Server) DeleteAttestor(ctx context.Context, req *pb.DeleteAttestorRequest) (*emptypb.Empty, error) {
	name, err := s.parseAttestorName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	deleted := &pb.Attestor{}
	if err := s.storage.Delete(ctx, fqn, deleted); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource %s does not exist.", fqn)
		}
		return nil, err
	}

	return &emptypb.Empty{}, nil
}

func (s *BinauthzManagementServiceV1Server) ListAttestors(ctx context.Context, req *pb.ListAttestorsRequest) (*pb.ListAttestorsResponse, error) {
	name, err := s.parseProjectName(req.GetParent())
	if err != nil {
		return nil, err
	}

	response := &pb.ListAttestorsResponse{}
	findPrefix := fmt.Sprintf("projects/%s/attestors/", name.Project.ID)

	attestorKind := (&pb.Attestor{}).ProtoReflect().Descriptor()
	if err := s.storage.List(ctx, attestorKind, storage.ListOptions{}, func(o proto.Message) error {
		attestor := o.(*pb.Attestor)
		if strings.HasPrefix(attestor.GetName(), findPrefix) {
			ret := proto.CloneOf(attestor)
			ret.Etag = fields.ComputeWeakEtag(attestor)
			response.Attestors = append(response.Attestors, ret)
		}
		return nil
	}); err != nil {
		return nil, err
	}

	return response, nil
}

func (s *MockService) populateDefaultsForAttestor(name *attestorName, obj *pb.Attestor) {
	if note := obj.GetUserOwnedGrafeasNote(); note != nil {
		note.DelegationServiceAccountEmail = fmt.Sprintf("service-%d@gcp-sa-binaryauthorization.iam.gserviceaccount.com", name.Project.Number)
		for _, pk := range note.GetPublicKeys() {
			if pkix := pk.GetPkixPublicKey(); pkix != nil {
				if pk.Id == "" {
					pk.Id = computePkixKeyID(pkix.GetPublicKeyPem())
				}
			}
		}
	}
}

func computePkixKeyID(pemStr string) string {
	block, _ := pem.Decode([]byte(pemStr))
	var der []byte
	if block != nil {
		der = block.Bytes
	} else {
		der = []byte(pemStr)
	}
	h := sha256.Sum256(der)
	return "ni:///sha-256;" + base64.RawURLEncoding.EncodeToString(h[:])
}

type attestorName struct {
	Project    *projects.ProjectData
	AttestorID string
}

func (n *attestorName) String() string {
	return fmt.Sprintf("projects/%s/attestors/%s", n.Project.ID, n.AttestorID)
}

func (s *MockService) parseAttestorName(name string) (*attestorName, error) {
	tokens := strings.Split(name, "/")
	if len(tokens) == 4 && tokens[0] == "projects" && tokens[2] == "attestors" {
		project, err := s.Projects.GetProjectByID(tokens[1])
		if err != nil {
			return nil, err
		}
		return &attestorName{
			Project:    project,
			AttestorID: tokens[3],
		}, nil
	}
	return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
}

type projectName struct {
	Project *projects.ProjectData
}

func (s *MockService) parseProjectName(name string) (*projectName, error) {
	tokens := strings.Split(name, "/")
	if len(tokens) == 2 && tokens[0] == "projects" {
		project, err := s.Projects.GetProjectByID(tokens[1])
		if err != nil {
			return nil, err
		}
		return &projectName{
			Project: project,
		}, nil
	}
	return nil, status.Errorf(codes.InvalidArgument, "parent %q is not valid", name)
}
