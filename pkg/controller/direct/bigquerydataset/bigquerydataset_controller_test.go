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
	"testing"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/bigquery/v1beta1"
	kmsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/kms/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/lifecyclehandler"
	bigqueryv2 "google.golang.org/api/bigquery/v2"
	"google.golang.org/api/option"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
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
		if proto.DefaultEncryptionConfiguration == nil || proto.DefaultEncryptionConfiguration.KmsKeyName != want {
			t.Errorf("proto KmsKeyName = %v, want %q", proto.DefaultEncryptionConfiguration, want)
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
		if proto.DefaultEncryptionConfiguration == nil || proto.DefaultEncryptionConfiguration.KmsKeyName != externalKey {
			t.Errorf("proto KmsKeyName = %v, want %q", proto.DefaultEncryptionConfiguration, externalKey)
		}
	})
}

func TestBigQueryDataset_Create_ExternalRef_NotFoundBranch(t *testing.T) {
	ctx := context.Background()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPost && strings.Contains(r.URL.Path, "/datasets") {
			resp := &bigqueryv2.Dataset{
				Id: "test-project:test-dataset",
				DatasetReference: &bigqueryv2.DatasetReference{
					ProjectId: "test-project",
					DatasetId: "test-dataset",
				},
			}
			_ = json.NewEncoder(w).Encode(resp)
			return
		}
		if r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/datasets/test-dataset") {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":{"code":404,"message":"Not found: Dataset test-project:test-dataset"}}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	scheme := runtime.NewScheme()
	if err := krm.AddToScheme(scheme); err != nil {
		t.Fatalf("AddToScheme failed: %v", err)
	}

	u := &unstructured.Unstructured{}
	u.SetGroupVersionKind(krm.BigQueryDatasetGVK)
	u.SetName("test-dataset")
	u.SetNamespace("test-ns")

	k8sClient := fake.NewClientBuilder().
		WithScheme(scheme).
		WithStatusSubresource(u).
		WithRuntimeObjects(u).
		Build()

	gcpService, err := bigqueryv2.NewService(ctx,
		option.WithEndpoint(srv.URL),
		option.WithoutAuthentication(),
	)
	if err != nil {
		t.Fatalf("NewService failed: %v", err)
	}

	adapter := &Adapter{
		id: &krm.DatasetIdentity{
			Project: "test-project",
			Dataset: "test-dataset",
		},
		gcpService: gcpService,
		desired: &krm.BigQueryDataset{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "test-dataset",
				Namespace: "test-ns",
			},
		},
		reader: k8sClient,
	}

	createOp := directbase.NewCreateOperation(lifecyclehandler.LifecycleHandler{}, k8sClient, u)
	if err := adapter.Create(ctx, createOp); err != nil {
		t.Fatalf("Create() unexpected error: %v", err)
	}

	extRef, found, err := unstructured.NestedString(u.Object, "status", "externalRef")
	if err != nil {
		t.Fatalf("reading status.externalRef: %v", err)
	}
	if !found || extRef == "" {
		t.Fatalf("expected status.externalRef to be populated on Create() NotFound branch, got found=%v, extRef=%q", found, extRef)
	}
	want := "projects/test-project/datasets/test-dataset"
	if extRef != want {
		t.Errorf("status.externalRef = %q, want %q", extRef, want)
	}
}

