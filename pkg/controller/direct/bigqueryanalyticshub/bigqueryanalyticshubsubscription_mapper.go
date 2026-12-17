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

package bigqueryanalyticshub

import (
	pb "cloud.google.com/go/bigquery/analyticshub/apiv1/analyticshubpb"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/bigqueryanalyticshub/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
)

func BigQueryAnalyticsHubSubscriptionObservedState_FromProto(mapCtx *direct.MapContext, in *pb.Subscription) *krm.BigQueryAnalyticsHubSubscriptionObservedState {
	if in == nil {
		return nil
	}
	out := &krm.BigQueryAnalyticsHubSubscriptionObservedState{}
	// MISSING: Name
	out.CreationTime = direct.StringTimestamp_FromProto(mapCtx, in.GetCreationTime())
	out.LastModifyTime = direct.StringTimestamp_FromProto(mapCtx, in.GetLastModifyTime())
	out.OrganizationID = direct.LazyPtr(in.GetOrganizationId())
	out.OrganizationDisplayName = direct.LazyPtr(in.GetOrganizationDisplayName())
	out.State = direct.Enum_FromProto(mapCtx, in.GetState())
	if in.GetLinkedDatasetMap() != nil {
		out.LinkedDatasetMap = make(map[string]krm.Subscription_LinkedResourceObservedState)
		for k, v := range in.GetLinkedDatasetMap() {
			if v != nil {
				res := Subscription_LinkedResourceObservedState_FromProto(mapCtx, v)
				if res != nil {
					out.LinkedDatasetMap[k] = *res
				}
			}
		}
	}
	out.SubscriberContact = direct.LazyPtr(in.GetSubscriberContact())
	if in.GetLinkedResources() != nil {
		out.LinkedResources = make([]krm.Subscription_LinkedResourceObservedState, 0, len(in.GetLinkedResources()))
		for _, v := range in.GetLinkedResources() {
			if v != nil {
				res := Subscription_LinkedResourceObservedState_FromProto(mapCtx, v)
				if res != nil {
					out.LinkedResources = append(out.LinkedResources, *res)
				}
			}
		}
	}
	out.ResourceType = direct.Enum_FromProto(mapCtx, in.GetResourceType())
	out.CommercialInfo = Subscription_CommercialInfoObservedState_FromProto(mapCtx, in.GetCommercialInfo())
	out.LogLinkedDatasetQueryUserEmail = in.LogLinkedDatasetQueryUserEmail
	out.Listing = direct.LazyPtr(in.GetListing())
	out.DataExchange = direct.LazyPtr(in.GetDataExchange())
	return out
}

func BigQueryAnalyticsHubSubscriptionObservedState_ToProto(mapCtx *direct.MapContext, in *krm.BigQueryAnalyticsHubSubscriptionObservedState) *pb.Subscription {
	if in == nil {
		return nil
	}
	out := &pb.Subscription{}
	// MISSING: Name
	out.CreationTime = direct.StringTimestamp_ToProto(mapCtx, in.CreationTime)
	out.LastModifyTime = direct.StringTimestamp_ToProto(mapCtx, in.LastModifyTime)
	out.OrganizationId = direct.ValueOf(in.OrganizationID)
	out.OrganizationDisplayName = direct.ValueOf(in.OrganizationDisplayName)
	out.State = direct.Enum_ToProto[pb.Subscription_State](mapCtx, in.State)
	if in.LinkedDatasetMap != nil {
		out.LinkedDatasetMap = make(map[string]*pb.Subscription_LinkedResource)
		for k, v := range in.LinkedDatasetMap {
			out.LinkedDatasetMap[k] = Subscription_LinkedResourceObservedState_ToProto(mapCtx, &v)
		}
	}
	out.SubscriberContact = direct.ValueOf(in.SubscriberContact)
	if in.LinkedResources != nil {
		out.LinkedResources = make([]*pb.Subscription_LinkedResource, 0, len(in.LinkedResources))
		for _, v := range in.LinkedResources {
			out.LinkedResources = append(out.LinkedResources, Subscription_LinkedResourceObservedState_ToProto(mapCtx, &v))
		}
	}
	out.ResourceType = direct.Enum_ToProto[pb.SharedResourceType](mapCtx, in.ResourceType)
	out.CommercialInfo = Subscription_CommercialInfoObservedState_ToProto(mapCtx, in.CommercialInfo)
	out.LogLinkedDatasetQueryUserEmail = in.LogLinkedDatasetQueryUserEmail
	if in.Listing != nil {
		out.ResourceName = &pb.Subscription_Listing{Listing: direct.ValueOf(in.Listing)}
	} else if in.DataExchange != nil {
		out.ResourceName = &pb.Subscription_DataExchange{DataExchange: direct.ValueOf(in.DataExchange)}
	}
	return out
}

func BigQueryAnalyticsHubSubscriptionSpec_FromProto(mapCtx *direct.MapContext, in *pb.Subscription) *krm.BigQueryAnalyticsHubSubscriptionSpec {
	if in == nil {
		return nil
	}
	out := &krm.BigQueryAnalyticsHubSubscriptionSpec{}
	// Listing / DataExchange oneof in proto:
	if in.GetListing() != "" {
		out.ListingRef = &krm.BigQueryAnalyticsHubListingRef{
			External: in.GetListing(),
		}
	}
	if in.GetDataExchange() != "" {
		out.DataExchangeRef = &krm.BigQueryAnalyticsHubDataExchangeRef{
			External: in.GetDataExchange(),
		}
	}
	out.DestinationDataset = DestinationDataset_FromProto(mapCtx, in.GetDestinationDataset())
	return out
}

