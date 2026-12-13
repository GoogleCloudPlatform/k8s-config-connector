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
// proto.service: google.cloud.apihub.v1.Provisioning
// proto.message: google.cloud.apihub.v1.ApiHubInstance

package mockapihub

import (
	"context"
	"fmt"
	"strings"
	"time"

	"google.golang.org/genproto/googleapis/longrunning"
	longrunningpb "google.golang.org/genproto/googleapis/longrunning"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "cloud.google.com/go/apihub/apiv1/apihubpb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
)

func (s *ApiHubServer) populateDefaultsForApiHubInstance(name *apiHubInstanceName, obj *pb.ApiHubInstance) {
	if obj.State == pb.ApiHubInstance_STATE_UNSPECIFIED {
		obj.State = pb.ApiHubInstance_ACTIVE
	}
	if obj.Config == nil {
		obj.Config = &pb.ApiHubInstance_Config{}
	}
	if obj.Config.EncryptionType == pb.ApiHubInstance_Config_ENCRYPTION_TYPE_UNSPECIFIED {
		obj.Config.EncryptionType = pb.ApiHubInstance_Config_GMEK
	}
	if obj.Config.VertexLocation == "" {
		if strings.HasPrefix(name.Location, "us") {
			obj.Config.VertexLocation = "us"
		} else if strings.HasPrefix(name.Location, "europe") {
			obj.Config.VertexLocation = "europe"
		} else {
			obj.Config.VertexLocation = name.Location
		}
	}
}

func (s *ApiHubServer) GetApiHubInstance(ctx context.Context, req *pb.GetApiHubInstanceRequest) (*pb.ApiHubInstance, error) {
	name, err := s.parseApiHubInstanceName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.ApiHubInstance{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			// In GCP, apihub-instance-1 is the pre-existing singleton instance used for acquisition in shared test projects.
			if name.ApiHubInstanceName == "apihub-instance-1" {
				now := timestamppb.Now()
				obj = &pb.ApiHubInstance{
					Name:       fqn,
					CreateTime: now,
					UpdateTime: now,
					State:      pb.ApiHubInstance_ACTIVE,
					Config: &pb.ApiHubInstance_Config{
						EncryptionType: pb.ApiHubInstance_Config_GMEK,
					},
				}
				s.populateDefaultsForApiHubInstance(name, obj)
				if err := s.storage.Create(ctx, fqn, obj); err != nil {
					return nil, err
				}
				return obj, nil
			}
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	s.populateDefaultsForApiHubInstance(name, obj)
	return obj, nil
}

func (s *ApiHubServer) CreateApiHubInstance(ctx context.Context, req *pb.CreateApiHubInstanceRequest) (*longrunningpb.Operation, error) {
	instanceID := req.GetApiHubInstanceId()
	if instanceID == "" {
		instanceID = "apihub-instance-1"
	}
	reqName := req.GetParent() + "/apiHubInstances/" + instanceID
	name, err := s.parseApiHubInstanceName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := proto.Clone(req.GetApiHubInstance()).(*pb.ApiHubInstance)
	obj.Name = fqn

	now := timestamppb.Now()
	obj.CreateTime = now
	obj.UpdateTime = now
	obj.State = pb.ApiHubInstance_ACTIVE

	s.populateDefaultsForApiHubInstance(name, obj)

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	lroPrefix := fmt.Sprintf("projects/%s/locations/%s", name.Project.ID, name.Location)
	lroMetadata := &pb.OperationMetadata{
		CreateTime: timestamppb.New(time.Now()),
		Target:     fqn,
		Verb:       "create",
		ApiVersion: "v1",
	}
	return s.operations.StartLRO(ctx, lroPrefix, lroMetadata, func() (proto.Message, error) {
		lroMetadata.EndTime = timestamppb.Now()
		return obj, nil
	})
}

func (s *ApiHubServer) DeleteApiHubInstance(ctx context.Context, req *pb.DeleteApiHubInstanceRequest) (*longrunning.Operation, error) {
	name, err := s.parseApiHubInstanceName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	deleted := &pb.ApiHubInstance{}
	if err := s.storage.Delete(ctx, fqn, deleted); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	lroPrefix := fmt.Sprintf("projects/%s/locations/%s", name.Project.ID, name.Location)
	lroMetadata := &pb.OperationMetadata{
		CreateTime: timestamppb.New(time.Now()),
		Target:     fqn,
		Verb:       "delete",
		ApiVersion: "v1",
	}
	return s.operations.StartLRO(ctx, lroPrefix, lroMetadata, func() (proto.Message, error) {
		lroMetadata.EndTime = timestamppb.Now()
		return &emptypb.Empty{}, nil
	})
}

func (s *ApiHubServer) LookupApiHubInstance(ctx context.Context, req *pb.LookupApiHubInstanceRequest) (*pb.LookupApiHubInstanceResponse, error) {
	tokens := strings.Split(req.GetParent(), "/")
	if len(tokens) != 4 || tokens[0] != "projects" || tokens[2] != "locations" {
		return nil, status.Errorf(codes.InvalidArgument, "parent %q is not valid", req.GetParent())
	}
	project, err := s.Projects.GetProjectByID(tokens[1])
	if err != nil {
		return nil, err
	}

	response := &pb.LookupApiHubInstanceResponse{}
	findPrefix := fmt.Sprintf("projects/%s/locations/%s/apiHubInstances/", project.ID, tokens[3])
	findKind := (&pb.ApiHubInstance{}).ProtoReflect().Descriptor()
	if err := s.storage.List(ctx, findKind, storage.ListOptions{Prefix: findPrefix}, func(obj proto.Message) error {
		instance := obj.(*pb.ApiHubInstance)
		response.ApiHubInstance = instance
		return nil
	}); err != nil {
		return nil, err
	}
	return response, nil
}
