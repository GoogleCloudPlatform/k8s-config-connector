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
	"context"
	"strings"
	"testing"

	analyticshubpb "cloud.google.com/go/bigquery/analyticshub/apiv1/analyticshubpb"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/bigqueryanalyticshub/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
)

func TestSubscriptionSourceRefValidation(t *testing.T) {
	ctx := context.Background()

	tests := []struct {
		name        string
		spec        krm.BigQueryAnalyticsHubSubscriptionSpec
		wantErr     string
		checkUpdate bool
	}{
		{
			name: "both listingRef and dataExchangeRef specified in Create",
			spec: krm.BigQueryAnalyticsHubSubscriptionSpec{
				ListingRef: &krm.BigQueryAnalyticsHubListingRef{
					External: "projects/p/locations/l/dataExchanges/d/listings/list1",
				},
				DataExchangeRef: &krm.BigQueryAnalyticsHubDataExchangeRef{
					External: "projects/p/locations/l/dataExchanges/d",
				},
			},
			wantErr:     "cannot specify both listingRef and dataExchangeRef",
			checkUpdate: true,
		},
		{
			name:    "neither listingRef nor dataExchangeRef specified in Create",
			spec:    krm.BigQueryAnalyticsHubSubscriptionSpec{},
			wantErr: "exactly one of listingRef or dataExchangeRef must be specified",
		},
		{
			name: "listingRef specified with empty external in Create",
			spec: krm.BigQueryAnalyticsHubSubscriptionSpec{
				ListingRef: &krm.BigQueryAnalyticsHubListingRef{
					External: "",
				},
			},
			wantErr: "listingRef.external is required",
		},
		{
			name: "dataExchangeRef specified with empty external in Create",
			spec: krm.BigQueryAnalyticsHubSubscriptionSpec{
				DataExchangeRef: &krm.BigQueryAnalyticsHubDataExchangeRef{
					External: "",
				},
			},
			wantErr: "dataExchangeRef.external is required",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			adapter := &SubscriptionAdapter{
				id: &krm.BigQueryAnalyticsHubSubscriptionIdentity{
					Project:      "p",
					Location:     "l",
					Subscription: "s",
				},
				desired: &krm.BigQueryAnalyticsHubSubscription{
					Spec: tc.spec,
				},
			}

			err := adapter.Create(ctx, &directbase.CreateOperation{})
			if err == nil {
				t.Fatalf("Create() expected error containing %q, got nil", tc.wantErr)
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("Create() error = %v, want substring %q", err, tc.wantErr)
			}

			if tc.checkUpdate {
				adapter.actual = &analyticshubpb.Subscription{}
				err = adapter.Update(ctx, &directbase.UpdateOperation{})
				if err == nil {
					t.Fatalf("Update() expected error containing %q, got nil", tc.wantErr)
				}
				if !strings.Contains(err.Error(), tc.wantErr) {
					t.Errorf("Update() error = %v, want substring %q", err, tc.wantErr)
				}
			}
		})
	}
}

func TestSubscriptionSpec_ToProto_MutualExclusion(t *testing.T) {
	mapCtx := &direct.MapContext{}
	spec := &krm.BigQueryAnalyticsHubSubscriptionSpec{
		ListingRef: &krm.BigQueryAnalyticsHubListingRef{
			External: "projects/p/locations/l/dataExchanges/d/listings/list1",
		},
		DataExchangeRef: &krm.BigQueryAnalyticsHubDataExchangeRef{
			External: "projects/p/locations/l/dataExchanges/d",
		},
	}

	_ = BigQueryAnalyticsHubSubscriptionSpec_ToProto(mapCtx, spec)
	if mapCtx.Err() == nil {
		t.Fatal("expected error when both listingRef and dataExchangeRef are set, got nil")
	}
	if !strings.Contains(mapCtx.Err().Error(), "cannot specify both listingRef and dataExchangeRef") {
		t.Errorf("unexpected error message: %v", mapCtx.Err())
	}
}