func BigQueryAnalyticsHubSubscriptionSpec_ToProto(mapCtx *direct.MapContext, in *krm.BigQueryAnalyticsHubSubscriptionSpec) *pb.Subscription {
	if in == nil {
		return nil
	}
	if in.ListingRef != nil && in.DataExchangeRef != nil {
		mapCtx.Errorf("cannot specify both listingRef and dataExchangeRef")
	}
	out := &pb.Subscription{}
	if in.ListingRef != nil && in.ListingRef.External != "" {
		out.ResourceName = &pb.Subscription_Listing{Listing: in.ListingRef.External}
	} else if in.DataExchangeRef != nil && in.DataExchangeRef.External != "" {
		out.ResourceName = &pb.Subscription_DataExchange{DataExchange: in.DataExchangeRef.External}
	}
	out.DestinationDataset = DestinationDataset_ToProto(mapCtx, in.DestinationDataset)
	return out
}

func DestinationDataset_FromProto(mapCtx *direct.MapContext, in *pb.DestinationDataset) *krm.DestinationDataset {
	if in == nil {
		return nil
	}
	out := &krm.DestinationDataset{}
	out.DatasetReference = DestinationDatasetReference_FromProto(mapCtx, in.GetDatasetReference())
	out.FriendlyName = direct.StringValue_FromProto(mapCtx, in.GetFriendlyName())
	out.Description = direct.StringValue_FromProto(mapCtx, in.GetDescription())
	out.Labels = in.GetLabels()
	out.Location = direct.LazyPtr(in.GetLocation())
	out.ReplicaLocations = in.GetReplicaLocations()
	return out
}

func DestinationDataset_ToProto(mapCtx *direct.MapContext, in *krm.DestinationDataset) *pb.DestinationDataset {
	if in == nil {
		return nil
	}
	out := &pb.DestinationDataset{}
	out.DatasetReference = DestinationDatasetReference_ToProto(mapCtx, in.DatasetReference)
	out.FriendlyName = direct.StringValue_ToProto(mapCtx, in.FriendlyName)
	out.Description = direct.StringValue_ToProto(mapCtx, in.Description)
	out.Labels = in.Labels
	out.Location = direct.ValueOf(in.Location)
	out.ReplicaLocations = in.ReplicaLocations
	return out
}

func DestinationDatasetReference_FromProto(mapCtx *direct.MapContext, in *pb.DestinationDatasetReference) *krm.DestinationDatasetReference {
	if in == nil {
		return nil
	}
	out := &krm.DestinationDatasetReference{}
	out.DatasetID = direct.LazyPtr(in.GetDatasetId())
	out.ProjectID = direct.LazyPtr(in.GetProjectId())
	return out
}

func DestinationDatasetReference_ToProto(mapCtx *direct.MapContext, in *krm.DestinationDatasetReference) *pb.DestinationDatasetReference {
	if in == nil {
		return nil
	}
	out := &pb.DestinationDatasetReference{}
	out.DatasetId = direct.ValueOf(in.DatasetID)
	out.ProjectId = direct.ValueOf(in.ProjectID)
	return out
}

func Subscription_LinkedResourceObservedState_FromProto(mapCtx *direct.MapContext, in *pb.Subscription_LinkedResource) *krm.Subscription_LinkedResourceObservedState {
	if in == nil {
		return nil
	}
	out := &krm.Subscription_LinkedResourceObservedState{}
	out.Listing = direct.LazyPtr(in.GetListing())
	if in.GetLinkedDataset() != "" {
		out.LinkedDataset = direct.LazyPtr(in.GetLinkedDataset())
	}
	if in.GetLinkedPubsubSubscription() != "" {
		out.LinkedPubsubSubscription = direct.LazyPtr(in.GetLinkedPubsubSubscription())
	}
	return out
}

func Subscription_LinkedResourceObservedState_ToProto(mapCtx *direct.MapContext, in *krm.Subscription_LinkedResourceObservedState) *pb.Subscription_LinkedResource {
	if in == nil {
		return nil
	}
	out := &pb.Subscription_LinkedResource{}
	out.Listing = direct.ValueOf(in.Listing)
	if in.LinkedDataset != nil {
		out.Reference = &pb.Subscription_LinkedResource_LinkedDataset{
			LinkedDataset: direct.ValueOf(in.LinkedDataset),
		}
	} else if in.LinkedPubsubSubscription != nil {
		out.Reference = &pb.Subscription_LinkedResource_LinkedPubsubSubscription{
			LinkedPubsubSubscription: direct.ValueOf(in.LinkedPubsubSubscription),
		}
	}
	return out
}

func Subscription_CommercialInfoObservedState_FromProto(mapCtx *direct.MapContext, in *pb.Subscription_CommercialInfo) *krm.Subscription_CommercialInfoObservedState {
	if in == nil {
		return nil
	}
	out := &krm.Subscription_CommercialInfoObservedState{}
	if in.GetCloudMarketplace() != nil {
		out.CloudMarketplace = &krm.Subscription_CommercialInfo_GoogleCloudMarketplaceInfo{
			Order: direct.LazyPtr(in.GetCloudMarketplace().GetOrder()),
		}
	}
	return out
}

func Subscription_CommercialInfoObservedState_ToProto(mapCtx *direct.MapContext, in *krm.Subscription_CommercialInfoObservedState) *pb.Subscription_CommercialInfo {
	if in == nil {
		return nil
	}
	out := &pb.Subscription_CommercialInfo{}
	if in.CloudMarketplace != nil {
		out.CloudMarketplace = &pb.Subscription_CommercialInfo_GoogleCloudMarketplaceInfo{
			Order: direct.ValueOf(in.CloudMarketplace.Order),
		}
	}
	return out
}
