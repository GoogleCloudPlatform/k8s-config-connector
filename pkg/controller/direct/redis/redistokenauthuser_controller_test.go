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

package redis

import (
	"context"
	"testing"

	clusterpb "cloud.google.com/go/redis/cluster/apiv1/clusterpb"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/redis/v1alpha1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

func TestRedisTokenAuthUser_Export(t *testing.T) {
	ctx := context.Background()

	id := &krm.RedisTokenAuthUserIdentity{
		Project:       "test-project",
		Location:      "us-central1",
		Cluster:       "test-cluster",
		TokenAuthUser: "test-user",
	}

	actual := &clusterpb.TokenAuthUser{
		Name: "projects/test-project/locations/us-central1/clusters/test-cluster/tokenAuthUsers/test-user",
	}

	adapter := &TokenAuthUserAdapter{
		id:     id,
		actual: actual,
	}

	u, err := adapter.Export(ctx)
	if err != nil {
		t.Fatalf("Export failed: %v", err)
	}

	if u == nil {
		t.Fatal("Export returned nil unstructured object")
	}

	if got, want := u.GroupVersionKind(), krm.RedisTokenAuthUserGVK; got != want {
		t.Errorf("GroupVersionKind() = %v, want %v", got, want)
	}

	spec, found, err := unstructured.NestedMap(u.Object, "spec")
	if err != nil {
		t.Fatalf("NestedMap spec failed: %v", err)
	}
	if !found {
		t.Fatal("spec field not found in unstructured object")
	}

	parentRef, found, _ := unstructured.NestedString(spec, "parentRef", "external")
	wantParentRef := "projects/test-project/locations/us-central1/clusters/test-cluster"
	if !found || parentRef != wantParentRef {
		t.Errorf("parentRef.external = %q, want %q", parentRef, wantParentRef)
	}
}
