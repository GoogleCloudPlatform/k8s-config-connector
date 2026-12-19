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
	"net/http"
	"net/http/httptest"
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

func TestBigQueryDataset_Create_StatusExternalRef(t *testing.T) {
	ctx := context.Background()

	scheme := runtime.NewScheme()
	if err := krm.AddToScheme(scheme); err != nil {
		t.Fatalf("AddToScheme failed: %v", err)
	}

	t.Run("NotFoundEarlyReturn sets status.externalRef", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			if r.Method == http.MethodPost {
				// Datasets.Insert success
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte(`{"id": "test-project:test-dataset", "datasetReference": {"projectId": "test-project", "datasetId": "test-dataset"}}`))
				return
			}
			if r.Method == http.MethodGet {
				// Datasets.Get returns 404 Not Found (e.g. eventual consistency)
				w.WriteHeader(http.StatusNotFound)
				_, _ = w.Write([]byte(`{"error": {"code": 404, "message": "Not found: Dataset test-project:test-dataset"}}`))
				return
			}
			http.NotFound(w, r)
		}))
		defer server.Close()

		gcpService, err := bigqueryv2.NewService(ctx, option.WithEndpoint(server.URL), option.WithoutAuthentication())
		if err != nil {
			t.Fatalf("failed to create BigQuery client: %v", err)
		}

		u := &unstructured.Unstructured{}
		u.SetGroupVersionKind(krm.BigQueryDatasetGVK)
		u.SetName("test-dataset")
		u.SetNamespace("test-project")

		k8sClient := fake.NewClientBuilder().
			WithScheme(scheme).
			WithStatusSubresource(u).
			WithRuntimeObjects(u).
			Build()

		desired := &krm.BigQueryDataset{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "test-dataset",
				Namespace: "test-project",
			},
			Spec: krm.BigQueryDatasetSpec{
				Location: direct.LazyPtr("US"),
			},
		}

		adapter := &Adapter{
			id: &krm.DatasetIdentity{
				Project: "test-project",
				Dataset: "test-dataset",
			},
			gcpService: gcpService,
			desired:    desired,
			reader:     k8sClient,
		}

		createOp := directbase.NewCreateOperation(lifecyclehandler.LifecycleHandler{}, k8sClient, u)
		if err := adapter.Create(ctx, createOp); err != nil {
			t.Fatalf("Create() unexpected error: %v", err)
		}

		wantExternalRef := "projects/test-project/datasets/test-dataset"
		gotExternalRef, found, err := unstructured.NestedString(u.Object, "status", "externalRef")
		if err != nil {
			t.Fatalf("error reading status.externalRef: %v", err)
		}
		if !found || gotExternalRef != wantExternalRef {
			t.Errorf("status.externalRef = %q (found=%v), want %q", gotExternalRef, found, wantExternalRef)
		}
	})

	t.Run("NormalSuccess sets status.externalRef", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			if r.Method == http.MethodPost {
				// Datasets.Insert success
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte(`{"id": "test-project:test-dataset", "datasetReference": {"projectId": "test-project", "datasetId": "test-dataset"}}`))
				return
			}
			if r.Method == http.MethodGet {
				// Datasets.Get returns 200
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte(`{"id": "test-project:test-dataset", "datasetReference": {"projectId": "test-project", "datasetId": "test-dataset"}, "location": "US"}`))
				return
			}
			http.NotFound(w, r)
		}))
		defer server.Close()

		gcpService, err := bigqueryv2.NewService(ctx, option.WithEndpoint(server.URL), option.WithoutAuthentication())
		if err != nil {
			t.Fatalf("failed to create BigQuery client: %v", err)
		}

		u := &unstructured.Unstructured{}
		u.SetGroupVersionKind(krm.BigQueryDatasetGVK)
		u.SetName("test-dataset")
		u.SetNamespace("test-project")

		k8sClient := fake.NewClientBuilder().
			WithScheme(scheme).
			WithStatusSubresource(u).
			WithRuntimeObjects(u).
			Build()

		desired := &krm.BigQueryDataset{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "test-dataset",
				Namespace: "test-project",
			},
			Spec: krm.BigQueryDatasetSpec{
				Location: direct.LazyPtr("US"),
			},
		}

		adapter := &Adapter{
			id: &krm.DatasetIdentity{
				Project: "test-project",
				Dataset: "test-dataset",
			},
			gcpService: gcpService,
			desired:    desired,
			reader:     k8sClient,
		}

		createOp := directbase.NewCreateOperation(lifecyclehandler.LifecycleHandler{}, k8sClient, u)
		if err := adapter.Create(ctx, createOp); err != nil {
			t.Fatalf("Create() unexpected error: %v", err)
		}

		wantExternalRef := "projects/test-project/datasets/test-dataset"
		gotExternalRef, found, err := unstructured.NestedString(u.Object, "status", "externalRef")
		if err != nil {
			t.Fatalf("error reading status.externalRef: %v", err)
		}
		if !found || gotExternalRef != wantExternalRef {
			t.Errorf("status.externalRef = %q (found=%v), want %q", gotExternalRef, found, wantExternalRef)
		}
	})
}

