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
	"slices"
	"testing"
	"time"

	krmv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/orgpolicy/v1beta1"
	refs "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/lifecyclehandler"

	gcp "cloud.google.com/go/orgpolicy/apiv2"
	orgpolicypb "cloud.google.com/go/orgpolicy/apiv2/orgpolicypb"
	"google.golang.org/api/option"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestCompareCustomConstraint(t *testing.T) {
	const name = "organizations/123/customConstraints/custom.test"
	now := timestamppb.New(time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC))

	base := func() *orgpolicypb.CustomConstraint {
		return &orgpolicypb.CustomConstraint{
			Name:          name,
			ResourceTypes: []string{"container.googleapis.com/NodePool"},
			MethodTypes: []orgpolicypb.CustomConstraint_MethodType{
				orgpolicypb.CustomConstraint_CREATE,
				orgpolicypb.CustomConstraint_UPDATE,
			},
			Condition:   "resource.management.autoUpgrade == true",
			ActionType:  orgpolicypb.CustomConstraint_DENY,
			DisplayName: "Require auto-upgrade",
			Description: "Denies node pools without auto-upgrade enabled.",
		}
	}

	withActual := func(fn func(*orgpolicypb.CustomConstraint)) *orgpolicypb.CustomConstraint {
		p := base()
		p.UpdateTime = now
		if fn != nil {
			fn(p)
		}
		return p
	}

	withDesired := func(fn func(*orgpolicypb.CustomConstraint)) *orgpolicypb.CustomConstraint {
		p := base()
		if fn != nil {
			fn(p)
		}
		return p
	}

	tests := []struct {
		name       string
		actual     *orgpolicypb.CustomConstraint
		desired    *orgpolicypb.CustomConstraint
		wantFields []string
	}{
		{
			name:    "both nil",
			actual:  nil,
			desired: nil,
		},
		{
			name:       "actual nil desired populated",
			actual:     nil,
			desired:    withDesired(nil),
			wantFields: []string{"action_type", "condition", "description", "display_name", "method_types", "resource_types"},
		},
		{
			name:    "equal when actual has output-only update_time",
			actual:  withActual(nil),
			desired: withDesired(nil),
		},
		{
			name: "equal when method_types and resource_types order differs",
			actual: withActual(func(p *orgpolicypb.CustomConstraint) {
				p.ResourceTypes = []string{
					"container.googleapis.com/NodePool",
					"container.googleapis.com/Cluster",
					"compute.googleapis.com/Instance",
				}
				p.MethodTypes = []orgpolicypb.CustomConstraint_MethodType{
					orgpolicypb.CustomConstraint_UPDATE,
					orgpolicypb.CustomConstraint_CREATE,
					orgpolicypb.CustomConstraint_REMOVE_GRANT,
				}
			}),
			desired: withDesired(func(p *orgpolicypb.CustomConstraint) {
				p.ResourceTypes = []string{
					"container.googleapis.com/Cluster",
					"compute.googleapis.com/Instance",
					"container.googleapis.com/NodePool",
				}
				p.MethodTypes = []orgpolicypb.CustomConstraint_MethodType{
					orgpolicypb.CustomConstraint_REMOVE_GRANT,
					orgpolicypb.CustomConstraint_UPDATE,
					orgpolicypb.CustomConstraint_CREATE,
				}
			}),
		},
		{
			name: "equal when repeated fields are nil vs empty",
			actual: &orgpolicypb.CustomConstraint{
				Name:       name,
				UpdateTime: now,
			},
			desired: &orgpolicypb.CustomConstraint{
				Name:          name,
				ResourceTypes: []string{},
				MethodTypes:   []orgpolicypb.CustomConstraint_MethodType{},
			},
		},
		{
			name:   "diff on description change",
			actual: withActual(nil),
			desired: withDesired(func(p *orgpolicypb.CustomConstraint) {
				p.Description = "updated description"
			}),
			wantFields: []string{"description"},
		},
		{
			name:   "diff when optional description is cleared",
			actual: withActual(nil),
			desired: withDesired(func(p *orgpolicypb.CustomConstraint) {
				p.Description = ""
			}),
			wantFields: []string{"description"},
		},
		{
			name:   "diff on display_name change",
			actual: withActual(nil),
			desired: withDesired(func(p *orgpolicypb.CustomConstraint) {
				p.DisplayName = "new display name"
			}),
			wantFields: []string{"display_name"},
		},
		{
			name:   "diff on condition change",
			actual: withActual(nil),
			desired: withDesired(func(p *orgpolicypb.CustomConstraint) {
				p.Condition = "resource.management.autoUpgrade == false"
			}),
			wantFields: []string{"condition"},
		},
		{
			name:   "diff on action_type change",
			actual: withActual(nil),
			desired: withDesired(func(p *orgpolicypb.CustomConstraint) {
				p.ActionType = orgpolicypb.CustomConstraint_ALLOW
			}),
			wantFields: []string{"action_type"},
		},
		{
			name:   "diff on method_types change",
			actual: withActual(nil),
			desired: withDesired(func(p *orgpolicypb.CustomConstraint) {
				p.MethodTypes = []orgpolicypb.CustomConstraint_MethodType{orgpolicypb.CustomConstraint_CREATE}
			}),
			wantFields: []string{"method_types"},
		},
		{
			name:   "diff on resource_types change",
			actual: withActual(nil),
			desired: withDesired(func(p *orgpolicypb.CustomConstraint) {
				p.ResourceTypes = []string{"container.googleapis.com/Cluster"}
			}),
			wantFields: []string{"resource_types"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var origActualMethods, origDesiredMethods []orgpolicypb.CustomConstraint_MethodType
			var origActualResources, origDesiredResources []string
			if tc.actual != nil {
				origActualMethods = slices.Clone(tc.actual.MethodTypes)
				origActualResources = slices.Clone(tc.actual.ResourceTypes)
			}
			if tc.desired != nil {
				origDesiredMethods = slices.Clone(tc.desired.MethodTypes)
				origDesiredResources = slices.Clone(tc.desired.ResourceTypes)
			}

			diffs, err := compareCustomConstraint(context.Background(), tc.actual, tc.desired)
			if err != nil {
				t.Fatalf("compareCustomConstraint() unexpected error: %v", err)
			}

			var gotFields []string
			for _, f := range diffs.Fields {
				gotFields = append(gotFields, f.ID)
			}
			if !slices.Equal(gotFields, tc.wantFields) {
				t.Errorf("compareCustomConstraint() diff fields = %v, want %v", gotFields, tc.wantFields)
			}
			if diffs.HasDiff() != (len(tc.wantFields) > 0) {
				t.Errorf("diffs.HasDiff() = %v, want %v", diffs.HasDiff(), len(tc.wantFields) > 0)
			}

			if tc.actual != nil && !slices.Equal(tc.actual.MethodTypes, origActualMethods) {
				t.Errorf("actual.MethodTypes was mutated: got %v, want %v", tc.actual.MethodTypes, origActualMethods)
			}
			if tc.desired != nil && !slices.Equal(tc.desired.MethodTypes, origDesiredMethods) {
				t.Errorf("desired.MethodTypes was mutated: got %v, want %v", tc.desired.MethodTypes, origDesiredMethods)
			}
			if tc.actual != nil && !slices.Equal(tc.actual.ResourceTypes, origActualResources) {
				t.Errorf("actual.ResourceTypes was mutated: got %v, want %v", tc.actual.ResourceTypes, origActualResources)
			}
			if tc.desired != nil && !slices.Equal(tc.desired.ResourceTypes, origDesiredResources) {
				t.Errorf("desired.ResourceTypes was mutated: got %v, want %v", tc.desired.ResourceTypes, origDesiredResources)
			}
		})
	}
}

