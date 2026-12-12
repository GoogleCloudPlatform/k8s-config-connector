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
	"io"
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
	bigqueryv2 "google.golang.org/api/bigquery/v2"
	"google.golang.org/api/option"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestBigQueryDataset_NormalizeReferences(t *testing.T) {
	ctx := context.Background()

	readyKeyUS := &unstructured.Unstructured{}
	readyKeyUS.SetGroupVersionKind(kmsv1beta1.KMSCryptoKeyGVK)
	readyKeyUS.SetName("test-key-us")
	readyKeyUS.SetNamespace("test-ns")
	if err := unstructured.SetNestedField(readyKeyUS.Object, "projects/test-project/locations/us/keyRings/test-keyring/cryptoKeys/test-key-us", "status", "selfLink"); err != nil {
		t.Fatalf("failed to set status.selfLink: %v", err)
	}

	readyKeyEU := &unstructured.Unstructured{}
	readyKeyEU.SetGroupVersionKind(kmsv1beta1.KMSCryptoKeyGVK)
	readyKeyEU.SetName("test-key-eu")
	readyKeyEU.SetNamespace("test-ns")
	if err := unstructured.SetNestedField(readyKeyEU.Object, "projects/test-project/locations/eu/keyRings/test-keyring/cryptoKeys/test-key-eu", "status", "selfLink"); err != nil {
		t.Fatalf("failed to set status.selfLink: %v", err)
	}

	scheme := runtime.NewScheme()
	reader := fake.NewClientBuilder().WithScheme(scheme).WithObjects(readyKeyUS, readyKeyEU).Build()

	t.Run("resolves KMSCryptoKeyRef by name", func(t *testing.T) {
		obj := &krm.BigQueryDataset{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "test-dataset",
				Namespace: "test-ns",
			},
			Spec: krm.BigQueryDatasetSpec{
				DefaultEncryptionConfiguration: &krm.EncryptionConfiguration{
					KmsKeyRef: &kmsv1beta1.KMSCryptoKeyRef{
						Name: "test-key-us",
					},
				},
			},
		}

		if err := common.NormalizeReferences(ctx, reader, obj, nil); err != nil {
			t.Fatalf("NormalizeReferences() unexpected error: %v", err)
		}

		want := "projects/test-project/locations/us/keyRings/test-keyring/cryptoKeys/test-key-us"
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

	t.Run("resolves per-replica defaultKMSKeyRef by name and external", func(t *testing.T) {
		externalKey := "projects/test-project/locations/us-east4/keyRings/test-keyring/cryptoKeys/external-east4"
		obj := &krm.BigQueryDataset{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "test-dataset-crr",
				Namespace: "test-ns",
			},
			Spec: krm.BigQueryDatasetSpec{
				Location: direct.LazyPtr("US"),
				Replicas: []krm.DatasetReplica{
					{
						ID:       direct.LazyPtr("us"),
						Location: direct.LazyPtr("US"),
						ReplicaOptions: &krm.DatasetReplicaOptions{
							DefaultKMSKeyRef: &kmsv1beta1.KMSCryptoKeyRef{Name: "test-key-us"},
						},
					},
					{
						ID:       direct.LazyPtr("eu"),
						Location: direct.LazyPtr("EU"),
						ReplicaOptions: &krm.DatasetReplicaOptions{
							DefaultKMSKeyRef: &kmsv1beta1.KMSCryptoKeyRef{Name: "test-key-eu"},
						},
					},
					{
						ID:       direct.LazyPtr("east4"),
						Location: direct.LazyPtr("us-east4"),
						ReplicaOptions: &krm.DatasetReplicaOptions{
							DefaultKMSKeyRef: &kmsv1beta1.KMSCryptoKeyRef{External: externalKey},
						},
					},
				},
			},
		}

		if err := common.NormalizeReferences(ctx, reader, obj, nil); err != nil {
			t.Fatalf("NormalizeReferences() unexpected error: %v", err)
		}

		wantUS := "projects/test-project/locations/us/keyRings/test-keyring/cryptoKeys/test-key-us"
		wantEU := "projects/test-project/locations/eu/keyRings/test-keyring/cryptoKeys/test-key-eu"

		mapCtx := &direct.MapContext{}
		proto := BigQueryDatasetSpec_ToProto(mapCtx, &obj.Spec)
		if mapCtx.Err() != nil {
			t.Fatalf("BigQueryDatasetSpec_ToProto unexpected error: %v", mapCtx.Err())
		}
		if len(proto.Replicas) != 3 {
			t.Fatalf("len(proto.Replicas) = %d, want 3", len(proto.Replicas))
		}
		if proto.Replicas[0].ReplicaOptions.DefaultKmsKeyName != wantUS {
			t.Errorf("replica[0] DefaultKmsKeyName = %q, want %q", proto.Replicas[0].ReplicaOptions.DefaultKmsKeyName, wantUS)
		}
		if proto.Replicas[1].ReplicaOptions.DefaultKmsKeyName != wantEU {
			t.Errorf("replica[1] DefaultKmsKeyName = %q, want %q", proto.Replicas[1].ReplicaOptions.DefaultKmsKeyName, wantEU)
		}
		if proto.Replicas[2].ReplicaOptions.DefaultKmsKeyName != externalKey {
			t.Errorf("replica[2] DefaultKmsKeyName = %q, want %q", proto.Replicas[2].ReplicaOptions.DefaultKmsKeyName, externalKey)
		}
	})
}