func TestBigQueryDataset_Update_EmptyStatus(t *testing.T) {
	ctx := context.Background()

	scheme := runtime.NewScheme()
	if err := krm.AddToScheme(scheme); err != nil {
		t.Fatalf("AddToScheme failed: %v", err)
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPatch {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"id": "test-project:test-dataset", "datasetReference": {"projectId": "test-project", "datasetId": "test-dataset"}, "location": "US"}`))
			return
		}
		if r.Method == http.MethodGet {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"id": "test-project:test-dataset", "datasetReference": {"projectId": "test-project", "datasetId": "test-dataset"}, "location": "US"}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()

	gcpService, err := bigqueryv2.NewService(ctx, option.WithEndpoint(server.URL), option.WithoutAuthentication())
	if err != nil {
		t.Fatalf("failed to create BigQuery client: %v", err)
	}

	u := &unstructured.Unstructured{}
	u.SetGroupVersionKind(krm.BigQueryDatasetGVK)
	u.SetName("test-dataset")
	u.SetNamespace("test-project")
	// Starting with empty status (e.g. acquired resource)

	k8sClient := fake.NewClientBuilder().
		WithScheme(scheme).
		WithStatusSubresource(u).
		WithRuntimeObjects(u).
		Build()

	desired := &krm.BigQueryDataset{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-dataset",
			Namespace: "test-project",
		},
		Spec: krm.BigQueryDatasetSpec{
			Location: direct.LazyPtr("US"),
		},
	}

	actual := &bigqueryv2.Dataset{
		Id:       "test-project:test-dataset",
		Location: "US",
		DatasetReference: &bigqueryv2.DatasetReference{
			ProjectId: "test-project",
			DatasetId: "test-dataset",
		},
	}

	adapter := &Adapter{
		id: &krm.DatasetIdentity{
			Project: "test-project",
			Dataset: "test-dataset",
		},
		gcpService: gcpService,
		actual:     actual,
		desired:    desired,
		reader:     k8sClient,
	}

	updateOp := directbase.NewUpdateOperation(lifecyclehandler.LifecycleHandler{}, k8sClient, u)
	if err := adapter.Update(ctx, updateOp); err != nil {
		t.Fatalf("Update() unexpected error: %v", err)
	}

	wantExternalRef := "projects/test-project/datasets/test-dataset"
	gotExternalRef, found, err := unstructured.NestedString(u.Object, "status", "externalRef")
	if err != nil {
		t.Fatalf("error reading status.externalRef: %v", err)
	}
	if !found || gotExternalRef != wantExternalRef {
		t.Errorf("status.externalRef = %q (found=%v), want %q", gotExternalRef, found, wantExternalRef)
	}
}
