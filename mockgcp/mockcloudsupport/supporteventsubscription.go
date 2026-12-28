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

package mockcloudsupport

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "cloud.google.com/go/support/apiv2/supportpb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
)

type supportEventSubscriptionServer struct {
	*MockService
	pb.UnimplementedSupportEventSubscriptionServiceServer
}

type subscriptionName struct {
	Organization             string
	SupportEventSubscription string
}

func (n *subscriptionName) String() string {
	return fmt.Sprintf("organizations/%s/supportEventSubscriptions/%s", n.Organization, n.SupportEventSubscription)
}

func (n *subscriptionName) Parent() string {
	return fmt.Sprintf("organizations/%s", n.Organization)
}

func (s *MockService) parseSubscriptionName(name string) (*subscriptionName, error) {
	tokens := strings.Split(name, "/")
	if len(tokens) == 4 && tokens[0] == "organizations" && tokens[2] == "supportEventSubscriptions" {
		return &subscriptionName{
			Organization:             tokens[1],
			SupportEventSubscription: tokens[3],
		}, nil
	}
	return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid, must be of format organizations/{organization}/supportEventSubscriptions/{subscription}", name)
}

func (s *MockService) parseSubscriptionParent(parent string) (*subscriptionName, error) {
	tokens := strings.Split(parent, "/")
	if len(tokens) == 2 && tokens[0] == "organizations" {
		return &subscriptionName{
			Organization: tokens[1],
		}, nil
	}
	return nil, status.Errorf(codes.InvalidArgument, "parent %q is not valid, must be of format organizations/{organization}", parent)
}

func (s *supportEventSubscriptionServer) CreateSupportEventSubscription(ctx context.Context, req *pb.CreateSupportEventSubscriptionRequest) (*pb.SupportEventSubscription, error) {
	parent, err := s.parseSubscriptionParent(req.GetParent())
	if err != nil {
		return nil, err
	}

	subscription := req.GetSupportEventSubscription()
	if subscription == nil {
		return nil, status.Errorf(codes.InvalidArgument, "support_event_subscription is required")
	}

	if subscription.GetPubSubTopic() == "" {
		return nil, status.Errorf(codes.InvalidArgument, "pub_sub_topic is required")
	}

	var subscriptionID string
	if subscription.GetName() != "" {
		parts := strings.Split(subscription.GetName(), "/")
		subscriptionID = parts[len(parts)-1]
	}
	if subscriptionID == "" {
		subscriptionID = strings.ReplaceAll(uuid.New().String(), "-", "")[:12]
	}

	name := &subscriptionName{
		Organization:             parent.Organization,
		SupportEventSubscription: subscriptionID,
	}
	fqn := name.String()

	now := time.Now()
	obj := proto.Clone(subscription).(*pb.SupportEventSubscription)
	obj.Name = fqn
	obj.State = pb.SupportEventSubscription_WORKING
	obj.CreateTime = timestamppb.New(now)
	obj.UpdateTime = timestamppb.New(now)

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	return obj, nil
}

func (s *supportEventSubscriptionServer) GetSupportEventSubscription(ctx context.Context, req *pb.GetSupportEventSubscriptionRequest) (*pb.SupportEventSubscription, error) {
	name, err := s.parseSubscriptionName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	obj := &pb.SupportEventSubscription{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	return obj, nil
}

func (s *supportEventSubscriptionServer) UpdateSupportEventSubscription(ctx context.Context, req *pb.UpdateSupportEventSubscriptionRequest) (*pb.SupportEventSubscription, error) {
	subscription := req.GetSupportEventSubscription()
	if subscription == nil {
		return nil, status.Errorf(codes.InvalidArgument, "support_event_subscription is required")
	}

	name, err := s.parseSubscriptionName(subscription.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	obj := &pb.SupportEventSubscription{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	paths := req.GetUpdateMask().GetPaths()
	if len(paths) == 0 {
		paths = []string{"pub_sub_topic"}
	}

	for _, path := range paths {
		switch path {
		case "pub_sub_topic", "pubSubTopic":
			obj.PubSubTopic = subscription.GetPubSubTopic()
		default:
			return nil, status.Errorf(codes.InvalidArgument, "field %q is not updatable", path)
		}
	}

	obj.UpdateTime = timestamppb.New(time.Now())

	if err := s.storage.Update(ctx, fqn, obj); err != nil {
		return nil, err
	}

	return obj, nil
}

func (s *supportEventSubscriptionServer) DeleteSupportEventSubscription(ctx context.Context, req *pb.DeleteSupportEventSubscriptionRequest) (*pb.SupportEventSubscription, error) {
	name, err := s.parseSubscriptionName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	obj := &pb.SupportEventSubscription{}
	if err := s.storage.Delete(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	now := time.Now()
	obj.State = pb.SupportEventSubscription_DELETED
	obj.DeleteTime = timestamppb.New(now)
	obj.PurgeTime = timestamppb.New(now.Add(30 * 24 * time.Hour))

	return obj, nil
}

func (s *supportEventSubscriptionServer) ListSupportEventSubscriptions(ctx context.Context, req *pb.ListSupportEventSubscriptionsRequest) (*pb.ListSupportEventSubscriptionsResponse, error) {
	parent, err := s.parseSubscriptionParent(req.GetParent())
	if err != nil {
		return nil, err
	}

	response := &pb.ListSupportEventSubscriptionsResponse{}
	findPrefix := parent.Parent() + "/supportEventSubscriptions/"

	subscriptionKind := (&pb.SupportEventSubscription{}).ProtoReflect().Descriptor()
	if err := s.storage.List(ctx, subscriptionKind, storage.ListOptions{
		Prefix: findPrefix,
	}, func(obj proto.Message) error {
		item := obj.(*pb.SupportEventSubscription)
		response.SupportEventSubscriptions = append(response.SupportEventSubscriptions, item)
		return nil
	}); err != nil {
		return nil, err
	}

	return response, nil
}
