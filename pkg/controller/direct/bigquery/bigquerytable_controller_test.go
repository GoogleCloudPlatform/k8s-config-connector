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

package bigquery

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/bigquery/v1beta1"
	kmsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/kms/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/lifecyclehandler"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/k8s"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/label"
	bigquery "google.golang.org/api/bigquery/v2"
	"google.golang.org/api/googleapi"
	"google.golang.org/api/option"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/tools/record"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestAdapter_IsUnreadableButDeletable(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{
			name: "nil error",
			err:  nil,
			want: false,
		},
		{
			name: "HTTP 400 Bad Request api error",
			err: &googleapi.Error{
				Code:    400,
				Message: "Bad Request",
			},
			want: true,
		},
		{
			name: "HTTP 404 Not Found api error",
			err: &googleapi.Error{
				Code:    404,
				Message: "Not Found",
			},
			want: false,
		},
		{
			name: "HTTP 403 Forbidden api error",
			err: &googleapi.Error{
				Code:    403,
				Message: "Forbidden",
			},
			want: false,
		},
		{
			name: "HTTP 500 Internal Server api error",
			err: &googleapi.Error{
				Code:    500,
				Message: "Internal Server Error",
			},
			want: false,
		},
		{
			name: "grpc InvalidArgument",
			err:  status.Error(codes.InvalidArgument, "invalid argument"),
			want: false,
		},
	}

	a := &Adapter{}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := a.IsUnreadableButDeletable(tt.err)
			if got != tt.want {
				t.Errorf("IsUnreadableButDeletable() = %v, want %v for error: %v", got, tt.want, tt.err)
			}
		})
	}
}

func TestBigQueryTable_NormalizeReferences(t *testing.T) {
	ctx := context.Background()

	readyKey := &unstructured.Unstructured{}
	readyKey.SetGroupVersionKind(kmsv1beta1.KMSCryptoKeyGVK)
	readyKey.SetName("test-key")
	readyKey.SetNamespace("test-ns")
	selfLink := "projects/test-project/locations/us-central1/keyRings/test-keyring/cryptoKeys/test-key"
	if err := unstructured.SetNestedField(readyKey.Object, selfLink, "status", "selfLink"); err != nil {
		t.Fatalf("failed to set status.selfLink: %v", err)
	}

	scheme := runtime.NewScheme()
	reader := fake.NewClientBuilder().WithScheme(scheme).WithObjects(readyKey).Build()

	t.Run("resolves KmsKeyRef by name", func(t *testing.T) {
		obj := &krm.BigQueryTable{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "test-table",
				Namespace: "test-ns",
			},
			Spec: krm.BigQueryTableSpec{
				EncryptionConfiguration: &krm.TableEncryptionConfiguration{
					KmsKeyRef: &kmsv1beta1.KMSCryptoKeyRef{
						Name: "test-key",
					},
				},
			},
		}

		if err := common.NormalizeReferences(ctx, reader, obj, nil); err != nil {
			t.Fatalf("NormalizeReferences() unexpected error: %v", err)
		}

		if obj.Spec.EncryptionConfiguration.KmsKeyRef.External != selfLink {
			t.Errorf("NormalizeReferences() External = %q, want %q", obj.Spec.EncryptionConfiguration.KmsKeyRef.External, selfLink)
		}

		mapCtx := &direct.MapContext{}
		protoObj := EncryptionConfiguration_ToProto(mapCtx, obj.Spec.EncryptionConfiguration)
		if mapCtx.Err() != nil {
			t.Fatalf("EncryptionConfiguration_ToProto unexpected error: %v", mapCtx.Err())
		}
		if protoObj.KmsKeyName != selfLink {
			t.Errorf("protoObj KmsKeyName = %q, want %q", protoObj.KmsKeyName, selfLink)
		}

		fromProto := EncryptionConfiguration_FromProto(mapCtx, protoObj)
		if mapCtx.Err() != nil {
			t.Fatalf("EncryptionConfiguration_FromProto unexpected error: %v", mapCtx.Err())
		}
		if fromProto.KmsKeyRef == nil || fromProto.KmsKeyRef.External != selfLink {
			t.Errorf("fromProto KmsKeyRef.External = %v, want %q", fromProto.KmsKeyRef, selfLink)
		}
	})

	t.Run("handles external KmsKeyRef directly", func(t *testing.T) {
		externalKey := "projects/test-project/locations/us-central1/keyRings/test-keyring/cryptoKeys/external-key"
		obj := &krm.BigQueryTable{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "test-table",
				Namespace: "test-ns",
			},
			Spec: krm.BigQueryTableSpec{
				EncryptionConfiguration: &krm.TableEncryptionConfiguration{
					KmsKeyRef: &kmsv1beta1.KMSCryptoKeyRef{
						External: externalKey,
					},
				},
			},
		}

		if err := common.NormalizeReferences(ctx, reader, obj, nil); err != nil {
			t.Fatalf("NormalizeReferences() unexpected error: %v", err)
		}

		if obj.Spec.EncryptionConfiguration.KmsKeyRef.External != externalKey {
			t.Errorf("NormalizeReferences() External = %q, want %q", obj.Spec.EncryptionConfiguration.KmsKeyRef.External, externalKey)
		}

		mapCtx := &direct.MapContext{}
		protoObj := EncryptionConfiguration_ToProto(mapCtx, obj.Spec.EncryptionConfiguration)
		if mapCtx.Err() != nil {
			t.Fatalf("EncryptionConfiguration_ToProto unexpected error: %v", mapCtx.Err())
		}
		if protoObj.KmsKeyName != externalKey {
			t.Errorf("protoObj KmsKeyName = %q, want %q", protoObj.KmsKeyName, externalKey)
		}

		fromProto := EncryptionConfiguration_FromProto(mapCtx, protoObj)
		if mapCtx.Err() != nil {
			t.Fatalf("EncryptionConfiguration_FromProto unexpected error: %v", mapCtx.Err())
		}
		if fromProto.KmsKeyRef == nil || fromProto.KmsKeyRef.External != externalKey {
			t.Errorf("fromProto KmsKeyRef.External = %v, want %q", fromProto.KmsKeyRef, externalKey)
		}
	})

	t.Run("handles nil EncryptionConfiguration", func(t *testing.T) {
		obj := &krm.BigQueryTable{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "test-table",
				Namespace: "test-ns",
			},
			Spec: krm.BigQueryTableSpec{},
		}

		if err := common.NormalizeReferences(ctx, reader, obj, nil); err != nil {
			t.Fatalf("NormalizeReferences() unexpected error: %v", err)
		}

		mapCtx := &direct.MapContext{}
		protoObj := EncryptionConfiguration_ToProto(mapCtx, obj.Spec.EncryptionConfiguration)
		if mapCtx.Err() != nil {
			t.Fatalf("EncryptionConfiguration_ToProto unexpected error: %v", mapCtx.Err())
		}
		if protoObj != nil {
			t.Errorf("protoObj = %v, want nil", protoObj)
		}
	})
}

