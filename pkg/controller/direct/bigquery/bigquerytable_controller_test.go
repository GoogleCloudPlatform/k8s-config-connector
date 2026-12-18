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
	"net/http"
	"net/http/httptest"
	"testing"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/bigquery/v1beta1"
	kmsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/kms/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/lifecyclehandler"
	bigquery "google.golang.org/api/bigquery/v2"
	"google.golang.org/api/googleapi"
	"google.golang.org/api/option"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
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
func TestAdapter_Update_ExternalTableNilActualSchema(t *testing.T) {
	ctx := context.Background()

	var putCount int
	var lastPutPayload map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut {
			t.Errorf("unexpected HTTP method %s", r.Method)
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		putCount++
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("failed to decode PUT body: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		lastPutPayload = body
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(body)
	}))
	defer srv.Close()

	bqSvc, err := bigquery.NewService(ctx, option.WithEndpoint(srv.URL), option.WithoutAuthentication())
	if err != nil {
		t.Fatalf("bigquery.NewService failed: %v", err)
	}

	newUpdateOp := func(t *testing.T) *directbase.UpdateOperation {
		t.Helper()
		u := &unstructured.Unstructured{
			Object: map[string]any{
				"apiVersion": "bigquery.cnrm.cloud.google.com/v1beta1",
				"kind":       "BigQueryTable",
				"metadata": map[string]any{
					"name":      "test-table",
					"namespace": "test-ns",
				},
			},
		}
		fakeClient := fake.NewClientBuilder().WithObjects(u).WithStatusSubresource(u).Build()
		return directbase.NewUpdateOperation(lifecyclehandler.LifecycleHandler{}, fakeClient, u)
	}

	t.Run("no diff does not panic when actual Schema is nil", func(t *testing.T) {
		putCount = 0
		a := &Adapter{
			id: &krm.BigQueryTableIdentity{
				Project: "test-project",
				Dataset: "test-dataset",
				Table:   "test-table",
			},
			gcpService: bqSvc.Tables,
			desired: &krm.BigQueryTable{
				Spec: krm.BigQueryTableSpec{
					ExternalDataConfiguration: &krm.ExternalDataConfiguration{
						Autodetect:   direct.PtrTo(false),
						Compression:  direct.PtrTo("NONE"),
						SourceFormat: direct.PtrTo("BIGTABLE"),
						SourceUris:   []string{"https://googleapis.com/bigtable/projects/test-project/instances/inst/tables/tbl"},
						BigtableOptions: &krm.BigtableOptions{
							ReadRowkeyAsString: direct.PtrTo(true),
						},
					},
				},
			},
			actual: &bigquery.Table{
				Labels: map[string]string{"managed-by-cnrm": "true"},
				Schema: nil,
				ExternalDataConfiguration: &bigquery.ExternalDataConfiguration{
					Autodetect:   false,
					Compression:  "NONE",
					SourceFormat: "BIGTABLE",
					SourceUris:   []string{"https://googleapis.com/bigtable/projects/test-project/instances/inst/tables/tbl"},
					BigtableOptions: &bigquery.BigtableOptions{
						ReadRowkeyAsString: true,
					},
				},
			},
		}

		if err := a.Update(ctx, newUpdateOp(t)); err != nil {
			t.Fatalf("Adapter.Update() unexpected error: %v", err)
		}
		if putCount != 0 {
			t.Errorf("expected 0 PUT calls when no diff, got %d", putCount)
		}
	})

	t.Run("bigtableOptions diff sends PUT with explicit false and does not panic when actual Schema is nil", func(t *testing.T) {
		putCount = 0
		lastPutPayload = nil
		a := &Adapter{
			id: &krm.BigQueryTableIdentity{
				Project: "test-project",
				Dataset: "test-dataset",
				Table:   "test-table",
			},
			gcpService: bqSvc.Tables,
			desired: &krm.BigQueryTable{
				Spec: krm.BigQueryTableSpec{
					ExternalDataConfiguration: &krm.ExternalDataConfiguration{
						Autodetect:   direct.PtrTo(false),
						Compression:  direct.PtrTo("NONE"),
						SourceFormat: direct.PtrTo("BIGTABLE"),
						SourceUris:   []string{"https://googleapis.com/bigtable/projects/test-project/instances/inst/tables/tbl"},
						BigtableOptions: &krm.BigtableOptions{
							ReadRowkeyAsString: direct.PtrTo(false),
							ColumnFamilies: []krm.BigtableColumnFamily{
								{
									FamilyID:       direct.PtrTo("cf1"),
									OnlyReadLatest: direct.PtrTo(true),
									Columns: []krm.BigtableColumn{
										{
											QualifierString: direct.PtrTo("col1"),
											OnlyReadLatest:  direct.PtrTo(false),
										},
									},
								},
							},
						},
					},
				},
			},
			actual: &bigquery.Table{
				Labels: map[string]string{"managed-by-cnrm": "true"},
				Schema: nil,
				ExternalDataConfiguration: &bigquery.ExternalDataConfiguration{
					Autodetect:   false,
					Compression:  "NONE",
					SourceFormat: "BIGTABLE",
					SourceUris:   []string{"https://googleapis.com/bigtable/projects/test-project/instances/inst/tables/tbl"},
					BigtableOptions: &bigquery.BigtableOptions{
						ReadRowkeyAsString: true,
						ColumnFamilies: []*bigquery.BigtableColumnFamily{
							{
								FamilyId:       "cf1",
								OnlyReadLatest: true,
								Columns: []*bigquery.BigtableColumn{
									{
										QualifierString: "col1",
										OnlyReadLatest:  true,
									},
								},
							},
						},
					},
				},
			},
		}

		if err := a.Update(ctx, newUpdateOp(t)); err != nil {
			t.Fatalf("Adapter.Update() unexpected error: %v", err)
		}
		if putCount != 1 {
			t.Fatalf("expected 1 PUT call when bigtableOptions changed, got %d", putCount)
		}
		edc := lastPutPayload["externalDataConfiguration"].(map[string]any)
		btOpts := edc["bigtableOptions"].(map[string]any)
		if val, ok := btOpts["readRowkeyAsString"]; !ok || val != false {
			t.Errorf("PUT bigtableOptions.readRowkeyAsString = (%v, ok=%v), want (false, true)", val, ok)
		}
		fams := btOpts["columnFamilies"].([]any)
		cols := fams[0].(map[string]any)["columns"].([]any)
		if val, ok := cols[0].(map[string]any)["onlyReadLatest"]; !ok || val != false {
			t.Errorf("PUT column[0].onlyReadLatest = (%v, ok=%v), want (false, true)", val, ok)
		}
	})
}

