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

package sql

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/sql/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/lifecyclehandler"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/k8s"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/label"
	"google.golang.org/api/option"
	api "google.golang.org/api/sqladmin/v1beta4"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/tools/record"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestSQLInstanceAdapter_Create_LabelPolicyFailClosed(t *testing.T) {
	tests := []struct {
		name            string
		isClone         bool
		pointInTime     string
		krmLabels       map[string]string
		annotations     map[string]string
		ctxPolicy       *label.Policy
		wantErrSub      string
		wantTotalCalls  int
		wantCloneCalls  int
		wantInsertCalls int
	}{
		{
			name:           "clone with owned-labels violation fails closed with 0 GCP calls",
			isClone:        true,
			krmLabels:      map[string]string{"unowned-key": "bad"},
			annotations:    map[string]string{k8s.OwnedLabelsAnnotation: "app-*"},
			wantErrSub:     `label "unowned-key" is not matched by`,
			wantTotalCalls: 0,
			wantCloneCalls: 0,
		},
		{
			name:           "PITR clone with ignored-labels violation fails closed with 0 GCP calls",
			isClone:        true,
			pointInTime:    "2026-01-01T00:00:00Z",
			krmLabels:      map[string]string{"finops-cost": "override"},
			annotations:    map[string]string{k8s.IgnoredLabelsAnnotation: "finops-*"},
			wantErrSub:     `label "finops-cost" conflicts with`,
			wantTotalCalls: 0,
			wantCloneCalls: 0,
		},
		{
			name:           "clone with context-propagated owned-labels policy violation fails closed with 0 GCP calls",
			isClone:        true,
			krmLabels:      map[string]string{"unowned-key": "bad"},
			ctxPolicy:      &label.Policy{OwnedLabels: []string{"app-*"}},
			wantErrSub:     `label "unowned-key" is not matched by`,
			wantTotalCalls: 0,
			wantCloneCalls: 0,
		},
		{
			name:           "clone with valid owned-labels calls GCP Clone API once (positive control)",
			isClone:        true,
			krmLabels:      map[string]string{"app-tier": "db"},
			annotations:    map[string]string{k8s.OwnedLabelsAnnotation: "app-*"},
			wantCloneCalls: 1,
		},
		{
			name:            "insert with owned-labels violation fails closed with 0 GCP calls",
			isClone:         false,
			krmLabels:       map[string]string{"unowned-key": "bad"},
			annotations:     map[string]string{k8s.OwnedLabelsAnnotation: "app-*"},
			wantErrSub:      `label "unowned-key" is not matched by`,
			wantTotalCalls:  0,
			wantInsertCalls: 0,
		},
		{
			name:            "insert with context-propagated ignored-labels policy violation fails closed with 0 GCP calls",
			isClone:         false,
			krmLabels:       map[string]string{"finops-cost": "override"},
			ctxPolicy:       &label.Policy{IgnoredLabels: []string{"finops-*"}},
			wantErrSub:      `label "finops-cost" conflicts with`,
			wantTotalCalls:  0,
			wantInsertCalls: 0,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			if tc.ctxPolicy != nil {
				ctx = label.WithPolicy(ctx, *tc.ctxPolicy)
			}

			var mu sync.Mutex
			totalCalls := 0
			cloneCalls := 0
			insertCalls := 0

			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				mu.Lock()
				totalCalls++
				switch {
				case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/clone"):
					cloneCalls++
					mu.Unlock()
					w.Header().Set("Content-Type", "application/json")
					_, _ = w.Write([]byte(`{"name":"op-clone","status":"DONE"}`))
					return
				case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/instances"):
					insertCalls++
					mu.Unlock()
					w.Header().Set("Content-Type", "application/json")
					_, _ = w.Write([]byte(`{"name":"op-insert","status":"DONE"}`))
					return
				case r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/instances/"):
					mu.Unlock()
					w.Header().Set("Content-Type", "application/json")
					_, _ = w.Write([]byte(`{"name":"test-clone","settings":{"tier":"db-f1-micro","backupConfiguration":{},"ipConfiguration":{},"userLabels":{"app-src":"keep","managed-by-cnrm":"true"}}}`))
					return
				default:
					mu.Unlock()
					http.Error(w, "unexpected request: "+r.Method+" "+r.URL.Path, http.StatusMethodNotAllowed)
					return
				}
			}))
			defer srv.Close()

			svc, err := api.NewService(ctx,
				option.WithEndpoint(srv.URL),
				option.WithoutAuthentication(),
				option.WithHTTPClient(srv.Client()),
			)
			if err != nil {
				t.Fatalf("sqladmin.NewService failed: %v", err)
			}

			spec := map[string]any{
				"settings": map[string]any{
					"tier": "db-f1-micro",
				},
			}
			if tc.isClone {
				cloneSource := map[string]any{
					"sqlInstanceRef": map[string]any{
						"external": "source-inst",
					},
				}
				if tc.pointInTime != "" {
					cloneSource["pointInTime"] = tc.pointInTime
				}
				spec["cloneSource"] = cloneSource
			}

			u := &unstructured.Unstructured{
				Object: map[string]any{
					"apiVersion": "sql.cnrm.cloud.google.com/v1beta1",
					"kind":       "SQLInstance",
					"spec":       spec,
				},
			}
			u.SetName("test-clone")
			u.SetNamespace("test-ns")
			u.SetLabels(tc.krmLabels)
			u.SetAnnotations(tc.annotations)

			desiredObj := &krm.SQLInstance{}
			if err := runtime.DefaultUnstructuredConverter.FromUnstructured(u.Object, desiredObj); err != nil {
				t.Fatalf("FromUnstructured failed: %v", err)
			}
			desiredObj.Spec.ResourceID = direct.PtrTo("test-clone")

			k8sClient := fake.NewClientBuilder().WithScheme(runtime.NewScheme()).WithObjects(u).WithStatusSubresource(u).Build()
			lh := lifecyclehandler.NewLifecycleHandler(k8sClient, record.NewFakeRecorder(10))
			createOp := directbase.NewCreateOperation(lh, k8sClient, u)

			adapter := &sqlInstanceAdapter{
				kube:                k8sClient,
				projectID:           "test-proj",
				resourceID:          "test-clone",
				desired:             desiredObj,
				sqlInstancesClient:  svc.Instances,
				sqlOperationsClient: svc.Operations,
				sqlUsersClient:      svc.Users,
				fieldMeta:           make(map[string]*FieldMetadata),
			}

			err = adapter.Create(ctx, createOp)
			mu.Lock()
			gotTotal := totalCalls
			gotClone := cloneCalls
			gotInsert := insertCalls
			mu.Unlock()

			if tc.wantErrSub != "" {
				if err == nil {
					t.Fatalf("Create() succeeded, want error containing %q", tc.wantErrSub)
				}
				if !strings.Contains(err.Error(), tc.wantErrSub) {
					t.Fatalf("Create() error = %q, want substring %q", err.Error(), tc.wantErrSub)
				}
				if gotTotal != tc.wantTotalCalls {
					t.Errorf("total GCP calls = %d, want %d", gotTotal, tc.wantTotalCalls)
				}
				if gotClone != tc.wantCloneCalls {
					t.Errorf("Clone calls = %d, want %d", gotClone, tc.wantCloneCalls)
				}
				if gotInsert != tc.wantInsertCalls {
					t.Errorf("Insert calls = %d, want %d", gotInsert, tc.wantInsertCalls)
				}
				return
			}
			if err != nil {
				t.Fatalf("Create() unexpected error: %v", err)
			}
			if gotClone != tc.wantCloneCalls {
				t.Errorf("Clone calls = %d, want %d", gotClone, tc.wantCloneCalls)
			}
		})
	}
}
