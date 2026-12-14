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

package aiplatform

import (
	"context"
	"maps"
	"net"
	"strings"
	"sync"
	"testing"

	gcp "cloud.google.com/go/aiplatform/apiv1"
	aiplatformpb "cloud.google.com/go/aiplatform/apiv1/aiplatformpb"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/aiplatform/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/lifecyclehandler"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/k8s"
	"google.golang.org/api/option"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/tools/record"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

type fakeAIPlatformMetadataServer struct {
	aiplatformpb.UnimplementedMetadataServiceServer
	mu          sync.Mutex
	createCalls int
	lastLabels  map[string]string
}

func (s *fakeAIPlatformMetadataServer) CreateArtifact(_ context.Context, req *aiplatformpb.CreateArtifactRequest) (*aiplatformpb.Artifact, error) {
	s.mu.Lock()
	s.createCalls++
	s.lastLabels = maps.Clone(req.GetArtifact().GetLabels())
	s.mu.Unlock()

	resp := &aiplatformpb.Artifact{
		Name:   req.GetParent() + "/artifacts/" + req.GetArtifactId(),
		Labels: maps.Clone(req.GetArtifact().GetLabels()),
	}
	return resp, nil
}

func TestArtifactAdapter_Create_LabelPolicyFailClosed(t *testing.T) {
	tests := []struct {
		name            string
		krmLabels       map[string]string
		annotations     map[string]string
		wantCreateCalls int
		wantLabels      map[string]string
		wantErrSub      string
	}{
		{
			name:            "owned-labels conflict fails closed with 0 gRPC calls",
			krmLabels:       map[string]string{"unowned": "bad"},
			annotations:     map[string]string{k8s.OwnedLabelsAnnotation: "app-*"},
			wantCreateCalls: 0,
			wantErrSub:      `label "unowned" is not matched by cnrm.cloud.google.com/owned-labels`,
		},
		{
			name:            "ignored-labels conflict fails closed with 0 gRPC calls",
			krmLabels:       map[string]string{"finops-cost": "forbidden"},
			annotations:     map[string]string{k8s.IgnoredLabelsAnnotation: "finops-*"},
			wantCreateCalls: 0,
			wantErrSub:      `label "finops-cost" conflicts with cnrm.cloud.google.com/ignored-labels`,
		},
		{
			name: "valid create sends reconciled labels",
			krmLabels: map[string]string{
				"app-model":                    "v1",
				"app.kubernetes.io/managed-by": "argocd",
			},
			annotations:     map[string]string{k8s.OwnedLabelsAnnotation: "app-*"},
			wantCreateCalls: 1,
			wantLabels: map[string]string{
				"app-model":       "v1",
				"managed-by-cnrm": "true",
			},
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
			fakeSrv := &fakeAIPlatformMetadataServer{}
			aiplatformpb.RegisterMetadataServiceServer(srv, fakeSrv)
			go func() { _ = srv.Serve(lis) }()
			defer srv.Stop()

			conn, err := grpc.NewClient(lis.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
			if err != nil {
				t.Fatalf("grpc.NewClient failed: %v", err)
			}
			defer conn.Close()

			gcpClient, err := gcp.NewMetadataClient(ctx, option.WithGRPCConn(conn))
			if err != nil {
				t.Fatalf("NewMetadataClient failed: %v", err)
			}
			defer gcpClient.Close()

			u := &unstructured.Unstructured{
				Object: map[string]any{
					"apiVersion": "aiplatform.cnrm.cloud.google.com/v1alpha1",
					"kind":       "AIPlatformArtifact",
					"spec": map[string]any{
						"displayName": "test-artifact",
					},
				},
			}
			u.SetName("test-artifact")
			u.SetNamespace("test-ns")
			u.SetLabels(tc.krmLabels)
			u.SetAnnotations(tc.annotations)

			desiredObj := &krm.AIPlatformArtifact{}
			if err := runtime.DefaultUnstructuredConverter.FromUnstructured(u.Object, desiredObj); err != nil {
				t.Fatalf("FromUnstructured failed: %v", err)
			}

			k8sClient := fake.NewClientBuilder().WithScheme(runtime.NewScheme()).WithObjects(u).WithStatusSubresource(u).Build()
			lh := lifecyclehandler.NewLifecycleHandler(k8sClient, record.NewFakeRecorder(10))
			createOp := directbase.NewCreateOperation(lh, k8sClient, u)

			id := &krm.AIPlatformArtifactIdentity{
				Project:       "test-proj",
				Location:      "us-central1",
				MetadataStore: "default",
				Artifact:      "test-artifact",
			}
			adapter := &ArtifactAdapter{
				id:        id,
				gcpClient: gcpClient,
				desired:   desiredObj,
			}

			err = adapter.Create(ctx, createOp)
			fakeSrv.mu.Lock()
			gotCalls := fakeSrv.createCalls
			gotLabels := maps.Clone(fakeSrv.lastLabels)
			fakeSrv.mu.Unlock()

			if tc.wantErrSub != "" {
				if err == nil {
					t.Fatalf("Create() succeeded, want error containing %q", tc.wantErrSub)
				}
				if !strings.Contains(err.Error(), tc.wantErrSub) {
					t.Fatalf("Create() error = %q, want substring %q", err.Error(), tc.wantErrSub)
				}
				if gotCalls != 0 {
					t.Errorf("expected 0 CreateArtifact calls on error, got %d", gotCalls)
				}
				return
			}
			if err != nil {
				t.Fatalf("Create() unexpected error: %v", err)
			}
			if gotCalls != tc.wantCreateCalls {
				t.Fatalf("CreateArtifact calls = %d, want %d", gotCalls, tc.wantCreateCalls)
			}
			if !maps.Equal(gotLabels, tc.wantLabels) {
				t.Errorf("CreateArtifact labels = %v, want %v", gotLabels, tc.wantLabels)
			}
		})
	}
}
