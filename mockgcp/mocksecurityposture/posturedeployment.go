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
// proto.service: google.cloud.securityposture.v1.SecurityPosture
// proto.message: google.cloud.securityposture.v1.PostureDeployment

package mocksecurityposture

import (
	"context"
	"fmt"
	"strings"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "cloud.google.com/go/securityposture/apiv1/securityposturepb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/fields"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
	longrunningpb "google.golang.org/genproto/googleapis/longrunning"
)

type postureDeploymentName struct {
	Organization        string
	Location            string
	PostureDeploymentID string
}

func (n *postureDeploymentName) String() string {
	return fmt.Sprintf("organizations/%s/locations/%s/postureDeployments/%s", n.Organization, n.Location, n.PostureDeploymentID)
}

func (s *MockService) parsePostureDeploymentName(name string) (*postureDeploymentName, error) {
	tokens := strings.Split(name, "/")
	if len(tokens) == 6 && tokens[0] == "organizations" && tokens[2] == "locations" && tokens[4] == "postureDeployments" {
		return &postureDeploymentName{
			Organization:        tokens[1],
			Location:            tokens[3],
			PostureDeploymentID: tokens[5],
		}, nil
	}
	return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
}

func (s *SecurityPostureV1) GetPostureDeployment(ctx context.Context, req *pb.GetPostureDeploymentRequest) (*pb.PostureDeployment, error) {
	name, err := s.parsePostureDeploymentName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.PostureDeployment{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	return obj, nil
}

func (s *SecurityPostureV1) CreatePostureDeployment(ctx context.Context, req *pb.CreatePostureDeploymentRequest) (*longrunningpb.Operation, error) {
	reqName := fmt.Sprintf("%s/postureDeployments/%s", req.GetParent(), req.GetPostureDeploymentId())
	name, err := s.parsePostureDeploymentName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	existing := &pb.PostureDeployment{}
	if err := s.storage.Get(ctx, fqn, existing); err == nil {
		return nil, status.Errorf(codes.AlreadyExists, "Resource '%s' already exists", fqn)
	}

	now := time.Now()
	obj := proto.Clone(req.GetPostureDeployment()).(*pb.PostureDeployment)
	obj.Name = fqn
	obj.CreateTime = timestamppb.New(now)
	obj.UpdateTime = timestamppb.New(now)
	obj.DesiredPostureId = obj.PostureId
	obj.DesiredPostureRevisionId = obj.PostureRevisionId
	obj.State = pb.PostureDeployment_ACTIVE
	obj.Reconciling = false
	// Real GCP does not return annotations on PostureDeployment responses
	obj.Annotations = nil
	obj.Etag = fields.ComputeWeakEtag(obj)

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	lroPrefix := fmt.Sprintf("organizations/%s/locations/%s", name.Organization, name.Location)
	lroMetadata := &pb.OperationMetadata{
		ApiVersion: "v1",
		CreateTime: timestamppb.New(now),
		Target:     fqn,
		Verb:       "create",
	}
	return s.operations.StartLRO(ctx, lroPrefix, lroMetadata, func() (proto.Message, error) {
		lroMetadata.EndTime = timestamppb.New(time.Now())
		return obj, nil
	})
}

func (s *SecurityPostureV1) UpdatePostureDeployment(ctx context.Context, req *pb.UpdatePostureDeploymentRequest) (*longrunningpb.Operation, error) {
	name, err := s.parsePostureDeploymentName(req.GetPostureDeployment().GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	obj := &pb.PostureDeployment{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	paths := req.GetUpdateMask().GetPaths()
	if len(paths) == 0 {
		paths = []string{"description", "posture_id", "posture_revision_id"}
	}

	for _, path := range paths {
		switch path {
		case "description":
			obj.Description = req.GetPostureDeployment().GetDescription()
		case "posture_id", "postureId":
			obj.PostureId = req.GetPostureDeployment().GetPostureId()
			obj.DesiredPostureId = req.GetPostureDeployment().GetPostureId()
		case "posture_revision_id", "postureRevisionId":
			obj.PostureRevisionId = req.GetPostureDeployment().GetPostureRevisionId()
			obj.DesiredPostureRevisionId = req.GetPostureDeployment().GetPostureRevisionId()
		case "annotations":
			return nil, status.Errorf(codes.InvalidArgument, "update_mask contains unsupported fields")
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
		Target:     fqn,
		Verb:       "update",
	}
	return s.operations.StartLRO(ctx, lroPrefix, lroMetadata, func() (proto.Message, error) {
		lroMetadata.EndTime = timestamppb.New(time.Now())
		return obj, nil
	})
}

func (s *SecurityPostureV1) DeletePostureDeployment(ctx context.Context, req *pb.DeletePostureDeploymentRequest) (*longrunningpb.Operation, error) {
	name, err := s.parsePostureDeploymentName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	deleted := &pb.PostureDeployment{}
	if err := s.storage.Delete(ctx, fqn, deleted); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	now := time.Now()
	lroPrefix := fmt.Sprintf("organizations/%s/locations/%s", name.Organization, name.Location)
	lroMetadata := &pb.OperationMetadata{
		ApiVersion: "v1",
		CreateTime: timestamppb.New(now),
		Target:     fqn,
		Verb:       "delete",
	}
	return s.operations.StartLRO(ctx, lroPrefix, lroMetadata, func() (proto.Message, error) {
		lroMetadata.EndTime = timestamppb.New(time.Now())
		return &emptypb.Empty{}, nil
	})
}

func (s *SecurityPostureV1) ListPostureDeployments(ctx context.Context, req *pb.ListPostureDeploymentsRequest) (*pb.ListPostureDeploymentsResponse, error) {
	prefix := req.GetParent() + "/postureDeployments/"
	response := &pb.ListPostureDeploymentsResponse{}

	findKind := (&pb.PostureDeployment{}).ProtoReflect().Descriptor()
	if err := s.storage.List(ctx, findKind, storage.ListOptions{
		Prefix: prefix,
	}, func(obj proto.Message) error {
		item := obj.(*pb.PostureDeployment)
		response.PostureDeployments = append(response.PostureDeployments, item)
		return nil
	}); err != nil {
		return nil, err
	}

	return response, nil
}
