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

// proto.message: google.cloud.redis.cluster.v1.AuthToken
package v1alpha1

import (
	"context"
	"testing"

	"github.com/GoogleCloudPlatform/k8s-config-connector/apis/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/apis/common/identity"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestRedisAuthTokenIdentity_Conformance(t *testing.T) {
	identity.AssertConformance(t, identity.ConformanceCase[RedisAuthTokenIdentity]{
		SampleExternal:        "projects/my-project/locations/us-central1/clusters/my-cluster/tokenAuthUsers/my-token-auth-user/authTokens/my-auth-token",
		WantHost:              "redis.googleapis.com",
		WantParent:            "projects/my-project/locations/us-central1/clusters/my-cluster/tokenAuthUsers/my-token-auth-user",
		ExpectServerGenerated: true,
		WantIdentity: &RedisAuthTokenIdentity{
			Project:       "my-project",
			Location:      "us-central1",
			Cluster:       "my-cluster",
			TokenAuthUser: "my-token-auth-user",
			AuthToken:     "my-auth-token",
		},
		Ref: &RedisAuthTokenRef{},
	})
}

func TestRedisAuthTokenIdentity(t *testing.T) {
	testCases := []struct {
		name        string
		obj         *RedisAuthToken
		expected    *RedisAuthTokenIdentity
		expectedErr string
	}{
		{
			name: "service-generated resourceID (empty spec.resourceID)",
			obj: &RedisAuthToken{
				Spec: RedisAuthTokenSpec{
					ParentRef: &RedisTokenAuthUserRef{
						External: "projects/my-project/locations/us-central1/clusters/my-cluster/tokenAuthUsers/my-user",
					},
				},
			},
			expected: &RedisAuthTokenIdentity{
				Project:       "my-project",
				Location:      "us-central1",
				Cluster:       "my-cluster",
				TokenAuthUser: "my-user",
				AuthToken:     "",
			},
		},
		{
			name: "explicit resourceID",
			obj: &RedisAuthToken{
				Spec: RedisAuthTokenSpec{
					ResourceID: common.LazyPtr("version-2"),
					ParentRef: &RedisTokenAuthUserRef{
						External: "projects/my-project/locations/us-central1/clusters/my-cluster/tokenAuthUsers/my-user",
					},
				},
			},
			expected: &RedisAuthTokenIdentity{
				Project:       "my-project",
				Location:      "us-central1",
				Cluster:       "my-cluster",
				TokenAuthUser: "my-user",
				AuthToken:     "version-2",
			},
		},
		{
			name: "service-generated resourceID with status.externalRef",
			obj: &RedisAuthToken{
				Spec: RedisAuthTokenSpec{
					ParentRef: &RedisTokenAuthUserRef{
						External: "projects/my-project/locations/us-central1/clusters/my-cluster/tokenAuthUsers/my-user",
					},
				},
				Status: RedisAuthTokenStatus{
					ExternalRef: common.LazyPtr("projects/my-project/locations/us-central1/clusters/my-cluster/tokenAuthUsers/my-user/authTokens/version-2"),
				},
			},
			expected: &RedisAuthTokenIdentity{
				Project:       "my-project",
				Location:      "us-central1",
				Cluster:       "my-cluster",
				TokenAuthUser: "my-user",
				AuthToken:     "version-2",
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			scheme := runtime.NewScheme()
			if err := AddToScheme(scheme); err != nil {
				t.Fatalf("AddToScheme failed: %v", err)
			}
			fakeClient := fake.NewClientBuilder().WithScheme(scheme).Build()

			id, err := tc.obj.GetIdentity(context.Background(), fakeClient)
			if tc.expectedErr != "" {
				if err == nil || err.Error() != tc.expectedErr {
					t.Fatalf("expected error %q, got %v", tc.expectedErr, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			authTokenID, ok := id.(*RedisAuthTokenIdentity)
			if !ok {
				t.Fatalf("unexpected identity type: %T", id)
			}
			if *authTokenID != *tc.expected {
				t.Fatalf("expected identity %+v, got %+v", tc.expected, authTokenID)
			}
		})
	}
}
