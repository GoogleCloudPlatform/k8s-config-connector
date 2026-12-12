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

package mockcontactcenterinsights

import (
	"context"
	"fmt"

	"google.golang.org/genproto/googleapis/longrunning"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "cloud.google.com/go/contactcenterinsights/apiv1/contactcenterinsightspb"
)

func (s *ContactCenterInsightsServer) GetEncryptionSpec(ctx context.Context, req *pb.GetEncryptionSpecRequest) (*pb.EncryptionSpec, error) {
	name, err := s.parseEncryptionSpecName(req.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.canonicalString()

	obj := &pb.EncryptionSpec{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			// Real GCP returns 200 with only the name set when encryptionSpec is not initialized.
			return &pb.EncryptionSpec{
				Name: name.String(),
			}, nil
		}
		return nil, err
	}

	result := proto.Clone(obj).(*pb.EncryptionSpec)
	result.Name = name.String()
	return result, nil
}

func (s *ContactCenterInsightsServer) InitializeEncryptionSpec(ctx context.Context, req *pb.InitializeEncryptionSpecRequest) (*longrunning.Operation, error) {
	if req.GetEncryptionSpec() == nil {
		return nil, status.Errorf(codes.InvalidArgument, "encryption_spec is required")
	}

	reqName := req.GetEncryptionSpec().GetName()
	if reqName == "" {
		return nil, status.Errorf(codes.InvalidArgument, "name is required")
	}

	name, err := s.parseEncryptionSpecName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.canonicalString()

	obj := proto.Clone(req.EncryptionSpec).(*pb.EncryptionSpec)
	obj.Name = name.String()

	now := timestamppb.Now()
	metadata := &pb.InitializeEncryptionSpecMetadata{
		CreateTime: now,
		Request:    proto.Clone(req).(*pb.InitializeEncryptionSpecRequest),
	}
	lroPrefix := fmt.Sprintf("projects/%d/locations/%s", name.Project.Number, name.Location)

	return s.operations.StartLRO(ctx, lroPrefix, metadata, func() (proto.Message, error) {
		if err := s.storage.Create(ctx, fqn, obj); err != nil {
			if status.Code(err) == codes.AlreadyExists {
				if err := s.storage.Update(ctx, fqn, obj); err != nil {
					return nil, err
				}
			} else {
				return nil, err
			}
		}

		reqCopy := proto.Clone(req).(*pb.InitializeEncryptionSpecRequest)
		if reqCopy.EncryptionSpec != nil {
			reqCopy.EncryptionSpec.Name = fmt.Sprintf("projects/%d/locations/%s/encryptionSpec", name.Project.Number, name.Location)
		}
		metadata.Request = reqCopy
		metadata.EndTime = timestamppb.Now()

		return nil, nil
	})
}
