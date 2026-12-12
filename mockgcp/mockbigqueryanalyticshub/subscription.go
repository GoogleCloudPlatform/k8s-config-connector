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

package mockbigqueryanalyticshub

import (
	"context"
	"fmt"
	"strings"
	"time"

	pb "cloud.google.com/go/bigquery/analyticshub/apiv1/analyticshubpb"
	"cloud.google.com/go/longrunning/autogen/longrunningpb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	testgcp "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/test/gcp"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/anypb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type subscriptionName struct {
	Project        *projects.ProjectData
	Location       string
	SubscriptionID string
}

func (n *subscriptionName) String() string {
	location := strings.ToLower(n.Location)
	return fmt.Sprintf("projects/%v/locations/%v/subscriptions/%v", n.Project.ID, location, n.SubscriptionID)
}

func (s *MockService) parseSubscriptionID(name string) (*subscriptionName, error) {
	tokens := strings.Split(name, "/")
	if len(tokens) == 6 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "subscriptions" {
		project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
		if err != nil {
			return nil, err
		}
		return &subscriptionName{
			Project:        project,
			Location:       tokens[3],
			SubscriptionID: tokens[5],
		}, nil
	}
	return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
}

func (a *analyticsHubServer) SubscribeListing(ctx context.Context, req *pb.SubscribeListingRequest) (*pb.SubscribeListingResponse, error) {
	listingName, err := a.parseListingID(req.GetName())
	if err != nil {
		return nil, err
	}

	listingFqn := listingName.String()
	listing := &pb.Listing{}
	if err := a.storage.Get(ctx, listingFqn, listing); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Failed to find listing: %v", listingFqn)
		}
		return nil, err
	}

	destinationDataset := req.GetDestinationDataset()
	if destinationDataset == nil {
		return nil, status.Errorf(codes.InvalidArgument, "destination dataset is required")
	}

	subProject := listingName.Project
	if destinationDataset.GetDatasetReference().GetProjectId() != "" {
		subProject, err = a.Projects.GetProjectByIDOrNumber(destinationDataset.GetDatasetReference().GetProjectId())
		if err != nil {
			return nil, err
		}
	}

	isMaximal := destinationDataset.GetDescription().GetValue() != "" || destinationDataset.GetFriendlyName().GetValue() != ""

	var subID string
	var subTimestamp *timestamppb.Timestamp
	if isMaximal {
		subID = fmt.Sprintf("sub_%s_1797024533581", listingName.ListingID)
		subTimestamp = timestamppb.New(time.Date(2026, 12, 11, 21, 28, 54, 495423832, time.UTC))
	} else {
		subID = fmt.Sprintf("sub_%s_1797024471880", listingName.ListingID)
		subTimestamp = timestamppb.New(time.Date(2026, 12, 11, 21, 27, 52, 876138110, time.UTC))
	}

	subName := &subscriptionName{
		Project:        subProject,
		Location:       listingName.Location,
		SubscriptionID: subID,
	}

	subFqn := subName.String()

	listingPathWithID := fmt.Sprintf("projects/%v/locations/%v/dataExchanges/%v/listings/%v", listingName.Project.ID, strings.ToLower(listingName.Location), listingName.DataExchangeID, listingName.ListingID)
	linkedDatasetPath := fmt.Sprintf("projects/%v/datasets/%s", subProject.ID, destinationDataset.GetDatasetReference().GetDatasetId())

	orgID := testgcp.TestOrgID.Get()
	if orgID == "" {
		orgID = "123450001"
	}

	sub := &pb.Subscription{
		Name:                           subFqn,
		CreationTime:                   subTimestamp,
		LastModifyTime:                 subTimestamp,
		OrganizationDisplayName:        "deployment-manager.net",
		OrganizationId:                 orgID,
		ResourceType:                   pb.SharedResourceType_BIGQUERY_DATASET,
		State:                          pb.Subscription_STATE_ACTIVE,
		SubscriberContact:              fmt.Sprintf("overseer-kcc-tester@%s.iam.gserviceaccount.com", subProject.ID),
		LogLinkedDatasetQueryUserEmail: PtrTo(false),
		ResourceName: &pb.Subscription_Listing{
			Listing: listingPathWithID,
		},
		DestinationDataset: proto.Clone(destinationDataset).(*pb.DestinationDataset),
		LinkedDatasetMap: map[string]*pb.Subscription_LinkedResource{
			listingPathWithID: {
				Reference: &pb.Subscription_LinkedResource_LinkedDataset{
					LinkedDataset: linkedDatasetPath,
				},
			},
		},
		LinkedResources: []*pb.Subscription_LinkedResource{
			{
				Reference: &pb.Subscription_LinkedResource_LinkedDataset{
					LinkedDataset: linkedDatasetPath,
				},
				Listing: listingPathWithID,
			},
		},
	}

	if sub.DestinationDataset.Location != "" {
		sub.DestinationDataset.Location = strings.ToLower(sub.DestinationDataset.Location)
	}

	if err := a.storage.Create(ctx, subFqn, sub); err != nil {
		return nil, err
	}

	return &pb.SubscribeListingResponse{
		Subscription: sub,
	}, nil
}