func TestBigQueryTableAdapter_LabelPreservation(t *testing.T) {
	tests := []struct {
		name         string
		krmLabels    map[string]string
		specLabels   map[string]string
		annotations  map[string]string
		desiredDesc  string
		actualDesc   string
		actualLabels map[string]string
		wantPutCalls int
		wantLabels   map[string]string
		wantErrSub   string
	}{
		{
			name:         "merge mode with external label only is zero-diff no-op",
			krmLabels:    map[string]string{"app": "analytics"},
			annotations:  map[string]string{k8s.LabelModeAnnotation: k8s.LabelModeMerge},
			desiredDesc:  "v1",
			actualDesc:   "v1",
			actualLabels: map[string]string{"app": "analytics", "finops": "team-a", "managed-by-cnrm": "true"},
			wantPutCalls: 0,
		},
		{
			name:         "merge mode preserves external label on spec update PUT",
			krmLabels:    map[string]string{"app": "analytics"},
			annotations:  map[string]string{k8s.LabelModeAnnotation: k8s.LabelModeMerge},
			desiredDesc:  "v2",
			actualDesc:   "v1",
			actualLabels: map[string]string{"app": "analytics", "finops": "team-a", "managed-by-cnrm": "true"},
			wantPutCalls: 1,
			wantLabels:   map[string]string{"app": "analytics", "finops": "team-a", "managed-by-cnrm": "true"},
		},
		{
			name:         "owned-labels deletes removed owned key and preserves non-owned external key",
			krmLabels:    map[string]string{"app-team": "data"},
			annotations:  map[string]string{k8s.OwnedLabelsAnnotation: "app-*"},
			desiredDesc:  "v1",
			actualDesc:   "v1",
			actualLabels: map[string]string{"app-team": "data", "app-removed": "old", "finops": "team-a", "managed-by-cnrm": "true"},
			wantPutCalls: 1,
			wantLabels:   map[string]string{"app-team": "data", "finops": "team-a", "managed-by-cnrm": "true"},
		},
		{
			name:         "ignored-labels preserves ignored external key and removes stale non-ignored key",
			krmLabels:    map[string]string{"app": "analytics"},
			annotations:  map[string]string{k8s.IgnoredLabelsAnnotation: "finops-*"},
			desiredDesc:  "v1",
			actualDesc:   "v1",
			actualLabels: map[string]string{"app": "analytics", "stale": "gone", "finops-cost": "eng", "managed-by-cnrm": "true"},
			wantPutCalls: 1,
			wantLabels:   map[string]string{"app": "analytics", "finops-cost": "eng", "managed-by-cnrm": "true"},
		},
		{
			name:         "owned-labels rejects unowned label without calling GCP",
			krmLabels:    map[string]string{"other": "bad"},
			annotations:  map[string]string{k8s.OwnedLabelsAnnotation: "app-*"},
			desiredDesc:  "v1",
			actualDesc:   "v1",
			actualLabels: map[string]string{"finops": "team-a", "managed-by-cnrm": "true"},
			wantPutCalls: 0,
			wantErrSub:   `label "other" is not matched by`,
		},
		{
			name:         "spec.labels takes precedence over metadata.labels under owned-labels",
			krmLabels:    map[string]string{"unowned-meta": "ignored"},
			specLabels:   map[string]string{"app-team": "data"},
			annotations:  map[string]string{k8s.OwnedLabelsAnnotation: "app-*"},
			desiredDesc:  "v1",
			actualDesc:   "v1",
			actualLabels: map[string]string{"app-team": "data", "app-old": "stale", "finops": "team-a", "managed-by-cnrm": "true"},
			wantPutCalls: 1,
			wantLabels:   map[string]string{"app-team": "data", "finops": "team-a", "managed-by-cnrm": "true"},
		},
		{
			name:         "spec.labels conflicting with ignored-labels fails closed even when metadata.labels is clean",
			krmLabels:    map[string]string{"app": "ok"},
			specLabels:   map[string]string{"finops-cost": "forbidden"},
			annotations:  map[string]string{k8s.IgnoredLabelsAnnotation: "finops-*"},
			desiredDesc:  "v1",
			actualDesc:   "v1",
			actualLabels: map[string]string{"finops-cost": "eng", "managed-by-cnrm": "true"},
			wantPutCalls: 0,
			wantErrSub:   `label "finops-cost" conflicts with`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			var mu sync.Mutex
			putCalls := 0
			var gotLabels map[string]string

			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodPut {
					var reqTable bigquery.Table
					if err := json.NewDecoder(r.Body).Decode(&reqTable); err != nil {
						http.Error(w, err.Error(), http.StatusBadRequest)
						return
					}
					mu.Lock()
					putCalls++
					gotLabels = maps.Clone(reqTable.Labels)
					mu.Unlock()
					w.Header().Set("Content-Type", "application/json")
					_ = json.NewEncoder(w).Encode(&reqTable)
					return
				}
				http.Error(w, "unexpected method: "+r.Method, http.StatusMethodNotAllowed)
			}))
			defer srv.Close()

			svc, err := bigquery.NewService(ctx,
				option.WithEndpoint(srv.URL),
				option.WithoutAuthentication(),
				option.WithHTTPClient(srv.Client()),
			)
			if err != nil {
				t.Fatalf("bigquery.NewService failed: %v", err)
			}

			u := &unstructured.Unstructured{
				Object: map[string]any{
					"apiVersion": "bigquery.cnrm.cloud.google.com/v1beta1",
					"kind":       "BigQueryTable",
					"spec": map[string]any{
						"description": tc.desiredDesc,
					},
				},
			}
			u.SetName("test-table")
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
			desiredObj := &krm.BigQueryTable{}
			if err := runtime.DefaultUnstructuredConverter.FromUnstructured(copied.Object, desiredObj); err != nil {
				t.Fatalf("FromUnstructured failed: %v", err)
			}

			k8sClient := fake.NewClientBuilder().WithScheme(runtime.NewScheme()).WithObjects(u).WithStatusSubresource(u).Build()
			lh := lifecyclehandler.NewLifecycleHandler(k8sClient, record.NewFakeRecorder(10))
			updateOp := directbase.NewUpdateOperation(lh, k8sClient, u)

			id := &krm.BigQueryTableIdentity{
				Project: "test-proj",
				Dataset: "test_ds",
				Table:   "test_table",
			}

			adapter := &Adapter{
				id:         id,
				gcpService: svc.Tables,
				desired:    desiredObj,
				actual: &bigquery.Table{
					Description: tc.actualDesc,
					Labels:      tc.actualLabels,
					TableReference: &bigquery.TableReference{
						ProjectId: "test-proj",
						DatasetId: "test_ds",
						TableId:   "test_table",
					},
				},
			}

			err = adapter.Update(ctx, updateOp)
			mu.Lock()
			gotCalls := putCalls
			sentLabels := maps.Clone(gotLabels)
			mu.Unlock()

			if tc.wantErrSub != "" {
				if err == nil {
					t.Fatalf("Update() succeeded, want error containing %q", tc.wantErrSub)
				}
				if !strings.Contains(err.Error(), tc.wantErrSub) {
					t.Fatalf("Update() error = %q, want substring %q", err.Error(), tc.wantErrSub)
				}
				if gotCalls != 0 {
					t.Errorf("expected 0 PUT calls on error, got %d", gotCalls)
				}
				return
			}
			if err != nil {
				t.Fatalf("Update() unexpected error: %v", err)
			}
			if gotCalls != tc.wantPutCalls {
				t.Fatalf("PUT calls = %d, want %d", gotCalls, tc.wantPutCalls)
			}
			if tc.wantPutCalls > 0 && !maps.Equal(sentLabels, tc.wantLabels) {
				t.Errorf("PUT labels = %v, want %v", sentLabels, tc.wantLabels)
			}
		})
	}
}