type recordedRequest struct {
	Method string
	Path   string
	Query  string
	Body   string
}

type fakeBQServer struct {
	mu       sync.Mutex
	requests []recordedRequest
	handler  func(w http.ResponseWriter, r *http.Request, body string)
	server   *httptest.Server
}

func newFakeBQServer(t *testing.T, handler func(w http.ResponseWriter, r *http.Request, body string)) (*fakeBQServer, *bigqueryv2.DatasetsService) {
	t.Helper()
	fb := &fakeBQServer{handler: handler}
	fb.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		body := string(raw)
		fb.mu.Lock()
		fb.requests = append(fb.requests, recordedRequest{
			Method: r.Method,
			Path:   r.URL.Path,
			Query:  r.URL.RawQuery,
			Body:   body,
		})
		fb.mu.Unlock()
		fb.handler(w, r, body)
	}))
	t.Cleanup(fb.server.Close)

	svc, err := bigqueryv2.NewService(context.Background(),
		option.WithHTTPClient(fb.server.Client()),
		option.WithEndpoint(fb.server.URL),
		option.WithoutAuthentication(),
	)
	if err != nil {
		t.Fatalf("bigqueryv2.NewService failed: %v", err)
	}
	return fb, svc.Datasets
}

func newUnstructuredDataset(t *testing.T, obj *krm.BigQueryDataset) *unstructured.Unstructured {
	t.Helper()
	obj.SetGroupVersionKind(krm.BigQueryDatasetGVK)
	m, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		t.Fatalf("ToUnstructured failed: %v", err)
	}
	u := &unstructured.Unstructured{Object: m}
	u.SetGroupVersionKind(krm.BigQueryDatasetGVK)
	return u
}

func newFakeKubeClient(t *testing.T, u *unstructured.Unstructured) (*directbase.CreateOperation, *directbase.UpdateOperation, *directbase.DeleteOperation) {
	t.Helper()
	scheme := runtime.NewScheme()
	if err := krm.AddToScheme(scheme); err != nil {
		t.Fatalf("AddToScheme failed: %v", err)
	}
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(u).WithStatusSubresource(u).Build()
	lh := lifecyclehandler.LifecycleHandler{}
	return directbase.NewCreateOperation(lh, c, u),
		directbase.NewUpdateOperation(lh, c, u),
		directbase.NewDeleteOperation(c, u)
}

