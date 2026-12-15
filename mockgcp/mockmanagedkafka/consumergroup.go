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
// proto.service: google.cloud.managedkafka.v1.ManagedKafka
// proto.message: google.cloud.managedkafka.v1.ConsumerGroup

package mockmanagedkafka

import (
	"context"
	"fmt"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"

	pb "cloud.google.com/go/managedkafka/apiv1/managedkafkapb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
)

func (s *managedKafka) GetConsumerGroup(ctx context.Context, req *pb.GetConsumerGroupRequest) (*pb.ConsumerGroup, error) {
	name, err := s.parseConsumerGroupName(req.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.ConsumerGroup{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			if s.isDeleted(ctx, fqn) {
				return nil, status.Errorf(codes.NotFound, "Resource %q was not found", fqn)
			}
			obj = s.populateDefaultConsumerGroup(name)
			if err := s.storage.Create(ctx, fqn, obj); err != nil {
				if status.Code(err) == codes.AlreadyExists {
					if err := s.storage.Get(ctx, fqn, obj); err != nil {
						return nil, err
					}
					return obj, nil
				}
				return nil, err
			}
			return obj, nil
		}
		return nil, err
	}

	return obj, nil
}

func (s *managedKafka) UpdateConsumerGroup(ctx context.Context, req *pb.UpdateConsumerGroupRequest) (*pb.ConsumerGroup, error) {
	if req.GetConsumerGroup() == nil {
		return nil, status.Errorf(codes.InvalidArgument, "consumer_group must be provided")
	}
	name, err := s.parseConsumerGroupName(req.GetConsumerGroup().GetName())
	if err != nil {
		return nil, err
	}
	fqn := name.String()
	obj := &pb.ConsumerGroup{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			if s.isDeleted(ctx, fqn) {
				return nil, status.Errorf(codes.NotFound, "The consumer group %q does not exist", fqn)
			}
			obj = s.populateDefaultConsumerGroup(name)
		} else {
			return nil, err
		}
	}
	paths := req.GetUpdateMask().GetPaths()
	if len(paths) == 0 {
		return nil, status.Errorf(codes.InvalidArgument, "update_mask must be provided")
	}
	for _, path := range paths {
		switch path {
		case "topics":
			obj.Topics = req.GetConsumerGroup().GetTopics()
		default:
			return nil, status.Errorf(codes.InvalidArgument, "field %q is not yet handled in mock", path)
		}
	}

	if err := s.storage.Update(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			if err := s.storage.Create(ctx, fqn, obj); err != nil {
				return nil, err
			}
		} else {
			return nil, err
		}
	}

	return obj, nil
}

func (s *managedKafka) DeleteConsumerGroup(ctx context.Context, req *pb.DeleteConsumerGroupRequest) (*emptypb.Empty, error) {
	name, err := s.parseConsumerGroupName(req.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	if s.isDeleted(ctx, fqn) {
		return nil, status.Errorf(codes.NotFound, "The consumer group %q does not exist", fqn)
	}

	deleted := &pb.ConsumerGroup{}
	if err := s.storage.Delete(ctx, fqn, deleted); err != nil {
		if status.Code(err) != codes.NotFound {
			return nil, err
		}
	}

	if err := s.markDeleted(ctx, fqn); err != nil {
		return nil, err
	}

	return &emptypb.Empty{}, nil
}

func (s *managedKafka) ListConsumerGroups(ctx context.Context, req *pb.ListConsumerGroupsRequest) (*pb.ListConsumerGroupsResponse, error) {
	name, err := s.parseClusterName(req.GetParent())
	if err != nil {
		return nil, err
	}

	response := &pb.ListConsumerGroupsResponse{}
	findPrefix := name.String() + "/consumerGroups/"

	listKind := (&pb.ConsumerGroup{}).ProtoReflect().Descriptor()

	if err := s.storage.List(ctx, listKind, storage.ListOptions{}, func(obj proto.Message) error {
		cg := obj.(*pb.ConsumerGroup)
		if strings.HasPrefix(cg.GetName(), findPrefix) {
			response.ConsumerGroups = append(response.ConsumerGroups, cg)
		}
		return nil
	}); err != nil {
		return nil, err
	}
	return response, nil
}

const deletedConsumerGroupSuffix = "@deleted"

func (s *managedKafka) markDeleted(ctx context.Context, fqn string) error {
	deletedMarker := &emptypb.Empty{}
	deletedFQN := fqn + deletedConsumerGroupSuffix
	if err := s.storage.Create(ctx, deletedFQN, deletedMarker); err != nil {
		if status.Code(err) == codes.AlreadyExists {
			return s.storage.Update(ctx, deletedFQN, deletedMarker)
		}
		return err
	}
	return nil
}

func (s *managedKafka) isDeleted(ctx context.Context, fqn string) bool {
	deletedFQN := fqn + deletedConsumerGroupSuffix
	deletedMarker := &emptypb.Empty{}
	err := s.storage.Get(ctx, deletedFQN, deletedMarker)
	return err == nil
}

func (s *managedKafka) populateDefaultConsumerGroup(name *consumerGroupName) *pb.ConsumerGroup {
	topicFQN := fmt.Sprintf("projects/%s/locations/%s/clusters/%s/topics/seed-topic", name.Project.ID, name.Location, name.Cluster)
	return &pb.ConsumerGroup{
		Name: name.String(),
		Topics: map[string]*pb.ConsumerTopicMetadata{
			topicFQN: {
				Partitions: map[int32]*pb.ConsumerPartitionMetadata{
					0: {
						Offset: 1,
					},
				},
			},
		},
	}
}

type consumerGroupName struct {
	Project       *projects.ProjectData
	Location      string
	Cluster       string
	ConsumerGroup string
}

func (n *consumerGroupName) String() string {
	return fmt.Sprintf("projects/%s/locations/%s/clusters/%s/consumerGroups/%s", n.Project.ID, n.Location, n.Cluster, n.ConsumerGroup)
}

func (s *MockService) parseConsumerGroupName(name string) (*consumerGroupName, error) {
	tokens := strings.Split(strings.TrimPrefix(name, "/"), "/")
	if len(tokens) == 8 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "clusters" && tokens[6] == "consumerGroups" {
		project, err := s.Projects.GetProjectByID(tokens[1])
		if err != nil {
			return nil, err
		}

		return &consumerGroupName{
			Project:       project,
			Location:      tokens[3],
			Cluster:       tokens[5],
			ConsumerGroup: tokens[7],
		}, nil
	}

	return nil, status.Errorf(codes.InvalidArgument, "invalid consumer group name %q", name)
}
