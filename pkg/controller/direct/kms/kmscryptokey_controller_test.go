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

package kms

import (
	"context"
	"maps"
	"net"
	"slices"
	"strings"
	"sync"
	"testing"

	kms "cloud.google.com/go/kms/apiv1"
	"cloud.google.com/go/kms/apiv1/kmspb"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/kms/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/lifecyclehandler"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/k8s"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/label"
	"google.golang.org/api/option"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/tools/record"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

type fakeKMSServer struct {
	kmspb.UnimplementedKeyManagementServiceServer
	mu             sync.Mutex
	updateCalls    int
	lastUpdateMask []string
	lastLabels     map[string]string
}

func (s *fakeKMSServer) UpdateCryptoKey(_ context.Context, req *kmspb.UpdateCryptoKeyRequest) (*kmspb.CryptoKey, error) {
	s.mu.Lock()
	s.updateCalls++
	s.lastUpdateMask = slices.Clone(req.GetUpdateMask().GetPaths())
	s.lastLabels = maps.Clone(req.GetCryptoKey().GetLabels())
	s.mu.Unlock()
	return req.GetCryptoKey(), nil
}

func TestKMSCryptoKeyAdapter_LabelPreservation(t *testing.T) {
	tests := []struct {
		name            string
		krmLabels       map[string]string
		annotations     map[string]string
		actualLabels    map[string]string
		wantUpdateCalls int
		wantLabels      map[string]string
		wantErrSub      string
	}{
		{
			name:            "merge mode with external label only is zero-diff no-op",
			krmLabels:       map[string]string{"app": "crypto"},
			annotations:     map[string]string{k8s.LabelModeAnnotation: k8s.LabelModeMerge},
			actualLabels:    map[string]string{"app": "crypto", "finops": "team-a", "managed-by-cnrm": "true"},
			wantUpdateCalls: 0,
		},
		{
			name:            "merge mode preserves external label on update",
			krmLabels:       map[string]string{"app": "crypto-v2"},
			annotations:     map[string]string{k8s.LabelModeAnnotation: k8s.LabelModeMerge},
			actualLabels:    map[string]string{"app": "crypto-v1", "finops": "team-a", "managed-by-cnrm": "true"},
			wantUpdateCalls: 1,
			wantLabels:      map[string]string{"app": "crypto-v2", "finops": "team-a", "managed-by-cnrm": "true"},
		},
		{
			name:            "owned-labels deletes removed owned key and preserves non-owned external key",
			krmLabels:       map[string]string{"app-env": "prod"},
			annotations:     map[string]string{k8s.OwnedLabelsAnnotation: "app-*"},
			actualLabels:    map[string]string{"app-env": "prod", "app-old": "drop", "finops": "team-a", "managed-by-cnrm": "true"},
			wantUpdateCalls: 1,
			wantLabels:      map[string]string{"app-env": "prod", "finops": "team-a", "managed-by-cnrm": "true"},
		},
		{
			name:            "ignored-labels preserves ignored external key and deletes stale non-ignored key",
			krmLabels:       map[string]string{"app": "crypto"},
			annotations:     map[string]string{k8s.IgnoredLabelsAnnotation: "finops-*"},
			actualLabels:    map[string]string{"app": "crypto", "stale": "drop", "finops-cost": "eng", "managed-by-cnrm": "true"},
			wantUpdateCalls: 1,
			wantLabels:      map[string]string{"app": "crypto", "finops-cost": "eng", "managed-by-cnrm": "true"},
		},
		{
			name:            "ignored-labels rejects conflicting KRM label without calling GCP",
			krmLabels:       map[string]string{"finops-cost": "override"},
			annotations:     map[string]string{k8s.IgnoredLabelsAnnotation: "finops-*"},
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
			fakeSrv := &fakeKMSServer{}
			kmspb.RegisterKeyManagementServiceServer(srv, fakeSrv)
			go func() { _ = srv.Serve(lis) }()
			defer srv.Stop()

			conn, err := grpc.NewClient(lis.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
			if err != nil {
				t.Fatalf("grpc.NewClient failed: %v", err)
			}
			defer conn.Close()

			kmsClient, err := kms.NewKeyManagementClient(ctx, option.WithGRPCConn(conn))
			if err != nil {
				t.Fatalf("NewKeyManagementClient failed: %v", err)
			}
			defer kmsClient.Close()

			u := &unstructured.Unstructured{
				Object: map[string]any{
					"apiVersion": "kms.cnrm.cloud.google.com/v1beta1",
					"kind":       "KMSCryptoKey",
				},
			}
			u.SetName("test-key")
			u.SetNamespace("test-ns")
			u.SetLabels(tc.krmLabels)
			u.SetAnnotations(tc.annotations)

			k8sClient := fake.NewClientBuilder().WithScheme(runtime.NewScheme()).WithObjects(u).WithStatusSubresource(u).Build()
			lh := lifecyclehandler.NewLifecycleHandler(k8sClient, record.NewFakeRecorder(10))
			updateOp := directbase.NewUpdateOperation(lh, k8sClient, u)

			id := &krm.KMSCryptoKeyIdentity{
				Project:   "test-proj",
				Location:  "us-central1",
				KeyRing:   "test-ring",
				CryptoKey: "test-key",
			}
			adapter := &kmsCryptoKeyAdapter{
				gcpClient: kmsClient,
				id:        id,
				desired: &kmspb.CryptoKey{
					Name:    id.String(),
					Purpose: kmspb.CryptoKey_ENCRYPT_DECRYPT,
					Labels:  label.NewGCPLabelsFromK8sLabels(tc.krmLabels),
				},
				actual: &kmspb.CryptoKey{
					Name:    id.String(),
					Purpose: kmspb.CryptoKey_ENCRYPT_DECRYPT,
					Labels:  tc.actualLabels,
				},
			}

			err = adapter.Update(ctx, updateOp)
			fakeSrv.mu.Lock()
			gotCalls := fakeSrv.updateCalls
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
					t.Errorf("expected 0 UpdateCryptoKey calls on error, got %d", gotCalls)
				}
				return
			}
			if err != nil {
				t.Fatalf("Update() unexpected error: %v", err)
			}
			if gotCalls != tc.wantUpdateCalls {
				t.Fatalf("UpdateCryptoKey calls = %d, want %d", gotCalls, tc.wantUpdateCalls)
			}
			if tc.wantUpdateCalls > 0 && !maps.Equal(gotLabels, tc.wantLabels) {
				t.Errorf("UpdateCryptoKey labels = %v, want %v", gotLabels, tc.wantLabels)
			}
		})
	}
}