func TestCustomConstraintAdapterUpdate(t *testing.T) {
	const (
		orgID      = "123456789012"
		resourceID = "custom.requireAutoUpgrade"
		fullName   = "organizations/" + orgID + "/customConstraints/" + resourceID
	)
	initialTime := time.Date(2026, 12, 15, 1, 0, 0, 0, time.UTC)
	updatedTime := time.Date(2026, 12, 15, 2, 0, 0, 0, time.UTC)

	tests := []struct {
		name            string
		desiredSpec     krmv1beta1.OrgPolicyCustomConstraintSpec
		wantPatchCalls  int
		wantDescription string
		wantUpdateTime  string
	}{
		{
			name: "no-op when spec matches actual with update_time populated",
			desiredSpec: krmv1beta1.OrgPolicyCustomConstraintSpec{
				OrganizationRef: &refs.OrganizationRef{External: "organizations/" + orgID},
				ResourceID:      direct.LazyPtr(resourceID),
				ResourceTypes:   []string{"container.googleapis.com/NodePool"},
				MethodTypes:     []string{"CREATE", "UPDATE"},
				Condition:       direct.LazyPtr("resource.management.autoUpgrade == true"),
				ActionType:      direct.LazyPtr("ALLOW"),
				DisplayName:     direct.LazyPtr("Require auto-upgrade"),
				Description:     direct.LazyPtr("initial description"),
			},
			wantPatchCalls: 0,
			wantUpdateTime: initialTime.Format(time.RFC3339),
		},
		{
			name: "no-op when methodTypes order differs",
			desiredSpec: krmv1beta1.OrgPolicyCustomConstraintSpec{
				OrganizationRef: &refs.OrganizationRef{External: "organizations/" + orgID},
				ResourceID:      direct.LazyPtr(resourceID),
				ResourceTypes:   []string{"container.googleapis.com/NodePool"},
				MethodTypes:     []string{"UPDATE", "CREATE"},
				Condition:       direct.LazyPtr("resource.management.autoUpgrade == true"),
				ActionType:      direct.LazyPtr("ALLOW"),
				DisplayName:     direct.LazyPtr("Require auto-upgrade"),
				Description:     direct.LazyPtr("initial description"),
			},
			wantPatchCalls: 0,
			wantUpdateTime: initialTime.Format(time.RFC3339),
		},
		{
			name: "updates when description changes",
			desiredSpec: krmv1beta1.OrgPolicyCustomConstraintSpec{
				OrganizationRef: &refs.OrganizationRef{External: "organizations/" + orgID},
				ResourceID:      direct.LazyPtr(resourceID),
				ResourceTypes:   []string{"container.googleapis.com/NodePool"},
				MethodTypes:     []string{"CREATE", "UPDATE"},
				Condition:       direct.LazyPtr("resource.management.autoUpgrade == true"),
				ActionType:      direct.LazyPtr("ALLOW"),
				DisplayName:     direct.LazyPtr("Require auto-upgrade"),
				Description:     direct.LazyPtr("updated description"),
			},
			wantPatchCalls:  1,
			wantDescription: "updated description",
			wantUpdateTime:  updatedTime.Format(time.RFC3339),
		},
		{
			name: "updates when optional description is cleared",
			desiredSpec: krmv1beta1.OrgPolicyCustomConstraintSpec{
				OrganizationRef: &refs.OrganizationRef{External: "organizations/" + orgID},
				ResourceID:      direct.LazyPtr(resourceID),
				ResourceTypes:   []string{"container.googleapis.com/NodePool"},
				MethodTypes:     []string{"CREATE", "UPDATE"},
				Condition:       direct.LazyPtr("resource.management.autoUpgrade == true"),
				ActionType:      direct.LazyPtr("ALLOW"),
				DisplayName:     direct.LazyPtr("Require auto-upgrade"),
			},
			wantPatchCalls:  1,
			wantDescription: "",
			wantUpdateTime:  updatedTime.Format(time.RFC3339),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			live := &orgpolicypb.CustomConstraint{
				Name:          fullName,
				ResourceTypes: []string{"container.googleapis.com/NodePool"},
				MethodTypes: []orgpolicypb.CustomConstraint_MethodType{
					orgpolicypb.CustomConstraint_CREATE,
					orgpolicypb.CustomConstraint_UPDATE,
				},
				Condition:   "resource.management.autoUpgrade == true",
				ActionType:  orgpolicypb.CustomConstraint_ALLOW,
				DisplayName: "Require auto-upgrade",
				Description: "initial description",
				UpdateTime:  timestamppb.New(initialTime),
			}

			patchCalls := 0
			var lastPatch *orgpolicypb.CustomConstraint
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				resp := proto.CloneOf(live)
				if r.Method == http.MethodPatch {
					patchCalls++
					body, err := io.ReadAll(r.Body)
					if err != nil {
						t.Errorf("reading PATCH body: %v", err)
						http.Error(w, err.Error(), http.StatusInternalServerError)
						return
					}
					patched := &orgpolicypb.CustomConstraint{}
					if err := protojson.Unmarshal(body, patched); err != nil {
						t.Errorf("unmarshaling PATCH body: %v", err)
						http.Error(w, err.Error(), http.StatusBadRequest)
						return
					}
					lastPatch = proto.CloneOf(patched)
					resp = patched
					resp.UpdateTime = timestamppb.New(updatedTime)
				}
				b, err := protojson.Marshal(resp)
				if err != nil {
					t.Errorf("marshaling response: %v", err)
					http.Error(w, err.Error(), http.StatusInternalServerError)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write(b)
			}))
			defer server.Close()

			gcpClient, err := gcp.NewRESTClient(ctx, option.WithEndpoint(server.URL), option.WithoutAuthentication())
			if err != nil {
				t.Fatalf("building REST client: %v", err)
			}
			defer gcpClient.Close()

			desired := &krmv1beta1.OrgPolicyCustomConstraint{Spec: tc.desiredSpec}
			desired.SetGroupVersionKind(krmv1beta1.OrgPolicyCustomConstraintGVK)
			desired.SetName("require-auto-upgrade")
			desired.SetNamespace("default")

			rawObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(desired)
			if err != nil {
				t.Fatalf("converting to unstructured: %v", err)
			}
			u := &unstructured.Unstructured{Object: rawObj}

			kube := fake.NewClientBuilder().
				WithScheme(runtime.NewScheme()).
				WithObjects(u.DeepCopy()).
				WithStatusSubresource(u.DeepCopy()).
				Build()
			if err := kube.Get(ctx, client.ObjectKeyFromObject(u), u); err != nil {
				t.Fatalf("getting object: %v", err)
			}

			id, err := krmv1beta1.NewCustomConstraintIdentity(ctx, kube, desired)
			if err != nil {
				t.Fatalf("building identity: %v", err)
			}
			adapter := &CustomConstraintAdapter{
				id:        id,
				gcpClient: gcpClient,
				desired:   desired,
			}
			found, err := adapter.Find(ctx)
			if err != nil || !found {
				t.Fatalf("Find() = (%v, %v), want (true, nil)", found, err)
			}

			updateOp := directbase.NewUpdateOperation(lifecyclehandler.LifecycleHandler{}, kube, u)
			if err := adapter.Update(ctx, updateOp); err != nil {
				t.Fatalf("Update() unexpected error: %v", err)
			}

			if patchCalls != tc.wantPatchCalls {
				t.Errorf("PATCH calls = %d, want %d", patchCalls, tc.wantPatchCalls)
			}
			if tc.wantPatchCalls > 0 && lastPatch != nil && lastPatch.GetDescription() != tc.wantDescription {
				t.Errorf("PATCH body description = %q, want %q", lastPatch.GetDescription(), tc.wantDescription)
			}

			// Verify status is populated on both no-op and update paths (including adoption where externalRef starts empty).
			gotObj := &unstructured.Unstructured{}
			gotObj.SetGroupVersionKind(krmv1beta1.OrgPolicyCustomConstraintGVK)
			if err := kube.Get(ctx, client.ObjectKeyFromObject(u), gotObj); err != nil {
				t.Fatalf("re-reading object: %v", err)
			}
			gotExternalRef, _, err := unstructured.NestedString(gotObj.Object, "status", "externalRef")
			if err != nil {
				t.Fatalf("reading status.externalRef: %v", err)
			}
			if gotExternalRef != fullName {
				t.Errorf("status.externalRef = %q, want %q", gotExternalRef, fullName)
			}
			gotUpdateTime, _, err := unstructured.NestedString(gotObj.Object, "status", "observedState", "updateTime")
			if err != nil {
				t.Fatalf("reading status.observedState.updateTime: %v", err)
			}
			if gotUpdateTime != tc.wantUpdateTime {
				t.Errorf("status.observedState.updateTime = %q, want %q", gotUpdateTime, tc.wantUpdateTime)
			}
		})
	}
}
