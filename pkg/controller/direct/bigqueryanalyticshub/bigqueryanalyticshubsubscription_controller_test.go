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
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/lifecyclehandler"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/tools/record"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestSubscriptionAdapter_Update(t *testing.T) {
	ctx := context.Background()

	tests := []struct {
		name        string
		desiredLoc  string
		actualLoc   string
		expectError bool
		errContains string
	}{
		{
			name:        "matching location with case differences (US vs us) succeeds without diff",
			desiredLoc:  "US",
			actualLoc:   "us",
			expectError: false,
		},
		{
			name:        "matching location with identical case succeeds",
			desiredLoc:  "us",
			actualLoc:   "us",
			expectError: false,
		},
		{
			name:        "differing locations report unsupported update",
			desiredLoc:  "us-east1",
			actualLoc:   "us-central1",
			expectError: true,
			errContains: "updating BigQueryAnalyticsHubSubscription is not supported",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			desired := &krm.BigQueryAnalyticsHubSubscription{
				Spec: krm.BigQueryAnalyticsHubSubscriptionSpec{
					ListingRef: &krm.BigQueryAnalyticsHubListingRef{
						External: "projects/test-project/locations/us/dataExchanges/test-de/listings/test-listing",
					},
					DestinationDataset: &krm.DestinationDataset{
						DatasetReference: &krm.DestinationDatasetReference{
							DatasetID: direct.LazyPtr("dst_test"),
							ProjectID: direct.LazyPtr("test-project"),
						},
						Location: &tc.desiredLoc,
					},
				},
			}

			actual := &analyticshubpb.Subscription{
				ResourceName: &analyticshubpb.Subscription_Listing{
					Listing: "projects/test-project/locations/us/dataExchanges/test-de/listings/test-listing",
				},
				DestinationDataset: &analyticshubpb.DestinationDataset{
					DatasetReference: &analyticshubpb.DestinationDatasetReference{
						DatasetId: "dst_test",
						ProjectId: "test-project",
					},
					Location: tc.actualLoc,
				},
			}

			adapter := &SubscriptionAdapter{
				id: &krm.BigQueryAnalyticsHubSubscriptionIdentity{
					Project:      "test-project",
					Location:     "us",
					Subscription: "test-sub",
				},
				desired: desired,
				actual:  actual,
			}

			u := &unstructured.Unstructured{}
			u.SetGroupVersionKind(krm.BigQueryAnalyticsHubSubscriptionGVK)
			u.SetName("test-sub")
			u.SetNamespace("test-ns")

			scheme := runtime.NewScheme()
			k8sClient := fake.NewClientBuilder().WithScheme(scheme).WithRuntimeObjects(u).WithStatusSubresource(u).Build()
			lh := lifecyclehandler.LifecycleHandler{Recorder: record.NewFakeRecorder(10)}
			updateOp := directbase.NewUpdateOperation(lh, k8sClient, u)

			err := adapter.Update(ctx, updateOp)
			if tc.expectError {
				if err == nil {
					t.Fatalf("expected error, got nil")
				}
				if tc.errContains != "" && !strings.Contains(err.Error(), tc.errContains) {
					t.Fatalf("expected error containing %q, got %v", tc.errContains, err)
				}
			} else {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
			}
		})
	}
}