func TestAdapter_Find_DatasetViewConditional(t *testing.T) {
	ctx := context.Background()

	t.Run("non-CRR omits datasetView query param", func(t *testing.T) {
		fb, svc := newFakeBQServer(t, func(w http.ResponseWriter, r *http.Request, body string) {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(&bigqueryv2.Dataset{
				Id:       "proj:ds1",
				Location: "US",
			})
		})
		a := &Adapter{
			id:         &krm.DatasetIdentity{Project: "proj", Dataset: "ds1"},
			gcpService: svc,
			desired:    &krm.BigQueryDataset{Spec: krm.BigQueryDatasetSpec{Location: direct.LazyPtr("US")}},
		}
		found, err := a.Find(ctx)
		if err != nil || !found {
			t.Fatalf("Find() = (%v, %v), want (true, nil)", found, err)
		}
		if len(fb.requests) != 1 {
			t.Fatalf("expected 1 HTTP request, got %d", len(fb.requests))
		}
		if strings.Contains(fb.requests[0].Query, "datasetView") {
			t.Errorf("non-CRR Find() must not pass datasetView, got query %q", fb.requests[0].Query)
		}
	})

	t.Run("CRR includes datasetView=BASIC_REPLICA_METADATA_VIEW", func(t *testing.T) {
		fb, svc := newFakeBQServer(t, func(w http.ResponseWriter, r *http.Request, body string) {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(&bigqueryv2.Dataset{
				Id:       "proj:ds1",
				Location: "US",
				Replicas: []*bigqueryv2.Replica{
					{Id: "us", Location: "US", ReplicaState: "PRIMARY"},
					{Id: "eu", Location: "EU", ReplicaState: "SECONDARY"},
				},
			})
		})
		a := &Adapter{
			id:         &krm.DatasetIdentity{Project: "proj", Dataset: "ds1"},
			gcpService: svc,
			desired: &krm.BigQueryDataset{
				Spec: krm.BigQueryDatasetSpec{
					Location: direct.LazyPtr("US"),
					Replicas: []krm.DatasetReplica{
						{Location: direct.LazyPtr("US")},
						{Location: direct.LazyPtr("EU")},
					},
				},
			},
		}
		found, err := a.Find(ctx)
		if err != nil || !found {
			t.Fatalf("Find() = (%v, %v), want (true, nil)", found, err)
		}
		if !strings.Contains(fb.requests[0].Query, "datasetView=BASIC_REPLICA_METADATA_VIEW") {
			t.Errorf("CRR Find() must pass datasetView=BASIC_REPLICA_METADATA_VIEW, got query %q", fb.requests[0].Query)
		}
	})
}