func TestBigQueryDataset_Create_ExternalRef_Success(t *testing.T) {
	ctx := context.Background()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		resp := &bigqueryv2.Dataset{
			Id: "test-project:test-dataset",
			DatasetReference: &bigqueryv2.DatasetReference{
				ProjectId: "test-project",
				DatasetId: "test-dataset",
			},
		}
		if r.Method == http.MethodPost && strings.Contains(r.URL.Path, "/datasets") {
			_ = json.NewEncoder(w).Encode(resp)
			return
		}
		if r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/datasets/test-dataset") {
			_ = json.NewEncoder(w).Encode(resp)
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	scheme := runtime.NewScheme()
	if err := krm.AddToScheme(scheme); err != nil {
		t.Fatalf("AddToScheme failed: %v", err)
	}

	u := &unstructured.Unstructured{}
	u.SetGroupVersionKind(krm.BigQueryDatasetGVK)
	u.SetName("test-dataset")
	u.SetNamespace("test-ns")

	k8sClient := fake.NewClientBuilder().
		WithScheme(scheme).
		WithStatusSubresource(u).
		WithRuntimeObjects(u).
		Build()

	gcpService, err := bigqueryv2.NewService(ctx,
		option.WithEndpoint(srv.URL),
		option.WithoutAuthentication(),
	)
	if err != nil {
		t.Fatalf("NewService failed: %v", err)
	}

	adapter := &Adapter{
		id: &krm.DatasetIdentity{
			Project: "test-project",
			Dataset: "test-dataset",
		},
		gcpService: gcpService,
		desired: &krm.BigQueryDataset{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "test-dataset",
				Namespace: "test-ns",
			},
		},
		reader: k8sClient,
	}

	createOp := directbase.NewCreateOperation(lifecyclehandler.LifecycleHandler{}, k8sClient, u)
	if err := adapter.Create(ctx, createOp); err != nil {
		t.Fatalf("Create() unexpected error: %v", err)
	}

	extRef, found, err := unstructured.NestedString(u.Object, "status", "externalRef")
	if err != nil {
		t.Fatalf("reading status.externalRef: %v", err)
	}
	if !found || extRef == "" {
		t.Fatalf("expected status.externalRef to be populated on Create() success path, got found=%v, extRef=%q", found, extRef)
	}
	want := "projects/test-project/datasets/test-dataset"
	if extRef != want {
		t.Errorf("status.externalRef = %q, want %q", extRef, want)
	}
}

func TestBigQueryDataset_Update_ExternalRef_EmptyStatus(t *testing.T) {
	ctx := context.Background()

	datasetObj := &bigqueryv2.Dataset{
		Id: "test-project:test-dataset",
		DatasetReference: &bigqueryv2.DatasetReference{
			ProjectId: "test-project",
			DatasetId: "test-dataset",
		},
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/datasets/test-dataset") {
			_ = json.NewEncoder(w).Encode(datasetObj)
			return
		}
		if r.Method == http.MethodPatch && strings.Contains(r.URL.Path, "/datasets/test-dataset") {
			_ = json.NewEncoder(w).Encode(datasetObj)
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	scheme := runtime.NewScheme()
	if err := krm.AddToScheme(scheme); err != nil {
		t.Fatalf("AddToScheme failed: %v", err)
	}

	u := &unstructured.Unstructured{}
	u.SetGroupVersionKind(krm.BigQueryDatasetGVK)
	u.SetName("test-dataset")
	u.SetNamespace("test-ns")

	k8sClient := fake.NewClientBuilder().
		WithScheme(scheme).
		WithStatusSubresource(u).
		WithRuntimeObjects(u).
		Build()

	gcpService, err := bigqueryv2.NewService(ctx,
		option.WithEndpoint(srv.URL),
		option.WithoutAuthentication(),
	)
	if err != nil {
		t.Fatalf("NewService failed: %v", err)
	}

	adapter := &Adapter{
		id: &krm.DatasetIdentity{
			Project: "test-project",
			Dataset: "test-dataset",
		},
		gcpService: gcpService,
		desired: &krm.BigQueryDataset{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "test-dataset",
				Namespace: "test-ns",
			},
		},
		reader: k8sClient,
	}

	// Verify Find() populates actual
	found, err := adapter.Find(ctx)
	if err != nil || !found {
		t.Fatalf("Find() = (%v, %v), want (true, nil)", found, err)
	}

	// u starts with completely empty status
	updateOp := directbase.NewUpdateOperation(lifecyclehandler.LifecycleHandler{}, k8sClient, u)
	if err := adapter.Update(ctx, updateOp); err != nil {
		t.Fatalf("Update() unexpected error: %v", err)
	}

	extRef, found, err := unstructured.NestedString(u.Object, "status", "externalRef")
	if err != nil {
		t.Fatalf("reading status.externalRef: %v", err)
	}
	if !found || extRef == "" {
		t.Fatalf("expected status.externalRef to be populated on Update() with empty status, got found=%v, extRef=%q", found, extRef)
	}
	want := "projects/test-project/datasets/test-dataset"
	if extRef != want {
		t.Errorf("status.externalRef = %q, want %q", extRef, want)
	}
}
