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

package compute

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"testing"

	gcp "cloud.google.com/go/compute/apiv1"
	computepb "cloud.google.com/go/compute/apiv1/computepb"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/compute/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/lifecyclehandler"
	"google.golang.org/api/option"
	"google.golang.org/protobuf/proto"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/tools/record"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestCompareFirewallPolicy(t *testing.T) {
	tests := []struct {
		name     string
		desired  *krm.ComputeFirewallPolicySpec
		actual   *computepb.FirewallPolicy
		wantDiff bool
	}{
		{
			name: "unset spec.description produces no diff against existing description",
			desired: &krm.ComputeFirewallPolicySpec{
				ShortName: "my-policy",
				// Description is unset (nil)
			},
			actual: &computepb.FirewallPolicy{
				ShortName:   proto.String("my-policy"),
				Description: proto.String("existing description"),
			},
			wantDiff: false,
		},
		{
			name: "matching spec.description produces no diff",
			desired: &krm.ComputeFirewallPolicySpec{
				ShortName:   "my-policy",
				Description: direct.PtrTo("existing description"),
			},
			actual: &computepb.FirewallPolicy{
				ShortName:   proto.String("my-policy"),
				Description: proto.String("existing description"),
			},
			wantDiff: false,
		},
		{
			name: "changed spec.description produces a diff",
			desired: &krm.ComputeFirewallPolicySpec{
				ShortName:   "my-policy",
				Description: direct.PtrTo("new description"),
			},
			actual: &computepb.FirewallPolicy{
				ShortName:   proto.String("my-policy"),
				Description: proto.String("existing description"),
			},
			wantDiff: true,
		},
		{
			name: "explicit empty string spec.description produces a diff",
			desired: &krm.ComputeFirewallPolicySpec{
				ShortName:   "my-policy",
				Description: direct.PtrTo(""),
			},
			actual: &computepb.FirewallPolicy{
				ShortName:   proto.String("my-policy"),
				Description: proto.String("existing description"),
			},
			wantDiff: true,
		},
		{
			name: "unset spec.description when actual has no description produces no diff",
			desired: &krm.ComputeFirewallPolicySpec{
				ShortName: "my-policy",
			},
			actual: &computepb.FirewallPolicy{
				ShortName: proto.String("my-policy"),
			},
			wantDiff: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			diff, err := compareFirewallPolicy(ctx, tc.desired, tc.actual)
			if err != nil {
				t.Fatalf("unexpected error comparing: %v", err)
			}
			if diff.HasDiff() != tc.wantDiff {
				t.Errorf("expected HasDiff() = %v, got %v", tc.wantDiff, diff.HasDiff())
			}
		})
	}
}

type roundTripFunc func(req *http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestComputeFirewallPolicy_Update_AttachesFingerprintAndOmitsShortName(t *testing.T) {
	ctx := context.Background()

	var patchBody map[string]any
	var patchCalled bool

	transport := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if req.Method == http.MethodPatch {
			patchCalled = true
			bodyBytes, err := io.ReadAll(req.Body)
			if err != nil {
				t.Fatalf("failed to read patch body: %v", err)
			}
			if err := json.Unmarshal(bodyBytes, &patchBody); err != nil {
				t.Fatalf("failed to unmarshal patch body: %v", err)
			}

			respJSON := `{"kind":"compute#operation","status":"DONE","name":"operation-1"}`
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"application/json"}},
				Body:       io.NopCloser(bytes.NewBufferString(respJSON)),
			}, nil
		}

		if req.Method == http.MethodGet {
			respJSON := `{"kind":"compute#firewallPolicy","id":"123456789","shortName":"test-policy","description":"new description","fingerprint":"new-fp-456"}`
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"application/json"}},
				Body:       io.NopCloser(bytes.NewBufferString(respJSON)),
			}, nil
		}

		t.Fatalf("unexpected HTTP method: %s", req.Method)
		return nil, nil
	})

	httpClient := &http.Client{Transport: transport}
	gcpClient, err := gcp.NewFirewallPoliciesRESTClient(ctx, option.WithHTTPClient(httpClient), option.WithoutAuthentication())
	if err != nil {
		t.Fatalf("failed to create gcp client: %v", err)
	}

	desiredKRM := &krm.ComputeFirewallPolicySpec{
		ShortName:   "test-policy",
		Description: direct.LazyPtr("new description"),
	}

	mapCtx := &direct.MapContext{}
	desiredProto := ComputeFirewallPolicySpec_v1beta1_ToProto(mapCtx, desiredKRM)
	if mapCtx.Err() != nil {
		t.Fatalf("ToProto error: %v", mapCtx.Err())
	}

	actualProto := &computepb.FirewallPolicy{
		Id:          proto.Uint64(123456789),
		ShortName:   proto.String("test-policy"),
		Description: proto.String("old description"),
		Fingerprint: proto.String("actual-fingerprint-123"),
	}

	adapter := &computeFirewallPolicyAdapter{
		id: &krm.ComputeFirewallPolicyIdentity{
			FirewallPolicy: "123456789",
		},
		firewallPoliciesClient: gcpClient,
		desiredKRM:             desiredKRM,
		desired:                desiredProto,
		actual:                 actualProto,
	}

	scheme := runtime.NewScheme()
	_ = krm.AddToScheme(scheme)

	u := &unstructured.Unstructured{}
	u.SetGroupVersionKind(krm.ComputeFirewallPolicyGVK)
	u.SetName("test-policy")
	u.SetNamespace("default")

	k8sClient := fake.NewClientBuilder().WithScheme(scheme).WithRuntimeObjects(u).WithStatusSubresource(u).Build()
	lh := lifecyclehandler.LifecycleHandler{Recorder: record.NewFakeRecorder(100)}
	updateOp := directbase.NewUpdateOperation(lh, k8sClient, u)

	if err := adapter.Update(ctx, updateOp); err != nil {
		t.Fatalf("Update() failed: %v", err)
	}

	if !patchCalled {
		t.Fatalf("expected PATCH request to be sent, but it was not")
	}

	if gotFp, ok := patchBody["fingerprint"]; !ok || gotFp != "actual-fingerprint-123" {
		t.Errorf("expected PATCH body to include fingerprint 'actual-fingerprint-123', got %v", gotFp)
	}

	if val, ok := patchBody["shortName"]; ok && val != nil {
		t.Errorf("expected PATCH body to omit shortName, got %v", val)
	}

	if gotDesc, ok := patchBody["description"]; !ok || gotDesc != "new description" {
		t.Errorf("expected PATCH body to include description 'new description', got %v", gotDesc)
	}
}
