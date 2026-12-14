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

package bigquerydataset

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"cloud.google.com/go/bigquery"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/bigquery/v1beta1"
	kmsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/kms/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/lifecyclehandler"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/k8s"
	"google.golang.org/api/option"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/tools/record"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestBigQueryDataset_NormalizeReferences(t *testing.T) {
	ctx := context.Background()

	readyKey := &unstructured.Unstructured{}
	readyKey.SetGroupVersionKind(kmsv1beta1.KMSCryptoKeyGVK)
	readyKey.SetName("test-key")
	readyKey.SetNamespace("test-ns")
	if err := unstructured.SetNestedField(readyKey.Object, "projects/test-project/locations/us/keyRings/test-keyring/cryptoKeys/test-key", "status", "selfLink"); err != nil {
		t.Fatalf("failed to set status.selfLink: %v", err)
	}

	scheme := runtime.NewScheme()
	reader := fake.NewClientBuilder().WithScheme(scheme).WithObjects(readyKey).Build()

	t.Run("resolves KMSCryptoKeyRef by name", func(t *testing.T) {
		obj := &krm.BigQueryDataset{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "test-dataset",
				Namespace: "test-ns",
			},
			Spec: krm.BigQueryDatasetSpec{
				DefaultEncryptionConfiguration: &krm.EncryptionConfiguration{
					KmsKeyRef: &kmsv1beta1.KMSCryptoKeyRef{
						Name: "test-key",
					},
				},
			},
		}

		if err := common.NormalizeReferences(ctx, reader, obj, nil); err != nil {
			t.Fatalf("NormalizeReferences() unexpected error: %v", err)
		}

		want := "projects/test-project/locations/us/keyRings/test-keyring/cryptoKeys/test-key"
		if obj.Spec.DefaultEncryptionConfiguration.KmsKeyRef.External != want {
			t.Errorf("NormalizeReferences() External = %q, want %q", obj.Spec.DefaultEncryptionConfiguration.KmsKeyRef.External, want)
		}

		mapCtx := &direct.MapContext{}
		proto := BigQueryDatasetSpec_ToProto(mapCtx, &obj.Spec)
		if mapCtx.Err() != nil {
			t.Fatalf("BigQueryDatasetSpec_ToProto unexpected error: %v", mapCtx.Err())
		}
		if proto.DefaultEncryptionConfig == nil || proto.DefaultEncryptionConfig.KMSKeyName != want {
			t.Errorf("proto KMSKeyName = %v, want %q", proto.DefaultEncryptionConfig, want)
		}
	})

	t.Run("handles external KMSCryptoKeyRef directly", func(t *testing.T) {
		externalKey := "projects/test-project/locations/us/keyRings/test-keyring/cryptoKeys/external-key"
		obj := &krm.BigQueryDataset{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "test-dataset",
				Namespace: "test-ns",
			},
			Spec: krm.BigQueryDatasetSpec{
				DefaultEncryptionConfiguration: &krm.EncryptionConfiguration{
					KmsKeyRef: &kmsv1beta1.KMSCryptoKeyRef{
						External: externalKey,
					},
				},
			},
		}

		if err := common.NormalizeReferences(ctx, reader, obj, nil); err != nil {
			t.Fatalf("NormalizeReferences() unexpected error: %v", err)
		}

		if obj.Spec.DefaultEncryptionConfiguration.KmsKeyRef.External != externalKey {
			t.Errorf("NormalizeReferences() External = %q, want %q", obj.Spec.DefaultEncryptionConfiguration.KmsKeyRef.External, externalKey)
		}

		mapCtx := &direct.MapContext{}
		proto := BigQueryDatasetSpec_ToProto(mapCtx, &obj.Spec)
		if mapCtx.Err() != nil {
			t.Fatalf("BigQueryDatasetSpec_ToProto unexpected error: %v", mapCtx.Err())
		}
		if proto.DefaultEncryptionConfig == nil || proto.DefaultEncryptionConfig.KMSKeyName != externalKey {
			t.Errorf("proto KMSKeyName = %v, want %q", proto.DefaultEncryptionConfig, externalKey)
		}
	})
}

