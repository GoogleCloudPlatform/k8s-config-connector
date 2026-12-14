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

package lustre

import (
	"context"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"cloud.google.com/go/longrunning/autogen/longrunningpb"
	gcp "cloud.google.com/go/lustre/apiv1"
	lustrepb "cloud.google.com/go/lustre/apiv1/lustrepb"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/lustre/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/lifecyclehandler"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/k8s"
	"google.golang.org/api/option"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/types/known/anypb"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/tools/record"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestInstanceAdapter_Create_LabelPolicyFailClosed(t *testing.T) {
	tests := []struct {
		name          string
		krmLabels     map[string]string
		annotations   map[string]string
		wantPostCalls int
		wantLabels    map[string]string
		wantErrSub    string
	}{
		{
			name:          "owned-labels conflict fails closed with 0 HTTP calls",
			krmLabels:     map[string]string{"unowned-label": "should-fail-closed"},
			annotations:   map[string]string{k8s.OwnedLabelsAnnotation: "app-*"},
			wantPostCalls: 0,
			wantErrSub:    `label "unowned-label" is not matched by cnrm.cloud.google.com/owned-labels`,
		},
		{
			name:          "ignored-labels conflict fails closed with 0 HTTP calls",
			krmLabels:     map[string]string{"finops-cost": "forbidden"},
			annotations:   map[string]string{k8s.IgnoredLabelsAnnotation: "finops-*"},
			wantPostCalls: 0,
			wantErrSub:    `label "finops-cost" conflicts with cnrm.cloud.google.com/ignored-labels`,
		},
		{
			name: "valid create sends reconciled labels",
			krmLabels: map[string]string{
				"app-tier":                  "storage",
				"app.kubernetes.io/part-of": "hpc",
			},
			annotations:   map[string]string{k8s.OwnedLabelsAnnotation: "app-*"},
			wantPostCalls: 1,
			wantLabels: map[string]string{
				"app-tier":        "storage",
				"managed-by-cnrm": "true",
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()

			var mu sync.Mutex
			postCalls := 0
			var sentLabels map[string]string

			id := &krm.LustreInstanceIdentity{
				Project:  "test-proj",
				Location: "us-central1-a",
				Instance: "test-inst",
			}

			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost {
					http.Error(w, "unexpected method: "+r.Method, http.StatusMethodNotAllowed)
					return
				}
				raw, err := io.ReadAll(r.Body)
				if err != nil {
					http.Error(w, err.Error(), http.StatusBadRequest)
					return
				}
				inst := &lustrepb.Instance{}
				if err := protojson.Unmarshal(raw, inst); err != nil {
					http.Error(w, err.Error(), http.StatusBadRequest)
					return
				}
				mu.Lock()
				postCalls++
				sentLabels = maps.Clone(inst.GetLabels())
				mu.Unlock()

				inst.Name = id.String()
				respAny, err := anypb.New(inst)
				if err != nil {
					http.Error(w, err.Error(), http.StatusInternalServerError)
					return
				}
				op := &longrunningpb.Operation{
					Name:   "projects/test-proj/locations/us-central1-a/operations/op-1",
					Done:   true,
					Result: &longrunningpb.Operation_Response{Response: respAny},
				}
				respBytes, err := protojson.Marshal(op)
				if err != nil {
					http.Error(w, err.Error(), http.StatusInternalServerError)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write(respBytes)
			}))
			defer srv.Close()

			gcpClient, err := gcp.NewRESTClient(ctx,
				option.WithEndpoint(srv.URL),
				option.WithoutAuthentication(),
				option.WithHTTPClient(srv.Client()),
			)
			if err != nil {
				t.Fatalf("NewRESTClient failed: %v", err)
			}
			defer gcpClient.Close()

			u := &unstructured.Unstructured{
				Object: map[string]any{
					"apiVersion": "lustre.cnrm.cloud.google.com/v1alpha1",
					"kind":       "LustreInstance",
					"spec": map[string]any{
						"filesystem": "lustrefs",
					},
				},
			}
			u.SetName("test-inst")
			u.SetNamespace("test-ns")
			u.SetLabels(tc.krmLabels)
			u.SetAnnotations(tc.annotations)

			desiredObj := &krm.LustreInstance{}
			if err := runtime.DefaultUnstructuredConverter.FromUnstructured(u.Object, desiredObj); err != nil {
				t.Fatalf("FromUnstructured failed: %v", err)
			}

			k8sClient := fake.NewClientBuilder().WithScheme(runtime.NewScheme()).WithObjects(u).WithStatusSubresource(u).Build()
			lh := lifecyclehandler.NewLifecycleHandler(k8sClient, record.NewFakeRecorder(10))
			createOp := directbase.NewCreateOperation(lh, k8sClient, u)

			adapter := &InstanceAdapter{
				id:        id,
				gcpClient: gcpClient,
				desired:   desiredObj,
			}

			err = adapter.Create(ctx, createOp)
			mu.Lock()
			gotCalls := postCalls
			gotLabels := maps.Clone(sentLabels)
			mu.Unlock()

			if tc.wantErrSub != "" {
				if err == nil {
					t.Fatalf("Create() succeeded, want error containing %q", tc.wantErrSub)
				}
				if !strings.Contains(err.Error(), tc.wantErrSub) {
					t.Fatalf("Create() error = %q, want substring %q", err.Error(), tc.wantErrSub)
				}
				if gotCalls != 0 {
					t.Errorf("expected 0 POST calls on error, got %d", gotCalls)
				}
				return
			}
			if err != nil {
				t.Fatalf("Create() unexpected error: %v", err)
			}
			if gotCalls != tc.wantPostCalls {
				t.Fatalf("POST calls = %d, want %d", gotCalls, tc.wantPostCalls)
			}
			if !maps.Equal(gotLabels, tc.wantLabels) {
				t.Errorf("POST labels = %v, want %v", gotLabels, tc.wantLabels)
			}
		})
	}
}
