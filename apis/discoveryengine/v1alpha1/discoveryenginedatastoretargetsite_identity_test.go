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

package v1alpha1

import (
	"context"
	"testing"

	"github.com/GoogleCloudPlatform/k8s-config-connector/apis/common"
	"github.com/google/go-cmp/cmp"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestDiscoveryEngineDataStoreTargetSiteIdentity_FromExternal(t *testing.T) {
	tests := []struct {
		name    string
		ref     string
		wantErr bool
		want    *DiscoveryEngineDataStoreTargetSiteIdentity
	}{
		{
			name: "valid reference",
			ref:  "projects/my-project/locations/global/collections/default_collection/dataStores/my-datastore/siteSearchEngine/targetSites/my-targetsite",
			want: &DiscoveryEngineDataStoreTargetSiteIdentity{
				Project:    "my-project",
				Location:   "global",
				Collection: "default_collection",
				DataStore:  "my-datastore",
				TargetSite: "my-targetsite",
			},
		},
		{
			name: "full url",
			ref:  "https://discoveryengine.googleapis.com/projects/my-project/locations/global/collections/default_collection/dataStores/my-datastore/siteSearchEngine/targetSites/my-targetsite",
			want: &DiscoveryEngineDataStoreTargetSiteIdentity{
				Project:    "my-project",
				Location:   "global",
				Collection: "default_collection",
				DataStore:  "my-datastore",
				TargetSite: "my-targetsite",
			},
		},
		{
			name: "double slash prefix",
			ref:  "//discoveryengine.googleapis.com/projects/my-project/locations/global/collections/default_collection/dataStores/my-datastore/siteSearchEngine/targetSites/my-targetsite",
			want: &DiscoveryEngineDataStoreTargetSiteIdentity{
				Project:    "my-project",
				Location:   "global",
				Collection: "default_collection",
				DataStore:  "my-datastore",
				TargetSite: "my-targetsite",
			},
		},
		{
			name:    "invalid reference format",
			ref:     "invalid/format",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			i := &DiscoveryEngineDataStoreTargetSiteIdentity{}
			err := i.FromExternal(tt.ref)
			if (err != nil) != tt.wantErr {
				t.Errorf("FromExternal() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if !tt.wantErr {
				if diff := cmp.Diff(tt.want, i); diff != "" {
					t.Errorf("FromExternal() mismatch (-want +got):\n%s", diff)
				}
				if got := i.String(); got != "projects/my-project/locations/global/collections/default_collection/dataStores/my-datastore/siteSearchEngine/targetSites/my-targetsite" {
					t.Errorf("String() = %q, want %q", got, "projects/my-project/locations/global/collections/default_collection/dataStores/my-datastore/siteSearchEngine/targetSites/my-targetsite")
				}
				if got := i.ParentString(); got != "projects/my-project/locations/global/collections/default_collection/dataStores/my-datastore/siteSearchEngine" {
					t.Errorf("ParentString() = %q, want %q", got, "projects/my-project/locations/global/collections/default_collection/dataStores/my-datastore/siteSearchEngine")
				}
			}
		})
	}
}

func TestDiscoveryEngineDataStoreTargetSite_GetIdentity(t *testing.T) {
	ctx := context.Background()
	scheme := runtime.NewScheme()
	_ = AddToScheme(scheme)
	fakeClient := fake.NewClientBuilder().WithScheme(scheme).Build()

	tests := []struct {
		name                  string
		obj                   *DiscoveryEngineDataStoreTargetSite
		wantErr               bool
		want                  *DiscoveryEngineDataStoreTargetSiteIdentity
		wantIdentitySpecified bool
	}{
		{
			name: "GetIdentity with server-generated identity (defaulted from status)",
			obj: &DiscoveryEngineDataStoreTargetSite{
				Spec: DiscoveryEngineDataStoreTargetSiteSpec{
					DataStoreRef: &DiscoveryEngineDataStoreRef{
						External: "projects/my-project/locations/global/collections/default_collection/dataStores/my-datastore",
					},
				},
				Status: DiscoveryEngineDataStoreTargetSiteStatus{
					ExternalRef: common.LazyPtr("projects/my-project/locations/global/collections/default_collection/dataStores/my-datastore/siteSearchEngine/targetSites/server-gen-id"),
				},
			},
			want: &DiscoveryEngineDataStoreTargetSiteIdentity{
				Project:    "my-project",
				Location:   "global",
				Collection: "default_collection",
				DataStore:  "my-datastore",
				TargetSite: "server-gen-id",
			},
			wantIdentitySpecified: true,
		},
		{
			name: "GetIdentity with server-generated identity (defaulted from status with project number)",
			obj: &DiscoveryEngineDataStoreTargetSite{
				Spec: DiscoveryEngineDataStoreTargetSiteSpec{
					DataStoreRef: &DiscoveryEngineDataStoreRef{
						External: "projects/my-project/locations/global/collections/default_collection/dataStores/my-datastore",
					},
				},
				Status: DiscoveryEngineDataStoreTargetSiteStatus{
					ExternalRef: common.LazyPtr("projects/123456789012/locations/global/collections/default_collection/dataStores/my-datastore/siteSearchEngine/targetSites/server-gen-id"),
				},
			},
			want: &DiscoveryEngineDataStoreTargetSiteIdentity{
				Project:    "123456789012",
				Location:   "global",
				Collection: "default_collection",
				DataStore:  "my-datastore",
				TargetSite: "server-gen-id",
			},
			wantIdentitySpecified: true,
		},
		{
			name: "GetIdentity with specified resourceID",
			obj: &DiscoveryEngineDataStoreTargetSite{
				Spec: DiscoveryEngineDataStoreTargetSiteSpec{
					DataStoreRef: &DiscoveryEngineDataStoreRef{
						External: "projects/my-project/locations/global/collections/default_collection/dataStores/my-datastore",
					},
					ResourceID: common.LazyPtr("my-targetsite"),
				},
			},
			want: &DiscoveryEngineDataStoreTargetSiteIdentity{
				Project:    "my-project",
				Location:   "global",
				Collection: "default_collection",
				DataStore:  "my-datastore",
				TargetSite: "my-targetsite",
			},
			wantIdentitySpecified: true,
		},
		{
			name: "GetIdentity with specified resourceID and matching status externalRef",
			obj: &DiscoveryEngineDataStoreTargetSite{
				Spec: DiscoveryEngineDataStoreTargetSiteSpec{
					DataStoreRef: &DiscoveryEngineDataStoreRef{
						External: "projects/my-project/locations/global/collections/default_collection/dataStores/my-datastore",
					},
					ResourceID: common.LazyPtr("my-targetsite"),
				},
				Status: DiscoveryEngineDataStoreTargetSiteStatus{
					ExternalRef: common.LazyPtr("projects/123456789012/locations/global/collections/default_collection/dataStores/my-datastore/siteSearchEngine/targetSites/my-targetsite"),
				},
			},
			want: &DiscoveryEngineDataStoreTargetSiteIdentity{
				Project:    "123456789012",
				Location:   "global",
				Collection: "default_collection",
				DataStore:  "my-datastore",
				TargetSite: "my-targetsite",
			},
			wantIdentitySpecified: true,
		},
		{
			name: "GetIdentity with specified resourceID and mismatched status externalRef",
			obj: &DiscoveryEngineDataStoreTargetSite{
				Spec: DiscoveryEngineDataStoreTargetSiteSpec{
					DataStoreRef: &DiscoveryEngineDataStoreRef{
						External: "projects/my-project/locations/global/collections/default_collection/dataStores/my-datastore",
					},
					ResourceID: common.LazyPtr("my-targetsite"),
				},
				Status: DiscoveryEngineDataStoreTargetSiteStatus{
					ExternalRef: common.LazyPtr("projects/my-project/locations/global/collections/default_collection/dataStores/my-datastore/siteSearchEngine/targetSites/other-targetsite"),
				},
			},
			wantErr: true,
		},
		{
			name: "GetIdentity with empty status (not yet created)",
			obj: &DiscoveryEngineDataStoreTargetSite{
				Spec: DiscoveryEngineDataStoreTargetSiteSpec{
					DataStoreRef: &DiscoveryEngineDataStoreRef{
						External: "projects/my-project/locations/global/collections/default_collection/dataStores/my-datastore",
					},
				},
			},
			want: &DiscoveryEngineDataStoreTargetSiteIdentity{
				Project:    "my-project",
				Location:   "global",
				Collection: "default_collection",
				DataStore:  "my-datastore",
				TargetSite: "",
			},
			wantIdentitySpecified: false,
		},
		{
			name: "GetIdentity with missing spec.dataStoreRef",
			obj: &DiscoveryEngineDataStoreTargetSite{
				Spec: DiscoveryEngineDataStoreTargetSiteSpec{},
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			id, err := tt.obj.GetIdentity(ctx, fakeClient)
			if (err != nil) != tt.wantErr {
				t.Errorf("GetIdentity() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if !tt.wantErr {
				got, ok := id.(*DiscoveryEngineDataStoreTargetSiteIdentity)
				if !ok {
					t.Fatalf("GetIdentity() returned type %T, want *DiscoveryEngineDataStoreTargetSiteIdentity", id)
				}
				if diff := cmp.Diff(tt.want, got); diff != "" {
					t.Errorf("GetIdentity() mismatch (-want +got):\n%s", diff)
				}
				if got := got.HasIdentitySpecified(); got != tt.wantIdentitySpecified {
					t.Errorf("HasIdentitySpecified() = %v, want %v", got, tt.wantIdentitySpecified)
				}
			}
		})
	}
}