func TestAdapter_Create_CRRAndFailoverReservation(t *testing.T) {
	ctx := context.Background()

	t.Run("strips failoverReservationId on insert, defaults replica IDs, and patches failoverReservationId", func(t *testing.T) {
		fb, svc := newFakeBQServer(t, func(w http.ResponseWriter, r *http.Request, body string) {
			w.Header().Set("Content-Type", "application/json")
			switch r.Method {
			case http.MethodPost:
				if strings.Contains(body, "failoverReservationId") {
					t.Errorf("POST insert must strip failoverReservationId, got body: %s", body)
				}
				_ = json.NewEncoder(w).Encode(&bigqueryv2.Dataset{Id: "proj:crr_ds", Location: "US"})
			case http.MethodGet:
				if !strings.Contains(r.URL.RawQuery, "datasetView=BASIC_REPLICA_METADATA_VIEW") {
					t.Errorf("post-create GET must pass datasetView=BASIC_REPLICA_METADATA_VIEW, got %q", r.URL.RawQuery)
				}
				_ = json.NewEncoder(w).Encode(&bigqueryv2.Dataset{
					Id:       "proj:crr_ds",
					Location: "US",
					Replicas: []*bigqueryv2.Replica{
						{Id: "us", Location: "US", ReplicaState: "PRIMARY"},
						{Id: "eu", Location: "EU", ReplicaState: "SECONDARY"},
					},
				})
			case http.MethodPatch:
				_ = json.NewEncoder(w).Encode(&bigqueryv2.Dataset{
					Id:                    "proj:crr_ds",
					Location:              "US",
					FailoverReservationId: "admin-proj.dr-res",
					Replicas: []*bigqueryv2.Replica{
						{Id: "us", Location: "US", ReplicaState: "PRIMARY", FailoverReservationUri: "projects/admin-proj/locations/US/reservations/dr-res"},
						{Id: "eu", Location: "EU", ReplicaState: "SECONDARY", FailoverReservationUri: "projects/admin-proj/locations/EU/reservations/dr-res"},
					},
				})
			}
		})

		desired := &krm.BigQueryDataset{
			ObjectMeta: metav1.ObjectMeta{Name: "crr-ds", Namespace: "test-ns"},
			Spec: krm.BigQueryDatasetSpec{
				Location:              direct.LazyPtr("US"),
				FailoverReservationID: direct.LazyPtr("admin-proj.dr-res"),
				Replicas: []krm.DatasetReplica{
					// Omit ID to verify defaulting to lowercase location.
					{Location: direct.LazyPtr("EU")},
					{Location: direct.LazyPtr("US")},
				},
			},
		}
		u := newUnstructuredDataset(t, desired)
		createOp, _, _ := newFakeKubeClient(t, u)

		a := &Adapter{
			id:         &krm.DatasetIdentity{Project: "proj", Dataset: "crr_ds"},
			gcpService: svc,
			desired:    desired,
		}
		if err := a.Create(ctx, createOp); err != nil {
			t.Fatalf("Create() failed: %v", err)
		}
		if createOp.RequeueRequested {
			t.Errorf("expected RequeueRequested=false when secondary replica is ready")
		}
		if len(fb.requests) != 3 {
			t.Fatalf("expected 3 HTTP calls (POST, GET, PATCH), got %d: %+v", len(fb.requests), fb.requests)
		}
		// Verify primary sorted first and IDs defaulted.
		var inserted bigqueryv2.Dataset
		if err := json.Unmarshal([]byte(fb.requests[0].Body), &inserted); err != nil {
			t.Fatalf("unmarshal POST body: %v", err)
		}
		if len(inserted.Replicas) != 2 || inserted.Replicas[0].Id != "us" || inserted.Replicas[1].Id != "eu" {
			t.Errorf("unexpected inserted replicas: %+v", inserted.Replicas)
		}
		if !strings.Contains(fb.requests[2].Body, `"failoverReservationId":"admin-proj.dr-res"`) {
			t.Errorf("expected PATCH to set failoverReservationId, got: %s", fb.requests[2].Body)
		}
	})

	t.Run("requeues cleanly when secondary replica is BACKFILLING", func(t *testing.T) {
		fb, svc := newFakeBQServer(t, func(w http.ResponseWriter, r *http.Request, body string) {
			w.Header().Set("Content-Type", "application/json")
			switch r.Method {
			case http.MethodPost:
				_ = json.NewEncoder(w).Encode(&bigqueryv2.Dataset{Id: "proj:crr_ds", Location: "US"})
			case http.MethodGet:
				_ = json.NewEncoder(w).Encode(&bigqueryv2.Dataset{
					Id:       "proj:crr_ds",
					Location: "US",
					Replicas: []*bigqueryv2.Replica{
						{Id: "us", Location: "US", ReplicaState: "PRIMARY"},
						{Id: "eu", Location: "EU", ReplicaState: "BACKFILLING"},
					},
				})
			}
		})

		desired := &krm.BigQueryDataset{
			ObjectMeta: metav1.ObjectMeta{Name: "crr-ds", Namespace: "test-ns"},
			Spec: krm.BigQueryDatasetSpec{
				Location:              direct.LazyPtr("US"),
				FailoverReservationID: direct.LazyPtr("admin-proj.dr-res"),
				Replicas: []krm.DatasetReplica{
					{ID: direct.LazyPtr("us"), Location: direct.LazyPtr("US")},
					{ID: direct.LazyPtr("eu"), Location: direct.LazyPtr("EU")},
				},
			},
		}
		u := newUnstructuredDataset(t, desired)
		createOp, _, _ := newFakeKubeClient(t, u)
		a := &Adapter{
			id:         &krm.DatasetIdentity{Project: "proj", Dataset: "crr_ds"},
			gcpService: svc,
			desired:    desired,
		}
		if err := a.Create(ctx, createOp); err != nil {
			t.Fatalf("Create() failed: %v", err)
		}
		if !createOp.RequeueRequested {
			t.Errorf("expected RequeueRequested=true while replica is BACKFILLING")
		}
		if len(fb.requests) != 2 {
			t.Errorf("expected 2 HTTP calls (POST, GET) without premature PATCH, got %d", len(fb.requests))
		}
	})

	t.Run("requeues cleanly on HTTP 400 backfill error", func(t *testing.T) {
		_, svc := newFakeBQServer(t, func(w http.ResponseWriter, r *http.Request, body string) {
			w.Header().Set("Content-Type", "application/json")
			switch r.Method {
			case http.MethodPost:
				_ = json.NewEncoder(w).Encode(&bigqueryv2.Dataset{Id: "proj:crr_ds", Location: "US"})
			case http.MethodGet:
				_ = json.NewEncoder(w).Encode(&bigqueryv2.Dataset{
					Id:       "proj:crr_ds",
					Location: "US",
					Replicas: []*bigqueryv2.Replica{
						{Id: "us", Location: "US", ReplicaState: "PRIMARY"},
						{Id: "eu", Location: "EU", ReplicaState: "SECONDARY"},
					},
				})
			case http.MethodPatch:
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"error":{"code":400,"message":"Replica eu has not finished backfill"}}`))
			}
		})

		desired := &krm.BigQueryDataset{
			ObjectMeta: metav1.ObjectMeta{Name: "crr-ds", Namespace: "test-ns"},
			Spec: krm.BigQueryDatasetSpec{
				Location:              direct.LazyPtr("US"),
				FailoverReservationID: direct.LazyPtr("admin-proj.dr-res"),
				Replicas: []krm.DatasetReplica{
					{ID: direct.LazyPtr("us"), Location: direct.LazyPtr("US")},
					{ID: direct.LazyPtr("eu"), Location: direct.LazyPtr("EU")},
				},
			},
		}
		u := newUnstructuredDataset(t, desired)
		createOp, _, _ := newFakeKubeClient(t, u)
		a := &Adapter{
			id:         &krm.DatasetIdentity{Project: "proj", Dataset: "crr_ds"},
			gcpService: svc,
			desired:    desired,
		}
		if err := a.Create(ctx, createOp); err != nil {
			t.Fatalf("Create() should requeue cleanly on backfill 400 error, got: %v", err)
		}
		if !createOp.RequeueRequested {
			t.Errorf("expected RequeueRequested=true on backfill 400 error")
		}
	})
}

func TestAdapter_Update_OutOfBandFailoverDriftProtection(t *testing.T) {
	ctx := context.Background()

	// GCP state after out-of-band failover from US -> EU.
	failedOverActual := &bigqueryv2.Dataset{
		Id:                 "proj:crr_ds",
		Location:           "EU",
		Description:        "initial",
		MaxTimeTravelHours: 168,
		Labels:             map[string]string{"managed-by-cnrm": "true"},
		Replicas: []*bigqueryv2.Replica{
			{Id: "us", Location: "US", ReplicaState: "SECONDARY"},
			{Id: "eu", Location: "EU", ReplicaState: "PRIMARY"},
		},
	}

	t.Run("no-op reconcile after out-of-band failover keeps Ready True with zero mutations", func(t *testing.T) {
		fb, svc := newFakeBQServer(t, func(w http.ResponseWriter, r *http.Request, body string) {
			t.Errorf("unexpected HTTP request during no-op failover reconcile: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusInternalServerError)
		})

		desired := &krm.BigQueryDataset{
			ObjectMeta: metav1.ObjectMeta{Name: "crr-ds", Namespace: "test-ns"},
			Spec: krm.BigQueryDatasetSpec{
				Location:    direct.LazyPtr("US"),
				Description: direct.LazyPtr("initial"),
				Replicas: []krm.DatasetReplica{
					{ID: direct.LazyPtr("us"), Location: direct.LazyPtr("US")},
					{ID: direct.LazyPtr("eu"), Location: direct.LazyPtr("EU")},
				},
			},
		}
		u := newUnstructuredDataset(t, desired)
		_, updateOp, _ := newFakeKubeClient(t, u)

		a := &Adapter{
			id:         &krm.DatasetIdentity{Project: "proj", Dataset: "crr_ds"},
			gcpService: svc,
			desired:    desired,
			actual:     cloneBigQueryDataset(failedOverActual),
		}
		if err := a.Update(ctx, updateOp); err != nil {
			t.Fatalf("Update() failed on out-of-band failover: %v", err)
		}
		if len(fb.requests) != 0 {
			t.Errorf("expected 0 HTTP requests (no fail-back / no recreation), got %d", len(fb.requests))
		}
		if updateOp.HasSetReadyCondition {
			t.Errorf("expected Ready condition to remain default Ready:True (HasSetReadyCondition=false)")
		}
		primaryLoc, _, _ := unstructured.NestedString(u.Object, "status", "primaryLocation")
		if primaryLoc != "EU" {
			t.Errorf("status.primaryLocation = %q, want EU", primaryLoc)
		}
	})

	t.Run("mutable update succeeds after out-of-band failover without touching location", func(t *testing.T) {
		fb, svc := newFakeBQServer(t, func(w http.ResponseWriter, r *http.Request, body string) {
			w.Header().Set("Content-Type", "application/json")
			if strings.Contains(body, `"location"`) {
				t.Errorf("PATCH must not send location on out-of-band failover, got: %s", body)
			}
			resp := cloneBigQueryDataset(failedOverActual)
			resp.Description = "updated-during-dr"
			_ = json.NewEncoder(w).Encode(resp)
		})

		desired := &krm.BigQueryDataset{
			ObjectMeta: metav1.ObjectMeta{Name: "crr-ds", Namespace: "test-ns"},
			Spec: krm.BigQueryDatasetSpec{
				Location:    direct.LazyPtr("US"),
				Description: direct.LazyPtr("updated-during-dr"),
				Replicas: []krm.DatasetReplica{
					{ID: direct.LazyPtr("us"), Location: direct.LazyPtr("US")},
					{ID: direct.LazyPtr("eu"), Location: direct.LazyPtr("EU")},
				},
			},
		}
		u := newUnstructuredDataset(t, desired)
		_, updateOp, _ := newFakeKubeClient(t, u)

		a := &Adapter{
			id:         &krm.DatasetIdentity{Project: "proj", Dataset: "crr_ds"},
			gcpService: svc,
			desired:    desired,
			actual:     cloneBigQueryDataset(failedOverActual),
		}
		if err := a.Update(ctx, updateOp); err != nil {
			t.Fatalf("Update() failed for mutable update during DR: %v", err)
		}
		if len(fb.requests) != 1 || fb.requests[0].Method != http.MethodPatch {
			t.Fatalf("expected 1 PATCH request, got %+v", fb.requests)
		}
		primaryLoc, _, _ := unstructured.NestedString(u.Object, "status", "primaryLocation")
		if primaryLoc != "EU" {
			t.Errorf("status.primaryLocation = %q, want EU", primaryLoc)
		}
	})

	t.Run("rejects illegal spec.location change to non-replica location", func(t *testing.T) {
		fb, svc := newFakeBQServer(t, func(w http.ResponseWriter, r *http.Request, body string) {
			t.Errorf("unexpected HTTP call on illegal location edit: %s %s", r.Method, r.URL.Path)
		})

		desired := &krm.BigQueryDataset{
			ObjectMeta: metav1.ObjectMeta{Name: "crr-ds", Namespace: "test-ns"},
			Spec: krm.BigQueryDatasetSpec{
				Location: direct.LazyPtr("asia-east1"),
				Replicas: []krm.DatasetReplica{
					{ID: direct.LazyPtr("us"), Location: direct.LazyPtr("US")},
					{ID: direct.LazyPtr("eu"), Location: direct.LazyPtr("EU")},
				},
			},
		}
		u := newUnstructuredDataset(t, desired)
		_, updateOp, _ := newFakeKubeClient(t, u)

		a := &Adapter{
			id:         &krm.DatasetIdentity{Project: "proj", Dataset: "crr_ds"},
			gcpService: svc,
			desired:    desired,
			actual:     cloneBigQueryDataset(failedOverActual),
		}
		err := a.Update(ctx, updateOp)
		if err == nil || !strings.Contains(err.Error(), "location cannot be changed") {
			t.Fatalf("expected location immutability error, got: %v", err)
		}
		if len(fb.requests) != 0 {
			t.Errorf("expected 0 HTTP calls, got %d", len(fb.requests))
		}
	})
}

func TestAdapter_Update_FailoverReservationAndReplicasOrdering(t *testing.T) {
	ctx := context.Background()

	t.Run("clearing failoverReservationID and dropping secondary sends detach PATCH before replica drop PATCH", func(t *testing.T) {
		fb, svc := newFakeBQServer(t, func(w http.ResponseWriter, r *http.Request, body string) {
			w.Header().Set("Content-Type", "application/json")
			resp := &bigqueryv2.Dataset{
				Id:                 "proj:crr_ds",
				Location:           "US",
				MaxTimeTravelHours: 168,
				Labels:             map[string]string{"managed-by-cnrm": "true"},
				Replicas: []*bigqueryv2.Replica{
					{Id: "us", Location: "US", ReplicaState: "PRIMARY"},
				},
			}
			_ = json.NewEncoder(w).Encode(resp)
		})

		actual := &bigqueryv2.Dataset{
			Id:                    "proj:crr_ds",
			Location:              "US",
			MaxTimeTravelHours:    168,
			FailoverReservationId: "admin-proj.dr-res",
			Labels:                map[string]string{"managed-by-cnrm": "true"},
			Replicas: []*bigqueryv2.Replica{
				{Id: "us", Location: "US", ReplicaState: "PRIMARY", FailoverReservationUri: "projects/admin-proj/locations/US/reservations/dr-res"},
				{Id: "eu", Location: "EU", ReplicaState: "SECONDARY", FailoverReservationUri: "projects/admin-proj/locations/EU/reservations/dr-res"},
			},
		}
		desired := &krm.BigQueryDataset{
			ObjectMeta: metav1.ObjectMeta{Name: "crr-ds", Namespace: "test-ns"},
			Spec: krm.BigQueryDatasetSpec{
				Location: direct.LazyPtr("US"),
				// FailoverReservationID unset -> cleared, EU replica dropped.
				Replicas: []krm.DatasetReplica{
					{ID: direct.LazyPtr("us"), Location: direct.LazyPtr("US")},
				},
			},
		}
		u := newUnstructuredDataset(t, desired)
		_, updateOp, _ := newFakeKubeClient(t, u)

		a := &Adapter{
			id:         &krm.DatasetIdentity{Project: "proj", Dataset: "crr_ds"},
			gcpService: svc,
			desired:    desired,
			actual:     actual,
		}
		if err := a.Update(ctx, updateOp); err != nil {
			t.Fatalf("Update() failed: %v", err)
		}
		if len(fb.requests) != 2 {
			t.Fatalf("expected 2 PATCH calls (detach failover, then drop secondary), got %d: %+v", len(fb.requests), fb.requests)
		}
		if !strings.Contains(fb.requests[0].Body, `"failoverReservationId":""`) {
			t.Errorf("first PATCH must explicitly serialize failoverReservationId:\"\", got: %s", fb.requests[0].Body)
		}
		if !strings.Contains(fb.requests[1].Body, `"replicas"`) || strings.Contains(fb.requests[1].Body, `"eu"`) {
			t.Errorf("second PATCH must drop eu replica and keep us primary, got: %s", fb.requests[1].Body)
		}
	})

	t.Run("rejects dropping active primary replica", func(t *testing.T) {
		_, svc := newFakeBQServer(t, func(w http.ResponseWriter, r *http.Request, body string) {
			t.Errorf("unexpected HTTP call when dropping primary replica")
		})
		actual := &bigqueryv2.Dataset{
			Id:                 "proj:crr_ds",
			Location:           "EU",
			MaxTimeTravelHours: 168,
			Labels:             map[string]string{"managed-by-cnrm": "true"},
			Replicas: []*bigqueryv2.Replica{
				{Id: "us", Location: "US", ReplicaState: "SECONDARY"},
				{Id: "eu", Location: "EU", ReplicaState: "PRIMARY"},
			},
		}
		desired := &krm.BigQueryDataset{
			ObjectMeta: metav1.ObjectMeta{Name: "crr-ds", Namespace: "test-ns"},
			Spec: krm.BigQueryDatasetSpec{
				Location: direct.LazyPtr("EU"),
				Replicas: []krm.DatasetReplica{
					{ID: direct.LazyPtr("us"), Location: direct.LazyPtr("US")},
				},
			},
		}
		u := newUnstructuredDataset(t, desired)
		_, updateOp, _ := newFakeKubeClient(t, u)
		a := &Adapter{
			id:         &krm.DatasetIdentity{Project: "proj", Dataset: "crr_ds"},
			gcpService: svc,
			desired:    desired,
			actual:     actual,
		}
		err := a.Update(ctx, updateOp)
		if err == nil || !strings.Contains(err.Error(), "cannot drop active primary replica") {
			t.Fatalf("expected error rejecting drop of active primary replica, got: %v", err)
		}
	})

	t.Run("rejects renaming active primary replica ID", func(t *testing.T) {
		_, svc := newFakeBQServer(t, func(w http.ResponseWriter, r *http.Request, body string) {
			t.Errorf("unexpected HTTP call when renaming primary replica ID")
		})
		actual := &bigqueryv2.Dataset{
			Id:                 "proj:crr_ds",
			Location:           "US",
			MaxTimeTravelHours: 168,
			Labels:             map[string]string{"managed-by-cnrm": "true"},
			Replicas: []*bigqueryv2.Replica{
				{Id: "us-orig", Location: "US", ReplicaState: "PRIMARY"},
				{Id: "eu", Location: "EU", ReplicaState: "SECONDARY"},
			},
		}
		desired := &krm.BigQueryDataset{
			ObjectMeta: metav1.ObjectMeta{Name: "crr-ds", Namespace: "test-ns"},
			Spec: krm.BigQueryDatasetSpec{
				Location: direct.LazyPtr("US"),
				Replicas: []krm.DatasetReplica{
					{ID: direct.LazyPtr("us-renamed"), Location: direct.LazyPtr("US")},
					{ID: direct.LazyPtr("eu"), Location: direct.LazyPtr("EU")},
				},
			},
		}
		u := newUnstructuredDataset(t, desired)
		_, updateOp, _ := newFakeKubeClient(t, u)
		a := &Adapter{
			id:         &krm.DatasetIdentity{Project: "proj", Dataset: "crr_ds"},
			gcpService: svc,
			desired:    desired,
			actual:     actual,
		}
		err := a.Update(ctx, updateOp)
		if err == nil || !strings.Contains(err.Error(), "cannot change active primary replica id") {
			t.Fatalf("expected error rejecting rename of primary replica ID, got: %v", err)
		}
	})
}

func TestAdapter_Delete_CRRPreDeleteCleanup(t *testing.T) {
	ctx := context.Background()

	t.Run("post-failover CRR delete detaches failoverReservationId, retains live EU primary, then deletes", func(t *testing.T) {
		fb, svc := newFakeBQServer(t, func(w http.ResponseWriter, r *http.Request, body string) {
			if r.Method == http.MethodDelete {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(&bigqueryv2.Dataset{Id: "proj:crr_ds", Location: "EU"})
		})

		desired := &krm.BigQueryDataset{
			ObjectMeta: metav1.ObjectMeta{Name: "crr-ds", Namespace: "test-ns"},
			Spec:       krm.BigQueryDatasetSpec{Location: direct.LazyPtr("US")},
		}
		u := newUnstructuredDataset(t, desired)
		_, _, deleteOp := newFakeKubeClient(t, u)

		a := &Adapter{
			id:         &krm.DatasetIdentity{Project: "proj", Dataset: "crr_ds"},
			gcpService: svc,
			desired:    desired,
			actual: &bigqueryv2.Dataset{
				Id:                    "proj:crr_ds",
				Location:              "EU",
				FailoverReservationId: "admin-proj.dr-res",
				Replicas: []*bigqueryv2.Replica{
					{Id: "us", Location: "US", ReplicaState: "SECONDARY"},
					{Id: "eu", Location: "EU", ReplicaState: "PRIMARY"},
				},
			},
		}
		deleted, err := a.Delete(ctx, deleteOp)
		if err != nil || !deleted {
			t.Fatalf("Delete() = (%v, %v), want (true, nil)", deleted, err)
		}
		if len(fb.requests) != 3 {
			t.Fatalf("expected 3 HTTP calls (PATCH detach, PATCH drop secondaries, DELETE), got %d: %+v", len(fb.requests), fb.requests)
		}
		if fb.requests[0].Method != http.MethodPatch || !strings.Contains(fb.requests[0].Body, `"failoverReservationId":""`) {
			t.Errorf("step 1 must detach failoverReservationId, got %+v", fb.requests[0])
		}
		if fb.requests[1].Method != http.MethodPatch || !strings.Contains(fb.requests[1].Body, `"id":"eu"`) || strings.Contains(fb.requests[1].Body, `"us"`) {
			t.Errorf("step 2 must retain live primary EU only, got %+v", fb.requests[1])
		}
		if fb.requests[2].Method != http.MethodDelete || !strings.Contains(fb.requests[2].Query, "deleteContents=false") {
			t.Errorf("step 3 must DELETE with deleteContents=false, got %+v", fb.requests[2])
		}
	})

	t.Run("non-CRR delete issues single DELETE without extra PATCH calls", func(t *testing.T) {
		fb, svc := newFakeBQServer(t, func(w http.ResponseWriter, r *http.Request, body string) {
			w.WriteHeader(http.StatusNoContent)
		})

		desired := &krm.BigQueryDataset{
			ObjectMeta: metav1.ObjectMeta{
				Name:        "plain-ds",
				Namespace:   "test-ns",
				Annotations: map[string]string{deleteContentsOnDelete: "true"},
			},
		}
		u := newUnstructuredDataset(t, desired)
		_, _, deleteOp := newFakeKubeClient(t, u)

		a := &Adapter{
			id:         &krm.DatasetIdentity{Project: "proj", Dataset: "plain_ds"},
			gcpService: svc,
			desired:    desired,
			actual:     &bigqueryv2.Dataset{Id: "proj:plain_ds", Location: "US"},
		}
		deleted, err := a.Delete(ctx, deleteOp)
		if err != nil || !deleted {
			t.Fatalf("Delete() = (%v, %v), want (true, nil)", deleted, err)
		}
		if len(fb.requests) != 1 || fb.requests[0].Method != http.MethodDelete || !strings.Contains(fb.requests[0].Query, "deleteContents=true") {
			t.Errorf("expected single DELETE with deleteContents=true, got %+v", fb.requests)
		}
	})
}
