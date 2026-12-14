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

package spanner

import (
	"context"
	"maps"
	"net"
	"slices"
	"strings"
	"sync"
	"testing"

	"cloud.google.com/go/longrunning/autogen/longrunningpb"
	gcp "cloud.google.com/go/spanner/admin/instance/apiv1"
	spannerpb "cloud.google.com/go/spanner/admin/instance/apiv1/instancepb"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/spanner/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/lifecyclehandler"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/k8s"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/label"
	"google.golang.org/api/option"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/protobuf/types/known/anypb"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/tools/record"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

type fakeSpannerInstanceAdminServer struct {
	spannerpb.UnimplementedInstanceAdminServer
	mu             sync.Mutex
	updateCalls    int
	lastUpdateMask []string
	lastLabels     map[string]string
}

func (s *fakeSpannerInstanceAdminServer) UpdateInstance(_ context.Context, req *spannerpb.UpdateInstanceRequest) (*longrunningpb.Operation, error) {
	s.mu.Lock()
	s.updateCalls++
	s.lastUpdateMask = slices.Clone(req.GetFieldMask().GetPaths())
	s.lastLabels = maps.Clone(req.GetInstance().GetLabels())
	s.mu.Unlock()

	respAny, err := anypb.New(req.GetInstance())
	if err != nil {
		return nil, err
	}
	return &longrunningpb.Operation{
		Name:   "projects/test-proj/instances/test-inst/operations/op-1",
		Done:   true,
		Result: &longrunningpb.Operation_Response{Response: respAny},
	}, nil
}

func TestSpannerInstanceAdapter_LabelPreservation(t *testing.T) {
	tests := []struct {
		name            string
		krmLabels       map[string]string
		specLabels      map[string]string
		annotations     map[string]string
		desiredDisplay  string
		actualDisplay   string
		actualLabels    map[string]string
		wantUpdateCalls int
		wantMaskPaths   []string
		wantLabels      map[string]string
		wantErrSub      string
	}{
		{
			name:            "merge mode with external label only is zero-diff no-op",
			krmLabels:       map[string]string{"app": "db"},
			annotations:     map[string]string{k8s.LabelModeAnnotation: k8s.LabelModeMerge},
			desiredDisplay:  "My Instance",
			actualDisplay:   "My Instance",
			actualLabels:    map[string]string{"app": "db", "finops": "team-a", "managed-by-cnrm": "true"},
			wantUpdateCalls: 0,
		},
		{
			name:            "merge mode spec-only update omits labels from updateMask while keeping external label on payload",
			krmLabels:       map[string]string{"app": "db"},
			annotations:     map[string]string{k8s.LabelModeAnnotation: k8s.LabelModeMerge},
			desiredDisplay:  "My Instance v2",
			actualDisplay:   "My Instance",
			actualLabels:    map[string]string{"app": "db", "finops": "team-a", "managed-by-cnrm": "true"},
			wantUpdateCalls: 1,
			wantMaskPaths:   []string{"display_name"},
			wantLabels:      map[string]string{"app": "db", "finops": "team-a", "managed-by-cnrm": "true"},
		},
		{
			name:            "owned-labels deletes removed owned key while preserving non-owned external key",
			krmLabels:       map[string]string{"app-tier": "primary"},
			annotations:     map[string]string{k8s.OwnedLabelsAnnotation: "app-*"},
			desiredDisplay:  "My Instance",
			actualDisplay:   "My Instance",
			actualLabels:    map[string]string{"app-tier": "primary", "app-old": "stale", "finops": "team-a", "managed-by-cnrm": "true"},
			wantUpdateCalls: 1,
			wantMaskPaths:   []string{"labels"},
			wantLabels:      map[string]string{"app-tier": "primary", "finops": "team-a", "managed-by-cnrm": "true"},
		},
		{
			name:            "ignored-labels keeps ignored external key and deletes removed non-ignored key",
			krmLabels:       map[string]string{"app": "db"},
			annotations:     map[string]string{k8s.IgnoredLabelsAnnotation: "finops-*"},
			desiredDisplay:  "My Instance",
			actualDisplay:   "My Instance",
			actualLabels:    map[string]string{"app": "db", "stale": "old", "finops-cost": "eng", "managed-by-cnrm": "true"},
			wantUpdateCalls: 1,
			wantMaskPaths:   []string{"labels"},
			wantLabels:      map[string]string{"app": "db", "finops-cost": "eng", "managed-by-cnrm": "true"},
		},
		{
			name:            "owned-labels rejects unowned label without calling GCP",
			krmLabels:       map[string]string{"other": "bad"},
			annotations:     map[string]string{k8s.OwnedLabelsAnnotation: "app-*"},
			desiredDisplay:  "My Instance",
			actualDisplay:   "My Instance",
			actualLabels:    map[string]string{"finops": "team-a", "managed-by-cnrm": "true"},
			wantUpdateCalls: 0,
			wantErrSub:      `label "other" is not matched by`,
		},
		{
			name:            "spec.labels takes precedence over metadata.labels under owned-labels",
			krmLabels:       map[string]string{"unowned-meta": "ignored"},
			specLabels:      map[string]string{"app-tier": "primary"},
			annotations:     map[string]string{k8s.OwnedLabelsAnnotation: "app-*"},
			desiredDisplay:  "My Instance",
			actualDisplay:   "My Instance",
			actualLabels:    map[string]string{"app-tier": "primary", "app-old": "stale", "finops": "team-a", "managed-by-cnrm": "true"},
			wantUpdateCalls: 1,
			wantMaskPaths:   []string{"labels"},
			wantLabels:      map[string]string{"app-tier": "primary", "finops": "team-a", "managed-by-cnrm": "true"},
		},
		{
			name:            "spec.labels conflicting with ignored-labels fails closed even when metadata.labels is clean",
			krmLabels:       map[string]string{"app": "ok"},
			specLabels:      map[string]string{"finops-cost": "forbidden"},
			annotations:     map[string]string{k8s.IgnoredLabelsAnnotation: "finops-*"},
			desiredDisplay:  "My Instance",
			actualDisplay:   "My Instance",
			actualLabels:    map[string]string{"finops-cost": "eng", "managed-by-cnrm": "true"},
			wantUpdateCalls: 0,
			wantErrSub:      `label "finops-cost" conflicts with`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			lis, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatalf("net.Listen failed: %v", err)
			}
			srv := grpc.NewServer()
			fakeSrv := &fakeSpannerInstanceAdminServer{}
			spannerpb.RegisterInstanceAdminServer(srv, fakeSrv)
			go func() { _ = srv.Serve(lis) }()
			defer srv.Stop()

			conn, err := grpc.NewClient(lis.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
			if err != nil {
				t.Fatalf("grpc.NewClient failed: %v", err)
			}
			defer conn.Close()

			adminClient, err := gcp.NewInstanceAdminClient(ctx, option.WithGRPCConn(conn))
			if err != nil {
				t.Fatalf("NewInstanceAdminClient failed: %v", err)
			}
			defer adminClient.Close()

			u := &unstructured.Unstructured{
				Object: map[string]any{
					"apiVersion": "spanner.cnrm.cloud.google.com/v1beta1",
					"kind":       "SpannerInstance",
					"spec": map[string]any{
						"config":      "regional-us-central1",
						"displayName": tc.desiredDisplay,
						"numNodes":    int64(1),
					},
				},
			}
			u.SetName("test-inst")
			u.SetNamespace("test-ns")
			u.SetLabels(tc.krmLabels)
			u.SetAnnotations(tc.annotations)
			if tc.specLabels != nil {
				if err := unstructured.SetNestedStringMap(u.Object, tc.specLabels, "spec", "labels"); err != nil {
					t.Fatalf("SetNestedStringMap spec.labels failed: %v", err)
				}
			}

			copied := u.DeepCopy()
			if err := label.ComputeLabels(copied); err != nil {
				t.Fatalf("ComputeLabels failed: %v", err)
			}
			desiredObj := &krm.SpannerInstance{}
			if err := runtime.DefaultUnstructuredConverter.FromUnstructured(copied.Object, desiredObj); err != nil {
				t.Fatalf("FromUnstructured failed: %v", err)
			}

			k8sClient := fake.NewClientBuilder().WithScheme(runtime.NewScheme()).WithObjects(u).WithStatusSubresource(u).Build()
			lh := lifecyclehandler.NewLifecycleHandler(k8sClient, record.NewFakeRecorder(10))
			updateOp := directbase.NewUpdateOperation(lh, k8sClient, u)

			id := &krm.SpannerInstanceIdentity{Project: "test-proj", Instance: "test-inst"}
			adapter := &SpannerInstanceAdapter{
				id:        id,
				gcpClient: adminClient,
				desired:   desiredObj,
				actual: &spannerpb.Instance{
					Name:        id.String(),
					Config:      "projects/test-proj/instanceConfigs/regional-us-central1",
					DisplayName: tc.actualDisplay,
					NodeCount:   1,
					Labels:      tc.actualLabels,
				},
			}

			err = adapter.Update(ctx, updateOp)
			fakeSrv.mu.Lock()
			gotCalls := fakeSrv.updateCalls
			gotMask := slices.Clone(fakeSrv.lastUpdateMask)
			gotLabels := maps.Clone(fakeSrv.lastLabels)
			fakeSrv.mu.Unlock()

			if tc.wantErrSub != "" {
				if err == nil {
					t.Fatalf("Update() succeeded, want error containing %q", tc.wantErrSub)
				}
				if !strings.Contains(err.Error(), tc.wantErrSub) {
					t.Fatalf("Update() error = %q, want substring %q", err.Error(), tc.wantErrSub)
				}
				if gotCalls != 0 {
					t.Errorf("expected 0 UpdateInstance calls on error, got %d", gotCalls)
				}
				return
			}
			if err != nil {
				t.Fatalf("Update() unexpected error: %v", err)
			}
			if gotCalls != tc.wantUpdateCalls {
				t.Fatalf("UpdateInstance calls = %d, want %d", gotCalls, tc.wantUpdateCalls)
			}
			if tc.wantUpdateCalls > 0 {
				if !slices.Equal(gotMask, tc.wantMaskPaths) {
					t.Errorf("updateMask paths = %v, want %v", gotMask, tc.wantMaskPaths)
				}
				if !maps.Equal(gotLabels, tc.wantLabels) {
					t.Errorf("UpdateInstance labels = %v, want %v", gotLabels, tc.wantLabels)
				}
			}
		})
	}
}
