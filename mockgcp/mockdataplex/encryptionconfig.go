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
// proto.service: google.cloud.dataplex.v1.CmekService
// proto.message: google.cloud.dataplex.v1.EncryptionConfig

package mockdataplex

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/fields"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
	longrunningpb "google.golang.org/genproto/googleapis/longrunning"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "cloud.google.com/go/dataplex/apiv1/dataplexpb"
)

type encryptionConfigName struct {
	Organization       string
	Location           string
	EncryptionConfigID string
}

func (n *encryptionConfigName) String() string {
	return fmt.Sprintf("organizations/%s/locations/%s/encryptionConfigs/%s", n.Organization, n.Location, n.EncryptionConfigID)
}

func (s *MockService) parseEncryptionConfigName(name string) (*encryptionConfigName, error) {
	tokens := strings.Split(name, "/")

	if len(tokens) == 6 && tokens[0] == "organizations" && tokens[2] == "locations" && tokens[4] == "encryptionConfigs" {
		n := &encryptionConfigName{
			Organization:       tokens[1],
			Location:           tokens[3],
			EncryptionConfigID: tokens[5],
		}
		return n, nil
	}

	return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
}

func (s *CmekService) GetEncryptionConfig(ctx context.Context, req *pb.GetEncryptionConfigRequest) (*pb.EncryptionConfig, error) {
	name, err := s.parseEncryptionConfigName(req.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.EncryptionConfig{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", name)
		}
		return nil, err
	}

	result := proto.CloneOf(obj)
	s.populateDefaultsForEncryptionConfig(result)
	// In real GCP, when Dataplex validates CMEK key access with the organization P4SA,
	// if permissions are not set up for the organization-level P4SA, it populates failureDetails.
	if result.FailureDetails == nil {
		result.FailureDetails = &pb.EncryptionConfig_FailureDetails{
			ErrorCode:    pb.EncryptionConfig_FailureDetails_REQUIRE_USER_ACTION,
			ErrorMessage: fmt.Sprintf("Please check your KMS key and VPC-SC perimeter. Check VPC-SC ingress rules and ensure that Dataplex CMEK service account has access to the key. Issue: Please make sure the P4SA service-org-%s@gcp-sa-dataplex.iam.gserviceaccount.com is created and has the necessary permissions..\n Note: The system will automatically re-attempt after few hours.", name.Organization),
		}
	}

	return result, nil
}

func (s *CmekService) CreateEncryptionConfig(ctx context.Context, req *pb.CreateEncryptionConfigRequest) (*longrunningpb.Operation, error) {
	reqName := fmt.Sprintf("%s/encryptionConfigs/%s", req.GetParent(), req.GetEncryptionConfigId())
	name, err := s.parseEncryptionConfigName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	now := time.Now()

	obj := proto.CloneOf(req.GetEncryptionConfig())
	obj.Name = fqn
	obj.CreateTime = timestamppb.New(now)
	obj.UpdateTime = timestamppb.New(now)
	obj.Etag = fields.ComputeWeakEtag(obj)

	s.populateDefaultsForEncryptionConfig(obj)

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	lroPrefix := fmt.Sprintf("organizations/%s/locations/%s", name.Organization, name.Location)
	lroMetadata := &pb.OperationMetadata{
		ApiVersion: "v1",
		CreateTime: timestamppb.New(now),
		Target:     name.String(),
		Verb:       "create",
	}
	return s.operations.StartLRO(ctx, lroPrefix, lroMetadata, func() (proto.Message, error) {
		lroMetadata.EndTime = timestamppb.Now()
		return obj, nil
	})
}

// populateDefaultsForEncryptionConfig applies server-side defaults matching real GCP behavior.
// In real GCP, when an EncryptionConfig is created, Dataplex automatically defaults
// enableMetastoreEncryption to true upon creation (and once enabled, it cannot be disabled),
// and initializes encryptionState to ENCRYPTING. Proto3 zero-values are defaulted here
// to maintain consistency across write and read operations.
func (s *MockService) populateDefaultsForEncryptionConfig(obj *pb.EncryptionConfig) {
	if !obj.EnableMetastoreEncryption {
		obj.EnableMetastoreEncryption = true
	}
	if obj.EncryptionState == pb.EncryptionConfig_ENCRYPTION_STATE_UNSPECIFIED {
		obj.EncryptionState = pb.EncryptionConfig_ENCRYPTING
	}
}

func (s *CmekService) UpdateEncryptionConfig(ctx context.Context, req *pb.UpdateEncryptionConfigRequest) (*longrunningpb.Operation, error) {
	name, err := s.parseEncryptionConfigName(req.GetEncryptionConfig().GetName())
	if err != nil {
		return nil, err
	}
	fqn := name.String()

	obj := &pb.EncryptionConfig{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		return nil, err
	}

	paths := req.GetUpdateMask().GetPaths()
	if len(paths) == 0 {
		paths = []string{"key", "enable_metastore_encryption"}
	}
	for _, path := range paths {
		switch path {
		case "key":
			obj.Key = req.GetEncryptionConfig().GetKey()
		case "enable_metastore_encryption":
			obj.EnableMetastoreEncryption = req.GetEncryptionConfig().GetEnableMetastoreEncryption()
		default:
			return nil, status.Errorf(codes.InvalidArgument, "update_mask path %q not valid", path)
		}
	}

	now := time.Now()
	obj.UpdateTime = timestamppb.New(now)
	obj.Etag = fields.ComputeWeakEtag(obj)

	if err := s.storage.Update(ctx, fqn, obj); err != nil {
		return nil, err
	}

	lroPrefix := fmt.Sprintf("organizations/%s/locations/%s", name.Organization, name.Location)
	lroMetadata := &pb.OperationMetadata{
		ApiVersion: "v1",
		CreateTime: timestamppb.New(now),
		Target:     name.String(),
		Verb:       "update",
	}
	return s.operations.StartLRO(ctx, lroPrefix, lroMetadata, func() (proto.Message, error) {
		lroMetadata.EndTime = timestamppb.Now()
		return obj, nil
	})
}

func (s *CmekService) DeleteEncryptionConfig(ctx context.Context, req *pb.DeleteEncryptionConfigRequest) (*longrunningpb.Operation, error) {
	name, err := s.parseEncryptionConfigName(req.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	deleted := &pb.EncryptionConfig{}
	if err := s.storage.Get(ctx, fqn, deleted); err != nil {
		return nil, err
	}

	// Real GCP rejects deletion of an EncryptionConfig with:
	// "400 Bad Request: Delete action is not supported for encryption config."
	// MockGCP mirrors real GCP by rejecting deletion requests.
	return nil, status.Errorf(codes.InvalidArgument, "Delete action is not supported for encryption config.")
}

func (s *CmekService) ListEncryptionConfigs(ctx context.Context, req *pb.ListEncryptionConfigsRequest) (*pb.ListEncryptionConfigsResponse, error) {
	response := &pb.ListEncryptionConfigsResponse{}

	kind := (&pb.EncryptionConfig{}).ProtoReflect().Descriptor()
	if err := s.storage.List(ctx, kind, storage.ListOptions{}, func(obj proto.Message) error {
		item := obj.(*pb.EncryptionConfig)
		if strings.HasPrefix(item.GetName(), req.Parent+"/encryptionConfigs/") {
			clone := proto.CloneOf(item)
			s.populateDefaultsForEncryptionConfig(clone)
			response.EncryptionConfigs = append(response.EncryptionConfigs, clone)
		}
		return nil
	}); err != nil {
		return nil, err
	}

	return response, nil
}
