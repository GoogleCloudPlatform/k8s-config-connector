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
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/k8s"
	bigqueryv2 "google.golang.org/api/bigquery/v2"
	"google.golang.org/api/option"
	corev1 "k8s.io/api/core/v1"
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

func newFakeBQServer(t *testing.T, handler func(w http.ResponseWriter, r *http.Request, body string)) (*fakeBQServer, *bigqueryv2.Service) {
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
	return fb, svc
}

func assertReadyCondition(t *testing.T, u *unstructured.Unstructured, wantStatus corev1.ConditionStatus, wantReason string) {
	t.Helper()
	conds, found, err := unstructured.NestedSlice(u.Object, "status", "conditions")
	if err != nil || !found {
		t.Fatalf("status.conditions missing (found=%v, err=%v)", found, err)
	}
	for _, c := range conds {
		cm, ok := c.(map[string]any)
		if !ok {
			continue
		}
		if cm["type"] == "Ready" {
			if cm["status"] != string(wantStatus) || cm["reason"] != wantReason {
				t.Errorf("Ready condition = (status=%v, reason=%v), want (status=%s, reason=%s)", cm["status"], cm["reason"], wantStatus, wantReason)
			}
			return
		}
	}
	t.Errorf("Ready condition not found in status.conditions: %+v", conds)
}

type expectedObservedReplica struct {
	id       string
	location string
	state    string
}

