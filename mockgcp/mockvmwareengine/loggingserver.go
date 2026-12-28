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
// proto.service: google.cloud.vmwareengine.v1.VmwareEngine
// proto.message: google.cloud.vmwareengine.v1.LoggingServer

package mockvmwareengine

import (
	"context"
	"fmt"
	"strings"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
	timestamppb "google.golang.org/protobuf/types/known/timestamppb"

	pb "cloud.google.com/go/vmwareengine/apiv1/vmwareenginepb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
	"github.com/google/uuid"
	longrunningpb "google.golang.org/genproto/googleapis/longrunning"
)

type loggingServerName struct {
	Project         *projects.ProjectData
	Location        string
	PrivateCloudID  string
	LoggingServerID string
}

func (n *loggingServerName) String() string {
	return fmt.Sprintf("projects/%s/locations/%s/privateClouds/%s/loggingServers/%s",
		n.Project.ID, n.Location, n.PrivateCloudID, n.LoggingServerID)
}

func (s *MockService) parseLoggingServerName(name string) (*loggingServerName, error) {
	tokens := strings.Split(name, "/")

	if len(tokens) == 8 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "privateClouds" && tokens[6] == "loggingServers" {
		project, err := s.Projects.GetProjectByID(tokens[1])
		if err != nil {
			return nil, err
		}

		name := &loggingServerName{
			Project:         project,
			Location:        tokens[3],
			PrivateCloudID:  tokens[5],
			LoggingServerID: tokens[7],
		}

		return name, nil
	}

	return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
}

func (s *VMwareEngineV1) GetLoggingServer(ctx context.Context, req *pb.GetLoggingServerRequest) (*pb.LoggingServer, error) {
	name, err := s.parseLoggingServerName(req.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.LoggingServer{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	return obj, nil
}

func (s *VMwareEngineV1) CreateLoggingServer(ctx context.Context, req *pb.CreateLoggingServerRequest) (*longrunningpb.Operation, error) {
	reqName := req.Parent + "/loggingServers/" + req.LoggingServerId
	name, err := s.parseLoggingServerName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	now := time.Now()

	obj := proto.Clone(req.GetLoggingServer()).(*pb.LoggingServer)
	if obj == nil {
		obj = &pb.LoggingServer{}
	}
	obj.Name = fqn
	obj.CreateTime = timestamppb.New(now)
	obj.UpdateTime = timestamppb.New(now)
	obj.Uid = uuid.New().String()

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	prefix := fmt.Sprintf("projects/%s/locations/%s", name.Project.ID, name.Location)
	metadata := &pb.OperationMetadata{
		ApiVersion: "v1",
		CreateTime: timestamppb.New(now),
		Target:     name.String(),
		Verb:       "create",
	}
	return s.operations.StartLRO(ctx, prefix, metadata, func() (proto.Message, error) {
		metadata.EndTime = timestamppb.Now()
		return obj, nil
	})
}

func (s *VMwareEngineV1) UpdateLoggingServer(ctx context.Context, req *pb.UpdateLoggingServerRequest) (*longrunningpb.Operation, error) {
	reqObj := req.GetLoggingServer()
	name, err := s.parseLoggingServerName(reqObj.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	now := time.Now()

	obj := &pb.LoggingServer{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		return nil, err
	}

	paths := req.GetUpdateMask().GetPaths()
	if len(paths) == 0 {
		obj.Hostname = reqObj.GetHostname()
		obj.Port = reqObj.GetPort()
		obj.Protocol = reqObj.GetProtocol()
		obj.SourceType = reqObj.GetSourceType()
	} else {
		for _, path := range paths {
			switch path {
			case "hostname":
				obj.Hostname = reqObj.GetHostname()
			case "port":
				obj.Port = reqObj.GetPort()
			case "protocol":
				obj.Protocol = reqObj.GetProtocol()
			case "source_type", "sourceType":
				obj.SourceType = reqObj.GetSourceType()
			default:
				return nil, status.Errorf(codes.InvalidArgument, "update_mask path %q not valid", path)
			}
		}
	}

	obj.UpdateTime = timestamppb.New(now)

	if err := s.storage.Update(ctx, fqn, obj); err != nil {
		return nil, err
	}

	prefix := fmt.Sprintf("projects/%s/locations/%s", name.Project.ID, name.Location)
	metadata := &pb.OperationMetadata{
		ApiVersion: "v1",
		CreateTime: timestamppb.New(now),
		Target:     fqn,
		Verb:       "update",
	}
	return s.operations.StartLRO(ctx, prefix, metadata, func() (proto.Message, error) {
		metadata.EndTime = timestamppb.Now()
		return obj, nil
	})
}

func (s *VMwareEngineV1) DeleteLoggingServer(ctx context.Context, req *pb.DeleteLoggingServerRequest) (*longrunningpb.Operation, error) {
	name, err := s.parseLoggingServerName(req.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	deleted := &pb.LoggingServer{}
	if err := s.storage.Delete(ctx, fqn, deleted); err != nil {
		return nil, err
	}

	prefix := fmt.Sprintf("projects/%s/locations/%s", name.Project.ID, name.Location)
	metadata := &pb.OperationMetadata{
		CreateTime: timestamppb.Now(),
		Target:     fqn,
		ApiVersion: "v1",
		Verb:       "delete",
	}
	return s.operations.StartLRO(ctx, prefix, metadata, func() (proto.Message, error) {
		metadata.EndTime = timestamppb.Now()
		return &emptypb.Empty{}, nil
	})
}

func (s *VMwareEngineV1) ListLoggingServers(ctx context.Context, req *pb.ListLoggingServersRequest) (*pb.ListLoggingServersResponse, error) {
	parent := req.Parent
	tokens := strings.Split(parent, "/")
	if len(tokens) != 6 || tokens[0] != "projects" || tokens[2] != "locations" || tokens[4] != "privateClouds" {
		return nil, status.Errorf(codes.InvalidArgument, "parent %q is not valid", parent)
	}

	response := &pb.ListLoggingServersResponse{}
	findPrefix := parent + "/loggingServers/"

	var keys []string
	keyKind := (&pb.LoggingServer{}).ProtoReflect().Descriptor()
	if err := s.storage.List(ctx, keyKind, storage.ListOptions{
		Prefix: findPrefix,
	}, func(obj proto.Message) error {
		item := obj.(*pb.LoggingServer)
		keys = append(keys, item.Name)
		return nil
	}); err != nil {
		return nil, err
	}

	for _, k := range keys {
		item := &pb.LoggingServer{}
		if err := s.storage.Get(ctx, k, item); err != nil {
			return nil, err
		}
		response.LoggingServers = append(response.LoggingServers, item)
	}

	return response, nil
}