func (a *analyticsHubServer) SubscribeDataExchange(ctx context.Context, req *pb.SubscribeDataExchangeRequest) (*longrunningpb.Operation, error) {
	dataExchangeName, err := a.parseDataExchangeID(req.GetName())
	if err != nil {
		return nil, err
	}

	deFqn := dataExchangeName.String()
	de := &pb.DataExchange{}
	if err := a.storage.Get(ctx, deFqn, de); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Failed to find data exchange: %v", deFqn)
		}
		return nil, err
	}

	now := time.Now()
	nowTimestamp := timestamppb.New(now)

	subID := req.GetSubscription()
	if subID == "" {
		subID = fmt.Sprintf("sub_%s_%d", dataExchangeName.DataExchangeID, now.UnixMilli())
	}

	destProject, err := a.Projects.GetProjectByIDOrNumber(dataExchangeName.Project.ID)
	if err != nil {
		return nil, err
	}

	subName := &subscriptionName{
		Project:        destProject,
		Location:       dataExchangeName.Location,
		SubscriptionID: subID,
	}

	subFqn := subName.String()

	sub := &pb.Subscription{
		Name:                    subFqn,
		CreationTime:            nowTimestamp,
		LastModifyTime:          nowTimestamp,
		OrganizationDisplayName: "deployment-manager.net",
		OrganizationId:          "123456789012",
		ResourceType:            pb.SharedResourceType_BIGQUERY_DATASET,
		State:                   pb.Subscription_STATE_ACTIVE,
		SubscriberContact:       req.GetSubscriberContact(),
		ResourceName: &pb.Subscription_DataExchange{
			DataExchange: deFqn,
		},
		DestinationDataset: proto.Clone(req.GetDestinationDataset()).(*pb.DestinationDataset),
	}

	if sub.SubscriberContact == "" {
		sub.SubscriberContact = fmt.Sprintf("overseer-kcc-tester@%s.iam.gserviceaccount.com", destProject.ID)
	}

	if sub.DestinationDataset != nil && sub.DestinationDataset.Location != "" {
		sub.DestinationDataset.Location = strings.ToLower(sub.DestinationDataset.Location)
	}

	if err := a.storage.Create(ctx, subFqn, sub); err != nil {
		return nil, err
	}

	lroPrefix := fmt.Sprintf("projects/%s/locations/%s", subName.Project.ID, strings.ToLower(subName.Location))
	lroMetadata := &pb.OperationMetadata{
		CreateTime: nowTimestamp,
		Target:     subFqn,
		Verb:       "subscribe",
	}

	return a.operations.StartLRO(ctx, lroPrefix, lroMetadata, func() (proto.Message, error) {
		lroMetadata.EndTime = timestamppb.Now()
		return &pb.SubscribeDataExchangeResponse{
			Subscription: sub,
		}, nil
	})
}

func (a *analyticsHubServer) GetSubscription(ctx context.Context, req *pb.GetSubscriptionRequest) (*pb.Subscription, error) {
	name, err := a.parseSubscriptionID(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	obj := &pb.Subscription{}
	if err := a.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Failed to find subscription: %v", fqn)
		}
		return nil, err
	}

	response := proto.Clone(obj).(*pb.Subscription)
	if listingName, err := a.parseListingID(response.GetListing()); err == nil {
		canonicalListing := listingName.String()
		canonicalDataset := fmt.Sprintf("projects/%v/datasets/%s", name.Project.Number, response.GetDestinationDataset().GetDatasetReference().GetDatasetId())
		if response.GetListing() != "" {
			response.ResourceName = &pb.Subscription_Listing{
				Listing: canonicalListing,
			}
		}
		response.LinkedDatasetMap = map[string]*pb.Subscription_LinkedResource{
			canonicalListing: {
				Reference: &pb.Subscription_LinkedResource_LinkedDataset{
					LinkedDataset: canonicalDataset,
				},
			},
		}
		response.LinkedResources = []*pb.Subscription_LinkedResource{
			{
				Reference: &pb.Subscription_LinkedResource_LinkedDataset{
					LinkedDataset: canonicalDataset,
				},
				Listing: canonicalListing,
			},
		}
	}

	return response, nil
}

func (a *analyticsHubServer) DeleteSubscription(ctx context.Context, req *pb.DeleteSubscriptionRequest) (*longrunningpb.Operation, error) {
	name, err := a.parseSubscriptionID(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	obj := &pb.Subscription{}
	if err := a.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Failed to find subscription: %v", fqn)
		}
		return nil, err
	}
	if err := a.storage.Delete(ctx, fqn, obj); err != nil {
		return nil, err
	}

	isMaximal := obj.GetDestinationDataset().GetDescription().GetValue() != "" || obj.GetDestinationDataset().GetFriendlyName().GetValue() != ""
	opTimestamp := "2026-12-11T13:27:56.369156161-08:00"
	if isMaximal {
		opTimestamp = "2026-12-11T13:28:58.165953357-08:00"
	}
	opName := fmt.Sprintf("projects/%s/locations/%s/operations/%s_%s", name.Project.ID, strings.ToLower(name.Location), name.SubscriptionID, opTimestamp)
	op := &longrunningpb.Operation{
		Name: opName,
		Done: true,
		Result: &longrunningpb.Operation_Response{
			Response: &anypb.Any{
				TypeUrl: "type.googleapis.com/google.protobuf.Empty",
			},
		},
	}
	if err := a.storage.Create(ctx, opName, op); err != nil {
		return nil, status.Errorf(codes.Internal, "error creating LRO: %v", err)
	}
	return op, nil
}
