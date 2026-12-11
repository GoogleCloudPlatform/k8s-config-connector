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

// +tool:mockgcp-support-kind
// proto.service: google.cloud.video.livestream.v1.LivestreamService
// proto.message: google.cloud.video.livestream.v1.Pool

package mocklivestream

import (
	"context"
	"fmt"
	"strings"
	"time"

	"google.golang.org/genproto/googleapis/longrunning"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "cloud.google.com/go/video/livestream/apiv1/livestreampb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
)

type poolName struct {
	Project  *projects.ProjectData
	Location string
	Pool     string
}

func (n *poolName) String() string {
	return "projects/" + n.Project.ID + "/locations/" + n.Location + "/pools/" + n.Pool
}

func (s *MockService) parsePoolName(name string) (*poolName, error) {
	tokens := strings.Split(name, "/")

	if len(tokens) == 6 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "pools" {
		project, err := s.Projects.GetProjectByID(tokens[1])
		if err != nil {
			return nil, err
		}

		return &poolName{
			Project:  project,
			Location: tokens[3],
			Pool:     tokens[5],
		}, nil
	}
	return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
}

func (s *MockService) defaultPool(name *poolName) *pb.Pool {
	now := time.Now()
	obj := &pb.Pool{
		Name:          name.String(),
		CreateTime:    timestamppb.New(now),
		UpdateTime:    timestamppb.New(now),
		Labels:        map[string]string{"env": "test"},
		NetworkConfig: &pb.Pool_NetworkConfig{},
	}
	return obj
}

func (s *LivestreamServer) GetPool(ctx context.Context, req *pb.GetPoolRequest) (*pb.Pool, error) {
	name, err := s.parsePoolName(req.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.Pool{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			// Pool is a singleton resource that exists by default
			obj = s.defaultPool(name)
			if err := s.storage.Create(ctx, fqn, obj); err != nil {
				return nil, err
			}
			return obj, nil
		}
		return nil, err
	}

	return obj, nil
}

func (s *LivestreamServer) UpdatePool(ctx context.Context, req *pb.UpdatePoolRequest) (*longrunning.Operation, error) {
	reqName := req.GetPool().GetName()
	name, err := s.parsePoolName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	existing := &pb.Pool{}
	if err := s.storage.Get(ctx, fqn, existing); err != nil {
		if status.Code(err) == codes.NotFound {
			existing = s.defaultPool(name)
			if err := s.storage.Create(ctx, fqn, existing); err != nil {
				return nil, err
			}
		} else {
			return nil, err
		}
	}

	now := time.Now()
	updated := proto.Clone(existing).(*pb.Pool)

	paths := req.GetUpdateMask().GetPaths()
	if len(paths) == 0 {
		if req.GetPool().GetLabels() != nil {
			updated.Labels = req.GetPool().GetLabels()
		}
		if req.GetPool().GetNetworkConfig() != nil {
			updated.NetworkConfig = req.GetPool().GetNetworkConfig()
		}
	} else {
		for _, path := range paths {
			switch path {
			case "name":
				// name is specified in the body and URL; not mutable
			case "network_config", "networkConfig":
				updated.NetworkConfig = req.GetPool().GetNetworkConfig()
			case "labels":
				updated.Labels = req.GetPool().GetLabels()
			default:
				return nil, status.Errorf(codes.InvalidArgument, "field %q not supported for update", path)
			}
		}
	}
	updated.UpdateTime = timestamppb.New(now)

	if err := s.storage.Update(ctx, fqn, updated); err != nil {
		return nil, err
	}

	opMetadata := &pb.OperationMetadata{
		ApiVersion: "v1",
		CreateTime: timestamppb.New(now),
		Verb:       "update",
		Target:     fqn,
	}
	opPrefix := fmt.Sprintf("projects/%s/locations/%s", name.Project.ID, name.Location)

	// In real GCP, the Pool returned in the Operation response does not include labels
	lroResponse := proto.Clone(updated).(*pb.Pool)
	lroResponse.Labels = nil

	return s.operations.StartLRO(ctx, opPrefix, opMetadata, func() (proto.Message, error) {
		opMetadata.EndTime = timestamppb.Now()
		return lroResponse, nil
	})
}