func assertObservedReplicas(t *testing.T, u *unstructured.Unstructured, want []expectedObservedReplica) {
	t.Helper()
	replicas, found, err := unstructured.NestedSlice(u.Object, "status", "observedState", "replicas")
	if err != nil || !found {
		t.Fatalf("status.observedState.replicas missing (found=%v, err=%v)", found, err)
	}
	if len(replicas) != len(want) {
		t.Fatalf("len(status.observedState.replicas) = %d, want %d: %+v", len(replicas), len(want), replicas)
	}
	gotByID := make(map[string]map[string]any, len(replicas))
	for _, r := range replicas {
		rm, ok := r.(map[string]any)
		if !ok {
			t.Fatalf("unexpected replica entry type %T", r)
		}
		id, _ := rm["id"].(string)
		gotByID[id] = rm
	}
	for _, w := range want {
		rm, ok := gotByID[w.id]
		if !ok {
			t.Errorf("expected observed replica %q not found in %+v", w.id, replicas)
			continue
		}
		if rm["location"] != w.location || rm["replicaState"] != w.state {
			t.Errorf("observed replica %q = (location=%v, replicaState=%v), want (location=%s, replicaState=%s)",
				w.id, rm["location"], rm["replicaState"], w.location, w.state)
		}
	}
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
		if createOp.HasSetReadyCondition {
			t.Errorf("expected HasSetReadyCondition=false when secondary replica is ready (Ready:True via directbase)")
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
		if !createOp.HasSetReadyCondition {
			t.Errorf("expected HasSetReadyCondition=true while replica is BACKFILLING")
		}
		assertReadyCondition(t, u, corev1.ConditionFalse, k8s.Updating)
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
		if !createOp.HasSetReadyCondition {
			t.Errorf("expected HasSetReadyCondition=true on backfill 400 error")
		}
		assertReadyCondition(t, u, corev1.ConditionFalse, k8s.Updating)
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
		assertObservedReplicas(t, u, []expectedObservedReplica{
			{id: "us", location: "US", state: "SECONDARY"},
			{id: "eu", location: "EU", state: "PRIMARY"},
		})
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
		assertObservedReplicas(t, u, []expectedObservedReplica{
			{id: "us", location: "US", state: "SECONDARY"},
			{id: "eu", location: "EU", state: "PRIMARY"},
		})
	})

	t.Run("no-op reconcile on CMEK failed-over dataset sends 0 PATCHes and reports EU primary + observed replicas", func(t *testing.T) {
		keyUS := "projects/proj/locations/us/keyRings/kr/cryptoKeys/k-us"
		keyEU := "projects/proj/locations/eu/keyRings/kr/cryptoKeys/k-eu"

		for _, tc := range []struct {
			name             string
			includeEUOptions bool
		}{
			{name: "with eu replicaOptions defaultKMSKeyRef", includeEUOptions: true},
			{name: "with eu replicaOptions omitted", includeEUOptions: false},
		} {
			t.Run(tc.name, func(t *testing.T) {
				fb, svc := newFakeBQServer(t, func(w http.ResponseWriter, r *http.Request, body string) {
					t.Errorf("unexpected HTTP request during no-op CMEK failover reconcile: %s %s body=%s", r.Method, r.URL.Path, body)
					w.WriteHeader(http.StatusInternalServerError)
				})

				actual := cloneBigQueryDataset(failedOverActual)
				actual.DefaultEncryptionConfiguration = &bigqueryv2.EncryptionConfiguration{KmsKeyName: keyEU}

				euReplica := krm.DatasetReplica{ID: direct.LazyPtr("eu"), Location: direct.LazyPtr("EU")}
				if tc.includeEUOptions {
					euReplica.ReplicaOptions = &krm.DatasetReplicaOptions{
						DefaultKMSKeyRef: &kmsv1beta1.KMSCryptoKeyRef{External: keyEU},
					}
				}
				desired := &krm.BigQueryDataset{
					ObjectMeta: metav1.ObjectMeta{Name: "crr-ds", Namespace: "test-ns"},
					Spec: krm.BigQueryDatasetSpec{
						Location:    direct.LazyPtr("US"),
						Description: direct.LazyPtr("initial"),
						DefaultEncryptionConfiguration: &krm.EncryptionConfiguration{
							KmsKeyRef: &kmsv1beta1.KMSCryptoKeyRef{External: keyUS},
						},
						Replicas: []krm.DatasetReplica{
							{
								ID:       direct.LazyPtr("us"),
								Location: direct.LazyPtr("US"),
								ReplicaOptions: &krm.DatasetReplicaOptions{
									DefaultKMSKeyRef: &kmsv1beta1.KMSCryptoKeyRef{External: keyUS},
								},
							},
							euReplica,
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
					t.Fatalf("Update() failed on CMEK out-of-band failover: %v", err)
				}
				if len(fb.requests) != 0 {
					t.Errorf("expected 0 PATCH requests on no-op CMEK failover, got %d: %+v", len(fb.requests), fb.requests)
				}
				if updateOp.HasSetReadyCondition {
					t.Errorf("expected Ready condition to remain Ready:True (HasSetReadyCondition=false)")
				}
				primaryLoc, _, _ := unstructured.NestedString(u.Object, "status", "primaryLocation")
				if primaryLoc != "EU" {
					t.Errorf("status.primaryLocation = %q, want EU", primaryLoc)
				}
				assertObservedReplicas(t, u, []expectedObservedReplica{
					{id: "us", location: "US", state: "SECONDARY"},
					{id: "eu", location: "EU", state: "PRIMARY"},
				})
			})
		}
	})

	t.Run("mutable description update on CMEK failed-over dataset does not send US KMS key", func(t *testing.T) {
		keyUS := "projects/proj/locations/us/keyRings/kr/cryptoKeys/k-us"
		keyEU := "projects/proj/locations/eu/keyRings/kr/cryptoKeys/k-eu"

		actual := cloneBigQueryDataset(failedOverActual)
		actual.DefaultEncryptionConfiguration = &bigqueryv2.EncryptionConfiguration{KmsKeyName: keyEU}

		fb, svc := newFakeBQServer(t, func(w http.ResponseWriter, r *http.Request, body string) {
			w.Header().Set("Content-Type", "application/json")
			resp := cloneBigQueryDataset(actual)
			resp.Description = "updated-during-dr"
			_ = json.NewEncoder(w).Encode(resp)
		})

		desired := &krm.BigQueryDataset{
			ObjectMeta: metav1.ObjectMeta{Name: "crr-ds", Namespace: "test-ns"},
			Spec: krm.BigQueryDatasetSpec{
				Location:    direct.LazyPtr("US"),
				Description: direct.LazyPtr("updated-during-dr"),
				DefaultEncryptionConfiguration: &krm.EncryptionConfiguration{
					KmsKeyRef: &kmsv1beta1.KMSCryptoKeyRef{External: keyUS},
				},
				Replicas: []krm.DatasetReplica{
					{
						ID:       direct.LazyPtr("us"),
						Location: direct.LazyPtr("US"),
						ReplicaOptions: &krm.DatasetReplicaOptions{
							DefaultKMSKeyRef: &kmsv1beta1.KMSCryptoKeyRef{External: keyUS},
						},
					},
					{
						ID:       direct.LazyPtr("eu"),
						Location: direct.LazyPtr("EU"),
						ReplicaOptions: &krm.DatasetReplicaOptions{
							DefaultKMSKeyRef: &kmsv1beta1.KMSCryptoKeyRef{External: keyEU},
						},
					},
				},
			},
		}
		u := newUnstructuredDataset(t, desired)
		_, updateOp, _ := newFakeKubeClient(t, u)

		a := &Adapter{
			id:         &krm.DatasetIdentity{Project: "proj", Dataset: "crr_ds"},
			gcpService: svc,
			desired:    desired,
			actual:     cloneBigQueryDataset(actual),
		}
		if err := a.Update(ctx, updateOp); err != nil {
			t.Fatalf("Update() failed on CMEK mutable update during DR: %v", err)
		}
		if len(fb.requests) != 1 || fb.requests[0].Method != http.MethodPatch {
			t.Fatalf("expected 1 PATCH request, got %+v", fb.requests)
		}
		body := fb.requests[0].Body
		if !strings.Contains(body, `"description":"updated-during-dr"`) {
			t.Errorf("expected updated description in PATCH body, got: %s", body)
		}
		if strings.Contains(body, `"location"`) {
			t.Errorf("PATCH must not send location during failover, got: %s", body)
		}
		if strings.Contains(body, keyUS) {
			t.Errorf("PATCH must NOT overwrite failed-over primary with US KMS key, got: %s", body)
		}
		if !strings.Contains(body, keyEU) {
			t.Errorf("PATCH must preserve active EU primary KMS key, got: %s", body)
		}
		if updateOp.HasSetReadyCondition {
			t.Errorf("expected HasSetReadyCondition=false")
		}
		primaryLoc, _, _ := unstructured.NestedString(u.Object, "status", "primaryLocation")
		if primaryLoc != "EU" {
			t.Errorf("status.primaryLocation = %q, want EU", primaryLoc)
		}
		assertObservedReplicas(t, u, []expectedObservedReplica{
			{id: "us", location: "US", state: "SECONDARY"},
			{id: "eu", location: "EU", state: "PRIMARY"},
		})
	})

	t.Run("CMEK live-primary KMS key rotation during failover sends new EU key", func(t *testing.T) {
		keyUS := "projects/proj/locations/us/keyRings/kr/cryptoKeys/k-us"
		keyEU := "projects/proj/locations/eu/keyRings/kr/cryptoKeys/k-eu"
		keyEUV2 := "projects/proj/locations/eu/keyRings/kr/cryptoKeys/k-eu-v2"

		actual := cloneBigQueryDataset(failedOverActual)
		actual.DefaultEncryptionConfiguration = &bigqueryv2.EncryptionConfiguration{KmsKeyName: keyEU}

		fb, svc := newFakeBQServer(t, func(w http.ResponseWriter, r *http.Request, body string) {
			w.Header().Set("Content-Type", "application/json")
			resp := cloneBigQueryDataset(actual)
			resp.DefaultEncryptionConfiguration = &bigqueryv2.EncryptionConfiguration{KmsKeyName: keyEUV2}
			_ = json.NewEncoder(w).Encode(resp)
		})

		desired := &krm.BigQueryDataset{
			ObjectMeta: metav1.ObjectMeta{Name: "crr-ds", Namespace: "test-ns"},
			Spec: krm.BigQueryDatasetSpec{
				Location:    direct.LazyPtr("US"),
				Description: direct.LazyPtr("initial"),
				DefaultEncryptionConfiguration: &krm.EncryptionConfiguration{
					KmsKeyRef: &kmsv1beta1.KMSCryptoKeyRef{External: keyUS},
				},
				Replicas: []krm.DatasetReplica{
					{
						ID:       direct.LazyPtr("us"),
						Location: direct.LazyPtr("US"),
						ReplicaOptions: &krm.DatasetReplicaOptions{
							DefaultKMSKeyRef: &kmsv1beta1.KMSCryptoKeyRef{External: keyUS},
						},
					},
					{
						ID:       direct.LazyPtr("eu"),
						Location: direct.LazyPtr("EU"),
						ReplicaOptions: &krm.DatasetReplicaOptions{
							DefaultKMSKeyRef: &kmsv1beta1.KMSCryptoKeyRef{External: keyEUV2},
						},
					},
				},
			},
		}
		u := newUnstructuredDataset(t, desired)
		_, updateOp, _ := newFakeKubeClient(t, u)

		a := &Adapter{
			id:         &krm.DatasetIdentity{Project: "proj", Dataset: "crr_ds"},
			gcpService: svc,
			desired:    desired,
			actual:     cloneBigQueryDataset(actual),
		}
		if err := a.Update(ctx, updateOp); err != nil {
			t.Fatalf("Update() failed on CMEK live-primary key rotation: %v", err)
		}
		if len(fb.requests) != 1 || fb.requests[0].Method != http.MethodPatch {
			t.Fatalf("expected 1 PATCH request, got %+v", fb.requests)
		}
		if !strings.Contains(fb.requests[0].Body, keyEUV2) || strings.Contains(fb.requests[0].Body, keyUS) {
			t.Errorf("expected PATCH with rotated EU key %q (never US key), got: %s", keyEUV2, fb.requests[0].Body)
		}
	})

	t.Run("omitted spec.location defaults to US for CMEK out-of-band failover drift protection", func(t *testing.T) {
		keyUS := "projects/proj/locations/us/keyRings/kr/cryptoKeys/k-us"
		keyEU := "projects/proj/locations/eu/keyRings/kr/cryptoKeys/k-eu"

		for _, tc := range []struct {
			name             string
			includeEUOptions bool
		}{
			{name: "no-op with eu replicaOptions defaultKMSKeyRef", includeEUOptions: true},
			{name: "no-op with eu replicaOptions omitted", includeEUOptions: false},
		} {
			t.Run(tc.name, func(t *testing.T) {
				fb, svc := newFakeBQServer(t, func(w http.ResponseWriter, r *http.Request, body string) {
					t.Errorf("unexpected HTTP request during no-op omitted-location CMEK failover reconcile: %s %s body=%s", r.Method, r.URL.Path, body)
					w.WriteHeader(http.StatusInternalServerError)
				})

				actual := cloneBigQueryDataset(failedOverActual)
				actual.DefaultEncryptionConfiguration = &bigqueryv2.EncryptionConfiguration{KmsKeyName: keyEU}

				euReplica := krm.DatasetReplica{ID: direct.LazyPtr("eu"), Location: direct.LazyPtr("EU")}
				if tc.includeEUOptions {
					euReplica.ReplicaOptions = &krm.DatasetReplicaOptions{
						DefaultKMSKeyRef: &kmsv1beta1.KMSCryptoKeyRef{External: keyEU},
					}
				}
				desired := &krm.BigQueryDataset{
					ObjectMeta: metav1.ObjectMeta{Name: "crr-ds", Namespace: "test-ns"},
					Spec: krm.BigQueryDatasetSpec{
						// Location intentionally omitted (defaults to "US").
						Description: direct.LazyPtr("initial"),
						DefaultEncryptionConfiguration: &krm.EncryptionConfiguration{
							KmsKeyRef: &kmsv1beta1.KMSCryptoKeyRef{External: keyUS},
						},
						Replicas: []krm.DatasetReplica{
							{
								ID:       direct.LazyPtr("us"),
								Location: direct.LazyPtr("US"),
								ReplicaOptions: &krm.DatasetReplicaOptions{
									DefaultKMSKeyRef: &kmsv1beta1.KMSCryptoKeyRef{External: keyUS},
								},
							},
							euReplica,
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
					t.Fatalf("Update() failed on omitted-location CMEK out-of-band failover: %v", err)
				}
				if len(fb.requests) != 0 {
					t.Errorf("expected 0 PATCH requests on no-op omitted-location CMEK failover, got %d: %+v", len(fb.requests), fb.requests)
				}
				if updateOp.HasSetReadyCondition {
					t.Errorf("expected Ready condition to remain Ready:True (HasSetReadyCondition=false)")
				}
				primaryLoc, _, _ := unstructured.NestedString(u.Object, "status", "primaryLocation")
				if primaryLoc != "EU" {
					t.Errorf("status.primaryLocation = %q, want EU", primaryLoc)
				}
				assertObservedReplicas(t, u, []expectedObservedReplica{
					{id: "us", location: "US", state: "SECONDARY"},
					{id: "eu", location: "EU", state: "PRIMARY"},
				})
			})
		}

		t.Run("mutable description update with omitted spec.location preserves EU KMS key and never sends US key", func(t *testing.T) {
			actual := cloneBigQueryDataset(failedOverActual)
			actual.DefaultEncryptionConfiguration = &bigqueryv2.EncryptionConfiguration{KmsKeyName: keyEU}

			fb, svc := newFakeBQServer(t, func(w http.ResponseWriter, r *http.Request, body string) {
				w.Header().Set("Content-Type", "application/json")
				resp := cloneBigQueryDataset(actual)
				resp.Description = "updated-during-dr-omitted-loc"
				_ = json.NewEncoder(w).Encode(resp)
			})

			desired := &krm.BigQueryDataset{
				ObjectMeta: metav1.ObjectMeta{Name: "crr-ds", Namespace: "test-ns"},
				Spec: krm.BigQueryDatasetSpec{
					// Location intentionally omitted (defaults to "US").
					Description: direct.LazyPtr("updated-during-dr-omitted-loc"),
					DefaultEncryptionConfiguration: &krm.EncryptionConfiguration{
						KmsKeyRef: &kmsv1beta1.KMSCryptoKeyRef{External: keyUS},
					},
					Replicas: []krm.DatasetReplica{
						{
							ID:       direct.LazyPtr("us"),
							Location: direct.LazyPtr("US"),
							ReplicaOptions: &krm.DatasetReplicaOptions{
								DefaultKMSKeyRef: &kmsv1beta1.KMSCryptoKeyRef{External: keyUS},
							},
						},
						{
							ID:       direct.LazyPtr("eu"),
							Location: direct.LazyPtr("EU"),
							ReplicaOptions: &krm.DatasetReplicaOptions{
								DefaultKMSKeyRef: &kmsv1beta1.KMSCryptoKeyRef{External: keyEU},
							},
						},
					},
				},
			}
			u := newUnstructuredDataset(t, desired)
			_, updateOp, _ := newFakeKubeClient(t, u)

			a := &Adapter{
				id:         &krm.DatasetIdentity{Project: "proj", Dataset: "crr_ds"},
				gcpService: svc,
				desired:    desired,
				actual:     cloneBigQueryDataset(actual),
			}
			if err := a.Update(ctx, updateOp); err != nil {
				t.Fatalf("Update() failed on omitted-location CMEK mutable update during DR: %v", err)
			}
			if len(fb.requests) != 1 || fb.requests[0].Method != http.MethodPatch {
				t.Fatalf("expected 1 PATCH request, got %+v", fb.requests)
			}
			body := fb.requests[0].Body
			if !strings.Contains(body, `"description":"updated-during-dr-omitted-loc"`) {
				t.Errorf("expected updated description in PATCH body, got: %s", body)
			}
			if strings.Contains(body, keyUS) {
				t.Errorf("PATCH must NOT overwrite failed-over primary with US KMS key, got: %s", body)
			}
			if !strings.Contains(body, keyEU) {
				t.Errorf("PATCH must preserve active EU primary KMS key, got: %s", body)
			}
		})
	})

	t.Run("non-replicated dataset in EU omitting spec.location adopts cleanly without immutability error", func(t *testing.T) {
		fb, svc := newFakeBQServer(t, func(w http.ResponseWriter, r *http.Request, body string) {
			t.Errorf("unexpected HTTP request during non-replicated EU adoption no-op: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusInternalServerError)
		})

		actual := &bigqueryv2.Dataset{
			Id:                 "proj:eu_ds",
			Location:           "EU",
			Description:        "existing-eu-dataset",
			MaxTimeTravelHours: 168,
			Labels:             map[string]string{"managed-by-cnrm": "true"},
		}
		desired := &krm.BigQueryDataset{
			ObjectMeta: metav1.ObjectMeta{Name: "eu-ds", Namespace: "test-ns"},
			Spec: krm.BigQueryDatasetSpec{
				// Location intentionally omitted while adopting an existing EU dataset.
				Description: direct.LazyPtr("existing-eu-dataset"),
			},
		}
		u := newUnstructuredDataset(t, desired)
		_, updateOp, _ := newFakeKubeClient(t, u)

		a := &Adapter{
			id:         &krm.DatasetIdentity{Project: "proj", Dataset: "eu_ds"},
			gcpService: svc,
			desired:    desired,
			actual:     actual,
		}
		if err := a.Update(ctx, updateOp); err != nil {
			t.Fatalf("Update() should allow adopting non-replicated EU dataset when spec.location is omitted, got: %v", err)
		}
		if len(fb.requests) != 0 {
			t.Errorf("expected 0 HTTP requests on no-op adoption, got %d: %+v", len(fb.requests), fb.requests)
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

	t.Run("requeues with Ready=False Updating on BACKFILLING replica and HTTP 400 backfill error", func(t *testing.T) {
		t.Run("BACKFILLING replica state skips premature attach PATCH", func(t *testing.T) {
			fb, svc := newFakeBQServer(t, func(w http.ResponseWriter, r *http.Request, body string) {
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(&bigqueryv2.Dataset{
					Id:       "proj:crr_ds",
					Location: "US",
					Replicas: []*bigqueryv2.Replica{
						{Id: "us", Location: "US", ReplicaState: "PRIMARY"},
						{Id: "eu", Location: "EU", ReplicaState: "BACKFILLING"},
					},
				})
			})
			actual := &bigqueryv2.Dataset{
				Id:       "proj:crr_ds",
				Location: "US",
				Labels:   map[string]string{"managed-by-cnrm": "true"},
				Replicas: []*bigqueryv2.Replica{
					{Id: "us", Location: "US", ReplicaState: "PRIMARY"},
				},
			}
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
			if len(fb.requests) != 1 || fb.requests[0].Method != http.MethodPatch {
				t.Fatalf("expected 1 PATCH (replicas only, no premature attach), got %+v", fb.requests)
			}
			if !updateOp.RequeueRequested || !updateOp.HasSetReadyCondition {
				t.Errorf("expected RequeueRequested=true and HasSetReadyCondition=true, got (%v, %v)", updateOp.RequeueRequested, updateOp.HasSetReadyCondition)
			}
			assertReadyCondition(t, u, corev1.ConditionFalse, k8s.Updating)
		})

		t.Run("HTTP 400 backfill error on attach PATCH requeues with Ready=False Updating", func(t *testing.T) {
			patchCount := 0
			fb, svc := newFakeBQServer(t, func(w http.ResponseWriter, r *http.Request, body string) {
				w.Header().Set("Content-Type", "application/json")
				patchCount++
				if patchCount == 1 {
					_ = json.NewEncoder(w).Encode(&bigqueryv2.Dataset{
						Id:       "proj:crr_ds",
						Location: "US",
						Replicas: []*bigqueryv2.Replica{
							{Id: "us", Location: "US", ReplicaState: "PRIMARY"},
							{Id: "eu", Location: "EU", ReplicaState: "SECONDARY"},
						},
					})
					return
				}
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"error":{"code":400,"message":"Replica eu has not finished backfill"}}`))
			})
			actual := &bigqueryv2.Dataset{
				Id:       "proj:crr_ds",
				Location: "US",
				Labels:   map[string]string{"managed-by-cnrm": "true"},
				Replicas: []*bigqueryv2.Replica{
					{Id: "us", Location: "US", ReplicaState: "PRIMARY"},
				},
			}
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
				t.Fatalf("expected 2 PATCH calls (replicas, attach attempt), got %d: %+v", len(fb.requests), fb.requests)
			}
			if !updateOp.RequeueRequested || !updateOp.HasSetReadyCondition {
				t.Errorf("expected RequeueRequested=true and HasSetReadyCondition=true, got (%v, %v)", updateOp.RequeueRequested, updateOp.HasSetReadyCondition)
			}
			assertReadyCondition(t, u, corev1.ConditionFalse, k8s.Updating)
		})
	})

	t.Run("simultaneous replica add and failoverReservationID swap detaches old before patching replicas then attaches new", func(t *testing.T) {
		for _, tc := range []struct {
			name         string
			east4State   string
			wantPatches  int
			wantRequeue  bool
			wantSetReady bool
		}{
			{name: "ready secondary attaches new reservation", east4State: "SECONDARY", wantPatches: 3, wantRequeue: false, wantSetReady: false},
			{name: "backfilling secondary requeues with Ready=False Updating", east4State: "BACKFILLING", wantPatches: 2, wantRequeue: true, wantSetReady: true},
		} {
			t.Run(tc.name, func(t *testing.T) {
				step := 0
				fb, svc := newFakeBQServer(t, func(w http.ResponseWriter, r *http.Request, body string) {
					w.Header().Set("Content-Type", "application/json")
					step++
					switch step {
					case 1:
						_ = json.NewEncoder(w).Encode(&bigqueryv2.Dataset{
							Id:       "proj:crr_ds",
							Location: "US",
							Replicas: []*bigqueryv2.Replica{
								{Id: "us", Location: "US", ReplicaState: "PRIMARY"},
								{Id: "eu", Location: "EU", ReplicaState: "SECONDARY"},
							},
						})
					case 2:
						_ = json.NewEncoder(w).Encode(&bigqueryv2.Dataset{
							Id:       "proj:crr_ds",
							Location: "US",
							Replicas: []*bigqueryv2.Replica{
								{Id: "us", Location: "US", ReplicaState: "PRIMARY"},
								{Id: "east4", Location: "us-east4", ReplicaState: tc.east4State},
								{Id: "eu", Location: "EU", ReplicaState: "SECONDARY"},
							},
						})
					default:
						_ = json.NewEncoder(w).Encode(&bigqueryv2.Dataset{
							Id:                    "proj:crr_ds",
							Location:              "US",
							FailoverReservationId: "admin-proj.res2",
							Replicas: []*bigqueryv2.Replica{
								{Id: "us", Location: "US", ReplicaState: "PRIMARY", FailoverReservationUri: "projects/admin-proj/locations/US/reservations/res2"},
								{Id: "east4", Location: "us-east4", ReplicaState: "SECONDARY", FailoverReservationUri: "projects/admin-proj/locations/us-east4/reservations/res2"},
								{Id: "eu", Location: "EU", ReplicaState: "SECONDARY", FailoverReservationUri: "projects/admin-proj/locations/EU/reservations/res2"},
							},
						})
					}
				})

				actual := &bigqueryv2.Dataset{
					Id:                    "proj:crr_ds",
					Location:              "US",
					FailoverReservationId: "admin-proj.res1",
					Labels:                map[string]string{"managed-by-cnrm": "true"},
					Replicas: []*bigqueryv2.Replica{
						{Id: "us", Location: "US", ReplicaState: "PRIMARY", FailoverReservationUri: "projects/admin-proj/locations/US/reservations/res1"},
						{Id: "eu", Location: "EU", ReplicaState: "SECONDARY", FailoverReservationUri: "projects/admin-proj/locations/EU/reservations/res1"},
					},
				}
				desired := &krm.BigQueryDataset{
					ObjectMeta: metav1.ObjectMeta{Name: "crr-ds", Namespace: "test-ns"},
					Spec: krm.BigQueryDatasetSpec{
						Location:              direct.LazyPtr("US"),
						FailoverReservationID: direct.LazyPtr("admin-proj.res2"),
						Replicas: []krm.DatasetReplica{
							{ID: direct.LazyPtr("us"), Location: direct.LazyPtr("US")},
							{ID: direct.LazyPtr("eu"), Location: direct.LazyPtr("EU")},
							{ID: direct.LazyPtr("east4"), Location: direct.LazyPtr("us-east4")},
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
				if len(fb.requests) != tc.wantPatches {
					t.Fatalf("expected %d PATCH calls, got %d: %+v", tc.wantPatches, len(fb.requests), fb.requests)
				}
				if fb.requests[0].Method != http.MethodPatch || !strings.Contains(fb.requests[0].Body, `"failoverReservationId":""`) {
					t.Errorf("PATCH[0] must detach old failoverReservationId, got: %+v", fb.requests[0])
				}
				if fb.requests[1].Method != http.MethodPatch || !strings.Contains(fb.requests[1].Body, `"replicas"`) || !strings.Contains(fb.requests[1].Body, `"east4"`) {
					t.Errorf("PATCH[1] must add east4 replica, got: %+v", fb.requests[1])
				}
				if tc.wantPatches == 3 {
					if fb.requests[2].Method != http.MethodPatch || !strings.Contains(fb.requests[2].Body, `"failoverReservationId":"admin-proj.res2"`) {
						t.Errorf("PATCH[2] must attach new failoverReservationId, got: %+v", fb.requests[2])
					}
				}
				if updateOp.RequeueRequested != tc.wantRequeue {
					t.Errorf("RequeueRequested = %v, want %v", updateOp.RequeueRequested, tc.wantRequeue)
				}
				if updateOp.HasSetReadyCondition != tc.wantSetReady {
					t.Errorf("HasSetReadyCondition = %v, want %v", updateOp.HasSetReadyCondition, tc.wantSetReady)
				}
				if tc.wantSetReady {
					assertReadyCondition(t, u, corev1.ConditionFalse, k8s.Updating)
				}
			})
		}
	})

	t.Run("standalone failoverReservationID clear and standalone swap", func(t *testing.T) {
		t.Run("standalone clear sends 1 PATCH with empty string", func(t *testing.T) {
			fb, svc := newFakeBQServer(t, func(w http.ResponseWriter, r *http.Request, body string) {
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(&bigqueryv2.Dataset{
					Id:       "proj:crr_ds",
					Location: "US",
					Replicas: []*bigqueryv2.Replica{
						{Id: "us", Location: "US", ReplicaState: "PRIMARY"},
						{Id: "eu", Location: "EU", ReplicaState: "SECONDARY"},
					},
				})
			})
			actual := &bigqueryv2.Dataset{
				Id:                    "proj:crr_ds",
				Location:              "US",
				FailoverReservationId: "admin-proj.res1",
				Labels:                map[string]string{"managed-by-cnrm": "true"},
				Replicas: []*bigqueryv2.Replica{
					{Id: "us", Location: "US", ReplicaState: "PRIMARY", FailoverReservationUri: "projects/admin-proj/locations/US/reservations/res1"},
					{Id: "eu", Location: "EU", ReplicaState: "SECONDARY", FailoverReservationUri: "projects/admin-proj/locations/EU/reservations/res1"},
				},
			}
			desired := &krm.BigQueryDataset{
				ObjectMeta: metav1.ObjectMeta{Name: "crr-ds", Namespace: "test-ns"},
				Spec: krm.BigQueryDatasetSpec{
					Location: direct.LazyPtr("US"),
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
				actual:     actual,
			}
			if err := a.Update(ctx, updateOp); err != nil {
				t.Fatalf("Update() failed: %v", err)
			}
			if len(fb.requests) != 1 || fb.requests[0].Method != http.MethodPatch || !strings.Contains(fb.requests[0].Body, `"failoverReservationId":""`) {
				t.Fatalf("expected 1 PATCH clearing failoverReservationId, got: %+v", fb.requests)
			}
		})

		t.Run("standalone clear via replica failoverReservationUri parity sends 1 PATCH", func(t *testing.T) {
			fb, svc := newFakeBQServer(t, func(w http.ResponseWriter, r *http.Request, body string) {
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(&bigqueryv2.Dataset{
					Id:       "proj:crr_ds",
					Location: "US",
					Replicas: []*bigqueryv2.Replica{
						{Id: "us", Location: "US", ReplicaState: "PRIMARY"},
						{Id: "eu", Location: "EU", ReplicaState: "SECONDARY"},
					},
				})
			})
			actual := &bigqueryv2.Dataset{
				Id:       "proj:crr_ds",
				Location: "US",
				Labels:   map[string]string{"managed-by-cnrm": "true"},
				// FailoverReservationId empty, but URI present on replicas.
				Replicas: []*bigqueryv2.Replica{
					{Id: "us", Location: "US", ReplicaState: "PRIMARY", FailoverReservationUri: "projects/admin-proj/locations/US/reservations/res1"},
					{Id: "eu", Location: "EU", ReplicaState: "SECONDARY", FailoverReservationUri: "projects/admin-proj/locations/EU/reservations/res1"},
				},
			}
			desired := &krm.BigQueryDataset{
				ObjectMeta: metav1.ObjectMeta{Name: "crr-ds", Namespace: "test-ns"},
				Spec: krm.BigQueryDatasetSpec{
					Location: direct.LazyPtr("US"),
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
				actual:     actual,
			}
			if err := a.Update(ctx, updateOp); err != nil {
				t.Fatalf("Update() failed: %v", err)
			}
			if len(fb.requests) != 1 || fb.requests[0].Method != http.MethodPatch || !strings.Contains(fb.requests[0].Body, `"failoverReservationId":""`) {
				t.Fatalf("expected 1 PATCH clearing failoverReservationId via URI parity, got: %+v", fb.requests)
			}
		})

		t.Run("standalone swap sends 1 PATCH with new reservation ID without extra detach", func(t *testing.T) {
			fb, svc := newFakeBQServer(t, func(w http.ResponseWriter, r *http.Request, body string) {
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(&bigqueryv2.Dataset{
					Id:                    "proj:crr_ds",
					Location:              "US",
					FailoverReservationId: "admin-proj.res2",
					Replicas: []*bigqueryv2.Replica{
						{Id: "us", Location: "US", ReplicaState: "PRIMARY", FailoverReservationUri: "projects/admin-proj/locations/US/reservations/res2"},
						{Id: "eu", Location: "EU", ReplicaState: "SECONDARY", FailoverReservationUri: "projects/admin-proj/locations/EU/reservations/res2"},
					},
				})
			})
			actual := &bigqueryv2.Dataset{
				Id:                    "proj:crr_ds",
				Location:              "US",
				FailoverReservationId: "admin-proj.res1",
				Labels:                map[string]string{"managed-by-cnrm": "true"},
				Replicas: []*bigqueryv2.Replica{
					{Id: "us", Location: "US", ReplicaState: "PRIMARY", FailoverReservationUri: "projects/admin-proj/locations/US/reservations/res1"},
					{Id: "eu", Location: "EU", ReplicaState: "SECONDARY", FailoverReservationUri: "projects/admin-proj/locations/EU/reservations/res1"},
				},
			}
			desired := &krm.BigQueryDataset{
				ObjectMeta: metav1.ObjectMeta{Name: "crr-ds", Namespace: "test-ns"},
				Spec: krm.BigQueryDatasetSpec{
					Location:              direct.LazyPtr("US"),
					FailoverReservationID: direct.LazyPtr("admin-proj.res2"),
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
				actual:     actual,
			}
			if err := a.Update(ctx, updateOp); err != nil {
				t.Fatalf("Update() failed: %v", err)
			}
			if len(fb.requests) != 1 || fb.requests[0].Method != http.MethodPatch || !strings.Contains(fb.requests[0].Body, `"failoverReservationId":"admin-proj.res2"`) {
				t.Fatalf("expected 1 PATCH setting new failoverReservationId, got: %+v", fb.requests)
			}
		})
	})

	t.Run("adoption with nil spec.replicas preserves live replicas", func(t *testing.T) {
		actual := &bigqueryv2.Dataset{
			Id:          "proj:crr_ds",
			Location:    "US",
			Description: "initial",
			Labels:      map[string]string{"managed-by-cnrm": "true"},
			Replicas: []*bigqueryv2.Replica{
				{Id: "us", Location: "US", ReplicaState: "PRIMARY"},
				{Id: "eu", Location: "EU", ReplicaState: "SECONDARY"},
			},
		}

		t.Run("no-op reconcile sends 0 PATCHes and reports primaryLocation + observed replicas", func(t *testing.T) {
			fb, svc := newFakeBQServer(t, func(w http.ResponseWriter, r *http.Request, body string) {
				t.Errorf("unexpected HTTP request during adoption no-op: %s %s", r.Method, r.URL.Path)
			})
			desired := &krm.BigQueryDataset{
				ObjectMeta: metav1.ObjectMeta{Name: "crr-ds", Namespace: "test-ns"},
				Spec: krm.BigQueryDatasetSpec{
					Location:    direct.LazyPtr("US"),
					Description: direct.LazyPtr("initial"),
					Replicas:    nil,
				},
			}
			u := newUnstructuredDataset(t, desired)
			_, updateOp, _ := newFakeKubeClient(t, u)
			a := &Adapter{
				id:         &krm.DatasetIdentity{Project: "proj", Dataset: "crr_ds"},
				gcpService: svc,
				desired:    desired,
				actual:     cloneBigQueryDataset(actual),
			}
			if err := a.Update(ctx, updateOp); err != nil {
				t.Fatalf("Update() failed: %v", err)
			}
			if len(fb.requests) != 0 {
				t.Fatalf("expected 0 PATCHes, got %+v", fb.requests)
			}
			primaryLoc, _, _ := unstructured.NestedString(u.Object, "status", "primaryLocation")
			if primaryLoc != "US" {
				t.Errorf("status.primaryLocation = %q, want US", primaryLoc)
			}
			assertObservedReplicas(t, u, []expectedObservedReplica{
				{id: "us", location: "US", state: "PRIMARY"},
				{id: "eu", location: "EU", state: "SECONDARY"},
			})
		})

		t.Run("mutable update sends description only without touching replicas", func(t *testing.T) {
			fb, svc := newFakeBQServer(t, func(w http.ResponseWriter, r *http.Request, body string) {
				w.Header().Set("Content-Type", "application/json")
				resp := cloneBigQueryDataset(actual)
				resp.Description = "adopted-updated"
				_ = json.NewEncoder(w).Encode(resp)
			})
			desired := &krm.BigQueryDataset{
				ObjectMeta: metav1.ObjectMeta{Name: "crr-ds", Namespace: "test-ns"},
				Spec: krm.BigQueryDatasetSpec{
					Location:    direct.LazyPtr("US"),
					Description: direct.LazyPtr("adopted-updated"),
					Replicas:    nil,
				},
			}
			u := newUnstructuredDataset(t, desired)
			_, updateOp, _ := newFakeKubeClient(t, u)
			a := &Adapter{
				id:         &krm.DatasetIdentity{Project: "proj", Dataset: "crr_ds"},
				gcpService: svc,
				desired:    desired,
				actual:     cloneBigQueryDataset(actual),
			}
			if err := a.Update(ctx, updateOp); err != nil {
				t.Fatalf("Update() failed: %v", err)
			}
			if len(fb.requests) != 1 || fb.requests[0].Method != http.MethodPatch {
				t.Fatalf("expected 1 PATCH, got %+v", fb.requests)
			}
			if !strings.Contains(fb.requests[0].Body, `"description":"adopted-updated"`) || strings.Contains(fb.requests[0].Body, `"replicas"`) {
				t.Errorf("expected PATCH with description only (no replicas), got: %s", fb.requests[0].Body)
			}
		})
	})

	t.Run("secondary replica replacement with failoverReservationID retained", func(t *testing.T) {
		for _, tc := range []struct {
			name             string
			actualFailoverID string
			asiaState        string
			wantPatches      int
			wantRequeue      bool
		}{
			{name: "ready replacement detaches, swaps replicas, re-attaches", actualFailoverID: "admin-proj.res1", asiaState: "SECONDARY", wantPatches: 3, wantRequeue: false},
			{name: "backfilling replacement detaches, swaps replicas, requeues with Ready=False Updating", actualFailoverID: "admin-proj.res1", asiaState: "BACKFILLING", wantPatches: 2, wantRequeue: true},
			{name: "URI-only actual failover detaches before dropping secondary then re-attaches", actualFailoverID: "", asiaState: "SECONDARY", wantPatches: 3, wantRequeue: false},
		} {
			t.Run(tc.name, func(t *testing.T) {
				step := 0
				fb, svc := newFakeBQServer(t, func(w http.ResponseWriter, r *http.Request, body string) {
					w.Header().Set("Content-Type", "application/json")
					step++
					switch step {
					case 1:
						_ = json.NewEncoder(w).Encode(&bigqueryv2.Dataset{
							Id:       "proj:crr_ds",
							Location: "US",
							Replicas: []*bigqueryv2.Replica{
								{Id: "us", Location: "US", ReplicaState: "PRIMARY"},
								{Id: "eu", Location: "EU", ReplicaState: "SECONDARY"},
							},
						})
					case 2:
						_ = json.NewEncoder(w).Encode(&bigqueryv2.Dataset{
							Id:       "proj:crr_ds",
							Location: "US",
							Replicas: []*bigqueryv2.Replica{
								{Id: "us", Location: "US", ReplicaState: "PRIMARY"},
								{Id: "asia", Location: "asia-northeast1", ReplicaState: tc.asiaState},
							},
						})
					default:
						_ = json.NewEncoder(w).Encode(&bigqueryv2.Dataset{
							Id:                    "proj:crr_ds",
							Location:              "US",
							FailoverReservationId: "admin-proj.res1",
							Replicas: []*bigqueryv2.Replica{
								{Id: "us", Location: "US", ReplicaState: "PRIMARY", FailoverReservationUri: "projects/admin-proj/locations/US/reservations/res1"},
								{Id: "asia", Location: "asia-northeast1", ReplicaState: "SECONDARY", FailoverReservationUri: "projects/admin-proj/locations/asia-northeast1/reservations/res1"},
							},
						})
					}
				})

				actual := &bigqueryv2.Dataset{
					Id:                    "proj:crr_ds",
					Location:              "US",
					FailoverReservationId: tc.actualFailoverID,
					Labels:                map[string]string{"managed-by-cnrm": "true"},
					Replicas: []*bigqueryv2.Replica{
						{Id: "us", Location: "US", ReplicaState: "PRIMARY", FailoverReservationUri: "projects/admin-proj/locations/US/reservations/res1"},
						{Id: "eu", Location: "EU", ReplicaState: "SECONDARY", FailoverReservationUri: "projects/admin-proj/locations/EU/reservations/res1"},
					},
				}
				desired := &krm.BigQueryDataset{
					ObjectMeta: metav1.ObjectMeta{Name: "crr-ds", Namespace: "test-ns"},
					Spec: krm.BigQueryDatasetSpec{
						Location:              direct.LazyPtr("US"),
						FailoverReservationID: direct.LazyPtr("admin-proj.res1"),
						Replicas: []krm.DatasetReplica{
							{ID: direct.LazyPtr("us"), Location: direct.LazyPtr("US")},
							{ID: direct.LazyPtr("asia"), Location: direct.LazyPtr("asia-northeast1")},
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
				if len(fb.requests) != tc.wantPatches {
					t.Fatalf("expected %d PATCH calls, got %d: %+v", tc.wantPatches, len(fb.requests), fb.requests)
				}
				if !strings.Contains(fb.requests[0].Body, `"failoverReservationId":""`) {
					t.Errorf("PATCH[0] must detach failoverReservationId, got: %s", fb.requests[0].Body)
				}
				if !strings.Contains(fb.requests[1].Body, `"asia"`) || strings.Contains(fb.requests[1].Body, `"eu"`) {
					t.Errorf("PATCH[1] must swap eu -> asia, got: %s", fb.requests[1].Body)
				}
				if tc.wantPatches == 3 && !strings.Contains(fb.requests[2].Body, `"failoverReservationId":"admin-proj.res1"`) {
					t.Errorf("PATCH[2] must re-attach admin-proj.res1, got: %s", fb.requests[2].Body)
				}
				if updateOp.RequeueRequested != tc.wantRequeue || updateOp.HasSetReadyCondition != tc.wantRequeue {
					t.Errorf("got RequeueRequested=%v HasSetReadyCondition=%v, want %v", updateOp.RequeueRequested, updateOp.HasSetReadyCondition, tc.wantRequeue)
				}
				if tc.wantRequeue {
					assertReadyCondition(t, u, corev1.ConditionFalse, k8s.Updating)
				}
			})
		}
	})

	t.Run("empty replicas in PATCH response triggers getDataset refresh before hasBackfillingReplica", func(t *testing.T) {
		t.Run("pre-backfill GET sees BACKFILLING and skips premature attach PATCH", func(t *testing.T) {
			fb, svc := newFakeBQServer(t, func(w http.ResponseWriter, r *http.Request, body string) {
				w.Header().Set("Content-Type", "application/json")
				switch r.Method {
				case http.MethodPatch:
					// Simulate BigQuery PATCH response omitting replicas.
					_ = json.NewEncoder(w).Encode(&bigqueryv2.Dataset{Id: "proj:crr_ds", Location: "US"})
				case http.MethodGet:
					_ = json.NewEncoder(w).Encode(&bigqueryv2.Dataset{
						Id:       "proj:crr_ds",
						Location: "US",
						Replicas: []*bigqueryv2.Replica{
							{Id: "us", Location: "US", ReplicaState: "PRIMARY"},
							{Id: "eu", Location: "EU", ReplicaState: "SECONDARY"},
							{Id: "east4", Location: "us-east4", ReplicaState: "BACKFILLING"},
						},
					})
				}
			})

			actual := &bigqueryv2.Dataset{
				Id:       "proj:crr_ds",
				Location: "US",
				Labels:   map[string]string{"managed-by-cnrm": "true"},
				Replicas: []*bigqueryv2.Replica{
					{Id: "us", Location: "US", ReplicaState: "PRIMARY"},
					{Id: "eu", Location: "EU", ReplicaState: "SECONDARY"},
				},
			}
			desired := &krm.BigQueryDataset{
				ObjectMeta: metav1.ObjectMeta{Name: "crr-ds", Namespace: "test-ns"},
				Spec: krm.BigQueryDatasetSpec{
					Location:              direct.LazyPtr("US"),
					FailoverReservationID: direct.LazyPtr("admin-proj.res1"),
					Replicas: []krm.DatasetReplica{
						{ID: direct.LazyPtr("us"), Location: direct.LazyPtr("US")},
						{ID: direct.LazyPtr("eu"), Location: direct.LazyPtr("EU")},
						{ID: direct.LazyPtr("east4"), Location: direct.LazyPtr("us-east4")},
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
				t.Fatalf("expected 2 calls (PATCH replicas, GET refresh; NO premature attach PATCH), got %d: %+v", len(fb.requests), fb.requests)
			}
			if fb.requests[0].Method != http.MethodPatch {
				t.Errorf("req[0] = %s, want PATCH", fb.requests[0].Method)
			}
			if fb.requests[1].Method != http.MethodGet || !strings.Contains(fb.requests[1].Query, "datasetView=BASIC_REPLICA_METADATA_VIEW") {
				t.Errorf("req[1] must be GET with BASIC_REPLICA_METADATA_VIEW, got: %+v", fb.requests[1])
			}
			if !updateOp.RequeueRequested || !updateOp.HasSetReadyCondition {
				t.Errorf("expected RequeueRequested=true and HasSetReadyCondition=true")
			}
			assertReadyCondition(t, u, corev1.ConditionFalse, k8s.Updating)
			assertObservedReplicas(t, u, []expectedObservedReplica{
				{id: "us", location: "US", state: "PRIMARY"},
				{id: "eu", location: "EU", state: "SECONDARY"},
				{id: "east4", location: "us-east4", state: "BACKFILLING"},
			})
		})

		t.Run("pre-backfill GET sees ready SECONDARY then attaches and refreshes post-attach", func(t *testing.T) {
			getCount := 0
			fb, svc := newFakeBQServer(t, func(w http.ResponseWriter, r *http.Request, body string) {
				w.Header().Set("Content-Type", "application/json")
				switch r.Method {
				case http.MethodPatch:
					_ = json.NewEncoder(w).Encode(&bigqueryv2.Dataset{Id: "proj:crr_ds", Location: "US"})
				case http.MethodGet:
					getCount++
					if getCount == 1 {
						_ = json.NewEncoder(w).Encode(&bigqueryv2.Dataset{
							Id:       "proj:crr_ds",
							Location: "US",
							Replicas: []*bigqueryv2.Replica{
								{Id: "us", Location: "US", ReplicaState: "PRIMARY"},
								{Id: "eu", Location: "EU", ReplicaState: "SECONDARY"},
								{Id: "east4", Location: "us-east4", ReplicaState: "SECONDARY"},
							},
						})
						return
					}
					_ = json.NewEncoder(w).Encode(&bigqueryv2.Dataset{
						Id:                    "proj:crr_ds",
						Location:              "US",
						FailoverReservationId: "admin-proj.res1",
						Replicas: []*bigqueryv2.Replica{
							{Id: "us", Location: "US", ReplicaState: "PRIMARY", FailoverReservationUri: "projects/admin-proj/locations/US/reservations/res1"},
							{Id: "eu", Location: "EU", ReplicaState: "SECONDARY", FailoverReservationUri: "projects/admin-proj/locations/EU/reservations/res1"},
							{Id: "east4", Location: "us-east4", ReplicaState: "SECONDARY", FailoverReservationUri: "projects/admin-proj/locations/us-east4/reservations/res1"},
						},
					})
				}
			})

			actual := &bigqueryv2.Dataset{
				Id:       "proj:crr_ds",
				Location: "US",
				Labels:   map[string]string{"managed-by-cnrm": "true"},
				Replicas: []*bigqueryv2.Replica{
					{Id: "us", Location: "US", ReplicaState: "PRIMARY"},
					{Id: "eu", Location: "EU", ReplicaState: "SECONDARY"},
				},
			}
			desired := &krm.BigQueryDataset{
				ObjectMeta: metav1.ObjectMeta{Name: "crr-ds", Namespace: "test-ns"},
				Spec: krm.BigQueryDatasetSpec{
					Location:              direct.LazyPtr("US"),
					FailoverReservationID: direct.LazyPtr("admin-proj.res1"),
					Replicas: []krm.DatasetReplica{
						{ID: direct.LazyPtr("us"), Location: direct.LazyPtr("US")},
						{ID: direct.LazyPtr("eu"), Location: direct.LazyPtr("EU")},
						{ID: direct.LazyPtr("east4"), Location: direct.LazyPtr("us-east4")},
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
			if len(fb.requests) != 4 ||
				fb.requests[0].Method != http.MethodPatch ||
				fb.requests[1].Method != http.MethodGet ||
				fb.requests[2].Method != http.MethodPatch ||
				fb.requests[3].Method != http.MethodGet {
				t.Fatalf("expected PATCH -> GET -> PATCH -> GET sequence, got: %+v", fb.requests)
			}
			if updateOp.RequeueRequested || updateOp.HasSetReadyCondition {
				t.Errorf("expected RequeueRequested=false and HasSetReadyCondition=false")
			}
		})
	})

	t.Run("explicit empty spec.access clears access via NullFields while nil preserves server access", func(t *testing.T) {
		actual := &bigqueryv2.Dataset{
			Id:       "proj:ds_access",
			Location: "US",
			Labels:   map[string]string{"managed-by-cnrm": "true"},
			Access: []*bigqueryv2.DatasetAccess{
				{Role: "OWNER", SpecialGroup: "projectOwners"},
				{Role: "READER", SpecialGroup: "projectReaders"},
			},
		}

		t.Run("explicit empty slice sends PATCH with access:null", func(t *testing.T) {
			fb, svc := newFakeBQServer(t, func(w http.ResponseWriter, r *http.Request, body string) {
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(&bigqueryv2.Dataset{
					Id:       "proj:ds_access",
					Location: "US",
					Labels:   map[string]string{"managed-by-cnrm": "true"},
				})
			})
			desired := &krm.BigQueryDataset{
				ObjectMeta: metav1.ObjectMeta{Name: "ds-access", Namespace: "test-ns"},
				Spec: krm.BigQueryDatasetSpec{
					Location: direct.LazyPtr("US"),
					Access:   []krm.Access{},
				},
			}
			u := newUnstructuredDataset(t, desired)
			_, updateOp, _ := newFakeKubeClient(t, u)
			a := &Adapter{
				id:         &krm.DatasetIdentity{Project: "proj", Dataset: "ds_access"},
				gcpService: svc,
				desired:    desired,
				actual:     cloneBigQueryDataset(actual),
			}
			if err := a.Update(ctx, updateOp); err != nil {
				t.Fatalf("Update() failed: %v", err)
			}
			if len(fb.requests) != 1 || fb.requests[0].Method != http.MethodPatch {
				t.Fatalf("expected 1 PATCH, got %+v", fb.requests)
			}
			if !strings.Contains(fb.requests[0].Body, `"access":null`) {
				t.Errorf("expected PATCH with \"access\":null, got: %s", fb.requests[0].Body)
			}
		})

		t.Run("nil access sends 0 PATCHes", func(t *testing.T) {
			fb, svc := newFakeBQServer(t, func(w http.ResponseWriter, r *http.Request, body string) {
				t.Errorf("unexpected HTTP call for nil spec.access: %s %s", r.Method, r.URL.Path)
			})
			desired := &krm.BigQueryDataset{
				ObjectMeta: metav1.ObjectMeta{Name: "ds-access", Namespace: "test-ns"},
				Spec: krm.BigQueryDatasetSpec{
					Location: direct.LazyPtr("US"),
					Access:   nil,
				},
			}
			u := newUnstructuredDataset(t, desired)
			_, updateOp, _ := newFakeKubeClient(t, u)
			a := &Adapter{
				id:         &krm.DatasetIdentity{Project: "proj", Dataset: "ds_access"},
				gcpService: svc,
				desired:    desired,
				actual:     cloneBigQueryDataset(actual),
			}
			if err := a.Update(ctx, updateOp); err != nil {
				t.Fatalf("Update() failed: %v", err)
			}
			if len(fb.requests) != 0 {
				t.Errorf("expected 0 PATCHes for nil spec.access, got %+v", fb.requests)
			}
		})
	})
}

func TestAdapter_Delete_CRRPreDeleteCleanup(t *testing.T) {
	ctx := context.Background()

	crrActual := func() *bigqueryv2.Dataset {
		return &bigqueryv2.Dataset{
			Id:                    "proj:crr_ds",
			Location:              "EU",
			FailoverReservationId: "admin-proj.dr-res",
			Replicas: []*bigqueryv2.Replica{
				{Id: "us", Location: "US", ReplicaState: "SECONDARY"},
				{Id: "eu", Location: "EU", ReplicaState: "PRIMARY"},
			},
		}
	}

	t.Run("empty post-failover CRR dataset with deleteContents=false runs list checks then detach, drop, delete", func(t *testing.T) {
		fb, svc := newFakeBQServer(t, func(w http.ResponseWriter, r *http.Request, body string) {
			if r.Method == http.MethodDelete {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			if r.Method == http.MethodGet {
				_, _ = w.Write([]byte(`{}`))
				return
			}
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
			actual:     crrActual(),
		}
		deleted, err := a.Delete(ctx, deleteOp)
		if err != nil || !deleted {
			t.Fatalf("Delete() = (%v, %v), want (true, nil)", deleted, err)
		}
		if len(fb.requests) != 6 {
			t.Fatalf("expected 6 HTTP calls (3 GET lists, PATCH detach, PATCH drop secondaries, DELETE), got %d: %+v", len(fb.requests), fb.requests)
		}
		if fb.requests[0].Method != http.MethodGet || !strings.HasSuffix(fb.requests[0].Path, "/tables") || !strings.Contains(fb.requests[0].Query, "maxResults=1") {
			t.Errorf("step 1 must GET /tables?maxResults=1, got %+v", fb.requests[0])
		}
		if fb.requests[1].Method != http.MethodGet || !strings.HasSuffix(fb.requests[1].Path, "/routines") || !strings.Contains(fb.requests[1].Query, "maxResults=1") {
			t.Errorf("step 2 must GET /routines?maxResults=1, got %+v", fb.requests[1])
		}
		if fb.requests[2].Method != http.MethodGet || !strings.HasSuffix(fb.requests[2].Path, "/models") || !strings.Contains(fb.requests[2].Query, "maxResults=1") {
			t.Errorf("step 3 must GET /models?maxResults=1, got %+v", fb.requests[2])
		}
		if fb.requests[3].Method != http.MethodPatch || !strings.Contains(fb.requests[3].Body, `"failoverReservationId":""`) {
			t.Errorf("step 4 must detach failoverReservationId, got %+v", fb.requests[3])
		}
		if fb.requests[4].Method != http.MethodPatch || !strings.Contains(fb.requests[4].Body, `"id":"eu"`) || strings.Contains(fb.requests[4].Body, `"us"`) {
			t.Errorf("step 5 must retain live primary EU only, got %+v", fb.requests[4])
		}
		if fb.requests[5].Method != http.MethodDelete || !strings.Contains(fb.requests[5].Query, "deleteContents=false") {
			t.Errorf("step 6 must DELETE with deleteContents=false, got %+v", fb.requests[5])
		}
	})

	t.Run("refuses CRR cleanup when dataset has table and delete-contents-on-destroy is false", func(t *testing.T) {
		for _, tc := range []struct {
			name        string
			annotations map[string]string
			tableResp   *bigqueryv2.TableList
		}{
			{
				name:        "unset annotation with table entry",
				annotations: nil,
				tableResp: &bigqueryv2.TableList{
					Tables:     []*bigqueryv2.TableListTables{{Id: "proj:crr_ds.t1"}},
					TotalItems: 1,
				},
			},
			{
				name:        "explicit false annotation with TotalItems only",
				annotations: map[string]string{deleteContentsOnDelete: "false"},
				tableResp: &bigqueryv2.TableList{
					TotalItems: 1,
				},
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				fb, svc := newFakeBQServer(t, func(w http.ResponseWriter, r *http.Request, body string) {
					w.Header().Set("Content-Type", "application/json")
					if r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/tables") {
						_ = json.NewEncoder(w).Encode(tc.tableResp)
						return
					}
					t.Errorf("unexpected HTTP request after non-empty tables check: %s %s", r.Method, r.URL.Path)
					w.WriteHeader(http.StatusInternalServerError)
				})

				desired := &krm.BigQueryDataset{
					ObjectMeta: metav1.ObjectMeta{Name: "crr-ds", Namespace: "test-ns", Annotations: tc.annotations},
					Spec:       krm.BigQueryDatasetSpec{Location: direct.LazyPtr("US")},
				}
				u := newUnstructuredDataset(t, desired)
				_, _, deleteOp := newFakeKubeClient(t, u)

				a := &Adapter{
					id:         &krm.DatasetIdentity{Project: "proj", Dataset: "crr_ds"},
					gcpService: svc,
					desired:    desired,
					actual:     crrActual(),
				}
				deleted, err := a.Delete(ctx, deleteOp)
				if deleted || err == nil || !strings.Contains(err.Error(), "still in use") || !strings.Contains(err.Error(), deleteContentsOnDelete) {
					t.Fatalf("Delete() = (%v, %v), want (false, still in use error)", deleted, err)
				}
				if len(fb.requests) != 1 || fb.requests[0].Method != http.MethodGet || !strings.HasSuffix(fb.requests[0].Path, "/tables") || !strings.Contains(fb.requests[0].Query, "maxResults=1") {
					t.Errorf("expected only 1 GET /tables?maxResults=1 with 0 PATCH/DELETE, got %+v", fb.requests)
				}
			})
		}
	})

	t.Run("refuses CRR cleanup when dataset has routine and delete-contents-on-destroy is false", func(t *testing.T) {
		fb, svc := newFakeBQServer(t, func(w http.ResponseWriter, r *http.Request, body string) {
			w.Header().Set("Content-Type", "application/json")
			switch {
			case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/tables"):
				_, _ = w.Write([]byte(`{}`))
			case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/routines"):
				_ = json.NewEncoder(w).Encode(&bigqueryv2.ListRoutinesResponse{
					Routines: []*bigqueryv2.Routine{{RoutineReference: &bigqueryv2.RoutineReference{RoutineId: "r1"}}},
				})
			default:
				t.Errorf("unexpected HTTP request after non-empty routines check: %s %s", r.Method, r.URL.Path)
				w.WriteHeader(http.StatusInternalServerError)
			}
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
			actual:     crrActual(),
		}
		deleted, err := a.Delete(ctx, deleteOp)
		if deleted || err == nil || !strings.Contains(err.Error(), "still in use") {
			t.Fatalf("Delete() = (%v, %v), want (false, still in use error)", deleted, err)
		}
		if len(fb.requests) != 2 || !strings.HasSuffix(fb.requests[0].Path, "/tables") || !strings.HasSuffix(fb.requests[1].Path, "/routines") {
			t.Errorf("expected exactly 2 GET calls (/tables, /routines) and 0 PATCH/DELETE, got %+v", fb.requests)
		}
	})

	t.Run("refuses CRR cleanup when dataset has model and delete-contents-on-destroy is false", func(t *testing.T) {
		fb, svc := newFakeBQServer(t, func(w http.ResponseWriter, r *http.Request, body string) {
			w.Header().Set("Content-Type", "application/json")
			switch {
			case r.Method == http.MethodGet && (strings.HasSuffix(r.URL.Path, "/tables") || strings.HasSuffix(r.URL.Path, "/routines")):
				_, _ = w.Write([]byte(`{}`))
			case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/models"):
				_ = json.NewEncoder(w).Encode(&bigqueryv2.ListModelsResponse{
					Models: []*bigqueryv2.Model{{ModelReference: &bigqueryv2.ModelReference{ModelId: "m1"}}},
				})
			default:
				t.Errorf("unexpected HTTP request after non-empty models check: %s %s", r.Method, r.URL.Path)
				w.WriteHeader(http.StatusInternalServerError)
			}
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
			actual:     crrActual(),
		}
		deleted, err := a.Delete(ctx, deleteOp)
		if deleted || err == nil || !strings.Contains(err.Error(), "still in use") {
			t.Fatalf("Delete() = (%v, %v), want (false, still in use error)", deleted, err)
		}
		if len(fb.requests) != 3 || !strings.HasSuffix(fb.requests[2].Path, "/models") {
			t.Errorf("expected exactly 3 GET calls (/tables, /routines, /models) and 0 PATCH/DELETE, got %+v", fb.requests)
		}
	})

	t.Run("EXTERNAL CRR dataset skips Tables.List", func(t *testing.T) {
		t.Run("empty external dataset runs routines and models list then cleans up", func(t *testing.T) {
			fb, svc := newFakeBQServer(t, func(w http.ResponseWriter, r *http.Request, body string) {
				if strings.HasSuffix(r.URL.Path, "/tables") {
					t.Errorf("EXTERNAL dataset must skip Tables.List, got %s %s", r.Method, r.URL.Path)
				}
				if r.Method == http.MethodDelete {
					w.WriteHeader(http.StatusNoContent)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				if r.Method == http.MethodGet {
					_, _ = w.Write([]byte(`{}`))
					return
				}
				_ = json.NewEncoder(w).Encode(&bigqueryv2.Dataset{Id: "proj:crr_ds", Location: "EU"})
			})

			desired := &krm.BigQueryDataset{
				ObjectMeta: metav1.ObjectMeta{Name: "crr-ds", Namespace: "test-ns"},
			}
			u := newUnstructuredDataset(t, desired)
			_, _, deleteOp := newFakeKubeClient(t, u)

			actual := crrActual()
			actual.Type = "EXTERNAL"
			a := &Adapter{
				id:         &krm.DatasetIdentity{Project: "proj", Dataset: "crr_ds"},
				gcpService: svc,
				desired:    desired,
				actual:     actual,
			}
			deleted, err := a.Delete(ctx, deleteOp)
			if err != nil || !deleted {
				t.Fatalf("Delete() = (%v, %v), want (true, nil)", deleted, err)
			}
			if len(fb.requests) != 5 || !strings.HasSuffix(fb.requests[0].Path, "/routines") || !strings.HasSuffix(fb.requests[1].Path, "/models") {
				t.Errorf("expected 5 calls (GET routines, GET models, 2 PATCH, DELETE), got %+v", fb.requests)
			}
		})

		t.Run("non-empty routine in external dataset refuses cleanup without calling Tables.List", func(t *testing.T) {
			fb, svc := newFakeBQServer(t, func(w http.ResponseWriter, r *http.Request, body string) {
				if strings.HasSuffix(r.URL.Path, "/tables") {
					t.Errorf("EXTERNAL dataset must skip Tables.List")
				}
				w.Header().Set("Content-Type", "application/json")
				if r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/routines") {
					_ = json.NewEncoder(w).Encode(&bigqueryv2.ListRoutinesResponse{
						Routines: []*bigqueryv2.Routine{{RoutineReference: &bigqueryv2.RoutineReference{RoutineId: "r1"}}},
					})
					return
				}
				t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
			})

			desired := &krm.BigQueryDataset{
				ObjectMeta: metav1.ObjectMeta{Name: "crr-ds", Namespace: "test-ns"},
			}
			u := newUnstructuredDataset(t, desired)
			_, _, deleteOp := newFakeKubeClient(t, u)

			actual := crrActual()
			actual.Type = "EXTERNAL"
			a := &Adapter{
				id:         &krm.DatasetIdentity{Project: "proj", Dataset: "crr_ds"},
				gcpService: svc,
				desired:    desired,
				actual:     actual,
			}
			deleted, err := a.Delete(ctx, deleteOp)
			if deleted || err == nil || !strings.Contains(err.Error(), "still in use") {
				t.Fatalf("Delete() = (%v, %v), want (false, still in use error)", deleted, err)
			}
			if len(fb.requests) != 1 || !strings.HasSuffix(fb.requests[0].Path, "/routines") {
				t.Errorf("expected 1 GET /routines call only, got %+v", fb.requests)
			}
		})
	})

	t.Run("CRR dataset with delete-contents-on-destroy=true skips list checks", func(t *testing.T) {
		fb, svc := newFakeBQServer(t, func(w http.ResponseWriter, r *http.Request, body string) {
			if r.Method == http.MethodGet {
				t.Errorf("delete-contents-on-destroy=true must skip GET list calls, got %s %s", r.Method, r.URL.Path)
			}
			if r.Method == http.MethodDelete {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(&bigqueryv2.Dataset{Id: "proj:crr_ds", Location: "EU"})
		})

		desired := &krm.BigQueryDataset{
			ObjectMeta: metav1.ObjectMeta{
				Name:        "crr-ds",
				Namespace:   "test-ns",
				Annotations: map[string]string{deleteContentsOnDelete: "true"},
			},
			Spec: krm.BigQueryDatasetSpec{Location: direct.LazyPtr("US")},
		}
		u := newUnstructuredDataset(t, desired)
		_, _, deleteOp := newFakeKubeClient(t, u)

		a := &Adapter{
			id:         &krm.DatasetIdentity{Project: "proj", Dataset: "crr_ds"},
			gcpService: svc,
			desired:    desired,
			actual:     crrActual(),
		}
		deleted, err := a.Delete(ctx, deleteOp)
		if err != nil || !deleted {
			t.Fatalf("Delete() = (%v, %v), want (true, nil)", deleted, err)
		}
		if len(fb.requests) != 3 {
			t.Fatalf("expected exactly 3 calls (PATCH detach, PATCH drop, DELETE), got %d: %+v", len(fb.requests), fb.requests)
		}
		if fb.requests[0].Method != http.MethodPatch || !strings.Contains(fb.requests[0].Body, `"failoverReservationId":""`) {
			t.Errorf("step 1 must detach failoverReservationId, got %+v", fb.requests[0])
		}
		if fb.requests[1].Method != http.MethodPatch || !strings.Contains(fb.requests[1].Body, `"id":"eu"`) {
			t.Errorf("step 2 must drop secondary replicas, got %+v", fb.requests[1])
		}
		if fb.requests[2].Method != http.MethodDelete || !strings.Contains(fb.requests[2].Query, "deleteContents=true") {
			t.Errorf("step 3 must DELETE with deleteContents=true, got %+v", fb.requests[2])
		}
	})

	t.Run("404 during emptiness check returns already deleted", func(t *testing.T) {
		fb, svc := newFakeBQServer(t, func(w http.ResponseWriter, r *http.Request, body string) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":{"code":404,"message":"Not found: Dataset proj:crr_ds"}}`))
		})

		desired := &krm.BigQueryDataset{
			ObjectMeta: metav1.ObjectMeta{Name: "crr-ds", Namespace: "test-ns"},
		}
		u := newUnstructuredDataset(t, desired)
		_, _, deleteOp := newFakeKubeClient(t, u)

		a := &Adapter{
			id:         &krm.DatasetIdentity{Project: "proj", Dataset: "crr_ds"},
			gcpService: svc,
			desired:    desired,
			actual:     crrActual(),
		}
		deleted, err := a.Delete(ctx, deleteOp)
		if err != nil || !deleted {
			t.Fatalf("Delete() = (%v, %v), want (true, nil)", deleted, err)
		}
		if len(fb.requests) != 1 || fb.requests[0].Method != http.MethodGet || !strings.HasSuffix(fb.requests[0].Path, "/tables") {
			t.Errorf("expected 1 GET /tables call and 0 PATCH/DELETE, got %+v", fb.requests)
		}
	})

	t.Run("non-404 error during emptiness check fails closed with 0 PATCH/DELETE", func(t *testing.T) {
		fb, svc := newFakeBQServer(t, func(w http.ResponseWriter, r *http.Request, body string) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"error":{"code":403,"message":"Access Denied"}}`))
		})

		desired := &krm.BigQueryDataset{
			ObjectMeta: metav1.ObjectMeta{Name: "crr-ds", Namespace: "test-ns"},
		}
		u := newUnstructuredDataset(t, desired)
		_, _, deleteOp := newFakeKubeClient(t, u)

		a := &Adapter{
			id:         &krm.DatasetIdentity{Project: "proj", Dataset: "crr_ds"},
			gcpService: svc,
			desired:    desired,
			actual:     crrActual(),
		}
		deleted, err := a.Delete(ctx, deleteOp)
		if deleted || err == nil {
			t.Fatalf("Delete() = (%v, %v), want (false, err)", deleted, err)
		}
		if len(fb.requests) != 1 || fb.requests[0].Method != http.MethodGet {
			t.Errorf("expected 1 GET call and 0 PATCH/DELETE, got %+v", fb.requests)
		}
	})

	t.Run("non-CRR delete issues single DELETE without extra List or PATCH calls", func(t *testing.T) {
		for _, tc := range []struct {
			name        string
			annotations map[string]string
			wantQuery   string
		}{
			{name: "deleteContents=true", annotations: map[string]string{deleteContentsOnDelete: "true"}, wantQuery: "deleteContents=true"},
			{name: "deleteContents=false", annotations: nil, wantQuery: "deleteContents=false"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				fb, svc := newFakeBQServer(t, func(w http.ResponseWriter, r *http.Request, body string) {
					w.WriteHeader(http.StatusNoContent)
				})

				desired := &krm.BigQueryDataset{
					ObjectMeta: metav1.ObjectMeta{
						Name:        "plain-ds",
						Namespace:   "test-ns",
						Annotations: tc.annotations,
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
				if len(fb.requests) != 1 || fb.requests[0].Method != http.MethodDelete || !strings.Contains(fb.requests[0].Query, tc.wantQuery) {
					t.Errorf("expected single DELETE with %s, got %+v", tc.wantQuery, fb.requests)
				}
			})
		}
	})
}