func TestBigQueryDatasetAdapter_LabelPreservation(t *testing.T) {
	tests := []struct {
		name           string
		krmLabels      map[string]string
		annotations    map[string]string
		actualLabels   map[string]string
		wantPatchCalls int
		wantSetLabels  map[string]string
		wantDelLabels  []string
		wantKeepLabels []string
		wantErrSub     string
	}{
		{
			name:           "merge mode with external label only skips PATCH",
			krmLabels:      map[string]string{"app": "web"},
			annotations:    map[string]string{k8s.LabelModeAnnotation: k8s.LabelModeMerge},
			actualLabels:   map[string]string{"app": "web", "finops": "team-a", "managed-by-cnrm": "true"},
			wantPatchCalls: 0,
		},
		{
			name:           "merge mode updates KRM label without deleting external label",
			krmLabels:      map[string]string{"app": "web-v2"},
			annotations:    map[string]string{k8s.LabelModeAnnotation: k8s.LabelModeMerge},
			actualLabels:   map[string]string{"app": "web-v1", "finops": "team-a", "managed-by-cnrm": "true"},
			wantPatchCalls: 1,
			wantSetLabels:  map[string]string{"app": "web-v2", "finops": "team-a", "managed-by-cnrm": "true"},
			wantKeepLabels: []string{"finops"},
		},
		{
			name:           "owned-labels deletes removed owned key while preserving non-owned external key",
			krmLabels:      map[string]string{"app-tier": "web"},
			annotations:    map[string]string{k8s.OwnedLabelsAnnotation: "app-*"},
			actualLabels:   map[string]string{"app-tier": "web", "app-old": "stale", "finops": "team-a", "managed-by-cnrm": "true"},
			wantPatchCalls: 1,
			wantSetLabels:  map[string]string{"app-tier": "web", "finops": "team-a", "managed-by-cnrm": "true"},
			wantDelLabels:  []string{"app-old"},
			wantKeepLabels: []string{"finops"},
		},
		{
			name:           "ignored-labels deletes removed non-ignored key while preserving ignored external key",
			krmLabels:      map[string]string{"app": "web"},
			annotations:    map[string]string{k8s.IgnoredLabelsAnnotation: "finops-*"},
			actualLabels:   map[string]string{"app": "web", "stale-kcc": "old", "finops-cost": "eng", "managed-by-cnrm": "true"},
			wantPatchCalls: 1,
			wantSetLabels:  map[string]string{"app": "web", "finops-cost": "eng", "managed-by-cnrm": "true"},
			wantDelLabels:  []string{"stale-kcc"},
			wantKeepLabels: []string{"finops-cost"},
		},
		{
			name:           "owned-labels rejects unowned KRM label without calling GCP",
			krmLabels:      map[string]string{"other": "bad"},
			annotations:    map[string]string{k8s.OwnedLabelsAnnotation: "app-*"},
			actualLabels:   map[string]string{"finops": "team-a", "managed-by-cnrm": "true"},
			wantPatchCalls: 0,
			wantErrSub:     `label "other" is not matched by`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			var mu sync.Mutex
			patchCalls := 0
			var lastPatchLabels map[string]any

			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodPatch {
					var body map[string]any
					if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
						http.Error(w, err.Error(), http.StatusBadRequest)
						return
					}
					mu.Lock()
					patchCalls++
					if rawLabels, ok := body["labels"].(map[string]any); ok {
						lastPatchLabels = rawLabels
					}
					mu.Unlock()
					w.Header().Set("Content-Type", "application/json")
					resp := map[string]any{
						"id":               "test-proj:test_ds",
						"datasetReference": map[string]any{"projectId": "test-proj", "datasetId": "test_ds"},
						"location":         "US",
						"labels":           tc.wantSetLabels,
					}
					_ = json.NewEncoder(w).Encode(resp)
					return
				}
				http.Error(w, "unexpected method: "+r.Method, http.StatusMethodNotAllowed)
			}))
			defer srv.Close()

			bqClient, err := bigquery.NewClient(ctx, "test-proj",
				option.WithEndpoint(srv.URL),
				option.WithoutAuthentication(),
				option.WithHTTPClient(srv.Client()),
			)
			if err != nil {
				t.Fatalf("bigquery.NewClient failed: %v", err)
			}
			defer bqClient.Close()

			u := &unstructured.Unstructured{
				Object: map[string]any{
					"apiVersion": "bigquery.cnrm.cloud.google.com/v1beta1",
					"kind":       "BigQueryDataset",
				},
			}
			u.SetName("test-ds")
			u.SetNamespace("test-ns")
			u.SetLabels(tc.krmLabels)
			u.SetAnnotations(tc.annotations)

			k8sClient := fake.NewClientBuilder().WithScheme(runtime.NewScheme()).WithObjects(u).WithStatusSubresource(u).Build()
			lh := lifecyclehandler.NewLifecycleHandler(k8sClient, record.NewFakeRecorder(10))
			updateOp := directbase.NewUpdateOperation(lh, k8sClient, u)

			adapter := &Adapter{
				id: &krm.DatasetIdentity{
					Project: "test-proj",
					Dataset: "test_ds",
				},
				gcpService: bqClient,
				desired: &krm.BigQueryDataset{
					ObjectMeta: metav1.ObjectMeta{
						Name:        "test-ds",
						Namespace:   "test-ns",
						Labels:      tc.krmLabels,
						Annotations: tc.annotations,
					},
					Spec: krm.BigQueryDatasetSpec{
						Location: direct.LazyPtr("US"),
					},
				},
				actual: &bigquery.DatasetMetadata{
					FullID:        "test-proj:test_ds",
					Location:      "US",
					MaxTimeTravel: 168 * time.Hour,
					Labels:        tc.actualLabels,
				},
			}

			err = adapter.Update(ctx, updateOp)
			mu.Lock()
			gotCalls := patchCalls
			gotPatchLabels := lastPatchLabels
			mu.Unlock()

			if tc.wantErrSub != "" {
				if err == nil {
					t.Fatalf("Update() succeeded, want error containing %q", tc.wantErrSub)
				}
				if !strings.Contains(err.Error(), tc.wantErrSub) {
					t.Fatalf("Update() error = %q, want substring %q", err.Error(), tc.wantErrSub)
				}
				if gotCalls != 0 {
					t.Errorf("expected 0 PATCH calls on error, got %d", gotCalls)
				}
				return
			}
			if err != nil {
				t.Fatalf("Update() unexpected error: %v", err)
			}
			if gotCalls != tc.wantPatchCalls {
				t.Fatalf("PATCH calls = %d, want %d", gotCalls, tc.wantPatchCalls)
			}
			if tc.wantPatchCalls == 0 {
				return
			}
			for k, wantVal := range tc.wantSetLabels {
				gotVal, ok := gotPatchLabels[k]
				if !ok || gotVal != wantVal {
					t.Errorf("PATCH labels[%q] = %#v (present=%v), want %q (all=%v)", k, gotVal, ok, wantVal, gotPatchLabels)
				}
			}
			for _, delKey := range tc.wantDelLabels {
				gotVal, ok := gotPatchLabels[delKey]
				if !ok || gotVal != nil {
					t.Errorf("expected PATCH labels[%q] = null for deletion, got %#v (present=%v, all=%v)", delKey, gotVal, ok, gotPatchLabels)
				}
			}
			for _, keepKey := range tc.wantKeepLabels {
				if gotVal, ok := gotPatchLabels[keepKey]; ok && gotVal == nil {
					t.Errorf("preserved external label %q must NOT be deleted (null) in PATCH: %v", keepKey, gotPatchLabels)
				}
			}
		})
	}
}
