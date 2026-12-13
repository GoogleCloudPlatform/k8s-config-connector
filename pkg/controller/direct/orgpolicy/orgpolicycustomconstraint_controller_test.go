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

package orgpolicy

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	krmv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/orgpolicy/v1beta1"
	refs "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/lifecyclehandler"

	gcp "cloud.google.com/go/orgpolicy/apiv2"
	orgpolicypb "cloud.google.com/go/orgpolicy/apiv2/orgpolicypb"
	"google.golang.org/api/option"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/types/known/timestamppb"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestCustomConstraintUpdateOnlyOnDiff(t *testing.T) {
	const name = "organizations/123/customConstraints/custom.test"

	tests := []struct {
		name        string
		description string
		wantUpdates int
	}{
		{name: "up to date", description: "same", wantUpdates: 0},
		{name: "description changed", description: "changed", wantUpdates: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			actual := &orgpolicypb.CustomConstraint{
				Name:          name,
				ResourceTypes: []string{"container.googleapis.com/Cluster"},
				MethodTypes:   []orgpolicypb.CustomConstraint_MethodType{orgpolicypb.CustomConstraint_CREATE},
				Condition:     "resource.management.autoUpgrade == true",
				ActionType:    orgpolicypb.CustomConstraint_ALLOW,
				Description:   "same",
				UpdateTime:    timestamppb.New(time.Now()),
			}

			updates := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodPatch {
					updates++
				}
				b, err := protojson.Marshal(actual)
				if err != nil {
					t.Errorf("marshaling response: %v", err)
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, string(b))
			}))
			defer server.Close()

			gcpClient, err := gcp.NewRESTClient(ctx, option.WithEndpoint(server.URL), option.WithoutAuthentication())
			if err != nil {
				t.Fatalf("building client: %v", err)
			}

			condition, actionType, description := actual.Condition, "ALLOW", tt.description
			desired := &krmv1beta1.OrgPolicyCustomConstraint{
				Spec: krmv1beta1.OrgPolicyCustomConstraintSpec{
					OrganizationRef: &refs.OrganizationRef{External: "organizations/123"},
					ResourceTypes:   actual.ResourceTypes,
					MethodTypes:     []string{"CREATE"},
					Condition:       &condition,
					ActionType:      &actionType,
					Description:     &description,
				},
			}
			desired.SetGroupVersionKind(krmv1beta1.OrgPolicyCustomConstraintGVK)
			desired.SetName("custom.test")
			desired.SetNamespace("default")
			obj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(desired)
			if err != nil {
				t.Fatalf("converting object: %v", err)
			}
			u := &unstructured.Unstructured{Object: obj}

			scheme := runtime.NewScheme()
			kube := fake.NewClientBuilder().WithScheme(scheme).WithObjects(u.DeepCopy()).WithStatusSubresource(u.DeepCopy()).Build()
			if err := kube.Get(ctx, client.ObjectKeyFromObject(u), u); err != nil {
				t.Fatalf("getting object: %v", err)
			}

			id, err := krmv1beta1.NewCustomConstraintIdentity(ctx, kube, desired)
			if err != nil {
				t.Fatalf("building identity: %v", err)
			}
			adapter := &CustomConstraintAdapter{id: id, gcpClient: gcpClient, desired: desired}
			if found, err := adapter.Find(ctx); err != nil || !found {
				t.Fatalf("Find() = %v, %v", found, err)
			}
			op := directbase.NewUpdateOperation(lifecyclehandler.LifecycleHandler{}, kube, u)
			if err := adapter.Update(ctx, op); err != nil {
				t.Fatalf("Update(): %v", err)
			}
			if updates != tt.wantUpdates {
				t.Errorf("UpdateCustomConstraint calls = %d, want %d", updates, tt.wantUpdates)
			}
		})
	}
}
