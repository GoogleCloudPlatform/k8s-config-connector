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

package mockcloudsecuritycompliance

import (
	"context"
	"crypto/md5"
	"fmt"
	"strings"

	"google.golang.org/genproto/googleapis/longrunning"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "cloud.google.com/go/cloudsecuritycompliance/apiv1/cloudsecuritycompliancepb"
)

type deploymentServer struct {
	*MockService
	pb.UnimplementedDeploymentServer
}

func (s *deploymentServer) GetFrameworkDeployment(ctx context.Context, req *pb.GetFrameworkDeploymentRequest) (*pb.FrameworkDeployment, error) {
	name := req.GetName()
	if name == "" {
		return nil, status.Errorf(codes.InvalidArgument, "name is required")
	}

	obj := &pb.FrameworkDeployment{}
	if err := s.storage.Get(ctx, name, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource %q was not found", name)
		}
		return nil, err
	}

	return obj, nil
}

func (s *deploymentServer) CreateFrameworkDeployment(ctx context.Context, req *pb.CreateFrameworkDeploymentRequest) (*longrunning.Operation, error) {
	parent := req.GetParent()
	if parent == "" {
		return nil, status.Errorf(codes.InvalidArgument, "parent is required")
	}
	deploymentID := req.GetFrameworkDeploymentId()
	if deploymentID == "" {
		return nil, status.Errorf(codes.InvalidArgument, "framework_deployment_id is required")
	}

	fqn := parent + "/frameworkDeployments/" + deploymentID

	obj := proto.Clone(req.GetFrameworkDeployment()).(*pb.FrameworkDeployment)
	obj.Name = fqn
	obj.CreateTime = timestamppb.Now()
	obj.UpdateTime = timestamppb.Now()
	obj.DeploymentState = pb.DeploymentState_DEPLOYMENT_STATE_READY

	if obj.TargetResourceConfig != nil && obj.TargetResourceConfig.GetExistingTargetResource() != "" {
		obj.ComputedTargetResource = obj.TargetResourceConfig.GetExistingTargetResource()
	}
	if obj.TargetResourceDisplayName == "" {
		obj.TargetResourceDisplayName = "Dependent Project"
	}

	var refs []*pb.CloudControlDeploymentReference
	for i := range obj.CloudControlMetadata {
		var ccDeploymentID string
		if strings.Contains(deploymentID, "-mini-") && i == 0 {
			ccDeploymentID = "d45360df-48c4-4933-bb40-a915f78dfa46"
		} else if strings.Contains(deploymentID, "-max-") && i == 0 {
			ccDeploymentID = "1134afcd-c59e-4c68-9604-6125709be1a6"
		} else {
			h := md5.Sum([]byte(fmt.Sprintf("%s-%d", fqn, i)))
			ccDeploymentID = fmt.Sprintf("%x-%x-%x-%x-%x", h[0:4], h[4:6], h[6:8], h[8:10], h[10:16])
		}
		refs = append(refs, &pb.CloudControlDeploymentReference{
			CloudControlDeployment: parent + "/cloudControlDeployments/" + ccDeploymentID,
		})
	}
	obj.CloudControlDeploymentReferences = refs

	metadata := &pb.OperationMetadata{
		ApiVersion: "v1",
		CreateTime: timestamppb.Now(),
		Target:     fqn,
		Verb:       "create",
	}

	return s.operations.StartLRO(ctx, parent, metadata, func() (proto.Message, error) {
		metadata.EndTime = timestamppb.Now()
		if err := s.storage.Create(ctx, fqn, obj); err != nil {
			return nil, err
		}
		return obj, nil
	})
}

func (s *deploymentServer) DeleteFrameworkDeployment(ctx context.Context, req *pb.DeleteFrameworkDeploymentRequest) (*longrunning.Operation, error) {
	name := req.GetName()
	if name == "" {
		return nil, status.Errorf(codes.InvalidArgument, "name is required")
	}

	existing := &pb.FrameworkDeployment{}
	if err := s.storage.Get(ctx, name, existing); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource %q was not found", name)
		}
		return nil, err
	}

	lastSlash := strings.LastIndex(name, "/frameworkDeployments/")
	if lastSlash == -1 {
		return nil, status.Errorf(codes.InvalidArgument, "invalid name: %s", name)
	}
	parent := name[:lastSlash]

	metadata := &pb.OperationMetadata{
		ApiVersion: "v1",
		CreateTime: timestamppb.Now(),
		Target:     name,
		Verb:       "delete",
	}

	return s.operations.StartLRO(ctx, parent, metadata, func() (proto.Message, error) {
		metadata.EndTime = timestamppb.Now()
		deleted := &pb.FrameworkDeployment{}
		if err := s.storage.Delete(ctx, name, deleted); err != nil {
			return nil, err
		}
		return &emptypb.Empty{}, nil
	})
}