func TestBigQueryTable_PreserveInheritedEncryptionOnUpdate(t *testing.T) {
	kmsKey := "projects/test-project/locations/us-central1/keyRings/test-ring/cryptoKeys/test-key"
	newKmsKey := "projects/test-project/locations/us-central1/keyRings/test-ring/cryptoKeys/new-key"

	tests := []struct {
		name       string
		desired    *krm.BigQueryTable
		actual     *bigquery.Table
		wantKmsKey string
	}{
		{
			name: "preserves inherited encryption when spec has no encryptionConfiguration",
			desired: &krm.BigQueryTable{
				Spec: krm.BigQueryTableSpec{
					Description: direct.PtrTo("updated description"),
				},
			},
			actual: &bigquery.Table{
				Description: "initial description",
				EncryptionConfiguration: &bigquery.EncryptionConfiguration{
					KmsKeyName: kmsKey,
				},
			},
			wantKmsKey: kmsKey,
		},
		{
			name: "does not override when spec specifies its own encryptionConfiguration",
			desired: &krm.BigQueryTable{
				Spec: krm.BigQueryTableSpec{
					Description: direct.PtrTo("updated description"),
					EncryptionConfiguration: &krm.TableEncryptionConfiguration{
						KmsKeyRef: &kmsv1beta1.KMSCryptoKeyRef{
							External: newKmsKey,
						},
					},
				},
			},
			actual: &bigquery.Table{
				Description: "initial description",
				EncryptionConfiguration: &bigquery.EncryptionConfiguration{
					KmsKeyName: kmsKey,
				},
			},
			wantKmsKey: newKmsKey,
		},
		{
			name: "leaves encryptionConfiguration nil when neither spec nor actual has it",
			desired: &krm.BigQueryTable{
				Spec: krm.BigQueryTableSpec{
					Description: direct.PtrTo("updated description"),
				},
			},
			actual: &bigquery.Table{
				Description: "initial description",
			},
			wantKmsKey: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mapCtx := &direct.MapContext{}
			table := BigQueryTableSpec_ToProto(mapCtx, &tt.desired.Spec)
			if mapCtx.Err() != nil {
				t.Fatalf("BigQueryTableSpec_ToProto unexpected error: %v", mapCtx.Err())
			}

			preserveInheritedEncryption(table, tt.actual)

			if tt.wantKmsKey == "" {
				if table.EncryptionConfiguration != nil && table.EncryptionConfiguration.KmsKeyName != "" {
					t.Errorf("table.EncryptionConfiguration.KmsKeyName = %q, want empty", table.EncryptionConfiguration.KmsKeyName)
				}
			} else {
				if table.EncryptionConfiguration == nil || table.EncryptionConfiguration.KmsKeyName != tt.wantKmsKey {
					t.Errorf("table.EncryptionConfiguration.KmsKeyName = %v, want %q", table.EncryptionConfiguration, tt.wantKmsKey)
				}
			}
		})
	}
}
