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

package mockdialogflow

import (
	"context"
	"fmt"
	"strings"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	pb_v2 "cloud.google.com/go/dialogflow/apiv2/dialogflowpb"
	pb "cloud.google.com/go/dialogflow/apiv2beta1/dialogflowpb"
	"cloud.google.com/go/longrunning/autogen/longrunningpb"
)

type encryptionSpecServer struct {
	*MockService
	pb.UnimplementedEncryptionSpecServiceServer
}

type encryptionSpecName struct {
	Project  *projects.ProjectData
	Location string
}

func (n *encryptionSpecName) String() string {
	return fmt.Sprintf("projects/%s/locations/%s/encryptionSpec", n.Project.ID, n.Location)
}

func (s *MockService) parseEncryptionSpecName(name string) (*encryptionSpecName, error) {
	if name == "" {
		return nil, status.Errorf(codes.InvalidArgument, "name must be provided")
	}

	tokens := strings.Split(name, "/")
	if len(tokens) == 5 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "encryptionSpec" {
		project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
		if err != nil {
			return nil, err
		}

		return &encryptionSpecName{
			Project:  project,
			Location: tokens[3],
		}, nil
	}

	return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
}

func (s *encryptionSpecServer) GetEncryptionSpec(ctx context.Context, req *pb.GetEncryptionSpecRequest) (*pb.EncryptionSpec, error) {
	name, err := s.parseEncryptionSpecName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.EncryptionSpec{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			// Real GCP returns 200 OK with only the name when not initialized.
			return &pb.EncryptionSpec{
				Name: fqn,
			}, nil
		}
		return nil, err
	}

	return obj, nil
}

func (s *encryptionSpecServer) InitializeEncryptionSpec(ctx context.Context, req *pb.InitializeEncryptionSpecRequest) (*longrunningpb.Operation, error) {
	if req.GetEncryptionSpec() == nil {
		return nil, status.Errorf(codes.InvalidArgument, "encryption_spec must be provided")
	}

	name, err := s.parseEncryptionSpecName(req.GetEncryptionSpec().GetName())
	if err != nil {
		return nil, err
	}

	if req.GetEncryptionSpec().GetKmsKey() == "" {
		return nil, status.Errorf(codes.InvalidArgument, "kms_key must be provided")
	}

	fqn := name.String()

	existing := &pb.EncryptionSpec{}
	if err := s.storage.Get(ctx, fqn, existing); err == nil && existing.GetKmsKey() != "" {
		return nil, status.Errorf(codes.FailedPrecondition, "encryption spec is already initialized")
	}

	obj := proto.Clone(req.GetEncryptionSpec()).(*pb.EncryptionSpec)
	obj.Name = fqn

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	prefix := fmt.Sprintf("projects/%s/locations/%s", name.Project.ID, name.Location)
	metadata := &pb_v2.InitializeEncryptionSpecMetadata{
		Request: &pb_v2.InitializeEncryptionSpecRequest{
			EncryptionSpec: &pb_v2.EncryptionSpec{
				KmsKey: req.GetEncryptionSpec().GetKmsKey(),
			},
		},
	}
	return s.operations.StartLRO(ctx, prefix, metadata, func() (proto.Message, error) {
		return &pb_v2.InitializeEncryptionSpecResponse{}, nil
	})
}
